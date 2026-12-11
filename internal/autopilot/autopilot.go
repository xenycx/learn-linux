// The autopilot runner: each tick reads a snapshot of the database, asks the
// pure Decide for the next actions and runs them. The heavy work (planning,
// writing, verifying) stays in the job queue. Port of
// src/lib/server/autopilot.ts.
//
// Safe to restart: all state lives in Postgres. Only one tick runs at a time
// (a transaction-level advisory lock), even with several app instances.
package autopilot

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/xenycx/learn-linux/internal/ai"
	"github.com/xenycx/learn-linux/internal/config"
	"github.com/xenycx/learn-linux/internal/jobs"
	"github.com/xenycx/learn-linux/internal/learn"
)

const (
	settingsKey = "autopilot"
	stateKey    = "autopilot_state"
	lockID      = 7_243_001
	checkEvery  = time.Minute
	by          = "autopilot"
)

type state struct {
	LastTickAt string `json:"lastTickAt,omitempty"`
	LastResult string `json:"lastResult,omitempty"`
}

// Autopilot runs ticks. Make one with New or Start.
type Autopilot struct {
	DB      *pgxpool.Pool
	Q       *jobs.Queue
	Cfg     config.Config
	ticking atomic.Bool
	started atomic.Bool
}

// New makes an autopilot without starting the schedule.
func New(pool *pgxpool.Pool, q *jobs.Queue, cfg config.Config) *Autopilot {
	return &Autopilot{DB: pool, Q: q, Cfg: cfg}
}

// Start makes an autopilot and starts its schedule (until ctx ends).
func Start(ctx context.Context, pool *pgxpool.Pool, q *jobs.Queue, cfg config.Config) *Autopilot {
	a := New(pool, q, cfg)
	a.Start(ctx)
	return a
}

// Start checks once a minute whether a tick is due. Calling it twice does nothing.
func (a *Autopilot) Start(ctx context.Context) {
	if !a.started.CompareAndSwap(false, true) {
		return
	}
	go func() {
		t := time.NewTicker(checkEvery)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				a.RunTick(ctx, false)
			}
		}
	}()
}

func (a *Autopilot) forcedOn() bool { return a.Cfg.Autopilot }

func getKey(ctx context.Context, q querier, key string, v any) (bool, error) {
	var raw string
	err := q.QueryRow(ctx, `select value::text from settings where key = $1`, key).Scan(&raw)
	if err == pgx.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, json.Unmarshal([]byte(raw), v)
}

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func (a *Autopilot) setKey(ctx context.Context, key string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = a.DB.Exec(ctx, `insert into settings (key, value) values ($1, $2::jsonb)
		on conflict (key) do update set value = excluded.value, updated_at = now()`, key, string(b))
	return err
}

// Settings are the saved settings with defaults filled in (without the AUTOPILOT env override).
func (a *Autopilot) Settings(ctx context.Context) (Settings, error) {
	var raw map[string]any
	if _, err := getKey(ctx, a.DB, settingsKey, &raw); err != nil {
		return Defaults, err
	}
	return NormalizeRaw(raw), nil
}

// SaveSettings changes the saved settings. patch gets the current ones.
func (a *Autopilot) SaveSettings(ctx context.Context, patch func(*Settings)) (Settings, error) {
	s, err := a.Settings(ctx)
	if err != nil {
		return s, err
	}
	if patch != nil {
		patch(&s)
	}
	s = Normalize(s)
	return s, a.setKey(ctx, settingsKey, s)
}

func (a *Autopilot) effective(ctx context.Context) (Settings, error) {
	s, err := a.Settings(ctx)
	if a.forcedOn() {
		s.Enabled = true
	}
	return s, err
}

// Spent24h is the AI spend of the last 24 hours in USD.
func (a *Autopilot) Spent24h(ctx context.Context) (float64, error) {
	var v float64
	err := a.DB.QueryRow(ctx, `select coalesce(sum(cost_usd),0)::float from ai_calls where created_at > now() - interval '24 hours'`).Scan(&v)
	return v, err
}

