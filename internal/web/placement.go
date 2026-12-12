package web

import (
	"github.com/jackc/pgx/v5"
	"html/template"
	"math/rand/v2"
	"net/http"
	"strconv"

	"github.com/xenycx/learn-linux/internal/i18n"
	"github.com/xenycx/learn-linux/internal/learn"
	"github.com/xenycx/learn-linux/internal/workbook"
)

const quizPerBlock = 3

type pQuiz struct {
	Question    template.HTML   `json:"question"`
	Options     []template.HTML `json:"options"`
	Answer      int             `json:"answer"`
	Explanation template.HTML   `json:"explanation"`
}

type pTask struct {
	Task  template.HTML `json:"task"`
	Setup string        `json:"setup"`
	Check string        `json:"check"`
}

type pBlock struct {
	CourseID int     `json:"courseId"`
	Quizzes  []pQuiz `json:"quizzes"`
	Task     *pTask  `json:"task"`
}

type pCourse struct {
	ID      int    `json:"id"`
	Slug    string `json:"slug"`
	Title   string `json:"title"`
	Prereqs []int  `json:"prereqs"`
	Total   int    `json:"total"`
	Done    int    `json:"done"`
	Passed  bool   `json:"passed"`
}

type placementData struct {
	Blocks int
	Client map[string]any
}

// The placement test walks the published courses in path order. Each course
// with a bank is one block: 3 random questions and 1 random task.
func (s *Server) placement(w http.ResponseWriter, r *http.Request, lang string) {
	s.placementIn(w, r, lang, nil)
}

// placementIn is the placement test over all courses (sub nil) or one subject's.
func (s *Server) placementIn(w http.ResponseWriter, r *http.Request, lang string, sub *learn.Subject) {
	ctx := r.Context()
	subID, path := "", "/placement"
	if sub != nil {
		subID, path = sub.ID, "/"+sub.ID+"/placement"
	}
	entries, err := s.Learn.PathCoursesIn(ctx, userID(r), subID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	banks, err := s.Learn.UsableBanks(ctx)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	blocks := []pBlock{}
	courses := []pCourse{}
	for _, c := range entries {
		courses = append(courses, pCourse{c.ID, c.Slug, c.Title.Pick(lang), append([]int{}, c.PrereqIDs...), c.Total, c.Done, c.Passed})
		items := banks[c.ID]
		bank, ok := items[lang]
		if !ok {
			bank, ok = items[c.PrimaryLang]
		}
		if !ok {
			for _, b := range items {
				bank = b
				break
			}
		}
		if len(bank.Quizzes) == 0 {
			continue
		}
		b := pBlock{CourseID: c.ID}
		qs := append([]learn.PlacementQuiz{}, bank.Quizzes...)
		rand.Shuffle(len(qs), func(i, j int) { qs[i], qs[j] = qs[j], qs[i] })
		for _, q := range qs[:min(quizPerBlock, len(qs))] {
			ans := q.Answer
			sq := (&workbook.Section{Type: "quiz", Question: q.Question, Options: q.Options, Answer: &ans}).Shuffled(strconv.FormatUint(rand.Uint64(), 36))
			pq := pQuiz{Question: markdown(q.Question), Answer: sq.AnswerIndex(), Explanation: markdown(q.Explanation)}
			for _, o := range sq.Options {
				pq.Options = append(pq.Options, markdownStatic(o))
			}
			b.Quizzes = append(b.Quizzes, pq)
		}
		if len(bank.Tasks) > 0 {
			t := bank.Tasks[rand.IntN(len(bank.Tasks))]
			b.Task = &pTask{Task: markdown(t.Task), Setup: t.Setup, Check: t.Check}
		}
		blocks = append(blocks, b)
	}
	keys := []string{"placementBlock", "placementStop", "placementTask", "placementTaskLead", "placementBeginTask", "placementSkipTask", "placementNoLab", "placementNoTask",
		"placementSetupFailed", "placementBlockPassed", "placementBlockPassedLead", "placementSeeResult", "placementResult", "placementNonePassed", "placementSomePassed",
		"placementAllPassed", "placementContinueWith", "placementFailed", "placementStopped", "placementNoTest", "placementNotReached", "placementTaskShort",
		"placementGuestSaved", "placementSaved", "placementLabWait", "placementRetake", "question", "nextQuestion", "correct", "wrong", "quizKeys", "prepare",
		"preparing", "prepared", "check", "checking", "passed", "notYet", "nextStep", "nextCourse", "passedByTest", "signIn", "labBooting", "labReady", "startHere", "completed"}
	t := map[string]string{}
	for _, k := range keys {
		t[k] = i18n.T(lang, k, "{a}", "{b}")
	}
	name, display := "guest", "Guest"
	if u := UserOf(r); u != nil {
		name, display = u.LabName(), u.Name
	}
	d := placementData{Blocks: len(blocks), Client: map[string]any{
		"lang": lang, "signedIn": UserOf(r) != nil, "retake": path, "blocks": blocks, "courses": courses, "t": t,
		"oracle": sub != nil && sub.Practice == "oracle", "oracleText": oracleText(),
		"user": map[string]any{"username": name, "displayName": display, "greeting": []string{i18n.T("en", "labHello", display, name), i18n.T("en", "labHelloSub")}, "otherTab": i18n.T("en", "labOtherTab")},
	}}
	s.render(w, r, 200, "placement", Page{Lang: lang, Title: i18n.T(lang, "placementTitle"), Path: path, Class: "placement", Data: d})
}

func (s *Server) apiPlacement(w http.ResponseWriter, r *http.Request) {
	u := UserOf(r)
	if u == nil {
		http.Error(w, "sign in first", http.StatusUnauthorized)
		return
	}
	var b struct {
		Passed []learn.Pass `json:"passed"`
	}
	if !readJSON(w, r, &b) || len(b.Passed) > 500 {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	banks, err := s.Learn.UsableBanks(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var ok []learn.Pass
	for _, p := range b.Passed {
		if _, has := banks[p.CourseID]; has {
			ok = append(ok, p)
		}
	}
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if err := s.Learn.SavePlacementQ(ctx, tx, u.ID, ok); err != nil {
			return err
		}
		return s.recordPlacement(ctx, tx, u.ID, ok)
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeOK(w)
}
