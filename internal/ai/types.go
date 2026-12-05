package ai

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/xenycx/learn-linux/internal/lab"
	"github.com/xenycx/learn-linux/internal/workbook"
)

// Failure is one exercise or example that failed in the lab.
type Failure = lab.Failure

// VerifyVersion is the version of the verifier rules (see lab.VerifyVersion).
const VerifyVersion = lab.VerifyVersion

var (
	conceptRe = regexp.MustCompile(`^[a-z0-9]+(\.[a-z0-9_+-]+)+$`)
	idRe      = regexp.MustCompile(`^[a-z0-9-]+$`)
)

// SchemaError: the model's JSON does not match the format. The caller asks
// the model again; other errors stop the job.
type SchemaError struct{ msg string }

func (e *SchemaError) Error() string { return e.msg }

func schemaErr(label string, problems []string) error {
	if len(problems) > 6 {
		problems = problems[:6]
	}
	return &SchemaError{label + ": " + strings.Join(problems, "; ")}
}

// DayPlan is the planner's outline of a day (course_days.plan).
type DayPlan struct {
	Day                int       `json:"day"`
	Title              string    `json:"title"`
	Objectives         []string  `json:"objectives"`
	ConceptsIntroduced []Concept `json:"concepts_introduced"`
	ConceptsReinforced []string  `json:"concepts_reinforced"`
	Lab                string    `json:"lab"`
	EstimatedMinutes   int       `json:"estimated_minutes"`
}

// CoursePlan is what the planner returns.
type CoursePlan struct {
	Title   string     `json:"title"`
	Summary string     `json:"summary"`
	Badge   *PlanBadge `json:"badge,omitempty"`
	Days    []DayPlan  `json:"days"`
}

// PlanBadge is the course badge the planner names.
type PlanBadge struct {
	NameEn string `json:"name_en"`
	NameKa string `json:"name_ka"`
	TextEn string `json:"text_en"`
	TextKa string `json:"text_ka"`
	Crew   string `json:"crew"`
}

// has reports which of keys are present in a JSON object.
func missingKeys(raw json.RawMessage, path string, keys ...string) []string {
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return []string{path + " must be an object"}
	}
	var out []string
	for _, k := range keys {
		if v, ok := m[k]; !ok || string(v) == "null" {
			p := k
			if path != "" {
				p = path + "." + k
			}
			out = append(out, p+" is required")
		}
	}
	return out
}

// parsePlan checks a plan like the zod CoursePlan schema, with its defaults.
func parsePlan(raw json.RawMessage) (*CoursePlan, error) {
	var p CoursePlan
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, schemaErr("plan", []string{err.Error()})
	}
	probs := missingKeys(raw, "", "title", "summary", "days")
	if len(p.Days) < 1 {
		probs = append(probs, "days needs at least 1 day")
	}
	for i := range p.Days {
		d := &p.Days[i]
		at := fmt.Sprintf("days.%d", i)
		if d.Day <= 0 {
			probs = append(probs, at+".day must be a positive number")
		}
		if len(d.Objectives) < 1 {
			probs = append(probs, at+".objectives needs at least 1")
		}
		if len(d.ConceptsIntroduced) < 1 {
			probs = append(probs, at+".concepts_introduced needs at least 1")
		}
		for j, c := range d.ConceptsIntroduced {
			if !conceptRe.MatchString(c.ID) {
				probs = append(probs, fmt.Sprintf("%s.concepts_introduced.%d.id concept ids look like cmd.ls, awk.nr or bash.for-loop", at, j))
			}
		}
		for j, c := range d.ConceptsReinforced {
			if !conceptRe.MatchString(c) {
				probs = append(probs, fmt.Sprintf("%s.concepts_reinforced.%d concept ids look like cmd.ls, awk.nr or bash.for-loop", at, j))
			}
		}
		if d.ConceptsReinforced == nil {
			d.ConceptsReinforced = []string{}
		}
		switch d.Lab {
		case "":
			d.Lab = "terminal"
		case "terminal", "concept":
		default:
			probs = append(probs, at+`.lab must be "terminal" or "concept"`)
		}
		if d.EstimatedMinutes == 0 {
			d.EstimatedMinutes = 30
		} else if d.EstimatedMinutes < 0 {
			probs = append(probs, at+".estimated_minutes must be a positive number")
		}
	}
	if len(probs) > 0 {
		return nil, schemaErr("plan", probs)
	}
	return &p, nil
}

