package social

import (
	"context"
	"time"

	"github.com/xenycx/learn-linux/internal/db"
)

// Row is one activity row.
type Row struct {
	ID       int64
	UserID   string
	Kind     string
	At       time.Time
	Day      Date
	CourseID int
	DayID    int
	Ref      string
	Data     map[string]any
	Public   bool
	Kudos    int
	Mine     bool // the viewer sent kudos
}

// ShownKinds are the kinds worth showing in a timeline.
var ShownKinds = []string{ExercisePassed, QuizDone, DayDone, CourseDone, CourseTestedOut, PlacementDone, BadgeEarned, CertIssued, CrewMet, ReviewDone, StreakMilestone, StreakRepaired, Joined}

// BigKinds are the kinds in other people's feeds (exercise passes are summed per day).
var BigKinds = []string{DayDone, CourseDone, BadgeEarned, CertIssued, StreakMilestone, ExercisePassed, CourseTestedOut}

// Query selects rows for timelines and feeds.
type Query struct {
	Users      []string
	Kinds      []string
	PublicOnly bool
	Before     int64 // keyset: id below this
	Limit      int
	Viewer     string // for the Mine flag
	Since      time.Time
}

// Rows loads activity rows, newest first.
func Rows(ctx context.Context, q db.Q, f Query) ([]Row, error) {
	if f.Limit <= 0 || f.Limit > 500 {
		f.Limit = 200
	}
	if f.Before <= 0 {
		f.Before = 1 << 62
	}
	rows, err := q.Query(ctx, `select a.id, a.user_id, a.kind, a.at, a.day_local, coalesce(a.course_id, 0), coalesce(a.day_id, 0), coalesce(a.ref, ''), a.data, a.public, a.kudos,
		exists(select 1 from kudos k where k.activity_id = a.id and k.from_user = $6)
		from activity a where a.user_id = any($1) and a.kind = any($2) and a.id < $3 and (not $4 or a.public) and a.at >= $7
		order by a.id desc limit $5`, f.Users, f.Kinds, f.Before, f.PublicOnly, f.Limit, f.Viewer, f.Since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Row
	for rows.Next() {
		var r Row
		if err := rows.Scan(&r.ID, &r.UserID, &r.Kind, &r.At, &r.Day, &r.CourseID, &r.DayID, &r.Ref, &r.Data, &r.Public, &r.Kudos, &r.Mine); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// HeatDay is one day of the heatmap.
type HeatDay struct {
	Day                          Date
	Exercises, DaysDone, Quizzes int
	Points                       int
}

// HeatDays reads the rollup since a date.
func HeatDays(ctx context.Context, q db.Q, userID string, since Date) (map[Date]HeatDay, error) {
	rows, err := q.Query(ctx, `select day_local, exercises, days_done, quizzes, points from activity_days where user_id = $1 and day_local >= $2`, userID, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[Date]HeatDay{}
	for rows.Next() {
		var h HeatDay
		if err := rows.Scan(&h.Day, &h.Exercises, &h.DaysDone, &h.Quizzes, &h.Points); err != nil {
			return nil, err
		}
		out[h.Day] = h
	}
	return out, rows.Err()
}

// Level is the heatmap colour step for points (0..4).
func HeatLevel(points int) int {
	switch {
	case points <= 0:
		return 0
	case points < 20:
		return 1
	case points < 50:
		return 2
	case points < 100:
		return 3
	}
	return 4
}
