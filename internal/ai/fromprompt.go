package ai

// One-prompt course creation: the admin says what learners should learn, in
// one sentence. The AI picks the subject, the level and the length, and adds
// any course that must come first and does not exist yet. Every new course
// is then planned, approved and queued for writing, in learning order.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/xenycx/learn-linux/internal/jobs"
	"github.com/xenycx/learn-linux/internal/learn"
)

// MaxPromptCourses is the most courses one prompt may create (prereqs + target).
const MaxPromptCourses = 4

// FromPromptSystem is the system prompt of the one-prompt course planner.
func FromPromptSystem() string {
	return `You are the head of curriculum of a hands-on school with several subjects. The admin writes ONE request: what learners should learn. You turn it into courses on the school's learning path.

DECIDE
1. "subject": the id of the ONE subject the request belongs to, from SUBJECTS. Pick the closest one. If no subject fits at all, set "subject": "" and say why in "reason".
2. The requested course: a short plain title, a goal (one sentence: what the learner can do after it), level (beginner, intermediate or advanced, from the request and from what must come before), days (4 to 20; small topics get fewer days) and notes for the course planner (focus, data, style, anything the request asks for).
3. What must come FIRST: read the subject's CURRENT PATH (in order, with what each course teaches). The new course needs every course whose skills it relies on.
   - Use an existing course whenever it teaches the basics needed: put its id (a number) in "prereqs".
   - When basics are missing from the path, add NEW courses for them before the requested one (at most 3), simplest first. A beginner who knows nothing must be able to start at the first course of the chain.
   - Never create a course that repeats or renames an existing one.
4. "courses": the new courses in learning order; the requested course is LAST. Each "prereqs" list holds existing course ids (numbers) and titles of EARLIER new courses (strings). Use [] only for a course a total beginner can start.

` + STYLE + `
Write titles, goals and notes in English.
Reply with JSON only:
{"subject": str, "reason": str, "courses": [{"title": str, "goal": str, "level": "beginner"|"intermediate"|"advanced", "days": int, "notes": str, "prereqs": [int|str]}]}`
}

type promptCourse struct {
	Title   string `json:"title"`
	Goal    string `json:"goal"`
	Level   string `json:"level"`
	Days    int    `json:"days"`
	Notes   string `json:"notes"`
	Prereqs []any  `json:"prereqs"`
}

type promptPlan struct {
	Subject string         `json:"subject"`
	Reason  string         `json:"reason"`
	Courses []promptCourse `json:"courses"`
}

// autopilotDefaults reads the language, release and translate settings the
// autopilot uses, so prompt-made courses look like autopilot ones.
func (d Deps) autopilotDefaults(ctx context.Context) (lang, release string, translate bool) {
	lang, release, translate = "en", "all", true
	var raw []byte
	if d.DB.QueryRow(ctx, `select value from settings where key = 'autopilot'`).Scan(&raw) != nil {
		return
	}
	var v map[string]any
	if json.Unmarshal(raw, &v) != nil {
		return
	}
	if s, _ := v["primaryLang"].(string); s == "ka" {
		lang = "ka"
	}
	if s, _ := v["release"].(string); s == "on_complete" || s == "daily" {
		release = s
	}
	if b, ok := v["translate"].(bool); ok {
		translate = b
	}
	return
}

