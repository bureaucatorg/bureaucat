package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"sort"
	"strconv"
	"strings"
	"time"

	"bureaucat/internal/activity"
	"bureaucat/internal/auth"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const bulkChunk = 5000

// bulkTable buffers rows as text and inserts them with INSERT ... SELECT FROM unnest(text[]...).
type bulkTable struct {
	name  string
	cols  []string
	types []string
	rows  [][]*string
}

func newBulkTable(name string, spec ...string) *bulkTable {
	t := &bulkTable{name: name}
	for _, s := range spec {
		col, typ, _ := strings.Cut(s, ":")
		t.cols = append(t.cols, col)
		t.types = append(t.types, typ)
	}
	return t
}

func (t *bulkTable) add(vals ...any) {
	if len(vals) != len(t.cols) {
		panic(fmt.Sprintf("%s: got %d values for %d columns", t.name, len(vals), len(t.cols)))
	}
	row := make([]*string, len(vals))
	for i, v := range vals {
		row[i] = bulkText(v)
	}
	t.rows = append(t.rows, row)
}

func bulkText(v any) *string {
	var s string
	switch x := v.(type) {
	case nil:
		return nil
	case string:
		s = x
	case *string:
		return x
	case uuid.UUID:
		s = x.String()
	case *uuid.UUID:
		if x == nil {
			return nil
		}
		s = x.String()
	case time.Time:
		s = x.UTC().Format(time.RFC3339Nano)
	case *time.Time:
		if x == nil {
			return nil
		}
		s = x.UTC().Format(time.RFC3339Nano)
	case int:
		s = strconv.Itoa(x)
	case bool:
		s = strconv.FormatBool(x)
	case []byte:
		if x == nil {
			return nil
		}
		s = string(x)
	default:
		panic(fmt.Sprintf("bulkText: unsupported type %T", v))
	}
	return &s
}

func (t *bulkTable) flush(ctx context.Context, tx pgx.Tx) error {
	if len(t.rows) == 0 {
		return nil
	}
	params := make([]string, len(t.cols))
	alias := make([]string, len(t.cols))
	sel := make([]string, len(t.cols))
	for i := range t.cols {
		params[i] = fmt.Sprintf("$%d::text[]", i+1)
		alias[i] = fmt.Sprintf("c%d", i)
		sel[i] = fmt.Sprintf("c%d::%s", i, t.types[i])
	}
	sql := fmt.Sprintf("INSERT INTO %s (%s) SELECT %s FROM unnest(%s) AS u(%s)",
		t.name, strings.Join(t.cols, ", "), strings.Join(sel, ", "), strings.Join(params, ", "), strings.Join(alias, ", "))
	for start := 0; start < len(t.rows); start += bulkChunk {
		end := min(start+bulkChunk, len(t.rows))
		args := make([]any, len(t.cols))
		for c := range t.cols {
			col := make([]*string, end-start)
			for r := start; r < end; r++ {
				col[r-start] = t.rows[r][c]
			}
			args[c] = col
		}
		if _, err := tx.Exec(ctx, sql, args...); err != nil {
			return fmt.Errorf("insert into %s: %w", t.name, err)
		}
	}
	t.rows = t.rows[:0]
	return nil
}

type seedUser struct {
	id                    uuid.UUID
	username, first, last string
}

type seedState struct {
	id        uuid.UUID
	stateType string
	name      string
	isDefault bool
}

type seedLabel struct {
	id          uuid.UUID
	name, color string
}

type seedProject struct {
	id      uuid.UUID
	key     string
	ws      int
	actors  []uuid.UUID
	states  []seedState
	labels  []seedLabel
	cycles  []uuid.UUID
	modules []uuid.UUID
	weight  float64
	tasks   int
}

type genEvent struct {
	at       time.Time
	typ      activity.ActivityType
	actor    uuid.UUID
	field    *string
	old, new any
}

type genTask struct {
	id      uuid.UUID
	num     int
	title   string
	created time.Time
	creator uuid.UUID
	events  []genEvent
}

type bulkGen struct {
	ctx     context.Context
	pool    *pgxpool.Pool
	client  *apiClient
	rng     *rand.Rand
	now     time.Time
	admin   uuid.UUID
	demo    uuid.UUID
	users   map[uuid.UUID]seedUser
	plain   []uuid.UUID
	wsIDs   []uuid.UUID
	wsUsers [][]uuid.UUID
	proj    []*seedProject
}

// seedBulk adds nTasks generated tasks plus every related entity on top of the curated seed.
func seedBulk(ctx context.Context, pool *pgxpool.Pool, client *apiClient, nTasks int, adminID, demoID uuid.UUID) error {
	start := time.Now()
	g := &bulkGen{
		ctx:    ctx,
		pool:   pool,
		client: client,
		rng:    rand.New(rand.NewPCG(42, uint64(nTasks))),
		now:    time.Now().UTC().Truncate(time.Microsecond),
		admin:  adminID,
		demo:   demoID,
	}
	fmt.Printf("\nBulk seeding %d tasks...\n", nTasks)

	steps := []struct {
		name string
		fn   func(int) error
	}{
		{"users", g.seedUsers},
		{"workspaces", g.seedWorkspaces},
		{"projects", g.seedProjects},
		{"project config (templates, workflows, cycles, modules, views)", g.seedProjectConfig},
		{"tasks and related rows", g.seedTasks},
	}
	for _, s := range steps {
		t := time.Now()
		fmt.Printf("  %s...\n", s.name)
		if err := s.fn(nTasks); err != nil {
			return fmt.Errorf("%s: %w", s.name, err)
		}
		fmt.Printf("    done in %s\n", time.Since(t).Round(time.Millisecond))
	}
	if _, err := pool.Exec(ctx, "ANALYZE"); err != nil {
		return fmt.Errorf("analyze: %w", err)
	}
	fmt.Printf("Bulk seed finished in %s\n", time.Since(start).Round(time.Second))
	return nil
}

