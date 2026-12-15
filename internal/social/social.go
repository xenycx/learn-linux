// Package social is the learner's side beyond lessons: one activity log,
// streaks, badges, certificates, privacy, follows and notifications. Every
// write goes through Record, inside the same transaction as the thing that
// happened. See docs/plan-profiles-social.md.
package social

import (
	"context"
	"encoding/json"
	"sync"
	"time"
	_ "time/tzdata" // the alpine image has no zoneinfo

	"github.com/jackc/pgx/v5"
	"github.com/xenycx/learn-linux/internal/db"
)

// Event kinds.
const (
	ExercisePassed  = "exercise_passed"
	ExerciseFailed  = "exercise_failed"
	QuizDone        = "quiz_done"
	DayDone         = "day_done"
	CourseDone      = "course_done"
	CourseTestedOut = "course_tested_out"
	PlacementDone   = "placement_done"
	BadgeEarned     = "badge_earned"
	CertIssued      = "cert_issued"
	CrewMet         = "crew_met"
	ReviewDone      = "review_done"
	StreakMilestone = "streak_milestone"
	StreakFrozen    = "streak_frozen"
	StreakRepaired  = "streak_repaired"
	Followed        = "followed"
	KudosGiven      = "kudos_given"
	Joined          = "joined"
)

// Active kinds count for streaks: real work in the lab or a quiz.
func Active(kind string) bool { return kind == ExercisePassed || kind == QuizDone || kind == DayDone }

// Event is one thing a learner did.
type Event struct {
	Kind     string
	At       time.Time // zero means now
	CourseID int
	DayID    int
	Ref      string
	Data     map[string]any
	Merged   bool // replayed guest progress: counts for badges, not for streaks
	Quiet    bool // backfill: no streak, no badge check, no toast
}

// Result is what the page can celebrate.
type Result struct {
	EventID   int64   `json:"-"`
	Points    int     `json:"points"`
	Kept      bool    `json:"kept"`
	Milestone int     `json:"milestone,omitempty"`
	Froze     int     `json:"froze,omitempty"`
	Repaired  bool    `json:"repaired,omitempty"`
	Streak    *View   `json:"streak,omitempty"`
	Awards    []Award `json:"awards,omitempty"`
	Cert      string  `json:"cert,omitempty"`  // a new certificate id
	Coins     int     `json:"coins,omitempty"` // coins earned by this event
}

// Merge adds what another Record call returned.
func (r *Result) Merge(o *Result) {
	if o == nil {
		return
	}
	r.Points += o.Points
	r.Kept = r.Kept || o.Kept
	r.Milestone = max(r.Milestone, o.Milestone)
	r.Froze += o.Froze
	r.Repaired = r.Repaired || o.Repaired
	if o.Streak != nil {
		r.Streak = o.Streak
	}
	r.Awards = append(r.Awards, o.Awards...)
	if o.Cert != "" {
		r.Cert = o.Cert
	}
	r.Coins += o.Coins
}

// Points: only for the heatmap colour and the weekly boards.
func Points(ev Event) int {
	num := func(k string) int {
		switch v := ev.Data[k].(type) {
		case int:
			return v
		case float64:
			return int(v)
		}
		return 0
	}
	yes := func(k string) bool { b, _ := ev.Data[k].(bool); return b }
	switch ev.Kind {
	case ExercisePassed:
		if yes("review") {
			return 6
		}
		p := 10
		if num("tries") == 1 {
			p += 5
		}
		if num("hints") == 0 {
			p += 3
		}
		if yes("challenge") {
			p += 10
		}
		return p
	case QuizDone:
		if !yes("first") {
			return 0
		}
		return 5 + 2*num("score")
	case DayDone:
		return 20
	case CourseDone:
		return 100
	}
	return 0
}

var (
	locMu    sync.Mutex
	locCache = map[string]*time.Location{}
)

// Loc is a time zone by name, Asia/Tbilisi when unknown.
func Loc(name string) *time.Location {
	locMu.Lock()
	defer locMu.Unlock()
	if l, ok := locCache[name]; ok {
		return l
	}
	l, err := time.LoadLocation(name)
	if err != nil || name == "" {
		l, _ = time.LoadLocation("Asia/Tbilisi")
	}
	locCache[name] = l
	return l
}

// ValidTZ says whether name is a time zone we can use.
func ValidTZ(name string) bool {
	if name == "" || len(name) > 64 || name == "Local" {
		return false
	}
	_, err := time.LoadLocation(name)
	return err == nil
}

// Record writes an event, the daily rollup, the streak and new badges, all
// in q (a transaction).
func Record(ctx context.Context, q db.Q, userID string, ev Event) (*Result, error) {
	return record(ctx, q, userID, ev, true)
}

