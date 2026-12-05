package learn

import (
	"context"
	"encoding/json"
	"math"
	"regexp"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/xenycx/learn-linux/internal/db"
	"github.com/xenycx/learn-linux/internal/workbook"
)

type Store struct{ DB *pgxpool.Pool }

type Brief struct {
	Goal  string `json:"goal"`
	Level string `json:"level"`
	Days  int    `json:"days"`
	Notes string `json:"notes"`
}

type CourseSettings struct {
	Release   string `json:"release"`
	Translate bool   `json:"translate"`
}

type Course struct {
	ID          int
	Slug        string
	Title       I18n
	Summary     I18n
	Brief       Brief
	PrimaryLang string
	PrereqIDs   []int
	Settings    CourseSettings
	Status      string
	Published   bool
	Pos         int
	CreatedAt   time.Time
}

func (c Course) CourseID() int  { return c.ID }
func (c Course) Prereqs() []int { return c.PrereqIDs }
func (c Course) Level() string  { return c.Brief.Level }
func (c Course) Position() int  { return c.Pos }

// Release defaults to "all".
func (c Course) Release() string {
	if c.Settings.Release == "" {
		return "all"
	}
	return c.Settings.Release
}

const courseCols = `id, slug, title, summary, brief, primary_lang, prereq_course_ids, settings, status, published, position, created_at`

func scanCourse(r pgx.Row) (Course, error) {
	var c Course
	err := r.Scan(&c.ID, &c.Slug, &c.Title, &c.Summary, &c.Brief, &c.PrimaryLang, &c.PrereqIDs, &c.Settings, &c.Status, &c.Published, &c.Pos, &c.CreatedAt)
	return c, err
}