func (g *bulkGen) pick(ids []uuid.UUID) uuid.UUID {
	return ids[g.rng.IntN(len(ids))]
}

func (g *bulkGen) pickStr(s []string) string {
	return s[g.rng.IntN(len(s))]
}

// sample returns up to k distinct ids.
func (g *bulkGen) sample(ids []uuid.UUID, k int) []uuid.UUID {
	k = min(k, len(ids))
	out := make([]uuid.UUID, 0, k)
	for _, i := range g.rng.Perm(len(ids))[:k] {
		out = append(out, ids[i])
	}
	return out
}

func (g *bulkGen) between(a, b time.Time) time.Time {
	if !b.After(a) {
		return a
	}
	return a.Add(time.Duration(g.rng.Int64N(int64(b.Sub(a))))).Truncate(time.Microsecond)
}

func (g *bulkGen) daysAgo(maxDays int) time.Time {
	return g.between(g.now.Add(-time.Duration(maxDays)*24*time.Hour), g.now.Add(-time.Hour))
}

// weighted returns an index into weights.
func (g *bulkGen) weighted(weights []int) int {
	total := 0
	for _, w := range weights {
		total += w
	}
	n := g.rng.IntN(total)
	for i, w := range weights {
		if n < w {
			return i
		}
		n -= w
	}
	return len(weights) - 1
}

func (g *bulkGen) api(method, path string, body, out any) error {
	resp, err := g.client.do(method, path, body)
	if err != nil {
		return fmt.Errorf("%s %s: %w", method, path, err)
	}
	if out == nil {
		err = discardBody(resp)
	} else {
		err = decodeJSON(resp, out)
	}
	if err != nil {
		return fmt.Errorf("%s %s: %w", method, path, err)
	}
	return nil
}

