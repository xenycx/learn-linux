package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/xenycx/learn-linux/internal/crew"
	"github.com/xenycx/learn-linux/internal/jobs"
	"github.com/xenycx/learn-linux/internal/lab"
	"github.com/xenycx/learn-linux/internal/learn"
	"github.com/xenycx/learn-linux/internal/social"
)

type failLine struct{ ID, Phase, Problem string }

type adminDay struct {
	ID       int
	Day      int
	Plan     learn.DayPlan
	Status   string
	Note     string
	Version  int
	Langs    []string
	Flagged  bool
	Stale    bool
	Failures []string
}

func (d adminDay) Introduced() string {
	var ids []string
	for _, c := range d.Plan.ConceptsIntroduced {
		ids = append(ids, c.ID)
	}
	return strings.Join(ids, ", ")
}

type bankView struct {
	Status    string
	Version   int
	Error     string
	UpdatedAt time.Time
	Langs     []string
	Quizzes   []struct{ ID, Question, Answer string }
	Tasks     []struct{ ID, Task string }
}

type adminCourseData struct {
	Course learn.Course
	Name   string
	Others []struct {
		ID    int
		Title string
		On    bool
	}
	Days    []adminDay
	Jobs    []jobRow
	Bank    *bankView
	Badge   social.CourseBadge
	CrewAll []crew.Member
	Busy    bool
	Flash   string
	Release string
	Written bool // some day has a workbook
	// Subjects is every subject (the Move select shows when there are 2+).
	Subjects []subjectRef
	Subject  subjectRef
	Certs    int // certificates for this course (they stay valid on a move)
}

