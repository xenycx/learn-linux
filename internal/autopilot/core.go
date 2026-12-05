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
)

const (
	MaxPlanAttempts    = 2
	MaxDayRetries      = 1
	MaxSuggestsPerDay  = 8
	MinIdeas           = 3
	MaxBankAttempts    = 2
	MaxRecheckFailsDay = 3 // failed recheck_days jobs in 24 h before no new ones start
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
	Suggests24h     int
	RecheckFails24h int          // recheck_days jobs that failed in 24 h
	Courses         []CourseSnap // oldest first
	Ideas           []IdeaSnap   // unused ideas, oldest first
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
	if !c.Published || IsUnfinished(c) || !hasPublished {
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

// Decide returns the next actions for a snapshot.
func Decide(s Snapshot) []Action {
	st := s.Settings
	if !st.Enabled && !s.Force {
		return []Action{{Kind: KindWait, Reason: "Autopilot is off"}}
	}
	var out []Action

	// Publishing is free, so it happens even when the queue is busy or the budget is spent.
	// Only once per course: if an admin unpublishes it later, it stays hidden.
	if st.AutoPublish {
		for _, c := range s.Courses {
			if c.Published || c.AutoPublished {
				continue
			}
			for _, d := range c.Days {
				if d.Status == "published" {
					out = append(out, Action{Kind: KindPublish, CourseID: c.ID, Title: titleOf(c)})
					break
				}
			}
		}
	}

	if s.BusyJobs > 0 {
		return append(out, Action{Kind: KindWait, Reason: fmt.Sprintf("Queue busy (%d %s), waiting", s.BusyJobs, plural(s.BusyJobs, "job"))})
	}

	// 0. Re-check published days written under older verifier rules. VM only, no
	// AI, so no budget. The free queue (checked above) means at most one at a time.
	stale := 0
	for _, c := range s.Courses {
		for _, d := range c.Days {
			if d.Status == "published" && d.Stale {
				stale++
			}
		}
	}
	if stale > 0 && s.RecheckFails24h < MaxRecheckFailsDay {
		return append(out, Action{Kind: KindRecheck, Days: stale})
	}

	left := st.DailyBudgetUsd - s.Spent24h
	budgetWait := func() Action {
		return Action{Kind: KindWait, Reason: fmt.Sprintf("Budget reached (%s of %s in 24 h), waiting", money(s.Spent24h), money(st.DailyBudgetUsd))}
	}

	// 1. Continue the oldest unfinished course.
	for _, c := range s.Courses {
		if !IsUnfinished(c) {
			continue
		}
		title := titleOf(c)
		if c.Status == "draft" || c.Status == "planning" || len(c.Days) == 0 {
			if left < CostPlan {
				return append(out, budgetWait())
			}
			return append(out, Action{Kind: KindPlan, CourseID: c.ID, Title: title, Attempt: c.PlanAttempts + 1})
		}
		if left < CostDay {
			return append(out, budgetWait())
		}
		// Only as many days as the budget allows, so one job can not overspend much.
		pending := PendingDays(c)
		n := max(1, int(math.Floor(left/CostDay)))
		chunk := pending[:min(n, len(pending))]
		a := Action{Kind: KindGenerate, CourseID: c.ID, Title: title, Approve: c.Status != "approved", DayIDs: []int{}, RetryDayIDs: []int{}}
		for _, d := range chunk {
			a.DayIDs = append(a.DayIDs, d.ID)
			if IsRetry(d) {
				a.RetryDayIDs = append(a.RetryDayIDs, d.ID)
			}
		}
		return append(out, a)
	}

	// 2. No active course: start a new one from an idea.
	if len(s.Courses) >= st.MaxCourses {
		out = append(out, Action{Kind: KindWait, Reason: fmt.Sprintf("Reached %d courses, not creating more", st.MaxCourses)})
	} else {
		byTitle := map[string]int{}
		for _, c := range s.Courses {
			for _, t := range c.Titles {
				byTitle[NormTitle(t)] = c.ID
			}
		}
		var fresh []IdeaSnap
		for _, i := range s.Ideas {
			if _, ok := byTitle[NormTitle(i.Title)]; ok {
				out = append(out, Action{Kind: KindDismissIdea, IdeaID: i.ID, Title: i.Title, Reason: "a course with this title exists"})
			} else {
				fresh = append(fresh, i)
			}
		}
		ready := func(i IdeaSnap) bool {
			for _, t := range i.Prereqs {
				if _, ok := byTitle[NormTitle(t)]; !ok {
					return false
				}
			}
			return true
		}
		// Build the catalog as a path: only ideas whose prerequisite courses all
		// exist can start. An empty catalog starts with a beginner course that
		// needs nothing. Then beginner before advanced, then oldest.
		startable := func(i IdeaSnap) bool {
			return ready(i) && (len(s.Courses) > 0 || (len(i.Prereqs) == 0 && levelRank(i.Level) == 0))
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
				return append(out, budgetWait())
			}
			days := int(jsRound(pick.Days))
			if days == 0 {
				days = st.MinDays
			}
			days = min(st.MaxDays, max(st.MinDays, days))
			prereqIDs := []int{}
			for _, t := range pick.Prereqs {
				if id, ok := byTitle[NormTitle(t)]; ok && !slices.Contains(prereqIDs, id) {
					prereqIDs = append(prereqIDs, id)
				}
			}
			out = append(out, Action{Kind: KindCreate, IdeaID: pick.ID, Title: pick.Title, Goal: pick.Goal, Level: pick.Level, Days: days, PrereqIDs: prereqIDs})
			left -= CostPlan
		}

		// 3. Keep a few ideas in stock.
		// Count only ideas that can start soon; blocked ones do not keep the path moving.
		picked := 0
		if pick != nil {
			picked = 1
		}
		if len(ranked)-picked < MinIdeas {
			if s.Suggests24h >= MaxSuggestsPerDay {
				if pick == nil {
					out = append(out, Action{Kind: KindWait, Reason: fmt.Sprintf("No course ideas left and %d suggestion runs in 24 h, waiting", MaxSuggestsPerDay)})
				}
			} else if left >= CostSuggest {
				out = append(out, Action{Kind: KindSuggest})
			} else if pick == nil {
				out = append(out, budgetWait())
			}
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
	// 4. Low priority: a placement test for one published course that has none.
	// Free queue only (checked above), and only with budget left after the rest.
	if has(KindSuggest) {
		left -= CostSuggest
	}
	for _, c := range s.Courses {
		if !NeedsBank(c) {
			continue
		}
		if left >= CostBank {
			out = append(out, Action{Kind: KindPlacementBank, CourseID: c.ID, Title: titleOf(c), Attempt: c.BankAttempts + 1})
		} else if !has(KindCreate, KindSuggest, KindWait) {
			out = append(out, budgetWait())
		}
		break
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