// logLine writes an activity line. A "wait" line equal to the newest line only bumps its count and time.
func (a *Autopilot) logLine(ctx context.Context, kind, message string, courseID int, subjectID string) error {
	if kind == "wait" {
		var id, count int
		var k, m string
		err := a.DB.QueryRow(ctx, `select id, kind, message, count from autopilot_log order by id desc limit 1`).Scan(&id, &k, &m, &count)
		if err == nil && k == "wait" && m == message {
			_, err = a.DB.Exec(ctx, `update autopilot_log set count = $2, at = now() where id = $1`, id, count+1)
			return err
		}
	}
	var cid any
	if courseID != 0 {
		cid = courseID
	}
	var sid any
	if subjectID != "" {
		sid = subjectID
	}
	_, err := a.DB.Exec(ctx, `insert into autopilot_log (kind, message, course_id, subject_id) values ($1, $2, $3, $4)`, kind, message, cid, sid)
	return err
}

// Snapshot reads what Decide needs.
func (a *Autopilot) Snapshot(ctx context.Context, force bool) (Snapshot, error) {
	s := Snapshot{Force: force}
	var err error
	if s.Settings, err = a.effective(ctx); err != nil {
		return s, err
	}
	rows, err := a.DB.Query(ctx, `select id, title::text, status, published, subject_id, coalesce((settings->>'manual')::boolean, false) from courses order by created_at, id`)
	if err != nil {
		return s, err
	}
	courseSubject := map[int]string{}
	courses, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (CourseSnap, error) {
		var c CourseSnap
		var title, sid string
		err := r.Scan(&c.ID, &title, &c.Status, &c.Published, &sid, &c.Manual)
		courseSubject[c.ID] = sid
		var t map[string]string
		_ = json.Unmarshal([]byte(title), &t)
		for _, l := range []string{"en", "ka"} {
			if t[l] != "" {
				c.Titles = append(c.Titles, t[l])
			}
		}
		c.Bank = "none"
		return c, err
	})
	if err != nil {
		return s, err
	}
	index := map[int]int{}
	for i, c := range courses {
		index[c.ID] = i
	}
	rows, err = a.DB.Query(ctx, `select id, course_id, day, status, auto_retries,
		(workbook is not null and verified_with < $1),
		coalesce((verification->>'recheck')::boolean, false)
		from course_days`, ai.VerifyVersion)
	if err != nil {
		return s, err
	}
	for rows.Next() {
		var d DaySnap
		var cid int
		if err := rows.Scan(&d.ID, &cid, &d.Day, &d.Status, &d.AutoRetries, &d.Stale, &d.Flagged); err != nil {
			rows.Close()
			return s, err
		}
		if i, ok := index[cid]; ok {
			courses[i].Days = append(courses[i].Days, d)
		}
	}
	rows.Close()
	rows, err = a.DB.Query(ctx, `select course_id, kind, count(*)::int from autopilot_log
		where kind in ('plan','publish','placement') and course_id is not null group by course_id, kind`)
	if err != nil {
		return s, err
	}
	for rows.Next() {
		var cid, n int
		var kind string
		if err := rows.Scan(&cid, &kind, &n); err != nil {
			rows.Close()
			return s, err
		}
		if i, ok := index[cid]; ok {
			switch kind {
			case "plan":
				courses[i].PlanAttempts = n
			case "publish":
				courses[i].AutoPublished = n > 0
			case "placement":
				courses[i].BankAttempts = n
			}
		}
	}
	rows.Close()
	rows, err = a.DB.Query(ctx, `select course_id, status from placement_banks`)
	if err != nil {
		return s, err
	}
	for rows.Next() {
		var cid int
		var st string
		if err := rows.Scan(&cid, &st); err != nil {
			rows.Close()
			return s, err
		}
		if i, ok := index[cid]; ok {
			courses[i].Bank = st
		}
	}
	rows.Close()
	s.Courses = courses
	if err := a.DB.QueryRow(ctx, `select
		(select count(*)::int from jobs where status in ('queued','running')),
		(select count(*)::int from jobs where type = 'suggest_courses' and created_at > now() - interval '24 hours'),
		(select count(*)::int from jobs where type = 'recheck_days' and status = 'failed' and created_at > now() - interval '24 hours')`).
		Scan(&s.BusyJobs, &s.Suggests24h, &s.RecheckFails24h); err != nil {
		return s, err
	}
	rows, err = a.DB.Query(ctx, `select id, title, goal, level, days, prereqs::text, subject_id from course_ideas where not used order by id`)
	if err != nil {
		return s, err
	}
	ideaSubject := map[int]string{}
	s.Ideas, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (IdeaSnap, error) {
		var i IdeaSnap
		var days int
		var pre *string
		var sid string
		err := r.Scan(&i.ID, &i.Title, &i.Goal, &i.Level, &days, &pre, &sid)
		ideaSubject[i.ID] = sid
		i.Days = float64(days)
		i.Prereqs = []string{}
		if pre != nil {
			_ = json.Unmarshal([]byte(*pre), &i.Prereqs)
		}
		return i, err
	})
	if err != nil {
		return s, err
	}
	if s.Spent24h, err = a.Spent24h(ctx); err != nil {
		return s, err
	}
	s.Subjects, err = a.subjects(ctx, s.Courses, courseSubject, s.Ideas, ideaSubject)
	return s, err
}

