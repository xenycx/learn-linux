// Package autopilot creates, plans, writes and publishes courses on its own,
// on a schedule, within a daily AI budget. core.go is the brain: a pure
// function from a snapshot of the database to the next actions (port of
// src/lib/server/autopilot-core.ts). autopilot.go runs it.
package autopilot

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/xenycx/learn-linux/internal/learn"
	"golang.org/x/text/unicode/norm"
)

// Settings of the autopilot (settings table, key "autopilot").
type Settings struct {
	Enabled        bool    `json:"enabled"`
	DailyBudgetUsd float64 `json:"dailyBudgetUsd"`
	TickMinutes    int     `json:"tickMinutes"`
	MaxCourses     int     `json:"maxCourses"`
	MinDays        int     `json:"minDays"`
	MaxDays        int     `json:"maxDays"`
	PrimaryLang    string  `json:"primaryLang"` // en or ka
	Translate      bool    `json:"translate"`
	Release        string  `json:"release"` // all, on_complete or daily
	AutoPublish    bool    `json:"autoPublish"`
}

// Defaults are the settings before the admin changes anything.
var Defaults = Settings{
	Enabled:        false,
	DailyBudgetUsd: 1,
	TickMinutes:    10,
	MaxCourses:     50,
	MinDays:        5,
	MaxDays:        12,
	PrimaryLang:    "en",
	Translate:      true,
	Release:        "all",
	AutoPublish:    true,
}

// Rough cost of each step in USD, used to check the budget before an enqueue.
const (
	CostPlan    = 0.02
	CostDay     = 0.05
	CostSuggest = 0.02
	CostBank    = 0.03
	CostCast    = 0.01
)

const (
	MaxPlanAttempts    = 2
	MaxDayRetries      = 1
	MaxSuggestsPerDay  = 8
	MinIdeas           = 3
	MaxBankAttempts    = 2
	MaxRecheckFailsDay = 3 // failed recheck_days jobs in 24 h before no new ones start
	MaxCastFailsDay    = 2 // failed draft_cast jobs of one subject in 24 h before no new ones start
)

// jsNumber is Number(v) of JavaScript for a decoded JSON value.
func jsNumber(v any) float64 {
	switch x := v.(type) {
	case nil:
		return 0
	case float64:
		return x
	case int:
		return float64(x)
	case bool:
		if x {
			return 1
		}
		return 0
	case string:
		s := strings.TrimSpace(x)
		if s == "" {
			return 0
		}
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			return f
		}
	}
	return math.NaN()
}

func num(v any, present bool, d, lo, hi float64) float64 {
	if !present {
		return d
	}
	n := jsNumber(v)
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return d
	}
	return math.Min(hi, math.Max(lo, n))
}

// jsRound is Math.round.
func jsRound(x float64) float64 { return math.Floor(x + 0.5) }

// NormalizeRaw fills in defaults and clamps every field to a sane range.
// raw is the decoded JSON (nil is fine).
func NormalizeRaw(raw map[string]any) Settings {
	get := func(k string) (any, bool) { v, ok := raw[k]; return v, ok }
	b := func(k string, d bool) bool {
		if v, ok := raw[k].(bool); ok {
			return v
		}
		return d
	}
	n := func(k string, d, lo, hi float64) float64 { v, ok := get(k); return num(v, ok, d, lo, hi) }
	minDays := int(jsRound(n("minDays", float64(Defaults.MinDays), 1, 60)))
	s := Settings{
		Enabled:        b("enabled", Defaults.Enabled),
		DailyBudgetUsd: n("dailyBudgetUsd", Defaults.DailyBudgetUsd, 0, 1000),
		TickMinutes:    int(jsRound(n("tickMinutes", float64(Defaults.TickMinutes), 1, 24*60))),
		MaxCourses:     int(jsRound(n("maxCourses", float64(Defaults.MaxCourses), 0, 10000))),
		MinDays:        minDays,
		MaxDays:        int(jsRound(n("maxDays", float64(Defaults.MaxDays), float64(minDays), 60))),
		PrimaryLang:    "en",
		Translate:      b("translate", Defaults.Translate),
		Release:        "all",
		AutoPublish:    b("autoPublish", Defaults.AutoPublish),
	}
	if raw["primaryLang"] == "ka" {
		s.PrimaryLang = "ka"
	}
	if r, _ := raw["release"].(string); r == "on_complete" || r == "daily" {
		s.Release = r
	}
	return s
}

