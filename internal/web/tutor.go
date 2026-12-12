package web

// The AI helper for learners: select text in a lesson (Learn step) or on a
// course page, ask, and get a short answer. Calls are logged in ai_calls with
// purpose "tutor" and the learner's id; limits are tokens (in + out) per
// 5 hours, 24 hours and 7 days. Defaults live in settings key 'tutor', per
// learner overrides and a block switch in ai_limits.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/xenycx/learn-linux/internal/ai"
	"github.com/xenycx/learn-linux/internal/i18n"
	"github.com/xenycx/learn-linux/internal/learn"
	"github.com/xenycx/learn-linux/internal/workbook"
)

func (s *Server) tutorRoutes() {
	m := s.mux
	m.HandleFunc("GET /api/tutor", s.apiTutorStatus)
	m.HandleFunc("POST /api/tutor", s.apiTutor)
	s.adminTutorRoutes()
}

// ---------- settings and limits ----------

type tutorSettings struct {
	On       bool `json:"on"`
	FiveHour int  `json:"five_hour"`
	Daily    int  `json:"daily"`
	Weekly   int  `json:"weekly"`
}

var tutorDefaults = tutorSettings{On: true, FiveHour: 20000, Daily: 50000, Weekly: 200000}

func (s *Server) loadTutorSettings(ctx context.Context) tutorSettings {
	t := tutorDefaults
	var raw []byte
	if err := s.DB.QueryRow(ctx, `select value from settings where key = 'tutor'`).Scan(&raw); err == nil {
		_ = json.Unmarshal(raw, &t)
	}
	return t
}

func (s *Server) saveTutorSettings(ctx context.Context, t tutorSettings) error {
	b, _ := json.Marshal(t)
	_, err := s.DB.Exec(ctx, `insert into settings (key, value) values ('tutor', $1::jsonb)
		on conflict (key) do update set value = excluded.value`, string(b))
	return err
}

// tutorLimits is one learner's row in ai_limits. nil = use the default.
type tutorLimits struct {
	FiveHour, Daily, Weekly *int
	Blocked                 bool
}

func (s *Server) loadTutorLimits(ctx context.Context, uid string) tutorLimits {
	var l tutorLimits
	_ = s.DB.QueryRow(ctx, `select five_hour, daily, weekly, blocked from ai_limits where user_id = $1`, uid).
		Scan(&l.FiveHour, &l.Daily, &l.Weekly, &l.Blocked)
	return l
}

// tutorUsage is a learner's tutor tokens in the three windows, and the
// oldest call in each (for "frees up at").
type tutorUsage struct {
	Used   [3]int
	Oldest [3]*time.Time
	Cost7  float64
	Calls7 int
}

var tutorWindows = [3]time.Duration{5 * time.Hour, 24 * time.Hour, 7 * 24 * time.Hour}

func (s *Server) loadTutorUsage(ctx context.Context, uid string) (tutorUsage, error) {
	var u tutorUsage
	err := s.DB.QueryRow(ctx, `select
		coalesce(sum(tokens_in + tokens_out) filter (where created_at > now() - interval '5 hours'), 0)::int,
		coalesce(sum(tokens_in + tokens_out) filter (where created_at > now() - interval '24 hours'), 0)::int,
		coalesce(sum(tokens_in + tokens_out), 0)::int,
		min(created_at) filter (where created_at > now() - interval '5 hours'),
		min(created_at) filter (where created_at > now() - interval '24 hours'),
		min(created_at),
		coalesce(sum(cost_usd), 0)::float8, count(*)::int
		from ai_calls where user_id = $1 and purpose = 'tutor' and created_at > now() - interval '7 days'
		and created_at > coalesce((select used_from from ai_limits where user_id = $1), '-infinity')`, uid).
		Scan(&u.Used[0], &u.Used[1], &u.Used[2], &u.Oldest[0], &u.Oldest[1], &u.Oldest[2], &u.Cost7, &u.Calls7)
	return u, err
}