// parseWorkbook checks a workbook (zod Workbook schema).
func parseWorkbook(raw json.RawMessage, label string) (*workbook.Workbook, error) {
	wb, err := workbook.Parse(raw)
	if err != nil {
		return nil, schemaErr(label, []string{err.Error()})
	}
	return wb, nil
}

// PlacementQuiz is one quiz item of a placement test.
type PlacementQuiz struct {
	ID          string   `json:"id"`
	Question    string   `json:"question"`
	Options     []string `json:"options"`
	Answer      int      `json:"answer"`
	Explanation string   `json:"explanation"`
	Concepts    []string `json:"concepts"`
}

// PlacementTask is a hands-on task of a placement test (an exercise, hints optional).
type PlacementTask struct {
	Type     string   `json:"type"`
	ID       string   `json:"id"`
	Task     string   `json:"task"`
	Setup    string   `json:"setup"`
	Check    string   `json:"check"`
	Solution string   `json:"solution"`
	Hints    []string `json:"hints"`
	Concepts []string `json:"concepts"`
}

// PlacementBank is a course's placement test in one language.
type PlacementBank struct {
	Quizzes []PlacementQuiz `json:"quizzes"`
	Tasks   []PlacementTask `json:"tasks"`
}

// parseBank checks a bank like the zod PlacementBank schema, with its defaults.
func parseBank(raw json.RawMessage) (*PlacementBank, error) {
	var b PlacementBank
	if err := json.Unmarshal(raw, &b); err != nil {
		return nil, schemaErr("placement", []string{err.Error()})
	}
	var probs []string
	if len(b.Quizzes) < 1 {
		probs = append(probs, "quizzes needs at least 1 item")
	}
	var rawQ struct {
		Quizzes []json.RawMessage `json:"quizzes"`
		Tasks   []json.RawMessage `json:"tasks"`
	}
	_ = json.Unmarshal(raw, &rawQ)
	for i := range b.Quizzes {
		q := &b.Quizzes[i]
		at := fmt.Sprintf("quizzes.%d", i)
		if i < len(rawQ.Quizzes) {
			probs = append(probs, missingKeys(rawQ.Quizzes[i], at, "id", "question", "options", "answer")...)
		}
		if !idRe.MatchString(q.ID) {
			probs = append(probs, at+".id must match ^[a-z0-9-]+$")
		}
		if n := len(q.Options); n < 2 || n > 6 {
			probs = append(probs, at+".options needs 2 to 6 options")
		}
		if q.Answer < 0 || q.Answer >= len(q.Options) {
			probs = append(probs, at+".answer must be an index into options")
		}
		if q.Concepts == nil {
			q.Concepts = []string{}
		}
	}
	for i := range b.Tasks {
		t := &b.Tasks[i]
		at := fmt.Sprintf("tasks.%d", i)
		if i < len(rawQ.Tasks) {
			probs = append(probs, missingKeys(rawQ.Tasks[i], at, "id", "task", "setup", "check", "solution")...)
		}
		if t.Type == "" {
			t.Type = "exercise"
		} else if t.Type != "exercise" {
			probs = append(probs, at+`.type must be "exercise"`)
		}
		if !idRe.MatchString(t.ID) {
			probs = append(probs, at+".id must match ^[a-z0-9-]+$")
		}
		if len(t.Hints) > 3 {
			probs = append(probs, at+".hints at most 3")
		}
		if t.Hints == nil {
			t.Hints = []string{}
		}
		if t.Concepts == nil {
			t.Concepts = []string{}
		}
		for j, c := range t.Concepts {
			if !conceptRe.MatchString(c) {
				probs = append(probs, fmt.Sprintf("%s.concepts.%d concept ids look like cmd.ls", at, j))
			}
		}
	}
	if b.Tasks == nil {
		b.Tasks = []PlacementTask{}
	}
	if len(probs) > 0 {
		return nil, schemaErr("placement", probs)
	}
	return &b, nil
}

// BankProse is every prose string of a placement bank, keyed by path (for translation). Scripts are never included.
func BankProse(b *PlacementBank) map[string]string {
	out := map[string]string{}
	for i, q := range b.Quizzes {
		out[fmt.Sprintf("quizzes.%d.question", i)] = q.Question
		out[fmt.Sprintf("quizzes.%d.explanation", i)] = q.Explanation
		for j, o := range q.Options {
			out[fmt.Sprintf("quizzes.%d.options.%d", i, j)] = o
		}
	}
	for i, t := range b.Tasks {
		out[fmt.Sprintf("tasks.%d.task", i)] = t.Task
		for j, h := range t.Hints {
			out[fmt.Sprintf("tasks.%d.hints.%d", i, j)] = h
		}
	}
	return out
}