// Normalize clamps settings to sane ranges (same rules as NormalizeRaw).
func Normalize(s Settings) Settings {
	var m map[string]any
	b, _ := json.Marshal(s)
	_ = json.Unmarshal(b, &m)
	return NormalizeRaw(m)
}

// DaySnap is one day as the autopilot sees it.
type DaySnap struct {
	ID          int
	Day         int
	Status      string // planned, queued, generating, verifying, translating, needs_review, published, failed
	AutoRetries int
	Stale       bool // published, but last checked with an older verify version
	Flagged     bool // published, but failed the re-check: still live, waiting for a rewrite
}

// CourseSnap is one course as the autopilot sees it.
type CourseSnap struct {
	ID            int
	Titles        []string // the title in every language it has
	Status        string   // draft, planning, planned, approved
	Published     bool
	PlanAttempts  int  // plan_course jobs the autopilot started
	AutoPublished bool // the autopilot published it once already
	Days          []DaySnap
	Bank          string // none, queued, writing, ready, failed: its placement test
	BankAttempts  int    // placement_bank jobs the autopilot started
	Manual        bool   // written by hand: the autopilot never plans or writes it
}

// IdeaSnap is an unused course idea.
type IdeaSnap struct {
	ID      int
	Title   string
	Goal    string
	Level   string
	Days    float64
	Prereqs []string
}

// Snapshot is the state decide() reads.
type Snapshot struct {
	Settings        Settings
	Force           bool // "Run now": one tick even when the autopilot is off
	Spent24h        float64
	BusyJobs        int // jobs queued or running
	RecheckFails24h int // recheck_days jobs that failed in 24 h
	Subjects        []SubjectSnap
	// Legacy: when Subjects is empty, Courses, Ideas and Suggests24h form one
	// live subject "linux". When Subjects is set, Decide ignores them
	// (Snapshot() still fills them with the totals, for the panel).
	Courses     []CourseSnap // oldest first
	Ideas       []IdeaSnap   // unused ideas, oldest first
	Suggests24h int
}

// Action kinds.
const (
	KindPublish       = "publish"
	KindPlan          = "plan"
	KindGenerate      = "generate"
	KindCreate        = "create"
	KindDismissIdea   = "dismiss_idea"
	KindSuggest       = "suggest"
	KindPlacementBank = "placement_bank"
	KindRecheck       = "recheck"
	KindDraftCast     = "draft_cast"
	KindWait          = "wait"
)

// Action is one step the autopilot takes. Kind says which fields are used.
type Action struct {
	Kind        string `json:"kind"`
	CourseID    int    `json:"courseId,omitempty"`
	Title       string `json:"title,omitempty"`
	Attempt     int    `json:"attempt,omitempty"`
	Approve     bool   `json:"approve,omitempty"`
	DayIDs      []int  `json:"dayIds,omitempty"`
	RetryDayIDs []int  `json:"retryDayIds,omitempty"`
	IdeaID      int    `json:"ideaId,omitempty"`
	Goal        string `json:"goal,omitempty"`
	Level       string `json:"level,omitempty"`
	Days        int    `json:"days,omitempty"` // create: course days; recheck: stale days
	PrereqIDs   []int  `json:"prereqIds,omitempty"`
	Reason      string `json:"reason,omitempty"`
	SubjectID   string `json:"subjectId,omitempty"`
}

var nonWord = regexp.MustCompile(`[^\p{L}\p{N}]+`)

// NormTitle makes titles comparable: lower case, no accents or punctuation.
func NormTitle(s string) string {
	return strings.TrimSpace(nonWord.ReplaceAllString(norm.NFKD.String(strings.ToLower(s)), " "))
}

var levelRanks = map[string]int{"beginner": 0, "intermediate": 1, "advanced": 2}

func levelRank(l string) int {
	if r, ok := levelRanks[strings.ToLower(l)]; ok {
		return r
	}
	return 1
}

func money(n float64) string { return fmt.Sprintf("$%.2f", n) }

func plural(n int, word string) string {
	if n == 1 {
		return word
	}
	return word + "s"
}

// IsRetry: a day the AI should write again (failed, needs review, or a live day that failed the re-check).
func IsRetry(d DaySnap) bool {
	return d.Status == "failed" || d.Status == "needs_review" || (d.Status == "published" && d.Flagged)
}