func (s *Server) adminCourse(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, _ := strconv.Atoi(r.PathValue("id"))
	c, err := s.courseByID(ctx, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if c == nil {
		http.NotFound(w, r)
		return
	}
	d := adminCourseData{Course: *c, Name: c.Title.Pick("en"), Flash: r.URL.Query().Get("ok"), Release: releaseLabel(c.Settings.Release)}
	rows, err := s.DB.Query(ctx, `select id, title from courses where id <> $1 order by position, id`, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	for rows.Next() {
		var o struct {
			ID    int
			Title string
			On    bool
		}
		var t learn.I18n
		if err := rows.Scan(&o.ID, &t); err != nil {
			rows.Close()
			s.fail(w, r, err)
			return
		}
		o.Title = t.Pick("en")
		for _, p := range c.PrereqIDs {
			o.On = o.On || p == o.ID
		}
		d.Others = append(d.Others, o)
	}
	rows.Close()
	drows, err := s.DB.Query(ctx, `select id, day, plan, status, coalesce(note, ''), version, coalesce(workbook, '{}'::jsonb), verification, verified_with from course_days where course_id = $1 order by day`, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var dayIDs []int
	for drows.Next() {
		var a adminDay
		var wb map[string]json.RawMessage
		var ver []byte
		var with int
		if err := drows.Scan(&a.ID, &a.Day, &a.Plan, &a.Status, &a.Note, &a.Version, &wb, &ver, &with); err != nil {
			drows.Close()
			s.fail(w, r, err)
			return
		}
		for l := range wb {
			a.Langs = append(a.Langs, l)
		}
		d.Written = d.Written || len(wb) > 0
		var v struct {
			Recheck  bool       `json:"recheck"`
			Failures []failLine `json:"failures"`
			Rewrite  []failLine `json:"rewrite"`
		}
		_ = json.Unmarshal(ver, &v)
		a.Flagged = a.Status == "published" && v.Recheck
		a.Stale = a.Status == "published" && len(wb) > 0 && with < lab.VerifyVersion
		for _, f := range v.Failures {
			a.Failures = append(a.Failures, fmt.Sprintf("%s [%s] %s", f.ID, f.Phase, f.Problem))
		}
		for _, f := range v.Rewrite {
			a.Failures = append(a.Failures, fmt.Sprintf("rewrite: %s [%s] %s", f.ID, f.Phase, f.Problem))
		}
		d.Days = append(d.Days, a)
		dayIDs = append(dayIDs, a.ID)
	}
	drows.Close()
	if dayIDs == nil {
		dayIDs = []int{}
	}
	if d.Jobs, err = s.recentJobs(ctx, id, dayIDs, 10); err != nil {
		s.fail(w, r, err)
		return
	}
	for _, j := range d.Jobs {
		d.Busy = d.Busy || j.Active()
	}
	if d.Bank, err = s.bankView(ctx, id, c.PrimaryLang); err != nil {
		s.fail(w, r, err)
		return
	}
	var braw []byte
	_ = s.DB.QueryRow(ctx, `select badge from courses where id = $1`, id).Scan(&braw)
	_ = json.Unmarshal(braw, &d.Badge)
	d.CrewAll = crew.All()
	if d.Subjects, err = s.subjectRefs(ctx); err != nil {
		logErr(r, err)
	}
	d.Subject = subjectRef{ID: c.SubjectID, Title: c.SubjectID, Glyph: "?", Colour: "#888"}
	for _, sub := range d.Subjects {
		if sub.ID == c.SubjectID {
			d.Subject = sub
		}
	}
	_ = s.DB.QueryRow(ctx, `select count(*)::int from certificates where course_id = $1`, id).Scan(&d.Certs)
	if d.Flash == "" && r.URL.Query().Get("flash") == "badge" {
		d.Flash = "Badge saved."
	}
	s.render(w, r, 200, "admin/course", Page{Lang: "en", Title: "Admin · " + d.Name, Path: "/admin", Class: "admin", Data: d})
}

func (s *Server) bankView(ctx context.Context, courseID int, lang string) (*bankView, error) {
	var b bankView
	var items map[string]learn.PlacementBank
	err := s.DB.QueryRow(ctx, `select status, version, coalesce(error, ''), updated_at, items from placement_banks where course_id = $1`, courseID).
		Scan(&b.Status, &b.Version, &b.Error, &b.UpdatedAt, &items)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	for l := range items {
		b.Langs = append(b.Langs, l)
	}
	main, ok := items[lang]
	if !ok {
		for _, v := range items {
			main, ok = v, true
			break
		}
	}
	if ok {
		for _, q := range main.Quizzes {
			ans := ""
			if q.Answer >= 0 && q.Answer < len(q.Options) {
				ans = q.Options[q.Answer]
			}
			b.Quizzes = append(b.Quizzes, struct{ ID, Question, Answer string }{q.ID, q.Question, ans})
		}
		for _, t := range main.Tasks {
			b.Tasks = append(b.Tasks, struct{ ID, Task string }{t.ID, t.Task})
		}
	}
	return &b, nil
}

var listSplit = regexp.MustCompile(`[,\s]+`)

func splitList(s string) []string {
	out := []string{}
	for _, p := range listSplit.Split(strings.TrimSpace(s), -1) {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func orStr(a, b string) string {
	if a = strings.TrimSpace(a); a != "" {
		return a
	}
	return b
}

func (s *Server) adminCourseAction(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, _ := strconv.Atoi(r.PathValue("id"))
	if err := r.ParseForm(); err != nil {
		formErr(w, "bad form")
		return
	}
	f := r.PostForm
	here := fmt.Sprintf("/admin/courses/%d", id)
	dayID, _ := strconv.Atoi(f.Get("id"))
	c, err := s.courseByID(ctx, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if c == nil {
		http.NotFound(w, r)
		return
	}
	exec := func(msg string, q string, args ...any) {
		if _, err := s.DB.Exec(ctx, q, args...); err != nil {
			s.fail(w, r, err)
			return
		}
		ForgetCrews()
		back(w, r, here, msg)
	}
	switch r.PathValue("action") {
	case "settings":
		title, summary := c.Title, c.Summary
		if title == nil {
			title = learn.I18n{}
		}
		if summary == nil {
			summary = learn.I18n{}
		}
		for _, l := range []string{"en", "ka"} {
			title[l] = orStr(f.Get("title_"+l), title[l])
			summary[l] = orStr(f.Get("summary_"+l), summary[l])
			if title[l] == "" {
				delete(title, l)
			}
			if summary[l] == "" {
				delete(summary, l)
			}
		}
		b := c.Brief
		b.Goal = orStr(f.Get("goal"), b.Goal)
		b.Notes = strings.TrimSpace(f.Get("notes"))
		b.Level = orStr(f.Get("level"), b.Level)
		if n, _ := strconv.Atoi(f.Get("days")); n > 0 {
			b.Days = n
		}
		st := learn.CourseSettings{Release: orStr(f.Get("release"), c.Settings.Release), Translate: f.Get("translate") == "on"}
		pre := []int{}
		for _, p := range f["prereqs"] {
			if n, _ := strconv.Atoi(p); n > 0 {
				pre = append(pre, n)
			}
		}
		pos, _ := strconv.Atoi(f.Get("position"))
		exec("Saved", `update courses set title = $2, summary = $3, brief = $4, settings = $5, prereq_course_ids = $6, position = $7 where id = $1`,
			id, title, summary, b, st, pre, pos)
	case "subject":
		to, err := s.formSubject(ctx, f.Get("subjectId"))
		if err != nil {
			formErr(w, err.Error())
			return
		}
		if to == c.SubjectID {
			back(w, r, here, "")
			return
		}
		if err := s.moveCourseSubject(ctx, c, to); err != nil {
			s.fail(w, r, err)
			return
		}
		ForgetCrews()
		back(w, r, here, "Moved to "+to)
	case "publish":
		exec("Done", `update courses set published = $2 where id = $1`, id, f.Get("on") == "1")
	case "replan":
		s.enqueueBack(w, r, jobs.PlanCourse, map[string]any{"courseId": id}, here, "Planning again")
	case "saveDay":
		var plan learn.DayPlan
		if err := s.DB.QueryRow(ctx, `select plan from course_days where id = $1 and course_id = $2`, dayID, id).Scan(&plan); err != nil {
			http.NotFound(w, r)
			return
		}
		prev := map[string]int{}
		for i, c := range plan.ConceptsIntroduced {
			prev[c.ID] = i
		}
		old := plan.ConceptsIntroduced
		plan.ConceptsIntroduced = plan.ConceptsIntroduced[:0:0]
		for _, cid := range splitList(f.Get("introduced")) {
			if i, ok := prev[cid]; ok {
				plan.ConceptsIntroduced = append(plan.ConceptsIntroduced, old[i])
				continue
			}
			parts := strings.Split(cid, ".")
			name := strings.Join(parts[min(1, len(parts)-1):], " ")
			plan.ConceptsIntroduced = append(plan.ConceptsIntroduced, struct {
				ID          string `json:"id"`
				Name        string `json:"name"`
				Description string `json:"description"`
			}{cid, name, ""})
		}
		plan.Title = orStr(f.Get("title"), plan.Title)
		plan.Objectives = []string{}
		for _, o := range strings.Split(f.Get("objectives"), "\n") {
			if o = strings.TrimSpace(o); o != "" {
				plan.Objectives = append(plan.Objectives, o)
			}
		}
		plan.Lab = "terminal"
		if f.Get("lab") == "concept" {
			plan.Lab = "concept"
		}
		plan.ConceptsReinforced = splitList(f.Get("reinforced"))
		exec("Day saved", `update course_days set plan = $2, note = nullif($3, '') where id = $1`, dayID, plan, strings.TrimSpace(f.Get("note")))
	case "addDay":
		var n int
		_ = s.DB.QueryRow(ctx, `select coalesce(max(day), 0)::int from course_days where course_id = $1`, id).Scan(&n)
		plan := map[string]any{"day": n + 1, "title": "New day", "objectives": []string{"..."}, "concepts_introduced": []any{}, "concepts_reinforced": []any{}, "lab": "terminal", "estimated_minutes": 30}
		exec("Day added", `insert into course_days (course_id, day, plan) values ($1, $2, $3)`, id, n+1, plan)
	case "deleteDay":
		tx, err := s.DB.Begin(ctx)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		defer tx.Rollback(ctx)
		var n int
		if err := tx.QueryRow(ctx, `delete from course_days where id = $1 and course_id = $2 returning day`, dayID, id).Scan(&n); err == nil {
			_, _ = tx.Exec(ctx, `update course_days set day = day - 1 where course_id = $1 and day > $2`, id, n)
		}
		if err := tx.Commit(ctx); err != nil {
			s.fail(w, r, err)
			return
		}
		ForgetCrews()
		back(w, r, here, "Day deleted")
	case "move":
		dir, _ := strconv.Atoi(f.Get("dir"))
		var ids, nums []int
		rows, err := s.DB.Query(ctx, `select id, day from course_days where course_id = $1 order by day`, id)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		for rows.Next() {
			var a, b int
			_ = rows.Scan(&a, &b)
			ids, nums = append(ids, a), append(nums, b)
		}
		rows.Close()
		i := -1
		for k, v := range ids {
			if v == dayID {
				i = k
			}
		}
		j := i + dir
		if i < 0 || j < 0 || j >= len(ids) {
			back(w, r, here, "")
			return
		}
		tx, err := s.DB.Begin(ctx)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		defer tx.Rollback(ctx)
		_, _ = tx.Exec(ctx, `update course_days set day = -1 where id = $1`, ids[i])
		_, _ = tx.Exec(ctx, `update course_days set day = $2 where id = $1`, ids[j], nums[i])
		_, _ = tx.Exec(ctx, `update course_days set day = $2 where id = $1`, ids[i], nums[j])
		if err := tx.Commit(ctx); err != nil {
			s.fail(w, r, err)
			return
		}
		ForgetCrews()
		back(w, r, here, "")
	case "approve":
		if _, err := s.DB.Exec(ctx, `update courses set status = 'approved' where id = $1`, id); err != nil {
			s.fail(w, r, err)
			return
		}
		_, _ = s.DB.Exec(ctx, `update course_days set status = 'queued' where course_id = $1 and status in ('planned','failed')`, id)
		s.enqueueBack(w, r, jobs.GenerateCourse, map[string]any{"courseId": id}, here, "Writing the days")
	case "generateNext":
		var next int
		err := s.DB.QueryRow(ctx, `select id from course_days where course_id = $1 and status in ('planned','failed','queued') order by day limit 1`, id).Scan(&next)
		if err != nil {
			formErr(w, "Every day is already written")
			return
		}
		_, _ = s.DB.Exec(ctx, `update courses set status = 'approved' where id = $1`, id)
		_, _ = s.DB.Exec(ctx, `update course_days set status = 'queued' where id = $1`, next)
		s.enqueueBack(w, r, jobs.WriteDay, map[string]any{"dayId": next}, here, "Writing the next day")
	case "regenerate":
		// A live day flagged by the re-check stays visible until its rewrite passes.
		_, err := s.DB.Exec(ctx, `update course_days set note = nullif($2, ''),
			status = case when status = 'published' and coalesce((verification->>'recheck')::boolean, false) then status else 'queued' end
			where id = $1 and course_id = $3`, dayID, strings.TrimSpace(f.Get("note")), id)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		s.enqueueBack(w, r, jobs.WriteDay, map[string]any{"dayId": dayID}, here, "Rewriting the day")
	case "translate":
		s.enqueueBack(w, r, jobs.TranslateDay, map[string]any{"dayId": dayID}, here, "Translating")
	case "setStatus":
		st := f.Get("status")
		if st != "published" && st != "needs_review" && st != "planned" {
			formErr(w, "bad status")
			return
		}
		exec("Status set", `update course_days set status = $2 where id = $1 and course_id = $3`, dayID, st, id)
	case "placement":
		var n int
		_ = s.DB.QueryRow(ctx, `select count(*)::int from course_days where course_id = $1 and status = 'published'`, id).Scan(&n)
		if n == 0 {
			formErr(w, "Publish at least one day first")
			return
		}
		_, err := s.DB.Exec(ctx, `insert into placement_banks (course_id, status) values ($1, 'queued')
			on conflict (course_id) do update set status = 'queued', error = null, updated_at = now()`, id)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		s.enqueueBack(w, r, jobs.PlacementBank, map[string]any{"courseId": id}, here, "Writing the placement test")
	case "recheck":
		s.enqueueBack(w, r, jobs.RecheckDays, map[string]any{"courseId": id, "force": true}, here, "Re-check queued")
	case "cancelJobs":
		_, _ = s.DB.Exec(ctx, `update jobs set status = 'cancelled' where status in ('queued','running') and (payload->>'courseId')::int = $1`, id)
		exec("Jobs stopped", `update placement_banks set status = 'failed', error = 'stopped by the admin' where course_id = $1 and status = 'queued'`, id)
	case "reject":
		// Only for a course with nothing written yet: stop its jobs, delete it,
		// and remember its idea as rejected so the AI never offers it again.
		var written int
		_ = s.DB.QueryRow(ctx, `select count(*)::int from course_days where course_id = $1 and workbook is not null and workbook <> '{}'::jsonb`, id).Scan(&written)
		if written > 0 {
			formErr(w, "This course already has written days. Hide or delete it instead.")
			return
		}
		why := strings.TrimSpace(f.Get("reason"))
		if len(why) > 300 {
			why = why[:300]
		}
		tx, err := s.DB.Begin(ctx)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		defer tx.Rollback(ctx)
		_, _ = tx.Exec(ctx, `update jobs set status = 'cancelled' where status in ('queued','running')
			and ((payload->>'courseId')::int = $1 or (payload->>'dayId')::int in (select id from course_days where course_id = $1))`, id)
		title := c.Title.Pick("en")
		var ideaID int
		_ = tx.QueryRow(ctx, `select coalesce(idea_id, 0) from courses where id = $1`, id).Scan(&ideaID)
		if ideaID == 0 { // older courses: find the idea by its title
			_ = tx.QueryRow(ctx, `select id from course_ideas where lower(title) = lower($1) order by id desc limit 1`, title).Scan(&ideaID)
		}
		if ideaID > 0 {
			_, err = tx.Exec(ctx, `update course_ideas set used = true, rejected = true, reject_reason = nullif($2, '') where id = $1`, ideaID, why)
		} else {
			_, err = tx.Exec(ctx, `insert into course_ideas (title, goal, level, days, used, rejected, reject_reason, subject_id) values ($1, $2, $3, $4, true, true, nullif($5, ''), $6)`,
				title, c.Brief.Goal, c.Brief.Level, max(c.Brief.Days, 1), why, orStr(c.SubjectID, learn.DefaultSubject))
		}
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if _, err := tx.Exec(ctx, `delete from courses where id = $1`, id); err != nil {
			s.fail(w, r, err)
			return
		}
		if err := tx.Commit(ctx); err != nil {
			s.fail(w, r, err)
			return
		}
		ForgetCrews()
		back(w, r, "/admin", "Course rejected. The AI will not suggest anything like it.")
	case "delete":
		if _, err := s.DB.Exec(ctx, `delete from courses where id = $1`, id); err != nil {
			s.fail(w, r, err)
			return
		}
		ForgetCrews()
		back(w, r, "/admin", "Course deleted")
	default:
		http.NotFound(w, r)
	}
}