func (g *bulkGen) tx(fn func(pgx.Tx) error) error {
	return pgx.BeginFunc(g.ctx, g.pool, fn)
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

func (g *bulkGen) seedUsers(nTasks int) error {
	nUsers := max(20, nTasks/100)
	hash, err := auth.HashPassword("user123")
	if err != nil {
		return err
	}
	users := newBulkTable("users", "id:uuid", "username:text", "email:text", "password_hash:text",
		"first_name:text", "last_name:text", "user_type:user_type", "created_at:timestamptz", "updated_at:timestamptz")
	for i := range nUsers {
		first, last := g.pickStr(seedFirstNames), g.pickStr(seedLastNames)
		username := fmt.Sprintf("%s.%s%d", strings.ToLower(first), strings.ToLower(last), i+1)
		created := g.daysAgo(500)
		users.add(uuid.New(), username, username+"@example.com", hash, first, last, "user", created, created)
	}
	if err := g.tx(func(tx pgx.Tx) error { return users.flush(g.ctx, tx) }); err != nil {
		return err
	}

	rows, err := g.pool.Query(g.ctx, `SELECT id, username, first_name, last_name FROM users`)
	if err != nil {
		return err
	}
	defer rows.Close()
	g.users = map[uuid.UUID]seedUser{}
	for rows.Next() {
		var u seedUser
		if err := rows.Scan(&u.id, &u.username, &u.first, &u.last); err != nil {
			return err
		}
		g.users[u.id] = u
		if u.id != g.admin && u.id != g.demo {
			g.plain = append(g.plain, u.id)
		}
	}
	sort.Slice(g.plain, func(i, j int) bool { return g.plain[i].String() < g.plain[j].String() })
	return rows.Err()
}

func (g *bulkGen) seedWorkspaces(nTasks int) error {
	nWS := min(max(nTasks/10000, 1), len(seedWorkspaces))
	for i := range nWS {
		w := seedWorkspaces[i]
		var created struct {
			ID uuid.UUID `json:"id"`
		}
		if err := g.api("POST", "/api/v1/workspaces", map[string]string{
			"workspace_key": w[0], "name": w[1], "description": w[2],
		}, &created); err != nil {
			return err
		}
		g.wsIDs = append(g.wsIDs, created.ID)
	}

	g.wsUsers = make([][]uuid.UUID, nWS)
	members := newBulkTable("workspace_members", "workspace_id:uuid", "user_id:uuid", "joined_at:timestamptz")
	for _, u := range g.plain {
		for _, ws := range g.rng.Perm(nWS)[:min(1+g.rng.IntN(3), nWS)] {
			g.wsUsers[ws] = append(g.wsUsers[ws], u)
			members.add(g.wsIDs[ws], u, g.daysAgo(400))
		}
	}
	if g.demo != uuid.Nil {
		for _, id := range g.wsIDs {
			members.add(id, g.demo, g.daysAgo(400))
		}
	}
	return g.tx(func(tx pgx.Tx) error { return members.flush(g.ctx, tx) })
}

func (g *bulkGen) seedProjects(nTasks int) error {
	nProj := min(max(nTasks/1000, 3), 100)
	nWS := len(g.wsIDs)
	members := newBulkTable("project_members", "project_id:uuid", "user_id:uuid", "role:project_role", "joined_at:timestamptz")
	labels := newBulkTable("project_labels", "id:uuid", "project_id:uuid", "name:text", "color:text", "created_at:timestamptz")

	totalWeight := 0.0
	for i := range nProj {
		ws := i % nWS
		key := fmt.Sprintf("%s%d", seedWorkspaces[ws][0], i/nWS+1)
		name := fmt.Sprintf("%s %s", seedWorkspaces[ws][1], seedProjectThemes[(i/nWS)%len(seedProjectThemes)])
		var created struct {
			ID uuid.UUID `json:"id"`
		}
		if err := g.api("POST", "/api/v1/projects", map[string]string{
			"project_key":  key,
			"name":         name,
			"description":  fmt.Sprintf("Approvals and requests for %s.", strings.ToLower(name)),
			"workspace_id": g.wsIDs[ws].String(),
		}, &created); err != nil {
			return err
		}

		p := &seedProject{id: created.ID, key: key, ws: ws, actors: []uuid.UUID{g.admin}}
		p.weight = 1 / math.Pow(float64(i+1), 0.7)
		totalWeight += p.weight

		pool := g.wsUsers[ws]
		for _, u := range g.sample(pool, 15+g.rng.IntN(50)) {
			role := []string{"admin", "member", "member", "member", "member", "member", "member", "member", "guest", "guest"}[g.rng.IntN(10)]
			members.add(p.id, u, role, g.daysAgo(400))
			if role != "guest" {
				p.actors = append(p.actors, u)
			}
		}
		if g.demo != uuid.Nil {
			members.add(p.id, g.demo, "admin", g.daysAgo(400))
			p.actors = append(p.actors, g.demo)
		}
		for _, l := range seedLabelDefs {
			id := uuid.New()
			labels.add(id, p.id, l[0], l[1], g.daysAgo(400))
			p.labels = append(p.labels, seedLabel{id: id, name: l[0], color: l[1]})
		}
		g.proj = append(g.proj, p)
	}

	assigned := 0
	for _, p := range g.proj {
		p.tasks = max(1, int(float64(nTasks)*p.weight/totalWeight))
		assigned += p.tasks
	}
	g.proj[0].tasks += max(0, nTasks-assigned)

	if err := g.tx(func(tx pgx.Tx) error {
		if err := members.flush(g.ctx, tx); err != nil {
			return err
		}
		return labels.flush(g.ctx, tx)
	}); err != nil {
		return err
	}

	ids := make([]uuid.UUID, len(g.proj))
	for i, p := range g.proj {
		ids[i] = p.id
	}
	old := g.now.Add(-400 * 24 * time.Hour)
	if _, err := g.pool.Exec(g.ctx, `UPDATE projects SET created_at = $1, updated_at = $1 WHERE id = ANY($2)`, old, ids); err != nil {
		return err
	}
	_, err := g.pool.Exec(g.ctx, `UPDATE workspaces SET created_at = $1, updated_at = $1 WHERE id = ANY($2)`, old, g.wsIDs)
	return err
}

func (g *bulkGen) seedProjectConfig(int) error {
	byID := map[uuid.UUID]*seedProject{}
	for _, p := range g.proj {
		byID[p.id] = p
	}
	rows, err := g.pool.Query(g.ctx, `SELECT id, project_id, state_type, name, is_default FROM project_states ORDER BY project_id, position`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var s seedState
		var pid uuid.UUID
		if err := rows.Scan(&s.id, &pid, &s.stateType, &s.name, &s.isDefault); err != nil {
			rows.Close()
			return err
		}
		if p := byID[pid]; p != nil {
			p.states = append(p.states, s)
		}
	}
	rows.Close()

	monday := g.now.Truncate(24 * time.Hour)
	for monday.Weekday() != time.Monday {
		monday = monday.Add(-24 * time.Hour)
	}

	for i, p := range g.proj {
		base := "/api/v1/projects/" + p.key
		for _, t := range seedTemplates {
			if err := g.api("POST", base+"/templates", t, nil); err != nil {
				return err
			}
		}
		if i%2 == 0 {
			if err := g.api("PATCH", base, map[string]bool{"require_template": true}, nil); err != nil {
				return err
			}
		}
		if i%3 == 0 {
			if err := g.api("PUT", base+"/workflow", g.workflowFor(p), nil); err != nil {
				return err
			}
			if err := g.api("PUT", base+"/workflow/enabled", map[string]bool{"enabled": true}, nil); err != nil {
				return err
			}
		}
		for c := range 4 {
			start := monday.AddDate(0, 0, (c-2)*14)
			if err := g.api("POST", base+"/cycles", map[string]string{
				"title":      fmt.Sprintf("Sprint %d", c+1),
				"start_date": start.Format("2006-01-02"),
				"end_date":   start.AddDate(0, 0, 13).Format("2006-01-02"),
			}, nil); err != nil {
				return err
			}
		}
		for m, title := range seedModules[:3] {
			members := make([]string, 0, 3)
			for _, u := range g.sample(p.actors, 3) {
				members = append(members, u.String())
			}
			start := g.now.AddDate(0, -3+m, 0).Format("2006-01-02")
			end := g.now.AddDate(0, m, 0).Format("2006-01-02")
			if err := g.api("POST", base+"/modules", map[string]any{
				"title":      title,
				"status":     seedModuleStatuses[(i+m)%len(seedModuleStatuses)],
				"start_date": start,
				"end_date":   end,
				"lead_id":    members[0],
				"member_ids": members,
			}, nil); err != nil {
				return err
			}
		}
		for _, v := range seedViews {
			if err := g.api("POST", base+"/views", v, nil); err != nil {
				return err
			}
		}
	}

	for _, q := range []struct {
		sql string
		set func(*seedProject, uuid.UUID)
	}{
		{`SELECT id, project_id FROM cycles WHERE deleted_at IS NULL`, func(p *seedProject, id uuid.UUID) { p.cycles = append(p.cycles, id) }},
		{`SELECT id, project_id FROM modules WHERE deleted_at IS NULL`, func(p *seedProject, id uuid.UUID) { p.modules = append(p.modules, id) }},
	} {
		rows, err := g.pool.Query(g.ctx, q.sql)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id, pid uuid.UUID
			if err := rows.Scan(&id, &pid); err != nil {
				rows.Close()
				return err
			}
			if p := byID[pid]; p != nil {
				q.set(p, id)
			}
		}
		rows.Close()
	}
	return nil
}

