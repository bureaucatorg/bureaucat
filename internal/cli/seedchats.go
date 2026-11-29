package cli

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"
	"time"

	"bereaucat/internal/assistant"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

var priorityNames = []string{"None", "Low", "Medium", "High", "Urgent"}

// chatSeed writes sample assistant conversations for the demo user. Read tool calls run
// against the real API so their stored output matches the data; replies are built from the DB.
type chatSeed struct {
	ctx    context.Context
	pool   *pgxpool.Pool
	client *apiClient
	demo   uuid.UUID
	admin  uuid.UUID
	conv   uuid.UUID
	at     time.Time
}

type chatTaskRow struct {
	key      string
	num      int
	title    string
	state    string
	priority int
	due      *time.Time
	assignee string
}

func (t chatTaskRow) link() string {
	return fmt.Sprintf("[%s-%d](/projects/%s/tasks/%d)", t.key, t.num, t.key, t.num)
}

func seedShowcaseChats(ctx context.Context, pool *pgxpool.Pool, client *apiClient, demoEmail, demoPassword string, demoID, adminID uuid.UUID) error {
	resp, err := client.post("/api/v1/signin", map[string]string{"identifier": demoEmail, "password": demoPassword})
	if err != nil {
		return err
	}
	var auth signinResponse
	if err := decodeJSON(resp, &auth); err != nil {
		return fmt.Errorf("sign in as demo user: %w", err)
	}
	s := &chatSeed{
		ctx:    ctx,
		pool:   pool,
		client: &apiClient{baseURL: client.baseURL, http: client.http, token: auth.AccessToken},
		demo:   demoID,
		admin:  adminID,
		at:     time.Now().UTC().Add(-6 * time.Hour),
	}
	for _, chat := range []func() error{s.chatRejectedDelete, s.chatWorkflowProposal, s.chatCreateTask, s.chatOpenRequests, s.chatMyTasks} {
		if err := chat(); err != nil {
			return err
		}
	}
	return nil
}

func (s *chatSeed) tick(d time.Duration) time.Time {
	s.at = s.at.Add(d)
	return s.at
}

func (s *chatSeed) start(title string) error {
	s.conv = uuid.New()
	at := s.tick(17 * time.Minute)
	_, err := s.pool.Exec(s.ctx, `INSERT INTO assistant_conversations (id, user_id, title, created_at, updated_at) VALUES ($1, $2, $3, $4, $4)`,
		s.conv, s.demo, title, at)
	return err
}

func (s *chatSeed) finish() error {
	_, err := s.pool.Exec(s.ctx, `UPDATE assistant_conversations SET updated_at = $2 WHERE id = $1`, s.conv, s.at)
	return err
}

func (s *chatSeed) message(role, content string, calls []assistant.ToolCall, callID, toolName string) error {
	if calls == nil {
		calls = []assistant.ToolCall{}
	}
	_, err := s.pool.Exec(s.ctx, `INSERT INTO assistant_messages (conversation_id, role, content, tool_calls, tool_call_id, tool_name, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`, s.conv, role, content, mustJSON(calls), callID, toolName, s.tick(3*time.Second))
	return err
}

func (s *chatSeed) user(text string) error {
	return s.message("user", text, nil, "", "")
}

func newCallID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return "call_" + hex.EncodeToString(b)
}

func toolCall(name string, args map[string]any) assistant.ToolCall {
	return assistant.ToolCall{ID: newCallID(), Name: name, Args: mustJSON(args)}
}

