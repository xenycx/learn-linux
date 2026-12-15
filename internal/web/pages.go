package web

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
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
		m.HandleFunc("POST /"+l+"/me/review/{id}/retry", s.lang(l, s.retryReview))
		// Subject pages. Every fixed path above and in the other route files
		// is more specific, so it still wins.
		m.HandleFunc("GET /"+l+"/{subject}", s.lang(l, s.subjectHome))
		m.HandleFunc("GET /"+l+"/{subject}/{page}", s.lang(l, s.subjectPage))
	}
	s.oracleRoutes()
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
	Resume    bool // Next is the course worked on last
	Placement bool
	PlaceHref string
	SignedIn  bool
	Roster    []crew.Member
	Subject   *learn.Subject // the subject page, nil on /{lang}
	HeroTitle string
	HeroLead  string
	HeroCast  string     // the shelf label for a subject cast ("" for Linux)
	Subjects  []subjCard // the card row, only with 2+ live subjects

	LabName string     // "guest" or the learner's lab name
	Hi      string     // the name in the greeting: first name, else the lab name
	Linux   bool       // the hero terminal runs Linux demos
	Faces   []demoFace // faces under the hero terminal
	First   *demoFace  // the demo shown without JS
	Stats   homeStats
	Fresh   []freshDay
	Hello   string // the lab greeting, with %[1]v and %[2]v for the name preview
	// HelloGuest is the greeting for a guest, shown before any name is typed.
	HelloGuest string
	Invited    string // the handle that invited this guest (cookie ll_inv)
}