var workflowLayout = map[string][2]float64{
	"Backlog": {0, 0}, "Todo": {240, 0}, "Approval Pending": {480, 0}, "In Progress": {720, 0},
	"Testing": {960, 0}, "Done": {1200, 0}, "Cancelled": {360, 220}, "Blocked": {720, 220},
}

// workflowFor builds an approval flow over the default states: admin approves or rejects,
// assignees do the work, the creator verifies and can reopen.
func (g *bulkGen) workflowFor(p *seedProject) map[string]any {
	byName := map[string]seedState{}
	states := make([]map[string]any, len(p.states))
	for i, s := range p.states {
		byName[s.name] = s
		pos, ok := workflowLayout[s.name]
		if !ok {
			pos = [2]float64{float64(i * 240), 440}
		}
		add := []uuid.UUID{}
		if s.name == "Approval Pending" {
			add = []uuid.UUID{g.admin}
		}
		states[i] = map[string]any{
			"state_id": s.id, "is_entry": s.isDefault, "pos_x": pos[0], "pos_y": pos[1],
			"add_assignees": add, "remove_assignees": []uuid.UUID{},
		}
	}
	type edge struct {
		from, to           string
		assignees, creator bool
		admin              bool
	}
	edges := []edge{
		{"Backlog", "Todo", true, true, false},
		{"Backlog", "Approval Pending", true, true, false},
		{"Todo", "Approval Pending", true, true, false},
		{"Approval Pending", "In Progress", false, false, true},
		{"Approval Pending", "Cancelled", false, false, true},
		{"In Progress", "Blocked", true, false, false},
		{"Blocked", "In Progress", true, false, false},
		{"In Progress", "Testing", true, false, false},
		{"Testing", "In Progress", true, true, false},
		{"Testing", "Done", false, true, true},
		{"Done", "In Progress", false, true, false},
		{"Backlog", "Cancelled", false, true, true},
		{"Todo", "Cancelled", false, true, true},
		{"Blocked", "Cancelled", false, true, true},
	}
	var transitions []map[string]any
	for _, e := range edges {
		from, ok1 := byName[e.from]
		to, ok2 := byName[e.to]
		if !ok1 || !ok2 {
			continue
		}
		movers := []uuid.UUID{}
		if e.admin {
			movers = []uuid.UUID{g.admin}
		}
		transitions = append(transitions, map[string]any{"from_state_id": from.id, "to_state_id": to.id,
			"allow_assignees": e.assignees, "allow_creator": e.creator, "mover_ids": movers})
	}
	return map[string]any{"states": states, "transitions": transitions}
}

type bulkTables struct {
	tasks, assignees, labels, followers, blockers, comments, activity,
	cycleTasks, moduleTasks, uploads, attachments, notifications *bulkTable
}

func newBulkTables() *bulkTables {
	return &bulkTables{
		tasks: newBulkTable("tasks", "id:uuid", "project_id:uuid", "task_number:int", "title:text", "description:text",
			"state_id:uuid", "priority:int", "created_by:uuid", "created_at:timestamptz", "updated_at:timestamptz",
			"start_date:timestamptz", "due_date:timestamptz", "parent_task_id:uuid"),
		assignees:  newBulkTable("task_assignees", "task_id:uuid", "user_id:uuid", "assigned_at:timestamptz", "assigned_by:uuid"),
		labels:     newBulkTable("task_labels", "task_id:uuid", "label_id:uuid", "added_at:timestamptz", "added_by:uuid"),
		followers:  newBulkTable("task_followers", "task_id:uuid", "user_id:uuid", "followed_at:timestamptz"),
		blockers:   newBulkTable("task_blockers", "task_id:uuid", "blocker_task_id:uuid", "created_at:timestamptz"),
		comments:   newBulkTable("comments", "id:uuid", "task_id:uuid", "content:text", "created_by:uuid", "created_at:timestamptz", "updated_at:timestamptz"),
		activity: newBulkTable("activity_log", "task_id:uuid", "activity_type:activity_type", "actor_id:uuid", "field_name:text",
			"old_value:jsonb", "new_value:jsonb", "created_at:timestamptz", "checksum:text", "via:text", "checksum_version:smallint"),
		cycleTasks:  newBulkTable("cycle_tasks", "cycle_id:uuid", "task_id:uuid", "added_at:timestamptz", "added_by:uuid"),
		moduleTasks: newBulkTable("module_tasks", "module_id:uuid", "task_id:uuid", "added_at:timestamptz", "added_by:uuid"),
		uploads: newBulkTable("uploads", "id:uuid", "filename:text", "stored_name:text", "mime_type:text", "size_bytes:bigint",
			"uploaded_by:uuid", "created_at:timestamptz"),
		attachments: newBulkTable("attachments", "upload_id:uuid", "entity_type:text", "entity_id:uuid", "created_by:uuid", "created_at:timestamptz"),
		notifications: newBulkTable("notifications", "recipient_id:uuid", "task_id:uuid", "activity_type:activity_type", "actor_id:uuid",
			"event_count:int", "read_at:timestamptz", "created_at:timestamptz", "updated_at:timestamptz", "comment_id:uuid",
			"emailed_at:timestamptz", "via:text"),
	}
}