// subjects groups the courses and ideas by subject and reads each subject's
// settings, 24 h spend and suggestion runs. Jobs without a subject are linux.
func (a *Autopilot) subjects(ctx context.Context, courses []CourseSnap, courseSubject map[int]string, ideas []IdeaSnap, ideaSubject map[int]string) ([]SubjectSnap, error) {
	rows, err := a.DB.Query(ctx, `select id, pack, status, position, settings::text from subjects order by position, id`)
	if err != nil {
		return nil, err
	}
	subs, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (SubjectSnap, error) {
		var x SubjectSnap
		var raw string
		err := r.Scan(&x.ID, &x.Pack, &x.Status, &x.Position, &raw)
		_ = json.Unmarshal([]byte(raw), &x.Settings)
		return x, err
	})
	if err != nil {
		return nil, err
	}
	index := map[string]int{}
	for i, x := range subs {
		index[x.ID] = i
		// The Oracle subject needs its database: without ORACLE_URL every
		// check would fail and spend AI money on rewrites.
		if x.Pack == "oracle" && a.Cfg.OracleURL == "" {
			subs[i].Settings.Autopilot = false
		}
		// AUTOPILOT_SUBJECTS=oracle,git: work only on these (empty: all).
		if len(a.Cfg.AutopilotSubjects) > 0 && !slices.Contains(a.Cfg.AutopilotSubjects, x.ID) {
			subs[i].Settings.Autopilot = false
		}
	}
	for _, c := range courses {
		if i, ok := index[courseSubject[c.ID]]; ok {
			subs[i].Courses = append(subs[i].Courses, c)
		}
	}
	for _, x := range ideas {
		if i, ok := index[ideaSubject[x.ID]]; ok {
			subs[i].Ideas = append(subs[i].Ideas, x)
		}
	}
	rows, err = a.DB.Query(ctx, `select coalesce(j.payload->>'subjectId', co.subject_id, 'linux'), coalesce(sum(a.cost_usd), 0)::float
		from ai_calls a
		left join jobs j on j.id = a.job_id
		left join courses co on co.id = case when j.payload->>'courseId' ~ '^[0-9]+$' then (j.payload->>'courseId')::int end
		where a.created_at > now() - interval '24 hours'
		group by 1`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id string
		var v float64
		if err := rows.Scan(&id, &v); err != nil {
			rows.Close()
			return nil, err
		}
		if i, ok := index[id]; ok {
			subs[i].Spent24h = v
		}
	}
	rows.Close()
	rows, err = a.DB.Query(ctx, `select coalesce(payload->>'subjectId', 'linux'), count(*)::int from jobs
		where type = 'suggest_courses' and created_at > now() - interval '24 hours' group by 1`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id string
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			rows.Close()
			return nil, err
		}
		if i, ok := index[id]; ok {
			subs[i].Suggests24h = n
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Casts: members per subject, and failed drafts in 24 h.
	rows, err = a.DB.Query(ctx, `select subject_id, count(*)::int, 0 from cast_members group by 1
		union all
		select coalesce(payload->>'subjectId', ''), 0, count(*)::int from jobs
		where type = 'draft_cast' and status = 'failed' and created_at > now() - interval '24 hours' group by 1`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id string
		var members, fails int
		if err := rows.Scan(&id, &members, &fails); err != nil {
			rows.Close()
			return nil, err
		}
		if i, ok := index[id]; ok {
			subs[i].CastMembers += members
			subs[i].CastFails24h += fails
		}
	}
	rows.Close()
	return subs, rows.Err()
}

