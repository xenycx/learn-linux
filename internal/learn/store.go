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
	Practice  string `json:"practice,omitempty"` // overrides the subject's practice kind
	Manual    bool   `json:"manual,omitempty"`   // written by hand (MCP): the autopilot never writes its days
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
	SubjectID   string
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

const courseCols = `id, slug, title, summary, brief, primary_lang, prereq_course_ids, settings, status, published, position, created_at, subject_id`

func scanCourse(r pgx.Row) (Course, error) {
	var c Course
	err := r.Scan(&c.ID, &c.Slug, &c.Title, &c.Summary, &c.Brief, &c.PrimaryLang, &c.PrereqIDs, &c.Settings, &c.Status, &c.Published, &c.Pos, &c.CreatedAt, &c.SubjectID)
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
	_, err := s.SetDayStatusQ(ctx, s.DB, userID, dayID, status)
	return err
}

// SetDayStatusQ also says whether the day was just completed for the first time.
func (s *Store) SetDayStatusQ(ctx context.Context, q db.Q, userID string, dayID int, status string) (bool, error) {
	if status == "completed" {
		var first bool
		err := q.QueryRow(ctx, `with old as (select completed_at from progress where user_id = $1 and day_id = $2)
			insert into progress (user_id, day_id, status, completed_at) values ($1, $2, 'completed', now())
			on conflict (user_id, day_id) do update set status = 'completed', completed_at = coalesce(progress.completed_at, now()), updated_at = now()
			returning (select completed_at from old) is null`, userID, dayID).Scan(&first)
		return first, err
	}
	_, err := q.Exec(ctx, `insert into progress (user_id, day_id, status) values ($1, $2, 'started')
		on conflict (user_id, day_id) do update set updated_at = now()`, userID, dayID)
	return false, err
}

// RecordAttempt stores a check and moves concept strength: first pass +1
// (less with hints), each failed check -0.25, clamped 0..5.
func (s *Store) RecordAttempt(ctx context.Context, userID, key string, passed bool, hints int, concepts []string) error {
	_, err := s.RecordAttemptQ(ctx, s.DB, userID, key, passed, hints, concepts)
	return err
}

// AttemptOutcome: what one check did.
type AttemptOutcome struct {
	FirstPass bool // passed now and never before
	Attempts  int  // checks so far, this one included
	Hints     int
}

// RecordAttemptQ is RecordAttempt in q (a transaction).
func (s *Store) RecordAttemptQ(ctx context.Context, q db.Q, userID, key string, passed bool, hints int, concepts []string) (AttemptOutcome, error) {
	var out AttemptOutcome
	var prev bool
	err := q.QueryRow(ctx, `select passed from exercise_attempts where user_id = $1 and key = $2 for update`, userID, key).Scan(&prev)
	if err != nil && !db.NotFound(err) {
		return out, err
	}
	if err := q.QueryRow(ctx, `insert into exercise_attempts (user_id, key, passed, attempts, hints_used, last_at) values ($1, $2, $3, 1, $4, now())
		on conflict (user_id, key) do update set passed = exercise_attempts.passed or $3, attempts = exercise_attempts.attempts + 1,
		hints_used = greatest(exercise_attempts.hints_used, $4), last_at = now() returning attempts, hints_used`, userID, key, passed, hints).Scan(&out.Attempts, &out.Hints); err != nil {
		return out, err
	}
	out.FirstPass = passed && !prev
	if prev || len(concepts) == 0 {
		return out, nil
	}
	delta := -0.25
	if passed {
		delta = math.Max(0.4, 1-float64(hints)*0.2)
	}
	_, err = q.Exec(ctx, `insert into user_concepts (user_id, concept_id, strength)
		select $1, c.id, greatest(0, $3::real) from concepts c where c.id = any($2)
		on conflict (user_id, concept_id) do update set strength = least(5, greatest(0, user_concepts.strength + $3::real)), updated_at = now()`,
		userID, concepts, delta)
	return out, err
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
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error { return s.SavePlacementQ(ctx, tx, userID, passed) })
}

