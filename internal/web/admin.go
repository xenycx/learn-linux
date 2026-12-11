package web

// The admin: courses, ideas, jobs and AI spend. English only, like before.
// Every page and action needs an admin user. Actions are plain form posts
// that redirect back (POST, redirect, GET), so they work without JS.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
	"golang.org/x/text/unicode/norm"

	"github.com/xenycx/learn-linux/internal/jobs"
	"github.com/xenycx/learn-linux/internal/lab"
	"github.com/xenycx/learn-linux/internal/learn"
)

func (s *Server) adminRoutes() {
	m := s.mux
	m.HandleFunc("GET /admin", s.admin(s.adminHome))
	m.HandleFunc("GET /admin/courses/{id}", s.admin(s.adminCourse))
	m.HandleFunc("GET /admin/jobs/{id}", s.admin(s.adminJob))
	m.HandleFunc("GET /admin/subjects", s.admin(s.adminSubjects))
	m.HandleFunc("GET /admin/subjects/new", s.admin(s.adminSubjectNew))
	m.HandleFunc("POST /admin/subjects/new", s.admin(s.adminSubjectSave))
	m.HandleFunc("POST /admin/subjects/draft", s.admin(s.adminSubjectDraft))
	m.HandleFunc("GET /admin/subjects/{id}", s.admin(s.adminSubjectEdit))
	m.HandleFunc("POST /admin/subjects/{id}", s.admin(s.adminSubjectSave))
	m.HandleFunc("GET /admin/api/live", s.admin(s.adminLive))
	m.HandleFunc("POST /admin/{action}", s.admin(s.adminHomeAction))
	m.HandleFunc("POST /admin/courses/{id}/{action}", s.admin(s.adminCourseAction))
	s.adminAIRoutes()
}

// admin wraps a handler: signed-in admins only.
func (s *Server) admin(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := UserOf(r)
		if u == nil {
			http.Redirect(w, r, "/login?next="+r.URL.Path, http.StatusSeeOther)
			return
		}
		if !u.IsAdmin() {
			http.Error(w, "Admins only", http.StatusForbidden)
			return
		}
		h(w, r)
	}
}

// ---------- shared reads ----------

type jobRow struct {
	ID        int
	Type      string
	Status    string
	Payload   map[string]any
	Log       []string
	Error     string
	Progress  *jobProgress
	CreatedAt time.Time
	StartedAt *time.Time
	Cost      float64
	TokensOut int
}

type jobProgress struct {
	Step    string `json:"step"`
	Current int    `json:"current"`
	Total   int    `json:"total"`
	Label   string `json:"label"`
	At      int64  `json:"at"`
}

func (j jobRow) Args() string {
	var out []string
	for k, v := range j.Payload {
		if b, ok := v.(map[string]any); ok {
			x, _ := json.Marshal(b)
			out = append(out, k+"="+string(x))
			continue
		}
		out = append(out, fmt.Sprintf("%s=%v", k, v))
	}
	return strings.Join(out, " ")
}

func (j jobRow) Last() string {
	if j.Error != "" {
		return strings.SplitN(j.Error, "\n", 2)[0]
	}
	if len(j.Log) > 0 {
		return j.Log[len(j.Log)-1]
	}
	return ""
}

func (j jobRow) Active() bool { return j.Status == "queued" || j.Status == "running" }

// recentJobs: the newest jobs, all or of one course (its days too).
func (s *Server) recentJobs(ctx context.Context, courseID int, dayIDs []int, limit int) ([]jobRow, error) {
	q := `select j.id, j.type, j.status, j.payload, j.log, coalesce(j.error, ''), j.result->'progress', j.created_at, j.started_at,
		coalesce(c.cost, 0), coalesce(c.out, 0)
		from jobs j left join (select job_id, sum(cost_usd)::float8 cost, sum(tokens_out)::int out from ai_calls group by job_id) c on c.job_id = j.id`
	args := []any{limit}
	if courseID > 0 {
		q += ` where (j.payload->>'courseId')::int = $2 or (j.payload->>'dayId')::int = any($3)`
		args = append(args, courseID, dayIDs)
	}
	q += ` order by j.id desc limit $1`
	rows, err := s.DB.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (jobRow, error) {
		var j jobRow
		var prog []byte
		err := r.Scan(&j.ID, &j.Type, &j.Status, &j.Payload, &j.Log, &j.Error, &prog, &j.CreatedAt, &j.StartedAt, &j.Cost, &j.TokensOut)
		if len(prog) > 0 && string(prog) != "null" {
			j.Progress = &jobProgress{}
			_ = json.Unmarshal(prog, j.Progress)
		}
		return j, err
	})
}

