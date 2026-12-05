package web

import (
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/xenycx/learn-linux/internal/auth"
	"github.com/xenycx/learn-linux/internal/crew"
	"github.com/xenycx/learn-linux/internal/i18n"
	"github.com/xenycx/learn-linux/internal/jobs"
	"github.com/xenycx/learn-linux/internal/learn"
	"github.com/xenycx/learn-linux/internal/workbook"
)

// ---------- login ----------

type loginData struct {
	Providers auth.Providers
	Next      string
}

func (s *Server) login(w http.ResponseWriter, r *http.Request, lang string) {
	next := auth.SafeNext(r.URL.Query().Get("next"))
	if next == "/" {
		next = "/" + lang
	}
	if UserOf(r) != nil {
		http.Redirect(w, r, next, http.StatusSeeOther)
		return
	}
	s.render(w, r, 200, "login", Page{Lang: lang, Title: i18n.T(lang, "signIn"), Path: "/login", Class: "login", Data: loginData{s.Auth.Providers(), next}})
}

// ---------- me ----------

type meCourse struct {
	learn.PathEntry
	Title string
}

type rosterFamily struct {
	Name    string
	Color   string
	Members []crew.Member
}

type meData struct {
	SignedIn  bool
	Courses   []meCourse
	Known     []learn.Concept
	Weak      []learn.Concept
	Reviews   []learn.Review
	CanReview bool
	Placement bool
	Passed    bool
	Families  []rosterFamily
	Learned   map[string]bool // commands learned (known cmd.* concepts)
	Total     int
	Queued    bool
}

func (s *Server) me(w http.ResponseWriter, r *http.Request, lang string) {
	ctx := r.Context()
	u := UserOf(r)
	d := meData{SignedIn: u != nil, Placement: s.Learn.PlacementAvailable(ctx), Learned: map[string]bool{}, Queued: r.URL.Query().Get("review") == "queued"}
	by := map[string][]crew.Member{}
	for _, m := range crew.All() {
		by[m.Family] = append(by[m.Family], m)
		d.Total++
	}
	for _, f := range crew.FamilyOrder {
		d.Families = append(d.Families, rosterFamily{f, crew.Families[f], by[f]})
	}
	if u != nil {
		entries, err := s.Learn.PathCourses(ctx, u.ID)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		for _, e := range entries {
			if e.Done > 0 || e.Passed {
				d.Courses = append(d.Courses, meCourse{e, e.Title.Pick(lang)})
			}
			d.Passed = d.Passed || e.Passed
		}
		d.Known, _ = s.Learn.KnownConcepts(ctx, u.ID)
		d.Weak, _ = s.Learn.WeakConcepts(ctx, u.ID)
		d.Reviews, _ = s.Learn.ReviewsOf(ctx, u.ID)
		d.CanReview = s.Learn.CanRequestReview(ctx, u.ID)
		for _, c := range append(slices.Clone(d.Known), d.Weak...) {
			if n, ok := strings.CutPrefix(c.ID, "cmd."); ok {
				n, _, _ = strings.Cut(n, ".")
				d.Learned[n] = true
			}
		}
	}
	s.render(w, r, 200, "me", Page{Lang: lang, Title: i18n.T(lang, "profile"), Path: "/me", Class: "me", Data: d})
}

