package web

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/xenycx/learn-linux/internal/crew"
	"github.com/xenycx/learn-linux/internal/i18n"
	"github.com/xenycx/learn-linux/internal/learn"
	"github.com/xenycx/learn-linux/internal/workbook"
)

func (s *Server) pageRoutes() {
	m := s.mux
	for _, l := range i18n.Langs {
		m.HandleFunc("GET /"+l+"", s.lang(l, s.home))
		m.HandleFunc("GET /"+l+"/c/{slug}", s.lang(l, s.course))
		m.HandleFunc("GET /"+l+"/c/{slug}/day/{n}", s.lang(l, s.day))
		m.HandleFunc("GET /"+l+"/c/{slug}/day/{n}/{step}", s.lang(l, s.day))
		m.HandleFunc("GET /"+l+"/c/{slug}/certificate", s.lang(l, s.certificate))
		m.HandleFunc("GET /"+l+"/login", s.lang(l, s.login))
		m.HandleFunc("GET /"+l+"/me", s.lang(l, s.me))
		m.HandleFunc("GET /"+l+"/placement", s.lang(l, s.placement))
		m.HandleFunc("GET /"+l+"/review/{id}", s.lang(l, s.review))
		m.HandleFunc("GET /"+l+"/review/{id}/{step}", s.lang(l, s.review))
		m.HandleFunc("POST /"+l+"/me/review", s.lang(l, s.requestReview))
	}
	m.HandleFunc("POST /api/attempt", s.apiAttempt)
	m.HandleFunc("POST /api/progress", s.apiProgress)
	m.HandleFunc("POST /api/merge", s.apiMerge)
	m.HandleFunc("POST /api/placement", s.apiPlacement)
	m.HandleFunc("POST /api/quiz", s.apiQuiz)
	m.HandleFunc("POST /api/crew", s.apiCrew)
	m.HandleFunc("POST /api/tz", s.apiTZ)
}

// lang checks the language segment and remembers it in a cookie.
func (s *Server) lang(l string, h func(http.ResponseWriter, *http.Request, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie("lang"); err != nil || c.Value != l {
			http.SetCookie(w, &http.Cookie{Name: "lang", Value: l, Path: "/", MaxAge: 31536000, SameSite: http.SameSiteLaxMode})
		}
		h(w, r, l)
	}
}

func (s *Server) notFound(w http.ResponseWriter, r *http.Request, lang string) {
	s.render(w, r, http.StatusNotFound, "notfound", Page{Lang: lang, Title: i18n.T(lang, "notFound"), Path: ""})
}

func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	logErr(r, err)
	http.Error(w, "Something broke on our side. Try again.", http.StatusInternalServerError)
}

func logErr(r *http.Request, err error) { fmt.Printf("error %s %s: %v\n", r.Method, r.URL.Path, err) }

func userID(r *http.Request) string {
	if u := UserOf(r); u != nil {
		return u.ID
	}
	return ""
}

// ---------- home ----------

type pathItem struct {
	learn.PathEntry
	Title, Summary string
	Days           int
	Crew           []string
	State          string // done, next, open, later
	Index          int
}

type homeData struct {
	Items     []pathItem
	Next      *pathItem
	Placement bool
	SignedIn  bool
	Roster    []crew.Member
}

