package social

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// backfillVersion: bump to run the backfill again (it is idempotent).
const backfillVersion = 1

// BackfillOnce builds the activity log from work done before it existed,
// once per database. An advisory lock keeps two processes from racing.
func BackfillOnce(ctx context.Context, pool *pgxpool.Pool) {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return
	}
	defer conn.Release()
	var got bool
	if err := conn.QueryRow(ctx, `select pg_try_advisory_lock(727001)`).Scan(&got); err != nil || !got {
		return
	}
	defer conn.Exec(context.Background(), `select pg_advisory_unlock(727001)`)
	var v int
	_ = conn.QueryRow(ctx, `select coalesce((value)::int, 0) from settings where key = 'social_backfill'`).Scan(&v)
	if v >= backfillVersion {
		return
	}
	start := time.Now()
	rows, err := conn.Query(ctx, `select id from users order by created_at`)
	if err != nil {
		log.Printf("social backfill: %v", err)
		return
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		log.Printf("social backfill: %v", err)
		return
	}
	n := 0
	for _, id := range ids {
		if err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error { return BackfillUser(ctx, tx, id) }); err != nil {
			log.Printf("social backfill %s: %v", id, err)
			return
		}
		n++
	}
	_, _ = conn.Exec(ctx, `insert into settings (key, value) values ('social_backfill', $1) on conflict (key) do update set value = $1, updated_at = now()`, fmt.Sprint(backfillVersion))
	log.Printf("social: backfilled %d learners in %s", n, time.Since(start).Round(time.Millisecond))
}

// BackfillUser replays one learner's history into the activity log: only
// things not logged yet, so it is safe to run again. Then the streak is
// rebuilt and badges are given silently.
func BackfillUser(ctx context.Context, tx pgx.Tx, userID string) error {
	q := tx
	var created time.Time
	var tz string
	if err := q.QueryRow(ctx, `select created_at, tz from users where id = $1`, userID).Scan(&created, &tz); err != nil {
		return err
	}
	loc := Loc(tz)
	var events []Event
	var hasJoined bool
	_ = q.QueryRow(ctx, `select exists(select 1 from activity where user_id = $1 and kind = 'joined')`, userID).Scan(&hasJoined)
	if !hasJoined {
		events = append(events, Event{Kind: Joined, At: created})
	}
	// Passed exercises (last_at is the last try: rough, but fine).
	rows, err := q.Query(ctx, `select ea.key, ea.attempts, ea.hints_used, ea.last_at from exercise_attempts ea where ea.user_id = $1 and ea.passed
		and not exists(select 1 from activity a where a.user_id = ea.user_id and a.kind = 'exercise_passed' and a.ref = ea.key) order by ea.last_at`, userID)
	if err != nil {
		return err
	}
	type ex struct {
		key          string
		tries, hints int
		at           time.Time
	}
	var exs []ex
	for rows.Next() {
		var e ex
		if err := rows.Scan(&e.key, &e.tries, &e.hints, &e.at); err != nil {
			rows.Close()
			return err
		}
		exs = append(exs, e)
	}
	rows.Close()
	for _, e := range exs {
		ev := Event{Kind: ExercisePassed, At: e.at, Ref: e.key, Data: map[string]any{"tries": e.tries, "hints": e.hints}}
		var dayID int
		if _, err := fmt.Sscanf(e.key, "%d:", &dayID); err == nil && dayID > 0 {
			ev.DayID = dayID
			if f, err := DayFactsOf(ctx, q, dayID); err == nil {
				ev.CourseID = f.CourseID
				if f.ChallengeID != "" && e.key == fmt.Sprintf("%d:%s", dayID, f.ChallengeID) {
					ev.Data["challenge"] = true
				}
			}
		} else {
			ev.Data["review"] = true
		}
		events = append(events, ev)
	}
	// Finished days.
	rows, err = q.Query(ctx, `select p.day_id, d.course_id, p.completed_at from progress p join course_days d on d.id = p.day_id
		where p.user_id = $1 and p.status = 'completed' and p.completed_at is not null
		and not exists(select 1 from activity a where a.user_id = p.user_id and a.kind = 'day_done' and a.day_id = p.day_id) order by p.completed_at`, userID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var ev Event
		ev.Kind = DayDone
		if err := rows.Scan(&ev.DayID, &ev.CourseID, &ev.At); err != nil {
			rows.Close()
			return err
		}
		events = append(events, ev)
	}
	rows.Close()
	// Courses passed in the placement test.
	rows, err = q.Query(ctx, `select cp.course_id, cp.created_at from course_passes cp where cp.user_id = $1
		and not exists(select 1 from activity a where a.user_id = cp.user_id and a.kind = 'course_tested_out' and a.course_id = cp.course_id)`, userID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var ev Event
		ev.Kind = CourseTestedOut
		if err := rows.Scan(&ev.CourseID, &ev.At); err != nil {
			rows.Close()
			return err
		}
		events = append(events, ev)
	}
	rows.Close()
	set := LoadSettings(ctx, q, userID)
	for _, ev := range events {
		ev.Quiet = true
		if ev.Data == nil {
			ev.Data = map[string]any{}
		}
		ev.Data["backfill"] = true
		day := DayOf(ev.At, loc)
		if _, _, err := insertActivity(ctx, q, userID, ev, day, PublicFlag(set, false) && ev.Kind != ExercisePassed); err != nil {
			return err
		}
		if err := rollup(ctx, q, userID, ev, day, Points(ev)); err != nil {
			return err
		}
	}
	if err := RebuildStreak(ctx, q, userID); err != nil {
		return err
	}
	aw, err := Evaluate(ctx, q, userID, Event{Kind: "backfill"}, 0, true)
	if err != nil {
		return err
	}
	if len(aw) > 0 {
		return Notify(ctx, q, userID, "backfill_badges", map[string]any{"count": len(aw)})
	}
	return nil
}