// PendingDays are the days the autopilot should (re)write next, in order. Empty when the course is done.
func PendingDays(c CourseSnap) []DaySnap {
	days := slices.Clone(c.Days)
	slices.SortStableFunc(days, func(a, b DaySnap) int { return a.Day - b.Day })
	var out []DaySnap
	for _, d := range days {
		if d.Status == "planned" || d.Status == "queued" || (IsRetry(d) && d.AutoRetries < MaxDayRetries) {
			out = append(out, d)
		}
	}
	return out
}

// IsUnfinished: a course still needs work from the autopilot (and it has not given up on it).
func IsUnfinished(c CourseSnap) bool {
	if c.Manual {
		return false
	}
	if c.Status == "draft" || c.Status == "planning" || len(c.Days) == 0 {
		return c.PlanAttempts < MaxPlanAttempts
	}
	return len(PendingDays(c)) > 0
}

// NeedsBank: a published, finished course with no placement test yet (and the autopilot has not given up on it).
func NeedsBank(c CourseSnap) bool {
	hasPublished := false
	for _, d := range c.Days {
		if d.Status == "published" {
			hasPublished = true
		}
	}
	if !c.Published || IsUnfinished(c) || !hasPublished || (c.Manual && len(PendingDays(c)) > 0) {
		return false
	}
	if c.Bank == "ready" || c.Bank == "queued" || c.Bank == "writing" {
		return false
	}
	return c.BankAttempts < MaxBankAttempts
}

func titleOf(c CourseSnap) string {
	if len(c.Titles) > 0 {
		return c.Titles[0]
	}
	return fmt.Sprintf("#%d", c.ID)
}

// SubjectSettings are the per-subject autopilot settings (subjects.settings).
type SubjectSettings = learn.SubjectSettings

// SubjectSnap is one subject as the autopilot sees it.
type SubjectSnap struct {
	ID           string
	Pack         string // AI prompt pack: linux, git, generic
	Status       string // draft, building, live, archived
	Position     int
	Settings     SubjectSettings
	Spent24h     float64
	Suggests24h  int
	Courses      []CourseSnap // this subject, oldest first
	Ideas        []IdeaSnap   // this subject, unused, oldest first
	CastMembers  int          // members of its cast, hidden ones too
	CastFails24h int          // draft_cast jobs of this subject that failed in 24 h
}

// Active: the autopilot works on this subject.
func (s SubjectSnap) Active() bool {
	return (s.Status == "building" || s.Status == "live") && s.Settings.Autopilot
}

// NeedsCast: an active subject other than Linux with no cast yet (and the
// autopilot has not given up on it today). Linux has the built-in crew.
func (s SubjectSnap) NeedsCast() bool {
	return s.Active() && s.ID != learn.DefaultSubject && s.Pack != "linux" &&
		s.CastMembers == 0 && s.CastFails24h < MaxCastFailsDay
}

func (s SubjectSnap) weight() float64 {
	if s.Settings.Weight > 0 {
		return s.Settings.Weight
	}
	return 1
}

func (s SubjectSnap) minIdeas() int {
	if s.Settings.MinIdeas > 0 {
		return s.Settings.MinIdeas
	}
	return MinIdeas
}

func (s SubjectSnap) maxSuggests() int {
	if s.Settings.MaxSuggestsPerDay > 0 {
		return s.Settings.MaxSuggestsPerDay
	}
	return MaxSuggestsPerDay
}

func (s SubjectSnap) publishedCourses() int {
	n := 0
	for _, c := range s.Courses {
		if c.Published {
			n++
		}
	}
	return n
}

// AllSubjects are the subjects of the snapshot. With no Subjects, the legacy
// fields form one live subject "linux" with the autopilot on.
func (s Snapshot) AllSubjects() []SubjectSnap {
	if len(s.Subjects) > 0 {
		return s.Subjects
	}
	return []SubjectSnap{{
		ID: learn.DefaultSubject, Status: "live", Settings: SubjectSettings{Autopilot: true},
		Spent24h: s.Spent24h, Suggests24h: s.Suggests24h, Courses: s.Courses, Ideas: s.Ideas,
	}}
}