// read stores an assistant turn that calls one read tool, with the tool's real output.
func (s *chatSeed) read(text, name string, args map[string]any) error {
	var tool *assistant.Tool
	for _, t := range assistant.Catalog() {
		if t.Name == name {
			tool = &t
			break
		}
	}
	if tool == nil {
		return fmt.Errorf("unknown tool %s", name)
	}
	target, _, err := tool.BuildRequest(args)
	if err != nil {
		return err
	}
	resp, err := s.client.get(target)
	if err != nil {
		return err
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	out := string(body)
	if len(out) > 16*1024 {
		out = out[:16*1024]
	}
	if resp.StatusCode >= 400 {
		out = fmt.Sprintf("HTTP %d: %s", resp.StatusCode, out)
	}
	call := toolCall(name, args)
	if err := s.message("assistant", text, []assistant.ToolCall{call}, "", ""); err != nil {
		return err
	}
	return s.message("tool", out, nil, call.ID, name)
}

// action stores a write the assistant proposed, as an approval card in the given state.
func (s *chatSeed) action(text, name string, args map[string]any, status, result string) error {
	call := toolCall(name, args)
	if err := s.message("assistant", text, []assistant.ToolCall{call}, "", ""); err != nil {
		return err
	}
	var resolved *time.Time
	if status != "pending" {
		r := s.tick(40 * time.Second)
		resolved = &r
	}
	if _, err := s.pool.Exec(s.ctx, `INSERT INTO assistant_actions (conversation_id, tool_call_id, tool_name, args, status, result, created_at, resolved_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`, s.conv, call.ID, name, mustJSON(args), status, result, s.at, resolved); err != nil {
		return err
	}
	if status == "pending" {
		return nil
	}
	return s.message("tool", result, nil, call.ID, name)
}

// write runs an approved write as the demo user and records the card with the real result.
func (s *chatSeed) write(text, name string, args map[string]any) (map[string]any, error) {
	var tool *assistant.Tool
	for _, t := range assistant.Catalog() {
		if t.Name == name {
			tool = &t
			break
		}
	}
	if tool == nil {
		return nil, fmt.Errorf("unknown tool %s", name)
	}
	target, body, err := tool.BuildRequest(args)
	if err != nil {
		return nil, err
	}
	resp, err := s.client.do(tool.Method, target, json.RawMessage(body))
	if err != nil {
		return nil, err
	}
	out, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("%s: HTTP %d: %s", name, resp.StatusCode, out)
	}
	var res map[string]any
	if err := json.Unmarshal(out, &res); err != nil {
		return nil, err
	}
	return res, s.action(text, name, args, "approved", string(out))
}