// RebuildStreak computes the streak again from the daily rollup (not from
// merged guest days).
func RebuildStreak(ctx context.Context, q pgx.Tx, userID string) error {
	rows, err := q.Query(ctx, `select ad.day_local from activity_days ad where ad.user_id = $1 and ad.exercises + ad.days_done + ad.quizzes > 0
		and exists(select 1 from activity a where a.user_id = ad.user_id and a.day_local = ad.day_local
		and a.kind in ('exercise_passed','quiz_done','day_done') and coalesce(a.data->>'merged', '') <> 'true') order by 1`, userID)
	if err != nil {
		return err
	}
	days, err := pgx.CollectRows(rows, pgx.RowTo[time.Time])
	if err != nil {
		return err
	}
	keep := LoadStreak(ctx, q, userID)
	return saveStreak(ctx, q, userID, Rebuild(days, keep))
}

// Nightly refreshes badge rarity and drops old notifications. Run it often:
// it does its work once a day, after 03:00 Tbilisi time.
func Nightly(ctx context.Context, pool *pgxpool.Pool) {
	now := time.Now().In(Loc("Asia/Tbilisi"))
	if now.Hour() < 3 {
		return
	}
	day := now.Format("2006-01-02")
	tag, err := pool.Exec(ctx, `insert into settings (key, value) values ('social_nightly', to_jsonb($1::text))
		on conflict (key) do update set value = to_jsonb($1::text), updated_at = now() where settings.value #>> '{}' <> $1`, day)
	if err != nil || tag.RowsAffected() == 0 {
		return
	}
	if err := RefreshRarity(ctx, pool); err != nil {
		log.Printf("social nightly: %v", err)
	}
	Cleanup(ctx, pool)
	log.Printf("social nightly: done for %s", day)
}

// RefreshRarity: the share of active learners (any activity in 90 days)
// holding each badge tier or higher.
func RefreshRarity(ctx context.Context, pool *pgxpool.Pool) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `delete from badge_stats`); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `with active as (select greatest(count(distinct user_id), 1)::real n from activity where at > now() - interval '90 days'),
			tiers as (select badge_id, generate_series(1, max(tier)) t from user_badges group by badge_id)
			insert into badge_stats (badge_id, tier, holders, rarity)
			select t.badge_id, t.t, count(ub.user_id)::int, least(1, count(ub.user_id) / (select n from active))
			from tiers t left join user_badges ub on ub.badge_id = t.badge_id and ub.tier >= t.t group by t.badge_id, t.t`)
		return err
	})
}