// retryNote is the regeneration note for a day that failed the lab check, from its verifier report.
func retryNote(verification []byte) string {
	var v struct {
		Failures []struct{ ID, Phase, Problem string } `json:"failures"`
	}
	_ = json.Unmarshal(verification, &v)
	f := v.Failures
	if len(f) > 6 {
		f = f[:6]
	}
	parts := make([]string, len(f))
	for i, x := range f {
		parts[i] = x.ID + " (" + x.Phase + "): " + x.Problem
	}
	list := ""
	if len(parts) > 0 {
		list = ": " + strings.Join(parts, "; ")
	}
	return "Autopilot retry. The last version failed the lab check" + list + ". Keep exercises simple. Each check must fail right after setup and pass after the solution."
}

// run carries out one action and returns its log message.
func (a *Autopilot) run(ctx context.Context, x Action, st Settings) (string, error) {
	switch x.Kind {
	case KindWait:
		return x.Reason, a.logLine(ctx, "wait", x.Reason, 0, x.SubjectID)
	case KindPublish:
		if _, err := a.DB.Exec(ctx, `update courses set published = true where id = $1`, x.CourseID); err != nil {
			return "", err
		}
		m := fmt.Sprintf("Published %q (it has a ready day)", x.Title)
		return m, a.logLine(ctx, "publish", m, x.CourseID, x.SubjectID)
	case KindPlan:
		if _, err := a.Q.Enqueue(ctx, jobs.PlanCourse, withSubject(map[string]any{"courseId": x.CourseID, "autopilot": true}, x.SubjectID), by); err != nil {
			return "", err
		}
		m := fmt.Sprintf("Planning %q (attempt %d)", x.Title, x.Attempt)
		return m, a.logLine(ctx, "plan", m, x.CourseID, x.SubjectID)
	case KindGenerate:
		if x.Approve {
			if _, err := a.DB.Exec(ctx, `update courses set status = 'approved' where id = $1`, x.CourseID); err != nil {
				return "", err
			}
		}
		if len(x.RetryDayIDs) > 0 {
			rows, err := a.DB.Query(ctx, `select id, status, auto_retries, verification::text from course_days where id = any($1)`, x.RetryDayIDs)
			if err != nil {
				return "", err
			}
			type rd struct {
				id, retries int
				status      string
				ver         *string
			}
			list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (rd, error) {
				var d rd
				err := r.Scan(&d.id, &d.status, &d.retries, &d.ver)
				return d, err
			})
			if err != nil {
				return "", err
			}
			for _, d := range list {
				if d.status == "needs_review" {
					var ver []byte
					if d.ver != nil {
						ver = []byte(*d.ver)
					}
					_, err = a.DB.Exec(ctx, `update course_days set auto_retries = $2, note = $3 where id = $1`, d.id, d.retries+1, retryNote(ver))
				} else {
					_, err = a.DB.Exec(ctx, `update course_days set auto_retries = $2 where id = $1`, d.id, d.retries+1)
				}
				if err != nil {
					return "", err
				}
			}
		}
		// Live days flagged by the re-check stay published while they are rewritten.
		if _, err := a.DB.Exec(ctx, `update course_days set status = 'queued' where id = any($1) and status <> 'published'`, x.DayIDs); err != nil {
			return "", err
		}
		if _, err := a.Q.Enqueue(ctx, jobs.GenerateCourse, withSubject(map[string]any{"courseId": x.CourseID, "dayIds": x.DayIDs, "autopilot": true}, x.SubjectID), by); err != nil {
			return "", err
		}
		verb := "Writing"
		if x.Approve {
			verb = "Approved and writing"
		}
		m := fmt.Sprintf("%s %d %s of %q", verb, len(x.DayIDs), plural(len(x.DayIDs), "day"), x.Title)
		kind := "generate"
		if len(x.RetryDayIDs) > 0 {
			m += fmt.Sprintf(" (%d retried)", len(x.RetryDayIDs))
			kind = "retry"
		}
		return m, a.logLine(ctx, kind, m, x.CourseID, x.SubjectID)
	case KindCreate:
		id, err := ai.CreateCourse(ctx, a.DB, ai.NewCourse{
			Title: x.Title, Goal: x.Goal, Level: x.Level, Days: x.Days, PrimaryLang: st.PrimaryLang,
			Release: st.Release, Translate: st.Translate, Prereqs: x.PrereqIDs, IdeaID: x.IdeaID, SubjectID: x.SubjectID,
		})
		if err != nil {
			return "", err
		}
		extra := ""
		if n := len(x.PrereqIDs); n > 0 {
			extra = fmt.Sprintf(", %d %s", n, plural(n, "prerequisite"))
		}
		m := fmt.Sprintf("Created course %q (%s, %d days%s)", x.Title, x.Level, x.Days, extra)
		if err := a.logLine(ctx, "create", m, id, x.SubjectID); err != nil {
			return "", err
		}
		_, err = a.run(ctx, Action{Kind: KindPlan, CourseID: id, Title: x.Title, Attempt: 1, SubjectID: x.SubjectID}, st)
		return m, err
	case KindDismissIdea:
		if _, err := a.DB.Exec(ctx, `update course_ideas set used = true where id = $1`, x.IdeaID); err != nil {
			return "", err
		}
		m := fmt.Sprintf("Skipped idea %q: %s", x.Title, x.Reason)
		return m, a.logLine(ctx, "dismiss", m, 0, x.SubjectID)
	case KindPlacementBank:
		if _, err := a.DB.Exec(ctx, `insert into placement_banks (course_id, status) values ($1, 'queued')
			on conflict (course_id) do update set status = 'queued', updated_at = now()`, x.CourseID); err != nil {
			return "", err
		}
		if _, err := a.Q.Enqueue(ctx, jobs.PlacementBank, withSubject(map[string]any{"courseId": x.CourseID, "autopilot": true}, x.SubjectID), by); err != nil {
			return "", err
		}
		m := fmt.Sprintf("Writing the placement test for %q (attempt %d)", x.Title, x.Attempt)
		return m, a.logLine(ctx, "placement", m, x.CourseID, x.SubjectID)
	case KindDraftCast:
		if _, err := a.Q.Enqueue(ctx, jobs.DraftCast, map[string]any{"autopilot": true, "subjectId": x.SubjectID}, by); err != nil {
			return "", err
		}
		m := fmt.Sprintf("Drafting the cast of characters for %s (attempt %d)", x.Title, x.Attempt)
		return m, a.logLine(ctx, "cast", m, 0, x.SubjectID)
	case KindRecheck:
		if _, err := a.Q.Enqueue(ctx, jobs.RecheckDays, map[string]any{"autopilot": true}, by); err != nil {
			return "", err
		}
		m := fmt.Sprintf("Re-checking %d published %s with the new lab rules", x.Days, plural(x.Days, "day"))
		return m, a.logLine(ctx, "recheck", m, 0, "")
	case KindSuggest:
		sid := x.SubjectID
		if sid == "" {
			sid = learn.DefaultSubject
		}
		if _, err := a.Q.Enqueue(ctx, jobs.SuggestCourses, map[string]any{"autopilot": true, "subjectId": sid}, by); err != nil {
			return "", err
		}
		m := "Asking the AI for new course ideas"
		if sid != learn.DefaultSubject {
			m += " for " + sid
		}
		return m, a.logLine(ctx, "suggest", m, 0, sid)
	}
	return "", fmt.Errorf("unknown action %s", x.Kind)
}

