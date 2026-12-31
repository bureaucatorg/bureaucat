//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type canvasThread struct {
	ID       string          `json:"id"`
	Anchor   json.RawMessage `json:"anchor"`
	Resolved bool            `json:"resolved"`
	Messages []struct {
		ID        string    `json:"id"`
		AuthorID  uuid.UUID `json:"author_id"`
		FirstName string    `json:"first_name"`
		Body      string    `json:"body"`
		Via       string    `json:"via"`
	} `json:"messages"`
}

type page struct {
	ID         uuid.UUID `json:"id"`
	PageNumber int       `json:"page_number"`
	Kind       string    `json:"kind"`
}

func (c *client) createCanvas(t *testing.T, p project) page {
	t.Helper()
	var pg page
	c.must(t, http.MethodPost, p.path("/pages"), map[string]string{"title": "Board", "kind": "canvas"}, http.StatusCreated, &pg)
	if pg.Kind != "canvas" {
		t.Fatalf("kind = %q, want canvas", pg.Kind)
	}
	return pg
}

func (c *client) dialCanvas(t *testing.T, p project, pg page) (*websocket.Conn, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, res, err := websocket.Dial(ctx, env.baseURL+"/api/v1"+p.path("/pages/%d/canvas/sync", pg.PageNumber), &websocket.DialOptions{
		HTTPHeader: http.Header{"Cookie": {"access_token=" + c.token}},
	})
	if err != nil {
		if res == nil {
			t.Fatalf("dial canvas: %v", err)
		}
		return nil, res.StatusCode
	}
	t.Cleanup(func() { conn.CloseNow() })
	return conn, res.StatusCode
}

func readFrame(t *testing.T, conn *websocket.Conn) ([]byte, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, msg, err := conn.Read(ctx)
	return msg, err
}

func waitFrame(t *testing.T, conn *websocket.Conn, want []byte) {
	t.Helper()
	for {
		msg, err := readFrame(t, conn)
		if err != nil {
			t.Fatalf("waiting for frame %v: %v", want, err)
		}
		if bytes.Equal(msg, want) {
			return
		}
	}
}

func writeFrame(t *testing.T, conn *websocket.Conn, msg []byte) {
	t.Helper()
	if err := conn.Write(context.Background(), websocket.MessageBinary, msg); err != nil {
		t.Fatal(err)
	}
}