// promptCatalog describes every subject and its path for the prompt.
func (d Deps) promptCatalog(ctx context.Context, only string) (string, map[string]bool, map[int]string, error) {
	subs, err := (&learn.Store{DB: d.DB}).Subjects(ctx, false)
	if err != nil {
		return "", nil, nil, err
	}
	rows, err := d.DB.Query(ctx, `select id, subject_id, coalesce(nullif(title->>'en',''), title->>'ka', ''), brief::text, prereq_course_ids::text, position from courses`)
	if err != nil {
		return "", nil, nil, err
	}
	type ex struct {
		id      int
		subject string
		title   string
		brief   brief
		prereqs []int
		pos     int
	}
	all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (ex, error) {
		var e ex
		var b, p string
		err := row.Scan(&e.id, &e.subject, &e.title, &b, &p, &e.pos)
		_ = json.Unmarshal([]byte(b), &e.brief)
		_ = json.Unmarshal([]byte(p), &e.prereqs)
		return e, err
	})
	if err != nil {
		return "", nil, nil, err
	}
	rows, err = d.DB.Query(ctx, `select cd.course_id, dc.concept_id from day_concepts dc join course_days cd on cd.id = dc.day_id where dc.kind = 'introduced'`)
	if err != nil {
		return "", nil, nil, err
	}
	taught := map[int][]string{}
	for rows.Next() {
		var id int
		var c string
		if rows.Scan(&id, &c) == nil && len(taught[id]) < 20 {
			taught[id] = append(taught[id], c)
		}
	}
	rows.Close()
	titles := map[int]string{}
	byID := map[int]ex{}
	for _, e := range all {
		titles[e.id], byID[e.id] = e.title, e
	}
	known := map[string]bool{}
	var b strings.Builder
	b.WriteString("SUBJECTS\n")
	for _, s := range subs {
		if s.Status == "archived" || (only != "" && s.ID != only) {
			continue
		}
		known[s.ID] = true
		fmt.Fprintf(&b, "\n## %s (id %q, %s): %s\n", s.Title.Pick("en"), s.ID, s.Status, strings.TrimSpace(s.Scope))
		var pcs []pathCourse
		for _, e := range all {
			if e.subject == s.ID {
				pcs = append(pcs, pathCourse{e.id, e.prereqs, e.brief.Level, e.pos})
			}
		}
		path := learn.OrderPath(pcs)
		if len(path) == 0 {
			b.WriteString("CURRENT PATH: EMPTY (no courses yet)\n")
			continue
		}
		b.WriteString("CURRENT PATH:\n")
		for i, pc := range path {
			e := byID[pc.id]
			var pre []string
			for _, p := range e.prereqs {
				pre = append(pre, fmt.Sprintf("#%d", p))
			}
			needs := strings.Join(pre, ", ")
			if needs == "" {
				needs = "nothing"
			}
			teaches := strings.Join(taught[e.id], ", ")
			if teaches == "" {
				teaches = e.brief.Goal
			}
			fmt.Fprintf(&b, "%d. #%d %s [%s, %d days] needs: %s. Teaches: %s\n", i+1, e.id, e.title, e.brief.Level, e.brief.Days, needs, teaches)
		}
	}
	return b.String(), known, titles, nil
}