// RecordQuiet is Record without the badge check (the caller checks once
// after a batch).
func RecordQuiet(ctx context.Context, q db.Q, userID string, ev Event) (*Result, error) {
	return record(ctx, q, userID, ev, false)
}

func record(ctx context.Context, q db.Q, userID string, ev Event, badges bool) (*Result, error) {
	if ev.At.IsZero() {
		ev.At = time.Now()
	}
	if ev.Data == nil {
		ev.Data = map[string]any{}
	}
	if ev.Merged {
		ev.Data["merged"] = true
	}
	var tz string
	var banned bool
	if err := q.QueryRow(ctx, `select tz, social_banned from users where id = $1`, userID).Scan(&tz, &banned); err != nil {
		return nil, err
	}
	loc := Loc(tz)
	today := DayOf(ev.At, loc)
	set := LoadSettings(ctx, q, userID)
	res := &Result{Points: Points(ev)}
	id, coins, err := insertActivity(ctx, q, userID, ev, today, PublicFlag(set, banned))
	if err != nil {
		return nil, err
	}
	res.EventID, res.Coins = id, coins
	if err := rollup(ctx, q, userID, ev, today, res.Points); err != nil {
		return nil, err
	}
	if Active(ev.Kind) && !ev.Merged && !ev.Quiet {
		if err := bumpStreak(ctx, q, userID, ev, today, res, set, banned); err != nil {
			return nil, err
		}
	}
	if badges && !ev.Quiet && ev.Kind != ExerciseFailed {
		aw, err := Evaluate(ctx, q, userID, ev, id, false)
		if err != nil {
			return nil, err
		}
		res.Awards = append(res.Awards, aw...)
		res.Coins += CoinsBadge * len(aw)
	}
	return res, nil
}

// insertActivity logs an event and pays its coins (see coins.go).
func insertActivity(ctx context.Context, q db.Q, userID string, ev Event, day Date, public bool) (int64, int, error) {
	data, _ := json.Marshal(ev.Data)
	var id int64
	err := q.QueryRow(ctx, `insert into activity (user_id, kind, at, day_local, course_id, day_id, ref, data, public)
		values ($1, $2, $3, $4, nullif($5, 0), nullif($6, 0), nullif($7, ''), $8, $9) returning id`,
		userID, ev.Kind, ev.At, day, ev.CourseID, ev.DayID, ev.Ref, data, public).Scan(&id)
	if err != nil {
		return 0, 0, err
	}
	coins, err := earn(ctx, q, userID, id, ev.Kind, ev.Data)
	return id, coins, err
}

func rollup(ctx context.Context, q db.Q, userID string, ev Event, day Date, points int) error {
	var ex, dd, qz int
	switch ev.Kind {
	case ExercisePassed:
		ex = 1
	case DayDone:
		dd = 1
	case QuizDone:
		qz = 1
	default:
		if points == 0 {
			return nil
		}
	}
	_, err := q.Exec(ctx, `insert into activity_days (user_id, day_local, exercises, days_done, quizzes, points) values ($1, $2, $3, $4, $5, $6)
		on conflict (user_id, day_local) do update set exercises = activity_days.exercises + $3, days_done = activity_days.days_done + $4,
		quizzes = activity_days.quizzes + $5, points = activity_days.points + $6`, userID, day, ex, dd, qz, points)
	return err
}

const streakCols = `current, longest, last_day, freezes, freezes_used, goal_kind, weekly_target, week_current, week_longest, last_week, broken_len, broken_day, repaired_at`

func scanStreak(r pgx.Row) (Streak, error) {
	var s Streak
	err := r.Scan(&s.Current, &s.Longest, &s.LastDay, &s.Freezes, &s.FreezesUsed, &s.GoalKind, &s.WeeklyTarget, &s.WeekCurrent, &s.WeekLongest, &s.LastWeek, &s.BrokenLen, &s.BrokenDay, &s.RepairedAt)
	return s, err
}

// LoadStreak reads the streak row (zero values when none).
func LoadStreak(ctx context.Context, q db.Q, userID string) Streak {
	s, err := scanStreak(q.QueryRow(ctx, `select `+streakCols+` from streaks where user_id = $1`, userID))
	if err != nil {
		return Streak{GoalKind: "daily", WeeklyTarget: 3}
	}
	return s
}

func saveStreak(ctx context.Context, q db.Q, userID string, s Streak) error {
	_, err := q.Exec(ctx, `insert into streaks (user_id, current, longest, last_day, freezes, freezes_used, goal_kind, weekly_target, week_current, week_longest, last_week, broken_len, broken_day, repaired_at, updated_at)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, now())
		on conflict (user_id) do update set current = $2, longest = $3, last_day = $4, freezes = $5, freezes_used = $6, goal_kind = $7,
		weekly_target = $8, week_current = $9, week_longest = $10, last_week = $11, broken_len = $12, broken_day = $13, repaired_at = $14, updated_at = now()`,
		userID, s.Current, s.Longest, s.LastDay, s.Freezes, s.FreezesUsed, s.GoalKind, s.WeeklyTarget, s.WeekCurrent, s.WeekLongest, s.LastWeek, s.BrokenLen, s.BrokenDay, s.RepairedAt)
	return err
}

