package store

import (
	"context"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Search settings live in the settings table under SearchSettingsKey.
const (
	SearchSettingsKey    = "search"
	DefaultTypoThreshold = 0.5
	MinTypoThreshold     = 0.1
	MaxTypoThreshold     = 0.9
	searchTSConfig       = "'english'::regconfig"
	snippetStart         = "\ue000"
	snippetStop          = "\ue001"
	headlineDelimiter    = " … "
	headlineOptions      = "StartSel=" + snippetStart + ", StopSel=" + snippetStop + ", MaxWords=24, MinWords=10, ShortWord=2, MaxFragments=2, FragmentDelimiter=\"" + headlineDelimiter + "\""
	titleHeadlineOptions = "StartSel=" + snippetStart + ", StopSel=" + snippetStop + ", HighlightAll=true"
	maxSearchQueryRunes  = 500
)

// SearchSettings is the admin-tunable search configuration.
type SearchSettings struct {
	TypoThreshold float64 `json:"typo_threshold"`
}

// LoadSearchSettings reads the search settings, falling back to defaults.
func LoadSearchSettings(ctx context.Context, q Querier) SearchSettings {
	s := SearchSettings{TypoThreshold: DefaultTypoThreshold}
	row, err := q.GetSetting(ctx, SearchSettingsKey)
	if err != nil {
		return s
	}
	if json.Unmarshal(row.Value, &s) != nil || s.TypoThreshold < MinTypoThreshold || s.TypoThreshold > MaxTypoThreshold {
		s.TypoThreshold = DefaultTypoThreshold
	}
	return s
}

// clampSearchText bounds the free text so one query can't make the planner chew on megabytes.
func clampSearchText(s string) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > maxSearchQueryRunes {
		s = string(r[:maxSearchQueryRunes])
	}
	return s
}

// splitWebsearch separates the words a document should contain from the `-excluded`
// ones, dropping quotes and OR so the rest can drive substring and typo matching.
func splitWebsearch(text string) (positive string, negated []string) {
	var pos []string
	for _, tok := range tokenizeSearch(text) {
		switch {
		case strings.EqualFold(tok, "or"):
		case len(tok) > 1 && tok[0] == '-':
			if w := strings.Trim(tok[1:], `"`); w != "" {
				negated = append(negated, w)
			}
		default:
			if w := strings.Trim(tok, `"`); w != "" {
				pos = append(pos, w)
			}
		}
	}
	return strings.Join(pos, " "), negated
}

// textArgs are the placeholders for one free-text term.
type textArgs struct {
	raw      string
	positive string
	like     string
	negated  string
}

func pushText(a *argBuffer, text string) textArgs {
	positive, negated := splitWebsearch(text)
	x := textArgs{raw: a.push(text)}
	if positive != "" {
		x.positive, x.like = a.push(positive), a.push(escapeLike(positive))
	}
	if len(negated) > 0 {
		x.negated = a.push(strings.Join(negated, " or "))
	}
	return x
}

func (x textArgs) tsquery() string {
	return "websearch_to_tsquery(" + searchTSConfig + ", " + x.raw + ")"
}

// fuzzy matches typos (trigram word similarity) and plain substrings in col.
func (x textArgs) fuzzy(col string) string {
	if x.positive == "" {
		return "FALSE"
	}
	return "(" + col + " %> " + x.positive + " OR " + col + " ILIKE '%' || " + x.like + " || '%' ESCAPE '\\')"
}

func (x textArgs) similarity(col string) string {
	if x.positive == "" {
		return "0"
	}
	return "word_similarity(" + x.positive + ", " + col + ")"
}

// excluded rules out documents whose own vector holds an -excluded word.
func (x textArgs) excluded(vector string) string {
	if x.negated == "" {
		return ""
	}
	return " AND NOT (" + vector + " @@ websearch_to_tsquery(" + searchTSConfig + ", " + x.negated + "))"
}

