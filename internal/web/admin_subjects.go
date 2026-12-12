package web

// Admin subjects: the list and the create/edit form (phase 2 of
// docs/plan-multi-subject.md).

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/xenycx/learn-linux/internal/ai"
	"github.com/xenycx/learn-linux/internal/crew"
	"github.com/xenycx/learn-linux/internal/learn"
)

type adminSubjectRow struct {
	learn.Subject
	Stats learn.SubjectStats
	Cast  int // members of its cast, hidden ones too (not for Linux)
}

var hexColour = regexp.MustCompile(`^#[0-9a-fA-F]{3,8}$`)

// Colour is the accent, or the site amber when the stored value is not a hex colour.
func (s adminSubjectRow) Colour() string {
	if hexColour.MatchString(s.Accent) {
		return s.Accent
	}
	return "#ffb547"
}

// Subject form choices.
var (
	subjectAccents   = []string{"#ffb547", "#ff8a4c", "#c6f36b", "#5aa8ff", "#3dd6c6", "#a98bff", "#ff6fae"}
	subjectPacks     = []string{"linux", "git", "oracle", "generic"}
	subjectStatuses  = []string{"draft", "building", "live", "archived"}
	subjectPractices = []string{"vm", "oracle", "answer", "python", "sql", "js", "none"}
)

