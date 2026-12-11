package social

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/xenycx/learn-linux/internal/db"
)

// Coins are earned by real work and spent in the shop. Every change is a
// row in coin_ledger; wallets keeps the running balance. An earn row's ref
// is "a:<activity id>", so the same event never pays twice.

// Coin amounts per event.
const (
	CoinsBadge = 10
	CoinsDay   = 10
)

// CoinsFor is what one activity event pays.
func CoinsFor(kind string, data map[string]any) int {
	num := func(k string) int {
		switch v := data[k].(type) {
		case int:
			return v
		case float64:
			return int(v)
		}
		return 0
	}
	yes := func(k string) bool { b, _ := data[k].(bool); return b }
	switch kind {
	case ExercisePassed:
		if yes("review") {
			return 2
		}
		c := 3
		if num("tries") == 1 {
			c++
		}
		if yes("challenge") {
			c += 4
		}
		return c
	case QuizDone:
		if !yes("first") {
			return 0
		}
		return 2 + num("score")
	case DayDone:
		return CoinsDay
	case CourseDone:
		return 40
	case CourseTestedOut:
		return 15
	case PlacementDone:
		return 5
	case ReviewDone:
		return 10
	case BadgeEarned:
		return CoinsBadge
	case CrewMet:
		return 1
	case StreakMilestone:
		return min(num("length"), 50)
	}
	return 0
}

// earn pays an activity event into the wallet (inside the caller's transaction).
func earn(ctx context.Context, q db.Q, userID string, activityID int64, kind string, data map[string]any) (int, error) {
	c := CoinsFor(kind, data)
	if c <= 0 {
		return 0, nil
	}
	tag, err := q.Exec(ctx, `insert into coin_ledger (user_id, delta, reason, ref) values ($1, $2, $3, $4) on conflict (user_id, ref) do nothing`,
		userID, c, kind, fmt.Sprintf("a:%d", activityID))
	if err != nil || tag.RowsAffected() == 0 {
		return 0, err
	}
	_, err = q.Exec(ctx, `insert into wallets (user_id, balance, earned) values ($1, $2, $2)
		on conflict (user_id) do update set balance = wallets.balance + $2, earned = wallets.earned + $2, updated_at = now()`, userID, c)
	return c, err
}

// Wallet is the learner's coins and what they wear.
type Wallet struct {
	Balance, Earned, Spent int
	Frame, Term            string
	Banner, Backdrop       string
	Cursor                 string
	Flair                  string // a worn name badge, by name ("" for none)
}

// LoadWallet reads a wallet (zero when none).
func LoadWallet(ctx context.Context, q db.Q, userID string) Wallet {
	var w Wallet
	_ = q.QueryRow(ctx, `select balance, earned, spent, frame, term, banner, backdrop, cursor, flair from wallets where user_id = $1`, userID).Scan(&w.Balance, &w.Earned, &w.Spent, &w.Frame, &w.Term, &w.Banner, &w.Backdrop, &w.Cursor, &w.Flair)
	return w
}

// LedgerLine is one coin change.
type LedgerLine struct {
	Delta  int
	Reason string
	At     time.Time
}

// Ledger is the latest coin changes, newest first.
func Ledger(ctx context.Context, q db.Q, userID string, limit int) ([]LedgerLine, error) {
	rows, err := q.Query(ctx, `select delta, reason, at from coin_ledger where user_id = $1 order by at desc, id desc limit $2`, userID, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (LedgerLine, error) {
		var l LedgerLine
		err := r.Scan(&l.Delta, &l.Reason, &l.At)
		return l, err
	})
}

// EarnedToday is the sum of coins earned since local midnight.
func EarnedToday(ctx context.Context, q db.Q, userID, tz string) int {
	loc := Loc(tz)
	y, m, d := time.Now().In(loc).Date()
	var n int
	_ = q.QueryRow(ctx, `select coalesce(sum(delta), 0)::int from coin_ledger where user_id = $1 and delta > 0 and at >= $2`,
		userID, time.Date(y, m, d, 0, 0, 0, 0, loc)).Scan(&n)
	return n
}

// Grant adds (or takes, when negative) coins by hand, for admins.
func Grant(ctx context.Context, q db.Q, userID string, n int) error {
	if n == 0 {
		return nil
	}
	if _, err := q.Exec(ctx, `insert into coin_ledger (user_id, delta, reason, ref) values ($1, $2, 'grant', null)`, userID, n); err != nil {
		return err
	}
	_, err := q.Exec(ctx, `insert into wallets (user_id, balance, earned) values ($1, greatest($2, 0), greatest($2, 0))
		on conflict (user_id) do update set balance = greatest(wallets.balance + $2, 0), earned = wallets.earned + greatest($2, 0), updated_at = now()`, userID, n)
	return err
}

// ErrPoor: not enough coins.
var ErrPoor = errors.New("not enough coins")

// spend takes coins in q (a transaction); fails with ErrPoor.
func spend(ctx context.Context, q db.Q, userID string, n int, item string) (int, error) {
	if _, err := q.Exec(ctx, `insert into wallets (user_id) values ($1) on conflict do nothing`, userID); err != nil {
		return 0, err
	}
	var bal int
	err := q.QueryRow(ctx, `update wallets set balance = balance - $2, spent = spent + $2, updated_at = now() where user_id = $1 and balance >= $2 returning balance`,
		userID, n).Scan(&bal)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrPoor
	}
	if err != nil {
		return 0, err
	}
	_, err = q.Exec(ctx, `insert into coin_ledger (user_id, delta, reason) values ($1, $2, $3)`, userID, -n, "buy:"+item)
	return bal, err
}

const coinBackfillVersion = 1

// CoinBackfillOnce pays every event logged before coins existed, once per
// database. Safe to run again: each event pays at most once.
func CoinBackfillOnce(ctx context.Context, pool *pgxpool.Pool) {
	var v int
	_ = pool.QueryRow(ctx, `select coalesce((value)::int, 0) from settings where key = 'coin_backfill'`).Scan(&v)
	if v >= coinBackfillVersion {
		return
	}
	start := time.Now()
	rows, err := pool.Query(ctx, `select id, user_id, kind, data from activity where kind <> 'exercise_failed' order by id`)
	if err != nil {
		log.Printf("coin backfill: %v", err)
		return
	}
	type ev struct {
		id   int64
		user string
		kind string
		data []byte
	}
	evs, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (ev, error) {
		var e ev
		err := r.Scan(&e.id, &e.user, &e.kind, &e.data)
		return e, err
	})
	if err != nil {
		log.Printf("coin backfill: %v", err)
		return
	}
	paid := 0
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		for _, e := range evs {
			var data map[string]any
			_ = json.Unmarshal(e.data, &data)
			c, err := earn(ctx, tx, e.user, e.id, e.kind, data)
			if err != nil {
				return err
			}
			paid += c
		}
		_, err := tx.Exec(ctx, `insert into settings (key, value) values ('coin_backfill', $1) on conflict (key) do update set value = $1, updated_at = now()`, fmt.Sprint(coinBackfillVersion))
		return err
	})
	if err != nil {
		log.Printf("coin backfill: %v", err)
		return
	}
	log.Printf("coins: backfilled %d coins from %d events in %s", paid, len(evs), time.Since(start).Round(time.Millisecond))
}