func (b *bulkTables) flush(ctx context.Context, tx pgx.Tx) error {
	for _, t := range []*bulkTable{b.tasks, b.assignees, b.labels, b.followers, b.blockers, b.comments, b.activity,
		b.cycleTasks, b.moduleTasks, b.uploads, b.attachments, b.notifications} {
		if err := t.flush(ctx, tx); err != nil {
			return err
		}
	}
	return nil
}

func (g *bulkGen) seedTasks(nTasks int) error {
	return g.tx(func(tx pgx.Tx) error {
		b := newBulkTables()
		done := 0
		for _, p := range g.proj {
			g.genProject(p, b)
			if err := b.flush(g.ctx, tx); err != nil {
				return err
			}
			done += p.tasks
			fmt.Printf("    %s: %d tasks (%d/%d)\n", p.key, p.tasks, done, nTasks)
		}
		if err := g.genPages(tx); err != nil {
			return err
		}
		if err := g.genTokens(tx); err != nil {
			return err
		}
		return g.genAssistant(tx, nTasks)
	})
}

func (g *bulkGen) userRef(id uuid.UUID) map[string]any {
	u := g.users[id]
	return map[string]any{"user_id": id.String(), "username": u.username, "first_name": u.first, "last_name": u.last}
}

func (g *bulkGen) genProject(p *seedProject, b *bulkTables) {
	created := make([]time.Time, p.tasks)
	for i := range created {
		created[i] = g.daysAgo(365)
	}
	sort.Slice(created, func(i, j int) bool { return created[i].Before(created[j]) })

	def := p.states[0]
	byType := map[string][]seedState{}
	for _, s := range p.states {
		if s.isDefault {
			def = s
		}
		byType[s.stateType] = append(byType[s.stateType], s)
	}
	stateTypes := []string{"backlog", "unstarted", "started", "completed", "cancelled"}

	tasks := make([]*genTask, p.tasks)
	var topLevel []int
	for i := range tasks {
		t := &genTask{id: uuid.New(), num: i + 1, created: created[i], creator: g.pick(p.actors)}
		tasks[i] = t
		t.title = fmt.Sprintf("%s %s%s", g.pickStr(seedActions), g.pickStr(seedSystems), g.pickStr(seedSuffixes))
		desc := fmt.Sprintf("<p>%s %s</p>", g.pickStr(seedReasons), g.pickStr(seedDetails))
		priority := g.weighted([]int{25, 20, 30, 17, 8})

		var parent *uuid.UUID
		if len(topLevel) > 0 && g.rng.Float64() < 0.2 {
			parent = &tasks[topLevel[g.rng.IntN(len(topLevel))]].id
		} else {
			topLevel = append(topLevel, i)
		}

		age := g.now.Sub(t.created)
		typeWeights := []int{15, 25, 20, 30, 10}
		if age > 90*24*time.Hour {
			typeWeights = []int{5, 5, 5, 70, 15}
		}
		final := def
		if opts := byType[stateTypes[g.weighted(typeWeights)]]; len(opts) > 0 {
			final = opts[g.rng.IntN(len(opts))]
		}

		var startDate, dueDate *time.Time
		if g.rng.Float64() < 0.15 {
			s := t.created.Add(time.Duration(g.rng.IntN(7)) * 24 * time.Hour)
			startDate = &s
		}
		if g.rng.Float64() < 0.3 {
			d := t.created.Add(time.Duration(3+g.rng.IntN(60)) * 24 * time.Hour)
			dueDate = &d
		}

		t.events = append(t.events, genEvent{at: t.created, typ: activity.TaskCreated, actor: t.creator, new: map[string]any{
			"title": t.title, "description": desc, "state_id": def.id.String(), "priority": priority,
		}})
		step := t.created
		next := func() time.Time { step = step.Add(time.Microsecond); return step }

		assignees := g.sample(p.actors, g.weighted([]int{10, 30, 35, 25}))
		for _, a := range assignees {
			at := next()
			b.assignees.add(t.id, a, at, t.creator)
			t.events = append(t.events, genEvent{at: at, typ: activity.AssigneeAdded, actor: t.creator, new: g.userRef(a)})
		}
		for _, li := range g.rng.Perm(len(p.labels))[:g.weighted([]int{15, 35, 35, 15})] {
			l := p.labels[li]
			at := next()
			b.labels.add(t.id, l.id, at, t.creator)
			t.events = append(t.events, genEvent{at: at, typ: activity.LabelAdded, actor: t.creator, new: map[string]any{
				"label_id": l.id.String(), "name": l.name, "color": l.color,
			}})
		}

		horizon := t.created.Add(45 * 24 * time.Hour)
		if horizon.After(g.now) {
			horizon = g.now
		}
		movers := append([]uuid.UUID{t.creator}, assignees...)
		if final.id != def.id {
			t.events = append(t.events, genEvent{at: g.between(t.created, horizon), typ: activity.StateChanged, actor: g.pick(movers),
				old: map[string]any{"state_id": def.id.String(), "name": def.name},
				new: map[string]any{"state_id": final.id.String(), "name": final.name}})
		}

		for _, f := range g.sample(p.actors, g.rng.IntN(3)) {
			b.followers.add(t.id, f, g.between(t.created, horizon))
		}

		var lastComment *uuid.UUID
		var lastCommentAt time.Time
		var lastCommenter uuid.UUID
		commenters := append(movers, g.pick(p.actors))
		nComments := []int{0, 1, 2, 3, 4, 5, 8}[g.weighted([]int{25, 15, 15, 15, 12, 10, 8})]
		commentTimes := make([]time.Time, nComments)
		for c := range commentTimes {
			commentTimes[c] = g.between(t.created, horizon)
		}
		sort.Slice(commentTimes, func(i, j int) bool { return commentTimes[i].Before(commentTimes[j]) })
		for _, at := range commentTimes {
			id := uuid.New()
			author := g.pick(commenters)
			content := "<p>" + g.pickStr(seedComments) + "</p>"
			b.comments.add(id, t.id, content, author, at, at)
			t.events = append(t.events, genEvent{at: at, typ: activity.CommentCreated, actor: author, new: map[string]any{
				"comment_id": id.String(), "content": content,
			}})
			if g.rng.Float64() < 0.02 {
				g.genAttachment(b, "comment", id, author, at)
			}
			lastComment, lastCommentAt, lastCommenter = &id, at, author
		}

		if len(p.cycles) > 0 && g.rng.Float64() < 0.4 {
			b.cycleTasks.add(g.pick(p.cycles), t.id, t.created, t.creator)
		}
		if len(p.modules) > 0 && g.rng.Float64() < 0.3 {
			b.moduleTasks.add(g.pick(p.modules), t.id, t.created, t.creator)
		}
		if g.rng.Float64() < 0.05 {
			g.genAttachment(b, "task", t.id, t.creator, t.created)
		}

		for _, a := range assignees {
			if a != t.creator {
				g.genNotification(b, a, t.id, activity.AssigneeAdded, t.creator, 1, t.created, nil)
			}
		}
		if lastComment != nil {
			notified := map[uuid.UUID]bool{lastCommenter: true}
			for _, r := range append([]uuid.UUID{t.creator}, assignees...) {
				if !notified[r] {
					notified[r] = true
					g.genNotification(b, r, t.id, activity.CommentCreated, lastCommenter, nComments, lastCommentAt, lastComment)
				}
			}
		}

		b.tasks.add(t.id, p.id, t.num, t.title, desc, final.id, priority, t.creator, t.created, nil,
			startDate, dueDate, parent)
	}

	for i, t := range tasks {
		if i < 3 || g.rng.Float64() >= 0.1 {
			continue
		}
		seen := map[int]bool{}
		for range 1 + g.rng.IntN(2) {
			j := g.rng.IntN(i)
			if seen[j] {
				continue
			}
			seen[j] = true
			blocker := tasks[j]
			at := g.between(t.created, t.created.Add(48*time.Hour))
			if at.After(g.now) {
				at = g.now
			}
			b.blockers.add(t.id, blocker.id, at)
			blocked, blocking := "blocked_by", "blocking"
			t.events = append(t.events, genEvent{at: at, typ: activity.BlockerAdded, actor: t.creator, field: &blocked,
				new: map[string]any{"task_id": fmt.Sprintf("%s-%d", p.key, blocker.num), "title": blocker.title}})
			blocker.events = append(blocker.events, genEvent{at: at, typ: activity.BlockerAdded, actor: t.creator, field: &blocking,
				new: map[string]any{"task_id": fmt.Sprintf("%s-%d", p.key, t.num), "title": t.title}})
		}
	}

	// updated_at is only known once every event is placed, so it is patched into the buffered task rows.
	firstRow := len(b.tasks.rows) - len(tasks)
	for i, t := range tasks {
		last := g.chain(t, b)
		b.tasks.rows[firstRow+i][9] = bulkText(last)
	}
}