// RunTick runs one tick. Scheduled ticks run only when due; force ("Run
// now") runs even when the autopilot is off. It returns what it did, or why
// it did nothing.
func (a *Autopilot) RunTick(ctx context.Context, force bool) []string {
	if !a.ticking.CompareAndSwap(false, true) {
		return []string{"A tick is already running"}
	}
	defer a.ticking.Store(false)
	out, err := a.tick(ctx, force)
	if err != nil {
		log.Printf("autopilot tick: %v", err)
		return []string{"Tick failed: " + err.Error()}
	}
	return out
}

func (a *Autopilot) tick(ctx context.Context, force bool) ([]string, error) {
	tx, err := a.DB.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var ok bool
	if err := tx.QueryRow(ctx, `select pg_try_advisory_xact_lock($1)`, lockID).Scan(&ok); err != nil {
		return nil, err
	}
	if !ok {
		return []string{"A tick is already running"}, nil
	}
	settings, err := a.effective(ctx)
	if err != nil {
		return nil, err
	}
	var st state
	if _, err := getKey(ctx, a.DB, stateKey, &st); err != nil {
		return nil, err
	}
	if !force {
		if !settings.Enabled {
			return []string{"Autopilot is off"}, nil
		}
		last, _ := time.Parse(time.RFC3339Nano, st.LastTickAt)
		if time.Since(last) < time.Duration(settings.TickMinutes)*time.Minute-5*time.Second {
			return []string{"Not due yet"}, nil
		}
	}
	now := func() string { return time.Now().UTC().Format("2006-01-02T15:04:05.000Z") }
	if err := a.setKey(ctx, stateKey, state{LastTickAt: now(), LastResult: st.LastResult}); err != nil {
		return nil, err
	}
	snap, err := a.Snapshot(ctx, force)
	if err != nil {
		return nil, err
	}
	var done []string
	for _, x := range Decide(snap) {
		m, err := a.run(ctx, x, settings)
		if err != nil {
			m = fmt.Sprintf("Error on %s: %v", x.Kind, err)
			log.Printf("autopilot: %s", m)
			_ = a.logLine(ctx, "error", cutStr(m, 1000), 0, x.SubjectID)
		}
		done = append(done, m)
	}
	if err := a.setKey(ctx, stateKey, state{LastTickAt: now(), LastResult: cutStr(strings.Join(done, " | "), 500)}); err != nil {
		return nil, err
	}
	return done, tx.Commit(ctx)
}