// taskTextMatch renders the free-text match over tasks aliased t joined to projects p:
// title/description FTS, fuzzy title, live comments, attachment filenames and the task key.
func taskTextMatch(a *argBuffer, text string) string {
	x := pushText(a, text)
	tq := x.tsquery()
	ors := []string{
		"t.search_vector @@ " + tq,
		x.fuzzy("t.title"),
		"t.id IN (SELECT sc.task_id FROM comments sc WHERE sc.deleted_at IS NULL AND sc.search_vector @@ " + tq + ")",
		"t.id IN (SELECT sa.entity_id FROM attachments sa JOIN uploads su ON su.id = sa.upload_id WHERE sa.entity_type = 'task' AND " + x.fuzzy("su.filename") + ")",
		"t.id IN (SELECT sc.task_id FROM attachments sa JOIN uploads su ON su.id = sa.upload_id JOIN comments sc ON sa.entity_type = 'comment' AND sa.entity_id = sc.id AND sc.deleted_at IS NULL WHERE " + x.fuzzy("su.filename") + ")",
	}
	if m := taskIDSearch.FindStringSubmatch(text); m != nil {
		num, _ := strconv.Atoi(m[2])
		idMatch := "t.task_number = " + a.push(int32(num))
		if m[1] != "" {
			idMatch = "(" + idMatch + " AND p.project_key = " + a.push(strings.ToUpper(m[1])) + ")"
		}
		ors = append(ors, idMatch)
	}
	return "((" + strings.Join(ors, " OR ") + ")" + x.excluded("t.search_vector") + ")"
}

// taskRank scores a matched task: key hits first, then title/description, comments and
// typo similarity; closed tasks keep half their score.
func taskRank(a *argBuffer, text string) string {
	positive, _ := splitWebsearch(text)
	x := textArgs{raw: a.push(text)}
	if positive != "" {
		x.positive = a.push(positive)
	}
	tq := x.tsquery()
	key := "FALSE"
	if m := taskIDSearch.FindStringSubmatch(text); m != nil {
		num, _ := strconv.Atoi(m[2])
		key = "t.task_number = " + a.push(int32(num))
		if m[1] != "" {
			key = "(" + key + " AND p.project_key = " + a.push(strings.ToUpper(m[1])) + ")"
		}
	}
	score := "(ts_rank_cd(t.search_vector, " + tq + ") * 4" +
		" + COALESCE((SELECT max(ts_rank_cd(sc.search_vector, " + tq + ")) FROM comments sc WHERE sc.task_id = t.id AND sc.deleted_at IS NULL AND sc.search_vector @@ " + tq + "), 0) * 2" +
		" + " + x.similarity("t.title") + ")"
	return "(CASE WHEN " + key + " THEN 100 ELSE 0 END + " + score +
		" * CASE WHEN ps.state_type IN ('completed', 'cancelled') THEN 0.5 ELSE 1 END)"
}

// searchContains backs the board's search box with the same engine as global search.
func searchContains(a *argBuffer, _ uuid.UUID, _ time.Time, v json.RawMessage) (string, error) {
	s, err := decodeString(v)
	if err != nil {
		return "", err
	}
	s = clampSearchText(s)
	if s == "" {
		return "TRUE", nil
	}
	return taskTextMatch(a, s), nil
}

// SearchTextFromTree returns the board search box text, if the tree has one.
func SearchTextFromTree(tree FilterTree) string {
	var parts []string
	for _, c := range tree.Children {
		if c.Predicate == nil || c.Predicate.Field != "search" || c.Predicate.Op != "contains" {
			continue
		}
		if s, err := decodeString(c.Predicate.Value); err == nil {
			if s = clampSearchText(s); s != "" {
				parts = append(parts, s)
			}
		}
	}
	return strings.Join(parts, " ")
}