type canvasSession struct {
	ReadOnly bool `json:"readOnly"`
	User     struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"user"`
}

// readSession reads the first frame: type 4, a one- or two-byte length, then JSON.
func readSession(t *testing.T, conn *websocket.Conn) canvasSession {
	t.Helper()
	msg, err := readFrame(t, conn)
	if err != nil || len(msg) < 3 || msg[0] != 4 {
		t.Fatalf("first frame = %v, %v, want a session", msg, err)
	}
	var s canvasSession
	if err := json.Unmarshal(msg[bytes.IndexByte(msg, '{'):], &s); err != nil {
		t.Fatal(err)
	}
	return s
}

// Frames of the Inkspace sync protocol. The server never decodes updates, so any bytes do.
var (
	canvasStep1  = []byte{0, 0, 1, 0}
	canvasUpdate = []byte{0, 2, 3, 7, 7, 7}
	guestUpdate  = []byte{0, 2, 3, 9, 9, 9}
	canvasStep2  = []byte{0, 1, 2, 0, 0}
	canvasSaved  = []byte{5, 1}
)

func TestCanvasSync(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	alice, guest, outsider := newUser(t), newUser(t), newUser(t)
	p.addMember(t, alice, "member")
	p.addMember(t, guest, "guest")
	pg := alice.createCanvas(t, p)

	if _, status := (&client{}).dialCanvas(t, p, pg); status != http.StatusUnauthorized {
		t.Fatalf("anonymous dial = %d, want 401", status)
	}
	refused, _ := outsider.dialCanvas(t, p, pg)
	expectClose(t, refused, 4404)

	editor, _ := alice.dialCanvas(t, p, pg)
	if s := readSession(t, editor); s.ReadOnly || s.User.ID != alice.User.ID.String() || s.User.Name == "" {
		t.Fatalf("member session = %+v", s)
	}
	viewer, _ := guest.dialCanvas(t, p, pg)
	if s := readSession(t, viewer); !s.ReadOnly || s.User.ID != guest.User.ID.String() {
		t.Fatalf("guest session = %+v", s)
	}

	// The reply means the guest has joined, so the next edit reaches them.
	writeFrame(t, viewer, canvasStep1)
	waitFrame(t, viewer, canvasStep2)
	writeFrame(t, editor, canvasUpdate)
	waitFrame(t, editor, canvasSaved)
	waitFrame(t, viewer, canvasUpdate)
	writeFrame(t, viewer, guestUpdate)
	waitFrame(t, viewer, canvasSaved)
	editor.CloseNow()
	viewer.CloseNow()

	// Reopened from the database: the member's edit is there, the guest's isn't.
	again, _ := guest.dialCanvas(t, p, pg)
	readSession(t, again)
	writeFrame(t, again, canvasStep1)
	for found := false; ; {
		msg, err := readFrame(t, again)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Equal(msg, guestUpdate) {
			t.Fatal("a guest's edit was stored")
		}
		found = found || bytes.Equal(msg, canvasUpdate)
		if bytes.Equal(msg, canvasStep2) {
			if !found {
				t.Fatal("the member's edit was not stored")
			}
			break
		}
	}

	alice.must(t, http.MethodDelete, p.path("/pages/%d", pg.PageNumber), nil, http.StatusOK, nil)
	expectClose(t, again, 1012)
	gone, _ := guest.dialCanvas(t, p, pg)
	expectClose(t, gone, 4404)
}

func expectClose(t *testing.T, conn *websocket.Conn, want websocket.StatusCode) {
	t.Helper()
	if conn == nil {
		t.Fatalf("connection refused before upgrade, want close code %d", want)
	}
	for {
		if _, err := readFrame(t, conn); err != nil {
			if got := websocket.CloseStatus(err); got != want {
				t.Fatalf("close code = %d (%v), want %d", got, err, want)
			}
			return
		}
	}
}

func TestCanvasLock(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	alice := newUser(t)
	p.addMember(t, alice, "member")
	pg := alice.createCanvas(t, p)

	ctx := context.Background()
	db, err := pgx.Connect(ctx, env.dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close(ctx)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}

	exec(`INSERT INTO canvas_locks (page_id, token, expires_at) VALUES ($1, $2, NOW() + INTERVAL '1 hour')`, pg.ID, uuid.New())
	if _, status := alice.dialCanvas(t, p, pg); status != http.StatusServiceUnavailable {
		t.Fatalf("dial while locked elsewhere = %d, want 503", status)
	}

	exec(`UPDATE canvas_locks SET expires_at = NOW() - INTERVAL '1 second' WHERE page_id = $1`, pg.ID)
	conn, _ := alice.dialCanvas(t, p, pg)
	readSession(t, conn)
	writeFrame(t, conn, canvasUpdate)
	waitFrame(t, conn, canvasSaved)

	// Another instance took over: this one must not write any more.
	exec(`UPDATE canvas_locks SET token = $2, expires_at = NOW() + INTERVAL '1 hour' WHERE page_id = $1`, pg.ID, uuid.New())
	writeFrame(t, conn, canvasUpdate)
	expectClose(t, conn, 1011)
	var n int
	if err := db.QueryRow(ctx, `SELECT COUNT(*) FROM canvas_updates WHERE page_id = $1`, pg.ID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("stored updates = %d, %v, want 1", n, err)
	}
}

func TestCanvasComments(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	owner, alice, bob, guest := newUser(t), newUser(t), newUser(t), newUser(t)
	p.addMember(t, owner, "admin")
	p.addMember(t, alice, "member")
	p.addMember(t, bob, "member")
	p.addMember(t, guest, "guest")
	pg := alice.createCanvas(t, p)
	comments := p.path("/pages/%d/comments", pg.PageNumber)

	// Author fields in the body are ignored: the session decides.
	var th canvasThread
	alice.must(t, http.MethodPost, comments, map[string]any{
		"id": "thread:abcdefgh1234", "message_id": "msg:abcdefgh1234", "body": " hello ",
		"author_id": bob.User.ID, "authorId": bob.User.ID, "via": "assistant",
		"anchor": map[string]any{"kind": "point", "pageId": "page:main", "x": 0, "y": -4.5, "junk": "x"},
	}, http.StatusCreated, &th)
	if len(th.Messages) != 1 || th.Messages[0].AuthorID != alice.User.ID || th.Messages[0].Via != "web" || th.Messages[0].Body != "hello" {
		t.Fatalf("thread = %+v, want one message by alice via web", th)
	}
	if bytes.Contains(th.Anchor, []byte("junk")) {
		t.Fatalf("anchor = %s, want only known fields", th.Anchor)
	}
	thread := comments + "/" + th.ID
	message := thread + "/messages/" + th.Messages[0].ID

	bob.must(t, http.MethodPost, comments, map[string]any{"id": th.ID, "body": "taken"}, http.StatusConflict, nil)
	bob.must(t, http.MethodPost, comments, map[string]any{"id": "<script>", "body": "x"}, http.StatusBadRequest, nil)
	bob.must(t, http.MethodPost, comments, map[string]any{"body": "x", "anchor": map[string]any{"kind": "point"}}, http.StatusBadRequest, nil)
	guest.expect(t, http.MethodPost, comments, map[string]string{"body": "x"}, http.StatusForbidden)
	guest.expect(t, http.MethodPost, thread+"/messages", map[string]string{"body": "x"}, http.StatusForbidden)

	bob.must(t, http.MethodPost, thread+"/messages", map[string]string{"body": "a reply"}, http.StatusOK, &th)
	if len(th.Messages) != 2 || th.Messages[1].AuthorID != bob.User.ID {
		t.Fatalf("after reply = %+v", th)
	}
	bob.expect(t, http.MethodPatch, message, map[string]string{"body": "forged"}, http.StatusForbidden)
	owner.expect(t, http.MethodPatch, message, map[string]string{"body": "forged"}, http.StatusForbidden)
	bob.expect(t, http.MethodDelete, message, nil, http.StatusForbidden)
	alice.expect(t, http.MethodDelete, thread, nil, http.StatusForbidden)
	alice.must(t, http.MethodPatch, message, map[string]string{"body": "edited"}, http.StatusOK, &th)
	bob.must(t, http.MethodPatch, thread, map[string]bool{"resolved": true}, http.StatusOK, &th)
	if !th.Resolved || th.Messages[0].Body != "edited" {
		t.Fatalf("after edit and resolve = %+v", th)
	}

	var all []canvasThread
	guest.must(t, http.MethodGet, comments, nil, http.StatusOK, &all)
	if len(all) != 1 || len(all[0].Messages) != 2 {
		t.Fatalf("list = %+v", all)
	}

	owner.must(t, http.MethodDelete, message, nil, http.StatusOK, nil)
	bob.expect(t, http.MethodDelete, thread+"/messages/"+th.Messages[1].ID, nil, http.StatusNoContent)
	guest.must(t, http.MethodGet, comments, nil, http.StatusOK, &all)
	if len(all) != 0 {
		t.Fatalf("a thread without messages is still listed: %+v", all)
	}

	var doc page
	alice.must(t, http.MethodPost, p.path("/pages"), map[string]string{"title": "Doc"}, http.StatusCreated, &doc)
	if doc.Kind != "document" {
		t.Fatalf("default kind = %q", doc.Kind)
	}
	alice.expect(t, http.MethodGet, p.path("/pages/%d/comments", doc.PageNumber), nil, http.StatusNotFound)
	alice.expect(t, http.MethodPatch, p.path("/pages/%d", pg.PageNumber), map[string]string{"content": "x"}, http.StatusBadRequest)
}

func TestCanvasEdit(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	alice, guest, outsider := newUser(t), newUser(t), newUser(t)
	p.addMember(t, alice, "member")
	p.addMember(t, guest, "guest")
	pg := alice.createCanvas(t, p)
	board := p.path("/pages/%d/canvas", pg.PageNumber)
	word := "zephyr" + uuid.NewString()[:8]

	read := func(c *client, query string) string {
		t.Helper()
		status, body := c.call(http.MethodGet, board+query, nil)
		if status != http.StatusOK {
			t.Fatalf("read canvas = %d: %s", status, body)
		}
		return string(body)
	}
	ops := func(list ...map[string]any) map[string]any { return map[string]any{"ops": list} }
	create := func(id, text string) map[string]any {
		return map[string]any{"op": "create", "shape": map[string]any{"id": id, "type": "rect", "text": text}}
	}

	read(guest, "") // an empty canvas is readable
	outsider.expect(t, http.MethodGet, board, nil, http.StatusForbidden)
	guest.expect(t, http.MethodPost, board+"/ops", ops(create("$a", "x")), http.StatusForbidden)
	guest.expect(t, http.MethodPost, board+"/mermaid", map[string]string{"source": "flowchart LR\n a --> b"}, http.StatusForbidden)

	var res struct {
		OK  bool              `json:"ok"`
		IDs map[string]string `json:"ids"`
	}
	alice.must(t, http.MethodPost, board+"/ops", ops(create("$a", word), create("$b", "Database"),
		map[string]any{"op": "connect", "from": "$a", "to": "$b", "label": "reads"},
		map[string]any{"op": "layout", "ids": []string{"$a", "$b"}}), http.StatusOK, &res)
	if !res.OK || res.IDs["$a"] == "" {
		t.Fatalf("edit result = %+v", res)
	}

	// Long text is written in parts, and highlights land on quoted words, never on a guessed box.
	var card struct {
		IDs map[string]string `json:"ids"`
	}
	alice.must(t, http.MethodPost, board+"/ops", ops(map[string]any{"op": "create", "shape": map[string]any{
		"id": "$doc", "type": "doc", "x": 2000, "y": 0, "w": 400, "h": 300, "text": "Ship it.",
	}}), http.StatusOK, &card)
	cardID := card.IDs["$doc"]
	highlight := func(quote any) map[string]any {
		return ops(map[string]any{"op": "highlight", "id": cardID, "quotes": []any{quote}})
	}
	alice.expect(t, http.MethodPost, board+"/ops", ops(map[string]any{"op": "appendText", "id": cardID, "text": "\n\nShip it again."}), http.StatusOK)
	alice.expect(t, http.MethodPost, board+"/ops", highlight("Ship it"), http.StatusUnprocessableEntity)
	alice.expect(t, http.MethodPost, board+"/ops", highlight(map[string]any{"quote": "Ship it", "occurrence": 2}), http.StatusOK)
	alice.expect(t, http.MethodPost, board+"/ops", ops(map[string]any{
		"op": "mark", "box": map[string]any{"x": 2010, "y": 40, "w": 200, "h": 20},
	}), http.StatusUnprocessableEntity)
	if text := read(guest, "?ids="+cardID); !strings.Contains(text, "<mark>Ship it</mark> again.") || strings.Count(text, "<mark>") != 1 {
		t.Errorf("highlighted card:\n%s", text)
	}

	// A batch with one bad op, a comment or a new page changes nothing.
	for _, bad := range []map[string]any{
		{"op": "delete", "ids": []string{"shape:missing"}},
		{"op": "comment", "anchor": map[string]any{"kind": "point", "pageId": "page:main", "x": 0, "y": 0}, "body": "forged"},
		{"op": "createPage", "name": "hidden"},
	} {
		alice.expect(t, http.MethodPost, board+"/ops", ops(create("$c", "unwanted"), bad), http.StatusUnprocessableEntity)
	}
	alice.expect(t, http.MethodPost, board+"/ops", map[string]any{"ops": "x"}, http.StatusBadRequest)
	alice.expect(t, http.MethodPost, board+"/mermaid", map[string]string{"source": "hello"}, http.StatusBadRequest)

	alice.must(t, http.MethodPost, p.path("/pages/%d/comments", pg.PageNumber), map[string]any{
		"body": "needs a replica", "anchor": map[string]any{"kind": "shape", "shapeId": res.IDs["$b"], "dx": 0, "dy": 0},
	}, http.StatusCreated, nil)
	text := read(guest, "")
	for _, want := range []string{word, "Database", "reads", "needs a replica", res.IDs["$a"]} {
		if !strings.Contains(text, want) {
			t.Errorf("canvas text has no %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "unwanted") || strings.Contains(text, "forged") {
		t.Errorf("a refused batch was applied:\n%s", text)
	}
	if one := read(guest, "?ids="+res.IDs["$a"]); !strings.Contains(one, word) || strings.Contains(one, "Database") {
		t.Errorf("read by id:\n%s", one)
	}
	alice.expect(t, http.MethodGet, board+"?format=nope", nil, http.StatusBadRequest)

	// The text is searchable once the canvas is closed, and an edit reaches people who have it open.
	if status, body := guest.call(http.MethodGet, "/search/advanced?type=pages&q="+word, nil); status != http.StatusOK || !bytes.Contains(body, []byte(pg.ID.String())) {
		t.Errorf("search = %d: %s", status, body)
	}
	viewer, _ := guest.dialCanvas(t, p, pg)
	readSession(t, viewer)
	writeFrame(t, viewer, canvasStep1)
	waitFrame(t, viewer, canvasStep2)
	alice.must(t, http.MethodPost, board+"/mermaid", map[string]string{"source": "flowchart LR\n web --> api"}, http.StatusOK, nil)
	for {
		msg, err := readFrame(t, viewer)
		if err != nil {
			t.Fatalf("waiting for the live edit: %v", err)
		}
		if bytes.HasPrefix(msg, []byte{0, 2}) {
			break
		}
	}
	if text := read(guest, "?format=mermaid"); !strings.Contains(text, "web") {
		t.Errorf("mermaid = %s", text)
	}

	var doc page
	alice.must(t, http.MethodPost, p.path("/pages"), map[string]string{"title": "Doc"}, http.StatusCreated, &doc)
	alice.expect(t, http.MethodGet, p.path("/pages/%d/canvas", doc.PageNumber), nil, http.StatusNotFound)
}
