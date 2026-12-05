// Tests for the autopilot decision logic. Port of tests/autopilot.test.mjs.
package autopilot

import (
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"testing"
)

var on = func() Settings { s := Defaults; s.Enabled = true; return s }()

type snapOpt func(*Snapshot)

func snap(opts ...snapOpt) Snapshot {
	s := Snapshot{Settings: on}
	for _, o := range opts {
		o(&s)
	}
	return s
}

func withCourses(c ...CourseSnap) snapOpt { return func(s *Snapshot) { s.Courses = c } }
func withIdeas(i ...IdeaSnap) snapOpt     { return func(s *Snapshot) { s.Ideas = i } }
func withSettings(st Settings) snapOpt    { return func(s *Snapshot) { s.Settings = st } }
func withSpent(v float64) snapOpt         { return func(s *Snapshot) { s.Spent24h = v } }
func withBusy(n int) snapOpt              { return func(s *Snapshot) { s.BusyJobs = n } }

func course(f func(*CourseSnap)) CourseSnap {
	c := CourseSnap{ID: 1, Titles: []string{"Shell basics"}, Status: "approved", Bank: "ready"}
	if f != nil {
		f(&c)
	}
	return c
}

func day(id int, status string, f ...func(*DaySnap)) DaySnap {
	d := DaySnap{ID: id, Day: id, Status: status}
	for _, x := range f {
		x(&d)
	}
	return d
}

func idea(id int, f ...func(*IdeaSnap)) IdeaSnap {
	i := IdeaSnap{ID: id, Title: "Idea " + strconv.Itoa(id), Goal: "g", Level: "beginner", Days: 7, Prereqs: []string{}}
	for _, x := range f {
		x(&i)
	}
	return i
}

func kinds(a []Action) []string {
	out := []string{}
	for _, x := range a {
		out = append(out, x.Kind)
	}
	return out
}

func eq(t *testing.T, got, want any, msg ...string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%v: got %#v, want %#v", msg, got, want)
	}
}

func match(t *testing.T, s, re string) {
	t.Helper()
	if !regexp.MustCompile(re).MatchString(s) {
		t.Fatalf("%q does not match %q", s, re)
	}
}

func published(c *CourseSnap) { c.Published, c.AutoPublished = true, true }

func TestOffUnlessForced(t *testing.T) {
	eq(t, kinds(Decide(snap(withSettings(Defaults)))), []string{"wait"})
	s := snap(withSettings(Defaults))
	s.Force = true
	eq(t, Decide(s)[0].Kind, "suggest")
}

func TestBusyQueueStillPublishes(t *testing.T) {
	a := Decide(snap(withBusy(2), withCourses(course(func(c *CourseSnap) { c.Days = []DaySnap{day(1, "published"), day(2, "generating")} }))))
	eq(t, kinds(a), []string{"publish", "wait"})
	match(t, a[1].Reason, "busy")
}

func TestPublishOnce(t *testing.T) {
	c := course(func(c *CourseSnap) { c.Days = []DaySnap{day(1, "published")} })
	c2 := c
	c2.AutoPublished = true
	eq(t, kinds(Decide(snap(withBusy(1), withCourses(c2)))), []string{"wait"})
	st := on
	st.AutoPublish = false
	eq(t, kinds(Decide(snap(withBusy(1), withSettings(st), withCourses(c)))), []string{"wait"})
	eq(t, kinds(Decide(snap(withBusy(1), withCourses(course(func(c *CourseSnap) { c.Days = []DaySnap{day(1, "needs_review")} }))))), []string{"wait"})
}

func TestDraftPlannedGivesUp(t *testing.T) {
	eq(t, Decide(snap(withCourses(course(func(c *CourseSnap) { c.Status = "draft" }))))[0].Kind, "plan")
	a := Decide(snap(withCourses(course(func(c *CourseSnap) { c.Status = "draft"; c.PlanAttempts = 2 })), withIdeas(idea(1), idea(2), idea(3), idea(4))))
	eq(t, kinds(a), []string{"create"})
}

func TestPlannedApprovedInOrder(t *testing.T) {
	a := Decide(snap(withCourses(course(func(c *CourseSnap) {
		c.Status = "planned"
		c.Days = []DaySnap{day(3, "planned"), day(1, "planned"), day(2, "planned")}
	}))))[0]
	eq(t, a.Kind, "generate")
	eq(t, a.Approve, true)
	eq(t, a.DayIDs, []int{1, 2, 3})
	eq(t, a.RetryDayIDs, []int{})
}