func (s *Server) home(w http.ResponseWriter, r *http.Request, lang string) {
	ctx := r.Context()
	entries, err := s.Learn.PathCourses(ctx, userID(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	crews, err := s.courseCrews(ctx)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	done := func(id int) bool {
		for _, e := range entries {
			if e.ID == id {
				return e.Passed || (e.Total > 0 && e.Done >= e.Total)
			}
		}
		return false
	}
	next, hasNext := learn.NextCourse(entries, done)
	d := homeData{Placement: s.Learn.PlacementAvailable(ctx), SignedIn: UserOf(r) != nil, Roster: crew.Shelf()}
	for i, e := range entries {
		it := pathItem{PathEntry: e, Title: e.Title.Pick(lang), Summary: e.Summary.Pick(lang), Days: max(e.Total, e.Brief.Days), Crew: crews[e.ID], Index: i + 1}
		switch {
		case done(e.ID):
			it.State = "done"
		case hasNext && e.ID == next.ID:
			it.State = "next"
		case e.Done > 0:
			it.State = "open"
		default:
			it.State = "later"
		}
		d.Items = append(d.Items, it)
	}
	for i := range d.Items {
		if d.Items[i].State == "next" {
			d.Next = &d.Items[i]
		}
	}
	s.render(w, r, 200, "home", Page{Lang: lang, Title: i18n.T(lang, "siteName"), Path: "", Class: "home", Data: d})
}

// courseCrews: the commands each published course introduces, from the
// day plans (cmd.* concepts), in order, without repeats.
func (s *Server) courseCrews(ctx context.Context) (map[int][]string, error) {
	crewCache.mu.Lock()
	defer crewCache.mu.Unlock()
	if crewCache.data != nil && time.Since(crewCache.at) < time.Minute {
		return crewCache.data, nil
	}
	out, err := s.loadCourseCrews(ctx)
	if err == nil {
		crewCache.data, crewCache.at = out, time.Now()
	}
	return out, err
}

// crewCache keeps courseCrews for a minute: it reads every day plan.
var crewCache struct {
	mu   sync.Mutex
	data map[int][]string
	at   time.Time
}

// ForgetCrews drops the cache after an admin change.
func ForgetCrews() {
	crewCache.mu.Lock()
	crewCache.data = nil
	crewCache.mu.Unlock()
}

func (s *Server) loadCourseCrews(ctx context.Context) (map[int][]string, error) {
	rows, err := s.DB.Query(ctx, `select d.course_id, d.plan from course_days d join courses c on c.id = d.course_id where c.published order by d.course_id, d.day`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int][]string{}
	for rows.Next() {
		var id int
		var p learn.DayPlan
		if err := rows.Scan(&id, &p); err != nil {
			return nil, err
		}
		for _, n := range crew.FromConcepts(p.IntroducedIDs()) {
			if !slices.Contains(out[id], n) {
				out[id] = append(out[id], n)
			}
		}
	}
	return out, rows.Err()
}

// ---------- course ----------

type dayRow struct {
	N       int
	ID      int
	Title   string
	Summary string
	Minutes int
	Lab     string
	Unlock  string
	Done    bool
	Crew    []string
	Href    string
}

type courseLink struct {
	Slug, Title string
}

type courseData struct {
	Course   learn.Course
	Title    string
	Summary  string
	Days     []dayRow
	Done     int
	Ready    int
	Crew     []string
	Before   []courseLink
	After    []courseLink
	Passed   bool
	Resume   *dayRow
	SignedIn bool
}

func (s *Server) loadCourse(ctx context.Context, r *http.Request, slug string) (*learn.Course, bool) {
	c, err := s.Learn.CourseBySlug(ctx, slug)
	if err != nil || c == nil {
		return nil, false
	}
	u := UserOf(r)
	if !c.Published && (u == nil || !u.IsAdmin()) {
		return nil, false
	}
	return c, true
}

func (s *Server) course(w http.ResponseWriter, r *http.Request, lang string) {
	ctx := r.Context()
	c, ok := s.loadCourse(ctx, r, r.PathValue("slug"))
	if !ok {
		s.notFound(w, r, lang)
		return
	}
	days, err := s.Learn.DaysOf(ctx, c.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	uid := userID(r)
	prog := map[int]learn.DayProgress{}
	passed := false
	if uid != "" {
		ids := make([]int, len(days))
		for i, d := range days {
			ids[i] = d.ID
		}
		if prog, err = s.Learn.UserProgress(ctx, uid, ids); err != nil {
			s.fail(w, r, err)
			return
		}
		ps, _ := s.Learn.PassesOf(ctx, uid)
		passed = ps[c.ID]
	}
	d := courseData{Course: *c, Title: c.Title.Pick(lang), Summary: c.Summary.Pick(lang), Passed: passed, SignedIn: uid != ""}
	statuses, ids := make([]string, len(days)), make([]int, len(days))
	for i, dd := range days {
		statuses[i], ids[i] = dd.Status, dd.ID
	}
	release := c.Release()
	if passed {
		release = "all"
	}
	for i, dd := range days {
		row := dayRow{N: dd.Day, ID: dd.ID, Title: dd.Plan.Title, Minutes: dd.Plan.EstimatedMinutes, Lab: dd.Lab(),
			Done: !prog[dd.ID].CompletedAt.IsZero(), Href: fmt.Sprintf("/%s/c/%s/day/%d", lang, c.Slug, dd.Day)}
		row.Unlock = learn.UnlockState(release, statuses, ids, i, func(id int) time.Time { return prog[id].CompletedAt }, time.Now())
		if wb, _ := dd.WorkbookFor(lang); wb != nil {
			row.Title = wb.Title
			row.Minutes = wb.EstimatedMinutes
		}
		row.Crew = crew.FromConcepts(dd.Plan.IntroducedIDs())
		for _, n := range row.Crew {
			if !slices.Contains(d.Crew, n) {
				d.Crew = append(d.Crew, n)
			}
		}
		if dd.Status == "published" {
			d.Ready++
		}
		if row.Done {
			d.Done++
		}
		d.Days = append(d.Days, row)
	}
	for i := range d.Days {
		if !d.Days[i].Done && d.Days[i].Unlock == learn.Open {
			d.Resume = &d.Days[i]
			break
		}
	}
	all, err := s.Learn.PublishedCourses(ctx)
	if err == nil {
		for _, o := range all {
			if slices.Contains(c.PrereqIDs, o.ID) {
				d.Before = append(d.Before, courseLink{o.Slug, o.Title.Pick(lang)})
			}
		}
		for _, o := range learn.UnlockedBy(all, c.ID) {
			d.After = append(d.After, courseLink{o.Slug, o.Title.Pick(lang)})
		}
	}
	s.render(w, r, 200, "course", Page{Lang: lang, Title: d.Title, Path: "/c/" + c.Slug, Class: "course", Data: d})
}

// ---------- day ----------

type exView struct {
	*workbook.Section
	Key       string // attempt key <dayId>:<exId>
	SetupKey  string // <dayId>-x-<exId>
	N         int
	Challenge bool
	Passed    bool
	Used      int // hints used
	Crew      []string
}

type sectionView struct {
	*workbook.Section
	I    int
	Crew []string
}

type dayData struct {
	Course      learn.Course
	CourseTitle string
	Day         learn.Day
	WB          *workbook.Workbook
	Translated  bool
	Learn       []sectionView
	Exercises   []exView
	Quizzes     []*workbook.Section
	Crew        []string
	Step        string
	Nav         []dayRow
	Index       int
	Prev, Next  *dayRow
	NextCourse  *courseLink
	Unlock      string
	Completed   bool
	Client      map[string]any
	Base        string
	Concept     bool
	Review      int // review workbook id (0 for a course day)
}

func (s *Server) day(w http.ResponseWriter, r *http.Request, lang string) {
	ctx := r.Context()
	step := r.PathValue("step")
	if step == "" {
		step = "learn"
	}
	if step != "learn" && step != "practice" && step != "quiz" {
		s.notFound(w, r, lang)
		return
	}
	c, ok := s.loadCourse(ctx, r, r.PathValue("slug"))
	if !ok {
		s.notFound(w, r, lang)
		return
	}
	n, _ := strconv.Atoi(r.PathValue("n"))
	days, err := s.Learn.DaysOf(ctx, c.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	idx := slices.IndexFunc(days, func(d learn.Day) bool { return d.Day == n })
	u := UserOf(r)
	admin := u != nil && u.IsAdmin()
	if idx < 0 || (days[idx].Status != "published" && !admin) {
		s.notFound(w, r, lang)
		return
	}
	day := days[idx]
	wb, used := day.WorkbookFor(lang)
	if wb == nil {
		s.notFound(w, r, lang)
		return
	}
	uid := userID(r)
	prog := map[int]learn.DayProgress{}
	attempts := map[string]learn.Attempt{}
	passed := false
	if uid != "" {
		ids := make([]int, len(days))
		for i, d := range days {
			ids[i] = d.ID
		}
		prog, _ = s.Learn.UserProgress(ctx, uid, ids)
		if _, ok := prog[day.ID]; !ok {
			_ = s.Learn.SetDayStatus(ctx, uid, day.ID, "started")
		}
		attempts, _ = s.Learn.AttemptsFor(ctx, uid, fmt.Sprintf("%d:", day.ID))
		ps, _ := s.Learn.PassesOf(ctx, uid)
		passed = ps[c.ID]
	}
	base := fmt.Sprintf("/%s/c/%s/day/%d", lang, c.Slug, day.Day)
	d := dayData{Course: *c, CourseTitle: c.Title.Pick(lang), Day: day, WB: wb, Translated: used == lang, Step: step, Index: idx, Base: base,
		Completed: !prog[day.ID].CompletedAt.IsZero(), Concept: day.Lab() == "concept"}

	// Unlock: signed-in learners are checked here; guests in the browser.
	statuses, ids := make([]string, len(days)), make([]int, len(days))
	for i, dd := range days {
		statuses[i], ids[i] = dd.Status, dd.ID
	}
	release := c.Release()
	if passed || admin {
		release = "all"
	}
	d.Unlock = learn.UnlockState(release, statuses, ids, idx, func(id int) time.Time { return prog[id].CompletedAt }, time.Now())
	if uid == "" {
		d.Unlock = learn.Open
	}
	for i, dd := range days {
		row := dayRow{N: dd.Day, ID: dd.ID, Title: dd.Plan.Title, Done: !prog[dd.ID].CompletedAt.IsZero(), Href: fmt.Sprintf("/%s/c/%s/day/%d", lang, c.Slug, dd.Day), Unlock: dd.Status}
		if w2, _ := dd.WorkbookFor(lang); w2 != nil {
			row.Title = w2.Title
		}
		d.Nav = append(d.Nav, row)
		_ = i
	}
	if idx > 0 {
		d.Prev = &d.Nav[idx-1]
	}
	if idx+1 < len(d.Nav) && days[idx+1].Status == "published" {
		d.Next = &d.Nav[idx+1]
	}
	if d.Next == nil && idx == len(days)-1 {
		if all, err := s.Learn.PublishedCourses(ctx); err == nil {
			if after := learn.UnlockedBy(all, c.ID); len(after) > 0 {
				d.NextCourse = &courseLink{after[0].Slug, after[0].Title.Pick(lang)}
			}
		}
	}

	cex, cexample, answers := s.fillLesson(&d, wb, strconv.Itoa(day.ID), attempts)
	name, display := "guest", "Guest"
	if u != nil {
		name, display = u.LabName(), u.Name
	}
	prevIDs := []int{}
	if idx > 0 {
		prevIDs = []int{days[idx-1].ID}
	}
	d.Client = map[string]any{
		"lang": lang, "dayId": day.ID, "courseId": c.ID, "signedIn": uid != "", "base": base, "step": step,
		"release": release, "prevDayIds": prevIDs, "completed": d.Completed, "concept": d.Concept,
		"exercises": cex, "examples": cexample, "answers": answers, "prefix": strconv.Itoa(day.ID),
		"user": map[string]any{"username": name, "displayName": display, "greeting": []string{i18n.T("en", "labHello", display, name), i18n.T("en", "labHelloSub")}},
		"crew": crewClient(d.Crew, lang),
		"met":  s.metNames(r.Context(), uid),
		"t":    clientStrings(lang),
	}
	title := wb.Title + " · " + d.CourseTitle
	s.render(w, r, 200, "day", Page{Lang: lang, Title: title, Path: strings.TrimPrefix(base, "/"+lang) + stepSuffix(step), Class: "day", Data: d})
}

// metNames is the crew a signed-in learner has met on any device.
func (s *Server) metNames(ctx context.Context, uid string) []string {
	out := []string{}
	if uid == "" {
		return out
	}
	rows, err := s.DB.Query(ctx, `select crew from crew_met where user_id = $1`, uid)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var n string
		if rows.Scan(&n) == nil {
			out = append(out, n)
		}
	}
	return out
}

func stepSuffix(step string) string {
	if step == "learn" {
		return ""
	}
	return "/" + step
}

type crewInfo struct {
	Name   string `json:"name"`
	Family string `json:"family"`
	Color  string `json:"color"`
}

func crewClient(names []string, lang string) []crewInfo {
	out := []crewInfo{}
	for _, n := range names {
		c := crew.Get(n)
		out = append(out, crewInfo{n, c.Family, c.Color()})
	}
	return out
}

// Strings the browser needs.
func clientStrings(lang string) map[string]string {
	keys := []string{"labBooting", "labDownloading", "labReady", "labUnsupported", "labError", "preparing", "prepared", "resetDone", "check", "checking", "passed",
		"notYet", "hint", "nextHint", "correct", "wrong", "resetConfirm", "completed", "markComplete", "quizPerfect", "quizGood", "quizLow", "seeResults", "nextQuestion",
		"unlocksTomorrow", "unlocksAfter", "lockedTitle", "crewMet", "practiceAllDone", "dayComplete"}
	out := map[string]string{}
	for _, k := range keys {
		out[k] = i18n.T(lang, k)
	}
	out["quizScore"] = i18n.T(lang, "quizScore", "{a}", "{b}")
	out["practiceLeft"] = i18n.T(lang, "practiceLeft", "{n}")
	return out
}

type clientEx struct {
	Key      string   `json:"key"`
	SetupKey string   `json:"setupKey"`
	Setup    string   `json:"setup"`
	Check    string   `json:"check"`
	Hints    int      `json:"hints"`
	Concepts []string `json:"concepts"`
	Passed   bool     `json:"passed"`
	Used     int      `json:"used"`
}

type clientExample struct {
	I     int    `json:"i"`
	Setup string `json:"setup,omitempty"`
	Cmd   string `json:"cmd"`
}

// fillLesson splits a workbook into the Learn, Practice and Quiz parts and
// picks its crew. prefix is the attempt key prefix: a day id, or
// "review-<id>" for a review workbook.
func (s *Server) fillLesson(d *dayData, wb *workbook.Workbook, prefix string, attempts map[string]learn.Attempt) ([]clientEx, []clientExample, []int) {
	add := func(names ...string) {
		for _, n := range names {
			if !slices.Contains(d.Crew, n) && crew.Known(n) {
				d.Crew = append(d.Crew, n)
			}
		}
	}
	add(crew.FromConcepts(wb.ConceptsIntroduced)...)
	cex := []clientEx{}
	cexample := []clientExample{}
	for i := range wb.Sections {
		sec := &wb.Sections[i]
		switch sec.Type {
		case "exercise", "quiz":
			continue
		case "example":
			names := crew.FromCommand(sec.Command)
			add(names...)
			cexample = append(cexample, clientExample{I: i, Setup: sec.Setup, Cmd: sec.Command})
			d.Learn = append(d.Learn, sectionView{Section: sec, I: i, Crew: names})
		case "flags":
			d.Learn = append(d.Learn, sectionView{Section: sec, I: i, Crew: crew.FromCommand(sec.Command)})
		default:
			d.Learn = append(d.Learn, sectionView{Section: sec, I: i})
		}
	}
	for i, ex := range wb.Exercises() {
		key := prefix + ":" + ex.ID
		a := attempts[key]
		v := exView{Section: ex, Key: key, SetupKey: strings.Replace(key, ":", "-x-", 1), N: i + 1, Challenge: ex == wb.Challenge, Passed: a.Passed, Used: a.Hints,
			Crew: crew.FromCommand(ex.Solution)}
		d.Exercises = append(d.Exercises, v)
		cex = append(cex, clientEx{Key: key, SetupKey: v.SetupKey, Setup: ex.Setup, Check: ex.Check, Hints: len(ex.Hints), Concepts: ex.Concepts, Passed: a.Passed, Used: a.Hints})
	}
	d.Quizzes = wb.Quizzes()
	answers := make([]int, len(d.Quizzes))
	for i, q := range d.Quizzes {
		answers[i] = q.AnswerIndex()
	}
	return cex, cexample, answers
}