// chain orders a task's events, makes timestamps strictly increasing and writes the checksum chain.
func (g *bulkGen) chain(t *genTask, b *bulkTables) time.Time {
	sort.SliceStable(t.events, func(i, j int) bool { return t.events[i].at.Before(t.events[j].at) })
	prev := activity.SeedChecksum
	var last time.Time
	for i := range t.events {
		e := &t.events[i]
		if i > 0 && !e.at.After(last) {
			e.at = last.Add(time.Microsecond)
		}
		last = e.at
		var oldJSON, newJSON []byte
		if e.old != nil {
			oldJSON = mustJSON(e.old)
		}
		if e.new != nil {
			newJSON = mustJSON(e.new)
		}
		sum := activity.Checksum(auth.ViaWeb, prev, t.id, string(e.typ), e.actor, e.field, oldJSON, newJSON, e.at)
		b.activity.add(t.id, string(e.typ), e.actor, e.field, oldJSON, newJSON, e.at, sum, auth.ViaWeb, activity.ChecksumVersion)
		prev = sum
	}
	return last
}

func (g *bulkGen) genAttachment(b *bulkTables, entity string, entityID, by uuid.UUID, at time.Time) {
	f := seedFiles[g.rng.IntN(len(seedFiles))]
	id := uuid.New()
	b.uploads.add(id, f[0], seedUploadPrefix+id.String()+f[2], f[1], 20_000+g.rng.IntN(2_000_000), by, at)
	b.attachments.add(id, entity, entityID, by, at)
}

func (g *bulkGen) genNotification(b *bulkTables, to, task uuid.UUID, typ activity.ActivityType, actor uuid.UUID, count int, at time.Time, comment *uuid.UUID) {
	var readAt *time.Time
	if g.rng.Float64() < 0.6 {
		r := g.between(at, g.now)
		readAt = &r
	}
	b.notifications.add(to, task, string(typ), actor, count, readAt, at, at, comment, at, auth.ViaWeb)
}