func oneOf(v string, list []string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func (s *Server) adminSubjects(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	subs, err := s.Learn.Subjects(ctx, false)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	counts, err := s.Learn.SubjectCounts(ctx)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	list := make([]adminSubjectRow, len(subs))
	for i, sub := range subs {
		list[i] = adminSubjectRow{Subject: sub, Stats: counts[sub.ID], Cast: len(crew.CastAll(sub.ID))}
	}
	s.render(w, r, 200, "admin/subjects", Page{Lang: "en", Title: "Subjects · admin", Path: "/admin/subjects", Class: "admin",
		Data: map[string]any{"Subjects": list, "Flash": r.URL.Query().Get("ok")}})
}

// subjectForm is what the form shows: the subject plus the raw settings
// numbers (empty means "use the default").
type subjectForm struct {
	adminSubjectRow
	New                                               bool
	Error                                             string
	Prompt                                            bool   // the first step: one line for the AI
	Topic                                             string // what the admin typed there
	Draft                                             bool   // the fields came from the AI
	Open                                              bool   // "More settings" starts open (by hand)
	Note                                              string // practice note shown on the page
	Keep                                              string // full practice plan, saved in settings.practiceNote
	Tools                                             []ai.DraftTool
	Missing                                           []ai.DraftMissing
	Taken                                             int // an AI id was taken and got a number
	Weight, Budget, MaxCourses, MinIdeas, MaxSuggests string
	Accents, Packs, Statuses, Practices               []string
}

func numStr(f float64) string {
	if f == 0 {
		return ""
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}

func newSubjectForm(sub learn.Subject, isNew bool) *subjectForm {
	st := sub.Settings
	return &subjectForm{adminSubjectRow: adminSubjectRow{Subject: sub}, New: isNew,
		Weight: numStr(st.Weight), Budget: numStr(st.BudgetUsd), MaxCourses: numStr(float64(st.MaxCourses)),
		MinIdeas: numStr(float64(st.MinIdeas)), MaxSuggests: numStr(float64(st.MaxSuggestsPerDay)),
		Accents: subjectAccents, Packs: subjectPacks, Statuses: subjectStatuses, Practices: subjectPractices}
}

func (s *Server) renderSubjectForm(w http.ResponseWriter, r *http.Request, code int, f *subjectForm) {
	title := "New subject · admin"
	if !f.New {
		title = f.Title.Pick("en") + " · admin"
	}
	if f.Error == "" {
		f.Error = r.URL.Query().Get("err")
	}
	s.render(w, r, code, "admin/subject", Page{Lang: "en", Title: title, Path: "/admin/subjects", Class: "admin",
		Data: map[string]any{"F": f, "Flash": r.URL.Query().Get("ok")}})
}

func (s *Server) blankSubject(ctx context.Context) learn.Subject {
	sub := learn.Subject{Title: learn.I18n{}, Tagline: learn.I18n{}, Summary: learn.I18n{}, Accent: subjectAccents[3], Glyph: ">_",
		Practice: "vm", Pack: "generic", Status: "draft"}
	_ = s.DB.QueryRow(ctx, `select coalesce(max(position), 0)::int + 1 from subjects`).Scan(&sub.Pos)
	return sub
}

// adminSubjectNew is the first step: one line for the AI. ?hand=1 shows
// the full form to fill in by hand.
func (s *Server) adminSubjectNew(w http.ResponseWriter, r *http.Request) {
	f := newSubjectForm(s.blankSubject(r.Context()), true)
	if r.URL.Query().Get("hand") == "" {
		f.Prompt = true
	} else {
		f.Open = true
	}
	s.renderSubjectForm(w, r, 200, f)
}

// adminSubjectDraft asks the AI once for every field, then shows the
// short review form. Nothing is saved until the admin presses Create.
func (s *Server) adminSubjectDraft(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	topic := strings.TrimSpace(r.FormValue("topic"))
	if utf8.RuneCountInString(topic) > 500 {
		topic = string([]rune(topic)[:500])
	}
	f := newSubjectForm(s.blankSubject(ctx), true)
	f.Topic = topic
	fail := func(msg string) {
		f.Prompt, f.Error = true, msg
		s.renderSubjectForm(w, r, http.StatusBadRequest, f)
	}
	if topic == "" {
		fail("Say in a few words what learners should learn.")
		return
	}
	if s.AI == nil || s.AI.AI == nil {
		fail("The AI is not set up on this server. Use Fill in by hand.")
		return
	}
	var taken []string
	if rows, err := s.DB.Query(ctx, `select id from subjects order by id`); err == nil {
		for rows.Next() {
			var id string
			if rows.Scan(&id) == nil {
				taken = append(taken, id)
			}
		}
		rows.Close()
	}
	actx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	d, err := s.AI.DraftSubject(actx, topic, taken, subjectAccents)
	if err != nil {
		logErr(r, err)
		fail("The AI draft did not work: " + err.Error() + ". Try again, or fill in by hand.")
		return
	}
	sub := f.Subject
	sub.ID, sub.Title, sub.Tagline, sub.Summary = d.ID, d.Title, d.Tagline, d.Summary
	sub.Accent, sub.Glyph, sub.Pack, sub.Scope, sub.Foundation = d.Accent, d.Glyph, d.Pack, d.Scope, d.Foundation
	// A free id: the AI's, else with a number.
	isTaken := map[string]bool{}
	for _, id := range taken {
		isTaken[id] = true
	}
	base := sub.ID
	for n := 2; isTaken[sub.ID] && n < 100; n++ {
		sfx := "-" + strconv.Itoa(n)
		if len(base)+len(sfx) > 24 {
			base = strings.TrimRight(base[:24-len(sfx)], "-")
		}
		sub.ID = base + sfx
		f.Taken = n
	}
	g := newSubjectForm(sub, true)
	g.Topic, g.Draft, g.Taken = topic, true, f.Taken
	g.Note, g.Keep, g.Tools, g.Missing = d.Note, d.PracticeNote(), d.Tools, d.Missing
	s.renderSubjectForm(w, r, 200, g)
}

func (s *Server) adminSubjectEdit(w http.ResponseWriter, r *http.Request) {
	sub, err := s.Learn.SubjectByID(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if sub == nil {
		http.NotFound(w, r)
		return
	}
	f := newSubjectForm(*sub, false)
	_ = s.DB.QueryRow(r.Context(), `select coalesce(settings->>'practiceNote', '') from subjects where id = $1`, sub.ID).Scan(&f.Note)
	s.renderSubjectForm(w, r, 200, f)
}

// adminSubjectSave handles both forms: POST /admin/subjects/new creates,
// POST /admin/subjects/{id} saves.
func (s *Server) adminSubjectSave(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if err := r.ParseForm(); err != nil {
		formErr(w, "bad form")
		return
	}
	f := r.PostForm
	isNew := r.PathValue("id") == ""
	var old *learn.Subject
	var err error
	if !isNew {
		if old, err = s.Learn.SubjectByID(ctx, r.PathValue("id")); err != nil {
			s.fail(w, r, err)
			return
		}
		if old == nil {
			http.NotFound(w, r)
			return
		}
	}
	sub, settings, msg := s.readSubjectForm(ctx, f, old)
	if msg != "" {
		form := newSubjectForm(sub, isNew)
		form.Error = msg
		form.Draft, form.Keep = f.Get("draft") == "1", f.Get("practice_note")
		form.Note = form.Keep
		form.Open = !form.Draft
		// Keep what was typed in the number fields.
		form.Weight, form.Budget, form.MaxCourses, form.MinIdeas, form.MaxSuggests =
			f.Get("weight"), f.Get("budgetUsd"), f.Get("maxCourses"), f.Get("minIdeas"), f.Get("maxSuggestsPerDay")
		s.renderSubjectForm(w, r, http.StatusBadRequest, form)
		return
	}
	if isNew {
		_, err = s.DB.Exec(ctx, `insert into subjects (id, title, tagline, summary, accent, glyph, practice, pack, scope, foundation, status, position, settings)
			values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)`,
			sub.ID, sub.Title, sub.Tagline, sub.Summary, sub.Accent, sub.Glyph, sub.Practice, sub.Pack, sub.Scope, sub.Foundation, sub.Status, sub.Pos, settings)
	} else {
		_, err = s.DB.Exec(ctx, `update subjects set title = $2, tagline = $3, summary = $4, accent = $5, glyph = $6, practice = $7, pack = $8,
			scope = $9, foundation = $10, status = $11, position = $12, settings = $13 where id = $1`,
			sub.ID, sub.Title, sub.Tagline, sub.Summary, sub.Accent, sub.Glyph, sub.Practice, sub.Pack, sub.Scope, sub.Foundation, sub.Status, sub.Pos, settings)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if isNew {
		back(w, r, "/admin/subjects/"+sub.ID, "Subject created")
		return
	}
	back(w, r, "/admin/subjects/"+sub.ID, "Saved")
}

// readSubjectForm checks the form. It returns the subject, the settings
// jsonb to store (unknown keys of the old settings kept) and an error message.
func (s *Server) readSubjectForm(ctx context.Context, f map[string][]string, old *learn.Subject) (learn.Subject, map[string]any, string) {
	get := func(k string) string {
		if v := f[k]; len(v) > 0 {
			return strings.TrimSpace(v[0])
		}
		return ""
	}
	sub := learn.Subject{Title: learn.I18n{}, Tagline: learn.I18n{}, Summary: learn.I18n{}}
	if old != nil {
		sub.ID = old.ID
	} else {
		sub.ID = strings.ToLower(get("id"))
	}
	for _, l := range []string{"en", "ka"} {
		if v := get("title_" + l); v != "" {
			sub.Title[l] = v
		}
		if v := get("tagline_" + l); v != "" {
			sub.Tagline[l] = v
		}
		if v := get("summary_" + l); v != "" {
			sub.Summary[l] = v
		}
	}
	sub.Accent, sub.Glyph, sub.Practice, sub.Pack = get("accent"), get("glyph"), get("practice"), get("pack")
	sub.Scope, sub.Foundation, sub.Status = get("scope"), get("foundation"), get("status")
	sub.Pos, _ = strconv.Atoi(get("position"))

	// Settings: start from the stored jsonb so keys this form does not know stay.
	settings := map[string]any{}
	if old != nil {
		_ = s.DB.QueryRow(ctx, `select settings from subjects where id = $1`, old.ID).Scan(&settings)
		if settings == nil {
			settings = map[string]any{}
		}
	}
	settings["autopilot"] = get("autopilot") == "on"
	if old == nil {
		if n := get("practice_note"); n != "" && len(n) <= 4000 {
			settings["practiceNote"] = n
		}
	}
	sub.Settings.Autopilot = settings["autopilot"].(bool)
	bad := ""
	num := func(key, label string, isInt bool, max float64) {
		v := get(key)
		if v == "" {
			delete(settings, key)
			return
		}
		n, err := strconv.ParseFloat(v, 64)
		if err != nil || n < 0 || n > max || (isInt && n != float64(int(n))) {
			if bad == "" {
				bad = fmt.Sprintf("%s: a number from 0 to %g", label, max)
			}
			return
		}
		if n == 0 {
			delete(settings, key)
			return
		}
		if isInt {
			settings[key] = int(n)
		} else {
			settings[key] = n
		}
	}
	num("weight", "Weight", false, 100)
	num("budgetUsd", "Budget", false, 1000)
	num("maxCourses", "Max courses", true, 10000)
	num("minIdeas", "Min ideas", true, 50)
	num("maxSuggestsPerDay", "Suggestions per day", true, 100)
	if b, err := json.Marshal(settings); err == nil {
		_ = json.Unmarshal(b, &sub.Settings)
	}

	switch {
	case old == nil && !learn.ValidSubjectID(sub.ID):
		return sub, settings, "Id: 2 to 24 characters, a to z, 0 to 9 and -, starting with a letter. Some words are taken by site pages."
	case utf8.RuneCountInString(sub.Title["en"]) < 1 || utf8.RuneCountInString(sub.Title["en"]) > 60:
		return sub, settings, "English title: 1 to 60 characters"
	case utf8.RuneCountInString(sub.Title["ka"]) > 60:
		return sub, settings, "Georgian title: up to 60 characters"
	case utf8.RuneCountInString(sub.Tagline["en"]) > 160 || utf8.RuneCountInString(sub.Tagline["ka"]) > 160:
		return sub, settings, "Tagline: up to 160 characters"
	case utf8.RuneCountInString(sub.Summary["en"]) > 1200 || utf8.RuneCountInString(sub.Summary["ka"]) > 1200:
		return sub, settings, "Summary: up to 1200 characters"
	case !oneOf(sub.Accent, subjectAccents):
		return sub, settings, "Accent: pick one of the colours"
	case utf8.RuneCountInString(sub.Glyph) < 1 || utf8.RuneCountInString(sub.Glyph) > 3:
		return sub, settings, "Glyph: 1 to 3 characters"
	case sub.Practice == "oracle" && sub.Pack != "oracle":
		return sub, settings, "Practice oracle needs the oracle pack"
	case sub.Practice != "vm" && sub.Practice != "oracle" && sub.Practice != "python" && (old == nil || sub.Practice != old.Practice):
		return sub, settings, "Practice: only the Linux lab (vm), the Oracle lab (oracle) and the Python editor (python) work for now"
	case !oneOf(sub.Pack, subjectPacks):
		return sub, settings, "Pack: pick one from the list"
	case len(sub.Scope) > 4000 || len(sub.Foundation) > 4000:
		return sub, settings, "Scope and foundation: up to 4000 characters each"
	case !oneOf(sub.Status, subjectStatuses):
		return sub, settings, "Status: pick one from the list"
	case sub.Pos < -1000 || sub.Pos > 1000:
		return sub, settings, "Position: -1000 to 1000"
	case bad != "":
		return sub, settings, bad
	}
	if old == nil {
		var taken bool
		if err := s.DB.QueryRow(ctx, `select exists (select 1 from subjects where id = $1)`, sub.ID).Scan(&taken); err != nil || taken {
			return sub, settings, "A subject with this id already exists"
		}
	}
	return sub, settings, ""
}

// subjectRef is a subject in selects and tags.
type subjectRef struct {
	ID, Title, Glyph, Colour string
}

// subjectRefs lists all subjects for selects and tags, in display order.
func (s *Server) subjectRefs(ctx context.Context) ([]subjectRef, error) {
	subs, err := s.Learn.Subjects(ctx, false)
	if err != nil {
		return nil, err
	}
	out := make([]subjectRef, len(subs))
	for i, sub := range subs {
		row := adminSubjectRow{Subject: sub}
		out[i] = subjectRef{ID: sub.ID, Title: sub.Title.Pick("en"), Glyph: sub.Glyph, Colour: row.Colour()}
	}
	return out, nil
}

// moveCourseSubject moves a course and its idea to another subject.
func (s *Server) moveCourseSubject(ctx context.Context, c *learn.Course, to string) error {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var ideaID int
	if err := tx.QueryRow(ctx, `update courses set subject_id = $2, position = 0 where id = $1 returning coalesce(idea_id, 0)`, c.ID, to).Scan(&ideaID); err != nil {
		return err
	}
	if ideaID == 0 { // older courses: find the idea by its title
		_ = tx.QueryRow(ctx, `select id from course_ideas where lower(title) = lower($1) order by id desc limit 1`, c.Title.Pick("en")).Scan(&ideaID)
	}
	if ideaID > 0 {
		if _, err := tx.Exec(ctx, `update course_ideas set subject_id = $2 where id = $1`, ideaID, to); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
