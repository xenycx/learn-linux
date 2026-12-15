package social

import "time"

// Date is a calendar day in the learner's own time zone, stored as
// midnight UTC so day math never meets a DST jump.
type Date = time.Time

// DayOf is the learner's local date of t.
func DayOf(t time.Time, loc *time.Location) Date {
	y, m, d := t.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// DaysBetween is b minus a in whole days.
func DaysBetween(a, b Date) int { return int(b.Sub(a).Hours() / 24) }

// WeekStart is the Monday of d's week.
func WeekStart(d Date) Date {
	wd := (int(d.Weekday()) + 6) % 7 // Monday = 0
	return d.AddDate(0, 0, -wd)
}

const (
	MaxFreezes   = 2
	RepairNeed   = 2  // exercises on the comeback day
	RepairMinLen = 7  // only streaks this long can be repaired
	RepairEvery  = 30 // days between repairs
)

// Streak is one row of the streaks table.
type Streak struct {
	Current, Longest int
	LastDay          *Date
	Freezes          int
	FreezesUsed      int
	GoalKind         string // daily or weekly
	WeeklyTarget     int
	WeekCurrent      int
	WeekLongest      int
	LastWeek         *Date
	BrokenLen        int
	BrokenDay        *Date
	RepairedAt       *time.Time
}

// Outcome says what an active day event did to the streak.
type Outcome struct {
	Kept      bool // the first active event of today: the streak went up
	Froze     int  // freezes used to bridge missed days
	Milestone int  // a milestone length reached today (0 when none)
	Broke     bool // a streak of RepairMinLen+ ended
	Repaired  bool
	WeekMet   bool // the weekly goal was met this event
}

// IsMilestone: 3, 7, 14, 30, 50, 100, 200, 365, then every 365.
func IsMilestone(n int) bool {
	switch n {
	case 3, 7, 14, 30, 50, 100, 200, 365:
		return true
	}
	return n > 365 && n%365 == 0
}

// Apply moves the streak for an active event on today. exercisesToday is
// the number of exercises passed today including this one (for repair);
// activeThisWeek counts active days this week including today.
func Apply(s Streak, today Date, exercisesToday, activeThisWeek int, now time.Time) (Streak, Outcome) {
	var o Outcome
	if s.WeeklyTarget < 1 {
		s.WeeklyTarget = 3
	}
	if s.GoalKind == "" {
		s.GoalKind = "daily"
	}
	switch {
	case s.LastDay != nil && DaysBetween(*s.LastDay, today) <= 0:
		// already counted today (or a clock moved back): nothing
	case s.LastDay != nil && DaysBetween(*s.LastDay, today) == 1:
		s.Current++
		o.Kept = true
	case s.LastDay != nil && s.Current > 0 && DaysBetween(*s.LastDay, today)-1 <= s.Freezes:
		missed := DaysBetween(*s.LastDay, today) - 1
		s.Freezes -= missed
		s.FreezesUsed += missed
		o.Froze = missed
		s.Current++
		o.Kept = true
	default:
		if s.Current >= RepairMinLen {
			s.BrokenLen = s.Current
			d := today
			s.BrokenDay = &d
			o.Broke = true
		}
		s.Current = 1
		o.Kept = true
	}
	if o.Kept {
		d := today
		s.LastDay = &d
		if IsMilestone(s.Current) {
			o.Milestone = s.Current
		}
		if s.Current%7 == 0 && s.Freezes < MaxFreezes {
			s.Freezes++
		}
	}
	// Repair: on the comeback day, a few exercises bring the old streak back.
	if CanRepair(s, today, now) && exercisesToday >= RepairNeed {
		s.Current = s.BrokenLen + s.Current
		s.BrokenLen = 0
		s.BrokenDay = nil
		t := now
		s.RepairedAt = &t
		o.Repaired = true
		if IsMilestone(s.Current) {
			o.Milestone = s.Current
		}
	}
	if s.Current > s.Longest {
		s.Longest = s.Current
	}
	// Weekly goal.
	ws := WeekStart(today)
	if activeThisWeek >= s.WeeklyTarget && (s.LastWeek == nil || s.LastWeek.Before(ws)) {
		if s.LastWeek != nil && DaysBetween(*s.LastWeek, ws) == 7 {
			s.WeekCurrent++
		} else {
			s.WeekCurrent = 1
		}
		s.LastWeek = &ws
		o.WeekMet = true
		if s.WeekCurrent > s.WeekLongest {
			s.WeekLongest = s.WeekCurrent
		}
	}
	return s, o
}

// CanRepair: a long streak broke today and no repair in the last 30 days.
func CanRepair(s Streak, today Date, now time.Time) bool {
	return s.BrokenLen >= RepairMinLen && s.BrokenDay != nil && DaysBetween(*s.BrokenDay, today) == 0 &&
		(s.RepairedAt == nil || now.Sub(*s.RepairedAt) >= RepairEvery*24*time.Hour)
}

// Settle spends freezes on missed days that are over, so the freeze count
// and the calendar show them the next day, not only on the next active
// day. LastDay moves to the last frozen day and the length stays the
// same. When the freezes can't cover the gap the streak is lost and the
// freezes stay (a rescue can still buy the rest).
func Settle(s Streak, today Date) (Streak, int) {
	if s.LastDay == nil || s.Current == 0 {
		return s, 0
	}
	missed := DaysBetween(*s.LastDay, today) - 1
	if missed <= 0 || missed > s.Freezes {
		return s, 0
	}
	s.Freezes -= missed
	s.FreezesUsed += missed
	d := today.AddDate(0, 0, -1)
	s.LastDay = &d
	return s, missed
}

// View is the streak as shown, computed without writing.
type View struct {
	Current, Longest int
	DoneToday        bool
	Freezes          int
	GoalKind         string
	WeeklyTarget     int
	WeekCurrent      int
	WeekLongest      int
	ThisWeek         int // active days this week
	RepairOpen       bool
	RepairLen        int
	Last14           []bool // oldest first, today last
	Froze14          []bool // days a freeze covered, same order
}

// Show is the displayed streak on today: the current one if it is still
// alive (today, yesterday, or a gap the freezes can cover), else 0.
func Show(s Streak, today Date, now time.Time) View {
	v := View{Longest: s.Longest, Freezes: s.Freezes, GoalKind: s.GoalKind, WeeklyTarget: s.WeeklyTarget, WeekLongest: s.WeekLongest}
	if v.GoalKind == "" {
		v.GoalKind = "daily"
	}
	if v.WeeklyTarget < 1 {
		v.WeeklyTarget = 3
	}
	// Freezes due for days already over count as spent.
	s, _ = Settle(s, today)
	v.Freezes = s.Freezes
	if s.LastDay != nil {
		gap := DaysBetween(*s.LastDay, today)
		v.DoneToday = gap == 0
		if gap <= 1 || (s.Current > 0 && gap-1 <= s.Freezes) {
			v.Current = s.Current
		}
	}
	if s.LastWeek != nil && DaysBetween(*s.LastWeek, WeekStart(today)) <= 7 {
		v.WeekCurrent = s.WeekCurrent
	}
	// A streak that broke and was not restarted yet can be repaired the day the learner comes back.
	if s.BrokenLen >= RepairMinLen && s.BrokenDay != nil && DaysBetween(*s.BrokenDay, today) == 0 &&
		(s.RepairedAt == nil || now.Sub(*s.RepairedAt) >= RepairEvery*24*time.Hour) {
		v.RepairOpen, v.RepairLen = true, s.BrokenLen
	}
	return v
}

// Rebuild computes a streak from scratch from a sorted list of active
// days (used after a backfill). Freezes are earned and spent on the way.
func Rebuild(days []Date, keep Streak) Streak {
	s := Streak{GoalKind: keep.GoalKind, WeeklyTarget: keep.WeeklyTarget, RepairedAt: keep.RepairedAt}
	perWeek := map[Date]int{}
	for _, d := range days {
		perWeek[WeekStart(d)]++
		s, _ = Apply(s, d, 0, perWeek[WeekStart(d)], d)
	}
	s.BrokenLen, s.BrokenDay = 0, nil
	return s
}