// FairOrder sorts subjects for a tick: least spend per weight first, then
// fewest published courses, then position.
func FairOrder(subs []SubjectSnap) []SubjectSnap {
	out := slices.Clone(subs)
	slices.SortStableFunc(out, func(a, b SubjectSnap) int {
		x, y := a.Spent24h/a.weight(), b.Spent24h/b.weight()
		if x < y {
			return -1
		}
		if x > y {
			return 1
		}
		if d := a.publishedCourses() - b.publishedCourses(); d != 0 {
			return d
		}
		if d := a.Position - b.Position; d != 0 {
			return d
		}
		return strings.Compare(a.ID, b.ID)
	})
	return out
}

// tickState is shared by the subjects of one tick.
type tickState struct {
	st         Settings
	leftGlobal float64
	courses    int            // courses in all subjects (global cap)
	titles     map[string]int // course titles of all subjects (prereq lookups)
}

// subjectLeft is the budget a subject may still use: the global rest, and its own cap if it has one.
func subjectLeft(sub SubjectSnap, leftGlobal, spentHere float64) (float64, bool) {
	if sub.Settings.BudgetUsd > 0 {
		own := sub.Settings.BudgetUsd - sub.Spent24h - spentHere
		if own < leftGlobal {
			return own, true
		}
	}
	return leftGlobal, false
}

func budgetReason(sub SubjectSnap, own bool, st Settings, spentGlobal float64) string {
	if own {
		return fmt.Sprintf("Subject budget reached (%s of %s in 24 h), waiting", money(sub.Spent24h), money(sub.Settings.BudgetUsd))
	}
	return fmt.Sprintf("Budget reached (%s of %s in 24 h), waiting", money(spentGlobal), money(st.DailyBudgetUsd))
}

// subResult is what one subject wants in a tick.
type subResult struct {
	dismiss []Action
	work    []Action // plan, generate, create, suggest
	reason  string   // why it waits, when work is empty
	blocked bool     // an unfinished course waits on the budget: its banks wait too
	spent   float64  // rough cost of work
}