// withSubject adds "subjectId" to a job payload (for logs; the AI finds the subject from the course).
func withSubject(p map[string]any, subjectID string) map[string]any {
	if subjectID != "" {
		p["subjectId"] = subjectID
	}
	return p
}

func cutStr(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// RunNow runs one forced tick ("Run step now") and returns what it did.
func (a *Autopilot) RunNow(ctx context.Context) (string, error) {
	out := a.RunTick(ctx, true)
	m := strings.Join(out, " | ")
	if len(out) == 1 && strings.HasPrefix(out[0], "Tick failed: ") {
		return m, fmt.Errorf("%s", strings.TrimPrefix(out[0], "Tick failed: "))
	}
	return m, nil
}

// RunStep is RunTick(ctx, true): the "Run step now" button.
func (a *Autopilot) RunStep(ctx context.Context) []string { return a.RunTick(ctx, true) }

// Counts for the panel header.
type Counts struct {
	Courses       int `json:"courses"`
	Published     int `json:"published"`
	Active        int `json:"active"`
	Ideas         int `json:"ideas"`
	BusyJobs      int `json:"busyJobs"`
	PublishedDays int `json:"publishedDays"`
}

// LogLine is one line of the activity log.
type LogLine struct {
	ID        int       `json:"id"`
	At        time.Time `json:"at"`
	Kind      string    `json:"kind"`
	Message   string    `json:"message"`
	Count     int       `json:"count"`
	CourseID  *int      `json:"courseId"`
	SubjectID *string   `json:"subjectId"`
}

// Status is what the Autopilot panel shows.
type Status struct {
	Enabled     bool       `json:"enabled"`
	ForcedByEnv bool       `json:"forcedByEnv"`
	Settings    Settings   `json:"settings"`
	Spent24h    float64    `json:"spent24h"`
	LastTickAt  *time.Time `json:"lastTickAt"`
	LastResult  string     `json:"lastResult"`
	NextTickAt  *time.Time `json:"nextTickAt"`
	Counts      Counts     `json:"counts"`
	Log         []LogLine  `json:"log"`
}

// Status reads the panel header and the newest 25 log lines.
func (a *Autopilot) Status(ctx context.Context) (Status, error) {
	var s Status
	saved, err := a.Settings(ctx)
	if err != nil {
		return s, err
	}
	s.Settings, s.ForcedByEnv = saved, a.forcedOn()
	s.Enabled = s.ForcedByEnv || saved.Enabled
	var st state
	if _, err := getKey(ctx, a.DB, stateKey, &st); err != nil {
		return s, err
	}
	s.LastResult = st.LastResult
	var last time.Time
	if t, err := time.Parse(time.RFC3339Nano, st.LastTickAt); err == nil {
		last = t
		s.LastTickAt = &t
	}
	if s.Enabled {
		next := last.Add(time.Duration(saved.TickMinutes) * time.Minute)
		if now := time.Now(); next.Before(now) {
			next = now
		}
		s.NextTickAt = &next
	}
	if err := a.DB.QueryRow(ctx, `select
		(select count(*)::int from courses),
		(select count(*) filter (where published)::int from courses),
		(select count(*)::int from course_ideas where not used),
		(select count(*)::int from jobs where status in ('queued','running')),
		(select count(*)::int from course_days where status = 'published')`).
		Scan(&s.Counts.Courses, &s.Counts.Published, &s.Counts.Ideas, &s.Counts.BusyJobs, &s.Counts.PublishedDays); err != nil {
		return s, err
	}
	snap, err := a.Snapshot(ctx, false)
	if err != nil {
		return s, err
	}
	s.Spent24h = snap.Spent24h
	for _, c := range snap.Courses {
		if IsUnfinished(c) {
			s.Counts.Active++
		}
	}
	rows, err := a.DB.Query(ctx, `select id, at, kind, message, count, course_id, subject_id from autopilot_log order by id desc limit 25`)
	if err != nil {
		return s, err
	}
	s.Log, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (LogLine, error) {
		var l LogLine
		err := r.Scan(&l.ID, &l.At, &l.Kind, &l.Message, &l.Count, &l.CourseID, &l.SubjectID)
		return l, err
	})
	if s.Log == nil {
		s.Log = []LogLine{}
	}
	return s, err
}
