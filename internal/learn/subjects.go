package learn

import (
	"context"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/xenycx/learn-linux/internal/db"
)

// Subject is a topic area with its own learning path (Linux, Git, Python...).
type Subject struct {
	ID         string
	Title      I18n
	Tagline    I18n
	Summary    I18n
	Accent     string // hex colour
	Glyph      string // 1 to 3 mono characters
	Practice   string // vm, python, sql, js, answer, none
	Pack       string // AI prompt pack id
	Scope      string
	Foundation string
	Status     string // draft, building, live, archived
	Pos        int
	Settings   SubjectSettings
	CreatedAt  time.Time
}

// SubjectSettings are the per-subject autopilot settings.
type SubjectSettings struct {
	Autopilot         bool    `json:"autopilot"`
	Weight            float64 `json:"weight,omitempty"`
	BudgetUsd         float64 `json:"budgetUsd,omitempty"`
	MaxCourses        int     `json:"maxCourses,omitempty"`
	MinIdeas          int     `json:"minIdeas,omitempty"`
	MaxSuggestsPerDay int     `json:"maxSuggestsPerDay,omitempty"`
}

// DefaultSubject is the subject of every course written before subjects existed.
const DefaultSubject = "linux"

// Visible says whether learners see the subject.
func (s Subject) Visible() bool { return s.Status == "live" }

const subjectCols = `id, title, tagline, summary, accent, glyph, practice, pack, scope, foundation, status, position, settings, created_at`

func scanSubject(r pgx.Row) (Subject, error) {
	var s Subject
	err := r.Scan(&s.ID, &s.Title, &s.Tagline, &s.Summary, &s.Accent, &s.Glyph, &s.Practice, &s.Pack, &s.Scope, &s.Foundation, &s.Status, &s.Pos, &s.Settings, &s.CreatedAt)
	return s, err
}

// Subjects lists all subjects in display order. liveOnly keeps the ones learners see.
func (s *Store) Subjects(ctx context.Context, liveOnly bool) ([]Subject, error) {
	q := `select ` + subjectCols + ` from subjects`
	if liveOnly {
		q += ` where status = 'live'`
	}
	rows, err := s.DB.Query(ctx, q+` order by position, id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Subject, error) { return scanSubject(r) })
}

// SubjectByID reads one subject (nil when none).
func (s *Store) SubjectByID(ctx context.Context, id string) (*Subject, error) {
	sub, err := scanSubject(s.DB.QueryRow(ctx, `select `+subjectCols+` from subjects where id = $1`, id))
	if db.NotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &sub, nil
}

// SubjectStats are counts for a subject (admin and hub cards).
type SubjectStats struct {
	Courses, Published, Ideas int
}

// SubjectCounts counts courses and unused ideas per subject.
func (s *Store) SubjectCounts(ctx context.Context) (map[string]SubjectStats, error) {
	out := map[string]SubjectStats{}
	rows, err := s.DB.Query(ctx, `select s.id,
		(select count(*)::int from courses c where c.subject_id = s.id),
		(select count(*)::int from courses c where c.subject_id = s.id and c.published),
		(select count(*)::int from course_ideas i where i.subject_id = s.id and not i.used)
		from subjects s`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var st SubjectStats
		if err := rows.Scan(&id, &st.Courses, &st.Published, &st.Ideas); err != nil {
			return nil, err
		}
		out[id] = st
	}
	return out, rows.Err()
}

// PracticeOf is the practice kind of a course: its own override, else its subject's.
func PracticeOf(c Course, sub *Subject) string {
	if c.Settings.Practice != "" {
		return c.Settings.Practice
	}
	if sub != nil && sub.Practice != "" {
		return sub.Practice
	}
	return "vm"
}

var subjectIDRe = regexp.MustCompile(`^[a-z][a-z0-9-]{1,23}$`)

// Words a subject id can't be: they are already paths under /{lang}/.
var reservedSubjects = map[string]bool{}

func init() {
	for _, w := range []string{"c", "login", "logout", "me", "placement", "review", "shop", "u", "badges", "cert", "certs", "feed", "people", "boards",
		"notifications", "i", "s", "admin", "api", "vm", "og", "auth", "assets", "healthz", "static", "settings", "search", "ka", "en", "media", "badge", "tutor", "cert", "login", "logout", "new", "draft"} {
		reservedSubjects[w] = true
	}
}

// ValidSubjectID checks a new subject id's shape and that it is not a site path.
func ValidSubjectID(id string) bool { return subjectIDRe.MatchString(id) && !reservedSubjects[id] }