func TestRetryOnceThenSkip(t *testing.T) {
	c := course(func(c *CourseSnap) {
		published(c)
		c.Days = []DaySnap{day(1, "published"), day(2, "needs_review"), day(3, "failed"), day(4, "planned")}
	})
	a := Decide(snap(withCourses(c)))[0]
	eq(t, a.DayIDs, []int{2, 3, 4})
	eq(t, a.RetryDayIDs, []int{2, 3})
	eq(t, a.Approve, false)
	r1 := func(d *DaySnap) { d.AutoRetries = 1 }
	retried := course(func(c *CourseSnap) {
		published(c)
		c.Days = []DaySnap{day(1, "published"), day(2, "needs_review", r1), day(3, "failed", r1)}
	})
	b := Decide(snap(withCourses(retried), withIdeas(idea(1), idea(2), idea(3), idea(4))))
	eq(t, kinds(b), []string{"create"}, "the course is finished, so a new one starts")
}

func TestOldestUnfinishedFirst(t *testing.T) {
	a := Decide(snap(withCourses(
		course(func(c *CourseSnap) { c.ID = 1; c.Days = []DaySnap{day(1, "published")}; c.Published = true }),
		course(func(c *CourseSnap) { c.ID = 2; c.Status = "draft" }),
		course(func(c *CourseSnap) { c.ID = 3; c.Status = "draft" }),
	)))
	eq(t, a[0].Kind, "plan")
	eq(t, a[0].CourseID, 2)
}

func TestBudget(t *testing.T) {
	c := course(func(c *CourseSnap) {
		c.Status = "planned"
		for i := 1; i <= 6; i++ {
			c.Days = append(c.Days, day(i, "planned"))
		}
	})
	s := on
	s.DailyBudgetUsd = 1
	match(t, Decide(snap(withSettings(s), withSpent(0.98), withCourses(c)))[0].Reason, "Budget reached")
	a := Decide(snap(withSettings(s), withSpent(1-CostDay-0.001), withCourses(c)))[0]
	eq(t, len(a.DayIDs), 1)
	b := Decide(snap(withSettings(s), withSpent(0.85), withCourses(c)))[0]
	eq(t, len(b.DayIDs), 3)
	s2 := on
	s2.DailyBudgetUsd = 0.05
	match(t, Decide(snap(withSettings(s2), withSpent(0.09)))[0].Reason, "Budget reached")
	match(t, Decide(snap(withSettings(s), withSpent(0.99), withIdeas(idea(1), idea(2), idea(3))))[0].Reason, "Budget reached")
}

func TestNewCourseBeginnerFirst(t *testing.T) {
	courses := []CourseSnap{course(func(c *CourseSnap) {
		c.ID = 7
		c.Titles = []string{"Shell Basics", "შელის საფუძვლები"}
		c.Published = true
		c.Days = []DaySnap{day(1, "published")}
	})}
	ideas := []IdeaSnap{
		idea(1, func(i *IdeaSnap) {
			i.Level = "advanced"
			i.Title = "Awk deep dive"
			i.Prereqs = []string{"shell basics"}
		}),
		idea(2, func(i *IdeaSnap) {
			i.Level = "intermediate"
			i.Title = "Text tools"
			i.Prereqs = []string{"Shell basics!"}
			i.Days = 30
		}),
		idea(3, func(i *IdeaSnap) {
			i.Level = "beginner"
			i.Title = "Needs missing"
			i.Prereqs = []string{"Nope course"}
		}),
		idea(4, func(i *IdeaSnap) { i.Level = "beginner"; i.Title = "Files"; i.Days = 2 }),
	}
	a := Decide(snap(withCourses(courses...), withIdeas(ideas...)))[0]
	eq(t, a.Kind, "create")
	eq(t, a.IdeaID, 4, "ready + beginner first")
	eq(t, a.Days, Defaults.MinDays)
	b := Decide(snap(withCourses(courses...), withIdeas(ideas[0], ideas[1])))[0]
	eq(t, b.IdeaID, 2)
	eq(t, b.PrereqIDs, []int{7})
	eq(t, b.Days, Defaults.MaxDays)
}

func TestDismissDuplicateIdeas(t *testing.T) {
	courses := course(func(c *CourseSnap) {
		c.Titles = []string{"Shell basics"}
		c.Days = []DaySnap{day(1, "published")}
		published(c)
	})
	a := Decide(snap(withCourses(courses), withIdeas(idea(1, func(i *IdeaSnap) { i.Title = "shell  BASICS" }), idea(2), idea(3), idea(4), idea(5))))
	eq(t, kinds(a), []string{"dismiss_idea", "create"})
	eq(t, a[1].IdeaID, 2)
}

func TestSuggestWhenFewIdeas(t *testing.T) {
	eq(t, kinds(Decide(snap())), []string{"suggest"})
	eq(t, kinds(Decide(snap(withIdeas(idea(1))))), []string{"create", "suggest"})
	eq(t, kinds(Decide(snap(withIdeas(idea(1), idea(2), idea(3), idea(4))))), []string{"create"})
	s := snap()
	s.Suggests24h = MaxSuggestsPerDay
	eq(t, kinds(Decide(s)), []string{"wait"})
}