func (g *bulkGen) genPages(tx pgx.Tx) error {
	pages := newBulkTable("pages", "project_id:uuid", "page_number:int", "title:text", "content:text",
		"created_by:uuid", "created_at:timestamptz", "updated_at:timestamptz")
	for _, p := range g.proj {
		for n, title := range seedPageTitles {
			created := g.daysAgo(300)
			body := fmt.Sprintf("<h2>%s</h2><p>%s %s</p><ul><li>%s</li><li>%s</li></ul>",
				title, g.pickStr(seedReasons), g.pickStr(seedDetails), g.pickStr(seedComments), g.pickStr(seedComments))
			pages.add(p.id, n+1, title, body, g.pick(p.actors), created, g.between(created, g.now))
		}
	}
	return pages.flush(g.ctx, tx)
}

func (g *bulkGen) genTokens(tx pgx.Tx) error {
	tokens := newBulkTable("personal_access_tokens", "user_id:uuid", "name:text", "token_hash:text",
		"expires_at:timestamptz", "last_used_at:timestamptz", "created_at:timestamptz", "permissions:jsonb", "project_access:text")
	for _, u := range g.plain {
		for _, name := range seedTokenNames[:g.rng.IntN(len(seedTokenNames)+1)] {
			sum := sha256.Sum256([]byte(uuid.NewString()))
			created := g.daysAgo(300)
			var expires, used *time.Time
			if g.rng.Float64() < 0.5 {
				e := created.AddDate(0, 3, 0)
				expires = &e
			}
			if g.rng.Float64() < 0.7 {
				l := g.between(created, g.now)
				used = &l
			}
			level := []auth.PATLevel{auth.PATRead, auth.PATWrite}[g.rng.IntN(2)]
			perms := auth.PATPermissions{}
			for _, cat := range auth.PATCategories {
				perms[cat] = level
			}
			tokens.add(u, name, hex.EncodeToString(sum[:]), expires, used, created, mustJSON(perms.Strings()), auth.PATProjectAccessAll)
		}
	}
	return tokens.flush(g.ctx, tx)
}

func (g *bulkGen) genAssistant(tx pgx.Tx, nTasks int) error {
	convs := newBulkTable("assistant_conversations", "id:uuid", "user_id:uuid", "title:text", "created_at:timestamptz", "updated_at:timestamptz")
	msgs := newBulkTable("assistant_messages", "conversation_id:uuid", "role:text", "content:text", "created_at:timestamptz")
	for range max(10, nTasks/20) {
		id := uuid.New()
		at := g.daysAgo(200)
		turns := 1 + g.rng.IntN(5)
		title := ""
		for range turns {
			qa := seedAssistantQA[g.rng.IntN(len(seedAssistantQA))]
			if title == "" {
				title = qa[0]
			}
			at = at.Add(time.Duration(5+g.rng.IntN(120)) * time.Second)
			msgs.add(id, "user", qa[0], at)
			at = at.Add(time.Duration(2+g.rng.IntN(20)) * time.Second)
			msgs.add(id, "assistant", qa[1], at)
		}
		convs.add(id, g.pick(g.plain), title, at, at)
	}
	if err := convs.flush(g.ctx, tx); err != nil {
		return err
	}
	return msgs.flush(g.ctx, tx)
}

var seedFirstNames = []string{"Aarav", "Aditi", "Ananya", "Arjun", "Diya", "Farhan", "Ishaan", "Kavya", "Meera", "Neha",
	"Nikhil", "Priya", "Rahul", "Riya", "Rohan", "Sanya", "Siddharth", "Tara", "Varun", "Zoya",
	"Alex", "Jordan", "Sam", "Taylor", "Morgan", "Casey", "Jamie", "Riley", "Avery", "Quinn"}

var seedLastNames = []string{"Sharma", "Iyer", "Nair", "Reddy", "Kapoor", "Menon", "Gupta", "Rao", "Das", "Bose",
	"Patel", "Shah", "Khan", "Joshi", "Kulkarni", "Pillai", "Verma", "Mehta", "Chopra", "Banerjee",
	"Smith", "Garcia", "Chen", "Kim", "Silva", "Novak", "Okafor", "Larsen", "Rossi", "Tanaka"}

// workspace key, name, description
var seedWorkspaces = [][3]string{
	{"ENG", "Engineering", "Product engineering teams."},
	{"PLAT", "Platform", "Infrastructure, SRE and developer tooling."},
	{"DATA", "Data", "Analytics, warehousing and ML."},
	{"SEC", "Security", "Security engineering and compliance."},
	{"FIN", "Finance", "Budgets, procurement and vendor payments."},
	{"PPL", "People", "Hiring, onboarding and offboarding."},
	{"MKT", "Marketing", "Campaigns, tooling and agencies."},
	{"SUP", "Support", "Customer support tooling and escalations."},
	{"SALES", "Sales", "CRM, deal desk and partner access."},
	{"LEGAL", "Legal", "Contracts, DPAs and policy reviews."},
}

var seedProjectThemes = []string{"Access Requests", "Vendor Onboarding", "Procurement", "Change Approvals", "Incident Follow-ups",
	"Audit Evidence", "License Renewals", "Budget Approvals", "Offboarding", "Policy Exceptions"}

