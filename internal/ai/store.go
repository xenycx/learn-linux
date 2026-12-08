package ai

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"

	"github.com/xenycx/learn-linux/internal/db"
	"github.com/xenycx/learn-linux/internal/workbook"
)

// Small DB helpers for the pipeline. jsonb values go in as text with a
// ::jsonb cast and come out as text, so null stays easy to see.

func js(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "null"
	}
	return string(b)
}

type brief struct {
	Goal  string `json:"goal"`
	Level string `json:"level"`
	Days  int    `json:"days"`
	Notes string `json:"notes"`
}

type courseSettings struct {
	Release   string `json:"release"`
	Translate bool   `json:"translate"`
}

type course struct {
	ID          int
	Slug        string
	Title       map[string]string
	Summary     map[string]string
	Brief       brief
	PrimaryLang string
	PrereqIDs   []int
	Settings    courseSettings
	Status      string
	Published   bool
	Position    int
}

// pick is the first value present in m, like a ?? b ?? c in JS (an empty string counts).
func pick(m map[string]string, def string, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			return v
		}
	}
	return def
}

var errNotFound = errors.New("not found")

func (d Deps) course(ctx context.Context, id int) (*course, error) {
	var c course
	var title, summary, br, prereqs, settings string
	err := d.DB.QueryRow(ctx, `select id, slug, title::text, summary::text, brief::text, primary_lang, prereq_course_ids::text, settings::text, status, published, position
		from courses where id = $1`, id).Scan(&c.ID, &c.Slug, &title, &summary, &br, &c.PrimaryLang, &prereqs, &settings, &c.Status, &c.Published, &c.Position)
	if db.NotFound(err) {
		return nil, errNotFound
	}
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(title), &c.Title)
	_ = json.Unmarshal([]byte(summary), &c.Summary)
	_ = json.Unmarshal([]byte(br), &c.Brief)
	_ = json.Unmarshal([]byte(prereqs), &c.PrereqIDs)
	_ = json.Unmarshal([]byte(settings), &c.Settings)
	if c.Title == nil {
		c.Title = map[string]string{}
	}
	if c.Summary == nil {
		c.Summary = map[string]string{}
	}
	return &c, nil
}

type dayRow struct {
	ID, CourseID, Day int
	Plan              DayPlan
	Status            string
	Workbook          map[string]json.RawMessage // nil when the column is null
	Summary           *string
	Note              *string
	AutoRetries       int
	Verification      json.RawMessage // nil when null
	VerifiedWith      int
	Version           int
}

const dayCols = `id, course_id, day, plan::text, status, workbook::text, summary, note, auto_retries, verification::text, verified_with, version`

type scanner interface{ Scan(dest ...any) error }

func scanDay(r scanner) (*dayRow, error) {
	var d dayRow
	var plan string
	var wb, ver *string
	if err := r.Scan(&d.ID, &d.CourseID, &d.Day, &plan, &d.Status, &wb, &d.Summary, &d.Note, &d.AutoRetries, &ver, &d.VerifiedWith, &d.Version); err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(plan), &d.Plan)
	if wb != nil {
		_ = json.Unmarshal([]byte(*wb), &d.Workbook)
		if d.Workbook == nil {
			d.Workbook = map[string]json.RawMessage{}
		}
	}
	if ver != nil && *ver != "null" {
		d.Verification = json.RawMessage(*ver)
	}
	return &d, nil
}

func (d Deps) day(ctx context.Context, id int) (*dayRow, error) {
	row, err := scanDay(d.DB.QueryRow(ctx, `select `+dayCols+` from course_days where id = $1`, id))
	if db.NotFound(err) {
		return nil, errNotFound
	}
	return row, err
}

func (d Deps) daysOf(ctx context.Context, courseID int, where string, args ...any) ([]*dayRow, error) {
	q := `select ` + dayCols + ` from course_days where course_id = $1`
	if where != "" {
		q += " and " + where
	}
	rows, err := d.DB.Query(ctx, q+` order by day`, append([]any{courseID}, args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*dayRow
	for rows.Next() {
		r, err := scanDay(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// glossary is the shared glossary ('*') plus the subject's own terms.
func (d Deps) glossary(ctx context.Context, subjectID string) ([]GlossaryEntry, error) {
	rows, err := d.DB.Query(ctx, `select en, ka from glossary where subject_id in ($1, '*')`, subjectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []GlossaryEntry
	for rows.Next() {
		var g GlossaryEntry
		if err := rows.Scan(&g.En, &g.Ka); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// IsFlagged: a day the re-check flagged (still live, waiting for a rewrite).
func IsFlagged(verification json.RawMessage) bool {
	var v map[string]any
	if json.Unmarshal(verification, &v) != nil {
		return false
	}
	return truthy(v["recheck"])
}

// truthy is JS truthiness for a decoded JSON value.
func truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case float64:
		return x != 0
	case string:
		return x != ""
	}
	return true
}

// Plain removes em and en dashes from the prose the AI wrote. Code is left
// alone: only prose fields are rewritten. A dash between two digits becomes
// "-", any other becomes ", ".
func Plain(wb *workbook.Workbook) *workbook.Workbook {
	prose := wb.Prose()
	for k, v := range prose {
		prose[k] = undash(v)
	}
	out, err := workbook.WithProse(*wb, prose)
	if err != nil {
		return wb
	}
	return &out
}

// jsSpace is what \s means in JavaScript.
const jsSpace = `[\t\n\v\f\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]`

var dashRe = regexp.MustCompile(jsSpace + `*[` + emDash + enDash + `]` + jsSpace + `*`)

func isDigit(b byte) bool { return b >= '0' && b <= '9' }

func undash(t string) string {
	if !strings.ContainsAny(t, emDash+enDash) {
		return t
	}
	var sb strings.Builder
	last := 0
	for _, m := range dashRe.FindAllStringIndex(t, -1) {
		sb.WriteString(t[last:m[0]])
		if m[0] > 0 && isDigit(t[m[0]-1]) && m[1] < len(t) && isDigit(t[m[1]]) {
			sb.WriteString("-")
		} else {
			sb.WriteString(", ")
		}
		last = m[1]
	}
	sb.WriteString(t[last:])
	return sb.String()
}

func plainBank(b *PlacementBank) *PlacementBank {
	prose := BankProse(b)
	for k, v := range prose {
		prose[k] = undash(v)
	}
	out, err := workbook.WithProse(*b, prose)
	if err != nil {
		return b
	}
	return &out
}

// stringsOf keeps the string values of a decoded JSON object.
func stringsOf(m map[string]any) map[string]string {
	out := map[string]string{}
	for k, v := range m {
		if s, ok := v.(string); ok {
			out[k] = s
		}
	}
	return out
}
