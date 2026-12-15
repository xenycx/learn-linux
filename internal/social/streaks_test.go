package social

import (
	"testing"
	"time"
)

func d(s string) Date {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return t
}

func run(days ...string) (Streak, []Outcome) {
	var s Streak
	var outs []Outcome
	week := map[Date]int{}
	for _, x := range days {
		t := d(x)
		if s.LastDay == nil || !s.LastDay.Equal(t) {
			week[WeekStart(t)]++
		}
		var o Outcome
		s, o = Apply(s, t, 1, week[WeekStart(t)], t)
		outs = append(outs, o)
	}
	return s, outs
}

func TestStreakBasics(t *testing.T) {
	s, outs := run("2026-12-01", "2026-12-01", "2026-12-02", "2026-12-03")
	if s.Current != 3 || s.Longest != 3 {
		t.Fatalf("want 3, got %+v", s)
	}
	if !outs[0].Kept || outs[1].Kept || !outs[2].Kept {
		t.Fatalf("kept flags wrong: %+v", outs)
	}
	if outs[3].Milestone != 3 {
		t.Fatalf("want milestone 3, got %d", outs[3].Milestone)
	}
	// A gap without freezes starts over.
	s, _ = Apply(s, d("2026-12-06"), 1, 1, d("2026-12-06"))
	if s.Current != 1 || s.Longest != 3 {
		t.Fatalf("want reset, got %+v", s)
	}
}

func TestStreakFreezes(t *testing.T) {
	var days []string
	for i := 1; i <= 7; i++ {
		days = append(days, d("2026-11-01").AddDate(0, 0, i-1).Format("2006-01-02"))
	}
	s, outs := run(days...)
	if s.Freezes != 1 || outs[6].Milestone != 7 {
		t.Fatalf("7 days earn a freeze: %+v %+v", s, outs[6])
	}
	// Miss one day (Nov 8), come back Nov 9: the freeze bridges it.
	s, o := Apply(s, d("2026-11-09"), 1, 1, d("2026-11-09"))
	if s.Current != 8 || o.Froze != 1 || s.Freezes != 0 || s.FreezesUsed != 1 {
		t.Fatalf("freeze not used: %+v %+v", s, o)
	}
	// Miss two days with no freezes: reset and a repair opens.
	s, o = Apply(s, d("2026-11-12"), 1, 1, d("2026-11-12"))
	if s.Current != 1 || !o.Broke || s.BrokenLen != 8 {
		t.Fatalf("want break: %+v %+v", s, o)
	}
	v := Show(s, d("2026-11-12"), d("2026-11-12"))
	if !v.RepairOpen || v.RepairLen != 8 {
		t.Fatalf("repair should be open: %+v", v)
	}
	// Second exercise that day repairs it.
	s, o = Apply(s, d("2026-11-12"), 2, 1, d("2026-11-12"))
	if !o.Repaired || s.Current != 9 || s.BrokenLen != 0 {
		t.Fatalf("want repair: %+v %+v", s, o)
	}
	// No second repair within 30 days.
	s.BrokenLen, s.BrokenDay = 10, ptr(d("2026-11-20"))
	if CanRepair(s, d("2026-11-20"), d("2026-11-20")) {
		t.Fatal("repair twice in 30 days")
	}
}

func TestStreakShow(t *testing.T) {
	s, _ := run("2026-12-01", "2026-12-02")
	if v := Show(s, d("2026-12-03"), d("2026-12-03")); v.Current != 2 || v.DoneToday {
		t.Fatalf("yesterday keeps it alive: %+v", v)
	}
	if v := Show(s, d("2026-12-02"), d("2026-12-02")); !v.DoneToday {
		t.Fatalf("done today: %+v", v)
	}
	if v := Show(s, d("2026-12-05"), d("2026-12-05")); v.Current != 0 {
		t.Fatalf("broken streak shows 0: %+v", v)
	}
}