func (s *Store) PublishedCourses(ctx context.Context) ([]Course, error) {
	rows, err := s.DB.Query(ctx, `select `+courseCols+` from courses where published order by position, id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Course, error) { return scanCourse(r) })
}

func (s *Store) CourseBySlug(ctx context.Context, slug string) (*Course, error) {
	c, err := scanCourse(s.DB.QueryRow(ctx, `select `+courseCols+` from courses where slug = $1`, slug))
	if db.NotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// DayPlan is the planner's outline of a day (jsonb plan).
type DayPlan struct {
	Day                int      `json:"day"`
	Title              string   `json:"title"`
	Objectives         []string `json:"objectives"`
	ConceptsIntroduced []struct {
		ID          string `json:"id"`
		Name        string `json:"name"`
		Description string `json:"description"`
	} `json:"concepts_introduced"`
	ConceptsReinforced []string `json:"concepts_reinforced"`
	Lab                string   `json:"lab"`
	EstimatedMinutes   int      `json:"estimated_minutes"`
}

type Day struct {
	ID       int
	CourseID int
	Day      int
	Plan     DayPlan
	Status   string
	Workbook map[string]json.RawMessage
}

// Lab is "terminal" or "concept".
func (d Day) Lab() string {
	if d.Plan.Lab == "" {
		return "terminal"
	}
	return d.Plan.Lab
}

// WorkbookFor is the day's workbook in lang, then en, then ka, and the language used.
func (d Day) WorkbookFor(lang string) (*workbook.Workbook, string) {
	for _, l := range []string{lang, "en", "ka"} {
		if raw, ok := d.Workbook[l]; ok && len(raw) > 0 && string(raw) != "null" {
			if w, err := workbook.Parse(raw); err == nil {
				return w, l
			}
		}
	}
	return nil, ""
}

func (s *Store) DaysOf(ctx context.Context, courseID int) ([]Day, error) {
	rows, err := s.DB.Query(ctx, `select id, course_id, day, plan, status, coalesce(workbook, '{}'::jsonb) from course_days where course_id = $1 order by day`, courseID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Day, error) {
		var d Day
		err := r.Scan(&d.ID, &d.CourseID, &d.Day, &d.Plan, &d.Status, &d.Workbook)
		return d, err
	})
}

type DayProgress struct {
	Status      string
	CompletedAt time.Time
}

func (s *Store) UserProgress(ctx context.Context, userID string, dayIDs []int) (map[int]DayProgress, error) {
	out := map[int]DayProgress{}
	if len(dayIDs) == 0 {
		return out, nil
	}
	rows, err := s.DB.Query(ctx, `select day_id, status, completed_at from progress where user_id = $1 and day_id = any($2)`, userID, dayIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int
		var p DayProgress
		var at *time.Time
		if err := rows.Scan(&id, &p.Status, &at); err != nil {
			return nil, err
		}
		if at != nil {
			p.CompletedAt = *at
		}
		out[id] = p
	}
	return out, rows.Err()
}

func (s *Store) SetDayStatus(ctx context.Context, userID string, dayID int, status string) error {
	if status == "completed" {
		_, err := s.DB.Exec(ctx, `insert into progress (user_id, day_id, status, completed_at) values ($1, $2, 'completed', now())
			on conflict (user_id, day_id) do update set status = 'completed', completed_at = coalesce(progress.completed_at, now()), updated_at = now()`, userID, dayID)
		return err
	}
	_, err := s.DB.Exec(ctx, `insert into progress (user_id, day_id, status) values ($1, $2, 'started')
		on conflict (user_id, day_id) do update set updated_at = now()`, userID, dayID)
	return err
}

// RecordAttempt stores a check and moves concept strength: first pass +1
// (less with hints), each failed check -0.25, clamped 0..5.
func (s *Store) RecordAttempt(ctx context.Context, userID, key string, passed bool, hints int, concepts []string) error {
	var prev bool
	err := s.DB.QueryRow(ctx, `select passed from exercise_attempts where user_id = $1 and key = $2`, userID, key).Scan(&prev)
	if err != nil && !db.NotFound(err) {
		return err
	}
	if _, err := s.DB.Exec(ctx, `insert into exercise_attempts (user_id, key, passed, attempts, hints_used, last_at) values ($1, $2, $3, 1, $4, now())
		on conflict (user_id, key) do update set passed = exercise_attempts.passed or $3, attempts = exercise_attempts.attempts + 1,
		hints_used = greatest(exercise_attempts.hints_used, $4), last_at = now()`, userID, key, passed, hints); err != nil {
		return err
	}
	if prev || len(concepts) == 0 {
		return nil
	}
	delta := -0.25
	if passed {
		delta = math.Max(0.4, 1-float64(hints)*0.2)
	}
	_, err = s.DB.Exec(ctx, `insert into user_concepts (user_id, concept_id, strength)
		select $1, c.id, greatest(0, $3::real) from concepts c where c.id = any($2)
		on conflict (user_id, concept_id) do update set strength = least(5, greatest(0, user_concepts.strength + $3::real)), updated_at = now()`,
		userID, concepts, delta)
	return err
}

type Attempt struct {
	Passed   bool `json:"passed"`
	Attempts int  `json:"attempts"`
	Hints    int  `json:"hints"`
}

func (s *Store) AttemptsFor(ctx context.Context, userID, prefix string) (map[string]Attempt, error) {
	rows, err := s.DB.Query(ctx, `select key, passed, attempts, hints_used from exercise_attempts where user_id = $1 and key like $2`, userID, prefix+"%")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]Attempt{}
	for rows.Next() {
		var k string
		var a Attempt
		if err := rows.Scan(&k, &a.Passed, &a.Attempts, &a.Hints); err != nil {
			return nil, err
		}
		out[k] = a
	}
	return out, rows.Err()
}

type PassScore struct {
	Quiz int   `json:"quiz"`
	Of   int   `json:"of"`
	Task *bool `json:"task"`
}

func cleanScore(p *PassScore) *PassScore {
	if p == nil {
		return nil
	}
	c := func(n int) int { return max(0, min(20, n)) }
	return &PassScore{Quiz: c(p.Quiz), Of: c(p.Of), Task: p.Task}
}

// PassesOf: courses passed in the placement test.
func (s *Store) PassesOf(ctx context.Context, userID string) (map[int]bool, error) {
	rows, err := s.DB.Query(ctx, `select course_id from course_passes where user_id = $1`, userID)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int])
	out := map[int]bool{}
	for _, id := range ids {
		out[id] = true
	}
	return out, err
}

type Pass struct {
	CourseID int        `json:"courseId"`
	Score    *PassScore `json:"score"`
}

// SavePlacement replaces the learner's last placement result.
func (s *Store) SavePlacement(ctx context.Context, userID string, passed []Pass) error {
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `delete from course_passes where user_id = $1 and via = 'placement'`, userID); err != nil {
			return err
		}
		for _, p := range passed {
			if _, err := tx.Exec(ctx, `insert into course_passes (user_id, course_id, via, score) values ($1, $2, 'placement', $3)`, userID, p.CourseID, cleanScore(p.Score)); err != nil {
				return err
			}
		}
		return nil
	})
}

// GuestData is what a guest kept in localStorage (key ll-guest-progress-v1).
type GuestData struct {
	Days map[string]struct {
		Status string `json:"status"`
	} `json:"days"`
	Attempts map[string]struct {
		Passed   bool     `json:"passed"`
		Hints    float64  `json:"hints"`
		Concepts []string `json:"concepts"`
	} `json:"attempts"`
	Passes map[string]struct {
		Score *PassScore `json:"score"`
	} `json:"passes"`
}

var attemptKeyRe = regexp.MustCompile(`^[\w:-]{1,120}$`)

// ValidAttemptKey: <dayId>:<exId> or review-<id>:<exId>.
func ValidAttemptKey(k string) bool { return attemptKeyRe.MatchString(k) }

// MergeGuest moves a guest's progress into their account. The account's own placement result wins.
func (s *Store) MergeGuest(ctx context.Context, userID string, g GuestData) error {
	for id, d := range g.Days {
		n, err := strconv.Atoi(id)
		if err != nil || (d.Status != "started" && d.Status != "completed") {
			continue
		}
		var ok bool
		_ = s.DB.QueryRow(ctx, `select exists(select 1 from course_days where id = $1)`, n).Scan(&ok)
		if ok {
			if err := s.SetDayStatus(ctx, userID, n, d.Status); err != nil {
				return err
			}
		}
	}
	for id, p := range g.Passes {
		n, err := strconv.Atoi(id)
		if err != nil || n <= 0 {
			continue
		}
		if _, err := s.DB.Exec(ctx, `insert into course_passes (user_id, course_id, via, score) select $1, id, 'placement', $3 from courses where id = $2 on conflict do nothing`,
			userID, n, cleanScore(p.Score)); err != nil {
			return err
		}
	}
	i := 0
	for k, a := range g.Attempts {
		if i++; i > 2000 {
			break
		}
		if !ValidAttemptKey(k) {
			continue
		}
		c := a.Concepts
		if len(c) > 20 {
			c = c[:20]
		}
		if err := s.RecordAttempt(ctx, userID, k, a.Passed, int(a.Hints), c); err != nil {
			return err
		}
	}
	return nil
}

// PathEntry is a published course with counts and the learner's progress.
type PathEntry struct {
	Course
	Total, Ready int
	Done         int  // completed days (signed in only)
	Passed       bool // passed in the placement test
}

// PathCourses: published courses in path order with progress.
func (s *Store) PathCourses(ctx context.Context, userID string) ([]PathEntry, error) {
	cs, err := s.PublishedCourses(ctx)
	if err != nil {
		return nil, err
	}
	cs = OrderPath(cs)
	ids := make([]int, len(cs))
	known := map[int]bool{}
	for i, c := range cs {
		ids[i], known[c.ID] = c.ID, true
	}
	type cnt struct{ total, ready, done int }
	counts := map[int]*cnt{}
	rows, err := s.DB.Query(ctx, `select course_id, count(*)::int, count(*) filter (where status = 'published')::int from course_days where course_id = any($1) group by course_id`, ids)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int
		c := &cnt{}
		if err := rows.Scan(&id, &c.total, &c.ready); err != nil {
			return nil, err
		}
		counts[id] = c
	}
	passes := map[int]bool{}
	if userID != "" {
		rows, err := s.DB.Query(ctx, `select d.course_id, count(*)::int from progress p join course_days d on d.id = p.day_id
			where p.user_id = $1 and p.status = 'completed' and d.course_id = any($2) group by d.course_id`, userID, ids)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id, n int
			if err := rows.Scan(&id, &n); err != nil {
				return nil, err
			}
			if counts[id] != nil {
				counts[id].done = n
			}
		}
		if passes, err = s.PassesOf(ctx, userID); err != nil {
			return nil, err
		}
	}
	out := make([]PathEntry, len(cs))
	for i, c := range cs {
		var pre []int
		for _, p := range c.PrereqIDs {
			if known[p] {
				pre = append(pre, p)
			}
		}
		c.PrereqIDs = pre
		e := PathEntry{Course: c, Passed: passes[c.ID]}
		if n := counts[c.ID]; n != nil {
			e.Total, e.Ready, e.Done = n.total, n.ready, n.done
		}
		out[i] = e
	}
	return out, nil
}

// PlacementAvailable: any published course has a written placement bank.
func (s *Store) PlacementAvailable(ctx context.Context) bool {
	var n int
	_ = s.DB.QueryRow(ctx, `select count(*)::int from placement_banks b join courses c on c.id = b.course_id where c.published and b.version > 0`).Scan(&n)
	return n > 0
}

// IntroducedIDs are the ids of the concepts the plan introduces.
func (p DayPlan) IntroducedIDs() []string {
	out := make([]string, len(p.ConceptsIntroduced))
	for i, c := range p.ConceptsIntroduced {
		out[i] = c.ID
	}
	return out
}