func (s *Server) requestReview(w http.ResponseWriter, r *http.Request, lang string) {
	ctx := r.Context()
	u := UserOf(r)
	if u == nil {
		http.Redirect(w, r, "/"+lang+"/login?next=/"+lang+"/me", http.StatusSeeOther)
		return
	}
	if !s.Learn.CanRequestReview(ctx, u.ID) {
		http.Redirect(w, r, "/"+lang+"/me", http.StatusSeeOther)
		return
	}
	pick, _ := s.Learn.WeakConcepts(ctx, u.ID)
	if len(pick) == 0 {
		known, _ := s.Learn.KnownConcepts(ctx, u.ID)
		pick = known[len(known)-min(4, len(known)):]
	}
	if len(pick) == 0 {
		http.Redirect(w, r, "/"+lang+"/me", http.StatusSeeOther)
		return
	}
	ids := make([]string, len(pick))
	for i, c := range pick {
		ids[i] = c.ID
	}
	id, err := s.Learn.CreateReview(ctx, u.ID, lang, ids)
	if err == nil {
		_, err = s.Jobs.Enqueue(ctx, jobs.WriteReview, map[string]any{"reviewId": id}, u.ID)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	http.Redirect(w, r, "/"+lang+"/me?review=queued", http.StatusSeeOther)
}

// ---------- certificate ----------

type certData struct {
	Title, Name, Date string
	Days              int
	Crew              []string
	Slug              string
}

func (s *Server) certificate(w http.ResponseWriter, r *http.Request, lang string) {
	ctx := r.Context()
	u := UserOf(r)
	if u == nil {
		http.Redirect(w, r, "/"+lang+"/login?next="+r.URL.Path, http.StatusSeeOther)
		return
	}
	c, ok := s.loadCourse(ctx, r, r.PathValue("slug"))
	if !ok {
		s.notFound(w, r, lang)
		return
	}
	total, done, last, err := s.Learn.CourseDone(ctx, u.ID, c.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if total == 0 || done < total {
		http.Redirect(w, r, "/"+lang+"/c/"+c.Slug, http.StatusSeeOther)
		return
	}
	crews, _ := s.courseCrews(ctx)
	name := u.Name
	if name == "" {
		name = u.Email
	}
	d := certData{Title: c.Title.Pick(lang), Name: name, Date: last.Format("2006-01-02"), Days: total, Crew: crews[c.ID], Slug: c.Slug}
	s.render(w, r, 200, "certificate", Page{Lang: lang, Title: i18n.T(lang, "certificate") + " · " + d.Title, Path: "/c/" + c.Slug + "/certificate", Class: "cert", Data: d})
}

// ---------- review workbooks ----------

func (s *Server) review(w http.ResponseWriter, r *http.Request, lang string) {
	ctx := r.Context()
	u := UserOf(r)
	if u == nil {
		http.Redirect(w, r, "/"+lang+"/login?next="+r.URL.Path, http.StatusSeeOther)
		return
	}
	id, _ := strconv.Atoi(r.PathValue("id"))
	step := r.PathValue("step")
	if step == "" {
		step = "learn"
	}
	rv, err := s.Learn.ReviewOf(ctx, u.ID, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if rv == nil || len(rv.Workbook) == 0 || (step != "learn" && step != "practice" && step != "quiz") {
		s.notFound(w, r, lang)
		return
	}
	wb, err := workbook.Parse(rv.Workbook)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	prefix := "review-" + strconv.Itoa(rv.ID)
	attempts, _ := s.Learn.AttemptsFor(ctx, u.ID, prefix+":")
	base := "/" + lang + "/review/" + strconv.Itoa(rv.ID)
	d := dayData{WB: wb, Translated: true, Step: step, Base: base, Review: rv.ID, Unlock: learn.Open, CourseTitle: i18n.T(lang, "reviewWorkbook")}
	cex, cexample, answers := s.fillLesson(&d, wb, prefix, attempts)
	d.Client = map[string]any{
		"lang": lang, "dayId": 0, "courseId": 0, "signedIn": true, "base": base, "step": step, "review": true,
		"release": "all", "prevDayIds": []int{}, "completed": true, "concept": false, "prefix": prefix,
		"exercises": cex, "examples": cexample, "answers": answers,
		"user": map[string]any{"username": u.LabName(), "displayName": u.Name, "greeting": []string{i18n.T(lang, "labHello", u.Name, u.LabName()), i18n.T(lang, "labHelloSub")}},
		"crew": crewClient(d.Crew, lang),
		"t":    clientStrings(lang),
	}
	s.render(w, r, 200, "day", Page{Lang: lang, Title: wb.Title + " · " + d.CourseTitle, Path: "/review/" + strconv.Itoa(rv.ID) + stepSuffix(step), Class: "day", Data: d})
}