func TestMaxCourses(t *testing.T) {
	courses := course(func(c *CourseSnap) { c.Days = []DaySnap{day(1, "published")}; published(c) })
	st := on
	st.MaxCourses = 1
	a := Decide(snap(withSettings(st), withCourses(courses), withIdeas(idea(1))))
	eq(t, kinds(a), []string{"wait"})
	match(t, a[0].Reason, "Reached 1 courses")
}

func TestNormalize(t *testing.T) {
	eq(t, NormalizeRaw(nil), Defaults)
	s := NormalizeRaw(map[string]any{"enabled": true, "dailyBudgetUsd": -3.0, "tickMinutes": 0.0, "minDays": 9.0, "maxDays": 4.0, "release": "weird", "primaryLang": "ka"})
	eq(t, s.Enabled, true)
	eq(t, s.DailyBudgetUsd, 0.0)
	eq(t, s.TickMinutes, 1)
	eq(t, s.MaxDays, 9)
	eq(t, s.Release, "all")
	eq(t, s.PrimaryLang, "ka")
	eq(t, Normalize(Defaults), Defaults)
}

func TestPathEmptyCatalogStartsWithBeginner(t *testing.T) {
	a := Decide(snap(withIdeas(
		idea(1, func(i *IdeaSnap) { i.Level = "intermediate"; i.Title = "Awk" }),
		idea(2, func(i *IdeaSnap) { i.Level = "beginner"; i.Title = "Scripting"; i.Prereqs = []string{"Shell basics"} }),
		idea(3, func(i *IdeaSnap) { i.Level = "beginner"; i.Title = "First steps in the shell" }),
	)))[0]
	eq(t, a.Kind, "create")
	eq(t, a.IdeaID, 3)
}

func TestPathNeverBeforePrereqs(t *testing.T) {
	ideas := []IdeaSnap{
		idea(1, func(i *IdeaSnap) { i.Title = "Bash scripting"; i.Prereqs = []string{"Shell basics"} }),
		idea(2, func(i *IdeaSnap) { i.Title = "Awk"; i.Level = "intermediate"; i.Prereqs = []string{"Text tools"} }),
	}
	a := kinds(Decide(snap(withIdeas(ideas...))))
	if slices.Contains(a, "create") {
		t.Fatal("nothing is startable")
	}
	if !slices.Contains(a, "suggest") {
		t.Fatal("asks for startable ideas")
	}
	courses := course(func(c *CourseSnap) {
		c.ID = 5
		c.Titles = []string{"Shell basics"}
		c.Days = []DaySnap{day(1, "published")}
		published(c)
	})
	b := Decide(snap(withCourses(courses), withIdeas(ideas...)))[0]
	eq(t, b.IdeaID, 1)
	eq(t, b.PrereqIDs, []int{5})
}

// Placement test banks: low priority, after the course work of the tick.
func live(f func(*CourseSnap)) CourseSnap {
	return course(func(c *CourseSnap) {
		published(c)
		c.Days = []DaySnap{day(1, "published"), day(2, "published")}
		c.Bank = "none"
		if f != nil {
			f(c)
		}
	})
}

var stocked = []IdeaSnap{idea(1), idea(2), idea(3), idea(4), idea(5)}

func TestPlacementAfterTheRest(t *testing.T) {
	a := Decide(snap(withCourses(live(nil)), withIdeas(stocked...)))
	eq(t, kinds(a), []string{"create", "placement_bank"})
	eq(t, a[1].CourseID, 1)
	eq(t, a[1].Attempt, 1)
	st := on
	st.MaxCourses = 1
	eq(t, kinds(Decide(snap(withCourses(live(nil)), withSettings(st)))), []string{"wait", "placement_bank"}, "still written when no more courses are created")
}

func TestPlacementOnlyFreeQueue(t *testing.T) {
	eq(t, kinds(Decide(snap(withBusy(1), withCourses(live(nil)), withIdeas(stocked...)))), []string{"wait"})
}