// subjCard is one subject in the card row on /{lang}.
type subjCard struct {
	ID, Title, Tagline, Glyph, Accent string
	Courses                           int
	Hidden                            bool // still building: only admins see it
}

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{3,8}$`)

// liveSubjects are the subjects learners see. An error counts as none, so
// the pages fall back to single-subject mode.
func (s *Server) liveSubjects(ctx context.Context) []learn.Subject {
	subs, err := s.Learn.Subjects(ctx, true)
	if err != nil {
		return nil
	}
	return subs
}

// subjectOf finds a subject a learner may open: live, or building for admins.
func (s *Server) subjectOf(r *http.Request, id string) *learn.Subject {
	sub, err := s.Learn.SubjectByID(r.Context(), id)
	if err != nil || sub == nil {
		return nil
	}
	if sub.Visible() {
		return sub
	}
	if u := UserOf(r); sub.Status == "building" && u != nil && u.IsAdmin() {
		return sub
	}
	return nil
}

func (s *Server) home(w http.ResponseWriter, r *http.Request, lang string) {
	s.renderHome(w, r, lang, nil)
}

func (s *Server) subjectHome(w http.ResponseWriter, r *http.Request, lang string) {
	sub := s.subjectOf(r, r.PathValue("subject"))
	if sub == nil {
		s.notFound(w, r, lang)
		return
	}
	s.renderHome(w, r, lang, sub)
}

// subjectPage serves /{lang}/{subject}/{page}. Only "placement" exists. One
// wildcard route avoids a pattern clash with /{lang}/c/{slug} and the rest.
func (s *Server) subjectPage(w http.ResponseWriter, r *http.Request, lang string) {
	sub := s.subjectOf(r, r.PathValue("subject"))
	if sub == nil || r.PathValue("page") != "placement" {
		s.notFound(w, r, lang)
		return
	}
	s.placementIn(w, r, lang, sub)
}

// renderHome is the path page: all courses on /{lang}, or one subject's.
func (s *Server) renderHome(w http.ResponseWriter, r *http.Request, lang string, sub *learn.Subject) {
	ctx := r.Context()
	subID := ""
	if sub != nil {
		subID = sub.ID
	}
	entries, err := s.Learn.PathCoursesIn(ctx, userID(r), subID)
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
	d := homeData{SignedIn: UserOf(r) != nil, Subject: sub, PlaceHref: "/placement", Invited: s.inviter(r),
		HeroTitle: i18n.T(lang, "heroTitle"), HeroLead: i18n.T(lang, "heroLead")}
	title, path := i18n.T(lang, "siteName"), ""
	if sub == nil {
		d.Placement = s.Learn.PlacementAvailable(ctx)
		d.Roster = crew.Shelf()
		live := s.liveSubjects(ctx)
		// Admins also see subjects that are still being built, marked hidden.
		if u := UserOf(r); u != nil && u.IsAdmin() {
			if all, err := s.Learn.Subjects(ctx, false); err == nil {
				live = live[:0]
				for _, l := range all {
					if l.Status == "live" || l.Status == "building" {
						live = append(live, l)
					}
				}
			}
		}
		if len(live) > 1 {
			counts, _ := s.Learn.SubjectCounts(ctx)
			for _, l := range live {
				c := subjCard{ID: l.ID, Title: l.Title.Pick(lang), Tagline: l.Tagline.Pick(lang), Glyph: l.Glyph, Accent: l.Accent, Courses: counts[l.ID].Published, Hidden: l.Status != "live"}
				if !hexColor.MatchString(c.Accent) {
					c.Accent = "#ffb547"
				}
				d.Subjects = append(d.Subjects, c)
			}
		}
	} else {
		d.PlaceHref = "/" + sub.ID + "/placement"
		if banks, err := s.Learn.UsableBanks(ctx); err == nil {
			for _, e := range entries {
				if _, ok := banks[e.ID]; ok {
					d.Placement = true
					break
				}
			}
		}
		// Linux has its crew; other subjects show their cast when it exists.
		if sub.ID == learn.DefaultSubject || sub.Pack == "linux" {
			d.Roster = crew.Shelf()
		} else if crew.HasCast(sub.ID) {
			d.Roster = crew.ShelfOf(sub.ID)
		}
		// Linux keeps today's hero. Other subjects use their own words.
		if sub.ID != learn.DefaultSubject {
			d.HeroTitle = sub.Title.Pick(lang)
			if t := sub.Tagline.Pick(lang); t != "" {
				d.HeroLead = t
			}
		}
		title, path = sub.Title.Pick(lang)+" · "+title, "/"+sub.ID
	}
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
	// Signed in: continue the course worked on last, while it is unfinished.
	if uid := userID(r); uid != "" {
		if last := s.Learn.LastCourse(ctx, uid); last != 0 {
			for i := range d.Items {
				if d.Items[i].ID == last && d.Items[i].State != "done" {
					d.Next, d.Resume = &d.Items[i], true
				}
			}
		}
	}
	d.LabName = "guest"
	if u := UserOf(r); u != nil {
		d.LabName = u.LabName()
		d.Hi = d.LabName
		if f := strings.Fields(u.Name); len(f) > 0 {
			d.Hi = f[0]
		}
	}
	d.Linux = sub == nil || sub.ID == learn.DefaultSubject || sub.Pack == "linux"
	d.Faces = demoFaces(d.Roster, d.Linux, lang, d.LabName)
	if len(d.Faces) > 0 {
		d.First = &d.Faces[0]
	}
	nums := s.homeNumbers(ctx, subID)
	d.Stats = nums.stats
	d.Stats.Crew = s.crewCount(ctx, sub)
	d.Fresh = freshFor(nums.fresh, lang)
	d.Hello = i18n.T("en", "labHello")
	d.HelloGuest = i18n.T("en", "labHello", "Guest", "guest")
	s.render(w, r, 200, "home", Page{Lang: lang, Title: title, Path: path, Class: "home", Data: d,
		Meta: s.shareMeta(lang, title, d.HeroLead, "/og/site/home.png", path)})
}

// courseCrews: the crew each published course introduces, from the day
// plans (cmd.* concepts for Linux, <subject>.* for a cast), in order,
// without repeats. Values are crew keys.
func (s *Server) courseCrews(ctx context.Context) (map[int][]string, error) {
	crewCache.mu.Lock()
	defer crewCache.mu.Unlock()
	if crewCache.data != nil && time.Since(crewCache.at) < time.Minute && crewCache.v == crew.Version() {
		return crewCache.data, nil
	}
	v := crew.Version()
	out, err := s.loadCourseCrews(ctx)
	if err == nil {
		crewCache.data, crewCache.at, crewCache.v = out, time.Now(), v
	}
	return out, err
}

// crewCache keeps courseCrews for a minute: it reads every day plan.
var crewCache struct {
	mu   sync.Mutex
	data map[int][]string
	at   time.Time
	v    int64 // crew.Version when built
}

// ForgetCrews drops the cache after an admin change.
func ForgetCrews() {
	crewCache.mu.Lock()
	crewCache.data = nil
	crewCache.mu.Unlock()
}

func (s *Server) loadCourseCrews(ctx context.Context) (map[int][]string, error) {
	rows, err := s.DB.Query(ctx, `select d.course_id, c.subject_id, d.plan from course_days d join courses c on c.id = d.course_id where c.published order by d.course_id, d.day`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int][]string{}
	for rows.Next() {
		var id int
		var sub string
		var p learn.DayPlan
		if err := rows.Scan(&id, &sub, &p); err != nil {
			return nil, err
		}
		for _, n := range crew.FromConceptsIn(sub, p.IntroducedIDs()) {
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
	Subject  *courseLink // the course's subject (Slug is its id), only with 2+ live subjects
	Badge    *badgeCard  // the course badge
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
			Done: !prog[dd.ID].CompletedAt.IsZero(), Href: fmt.Sprintf("/c/%s/day/%d", c.Slug, dd.Day)}
		row.Unlock = learn.UnlockState(release, statuses, ids, i, func(id int) time.Time { return prog[id].CompletedAt }, time.Now())
		if wb, _ := dd.WorkbookFor(lang); wb != nil {
			row.Title = wb.Title
			row.Minutes = wb.EstimatedMinutes
		}
		row.Crew = crew.FromConceptsIn(c.SubjectID, dd.Plan.IntroducedIDs())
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
	if live := s.liveSubjects(ctx); len(live) > 1 {
		for _, l := range live {
			if l.ID == c.SubjectID {
				d.Subject = &courseLink{l.ID, l.Title.Pick(lang)}
			}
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
	d.Badge = s.courseBadge(ctx, c.Slug, uid, lang)
	s.render(w, r, 200, "course", Page{Lang: lang, Title: d.Title, Path: "/c/" + c.Slug, Class: "course", Data: d,
		Meta: s.shareMeta(lang, d.Title, c.Summary.Pick(lang), "/og/course/"+c.Slug+".png", "/c/"+c.Slug)})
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
	Tables    []workbook.Table // query tasks: the tables the answer reads
	File      string           // Python days: the file the task names (~/...)
}

type sectionView struct {
	*workbook.Section
	I    int
	Crew []string
	SQL  string // an Oracle example shown as its SQL only
	// Python days: the file an example runs, or the file a try names.
	PyFile string
	// try steps (trysteps.go): the script that gets it ready, whether that
	// script replays the examples above (Oracle days only), and its query.
	Prep   string
	Replay bool
	TrySQL string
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
	Review      int          // review workbook id (0 for a course day)
	Subject     string       // the subject whose crew the lesson uses ("" or linux: the Linux crew)
	Oracle      bool         // the SQL window is on this page
	Python      bool         // the Python editor is on this page
	Badge       *badgeCard   // the course badge, on the finish card
	Offer       *reviewOffer // a review workbook offer, on the finish card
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
	base := fmt.Sprintf("/c/%s/day/%d", c.Slug, day.Day)
	d := dayData{Course: *c, CourseTitle: c.Title.Pick(lang), Day: day, WB: wb, Translated: used == lang, Step: step, Index: idx, Base: base,
		Completed: !prog[day.ID].CompletedAt.IsZero(), Concept: day.Lab() == "concept", Subject: c.SubjectID}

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
		row := dayRow{N: dd.Day, ID: dd.ID, Title: dd.Plan.Title, Done: !prog[dd.ID].CompletedAt.IsZero(), Href: fmt.Sprintf("/c/%s/day/%d", c.Slug, dd.Day), Unlock: dd.Status}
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

	cex, cexample, answers := s.fillLesson(&d, wb, strconv.Itoa(day.ID), attempts, userID(r))
	name, display := "guest", "Guest"
	if u != nil {
		name, display = u.LabName(), u.Name
	}
	prevIDs := []int{}
	if idx > 0 {
		prevIDs = []int{days[idx-1].ID}
	}
	d.Oracle = s.oracleLab(ctx, c)
	d.Python = !d.Oracle && s.pythonLab(ctx, c)
	d.Client = map[string]any{
		"lang": lang, "dayId": day.ID, "courseId": c.ID, "signedIn": uid != "", "base": base, "step": step,
		"release": release, "prevDayIds": prevIDs, "completed": d.Completed, "concept": d.Concept,
		"exercises": cex, "examples": cexample, "answers": answers, "prefix": strconv.Itoa(day.ID),
		"user":    map[string]any{"username": name, "displayName": display, "greeting": []string{i18n.T("en", "labHello", display, name), i18n.T("en", "labHelloSub")}, "otherTab": i18n.T("en", "labOtherTab")},
		"crew":    crewClient(d.Crew, lang),
		"subject": d.Subject,
		"oracle":  d.Oracle, "oracleText": oracleText(),
		"python": d.Python,
		"met": s.metNames(r.Context(), uid),
		"t":   clientStrings(lang),
	}
	d.Badge = s.courseBadge(ctx, c.Slug, uid, lang)
	d.Offer = s.reviewOfferFor(ctx, uid)
	title := wb.Title + " · " + d.CourseTitle
	s.render(w, r, 200, "day", Page{Lang: lang, Title: title, Path: base + stepSuffix(step), Class: "day", Data: d,
		Meta: s.shareMeta(lang, title, wb.Summary, "/og/course/"+c.Slug+".png", base)})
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

// crewInfo is one crew member for the browser. Name is the key the browser
// posts back ("ls", "git:commit"); Label is what learners see.
type crewInfo struct {
	Name   string `json:"name"`
	Label  string `json:"label"`
	Family string `json:"family"`
	Color  string `json:"color"`
}

func crewClient(names []string, lang string) []crewInfo {
	out := []crewInfo{}
	for _, n := range names {
		c := crew.Get(n)
		out = append(out, crewInfo{n, crew.NameOf(n), c.Family, c.Color()})
	}
	return out
}

// The SQL window's strings (Oracle days).
var sqlKeys = []string{"sqlMode", "sqlTerminal", "sqlRun", "sqlRunTip", "sqlStop", "sqlCommit", "sqlRollback", "sqlPending", "sqlNewTab", "sqlCloseTab", "sqlObjects", "sqlRefresh", "sqlNoObjects", "sqlOutput", "sqlResult", "sqlRows", "sqlRow1", "sqlNoRows", "sqlLimited", "sqlConnecting", "sqlEmpty", "sqlSkipFormat", "sqlSkipTerm", "sqlSkipSession", "sqlStopped", "sqlGuest", "sqlDown", "sqlDone", "sqlStatements", "sqlRenameTip", "sqlDbTip", "sqlExample", "sqlTask", "sqlTaskStart", "sqlNoQuery", "sqlUncommitted", "sqlChkCount", "sqlChkOrder", "sqlChkValues", "sqlChkError", "sqlChkNotQuery", "sqlChkRight"}

// The Python editor's strings (web/js/pyws.ts).
var pyKeys = []string{"pyMode", "pyRun", "pyRunTip", "pyStop", "pySave", "pySaveTip", "pySaved", "pySaveFailed", "pyKeys", "pyIndent", "pyDedent", "pyEmpty", "pyNewFile", "pyCloseTab", "pyOutput", "pyOutHint", "pyInput", "pyLoading", "pyNewHere", "pyRunning", "pyExitOk", "pyExit", "pyStopped", "pyTooMuch", "labError"}

// Strings the browser needs.
func clientStrings(lang string) map[string]string {
	keys := []string{"labBooting", "labDownloading", "labReady", "labUnsupported", "labError", "preparing", "prepared", "resetDone", "check", "checking", "passed",
		"notYet", "hint", "nextHint", "correct", "wrong", "resetConfirm", "completed", "markComplete", "quizPerfect", "quizGood", "quizLow", "seeResults", "nextQuestion",
		"unlocksTomorrow", "unlocksAfter", "lockedTitle", "crewMet", "practiceAllDone", "dayComplete"}
	keys = append(keys, sqlKeys...)
	keys = append(keys, pyKeys...)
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
	// Query exercises: the page saves the learner's SELECT before the check.
	ID    string `json:"id"`
	Query bool   `json:"query,omitempty"`
	DB    string `json:"db,omitempty"`
	// The right SELECT: the server compares the learner's rows with its rows.
	Right   string `json:"right,omitempty"`
	Ordered bool   `json:"ordered,omitempty"`
	// Python days: the file the task names.
	File string `json:"file,omitempty"`
}

type clientExample struct {
	I     int    `json:"i"`
	Setup string `json:"setup,omitempty"`
	Cmd   string `json:"cmd"`
}

// fillLesson splits a workbook into the Learn, Practice and Quiz parts and
// picks its crew. prefix is the attempt key prefix: a day id, or
// "review-<id>" for a review workbook.
// who seeds the quiz option order: each learner gets their own, stable order.
func (s *Server) fillLesson(d *dayData, wb *workbook.Workbook, prefix string, attempts map[string]learn.Attempt, who string) ([]clientEx, []clientExample, []int) {
	add := func(names ...string) {
		for _, n := range names {
			if !slices.Contains(d.Crew, n) && crew.Known(n) {
				d.Crew = append(d.Crew, n)
			}
		}
	}
	sub := d.Subject
	add(crew.FromConceptsIn(sub, wb.ConceptsIntroduced)...)
	cex := []clientEx{}
	cexample := []clientExample{}
	for i := range wb.Sections {
		sec := &wb.Sections[i]
		switch sec.Type {
		case "exercise", "quiz":
			continue
		case "example":
			names := crew.FromCode(sub, sec.Command)
			add(names...)
			cexample = append(cexample, clientExample{I: i, Setup: sec.Setup, Cmd: sec.Command})
			v := sectionView{Section: sec, I: i, Crew: names}
			if _, q, ok := workbook.HeredocSQL(sec.Command); ok {
				v.SQL = q
			}
			v.PyFile = examplePyFile(sec.Command)
			d.Learn = append(d.Learn, v)
		case "flags":
			d.Learn = append(d.Learn, sectionView{Section: sec, I: i, Crew: crew.FromCode(sub, sec.Command)})
		case "try":
			prep, replay := tryPrep(wb, i)
			d.Learn = append(d.Learn, sectionView{Section: sec, I: i, Prep: prep, Replay: replay, TrySQL: trySQL(wb, i), PyFile: taskPyFile(sec.Prompt)})
		default:
			d.Learn = append(d.Learn, sectionView{Section: sec, I: i})
		}
	}
	for i, ex := range wb.Exercises() {
		key := prefix + ":" + ex.ID
		a := attempts[key]
		code := ex.Solution
		if ex.Query != "" {
			code = ex.Query
		}
		v := exView{Section: ex, Key: key, SetupKey: strings.Replace(key, ":", "-x-", 1), N: i + 1, Challenge: ex == wb.Challenge, Passed: a.Passed, Used: a.Hints,
			Crew: crew.FromCode(sub, code), File: taskPyFile(ex.Task)}
		// The tables the answer works on, with their columns: from the right
		// query, or for a change task (UPDATE, DELETE ...) from its solution.
		v.Tables = workbook.QueryTables(code, ex.Setup)
		d.Exercises = append(d.Exercises, v)
		cex = append(cex, clientEx{Key: key, SetupKey: v.SetupKey, Setup: ex.Setup, Check: ex.Check, Hints: len(ex.Hints), Concepts: ex.Concepts, Passed: a.Passed, Used: a.Hints,
			ID: ex.ID, Query: ex.Query != "", DB: ex.DB, Right: ex.Query, Ordered: ex.Ordered, File: v.File})
	}
	d.Quizzes = wb.Quizzes()
	for i, q := range d.Quizzes {
		d.Quizzes[i] = q.Shuffled(who + ":" + prefix)
	}
	answers := make([]int, len(d.Quizzes))
	for i, q := range d.Quizzes {
		answers[i] = q.AnswerIndex()
	}
	return cex, cexample, answers
}

// shareMeta: the og tags for a page. img and path start with "/".
func (s *Server) shareMeta(lang, title, desc, img, path string) *ogMeta {
	desc = strings.Join(strings.Fields(desc), " ")
	if rs := []rune(desc); len(rs) > 200 {
		desc = strings.TrimSpace(string(rs[:199])) + "…"
	}
	if desc == "" {
		desc = i18n.T(lang, "tagline")
	}
	if path == "" {
		path = "/"
	}
	return &ogMeta{Title: title, Description: desc, Image: s.Cfg.Origin + img + "?lang=" + lang, URL: s.Cfg.Origin + path + "?lang=" + lang}
}