// withSearchTx runs fn in a read-only transaction with the admin's typo threshold applied.
func withSearchTx(ctx context.Context, pool *pgxpool.Pool, fn func(tx pgx.Tx) error) error {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	threshold := LoadSearchSettings(ctx, New(tx)).TypoThreshold
	// word_similarity loads pg_trgm first: a local value set on its not-yet-loaded placeholder GUC can be lost on load.
	if _, err := tx.Exec(ctx, "SELECT word_similarity('', ''), set_config('pg_trgm.word_similarity_threshold', $1, true)", strconv.FormatFloat(threshold, 'f', 2, 64)); err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// SnippetPart is a run of snippet text; Match marks the words that matched the query.
type SnippetPart struct {
	Text  string `json:"text"`
	Match bool   `json:"match,omitempty"`
}

// splitHeadline turns ts_headline output with sentinel markers into plain-text parts.
func splitHeadline(s string) []SnippetPart {
	s = strings.Join(strings.Fields(s), " ")
	var parts []SnippetPart
	for s != "" {
		i := strings.Index(s, snippetStart)
		if i < 0 {
			parts = append(parts, SnippetPart{Text: s})
			break
		}
		if i > 0 {
			parts = append(parts, SnippetPart{Text: s[:i]})
		}
		s = s[i+len(snippetStart):]
		j := strings.Index(s, snippetStop)
		if j < 0 {
			parts = append(parts, SnippetPart{Text: s, Match: true})
			break
		}
		if j > 0 {
			parts = append(parts, SnippetPart{Text: s[:j], Match: true})
		}
		s = s[j+len(snippetStop):]
	}
	return parts
}

var headlineMarks = strings.NewReplacer(snippetStart, "", snippetStop, "")

// splitSnippet is splitHeadline for body text: ts_headline starts fragments at a word,
// so an "@" right before one in source (a mention) is put back.
func splitSnippet(headline, source string) []SnippetPart {
	src := strings.Join(strings.Fields(source), " ")
	frags := strings.Split(strings.Join(strings.Fields(headline), " "), headlineDelimiter)
	for i, f := range frags {
		plain := strings.TrimSpace(headlineMarks.Replace(f))
		if j := strings.Index(src, plain); plain != "" && j > 0 && src[j-1] == '@' {
			frags[i] = "@" + f
		}
	}
	return splitHeadline(strings.Join(frags, headlineDelimiter))
}

// TaskMatch says why a task matched: source is key, title, description, comment or attachment.
// Fuzzy is set when the title matched only by spelling similarity or substring, not a word.
type TaskMatch struct {
	Source        string        `json:"source"`
	Fuzzy         bool          `json:"fuzzy,omitempty"`
	Title         []SnippetPart `json:"title,omitempty"`
	Snippet       []SnippetPart `json:"snippet,omitempty"`
	CommentID     *uuid.UUID    `json:"comment_id,omitempty"`
	CommentAuthor *string       `json:"comment_author,omitempty"`
	Filename      *string       `json:"filename,omitempty"`
}

const taskMatchSQL = `SELECT t.id, t.task_number, p.project_key, t.title,
       t.search_vector @@ q.tq AS any_fts,
       to_tsvector(` + searchTSConfig + `, left(coalesce(t.title, ''), 2000)) @@ q.tq AS title_fts,
       ($5 <> '' AND (t.title %> $5 OR t.title ILIKE '%' || $3 || '%' ESCAPE '\')) AS title_fuzzy,
       CASE WHEN to_tsvector(` + searchTSConfig + `, left(coalesce(t.title, ''), 2000)) @@ q.tq
            THEN ts_headline(` + searchTSConfig + `, t.title, q.tq, $6) END AS title_headline,
       bd.headline, bd.body,
       bc.id, bc.headline, bc.body, bc.username, bc.first_name, bc.last_name,
       ba.filename
FROM tasks t
JOIN projects p ON p.id = t.project_id
CROSS JOIN (SELECT websearch_to_tsquery(` + searchTSConfig + `, $2) AS tq) q
LEFT JOIN LATERAL (
    SELECT ts_headline(` + searchTSConfig + `, b.body, q.tq, $4) AS headline, b.body
    FROM (SELECT bureaucat_search_text(concat(t.template_html, t.description)) AS body) b
    WHERE to_tsvector(` + searchTSConfig + `, b.body) @@ q.tq
) bd ON TRUE
LEFT JOIN LATERAL (
    SELECT c.id, ts_headline(` + searchTSConfig + `, b.body, q.tq, $4) AS headline, b.body,
           u.username, u.first_name, u.last_name
    FROM comments c JOIN users u ON u.id = c.created_by
    CROSS JOIN LATERAL (SELECT bureaucat_search_text(c.content) AS body) b
    WHERE c.task_id = t.id AND c.deleted_at IS NULL AND c.search_vector @@ q.tq
    ORDER BY ts_rank_cd(c.search_vector, q.tq) DESC, c.created_at DESC
    LIMIT 1
) bc ON TRUE
LEFT JOIN LATERAL (
    SELECT su.filename
    FROM attachments sa JOIN uploads su ON su.id = sa.upload_id
    LEFT JOIN comments sc ON sa.entity_type = 'comment' AND sa.entity_id = sc.id AND sc.deleted_at IS NULL
    WHERE ((sa.entity_type = 'task' AND sa.entity_id = t.id) OR sc.task_id = t.id)
      AND $5 <> '' AND (su.filename %> $5 OR su.filename ILIKE '%' || $3 || '%' ESCAPE '\')
    ORDER BY word_similarity($5, su.filename) DESC
    LIMIT 1
) ba ON TRUE
WHERE t.id = ANY($1::uuid[])`

// taskMatches explains, for each task id, which part of it matched text.
func taskMatches(ctx context.Context, db DBTX, ids []uuid.UUID, text string) (map[uuid.UUID]TaskMatch, error) {
	out := make(map[uuid.UUID]TaskMatch, len(ids))
	if len(ids) == 0 || text == "" {
		return out, nil
	}
	positive, _ := splitWebsearch(text)
	rows, err := db.Query(ctx, taskMatchSQL, ids, text, escapeLike(positive), headlineOptions, positive, titleHeadlineOptions)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	keyMatch := taskIDSearch.FindStringSubmatch(text)
	for rows.Next() {
		var (
			id                          uuid.UUID
			num                         int32
			projectKey, title           string
			anyFTS, titleFTS, titleFuzz bool
			titleHL                     pgtype.Text
			descHL, descBody            pgtype.Text
			commentID                   pgtype.UUID
			commentHL, commentBody      pgtype.Text
			username, first, last       pgtype.Text
			filename                    pgtype.Text
		)
		if err := rows.Scan(&id, &num, &projectKey, &title, &anyFTS, &titleFTS, &titleFuzz, &titleHL, &descHL, &descBody,
			&commentID, &commentHL, &commentBody, &username, &first, &last, &filename); err != nil {
			return nil, err
		}
		m := TaskMatch{Source: "title"}
		switch {
		case keyMatch != nil && strconv.Itoa(int(num)) == strings.TrimLeft(keyMatch[2], "0") && (keyMatch[1] == "" || strings.EqualFold(keyMatch[1], projectKey)):
			m.Source = "key"
		case titleFTS && titleHL.Valid:
			m.Title = splitHeadline(titleHL.String)
		case titleFuzz:
			m.Fuzzy = true
			m.Title = highlightSimilarWords(title, positive)
		case descHL.Valid:
			m.Source = "description"
			m.Snippet = splitSnippet(descHL.String, descBody.String)
		case commentID.Valid:
			cid := uuid.UUID(commentID.Bytes)
			author := strings.TrimSpace(first.String + " " + last.String)
			if author == "" {
				author = username.String
			}
			m.Source = "comment"
			m.CommentID = &cid
			m.CommentAuthor = &author
			m.Snippet = splitSnippet(commentHL.String, commentBody.String)
		case filename.Valid:
			m.Source = "attachment"
			m.Filename = &filename.String
			m.Snippet = []SnippetPart{{Text: filename.String, Match: true}}
		}
		out[id] = m
	}
	return out, rows.Err()
}

// highlightSimilarWords marks the words of title that contain a query word or are spelled
// like one, approximating which words a trigram or substring match hit.
func highlightSimilarWords(title, query string) []SnippetPart {
	words := strings.Fields(strings.ToLower(query))
	var parts []SnippetPart
	last := 0
	for _, loc := range wordPattern.FindAllStringIndex(title, -1) {
		w := strings.ToLower(title[loc[0]:loc[1]])
		hit := false
		for _, q := range words {
			if strings.Contains(w, q) || (len([]rune(w)) >= 3 && strings.Contains(q, w)) || trigramSimilarity(w, q) >= 0.3 {
				hit = true
				break
			}
		}
		if !hit {
			continue
		}
		if loc[0] > last {
			parts = append(parts, SnippetPart{Text: title[last:loc[0]]})
		}
		parts = append(parts, SnippetPart{Text: title[loc[0]:loc[1]], Match: true})
		last = loc[1]
	}
	if last < len(title) {
		parts = append(parts, SnippetPart{Text: title[last:]})
	}
	return parts
}

var wordPattern = regexp.MustCompile(`[\p{L}\p{N}]+`)

func trigramSet(w string) map[string]bool {
	r := []rune("  " + w + " ")
	set := make(map[string]bool, len(r))
	for i := 0; i+3 <= len(r); i++ {
		set[string(r[i:i+3])] = true
	}
	return set
}

func trigramSimilarity(a, b string) float64 {
	ta, tb := trigramSet(a), trigramSet(b)
	common := 0
	for g := range ta {
		if tb[g] {
			common++
		}
	}
	union := len(ta) + len(tb) - common
	if union == 0 {
		return 0
	}
	return float64(common) / float64(union)
}

// SearchRunner runs advanced search queries.
type SearchRunner struct {
	pool *pgxpool.Pool
}

// NewSearchRunner constructs a SearchRunner against the given pool.
func NewSearchRunner(pool *pgxpool.Pool) *SearchRunner {
	return &SearchRunner{pool: pool}
}

// SearchParams describes one search request.
type SearchParams struct {
	CallerID uuid.UUID
	IsAdmin  bool
	Query    SearchQuery
	Limit    int32
	Offset   int32
	Now      time.Time
	// ProjectIDs limits results to these projects when non-nil (project-limited PATs).
	ProjectIDs []uuid.UUID
}

func (p SearchParams) now() time.Time {
	if p.Now.IsZero() {
		return time.Now().UTC()
	}
	return p.Now
}

// TaskParent identifies the parent of a subtask in search results.
type TaskParent struct {
	TaskNumber int    `json:"task_number"`
	TaskKey    string `json:"task_key"`
	Title      string `json:"title"`
}

// TaskSearchHit is one task in search results.
type TaskSearchHit struct {
	ID          uuid.UUID   `json:"id"`
	TaskNumber  int         `json:"task_number"`
	TaskKey     string      `json:"task_key"`
	Title       string      `json:"title"`
	ProjectID   uuid.UUID   `json:"project_id"`
	ProjectKey  string      `json:"project_key"`
	ProjectName string      `json:"project_name"`
	StateName   string      `json:"state_name"`
	StateType   string      `json:"state_type"`
	StateColor  string      `json:"state_color"`
	Priority    int         `json:"priority"`
	Parent      *TaskParent `json:"parent,omitempty"`
	UpdatedAt   time.Time   `json:"updated_at"`
	Match       *TaskMatch  `json:"match,omitempty"`
}

// PageSearchHit is one project page in search results.
type PageSearchHit struct {
	ID          uuid.UUID     `json:"id"`
	PageNumber  int           `json:"page_number"`
	Title       string        `json:"title"`
	Kind        string        `json:"kind"`
	ProjectID   uuid.UUID     `json:"project_id"`
	ProjectKey  string        `json:"project_key"`
	ProjectName string        `json:"project_name"`
	UpdatedAt   time.Time     `json:"updated_at"`
	Snippet     []SnippetPart `json:"snippet,omitempty"`
	// TitleHighlight marks matched title words; Fuzzy means they matched by spelling, not as words.
	TitleHighlight []SnippetPart `json:"title_highlight,omitempty"`
	Fuzzy          bool          `json:"fuzzy,omitempty"`
}

const taskSearchFrom = `
FROM tasks t
JOIN projects p ON p.id = t.project_id
JOIN project_states ps ON ps.id = t.state_id
LEFT JOIN tasks pt ON pt.id = t.parent_task_id
LEFT JOIN projects pp ON pp.id = pt.project_id
WHERE t.deleted_at IS NULL AND p.deleted_at IS NULL`

func accessClause(a *argBuffer, p SearchParams, projectCol string) string {
	clause := ""
	if p.ProjectIDs != nil {
		clause = " AND " + projectCol + " = ANY(" + a.push(p.ProjectIDs) + "::uuid[])"
	}
	if p.IsAdmin {
		return clause
	}
	return clause + " AND EXISTS (SELECT 1 FROM project_access pa WHERE pa.project_id = " + projectCol + " AND pa.user_id = " + a.push(p.CallerID) + ")"
}

// SearchTasks returns one page of matching tasks, best first, and the total match count.
func (r *SearchRunner) SearchTasks(ctx context.Context, p SearchParams) ([]TaskSearchHit, int64, error) {
	text := clampSearchText(p.Query.Text)
	a := newArgBuffer(0)
	where := accessClause(a, p, "p.id")
	ops, err := compileSearchOperators(a, p.Query.Operators, p.CallerID, p.now(), false)
	if err != nil {
		return nil, 0, &SearchQueryError{err}
	}
	where += ops
	order := " ORDER BY t.updated_at DESC, t.id"
	if text != "" {
		where += " AND " + taskTextMatch(a, text)
	}
	countArgs := append([]any(nil), a.args...)
	countSQL := "SELECT COUNT(*)" + taskSearchFrom + where
	if text != "" {
		order = " ORDER BY " + taskRank(a, text) + " DESC, t.updated_at DESC, t.id"
	}
	listSQL := `SELECT t.id, t.task_number, t.title, p.id, p.project_key, p.name, ps.name, ps.state_type, ps.color,
       t.priority, t.updated_at, pt.task_number, pt.title, pp.project_key,
       COALESCE(pt.deleted_at IS NULL AND (pt.project_id = t.project_id OR (TRUE` + accessClause(a, p, "pp.id") + `)), false)` + taskSearchFrom + where + order +
		" LIMIT " + a.push(p.Limit) + " OFFSET " + a.push(p.Offset)

	hits := []TaskSearchHit{}
	var total int64
	err = withSearchTx(ctx, r.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, countSQL, countArgs...).Scan(&total); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, listSQL, a.args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var h TaskSearchHit
			var num, prio int32
			var color, parentTitle, parentKey pgtype.Text
			var parentVisible bool
			var parentNum pgtype.Int4
			var updated pgtype.Timestamptz
			if err := rows.Scan(&h.ID, &num, &h.Title, &h.ProjectID, &h.ProjectKey, &h.ProjectName, &h.StateName, &h.StateType, &color,
				&prio, &updated, &parentNum, &parentTitle, &parentKey, &parentVisible); err != nil {
				return err
			}
			h.TaskNumber, h.Priority, h.UpdatedAt = int(num), int(prio), updated.Time
			h.TaskKey = h.ProjectKey + "-" + strconv.Itoa(h.TaskNumber)
			h.StateColor = "#6B7280"
			if color.Valid && color.String != "" {
				h.StateColor = color.String
			}
			if parentNum.Valid && parentVisible {
				h.Parent = &TaskParent{TaskNumber: int(parentNum.Int32), TaskKey: parentKey.String + "-" + strconv.Itoa(int(parentNum.Int32)), Title: parentTitle.String}
			}
			hits = append(hits, h)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		rows.Close()
		if text == "" {
			return nil
		}
		ids := make([]uuid.UUID, len(hits))
		for i, h := range hits {
			ids[i] = h.ID
		}
		matches, err := taskMatches(ctx, tx, ids, text)
		if err != nil {
			return err
		}
		for i := range hits {
			if m, ok := matches[hits[i].ID]; ok {
				hits[i].Match = &m
			}
		}
		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	return hits, total, nil
}

const pageSearchFrom = `
FROM pages pg
JOIN projects p ON p.id = pg.project_id
WHERE pg.deleted_at IS NULL AND p.deleted_at IS NULL`

// SearchPages returns one page of matching project pages. Queries with task-only
// operators (state:, assignee: …) match no pages.
func (r *SearchRunner) SearchPages(ctx context.Context, p SearchParams) ([]PageSearchHit, int64, error) {
	hits := []PageSearchHit{}
	text := clampSearchText(p.Query.Text)
	positive, _ := splitWebsearch(text)
	if p.Query.HasTaskOnlyOperators() {
		return hits, 0, nil
	}
	a := newArgBuffer(0)
	where := accessClause(a, p, "p.id")
	ops, err := compileSearchOperators(a, p.Query.Operators, p.CallerID, p.now(), true)
	if err != nil {
		return nil, 0, &SearchQueryError{err}
	}
	where += ops
	order := " ORDER BY pg.updated_at DESC, pg.id"
	snippet, body := "NULL::text", "NULL::text"
	titleSnippet := "NULL::text"
	var x textArgs
	if text != "" {
		x = pushText(a, text)
		where += " AND (pg.search_vector @@ " + x.tsquery() + " OR " + x.fuzzy("pg.title") + ")" + x.excluded("pg.search_vector")
	}
	countSQL := "SELECT COUNT(*)" + pageSearchFrom + where
	countArgs := append([]any(nil), a.args...)
	if text != "" {
		tq := x.tsquery()
		order = " ORDER BY ts_rank_cd(pg.search_vector, " + tq + ") * 4 + " + x.similarity("pg.title") + " DESC, pg.updated_at DESC, pg.id"
		body = "bureaucat_search_text(pg.content)"
		snippet = "CASE WHEN to_tsvector(" + searchTSConfig + ", bureaucat_search_text(pg.content)) @@ " + tq +
			" THEN ts_headline(" + searchTSConfig + ", bureaucat_search_text(pg.content), " + tq + ", " + a.push(headlineOptions) + ") END"
		titleSnippet = "CASE WHEN to_tsvector(" + searchTSConfig + ", left(coalesce(pg.title, ''), 2000)) @@ " + tq +
			" THEN ts_headline(" + searchTSConfig + ", pg.title, " + tq + ", " + a.push(titleHeadlineOptions) + ") END"
	}
	listSQL := "SELECT pg.id, pg.page_number, pg.title, pg.kind, p.id, p.project_key, p.name, pg.updated_at, " + snippet + ", " + body + ", " + titleSnippet +
		pageSearchFrom + where + order + " LIMIT " + a.push(p.Limit) + " OFFSET " + a.push(p.Offset)

	var total int64
	err = withSearchTx(ctx, r.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, countSQL, countArgs...).Scan(&total); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, listSQL, a.args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var h PageSearchHit
			var num int32
			var updated pgtype.Timestamptz
			var hl, hlBody, titleHL pgtype.Text
			if err := rows.Scan(&h.ID, &num, &h.Title, &h.Kind, &h.ProjectID, &h.ProjectKey, &h.ProjectName, &updated, &hl, &hlBody, &titleHL); err != nil {
				return err
			}
			h.PageNumber, h.UpdatedAt = int(num), updated.Time
			if hl.Valid {
				h.Snippet = splitSnippet(hl.String, hlBody.String)
			}
			switch {
			case titleHL.Valid:
				h.TitleHighlight = splitHeadline(titleHL.String)
			case !hl.Valid && positive != "":
				h.TitleHighlight, h.Fuzzy = highlightSimilarWords(h.Title, positive), true
			}
			hits = append(hits, h)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, 0, err
	}
	return hits, total, nil
}

// SearchQueryError is a user error in the query, such as a bad operator value.
type SearchQueryError struct{ Err error }

func (e *SearchQueryError) Error() string { return e.Err.Error() }
func (e *SearchQueryError) Unwrap() error { return e.Err }