func TestPlacementNeedsBank(t *testing.T) {
	eq(t, NeedsBank(live(nil)), true)
	eq(t, NeedsBank(live(func(c *CourseSnap) { c.Published = false })), false)
	eq(t, NeedsBank(live(func(c *CourseSnap) { c.Days = []DaySnap{day(1, "published"), day(2, "planned")} })), false)
	eq(t, NeedsBank(live(func(c *CourseSnap) { c.Bank = "ready" })), false)
	eq(t, NeedsBank(live(func(c *CourseSnap) { c.Bank = "writing" })), false)
	eq(t, NeedsBank(live(func(c *CourseSnap) { c.Bank = "failed"; c.BankAttempts = 1 })), true)
	eq(t, NeedsBank(live(func(c *CourseSnap) { c.Bank = "failed"; c.BankAttempts = MaxBankAttempts })), false)
	// An unfinished course is continued first; its bank waits.
	a := Decide(snap(withCourses(live(func(c *CourseSnap) { c.ID = 1 }), course(func(c *CourseSnap) { c.ID = 2; c.Status = "draft" }))))
	eq(t, kinds(a), []string{"plan"})
}

func TestPlacementOnePerTick(t *testing.T) {
	a := Decide(snap(withCourses(live(func(c *CourseSnap) { c.ID = 1 }), live(func(c *CourseSnap) { c.ID = 2 })), withIdeas(stocked...)))
	var ids []int
	for _, x := range a {
		if x.Kind == "placement_bank" {
			ids = append(ids, x.CourseID)
		}
	}
	eq(t, ids, []int{1})
}

func TestPlacementBudget(t *testing.T) {
	s := on
	s.DailyBudgetUsd = 1
	one := s
	one.MaxCourses = 1
	// The new course takes the budget first; the bank waits for a later tick.
	eq(t, kinds(Decide(snap(withSettings(s), withSpent(1-CostBank), withCourses(live(nil)), withIdeas(stocked...)))), []string{"create"})
	// Enough for the bank alone.
	eq(t, kinds(Decide(snap(withSettings(one), withSpent(1-CostBank), withCourses(live(nil))))), []string{"wait", "placement_bank"})
	// Not enough: waits on the budget.
	eq(t, kinds(Decide(snap(withSettings(one), withSpent(1-CostBank+0.01), withCourses(live(nil))))), []string{"wait"})
	// The create and suggest of the same tick come first.
	eq(t, kinds(Decide(snap(withSettings(s), withSpent(1-CostPlan-CostSuggest-0.01), withCourses(live(nil)), withIdeas(idea(1))))), []string{"create", "suggest"})
}

func stale(d *DaySnap) { d.Stale = true }

func TestRecheckFirstNoBudget(t *testing.T) {
	c := course(func(c *CourseSnap) {
		published(c)
		c.Days = []DaySnap{day(1, "published", stale), day(2, "published", stale), day(3, "planned")}
	})
	a := Decide(snap(withSpent(5), withCourses(c)))
	eq(t, kinds(a), []string{"recheck"})
	eq(t, a[0].Days, 2)
}

func TestRecheckNotBusyAndStopsAfterFails(t *testing.T) {
	c := course(func(c *CourseSnap) { published(c); c.Days = []DaySnap{day(1, "published", stale)} })
	eq(t, kinds(Decide(snap(withBusy(1), withCourses(c)))), []string{"wait"})
	s := snap(withCourses(c), withIdeas(idea(1), idea(2), idea(3), idea(4)))
	s.RecheckFails24h = MaxRecheckFailsDay
	if slices.Contains(kinds(Decide(s)), "recheck") {
		t.Fatal("recheck after too many fails")
	}
	// Stale but not published (a draft day): not re-checked.
	d := course(func(c *CourseSnap) {
		c.Days = []DaySnap{day(1, "needs_review", stale, func(d *DaySnap) { d.AutoRetries = 1 })}
	})
	if slices.Contains(kinds(Decide(snap(withCourses(d)))), "recheck") {
		t.Fatal("recheck of a day that is not published")
	}
}

func TestRecheckFlaggedRetriedOnce(t *testing.T) {
	flagged := day(2, "published", func(d *DaySnap) { d.Flagged = true })
	c := course(func(c *CourseSnap) {
		published(c)
		c.Days = []DaySnap{day(1, "published"), flagged, day(3, "published")}
	})
	a := Decide(snap(withCourses(c)))[0]
	eq(t, a.Kind, "generate")
	eq(t, a.DayIDs, []int{2})
	eq(t, a.RetryDayIDs, []int{2})
	// After its one retry, the autopilot leaves it to the admin.
	f2 := flagged
	f2.AutoRetries = 1
	done := c
	done.Days = []DaySnap{day(1, "published"), f2}
	eq(t, len(PendingDays(done)), 0)
	if slices.Contains(kinds(Decide(snap(withCourses(done), withIdeas(idea(1), idea(2), idea(3), idea(4))))), "generate") {
		t.Fatal("generate after the one retry")
	}
}

func TestRecheckUnflaggedNeverRewritten(t *testing.T) {
	c := course(func(c *CourseSnap) { published(c); c.Days = []DaySnap{day(1, "published"), day(2, "published")} })
	eq(t, len(PendingDays(c)), 0)
}
