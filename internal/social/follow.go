package social

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/xenycx/learn-linux/internal/db"
)

// RelationOf is how viewer stands to owner.
func RelationOf(ctx context.Context, q db.Q, viewer, owner string) Relation {
	if viewer == "" {
		return Stranger
	}
	if viewer == owner {
		return Self
	}
	var blocked, a, b bool
	_ = q.QueryRow(ctx, `select exists(select 1 from blocks where (blocker = $1 and blocked = $2) or (blocker = $2 and blocked = $1)),
		exists(select 1 from follows where follower_id = $1 and followee_id = $2),
		exists(select 1 from follows where follower_id = $2 and followee_id = $1)`, viewer, owner).Scan(&blocked, &a, &b)
	switch {
	case blocked:
		return Blocked
	case a && b:
		return Friend
	}
	return Stranger
}

// FollowState is the follow button's state.
type FollowState struct {
	Following, FollowsYou, Blocked bool
	Followers, FollowingN          int
}

// FollowStateOf reads counts and the viewer's links.
func FollowStateOf(ctx context.Context, q db.Q, viewer, owner string) FollowState {
	var s FollowState
	_ = q.QueryRow(ctx, `select (select count(*)::int from follows where followee_id = $2), (select count(*)::int from follows where follower_id = $2),
		exists(select 1 from follows where follower_id = $1 and followee_id = $2), exists(select 1 from follows where follower_id = $2 and followee_id = $1),
		exists(select 1 from blocks where blocker = $1 and blocked = $2)`, viewer, owner).Scan(&s.Followers, &s.FollowingN, &s.Following, &s.FollowsYou, &s.Blocked)
	return s
}

var (
	ErrFollowLimit = errors.New("follow_limit")
	ErrFollowOff   = errors.New("follow_off")
	ErrBanned      = errors.New("banned")
)

// Follow: one way, like GitHub. 500 in total and 50 new a day at most.
func Follow(ctx context.Context, tx pgx.Tx, from, to string) (*Result, error) {
	if from == to {
		return nil, nil
	}
	if RelationOf(ctx, tx, from, to) == Blocked {
		return nil, ErrFollowOff
	}
	var banned, toBanned bool
	_ = tx.QueryRow(ctx, `select (select social_banned from users where id = $1), (select social_banned from users where id = $2)`, from, to).Scan(&banned, &toBanned)
	if banned {
		return nil, ErrBanned
	}
	set := LoadSettings(ctx, tx, to)
	if !set.Follows || !set.Profile || toBanned {
		return nil, ErrFollowOff
	}
	var total, today int
	_ = tx.QueryRow(ctx, `select count(*)::int, count(*) filter (where created_at > now() - interval '1 day')::int from follows where follower_id = $1`, from).Scan(&total, &today)
	if total >= 500 || today >= 50 {
		return nil, ErrFollowLimit
	}
	tag, err := tx.Exec(ctx, `insert into follows (follower_id, followee_id) values ($1, $2) on conflict do nothing`, from, to)
	if err != nil || tag.RowsAffected() == 0 {
		return nil, err
	}
	if err := Notify(ctx, tx, to, NFollower, map[string]any{"from": from}); err != nil {
		return nil, err
	}
	return Record(ctx, tx, from, Event{Kind: Followed, Ref: to})
}

// Unfollow removes the link.
func Unfollow(ctx context.Context, q db.Q, from, to string) error {
	_, err := q.Exec(ctx, `delete from follows where follower_id = $1 and followee_id = $2`, from, to)
	return err
}

// Block removes follows both ways and hides each from the other.
func Block(ctx context.Context, tx pgx.Tx, from, to string, on bool) error {
	if from == to {
		return nil
	}
	if !on {
		_, err := tx.Exec(ctx, `delete from blocks where blocker = $1 and blocked = $2`, from, to)
		return err
	}
	if _, err := tx.Exec(ctx, `insert into blocks (blocker, blocked) values ($1, $2) on conflict do nothing`, from, to); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `delete from follows where (follower_id = $1 and followee_id = $2) or (follower_id = $2 and followee_id = $1)`, from, to)
	return err
}

