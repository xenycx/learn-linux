// Package workbook holds the lesson format the AI writes and the site renders.
// It is the Go side of the old src/lib/workbook.ts (zod schemas): the same
// JSON, so every stored course reads as before.
package workbook

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"math/rand/v2"
	"regexp"
	"strconv"
	"strings"
)

var (
	conceptRe = regexp.MustCompile(`^[a-z0-9]+(\.[a-z0-9_+-]+)+$`)
	idRe      = regexp.MustCompile(`^[a-z0-9-]+$`)
)

// FlagRow is one row of a flags table.
type FlagRow struct {
	Flag     string `json:"flag"`
	Meaning  string `json:"meaning"`
	Mnemonic string `json:"mnemonic"`
}

// Section is one block of a lesson. Type says which fields are used:
//
//	explain:  Markdown
//	example:  Command, Explanation, Setup?, ExpectError?, Output?
//	flags:    Command, Rows
//	try:      Prompt, Setup? (gets the try ready: what it looks at)
//	exercise: ID, Task, Setup, Check, Solution, Hints (1-3), Concepts,
//	          or Query (+ Ordered, DB): then Check and Solution are built
//	quiz:     Question, Options (2+), Answer, Explanation
type Section struct {
	Type        string    `json:"type"`
	Markdown    string    `json:"markdown,omitempty"`
	Command     string    `json:"command,omitempty"`
	Explanation string    `json:"explanation,omitempty"`
	Setup       string    `json:"setup,omitempty"`
	ExpectError bool      `json:"expect_error,omitempty"`
	Output      *string   `json:"output,omitempty"`
	Rows        []FlagRow `json:"rows,omitempty"`
	Prompt      string    `json:"prompt,omitempty"`
	ID          string    `json:"id,omitempty"`
	Task        string    `json:"task,omitempty"`
	Check       string    `json:"check,omitempty"`
	Solution    string    `json:"solution,omitempty"`
	Hints       []string  `json:"hints,omitempty"`
	Concepts    []string  `json:"concepts,omitempty"`
	Question    string    `json:"question,omitempty"`
	Options     []string  `json:"options,omitempty"`
	Answer      *int      `json:"answer,omitempty"`
	// Query exercises (Oracle): the right SELECT. The site builds Check and
	// Solution from it (FillQuery), so the learner just writes a query.
	Query   string `json:"query,omitempty"`
	Ordered bool   `json:"ordered,omitempty"`
	DB      string `json:"db,omitempty"`
}