// decideSubject is the old single-catalog logic, scoped to one subject:
// continue the oldest unfinished course, else create from a startable idea,
// and keep ideas in stock.
func decideSubject(sub SubjectSnap, t tickState, spentGlobal float64) subResult {
	var r subResult
	st := t.st
	left, own := subjectLeft(sub, t.leftGlobal, 0)
	wait := func() string { return budgetReason(sub, own, st, spentGlobal) }

	// 1. Continue the oldest unfinished course.
	for _, c := range sub.Courses {
		if !IsUnfinished(c) {
			continue
		}
		title := titleOf(c)
		if c.Status == "draft" || c.Status == "planning" || len(c.Days) == 0 {
			if left < CostPlan {
				r.reason, r.blocked = wait(), true
				return r
			}
			r.work = []Action{{Kind: KindPlan, CourseID: c.ID, Title: title, Attempt: c.PlanAttempts + 1, SubjectID: sub.ID}}
			r.spent = CostPlan
			return r
		}
		if left < CostDay {
			r.reason, r.blocked = wait(), true
			return r
		}
		// Only as many days as the budget allows, so one job can not overspend much.
		pending := PendingDays(c)
		n := max(1, int(math.Floor(left/CostDay)))
		chunk := pending[:min(n, len(pending))]
		a := Action{Kind: KindGenerate, CourseID: c.ID, Title: title, Approve: c.Status != "approved", DayIDs: []int{}, RetryDayIDs: []int{}, SubjectID: sub.ID}
		for _, d := range chunk {
			a.DayIDs = append(a.DayIDs, d.ID)
			if IsRetry(d) {
				a.RetryDayIDs = append(a.RetryDayIDs, d.ID)
			}
		}
		r.work = []Action{a}
		r.spent = CostDay * float64(len(chunk))
		return r
	}

	// 2. No active course: start a new one from an idea.
	if t.courses >= st.MaxCourses {
		r.reason = fmt.Sprintf("Reached %d courses, not creating more", st.MaxCourses)
		return r
	}
	if m := sub.Settings.MaxCourses; m > 0 && len(sub.Courses) >= m {
		r.reason = fmt.Sprintf("Reached %d courses in this subject, not creating more", m)
		return r
	}
	// Titles of this subject: a repeat here is a duplicate. A title may repeat across subjects.
	byTitle := map[string]int{}
	for _, c := range sub.Courses {
		for _, x := range c.Titles {
			byTitle[NormTitle(x)] = c.ID
		}
	}
	// Prereqs: this subject first, then any subject.
	lookup := func(title string) (int, bool) {
		k := NormTitle(title)
		if id, ok := byTitle[k]; ok {
			return id, true
		}
		id, ok := t.titles[k]
		return id, ok
	}
	var fresh []IdeaSnap
	for _, i := range sub.Ideas {
		if _, ok := byTitle[NormTitle(i.Title)]; ok {
			r.dismiss = append(r.dismiss, Action{Kind: KindDismissIdea, IdeaID: i.ID, Title: i.Title, Reason: "a course with this title exists", SubjectID: sub.ID})
		} else {
			fresh = append(fresh, i)
		}
	}
	ready := func(i IdeaSnap) bool {
		for _, x := range i.Prereqs {
			if _, ok := lookup(x); !ok {
				return false
			}
		}
		return true
	}
	// Build the path: only ideas whose prerequisite courses all exist can
	// start. An empty subject starts with a beginner course that needs
	// nothing. Then beginner before advanced, then oldest.
	startable := func(i IdeaSnap) bool {
		return ready(i) && (len(sub.Courses) > 0 || (len(i.Prereqs) == 0 && levelRank(i.Level) == 0))
	}
	var ranked []IdeaSnap
	for _, i := range fresh {
		if startable(i) {
			ranked = append(ranked, i)
		}
	}
	slices.SortStableFunc(ranked, func(a, b IdeaSnap) int {
		if x := levelRank(a.Level) - levelRank(b.Level); x != 0 {
			return x
		}
		if x := len(a.Prereqs) - len(b.Prereqs); x != 0 {
			return x
		}
		return a.ID - b.ID
	})
	var pick *IdeaSnap
	if len(ranked) > 0 {
		pick = &ranked[0]
	}
	if pick != nil {
		if left < CostPlan {
			r.reason = wait()
			return r
		}
		days := int(jsRound(pick.Days))
		if days == 0 {
			days = st.MinDays
		}
		days = min(st.MaxDays, max(st.MinDays, days))
		prereqIDs := []int{}
		for _, x := range pick.Prereqs {
			if id, ok := lookup(x); ok && !slices.Contains(prereqIDs, id) {
				prereqIDs = append(prereqIDs, id)
			}
		}
		r.work = append(r.work, Action{Kind: KindCreate, IdeaID: pick.ID, Title: pick.Title, Goal: pick.Goal, Level: pick.Level, Days: days, PrereqIDs: prereqIDs, SubjectID: sub.ID})
		left -= CostPlan
		r.spent += CostPlan
	}

	// 3. Keep a few ideas in stock.
	// Count only ideas that can start soon; blocked ones do not keep the path moving.
	picked := 0
	if pick != nil {
		picked = 1
	}
	if len(ranked)-picked < sub.minIdeas() {
		if sub.Suggests24h >= sub.maxSuggests() {
			if pick == nil {
				r.reason = fmt.Sprintf("No course ideas left and %d suggestion runs in 24 h, waiting", sub.maxSuggests())
			}
		} else if left >= CostSuggest {
			r.work = append(r.work, Action{Kind: KindSuggest, SubjectID: sub.ID})
			r.spent += CostSuggest
		} else if pick == nil {
			r.reason = wait()
		}
	}
	return r
}