// Kudos: one per event per person. Returns the new count.
func Kudos(ctx context.Context, tx pgx.Tx, from string, activityID int64) (int, error) {
	var owner, kind string
	var public bool
	if err := tx.QueryRow(ctx, `select user_id, kind, public from activity where id = $1`, activityID).Scan(&owner, &kind, &public); err != nil {
		return 0, err
	}
	if owner == from {
		return 0, ErrFollowOff
	}
	rel := RelationOf(ctx, tx, from, owner)
	set := LoadSettings(ctx, tx, owner)
	var banned bool
	_ = tx.QueryRow(ctx, `select social_banned from users where id = $1`, from).Scan(&banned)
	if banned {
		return 0, ErrBanned
	}
	if rel == Blocked || !set.Kudos || !(public || Visible(rel, set, false, PartFeed)) {
		return 0, ErrFollowOff
	}
	var today int
	_ = tx.QueryRow(ctx, `select count(*)::int from kudos where from_user = $1 and created_at > now() - interval '1 day'`, from).Scan(&today)
	if today >= 200 {
		return 0, ErrFollowLimit
	}
	tag, err := tx.Exec(ctx, `insert into kudos (from_user, activity_id) values ($1, $2) on conflict do nothing`, from, activityID)
	if err != nil {
		return 0, err
	}
	var n int
	if tag.RowsAffected() > 0 {
		if err := tx.QueryRow(ctx, `update activity set kudos = kudos + 1 where id = $1 returning kudos`, activityID).Scan(&n); err != nil {
			return 0, err
		}
		if err := Notify(ctx, tx, owner, NKudos, map[string]any{"from": from, "activity": activityID, "kind": kind}); err != nil {
			return 0, err
		}
		if _, err := Record(ctx, tx, from, Event{Kind: KudosGiven, Ref: owner, Data: map[string]any{"activity": activityID}}); err != nil {
			return 0, err
		}
		// The receiver may earn "Well Liked".
		if _, err := Evaluate(ctx, tx, owner, Event{Kind: "kudos_got"}, 0, false); err != nil {
			return 0, err
		}
		return n, nil
	}
	_ = tx.QueryRow(ctx, `select kudos from activity where id = $1`, activityID).Scan(&n)
	return n, nil
}

// People lists persons by id, keeping the order.
func People(ctx context.Context, q db.Q, ids []string) (map[string]Person, error) {
	out := map[string]Person{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := q.Query(ctx, `select `+personCols+` from users u where u.id = any($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		p, err := scanPerson(rows)
		if err != nil {
			return nil, err
		}
		out[p.ID] = p
	}
	return out, rows.Err()
}

// PublicPeople are learners with a public profile, newest activity first.
// q filters by handle or name.
func PublicPeople(ctx context.Context, q db.Q, viewer, search string, limit int) ([]Person, error) {
	rows, err := q.Query(ctx, `select `+personCols+` from users u join user_settings s on s.user_id = u.id
		where (s.value->>'profile')::boolean and not u.social_banned and u.handle is not null and u.id <> $1
		and not exists(select 1 from blocks b where (b.blocker = $1 and b.blocked = u.id) or (b.blocker = u.id and b.blocked = $1))
		and ($2 = '' or u.handle ilike '%' || $2 || '%' or u.name ilike '%' || $2 || '%')
		order by (select max(at) from activity a where a.user_id = u.id) desc nulls last limit $3`, viewer, search, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Person
	for rows.Next() {
		p, err := scanPerson(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// OnPath: public learners active on the viewer's current courses this week.
func OnPath(ctx context.Context, q db.Q, viewer string, limit int) ([]Person, error) {
	rows, err := q.Query(ctx, `select `+personCols+` from users u join user_settings s on s.user_id = u.id
		where (s.value->>'profile')::boolean and not u.social_banned and u.handle is not null and u.id <> $1
		and not exists(select 1 from blocks b where (b.blocker = $1 and b.blocked = u.id) or (b.blocker = u.id and b.blocked = $1))
		and exists(select 1 from activity a where a.user_id = u.id and a.at > now() - interval '7 days' and a.course_id in
			(select distinct course_id from activity where user_id = $1 and course_id is not null and at > now() - interval '30 days'))
		limit $2`, viewer, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Person
	for rows.Next() {
		p, err := scanPerson(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Followees are the ids the learner follows.
func Followees(ctx context.Context, q db.Q, userID string) ([]string, error) {
	rows, err := q.Query(ctx, `select followee_id from follows where follower_id = $1`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// Board is one leaderboard line.
type BoardLine struct {
	Rank   int
	Person Person
	Points int
	Me     bool
}

// WeekBoard: points this week (Monday 00:00 Tbilisi time) of opted-in,
// unflagged learners. only limits it to these ids (friends board).
func WeekBoard(ctx context.Context, q db.Q, viewer string, only []string) ([]BoardLine, error) {
	monday := WeekStart(DayOf(time.Now(), Loc("Asia/Tbilisi")))
	rows, err := q.Query(ctx, `select `+personCols+`, sum(d.points)::int p from activity_days d join users u on u.id = d.user_id join user_settings s on s.user_id = u.id
		where d.day_local >= $1 and (s.value->>'boards')::boolean and (s.value->>'profile')::boolean and not u.social_banned
		and not exists(select 1 from flags f where f.user_id = u.id and f.status = 'open')
		and ($2::text[] is null or u.id = any($2))
		group by u.id having sum(d.points) > 0 order by p desc, u.id`, monday, only)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BoardLine
	rank, prev := 0, -1
	for i := 0; rows.Next(); i++ {
		var l BoardLine
		if err := rows.Scan(&l.Person.ID, &l.Person.Handle, &l.Person.Name, &l.Person.Avatar, &l.Person.AvatarKind, &l.Person.Fav, &l.Person.Frame, &l.Person.Flair, &l.Points); err != nil {
			return nil, err
		}
		if l.Points != prev {
			rank = i + 1
			prev = l.Points
		}
		l.Rank, l.Me = rank, l.Person.ID == viewer
		out = append(out, l)
	}
	return out, rows.Err()
}