func TestDayOfTimeZones(t *testing.T) {
	tb, _ := time.LoadLocation("Asia/Tbilisi") // UTC+4
	ny, _ := time.LoadLocation("America/New_York")
	at := time.Date(2026, 12, 5, 22, 30, 0, 0, time.UTC)
	if got := DayOf(at, tb); !got.Equal(d("2026-12-06")) {
		t.Fatalf("Tbilisi: %v", got)
	}
	if got := DayOf(at, ny); !got.Equal(d("2026-12-05")) {
		t.Fatalf("New York: %v", got)
	}
	// DST: the US spring-forward day is still one day.
	a := DayOf(time.Date(2027, 3, 14, 3, 0, 0, 0, time.UTC), ny)
	b := DayOf(time.Date(2027, 3, 15, 3, 0, 0, 0, time.UTC), ny)
	if DaysBetween(a, b) != 1 {
		t.Fatalf("DST day math: %v %v", a, b)
	}
}

func TestWeeklyGoal(t *testing.T) {
	var s Streak
	s.WeeklyTarget = 2
	// Week 1: Mon and Wed.
	s, _ = Apply(s, d("2026-11-30"), 1, 1, d("2026-11-30"))
	s, o := Apply(s, d("2026-12-02"), 1, 2, d("2026-12-02"))
	if !o.WeekMet || s.WeekCurrent != 1 {
		t.Fatalf("week 1: %+v %+v", s, o)
	}
	// Week 2: Tue and Thu.
	s, _ = Apply(s, d("2026-12-08"), 1, 1, d("2026-12-08"))
	s, o = Apply(s, d("2026-12-10"), 1, 2, d("2026-12-10"))
	if !o.WeekMet || s.WeekCurrent != 2 {
		t.Fatalf("week 2: %+v %+v", s, o)
	}
	// Skip a week.
	s, _ = Apply(s, d("2026-12-21"), 1, 1, d("2026-12-21"))
	s, _ = Apply(s, d("2026-12-22"), 1, 2, d("2026-12-22"))
	if s.WeekCurrent != 1 || s.WeekLongest != 2 {
		t.Fatalf("week reset: %+v", s)
	}
}

func TestRebuild(t *testing.T) {
	s := Rebuild([]Date{d("2026-12-01"), d("2026-12-02"), d("2026-12-04"), d("2026-12-05")}, Streak{})
	if s.Current != 2 || s.Longest != 2 {
		t.Fatalf("rebuild: %+v", s)
	}
}

func TestMilestones(t *testing.T) {
	for _, n := range []int{3, 7, 14, 30, 50, 100, 200, 365, 730} {
		if !IsMilestone(n) {
			t.Fatalf("%d is a milestone", n)
		}
	}
	for _, n := range []int{1, 2, 8, 366, 400} {
		if IsMilestone(n) {
			t.Fatalf("%d is not a milestone", n)
		}
	}
}

func ptr[T any](v T) *T { return &v }

func TestSettleSpendsFreezesForPastDays(t *testing.T) {
	d := func(day int) Date { return time.Date(2026, 12, day, 0, 0, 0, 0, time.UTC) }
	last := d(13)
	s := Streak{Current: 4, Longest: 4, LastDay: &last, Freezes: 3}
	// Today is the 15th: the 14th was missed and is over.
	ns, n := Settle(s, d(15))
	if n != 1 || ns.Freezes != 2 || ns.FreezesUsed != 1 || !ns.LastDay.Equal(d(14)) || ns.Current != 4 {
		t.Fatalf("settle: n=%d %+v", n, ns)
	}
	// Settling again changes nothing.
	if _, n := Settle(ns, d(15)); n != 0 {
		t.Fatalf("second settle spent %d", n)
	}
	// The next active day grows the streak by one, no more freezes spent.
	ns, o := Apply(ns, d(15), 1, 1, time.Now())
	if ns.Current != 5 || ns.Freezes != 2 || o.Froze != 0 {
		t.Fatalf("apply after settle: %+v %+v", ns, o)
	}
	// Show counts due freezes before they are written.
	v := Show(s, d(15), time.Now())
	if v.Current != 4 || v.Freezes != 2 {
		t.Fatalf("show: %+v", v)
	}
	// Too many missed days: the streak is lost and the freezes stay.
	ns, n = Settle(s, d(19))
	if n != 0 || ns.Freezes != 3 {
		t.Fatalf("lost streak spent freezes: %d %+v", n, ns)
	}
}