type spend struct {
	Total, Month, Day float64
	Calls             int
}

func (s *Server) spend(ctx context.Context) (sp spend, err error) {
	err = s.DB.QueryRow(ctx, `select coalesce(sum(cost_usd),0)::float8, coalesce(sum(cost_usd) filter (where created_at > now() - interval '30 days'),0)::float8,
		coalesce(sum(cost_usd) filter (where created_at > now() - interval '24 hours'),0)::float8, count(*)::int from ai_calls`).Scan(&sp.Total, &sp.Month, &sp.Day, &sp.Calls)
	return
}

const courseColsAdmin = `id, slug, title, summary, brief, primary_lang, prereq_course_ids, settings, status, published, position, created_at, subject_id`

func (s *Server) courseByID(ctx context.Context, id int) (*learn.Course, error) {
	c, err := scanCourseRow(s.DB.QueryRow(ctx, `select `+courseColsAdmin+` from courses where id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return c, err
}

func scanCourseRow(r pgx.Row) (*learn.Course, error) {
	var c learn.Course
	err := r.Scan(&c.ID, &c.Slug, &c.Title, &c.Summary, &c.Brief, &c.PrimaryLang, &c.PrereqIDs, &c.Settings, &c.Status, &c.Published, &c.Pos, &c.CreatedAt, &c.SubjectID)
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// ---------- dashboard ----------

type courseStats struct{ Total, Published, Review, Busy, Flagged, Stale, Written int }

type adminCourseRow struct {
	learn.Course
	Stats courseStats
}

func (c adminCourseRow) Name() string { return c.Title.Pick("en") }
func (c adminCourseRow) Other() string {
	if c.PrimaryLang == "en" {
		return "ka"
	}
	return "en"
}

type idea struct {
	ID        int
	Title     string
	Goal      string
	Level     string
	Days      int
	Rationale string
	Prereqs   []string
	SubjectID string
}

type adminHomeData struct {
	Courses  []adminCourseRow
	Ideas    []idea
	Jobs     []jobRow
	Spend    spend
	Pilot    any
	Stale    int
	Flagged  int
	Rechecks bool
	Suggests bool
	Busy     bool
	Flash    string
	FormIdea *idea
	Rejected []idea
	// Subjects is filled only when more than one subject exists, so course
	// rows and ideas show a subject tag, and the filter chips show, only then.
	Subjects map[string]*adminSubjectRow
	// SubjectList is every subject in order (selects).
	SubjectList []subjectRef
	// Filter is the ?subject= filter for courses and ideas ("" = all).
	Filter string
	// NewSubject is the subject the new-course form and Suggest start with.
	NewSubject string
	// AllCourses is every course (the prereq picker), Courses the filtered list.
	AllCourses []adminCourseRow
	OpenNew    bool
	// Placement banks: published courses with a usable bank, all published, first one without.
	Banks, BankTotal, BankMissing int
}

func releaseLabel(r string) string {
	switch r {
	case "on_complete":
		return "after previous day"
	case "daily":
		return "one per day"
	}
	return "all days at once"
}

func (s *Server) adminHome(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	d := adminHomeData{Flash: r.URL.Query().Get("ok")}
	rows, err := s.DB.Query(ctx, `select `+courseColsAdmin+` from courses order by position, id desc`)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	cs, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (adminCourseRow, error) {
		c, err := scanCourseRow(r)
		if err != nil {
			return adminCourseRow{}, err
		}
		return adminCourseRow{Course: *c}, nil
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	stats := map[int]courseStats{}
	srows, err := s.DB.Query(ctx, `select course_id, count(*)::int,
		count(*) filter (where status = 'published')::int,
		count(*) filter (where status in ('needs_review','failed'))::int,
		count(*) filter (where status in ('queued','generating','verifying','translating'))::int,
		count(*) filter (where status = 'published' and coalesce((verification->>'recheck')::boolean, false))::int,
		count(*) filter (where status = 'published' and workbook is not null and verified_with < $1)::int,
		count(*) filter (where workbook is not null and workbook <> '{}'::jsonb)::int
		from course_days group by course_id`, lab.VerifyVersion)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	for srows.Next() {
		var id int
		var st courseStats
		if err := srows.Scan(&id, &st.Total, &st.Published, &st.Review, &st.Busy, &st.Flagged, &st.Stale, &st.Written); err != nil {
			srows.Close()
			s.fail(w, r, err)
			return
		}
		stats[id] = st
	}
	srows.Close()
	for i := range cs {
		cs[i].Stats = stats[cs[i].ID]
		d.Stale += cs[i].Stats.Stale
		d.Flagged += cs[i].Stats.Flagged
	}
	d.AllCourses = cs
	d.NewSubject = learn.DefaultSubject
	if subs, err := s.Learn.Subjects(ctx, false); err != nil {
		logErr(r, err)
	} else {
		for _, sub := range subs {
			row := adminSubjectRow{Subject: sub}
			d.SubjectList = append(d.SubjectList, subjectRef{ID: sub.ID, Title: sub.Title.Pick("en"), Glyph: sub.Glyph, Colour: row.Colour()})
		}
		if len(subs) > 1 {
			d.Subjects = map[string]*adminSubjectRow{}
			for _, sub := range subs {
				d.Subjects[sub.ID] = &adminSubjectRow{Subject: sub}
			}
		}
	}
	q := r.URL.Query()
	if f := q.Get("subject"); f != "" && d.Subjects[f] != nil {
		d.Filter, d.NewSubject = f, f
	} else if f != "" {
		for _, sub := range d.SubjectList {
			if sub.ID == f {
				d.NewSubject = f
			}
		}
	}
	d.OpenNew = q.Get("new") == "1"
	for _, c := range cs {
		if d.Filter == "" || c.SubjectID == d.Filter {
			d.Courses = append(d.Courses, c)
		}
	}
	irows, err := s.DB.Query(ctx, `select id, title, goal, level, days, rationale, prereqs, subject_id from course_ideas
		where not used and ($1 = '' or subject_id = $1) order by id desc limit 20`, d.Filter)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	d.Ideas, err = pgx.CollectRows(irows, func(r pgx.CollectableRow) (idea, error) {
		var i idea
		err := r.Scan(&i.ID, &i.Title, &i.Goal, &i.Level, &i.Days, &i.Rationale, &i.Prereqs, &i.SubjectID)
		return i, err
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	rrows, err := s.DB.Query(ctx, `select id, title, goal, level, days, coalesce(reject_reason, ''), prereqs, subject_id from course_ideas
		where rejected and ($1 = '' or subject_id = $1) order by id desc limit 30`, d.Filter)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	d.Rejected, err = pgx.CollectRows(rrows, func(r pgx.CollectableRow) (idea, error) {
		var i idea
		err := r.Scan(&i.ID, &i.Title, &i.Goal, &i.Level, &i.Days, &i.Rationale, &i.Prereqs, &i.SubjectID)
		return i, err
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if id, _ := strconv.Atoi(r.URL.Query().Get("idea")); id > 0 {
		for i := range d.Ideas {
			if d.Ideas[i].ID == id {
				d.FormIdea = &d.Ideas[i]
				d.NewSubject = d.Ideas[i].SubjectID
			}
		}
	}
	if d.Jobs, err = s.recentJobs(ctx, 0, nil, 12); err != nil {
		s.fail(w, r, err)
		return
	}
	for _, j := range d.Jobs {
		if j.Active() {
			d.Busy = true
			d.Rechecks = d.Rechecks || j.Type == jobs.RecheckDays
			d.Suggests = d.Suggests || j.Type == jobs.SuggestCourses
		}
	}
	if d.Spend, err = s.spend(ctx); err != nil {
		s.fail(w, r, err)
		return
	}
	if s.Pilot != nil {
		if st, err := s.Pilot.Status(ctx); err == nil {
			d.Pilot = st
		} else {
			logErr(r, err)
		}
	}
	d.Banks, d.BankTotal, d.BankMissing = s.bankCounts(ctx)
	s.render(w, r, 200, "admin/home", Page{Lang: "en", Title: "Admin · Courses", Path: "/admin", Class: "admin", Data: d})
}

// Autopilot is what the admin needs from the autopilot package.
type Autopilot interface {
	Status(ctx context.Context) (any, error)
	Save(ctx context.Context, form map[string]string, enabled, translate, autoPublish bool) error
	Toggle(ctx context.Context, on bool) error
	RunNow(ctx context.Context) (string, error)
}

func back(w http.ResponseWriter, r *http.Request, to, msg string) {
	if msg != "" {
		sep := "?"
		if strings.Contains(to, "?") {
			sep = "&"
		}
		to += sep + "ok=" + urlQuery(msg)
	}
	http.Redirect(w, r, to, http.StatusSeeOther)
}

func urlQuery(s string) string {
	return strings.NewReplacer(" ", "+", "&", "%26", "#", "%23", "?", "%3F").Replace(s)
}

func formErr(w http.ResponseWriter, msg string) {
	http.Error(w, msg, http.StatusBadRequest)
}

func (s *Server) adminHomeAction(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if err := r.ParseForm(); err != nil {
		formErr(w, "bad form")
		return
	}
	uid := UserOf(r).ID
	f := r.PostForm
	switch r.PathValue("action") {
	case "create":
		title, goal, level := strings.TrimSpace(f.Get("title")), strings.TrimSpace(f.Get("goal")), strings.TrimSpace(f.Get("level"))
		days, _ := strconv.Atoi(f.Get("days"))
		lang := f.Get("primaryLang")
		release := f.Get("release")
		switch {
		case len(title) < 3 || len(title) > 120:
			formErr(w, "title: 3 to 120 characters")
			return
		case len(goal) < 5 || len(goal) > 600:
			formErr(w, "goal: 5 to 600 characters")
			return
		case len(level) < 2 || len(level) > 40:
			formErr(w, "level: 2 to 40 characters")
			return
		case days < 1 || days > 60:
			formErr(w, "days: 1 to 60")
			return
		}
		if lang != "ka" {
			lang = "en"
		}
		if release != "on_complete" && release != "daily" {
			release = "all"
		}
		var prereqs []int
		for _, p := range f["prereqs"] {
			if n, err := strconv.Atoi(p); err == nil {
				prereqs = append(prereqs, n)
			}
		}
		if prereqs == nil {
			prereqs = []int{}
		}
		subject, err := s.formSubject(ctx, f.Get("subjectId"))
		if err != nil {
			formErr(w, err.Error())
			return
		}
		slug, err := s.uniqueSlug(ctx, title)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		var id int
		ideaID, _ := strconv.Atoi(f.Get("ideaId"))
		err = s.DB.QueryRow(ctx, `insert into courses (slug, title, brief, primary_lang, prereq_course_ids, settings, idea_id, subject_id) values ($1, $2, $3, $4, $5, $6, nullif($7, 0), $8) returning id`,
			slug, map[string]string{lang: title}, learn.Brief{Goal: goal, Level: level, Days: days, Notes: strings.TrimSpace(f.Get("notes"))},
			lang, prereqs, learn.CourseSettings{Release: release, Translate: f.Get("translate") == "on"}, ideaID, subject).Scan(&id)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if ideaID > 0 {
			_, _ = s.DB.Exec(ctx, `update course_ideas set used = true where id = $1`, ideaID)
		}
		if _, err := s.Jobs.Enqueue(ctx, jobs.PlanCourse, map[string]any{"courseId": id}, uid); err != nil {
			s.fail(w, r, err)
			return
		}
		http.Redirect(w, r, fmt.Sprintf("/admin/courses/%d", id), http.StatusSeeOther)
		return
	case "createFromPrompt":
		prompt := strings.TrimSpace(f.Get("prompt"))
		if len(prompt) < 5 || len(prompt) > 1000 {
			formErr(w, "Say what to learn in 5 to 1000 characters")
			return
		}
		sub := strings.TrimSpace(f.Get("subjectId"))
		// A picked suggestion: mark it used, and keep its subject.
		if ideaID, _ := strconv.Atoi(f.Get("ideaId")); ideaID > 0 {
			var isub string
			if s.DB.QueryRow(ctx, `update course_ideas set used = true where id = $1 returning subject_id`, ideaID).Scan(&isub) == nil && sub == "" {
				sub = isub
			}
		}
		if sub != "" {
			if _, err := s.formSubject(ctx, sub); err != nil {
				formErr(w, err.Error())
				return
			}
		}
		s.enqueueBack(w, r, jobs.CreateFromPrompt, map[string]any{"prompt": prompt, "subjectId": sub, "by": uid}, "/admin", "Working on it: the AI picks the subject and what must come first")
	case "recheck":
		s.enqueueBack(w, r, jobs.RecheckDays, map[string]any{"force": true}, "/admin", "Re-check queued")
	case "suggest":
		subject, err := s.formSubject(ctx, f.Get("subjectId"))
		if err != nil {
			formErr(w, err.Error())
			return
		}
		to := "/admin?new=1"
		if f.Get("filter") != "" {
			to += "&subject=" + subject
		}
		s.enqueueBack(w, r, jobs.SuggestCourses, map[string]any{"subjectId": subject}, to, "Asking the AI for "+subject+" ideas")
	case "rejectIdea":
		id, _ := strconv.Atoi(f.Get("id"))
		why := strings.TrimSpace(f.Get("reason"))
		if len(why) > 300 {
			why = why[:300]
		}
		_, err := s.DB.Exec(ctx, `update course_ideas set used = true, rejected = true, reject_reason = nullif($2, '') where id = $1`, id, why)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		back(w, r, "/admin?new=1", "Idea rejected. The AI will not suggest anything like it.")
	case "unrejectIdea":
		id, _ := strconv.Atoi(f.Get("id"))
		_, _ = s.DB.Exec(ctx, `update course_ideas set used = false, rejected = false, reject_reason = null where id = $1 and rejected`, id)
		back(w, r, "/admin?new=1", "Idea is back in the list")
	case "autopilotSave", "autopilotToggle", "autopilotRunNow":
		if s.Pilot == nil {
			formErr(w, "The autopilot is not running in this server")
			return
		}
		var err error
		msg := "Saved"
		switch r.PathValue("action") {
		case "autopilotSave":
			vals := map[string]string{}
			for _, k := range []string{"dailyBudgetUsd", "tickMinutes", "maxCourses", "minDays", "maxDays", "primaryLang", "release"} {
				vals[k] = f.Get(k)
			}
			err = s.Pilot.Save(ctx, vals, f.Get("enabled") == "on", f.Get("translate") == "on", f.Get("autoPublish") == "on")
		case "autopilotToggle":
			err = s.Pilot.Toggle(ctx, f.Get("on") == "1")
		default:
			msg, err = s.Pilot.RunNow(ctx)
		}
		if err != nil {
			formErr(w, err.Error())
			return
		}
		back(w, r, "/admin", msg)
	default:
		http.NotFound(w, r)
	}
}

// formSubject checks a subject id from a form ("" = linux).
func (s *Server) formSubject(ctx context.Context, id string) (string, error) {
	if id == "" {
		return learn.DefaultSubject, nil
	}
	sub, err := s.Learn.SubjectByID(ctx, id)
	if err != nil {
		return "", err
	}
	if sub == nil {
		return "", errors.New("no such subject")
	}
	return sub.ID, nil
}

func (s *Server) enqueueBack(w http.ResponseWriter, r *http.Request, typ string, payload map[string]any, to, msg string) {
	if _, err := s.Jobs.Enqueue(r.Context(), typ, payload, UserOf(r).ID); err != nil {
		s.fail(w, r, err)
		return
	}
	back(w, r, to, msg)
}

var slugBad = regexp.MustCompile(`[^\w\s-]`)
var slugSep = regexp.MustCompile(`[\s_-]+`)

// Slugify matches the old slugify: lower case, accents dropped, dashes.
func Slugify(s string) string {
	s = strings.ToLower(norm.NFKD.String(s))
	s = strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		return r
	}, s)
	s = slugBad.ReplaceAllString(s, "")
	s = slugSep.ReplaceAllString(strings.TrimSpace(s), "-")
	if len(s) > 48 {
		s = s[:48]
	}
	if s == "" {
		s = "course-" + strconv.FormatInt(time.Now().UnixMilli(), 36)
	}
	return s
}

func (s *Server) uniqueSlug(ctx context.Context, title string) (string, error) {
	base := Slugify(title)
	slug := base
	for i := 2; ; i++ {
		var n int
		if err := s.DB.QueryRow(ctx, `select count(*) from courses where slug = $1`, slug).Scan(&n); err != nil {
			return "", err
		}
		if n == 0 {
			return slug, nil
		}
		slug = fmt.Sprintf("%s-%d", base, i)
	}
}

// ---------- job log ----------

func (s *Server) adminJob(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(r.PathValue("id"))
	var j jobRow
	var prog []byte
	err := s.DB.QueryRow(r.Context(), `select j.id, j.type, j.status, j.payload, j.log, coalesce(j.error, ''), j.result->'progress', j.created_at, j.started_at,
		coalesce((select sum(cost_usd)::float8 from ai_calls where job_id = j.id), 0), coalesce((select sum(tokens_out)::int from ai_calls where job_id = j.id), 0)
		from jobs j where j.id = $1`, id).Scan(&j.ID, &j.Type, &j.Status, &j.Payload, &j.Log, &j.Error, &prog, &j.CreatedAt, &j.StartedAt, &j.Cost, &j.TokensOut)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if len(prog) > 0 && string(prog) != "null" {
		j.Progress = &jobProgress{}
		_ = json.Unmarshal(prog, j.Progress)
	}
	s.render(w, r, 200, "admin/job", Page{Lang: "en", Title: fmt.Sprintf("Admin · Job #%d", j.ID), Path: "/admin", Class: "admin", Data: j})
}

// ---------- live progress ----------

type liveJob struct {
	ID       int          `json:"id"`
	Type     string       `json:"type"`
	Status   string       `json:"status"`
	Course   int          `json:"courseId,omitempty"`
	Day      int          `json:"dayId,omitempty"`
	Progress *jobProgress `json:"progress"`
	Log      []string     `json:"log"`
	Since    int64        `json:"since"`
	Queued   int          `json:"queued"`
}

// adminLive: the running job (or nothing) for the live card, polled every 2 s.
func (s *Server) adminLive(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var out struct {
		Job    *liveJob `json:"job"`
		Queued int      `json:"queued"`
		Done   []int    `json:"done"`
	}
	_ = s.DB.QueryRow(ctx, `select count(*)::int from jobs where status = 'queued'`).Scan(&out.Queued)
	var j liveJob
	var payload map[string]any
	var prog []byte
	var started *time.Time
	err := s.DB.QueryRow(ctx, `select id, type, status, payload, (select coalesce(jsonb_agg(x), '[]') from (select x from jsonb_array_elements_text(log) x offset greatest(jsonb_array_length(log) - 6, 0)) t), result->'progress', started_at
		from jobs where status = 'running' order by id limit 1`).Scan(&j.ID, &j.Type, &j.Status, &payload, &j.Log, &prog, &started)
	if err == nil {
		if v, ok := payload["courseId"].(float64); ok {
			j.Course = int(v)
		}
		if v, ok := payload["dayId"].(float64); ok {
			j.Day = int(v)
		}
		if len(prog) > 0 && string(prog) != "null" {
			j.Progress = &jobProgress{}
			_ = json.Unmarshal(prog, j.Progress)
		}
		if started != nil {
			j.Since = started.UnixMilli()
		}
		out.Job = &j
	}
	// Jobs that ended in the last 10 s, so pages can reload once.
	rows, err := s.DB.Query(ctx, `select id from jobs where finished_at > now() - interval '10 seconds'`)
	if err == nil {
		out.Done, _ = pgx.CollectRows(rows, pgx.RowTo[int])
	}
	if out.Done == nil {
		out.Done = []int{}
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(out)
}