// label name, color
var seedLabelDefs = [][2]string{
	{"Access", "#3B82F6"}, {"Finance", "#10B981"}, {"Compliance", "#8B5CF6"}, {"Urgent", "#EF4444"},
	{"Renewal", "#F59E0B"}, {"Revocation", "#6B7280"}, {"Vendor", "#EC4899"}, {"Hardware", "#14B8A6"},
}

var seedModules = []string{"Quarterly Access Review", "SOC 2 Readiness", "Cloud Cost Cleanup", "Onboarding Revamp"}

var seedModuleStatuses = []string{"backlog", "planned", "in_progress", "paused", "completed", "cancelled"}

var seedTemplates = []map[string]any{
	{
		"name":        "Access Request",
		"title":       "Access to ",
		"description": "",
		"fields": []map[string]any{
			{"key": "system", "label": "System", "type": "select", "required": true, "options": []string{"AWS", "GCP", "Postgres", "Snowflake", "GitHub", "Okta"}},
			{"key": "access_level", "label": "Access level", "type": "select", "required": true, "options": []string{"Read", "Write", "Admin"}},
			{"key": "justification", "label": "Justification", "type": "textarea", "required": true},
			{"key": "duration_days", "label": "Duration (days)", "type": "number", "required": false, "min": 1, "max": 365},
		},
		"default_priority": 2,
	},
	{
		"name":        "Purchase Request",
		"title":       "Purchase ",
		"description": "",
		"fields": []map[string]any{
			{"key": "vendor", "label": "Vendor", "type": "text", "required": true},
			{"key": "amount", "label": "Amount (INR)", "type": "number", "required": true, "min": 0},
			{"key": "budget_code", "label": "Budget code", "type": "text", "required": false},
		},
	},
}

var seedViews = []map[string]any{
	{"name": "High priority", "visibility": "shared", "filter_tree": map[string]any{"children": []any{
		map[string]any{"predicate": map[string]any{"field": "priority", "op": "in", "value": []int{3, 4}}},
	}}, "group_by": "state", "sort_by": "updated_at", "sort_dir": "desc", "default_tab": "tasks"},
	{"name": "Board by assignee", "visibility": "shared", "filter_tree": map[string]any{"children": []any{}},
		"group_by": "assignee", "sort_by": "priority", "sort_dir": "desc", "default_tab": "board"},
	{"name": "Recently created", "visibility": "private", "filter_tree": map[string]any{"children": []any{}},
		"group_by": "created_bucket", "sort_by": "created_at", "sort_dir": "desc", "default_tab": "tasks"},
}

var seedActions = []string{"Request read access to", "Request write access to", "Revoke access to", "Renew license for",
	"Rotate credentials for", "Provision", "Decommission", "Audit permissions on", "Upgrade", "Set up monitoring for",
	"Approve budget for", "Review vendor contract for", "Migrate", "Investigate alert on", "Onboard new hire to"}

var seedSystems = []string{"the production Postgres replica", "Snowflake", "the staging Kubernetes cluster", "AWS billing",
	"the GitHub org", "Grafana", "Vault", "the data warehouse", "Jira", "Okta", "the office VPN", "the analytics-raw S3 bucket",
	"Looker", "Sentry", "PagerDuty", "Figma", "the CI runners", "Redshift", "the CRM", "the Slack workspace"}

var seedSuffixes = []string{"", "", "", " for Q3 reporting", " for the payments team", " before the audit", " for the new region",
	" (temporary)", " for the contractor team", " ahead of launch"}

var seedReasons = []string{"Needed to unblock the quarterly close.", "The current setup expires at the end of the month.",
	"Requested by the team lead after the last incident review.", "Required for the upcoming compliance audit.",
	"The new hire starts on Monday and needs this on day one.", "Cost has grown 30% since last quarter.",
	"Security flagged this in the latest access review."}

var seedDetails = []string{"Scope is limited to the reporting schema.", "Access should auto-expire after 30 days.",
	"Manager approval is attached.", "No production writes are expected.", "Budget code is already allocated.",
	"Rollback plan is documented in the runbook.", "Vendor DPA is signed."}

var seedComments = []string{"Approved from my side.", "Can you confirm the duration needed?", "Looping in security for a quick review.",
	"This is blocked on the vendor contract.", "Done, please verify on your end.", "Moving this to next sprint.",
	"Is read-only enough for this?", "Budget approved by finance.", "Please attach the manager approval.",
	"Granted, access expires in 30 days.", "Duplicate of an earlier request, closing soon.", "Checked with the team, all good to go."}

// filename, mime type, extension
var seedFiles = [][3]string{
	{"screenshot.png", "image/png", ".png"}, {"approval.pdf", "application/pdf", ".pdf"},
	{"quote.pdf", "application/pdf", ".pdf"}, {"diagram.png", "image/png", ".png"}, {"export.csv", "text/csv", ".csv"},
}

var seedPageTitles = []string{"Runbook", "Access policy", "Onboarding checklist", "Vendor list", "Meeting notes"}

var seedTokenNames = []string{"CLI", "Claude MCP", "CI pipeline"}

// user message, assistant reply
var seedAssistantQA = [][2]string{
	{"What's blocking my open tasks?", "Two of your open tasks are blocked: one waits on a vendor contract and one on a pending access review."},
	{"Summarise this week's approvals", "12 requests were approved this week, mostly access requests. 3 are still waiting on finance."},
	{"Create a task to renew the Looker license", "I can create that task. Please approve the action to continue."},
	{"Which requests are overdue?", "4 requests are past their due date, the oldest by 9 days."},
	{"Who usually approves AWS access?", "Most AWS access requests in this project were moved to Done by the project admins."},
}