func bumpStreak(ctx context.Context, q db.Q, userID string, ev Event, today Date, res *Result, set Settings, banned bool) error {
	// Lock the row so two tabs can't race.
	if _, err := q.Exec(ctx, `insert into streaks (user_id) values ($1) on conflict do nothing`, userID); err != nil {
		return err
	}
	s, err := scanStreak(q.QueryRow(ctx, `select `+streakCols+` from streaks where user_id = $1 for update`, userID))
	if err != nil {
		return err
	}
	var exToday, activeWeek int
	_ = q.QueryRow(ctx, `select coalesce((select exercises from activity_days where user_id = $1 and day_local = $2), 0),
		(select count(*)::int from activity_days where user_id = $1 and day_local between $3 and $2 and exercises + days_done + quizzes > 0)`,
		userID, today, WeekStart(today)).Scan(&exToday, &activeWeek)
	ns, o := Apply(s, today, exToday, activeWeek, ev.At)
	if err := saveStreak(ctx, q, userID, ns); err != nil {
		return err
	}
	res.Kept, res.Milestone, res.Froze, res.Repaired = o.Kept, o.Milestone, o.Froze, o.Repaired
	v := Show(ns, today, ev.At)
	res.Streak = &v
	pub := PublicFlag(set, banned)
	if o.Froze > 0 {
		if _, _, err := insertActivity(ctx, q, userID, Event{Kind: StreakFrozen, At: ev.At, Data: map[string]any{"days": o.Froze}}, today, false); err != nil {
			return err
		}
	}
	if o.Repaired {
		if _, _, err := insertActivity(ctx, q, userID, Event{Kind: StreakRepaired, At: ev.At, Data: map[string]any{"length": ns.Current}}, today, false); err != nil {
			return err
		}
	}
	if o.Milestone > 0 {
		_, c, err := insertActivity(ctx, q, userID, Event{Kind: StreakMilestone, At: ev.At, Ref: itoa(o.Milestone), Data: map[string]any{"length": o.Milestone}}, today, pub)
		if err != nil {
			return err
		}
		res.Coins += c
	}
	return nil
}

// Pool can start a transaction (a *pgxpool.Pool).
type Pool interface {
	db.Q
	Begin(ctx context.Context) (pgx.Tx, error)
}

// SettleStreak spends freezes on missed days that are over (see Settle),
// logs them and tells the learner. One read when nothing is due.
func SettleStreak(ctx context.Context, p Pool, userID, tz string) error {
	now := time.Now()
	today := DayOf(now, Loc(tz))
	if _, n := Settle(LoadStreak(ctx, p, userID), today); n == 0 {
		return nil
	}
	return pgx.BeginFunc(ctx, p, func(tx pgx.Tx) error {
		s, err := scanStreak(tx.QueryRow(ctx, `select `+streakCols+` from streaks where user_id = $1 for update`, userID))
		if err != nil {
			return err
		}
		ns, n := Settle(s, today)
		if n == 0 {
			return nil
		}
		if err := saveStreak(ctx, tx, userID, ns); err != nil {
			return err
		}
		last := ns.LastDay.Format("2006-01-02")
		if _, _, err := insertActivity(ctx, tx, userID, Event{Kind: StreakFrozen, At: now, Data: map[string]any{"days": n, "last": last}}, today, false); err != nil {
			return err
		}
		return Notify(ctx, tx, userID, NStreakFrozen, map[string]any{"days": n, "streak": ns.Current, "left": ns.Freezes, "day": last})
	})
}

// FrozenDays are the days a freeze covered since a date. An event's days
// end at data.last, or the day before it for older events (spent on the
// next active day).
func FrozenDays(ctx context.Context, q db.Q, userID string, since Date) map[Date]bool {
	out := map[Date]bool{}
	rows, err := q.Query(ctx, `select day_local, coalesce((data->>'days')::int, 0), coalesce(data->>'last', '') from activity
		where user_id = $1 and kind = 'streak_frozen' and day_local >= $2`, userID, since)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var day Date
		var n int
		var last string
		if rows.Scan(&day, &n, &last) != nil {
			continue
		}
		end := day.AddDate(0, 0, -1)
		if t, err := time.Parse("2006-01-02", last); err == nil {
			end = t
		}
		for i := 0; i < n && i < 30; i++ {
			out[end.AddDate(0, 0, -i)] = true
		}
	}
	return out
}

// TodayOf is the learner's local date now.
func TodayOf(tz string) Date { return DayOf(time.Now(), Loc(tz)) }

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}