// CreateFromPrompt turns one request into courses and queues their writing.
func (d Deps) CreateFromPrompt(ctx context.Context, r Run, q *jobs.Queue, prompt, subjectID, by string) (map[string]any, error) {
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return nil, errors.New("empty request")
	}
	r.Progress("think", 0, 1, "Choosing the subject and what must come first")
	catalog, known, titles, err := d.promptCatalog(ctx, subjectID)
	if err != nil {
		return nil, err
	}
	if len(known) == 0 {
		return nil, errors.New("no subject to put the course in")
	}
	var plan promptPlan
	user := catalog + "\n\nREQUEST FROM THE ADMIN:\n" + prompt
	if subjectID != "" {
		user += "\n\nThe admin chose the subject: " + subjectID
	}
	if err := d.AI.chatInto(ctx, []Msg{{"system", FromPromptSystem()}, {"user", user}},
		Opts{Label: "course from prompt", JobID: r.JobID, MaxTokens: 8000}, &plan); err != nil {
		return nil, err
	}
	if subjectID != "" {
		plan.Subject = subjectID
	}
	if !known[plan.Subject] {
		why := strings.TrimSpace(plan.Reason)
		if why == "" {
			why = "no subject fits this request"
		}
		return nil, fmt.Errorf("no subject fits: %s. Make the subject first on /admin/subjects", undash(why))
	}
	if len(plan.Courses) == 0 {
		return nil, errors.New("the AI planned no course")
	}
	if len(plan.Courses) > MaxPromptCourses {
		plan.Courses = plan.Courses[len(plan.Courses)-MaxPromptCourses:]
	}
	r.Log("Subject: %s. %s", plan.Subject, undash(plan.Reason))
	// Existing titles: a new course must not repeat one.
	taken := map[string]int{}
	for id, t := range titles {
		taken[NormTitle(t)] = id
	}
	lang, release, translate := d.autopilotDefaults(ctx)
	made := map[string]int{} // normalized new title -> id
	var ids []int
	for i, c := range plan.Courses {
		last := i == len(plan.Courses)-1
		c.Title, c.Goal, c.Notes = strings.TrimSpace(undash(c.Title)), strings.TrimSpace(undash(c.Goal)), strings.TrimSpace(undash(c.Notes))
		if c.Title == "" || c.Goal == "" {
			continue
		}
		if id, ok := taken[NormTitle(c.Title)]; ok {
			// Already on the path: reuse it as a prerequisite.
			made[NormTitle(c.Title)] = id
			r.Log("Uses the existing course %q", c.Title)
			continue
		}
		level := strings.ToLower(c.Level)
		if level != "beginner" && level != "intermediate" && level != "advanced" {
			level = "beginner"
		}
		days := min(20, max(3, c.Days))
		if c.Days == 0 {
			days = 7
		}
		var pre []int
		for _, p := range c.Prereqs {
			switch v := p.(type) {
			case float64:
				if _, ok := titles[int(v)]; ok {
					pre = append(pre, int(v))
				}
			case string:
				if id, ok := made[NormTitle(v)]; ok {
					pre = append(pre, id)
				} else if id, ok := taken[NormTitle(v)]; ok {
					pre = append(pre, id)
				}
			}
		}
		notes := c.Notes
		if last {
			notes = strings.TrimSpace(notes + "\nThe admin asked for: " + prompt)
		}
		id, err := CreateCourse(ctx, d.DB, NewCourse{Title: c.Title, Goal: c.Goal, Level: level, Days: days, Notes: notes,
			PrimaryLang: lang, Release: release, Translate: translate, Prereqs: pre, SubjectID: plan.Subject})
		if err != nil {
			return nil, err
		}
		made[NormTitle(c.Title)] = id
		taken[NormTitle(c.Title)] = id
		ids = append(ids, id)
		r.Log("Created course #%d %q (%s, %d days)", id, c.Title, level, days)
	}
	if len(ids) == 0 {
		return map[string]any{"courses": ids}, errors.New("every course the AI named already exists")
	}
	// Plan each course here, then approve it and queue its writing. Jobs run
	// one at a time in order, so the chain is written in learning order.
	for i, id := range ids {
		inner := r.within("plan", i+1, len(ids))
		inner.Progress("plan", i+1, len(ids), fmt.Sprintf("Planning course %d of %d", i+1, len(ids)))
		if _, err := d.PlanCourse(ctx, inner, id); err != nil {
			return map[string]any{"courses": ids}, fmt.Errorf("planning course #%d: %v", id, err)
		}
		if _, err := d.DB.Exec(ctx, `update courses set status = 'approved' where id = $1`, id); err != nil {
			return nil, err
		}
		if _, err := d.DB.Exec(ctx, `update course_days set status = 'queued' where course_id = $1 and status in ('planned','failed')`, id); err != nil {
			return nil, err
		}
		if _, err := q.Enqueue(ctx, jobs.GenerateCourse, map[string]any{"courseId": id}, by); err != nil {
			return nil, err
		}
	}
	r.Log("%d %s planned and queued for writing", len(ids), map[bool]string{true: "course", false: "courses"}[len(ids) == 1])
	return map[string]any{"courses": ids, "subject": plan.Subject}, nil
}
