package social

import (
	"testing"
	"time"
)

func TestCoinsFor(t *testing.T) {
	cases := []struct {
		kind string
		data map[string]any
		want int
	}{
		{ExercisePassed, map[string]any{"tries": 1}, 4},
		{ExercisePassed, map[string]any{"tries": 3.0, "challenge": true}, 7},
		{ExercisePassed, map[string]any{"review": true}, 2},
		{QuizDone, map[string]any{"first": true, "score": 4.0}, 6},
		{QuizDone, map[string]any{"score": 4}, 0},
		{StreakMilestone, map[string]any{"length": 365}, 50},
		{ExerciseFailed, nil, 0},
	}
	for _, c := range cases {
		if got := CoinsFor(c.kind, c.data); got != c.want {
			t.Errorf("%s %v: %d, want %d", c.kind, c.data, got, c.want)
		}
	}
}

func TestOffer(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	today := DayOf(now, time.UTC)
	d := func(n int) *Date { x := today.AddDate(0, 0, -n); return &x }
	// Last active 4 days ago, 1 freeze: 3 missed days, rescue fills 2.
	o := OfferOf(Streak{Current: 9, LastDay: d(4), Freezes: 1}, today, now)
	if o.RescueDays != 2 || o.RescuePrice() != 2*PriceRescueDay || o.RescueLen != 9 {
		t.Fatalf("rescue: %+v", o)
	}
	// After the rescue the streak shows as alive.
	if v := Show(Streak{Current: 9, LastDay: d(4), Freezes: 3}, today, now); v.Current != 9 {
		t.Fatalf("rescued streak shows %d", v.Current)
	}
	// Yesterday: nothing to rescue.
	if o := OfferOf(Streak{Current: 9, LastDay: d(1)}, today, now); o.RescueDays != 0 {
		t.Fatalf("no rescue needed: %+v", o)
	}
	// Too long ago.
	if o := OfferOf(Streak{Current: 9, LastDay: d(RescueMaxDays + 3)}, today, now); o.RescueDays != 0 {
		t.Fatalf("too late: %+v", o)
	}
	// Broken today: repair open.
	if o := OfferOf(Streak{Current: 1, LastDay: d(0), BrokenLen: 12, BrokenDay: d(0)}, today, now); !o.RepairOpen || o.RepairLen != 12 {
		t.Fatalf("repair: %+v", o)
	}
}