// MarshalJSON keeps required fields even when empty (quiz explanation, example explanation...).
func (s Section) MarshalJSON() ([]byte, error) {
	m := map[string]any{"type": s.Type}
	switch s.Type {
	case "explain":
		m["markdown"] = s.Markdown
	case "example":
		m["command"], m["explanation"] = s.Command, s.Explanation
		if s.Setup != "" {
			m["setup"] = s.Setup
		}
		if s.ExpectError {
			m["expect_error"] = true
		}
		if s.Output != nil {
			m["output"] = *s.Output
		}
	case "flags":
		m["command"], m["rows"] = s.Command, nonNil(s.Rows)
	case "try":
		m["prompt"] = s.Prompt
		if s.Setup != "" {
			m["setup"] = s.Setup
		}
	case "exercise":
		m["id"], m["task"], m["setup"], m["check"], m["solution"] = s.ID, s.Task, s.Setup, s.Check, s.Solution
		m["hints"], m["concepts"] = nonNil(s.Hints), nonNil(s.Concepts)
		if s.Query != "" {
			m["query"] = s.Query
			if s.Ordered {
				m["ordered"] = true
			}
			if s.DB == "remote" {
				m["db"] = "remote"
			}
		}
	case "quiz":
		m["question"], m["options"], m["explanation"] = s.Question, nonNil(s.Options), s.Explanation
		a := 0
		if s.Answer != nil {
			a = *s.Answer
		}
		m["answer"] = a
	}
	return json.Marshal(m)
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// AnswerIndex is the quiz answer (0 when missing).
func (s *Section) AnswerIndex() int {
	if s.Answer == nil {
		return 0
	}
	return *s.Answer
}

type Workbook struct {
	Day                int       `json:"day"`
	Title              string    `json:"title"`
	Summary            string    `json:"summary"`
	EstimatedMinutes   int       `json:"estimated_minutes"`
	ConceptsIntroduced []string  `json:"concepts_introduced"`
	ConceptsReinforced []string  `json:"concepts_reinforced"`
	Sections           []Section `json:"sections"`
	Challenge          *Section  `json:"challenge,omitempty"`
}

// Exercises are the exercise sections, then the challenge.
func (w *Workbook) Exercises() []*Section {
	var out []*Section
	for i := range w.Sections {
		if w.Sections[i].Type == "exercise" {
			out = append(out, &w.Sections[i])
		}
	}
	if w.Challenge != nil {
		out = append(out, w.Challenge)
	}
	return out
}

// Quizzes are the quiz sections in order.
func (w *Workbook) Quizzes() []*Section {
	var out []*Section
	for i := range w.Sections {
		if w.Sections[i].Type == "quiz" {
			out = append(out, &w.Sections[i])
		}
	}
	return out
}

// Parse reads and validates a workbook. The error lists what is wrong.
func Parse(raw []byte) (*Workbook, error) {
	var w Workbook
	if err := json.Unmarshal(raw, &w); err != nil {
		return nil, err
	}
	if w.Challenge != nil {
		w.Challenge.Type = "exercise"
	}
	if err := w.Validate(); err != nil {
		return nil, err
	}
	w.FillQueries()
	return &w, nil
}

type Problems []string

func (p Problems) Error() string { return strings.Join(p, "; ") }

func (w *Workbook) Validate() error {
	var p Problems
	add := func(path, msg string) { p = append(p, path+" "+msg) }
	if w.Day <= 0 {
		add("day", "must be a positive number")
	}
	if w.EstimatedMinutes <= 0 {
		add("estimated_minutes", "must be a positive number")
	}
	for i, c := range append(append([]string{}, w.ConceptsIntroduced...), w.ConceptsReinforced...) {
		if !conceptRe.MatchString(c) {
			add("concepts."+strconv.Itoa(i), "concept ids look like cmd.ls, awk.nr or bash.for-loop")
		}
	}
	if len(w.Sections) < 3 {
		add("sections", "needs at least 3 sections")
	}
	for i := range w.Sections {
		validateSection(&w.Sections[i], "sections."+strconv.Itoa(i), add)
	}
	if w.Challenge != nil {
		validateSection(w.Challenge, "challenge", add)
	}
	if len(p) > 0 {
		return p
	}
	return nil
}

func validateSection(s *Section, path string, add func(string, string)) {
	switch s.Type {
	case "explain", "try", "flags":
	case "example":
		if s.Command == "" {
			add(path+".command", "is required")
		}
	case "exercise":
		if !idRe.MatchString(s.ID) {
			add(path+".id", "must match ^[a-z0-9-]+$")
		}
		if n := len(s.Hints); n < 1 || n > 3 {
			add(path+".hints", "needs 1 to 3 hints")
		}
		if s.Query != "" && !IsQuery(s.Query) {
			add(path+".query", "must be one SELECT (or WITH) statement")
		}
		if len(s.Concepts) < 1 {
			add(path+".concepts", "needs at least 1 concept")
		}
		for j, c := range s.Concepts {
			if !conceptRe.MatchString(c) {
				add(fmt.Sprintf("%s.concepts.%d", path, j), "concept ids look like cmd.ls")
			}
		}
	case "quiz":
		if len(s.Options) < 2 {
			add(path+".options", "needs at least 2 options")
		}
		if s.Answer == nil || *s.Answer < 0 {
			add(path+".answer", "must be a non-negative index")
		}
	default:
		add(path+".type", fmt.Sprintf("unknown section type %q", s.Type))
	}
}

// Prose is every prose string of a workbook, keyed by its path (for translation).
func (w *Workbook) Prose() map[string]string {
	out := map[string]string{"title": w.Title, "summary": w.Summary}
	ex := func(e *Section, p string) {
		out[p+".task"] = e.Task
		for i, h := range e.Hints {
			out[fmt.Sprintf("%s.hints.%d", p, i)] = h
		}
	}
	for i := range w.Sections {
		s := &w.Sections[i]
		p := "sections." + strconv.Itoa(i)
		switch s.Type {
		case "explain":
			out[p+".markdown"] = s.Markdown
		case "example":
			out[p+".explanation"] = s.Explanation
		case "try":
			out[p+".prompt"] = s.Prompt
		case "flags":
			for j, r := range s.Rows {
				out[fmt.Sprintf("%s.rows.%d.meaning", p, j)] = r.Meaning
				out[fmt.Sprintf("%s.rows.%d.mnemonic", p, j)] = r.Mnemonic
			}
		case "exercise":
			ex(s, p)
		case "quiz":
			out[p+".question"] = s.Question
			out[p+".explanation"] = s.Explanation
			for j, o := range s.Options {
				out[fmt.Sprintf("%s.options.%d", p, j)] = o
			}
		}
	}
	if w.Challenge != nil {
		ex(w.Challenge, "challenge")
	}
	return out
}

// WithProse copies v (any JSON value) and replaces the strings at the given
// paths. Only existing string fields change; empty values are skipped.
func WithProse[T any](v T, tr map[string]string) (T, error) {
	var out T
	raw, err := json.Marshal(v)
	if err != nil {
		return out, err
	}
	var tree any
	if err := json.Unmarshal(raw, &tree); err != nil {
		return out, err
	}
	for path, val := range tr {
		if strings.TrimSpace(val) == "" {
			continue
		}
		keys := strings.Split(path, ".")
		node := tree
		for _, k := range keys[:len(keys)-1] {
			node = child(node, k)
		}
		last := keys[len(keys)-1]
		switch n := node.(type) {
		case map[string]any:
			if _, ok := n[last].(string); ok {
				n[last] = val
			}
		case []any:
			if i, err := strconv.Atoi(last); err == nil && i >= 0 && i < len(n) {
				if _, ok := n[i].(string); ok {
					n[i] = val
				}
			}
		}
	}
	raw, err = json.Marshal(tree)
	if err != nil {
		return out, err
	}
	err = json.Unmarshal(raw, &out)
	return out, err
}

func child(node any, k string) any {
	switch n := node.(type) {
	case map[string]any:
		return n[k]
	case []any:
		if i, err := strconv.Atoi(k); err == nil && i >= 0 && i < len(n) {
			return n[i]
		}
	}
	return nil
}

// optionRef: an option that points at other options ("B and C", "all of the
// above"); a quiz with one keeps its order.
var optionRef = regexp.MustCompile(`(?i)^\s*\(?[a-d]\)?(\s*(,|and|&|or|და|ან)\s*\(?[a-d]\)?)+\s*\.?$|\b(all|none|both) of the (above|below)\b|ზემოთ ჩამოთვლილ|ქვემოთ ჩამოთვლილ`)

// Shuffled is a copy of a quiz with its options in an order picked by seed
// (the same seed gives the same order), and the answer moved with them. The
// AI tends to put the right option first; the page must not.
func (s *Section) Shuffled(seed string) *Section {
	if s.Type != "quiz" || len(s.Options) < 2 {
		return s
	}
	for _, o := range s.Options {
		if optionRef.MatchString(o) {
			return s
		}
	}
	h := fnv.New64a()
	h.Write([]byte(seed + "\x00" + s.Question))
	r := rand.New(rand.NewPCG(h.Sum64(), 0x9e3779b97f4a7c15))
	order := r.Perm(len(s.Options))
	c := *s
	c.Options = make([]string, len(s.Options))
	ans := s.AnswerIndex()
	for to, from := range order {
		c.Options[to] = s.Options[from]
		if from == ans {
			a := to
			c.Answer = &a
		}
	}
	return &c
}