// Decide returns the next actions for a snapshot.
func Decide(s Snapshot) []Action {
	st := s.Settings
	if !st.Enabled && !s.Force {
		return []Action{{Kind: KindWait, Reason: "Autopilot is off"}}
	}
	multi := len(s.Subjects) > 0
	subs := s.AllSubjects()
	var active []SubjectSnap
	for _, sub := range subs {
		if sub.Active() {
			active = append(active, sub)
		}
	}
	var out []Action

	// Publishing is free, so it happens even when the queue is busy or the budget is spent.
	// Only once per course: if an admin unpublishes it later, it stays hidden.
	// Building and live subjects, even with their own autopilot off. A
	// course in a building subject is published but stays out of sight,
	// because the subject is hidden. Draft and archived ones are left alone.
	if st.AutoPublish {
		for _, sub := range subs {
			if sub.Status != "building" && sub.Status != "live" {
				continue
			}
			for _, c := range sub.Courses {
				if c.Published || c.AutoPublished {
					continue
				}
				for _, d := range c.Days {
					if d.Status == "published" {
						out = append(out, Action{Kind: KindPublish, CourseID: c.ID, Title: titleOf(c), SubjectID: sub.ID})
						break
					}
				}
			}
		}
	}

	if s.BusyJobs > 0 {
		return append(out, Action{Kind: KindWait, Reason: fmt.Sprintf("Queue busy (%d %s), waiting", s.BusyJobs, plural(s.BusyJobs, "job"))})
	}

	// 0. Re-check published days written under older verifier rules, in every
	// subject. VM only, no AI, so no budget. The free queue (checked above)
	// means at most one at a time.
	stale, total := 0, 0
	titles := map[string]int{}
	for _, sub := range subs {
		total += len(sub.Courses)
		for _, c := range sub.Courses {
			for _, x := range c.Titles {
				if _, ok := titles[NormTitle(x)]; !ok {
					titles[NormTitle(x)] = c.ID
				}
			}
			for _, d := range c.Days {
				if d.Status == "published" && d.Stale {
					stale++
				}
			}
		}
	}
	if stale > 0 && s.RecheckFails24h < MaxRecheckFailsDay {
		return append(out, Action{Kind: KindRecheck, Days: stale})
	}

	// 1 to 3, per subject in fairness order. The first subject with work wins the tick.
	t := tickState{st: st, leftGlobal: st.DailyBudgetUsd - s.Spent24h, courses: total, titles: titles}
	order := FairOrder(active)

	// A subject with no cast of characters gets one first: it is cheap, and
	// its courses then meet their characters from day one. One per tick,
	// the whole tick (the queue runs one job at a time).
	for _, sub := range order {
		if !sub.NeedsCast() {
			continue
		}
		if left, _ := subjectLeft(sub, t.leftGlobal, 0); left < CostCast {
			continue
		}
		return append(out, Action{Kind: KindDraftCast, SubjectID: sub.ID, Title: sub.ID, Attempt: sub.CastFails24h + 1})
	}
	var dismiss, work []Action
	var winner string
	var spent float64
	var reasons []string
	blocked := map[string]bool{}
	for _, sub := range order {
		r := decideSubject(sub, t, s.Spent24h)
		dismiss = append(dismiss, r.dismiss...)
		if r.blocked {
			blocked[sub.ID] = true
		}
		if winner != "" {
			continue
		}
		if len(r.work) > 0 {
			winner, work, spent = sub.ID, r.work, r.spent
			continue
		}
		if r.reason != "" {
			if multi {
				reasons = append(reasons, sub.ID+": "+r.reason)
			} else {
				reasons = append(reasons, r.reason)
			}
		}
	}
	out = append(out, dismiss...)
	out = append(out, work...)
	if winner == "" {
		switch {
		case len(active) == 0:
			out = append(out, Action{Kind: KindWait, Reason: "No subject has the autopilot on"})
		case len(reasons) > 0:
			out = append(out, Action{Kind: KindWait, Reason: strings.Join(reasons, "; ")})
		}
	}
	has := func(kinds ...string) bool {
		for _, a := range out {
			if slices.Contains(kinds, a.Kind) {
				return true
			}
		}
		return false
	}
	// Course work (plan or write) is the whole tick.
	if has(KindPlan, KindGenerate) {
		return out
	}

	// 4. Low priority: a placement test for one published course that has none,
	// in fairness order. Only with budget left after the rest of the tick.
	bankDone := false
	for _, sub := range order {
		if blocked[sub.ID] || bankDone {
			continue
		}
		for _, c := range sub.Courses {
			if !NeedsBank(c) {
				continue
			}
			here := 0.0
			if sub.ID == winner {
				here = spent
			}
			left, own := subjectLeft(sub, t.leftGlobal-spent, here)
			if left >= CostBank {
				out = append(out, Action{Kind: KindPlacementBank, CourseID: c.ID, Title: titleOf(c), Attempt: c.BankAttempts + 1, SubjectID: sub.ID})
			} else if !has(KindCreate, KindSuggest, KindWait) {
				out = append(out, Action{Kind: KindWait, Reason: budgetReason(sub, own, st, s.Spent24h)})
			}
			bankDone = true
			break
		}
	}
	other := false
	for _, a := range out {
		if a.Kind != KindPublish && a.Kind != KindDismissIdea {
			other = true
		}
	}
	if !other {
		out = append(out, Action{Kind: KindWait, Reason: "Nothing to do"})
	}
	return out
}
