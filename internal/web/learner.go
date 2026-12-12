package web

import (
	"net/http"
	"strconv"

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
		next = "/"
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
	Label   string // a subject cast family's title ("" for Linux: fam.<Name>)
}

type meData struct {
	SignedIn  bool
	Courses   []meCourse
	Known     []learn.Concept
	Weak      []learn.Concept
	Reviews   []learn.Review
	CanReview bool
	Block     string // why no review workbook now: "pending", "limit" or ""
	Placement bool
	Passed    bool
	Families  []rosterFamily
	Learned   map[string]bool // commands learned (known cmd.* concepts)
	Total     int
	Queued    bool
}

func (s *Server) requestReview(w http.ResponseWriter, r *http.Request, lang string) {
	ctx := r.Context()
	u := UserOf(r)
	if u == nil {
		http.Redirect(w, r, "/login?next=/"+lang+"/me", http.StatusSeeOther)
		return
	}
	if !s.Learn.CanRequestReview(ctx, u.ID) {
		http.Redirect(w, r, "/me", http.StatusSeeOther)
		return
	}
	pick, _ := s.Learn.WeakConcepts(ctx, u.ID)
	if len(pick) == 0 {
		known, _ := s.Learn.KnownConcepts(ctx, u.ID)
		pick = known[len(known)-min(4, len(known)):]
	}
	if len(pick) == 0 {
		http.Redirect(w, r, "/me", http.StatusSeeOther)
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
	http.Redirect(w, r, "/me?review=queued", http.StatusSeeOther)
}

// ---------- review workbooks ----------

func (s *Server) review(w http.ResponseWriter, r *http.Request, lang string) {
	ctx := r.Context()
	u := UserOf(r)
	if u == nil {
		http.Redirect(w, r, "/login?next="+r.URL.Path, http.StatusSeeOther)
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
	base := "/review/" + strconv.Itoa(rv.ID)
	d := dayData{WB: wb, Translated: true, Step: step, Base: base, Review: rv.ID, Unlock: learn.Open, CourseTitle: i18n.T(lang, "reviewWorkbook"), Subject: rv.SubjectID}
	d.Oracle = s.oracleSubject(ctx, rv.SubjectID)
	d.Python = !d.Oracle && s.pythonSubject(ctx, rv.SubjectID)
	cex, cexample, answers := s.fillLesson(&d, wb, prefix, attempts, u.ID)
	d.Client = map[string]any{
		"lang": lang, "dayId": 0, "courseId": 0, "signedIn": true, "base": base, "step": step, "review": true,
		"release": "all", "prevDayIds": []int{}, "completed": true, "concept": false, "prefix": prefix,
		"exercises": cex, "examples": cexample, "answers": answers,
		"user":    map[string]any{"username": u.LabName(), "displayName": u.Name, "greeting": []string{i18n.T("en", "labHello", u.Name, u.LabName()), i18n.T("en", "labHelloSub")}, "otherTab": i18n.T("en", "labOtherTab")},
		"crew":    crewClient(d.Crew, lang),
		"subject": d.Subject,
		"oracle":  d.Oracle, "oracleText": oracleText(), "python": d.Python,
		"met": s.metNames(ctx, u.ID),
		"t":   clientStrings(lang),
	}
	s.render(w, r, 200, "day", Page{Lang: lang, Title: wb.Title + " · " + d.CourseTitle, Path: "/review/" + strconv.Itoa(rv.ID) + stepSuffix(step), Class: "day", Data: d})
}