// SavePlacementQ is SavePlacement in a transaction.
func (s *Store) SavePlacementQ(ctx context.Context, tx db.Q, userID string, passed []Pass) error {
	if _, err := tx.Exec(ctx, `delete from course_passes where user_id = $1 and via = 'placement'`, userID); err != nil {
		return err
	}
	for _, p := range passed {
		if _, err := tx.Exec(ctx, `insert into course_passes (user_id, course_id, via, score) values ($1, $2, 'placement', $3)`, userID, p.CourseID, cleanScore(p.Score)); err != nil {
			return err
		}
	}
	return nil
}

// GuestData is what a guest kept in localStorage (key ll-guest-progress-v1).
type GuestData struct {
	Days map[string]struct {
		Status string  `json:"status"`
		At     float64 `json:"at"` // ms
	} `json:"days"`
	Attempts map[string]struct {
		Passed   bool     `json:"passed"`
		Attempts float64  `json:"attempts"`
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

// Merged is one piece of guest progress that became the account's.
type Merged struct {
	Kind     string // day, attempt, pass
	DayID    int
	CourseID int
	Key      string
	At       time.Time
	Attempts int
	Hints    int
}

// MergeGuest moves a guest's progress into their account. The account's own
// placement result wins. hook is told about every newly done thing.
func (s *Store) MergeGuest(ctx context.Context, q db.Q, userID string, g GuestData, hook func(Merged) error) error {
	for id, d := range g.Days {
		n, err := strconv.Atoi(id)
		if err != nil || (d.Status != "started" && d.Status != "completed") {
			continue
		}
		var ok bool
		_ = q.QueryRow(ctx, `select exists(select 1 from course_days where id = $1)`, n).Scan(&ok)
		if !ok {
			continue
		}
		first, err := s.SetDayStatusQ(ctx, q, userID, n, d.Status)
		if err != nil {
			return err
		}
		if first {
			at := time.UnixMilli(int64(d.At))
			if d.At <= 0 || at.After(time.Now()) {
				at = time.Now()
			}
			if err := hook(Merged{Kind: "day", DayID: n, At: at}); err != nil {
				return err
			}
		}
	}
	for id, p := range g.Passes {
		n, err := strconv.Atoi(id)
		if err != nil || n <= 0 {
			continue
		}
		tag, err := q.Exec(ctx, `insert into course_passes (user_id, course_id, via, score) select $1, id, 'placement', $3 from courses where id = $2 on conflict do nothing`,
			userID, n, cleanScore(p.Score))
		if err != nil {
			return err
		}
		if tag.RowsAffected() > 0 {
			if err := hook(Merged{Kind: "pass", CourseID: n, At: time.Now()}); err != nil {
				return err
			}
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
		out, err := s.RecordAttemptQ(ctx, q, userID, k, a.Passed, int(a.Hints), c)
		if err != nil {
			return err
		}
		if out.FirstPass {
			if err := hook(Merged{Kind: "attempt", Key: k, At: time.Now(), Attempts: max(1, int(a.Attempts)), Hints: int(a.Hints)}); err != nil {
				return err
			}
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

// PathCourses: published courses in path order with progress (all subjects).
func (s *Store) PathCourses(ctx context.Context, userID string) ([]PathEntry, error) {
	return s.PathCoursesIn(ctx, userID, "")
}

// PathCoursesIn is PathCourses for one subject ("" for all).
func (s *Store) PathCoursesIn(ctx context.Context, userID, subjectID string) ([]PathEntry, error) {
	cs, err := s.PublishedCourses(ctx)
	if err != nil {
		return nil, err
	}
	if subjectID != "" {
		kept := cs[:0]
		for _, c := range cs {
			if c.SubjectID == subjectID {
				kept = append(kept, c)
			}
		}
		cs = OrderPath(kept)
	} else {
		// All subjects: only live ones (a building subject is admin only),
		// one subject after another, each in its own path order (positions
		// only mean something inside one subject).
		subs, err := s.Subjects(ctx, true)
		if err != nil {
			return nil, err
		}
		by := map[string][]Course{}
		for _, c := range cs {
			by[c.SubjectID] = append(by[c.SubjectID], c)
		}
		var all []Course
		for _, sub := range subs {
			all = append(all, OrderPath(by[sub.ID])...)
		}
		cs = all
	}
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