// tutorBudget is what a learner may still use.
type tutorBudget struct {
	On      bool      `json:"on"`
	Blocked bool      `json:"blocked"`
	Limit   [3]int    `json:"limit"`
	Used    [3]int    `json:"used"`
	Left    int       `json:"left"` // percent of the tightest window
	Over    bool      `json:"over"`
	FreeAt  time.Time `json:"free_at,omitzero"`
}

func (s *Server) tutorBudgetOf(ctx context.Context, uid string) (tutorBudget, error) {
	st := s.loadTutorSettings(ctx)
	l := s.loadTutorLimits(ctx, uid)
	b := tutorBudget{On: st.On, Blocked: l.Blocked, Limit: [3]int{st.FiveHour, st.Daily, st.Weekly}, Left: 100}
	for i, p := range []*int{l.FiveHour, l.Daily, l.Weekly} {
		if p != nil {
			b.Limit[i] = *p
		}
	}
	u, err := s.loadTutorUsage(ctx, uid)
	if err != nil {
		return b, err
	}
	b.Used = u.Used
	for i := range 3 {
		left := 0
		if b.Limit[i] > 0 {
			left = max(0, (b.Limit[i]-b.Used[i])*100/b.Limit[i])
		}
		b.Left = min(b.Left, left)
		if b.Used[i] >= b.Limit[i] {
			b.Over = true
			at := time.Now().Add(tutorWindows[i])
			if u.Oldest[i] != nil {
				at = u.Oldest[i].Add(tutorWindows[i])
			}
			if at.After(b.FreeAt) {
				b.FreeAt = at
			}
		}
	}
	if b.Blocked {
		b.Left = 0
	}
	return b, nil
}

// ---------- learner API ----------

func tutorLang(l string, r *http.Request) string {
	if l == "en" || l == "ka" {
		return l
	}
	return prefLang(r)
}

func tutorJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// apiTutorStatus is the budget meter: GET /api/tutor.
func (s *Server) apiTutorStatus(w http.ResponseWriter, r *http.Request) {
	u := UserOf(r)
	if u == nil {
		tutorJSON(w, http.StatusUnauthorized, map[string]any{"error": "signin"})
		return
	}
	b, err := s.tutorBudgetOf(r.Context(), u.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	tutorJSON(w, 200, map[string]any{"budget": b})
}

type tutorTurn struct {
	Q string `json:"q"`
	A string `json:"a"`
}

type tutorReq struct {
	DayID     int         `json:"day_id"`
	CourseID  int         `json:"course_id"`
	Lang      string      `json:"lang"`
	Selection string      `json:"selection"`
	Question  string      `json:"question"`
	History   []tutorTurn `json:"history"`
}

// one request per learner at a time, so parallel calls cannot slip past the limit
var tutorBusy sync.Map

func (s *Server) apiTutor(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	u := UserOf(r)
	var req tutorReq
	if !readJSON(w, r, &req) {
		return
	}
	lang := tutorLang(req.Lang, r)
	say := func(status int, key string, extra map[string]any) {
		m := map[string]any{"error": key, "message": i18n.T(lang, key)}
		for k, v := range extra {
			m[k] = v
		}
		tutorJSON(w, status, m)
	}
	if u == nil {
		say(http.StatusUnauthorized, "tutorSignIn", nil)
		return
	}
	req.Selection = strings.TrimSpace(cut(req.Selection, 600))
	req.Question = strings.TrimSpace(cut(req.Question, 500))
	if len([]rune(req.Selection)) < 3 && req.Question == "" {
		tutorJSON(w, http.StatusBadRequest, map[string]any{"error": "empty"})
		return
	}
	if req.Question == "" {
		req.Question = i18n.T(lang, "tutorDefaultQ")
	}
	if s.AI == nil || s.AI.AI == nil {
		say(http.StatusServiceUnavailable, "tutorOff", nil)
		return
	}
	if _, busy := tutorBusy.LoadOrStore(u.ID, true); busy {
		say(http.StatusTooManyRequests, "tutorBusy", nil)
		return
	}
	defer tutorBusy.Delete(u.ID)

	b, err := s.tutorBudgetOf(ctx, u.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	switch {
	case !b.On:
		say(http.StatusServiceUnavailable, "tutorOff", map[string]any{"budget": b})
		return
	case b.Blocked:
		say(http.StatusTooManyRequests, "tutorBlocked", map[string]any{"budget": b})
		return
	case b.Over:
		say(http.StatusTooManyRequests, "tutorLimit", map[string]any{"budget": b, "free_at": b.FreeAt})
		return
	}

	tc, ok := s.tutorContext(ctx, r, req, lang)
	if !ok {
		tutorJSON(w, http.StatusNotFound, map[string]any{"error": "notfound"})
		return
	}
	msgs := tutorMessages(tc, req, lang)
	temp, retries := 0.3, 1
	t0 := time.Now()
	raw, err := s.AI.AI.ChatJSON(ctx, msgs, ai.Opts{Label: "tutor", Purpose: "tutor", UserID: u.ID, MaxTokens: 1500, Temperature: &temp, Retries: &retries})
	var out struct {
		Answer string `json:"answer"`
	}
	if err == nil {
		err = json.Unmarshal(raw, &out)
	}
	bad := ai.BadReply(err)
	if err == nil && strings.TrimSpace(out.Answer) == "" {
		err, bad = errors.New("tutor: empty answer"), true
	}
	if err != nil {
		logErr(r, err)
		switch {
		case ctx.Err() != nil: // the learner left
		case bad:
			say(http.StatusBadGateway, "tutorBadReply", nil)
		default:
			say(http.StatusBadGateway, "tutorDown", nil)
		}
		return
	}
	answer := undashProse(strings.TrimSpace(out.Answer))

	// Log the question with what it cost.
	var tokens int
	var cost float64
	_ = s.DB.QueryRow(ctx, `select tokens_in + tokens_out, cost_usd from ai_calls
		where label = 'tutor' and created_at >= $1 and (user_id = $2 or user_id is null) order by id desc limit 1`, t0.Add(-time.Second), u.ID).Scan(&tokens, &cost)
	var dayID, courseID any
	if tc.DayID != 0 {
		dayID = tc.DayID
	}
	if tc.CourseID != 0 {
		courseID = tc.CourseID
	}
	_, _ = s.DB.Exec(ctx, `insert into tutor_questions (user_id, course_id, day_id, lang, selection, question, tokens, cost_usd)
		values ($1, $2, $3, $4, $5, $6, $7, $8)`, u.ID, courseID, dayID, lang, req.Selection, req.Question, tokens, cost)

	nb, _ := s.tutorBudgetOf(ctx, u.ID)
	tutorJSON(w, 200, map[string]any{"answer": answer, "html": string(markdownStaticIn(answer, tc.Subject)), "budget": nb})
}

// ---------- prompt ----------

type tutorCtx struct {
	CourseID, DayID int
	Subject         string
	Course, Day     string
	Lesson          string   // the Learn part around the selection
	Tasks, Quiz     []string // practice and quiz, to recognise, never to solve
	Outline         []string // course page: the day titles
}

func (s *Server) tutorContext(ctx context.Context, r *http.Request, req tutorReq, lang string) (tutorCtx, bool) {
	var tc tutorCtx
	var slug string
	switch {
	case req.DayID > 0:
		if err := s.DB.QueryRow(ctx, `select c.slug from course_days d join courses c on c.id = d.course_id where d.id = $1`, req.DayID).Scan(&slug); err != nil {
			return tc, false
		}
	case req.CourseID > 0:
		if err := s.DB.QueryRow(ctx, `select slug from courses where id = $1`, req.CourseID).Scan(&slug); err != nil {
			return tc, false
		}
	default:
		return tc, false
	}
	c, ok := s.loadCourse(ctx, r, slug)
	if !ok {
		return tc, false
	}
	tc.CourseID, tc.Subject, tc.Course = c.ID, c.SubjectID, c.Title.Pick(lang)
	days, err := s.Learn.DaysOf(ctx, c.ID)
	if err != nil {
		return tc, false
	}
	if req.DayID == 0 {
		if sum := c.Summary.Pick(lang); sum != "" {
			tc.Lesson = cut(sum, 600)
		}
		for _, d := range days {
			if d.Status != "published" {
				continue
			}
			t := d.Plan.Title
			if wb, _ := d.WorkbookFor(lang); wb != nil {
				t = wb.Title
			}
			tc.Outline = append(tc.Outline, fmt.Sprintf("Day %d: %s", d.Day, t))
		}
		return tc, true
	}
	i := slices.IndexFunc(days, func(d learn.Day) bool { return d.ID == req.DayID })
	if i < 0 {
		return tc, false
	}
	d := days[i]
	if d.Status != "published" && !UserOf(r).IsAdmin() {
		return tc, false
	}
	wb, _ := d.WorkbookFor(lang)
	if wb == nil {
		return tc, false
	}
	tc.DayID = d.ID
	tc.Day = fmt.Sprintf("Day %d: %s", d.Day, wb.Title)
	tc.Lesson = lessonAround(learnBlocks(wb), req.Selection, 1800)
	for j, e := range wb.Exercises() {
		if j >= 5 {
			break
		}
		tc.Tasks = append(tc.Tasks, oneLine(cut(e.Task, 220)))
	}
	for _, q := range wb.Sections {
		if q.Type == "quiz" && len(tc.Quiz) < 5 {
			tc.Quiz = append(tc.Quiz, oneLine(cut(q.Question, 160)))
		}
	}
	return tc, true
}

// learnBlocks is the Learn step as plain text blocks.
func learnBlocks(wb *workbook.Workbook) []string {
	var out []string
	for _, sec := range wb.Sections {
		switch sec.Type {
		case "explain":
			for _, p := range strings.Split(sec.Markdown, "\n\n") {
				if p = strings.TrimSpace(p); p != "" {
					out = append(out, p)
				}
			}
		case "example":
			t := "$ " + sec.Command
			if sec.Explanation != "" {
				t += "\n" + sec.Explanation
			}
			out = append(out, t)
		case "flags":
			var sb strings.Builder
			sb.WriteString(sec.Command + " flags:")
			for _, r := range sec.Rows {
				sb.WriteString("\n" + r.Flag + ": " + r.Meaning)
			}
			out = append(out, sb.String())
		case "try":
			out = append(out, "Try it: "+sec.Prompt)
		}
	}
	return out
}

// words are the lowercase words of s, 3+ letters.
func words(s string) []string {
	f := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' && r != '_' })
	out := f[:0]
	for _, w := range f {
		if len([]rune(w)) >= 3 {
			out = append(out, w)
		}
	}
	return out
}

// lessonAround keeps the blocks around the one that best matches the
// selection, up to about limit runes.
func lessonAround(blocks []string, sel string, limit int) string {
	if len(blocks) == 0 {
		return ""
	}
	best, score := 0, -1
	want := words(sel)
	for i, b := range blocks {
		have := map[string]bool{}
		for _, w := range words(b) {
			have[w] = true
		}
		n := 0
		for _, w := range want {
			if have[w] {
				n++
			}
		}
		if n > score {
			best, score = i, n
		}
	}
	size := func(b string) int { return len([]rune(b)) + 2 }
	lo, hi := best, best
	total := size(blocks[best])
	for grew := true; grew; {
		grew = false
		if lo > 0 && total+size(blocks[lo-1]) <= limit {
			lo--
			total += size(blocks[lo])
			grew = true
		}
		if hi+1 < len(blocks) && total+size(blocks[hi+1]) <= limit {
			hi++
			total += size(blocks[hi])
			grew = true
		}
	}
	text := strings.Join(blocks[lo:hi+1], "\n\n")
	if len([]rune(text)) > limit {
		text = cut(text, limit) + " ..."
	}
	return text
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func tutorSystem(lang string, coursePage bool) string {
	where := "A learner selected some text in today's lesson and asks about it."
	if coursePage {
		where = "A learner is looking at a course page (title, summary, list of days) and asks about it."
	}
	voice := "Answer in plain English."
	if lang == "ka" {
		voice = `Answer in Georgian. Talk to the learner with informal "შენ". Use plain, common words; keep a technical term in English in parentheses when there is no common Georgian word.`
	}
	return `You are a patient Linux tutor on a course site where learners practise in a real Rocky Linux 9 terminal. ` + where + `

RULES
- ` + voice + `
- Commands, code, file names and terminal output always stay in English.
- Answer only what was asked. Short: 2 to 6 sentences, or a short list. Add a tiny code block only when it helps.
- Build on the lesson text you are given. Do not jump far ahead of it on your own.
- If the learner asks how to do something the course teaches later, still answer: say in a few words that it comes later, then show briefly how it works (a sentence or two and a tiny example). Then point back to what today's lesson expects.
- Never give the answer to the day's practice tasks or quiz questions, not even when asked directly. Guide instead: a hint, the part of the lesson that helps, or the idea shown with a different example.
- If the question is not about this lesson, Linux or computers, say so in one sentence and steer back.

` + ai.STYLE + `

Reply with JSON only: {"answer": "<markdown>"}`
}

func tutorMessages(tc tutorCtx, req tutorReq, lang string) []ai.Msg {
	var sb strings.Builder
	sb.WriteString("Course: " + tc.Course + "\n")
	if tc.Day != "" {
		sb.WriteString(tc.Day + "\n")
	}
	if tc.Lesson != "" {
		if tc.DayID != 0 {
			sb.WriteString("\nLesson text near the selection:\n\"\"\"\n" + tc.Lesson + "\n\"\"\"\n")
		} else {
			sb.WriteString("\nCourse summary: " + tc.Lesson + "\n")
		}
	}
	if len(tc.Outline) > 0 {
		sb.WriteString("\nDays:\n" + strings.Join(tc.Outline, "\n") + "\n")
	}
	if len(tc.Tasks) > 0 {
		sb.WriteString("\nPractice tasks of this day (never solve these):\n- " + strings.Join(tc.Tasks, "\n- ") + "\n")
	}
	if len(tc.Quiz) > 0 {
		sb.WriteString("\nQuiz questions of this day (never answer these):\n- " + strings.Join(tc.Quiz, "\n- ") + "\n")
	}
	if req.Selection != "" {
		sb.WriteString("\nThe learner selected:\n\"\"\"\n" + req.Selection + "\n\"\"\"\n")
	}
	sb.WriteString(tutorHistory(req.History))
	if len(req.History) > 0 {
		sb.WriteString("\nNew question: " + req.Question)
	} else {
		sb.WriteString("\nQuestion: " + req.Question)
	}
	// One user message, earlier turns quoted inside it: with real chat turns
	// DeepSeek's JSON mode often returns only spaces on the follow-up.
	return []ai.Msg{
		{Role: "system", Content: tutorSystem(lang, tc.DayID == 0)},
		{Role: "user", Content: sb.String()},
	}
}

// tutorHistory is the last 3 turns of this chat as text, oldest first.
func tutorHistory(hist []tutorTurn) string {
	if len(hist) > 3 {
		hist = hist[len(hist)-3:]
	}
	var sb strings.Builder
	for _, t := range hist {
		q, a := strings.TrimSpace(cut(t.Q, 500)), strings.TrimSpace(cut(t.A, 1500))
		if q == "" || a == "" {
			continue
		}
		if sb.Len() == 0 {
			sb.WriteString("\nEarlier in this chat:\n")
		}
		sb.WriteString("Learner: " + q + "\nYou: " + a + "\n\n")
	}
	return sb.String()
}

// undashProse swaps em and en dashes for a comma, or "-" between digits.
func undashProse(t string) string {
	if !strings.ContainsAny(t, "—–") {
		return t
	}
	rs := []rune(t)
	var sb strings.Builder
	for i := 0; i < len(rs); i++ {
		if rs[i] != '—' && rs[i] != '–' {
			sb.WriteRune(rs[i])
			continue
		}
		prevDigit := i > 0 && unicode.IsDigit(rs[i-1])
		nextDigit := i+1 < len(rs) && unicode.IsDigit(rs[i+1])
		if prevDigit && nextDigit {
			sb.WriteRune('-')
			continue
		}
		out := strings.TrimRight(sb.String(), " ")
		sb.Reset()
		sb.WriteString(out + ", ")
		for i+1 < len(rs) && rs[i+1] == ' ' {
			i++
		}
	}
	return sb.String()
}