func (s *chatSeed) tasks(sql string, args ...any) ([]chatTaskRow, error) {
	rows, err := s.pool.Query(s.ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []chatTaskRow
	for rows.Next() {
		var t chatTaskRow
		if err := rows.Scan(&t.key, &t.num, &t.title, &t.state, &t.priority, &t.due, &t.assignee); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

const taskSQL = `SELECT p.project_key, t.task_number, t.title, s.name, t.priority, t.due_date,
	COALESCE((SELECT u.first_name || ' ' || u.last_name FROM task_assignees a JOIN users u ON u.id = a.user_id
		WHERE a.task_id = t.id ORDER BY u.first_name LIMIT 1), '')
	FROM tasks t JOIN projects p ON p.id = t.project_id JOIN project_states s ON s.id = t.state_id
	WHERE t.deleted_at IS NULL AND `

const openTaskSQL = taskSQL + `s.state_type NOT IN ('completed', 'cancelled') AND `

func cell(s string) string {
	return strings.ReplaceAll(s, "|", "/")
}

func priorityName(p int) string {
	return priorityNames[min(max(p, 0), 4)]
}

func daysLate(due time.Time, now time.Time) int {
	return int(now.Truncate(24*time.Hour).Sub(due.Truncate(24*time.Hour)).Hours() / 24)
}

func (s *chatSeed) dueText(due *time.Time) string {
	if due == nil {
		return "—"
	}
	if d := daysLate(*due, s.at); d > 0 {
		return fmt.Sprintf("%s · **%dd late**", due.Format("Jan 2"), d)
	}
	return due.Format("Jan 2")
}

var htmlTag = regexp.MustCompile(`<[^>]+>`)

func excerpt(s string, n int) string {
	s = strings.Join(strings.Fields(htmlTag.ReplaceAllString(s, " ")), " ")
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

func (s *chatSeed) chatMyTasks() error {
	open, err := s.tasks(openTaskSQL+`t.id IN (SELECT task_id FROM task_assignees WHERE user_id = $1)
		ORDER BY t.priority DESC, t.due_date NULLS LAST, t.task_number`, s.demo)
	if err != nil || len(open) == 0 {
		return err
	}
	if err := s.start("Can you list my tasks?"); err != nil {
		return err
	}
	if err := s.user("Can you list my tasks?"); err != nil {
		return err
	}
	if err := s.read("", "list_my_tasks", map[string]any{"per_page": 100}); err != nil {
		return err
	}

	var states []string
	byState := map[string][]chatTaskRow{}
	projects := map[string]bool{}
	var urgent int
	var overdue []chatTaskRow
	for _, t := range open {
		if byState[t.state] == nil {
			states = append(states, t.state)
		}
		byState[t.state] = append(byState[t.state], t)
		projects[t.key] = true
		if t.priority >= 3 {
			urgent++
		}
		if t.due != nil && daysLate(*t.due, s.at) > 0 {
			overdue = append(overdue, t)
		}
	}
	sort.SliceStable(states, func(i, j int) bool { return len(byState[states[i]]) > len(byState[states[j]]) })

	var b strings.Builder
	fmt.Fprintf(&b, "You have **%d open tasks** across **%d projects**. **%d** are High or Urgent", len(open), len(projects), urgent)
	if len(overdue) > 0 {
		fmt.Fprintf(&b, " and **%d** are past their due date", len(overdue))
	}
	b.WriteString(".\n\n")
	for _, st := range states[:min(3, len(states))] {
		rows := byState[st]
		fmt.Fprintf(&b, "#### %s (%d)\n\n| Task | Priority | Due |\n|---|---|---|\n", st, len(rows))
		for _, t := range rows[:min(6, len(rows))] {
			fmt.Fprintf(&b, "| %s %s | %s | %s |\n", t.link(), cell(t.title), priorityName(t.priority), s.dueText(t.due))
		}
		if len(rows) > 6 {
			fmt.Fprintf(&b, "\n…and %d more %s tasks.\n", len(rows)-6, st)
		}
		b.WriteString("\n")
	}
	if len(states) > 3 {
		rest := 0
		for _, st := range states[3:] {
			rest += len(byState[st])
		}
		fmt.Fprintf(&b, "The other %d are spread across %s.", rest, strings.Join(states[3:], ", "))
	}
	if err := s.message("assistant", b.String(), nil, "", ""); err != nil {
		return err
	}

	if err := s.user("Which of these are overdue?"); err != nil {
		return err
	}
	focus := open[0]
	if len(overdue) == 0 {
		if err := s.message("assistant", "None of them are overdue. The highest priority one is "+focus.link()+" "+focus.title+".", nil, "", ""); err != nil {
			return err
		}
	} else {
		sort.SliceStable(overdue, func(i, j int) bool { return overdue[i].due.Before(*overdue[j].due) })
		focus = overdue[0]
		b.Reset()
		fmt.Fprintf(&b, "**%d tasks** are overdue. The oldest, %s, is %d days late.\n\n| Task | State | Priority | Late by |\n|---|---|---|---|\n",
			len(overdue), focus.link(), daysLate(*focus.due, s.at))
		for _, t := range overdue[:min(8, len(overdue))] {
			fmt.Fprintf(&b, "| %s %s | %s | %s | %d days |\n", t.link(), cell(t.title), t.state, priorityName(t.priority), daysLate(*t.due, s.at))
		}
		if len(overdue) > 8 {
			fmt.Fprintf(&b, "\n…and %d more.", len(overdue)-8)
		}
		if err := s.message("assistant", b.String(), nil, "", ""); err != nil {
			return err
		}
	}

	if err := s.user(fmt.Sprintf("Summarize %s-%d for me.", focus.key, focus.num)); err != nil {
		return err
	}
	args := map[string]any{"project_key": focus.key, "task_number": focus.num}
	if err := s.read("", "get_task", args); err != nil {
		return err
	}
	if err := s.read("", "list_comments", args); err != nil {
		return err
	}
	summary, err := s.taskSummary(focus)
	if err != nil {
		return err
	}
	if err := s.message("assistant", summary, nil, "", ""); err != nil {
		return err
	}
	return s.finish()
}

func (s *chatSeed) taskSummary(t chatTaskRow) (string, error) {
	var id uuid.UUID
	var opened time.Time
	var creator string
	var assignees, labels *string
	if err := s.pool.QueryRow(s.ctx, `SELECT t.id, t.created_at, u.first_name || ' ' || u.last_name,
			(SELECT string_agg(au.first_name || ' ' || au.last_name, ', ' ORDER BY au.first_name)
				FROM task_assignees a JOIN users au ON au.id = a.user_id WHERE a.task_id = t.id),
			(SELECT string_agg(l.name, ', ' ORDER BY l.name)
				FROM task_labels tl JOIN project_labels l ON l.id = tl.label_id WHERE tl.task_id = t.id)
		FROM tasks t JOIN projects p ON p.id = t.project_id JOIN users u ON u.id = t.created_by
		WHERE p.project_key = $1 AND t.task_number = $2`, t.key, t.num).Scan(&id, &opened, &creator, &assignees, &labels); err != nil {
		return "", err
	}
	type comment struct {
		author, content string
		at              time.Time
	}
	rows, err := s.pool.Query(s.ctx, `SELECT u.first_name || ' ' || u.last_name, c.content, c.created_at
		FROM comments c JOIN users u ON u.id = c.created_by
		WHERE c.task_id = $1 AND c.deleted_at IS NULL ORDER BY c.created_at DESC LIMIT 3`, id)
	if err != nil {
		return "", err
	}
	var comments []comment
	for rows.Next() {
		var c comment
		if err := rows.Scan(&c.author, &c.content, &c.at); err != nil {
			rows.Close()
			return "", err
		}
		comments = append(comments, c)
	}
	rows.Close()
	var total int
	if err := s.pool.QueryRow(s.ctx, `SELECT count(*) FROM comments WHERE task_id = $1 AND deleted_at IS NULL`, id).Scan(&total); err != nil {
		return "", err
	}

	orNone := func(v *string) string {
		if v == nil {
			return "none"
		}
		return *v
	}
	var b strings.Builder
	fmt.Fprintf(&b, "**%s %s**\n\n", t.link(), t.title)
	fmt.Fprintf(&b, "- **State:** %s · **Priority:** %s · **Due:** %s\n", t.state, priorityName(t.priority), s.dueText(t.due))
	fmt.Fprintf(&b, "- **Assignees:** %s\n- **Labels:** %s\n", orNone(assignees), orNone(labels))
	fmt.Fprintf(&b, "- **Opened** by %s on %s\n\n", creator, opened.Format("Jan 2, 2006"))
	if total == 0 {
		b.WriteString("Nobody has commented on it yet.")
	} else {
		fmt.Fprintf(&b, "#### Latest discussion (%d comments)\n\n", total)
		for i := len(comments) - 1; i >= 0; i-- {
			c := comments[i]
			fmt.Fprintf(&b, "> %s\n>\n> — *%s, %s*\n\n", excerpt(c.content, 160), c.author, c.at.Format("Jan 2"))
		}
	}
	if t.due != nil && daysLate(*t.due, s.at) > 0 {
		fmt.Fprintf(&b, "\nIt's %d days past due. Want me to move the due date or leave a comment asking for an update?", daysLate(*t.due, s.at))
	}
	return b.String(), nil
}

func (s *chatSeed) chatOpenRequests() error {
	open, err := s.tasks(openTaskSQL + `p.project_key = 'INFRA' AND t.parent_task_id IS NULL ORDER BY t.priority DESC, t.task_number`)
	if err != nil || len(open) == 0 {
		return err
	}
	if err := s.start("Which INFRA requests are still open?"); err != nil {
		return err
	}
	if err := s.user("Which INFRA requests are still open?"); err != nil {
		return err
	}
	if err := s.read("", "list_tasks", map[string]any{"project_key": "INFRA", "sort_by": "priority", "sort_dir": "desc"}); err != nil {
		return err
	}
	var states []string
	count := map[string]int{}
	for _, t := range open {
		if count[t.state] == 0 {
			states = append(states, t.state)
		}
		count[t.state]++
	}
	var b strings.Builder
	fmt.Fprintf(&b, "**%d INFRA requests** are still open.\n\n| State | Open |\n|---|---|\n", len(open))
	for _, st := range states {
		fmt.Fprintf(&b, "| %s | %d |\n", st, count[st])
	}
	b.WriteString("\n#### Highest priority\n\n| Task | State | Priority | Assignee |\n|---|---|---|---|\n")
	for _, t := range open[:min(8, len(open))] {
		who := t.assignee
		if who == "" {
			who = "Unassigned"
		}
		fmt.Fprintf(&b, "| %s %s | %s | %s | %s |\n", t.link(), cell(t.title), t.state, priorityName(t.priority), who)
	}
	if err := s.message("assistant", b.String(), nil, "", ""); err != nil {
		return err
	}

	if err := s.user("Who has the most on their plate?"); err != nil {
		return err
	}
	if err := s.read("", "get_project_stats", map[string]any{"project_key": "INFRA"}); err != nil {
		return err
	}
	rows, err := s.pool.Query(s.ctx, `SELECT u.first_name || ' ' || u.last_name, count(*), count(*) FILTER (WHERE t.priority >= 3)
		FROM tasks t JOIN projects p ON p.id = t.project_id JOIN project_states s ON s.id = t.state_id
		JOIN task_assignees a ON a.task_id = t.id JOIN users u ON u.id = a.user_id
		WHERE p.project_key = 'INFRA' AND t.deleted_at IS NULL AND s.state_type NOT IN ('completed', 'cancelled')
		GROUP BY u.id, u.first_name, u.last_name ORDER BY 2 DESC, 3 DESC LIMIT 5`)
	if err != nil {
		return err
	}
	type load struct {
		name       string
		open, high int
	}
	var loads []load
	for rows.Next() {
		var l load
		if err := rows.Scan(&l.name, &l.open, &l.high); err != nil {
			rows.Close()
			return err
		}
		loads = append(loads, l)
	}
	rows.Close()
	if len(loads) == 0 {
		return s.finish()
	}
	b.Reset()
	fmt.Fprintf(&b, "**%s** has the most, with %d open tasks (%d High or Urgent).\n\n| Member | Open | High or Urgent |\n|---|---|---|\n",
		loads[0].name, loads[0].open, loads[0].high)
	for _, l := range loads {
		fmt.Fprintf(&b, "| %s | %d | %d |\n", l.name, l.open, l.high)
	}
	unassigned := 0
	for _, t := range open {
		if t.assignee == "" {
			unassigned++
		}
	}
	if unassigned > 0 {
		fmt.Fprintf(&b, "\n%d open requests have no assignee yet, so they're a good place to rebalance from.", unassigned)
	}
	if err := s.message("assistant", b.String(), nil, "", ""); err != nil {
		return err
	}
	return s.finish()
}

func (s *chatSeed) chatCreateTask() error {
	if err := s.start("Rotate staging Postgres credentials"); err != nil {
		return err
	}
	if err := s.user("Create a task in INFRA to rotate the staging Postgres credentials, high priority, due this Friday. Assign it to me."); err != nil {
		return err
	}
	due := s.at.Truncate(24 * time.Hour)
	for due.Weekday() != time.Friday || !due.After(s.at) {
		due = due.Add(24 * time.Hour)
	}
	parent, err := s.write("Here's the task. Approve it and I'll create it.", "create_task", map[string]any{
		"project_key": "INFRA",
		"title":       "Rotate staging Postgres credentials",
		"description": "Rotate the application and replication users on the staging Postgres cluster and update the secrets store.\n\n- Generate new passwords\n- Update the secrets store\n- Revoke the old credentials once services are healthy",
		"priority":    3,
		"due_date":    due.Format(time.RFC3339),
		"assignees":   []string{s.demo.String()},
	})
	if err != nil {
		return err
	}
	num, ok := parent["task_number"].(float64)
	if !ok {
		return fmt.Errorf("create_task: no task_number in response")
	}
	link := fmt.Sprintf("[INFRA-%d](/projects/INFRA/tasks/%d)", int(num), int(num))
	if err := s.message("assistant", fmt.Sprintf("Created %s **Rotate staging Postgres credentials**, High priority, due %s and assigned to you.", link, due.Format("Mon, Jan 2")), nil, "", ""); err != nil {
		return err
	}
	if err := s.user("Add a subtask for updating the app configs after the rotation."); err != nil {
		return err
	}
	child, err := s.write("I'll add it under "+link+" and assign it to you.", "create_task", map[string]any{
		"project_key":        "INFRA",
		"title":              "Update app configs with the new staging credentials",
		"parent_task_number": int(num),
		"assignees":          []string{s.demo.String()},
	})
	if err != nil {
		return err
	}
	sub, ok := child["task_number"].(float64)
	if !ok {
		return fmt.Errorf("create_task: no task_number in response")
	}
	if err := s.message("assistant", fmt.Sprintf("Added [INFRA-%d](/projects/INFRA/tasks/%d) as a subtask of %s.", int(sub), int(sub), link), nil, "", ""); err != nil {
		return err
	}
	return s.finish()
}

func (s *chatSeed) chatRejectedDelete() error {
	cancelled, err := s.tasks(taskSQL + `p.project_key = 'INFRA' AND s.state_type = 'cancelled' ORDER BY t.task_number LIMIT 1`)
	if err != nil || len(cancelled) == 0 {
		return err
	}
	t := cancelled[0]
	args := map[string]any{"project_key": t.key, "task_number": t.num}
	if err := s.start("Clean up the cancelled root access request"); err != nil {
		return err
	}
	if err := s.user("Clean up the cancelled root access request in INFRA, we don't need it anymore."); err != nil {
		return err
	}
	if err := s.read("", "get_task", args); err != nil {
		return err
	}
	if err := s.action(fmt.Sprintf("%s (%s) is cancelled. I'll delete it along with its comments and history.", t.link(), t.title),
		"delete_task", args, "rejected", "The user rejected this action."); err != nil {
		return err
	}
	if err := s.user("Actually keep it, we may need it for the audit trail."); err != nil {
		return err
	}
	if err := s.message("assistant", fmt.Sprintf("No problem, %s stays as it is. It's cancelled, so it won't show up in open task lists.", t.link()), nil, "", ""); err != nil {
		return err
	}
	return s.finish()
}

func (s *chatSeed) chatWorkflowProposal() error {
	rows, err := s.pool.Query(s.ctx, `SELECT s.id, s.name, s.is_default FROM project_states s JOIN projects p ON p.id = s.project_id
		WHERE p.project_key = 'SEC' ORDER BY s.position`)
	if err != nil {
		return err
	}
	type state struct {
		id        uuid.UUID
		name      string
		isDefault bool
	}
	var states []state
	for rows.Next() {
		var st state
		if err := rows.Scan(&st.id, &st.name, &st.isDefault); err != nil {
			rows.Close()
			return err
		}
		states = append(states, st)
	}
	rows.Close()
	if len(states) < 2 {
		return nil
	}

	cfgStates := make([]map[string]any, len(states))
	var transitions []map[string]any
	for i, st := range states {
		cfgStates[i] = map[string]any{"state_id": st.id, "is_entry": st.isDefault, "pos_x": float64(i * 240), "pos_y": 0.0,
			"add_assignees": []uuid.UUID{}, "remove_assignees": []uuid.UUID{}}
		if i == 0 {
			continue
		}
		prev := states[i-1]
		movers := []uuid.UUID{}
		if prev.name == "Approval Pending" {
			movers = []uuid.UUID{s.admin}
		}
		transitions = append(transitions,
			map[string]any{"from_state_id": prev.id, "to_state_id": st.id, "allow_assignees": false, "allow_creator": false, "mover_ids": movers},
			map[string]any{"from_state_id": st.id, "to_state_id": prev.id, "allow_assignees": false, "allow_creator": false, "mover_ids": []uuid.UUID{}})
	}
	cfg := map[string]any{"project_key": "SEC", "states": cfgStates, "transitions": transitions}

	if err := s.start("Add an approval step to the SEC workflow"); err != nil {
		return err
	}
	if err := s.user("Set up a workflow for SEC so only Ada can move requests out of Approval Pending."); err != nil {
		return err
	}
	if err := s.read("", "get_workflow", map[string]any{"project_key": "SEC"}); err != nil {
		return err
	}
	text := "SEC has no workflow yet. Here's a linear one following the existing states. Requests can move one step forward or back, " +
		"and only **Ada Lovelace** can move them out of **Approval Pending**. Review the changes below and approve to save it."
	if err := s.action(text, "save_workflow", cfg, "pending", ""); err != nil {
		return err
	}
	return s.finish()
}
