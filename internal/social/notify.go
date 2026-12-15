package social

import (
	"context"
	"encoding/json"
	"time"

	"github.com/xenycx/learn-linux/internal/db"
)

// Notification kinds (in-site only; no email or push).
const (
	NFollower      = "follower"
	NKudos         = "kudos"
	NBadge         = "badge"
	NCert          = "cert"
	NCertPending   = "cert_pending"
	NStreakRisk    = "streak_risk"
	NStreakFrozen  = "streak_frozen"
	NReview        = "review_ready"
	NBackfillBadge = "backfill_badges"
)

// MutableKinds are the kinds a learner can turn off in settings.
var MutableKinds = []string{NFollower, NKudos, NBadge, NCert, NStreakRisk, NReview}

// Notify adds a notification unless the learner muted that kind.
func Notify(ctx context.Context, q db.Q, userID, kind string, data map[string]any) error {
	if LoadSettings(ctx, q, userID).Mute[kind] {
		return nil
	}
	b, _ := json.Marshal(data)
	_, err := q.Exec(ctx, `insert into notifications (user_id, kind, data) values ($1, $2, $3)`, userID, kind, b)
	return err
}

// Note is one notification.
type Note struct {
	ID     int64
	Kind   string
	Data   map[string]any
	Read   bool
	At     time.Time
	Who    *Person // the other learner, when there is one
	Badge  *Badge
	Tier   int
	Detail string
}

// Notes lists the newest notifications.
func Notes(ctx context.Context, q db.Q, userID string, limit int) ([]Note, error) {
	rows, err := q.Query(ctx, `select id, kind, data, read_at is not null, created_at from notifications where user_id = $1 order by id desc limit $2`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Note
	for rows.Next() {
		var n Note
		if err := rows.Scan(&n.ID, &n.Kind, &n.Data, &n.Read, &n.At); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// MarkRead marks all (or one) as read.
func MarkRead(ctx context.Context, q db.Q, userID string, id int64) error {
	if id > 0 {
		_, err := q.Exec(ctx, `update notifications set read_at = now() where user_id = $1 and id = $2 and read_at is null`, userID, id)
		return err
	}
	_, err := q.Exec(ctx, `update notifications set read_at = now() where user_id = $1 and read_at is null`, userID)
	return err
}

// Unread counts unread notifications.
func Unread(ctx context.Context, q db.Q, userID string) int {
	var n int
	_ = q.QueryRow(ctx, `select count(*)::int from notifications where user_id = $1 and read_at is null`, userID).Scan(&n)
	return n
}

// Cleanup drops notifications older than 90 days.
func Cleanup(ctx context.Context, q db.Q) {
	_, _ = q.Exec(ctx, `delete from notifications where created_at < now() - interval '90 days'`)
}
