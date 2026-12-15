package web

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/xenycx/learn-linux/internal/crew"
	"github.com/xenycx/learn-linux/internal/db"
	"github.com/xenycx/learn-linux/internal/i18n"
	"github.com/xenycx/learn-linux/internal/learn"
	"github.com/xenycx/learn-linux/internal/social"
	"github.com/xenycx/learn-linux/internal/workbook"
)

// ---------- rate limits (anti-cheat, in memory) ----------

type limiter struct {
	mu   sync.Mutex
	hits map[string][]time.Time
}

var attemptLimit = &limiter{hits: map[string][]time.Time{}}

// allow keeps at most n hits per window for key.
func (l *limiter) allow(key string, n int, window time.Duration) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	list := l.hits[key]
	i := 0
	for i < len(list) && now.Sub(list[i]) > window {
		i++
	}
	list = list[i:]
	if len(list) >= n {
		l.hits[key] = list
		return false
	}
	l.hits[key] = append(list, now)
	if len(l.hits) > 20000 {
		l.hits = map[string][]time.Time{}
	}
	return true
}

// ---------- what the page celebrates ----------

type awardView struct {
	ID    string        `json:"id"`
	Tier  int           `json:"tier"`
	Name  string        `json:"name"`
	Text  string        `json:"text"`
	Color string        `json:"color"`
	SVG   template.HTML `json:"svg"`
}

type resultView struct {
	OK        bool              `json:"ok"`
	Points    int               `json:"points"`
	Kept      bool              `json:"kept"`
	Milestone int               `json:"milestone,omitempty"`
	Froze     int               `json:"froze,omitempty"`
	Repaired  bool              `json:"repaired,omitempty"`
	Streak    *social.View      `json:"streak,omitempty"`
	Awards    []awardView       `json:"awards,omitempty"`
	Cert      string            `json:"cert,omitempty"`
	Coins     int               `json:"coins,omitempty"`
	Summary   *daySummary       `json:"summary,omitempty"`
	Strings   map[string]string `json:"t,omitempty"`
}

// daySummary is the card after "Finish the day".
type daySummary struct {
	Exercises int `json:"exercises"`
	Passed    int `json:"passed"`
	FirstTry  int `json:"firstTry"`
	Hints     int `json:"hints"`
	Week      int `json:"week"` // points this week
}

func badgeName(b social.Badge, lang string) string {
	if b.Group == "course" {
		if s := b.Name[lang]; s != "" {
			return s
		}
		return b.Name["en"]
	}
	arg := b.Arg
	if strings.HasPrefix(arg, "fam.") {
		arg = i18n.T(lang, arg)
	}
	return i18n.T(lang, "badge."+b.I18nKey()+".name", arg)
}

func badgeText(b social.Badge, tier int, lang string) string {
	if b.Group == "course" {
		if s := b.Text[lang]; s != "" {
			return s
		}
		if s := b.Text["en"]; s != "" {
			return s
		}
		return i18n.T(lang, "badge.course.text")
	}
	need := b.Need(max(0, tier-1))
	if tier == 0 {
		need = b.Need(0)
	}
	arg := b.Arg
	if strings.HasPrefix(arg, "fam.") {
		arg = i18n.T(lang, arg)
	}
	if strings.HasPrefix(b.ID, "mastery-") || strings.HasPrefix(b.ID, "crew-") && b.Arg != "" {
		return i18n.T(lang, "badge."+b.I18nKey()+".text", arg, need)
	}
	return i18n.T(lang, "badge."+b.I18nKey()+".text", need)
}

func tierName(lang string, b social.Badge, t int) string {
	if !b.Tiered() || t <= 0 {
		return ""
	}
	return i18n.T(lang, fmt.Sprintf("tier.%d", min(t, 3)))
}

func (s *Server) awardViews(ctx context.Context, lang string, aw []social.Award) []awardView {
	var out []awardView
	for _, a := range aw {
		b, ok := social.BadgeByID(ctx, s.DB, a.ID)
		if !ok {
			continue
		}
		name := badgeName(b, lang)
		if t := tierName(lang, b, a.Tier); t != "" {
			name += " · " + t
		}
		out = append(out, awardView{ID: a.ID, Tier: a.Tier, Name: name, Text: badgeText(b, a.Tier, lang), Color: b.Color(),
			SVG: social.Keycap(b, a.Tier, false, 56, badgeName(b, lang))})
	}
	return out
}

func (s *Server) writeResult(w http.ResponseWriter, r *http.Request, lang string, res *social.Result, sum *daySummary) {
	if !i18n.IsLang(lang) {
		lang = "ka"
	}
	v := resultView{OK: true, Summary: sum}
	if res != nil {
		v.Points, v.Kept, v.Milestone, v.Froze, v.Repaired, v.Streak, v.Cert, v.Coins = res.Points, res.Kept, res.Milestone, res.Froze, res.Repaired, res.Streak, res.Cert, res.Coins
		v.Awards = s.awardViews(r.Context(), lang, res.Awards)
	}
	if v.Kept || len(v.Awards) > 0 || v.Cert != "" || sum != nil || v.Coins > 0 {
		v.Strings = map[string]string{}
		if v.Coins > 0 {
			v.Strings["coins"] = i18n.T(lang, "coinsEarned", v.Coins)
		}
		if v.Streak != nil {
			v.Strings["streakKept"] = i18n.T(lang, "streakKept", v.Streak.Current)
		}
		if v.Milestone > 0 {
			v.Strings["milestone"] = i18n.T(lang, "streakMilestone", v.Milestone)
		}
		if v.Repaired {
			v.Strings["repaired"] = i18n.T(lang, "streakRepaired")
		}
		if len(v.Awards) > 1 {
			v.Strings["manyBadges"] = i18n.T(lang, "manyBadges", len(v.Awards))
		}
		if v.Cert != "" {
			v.Strings["certReady"] = i18n.T(lang, "certReady")
		}
		if sum != nil {
			v.Strings["summary"] = i18n.T(lang, "daySummary", sum.Passed, sum.Exercises, sum.FirstTry, sum.Week)
			v.Strings["dayDone"] = i18n.T(lang, "dayDoneTitle")
		}
		v.Strings["newBadge"] = i18n.T(lang, "newBadge")
		v.Strings["seeBadges"] = i18n.T(lang, "seeBadges")
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// ---------- attempt ----------

func dayIDOfKey(key string) int {
	n, err := strconv.Atoi(strings.SplitN(key, ":", 2)[0])
	if err != nil {
		return 0
	}
	return n
}

func reviewIDOfKey(key string) int {
	p := strings.SplitN(key, ":", 2)[0]
	if id, ok := strings.CutPrefix(p, "review-"); ok {
		n, _ := strconv.Atoi(id)
		return n
	}
	return 0
}

func (s *Server) apiAttempt(w http.ResponseWriter, r *http.Request) {
	u := UserOf(r)
	if u == nil {
		http.Error(w, "sign in first", http.StatusUnauthorized)
		return
	}
	var b struct {
		Key      string   `json:"key"`
		Passed   bool     `json:"passed"`
		Hints    int      `json:"hints"`
		Concepts []string `json:"concepts"`
		Lang     string   `json:"lang"`
	}
	if !readJSON(w, r, &b) {
		return
	}
	if !learn.ValidAttemptKey(b.Key) || b.Hints < 0 || b.Hints > 5 || len(b.Concepts) > 20 {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	for _, c := range b.Concepts {
		if !conceptIDRe.MatchString(c) {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
	}
	// At most 300 checks an hour, and one pass per exercise every 3 seconds.
	if !attemptLimit.allow("h:"+u.ID, 300, time.Hour) || (b.Passed && !attemptLimit.allow("p:"+u.ID+":"+b.Key, 1, 3*time.Second)) {
		http.Error(w, "slow down", http.StatusTooManyRequests)
		return
	}
	ctx := r.Context()
	var res *social.Result
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		out, err := s.Learn.RecordAttemptQ(ctx, tx, u.ID, b.Key, b.Passed, b.Hints, b.Concepts)
		if err != nil {
			return err
		}
		ev := social.Event{Ref: b.Key, Data: map[string]any{"tries": out.Attempts, "hints": out.Hints}}
		if day := dayIDOfKey(b.Key); day > 0 {
			f, err := social.DayFactsOf(ctx, tx, day)
			if err != nil && !db.NotFound(err) {
				return err
			}
			ev.DayID, ev.CourseID = day, f.CourseID
			if f.ChallengeID != "" && b.Key == fmt.Sprintf("%d:%s", day, f.ChallengeID) {
				ev.Data["challenge"] = true
			}
		} else {
			ev.Data["review"] = true
		}
		if !out.FirstPass {
			if !b.Passed {
				ev.Kind = social.ExerciseFailed
				_, err = social.Record(ctx, tx, u.ID, ev)
			}
			return err
		}
		ev.Kind = social.ExercisePassed
		if res, err = social.Record(ctx, tx, u.ID, ev); err != nil {
			return err
		}
		if rid := reviewIDOfKey(b.Key); rid > 0 {
			return s.maybeReviewDone(ctx, tx, u.ID, rid, res)
		}
		// The last exercise of a course whose days are all done: the certificate.
		if ev.CourseID > 0 {
			var allDone bool
			if err := tx.QueryRow(ctx, `select exists(select 1 from activity where user_id = $1 and kind = 'course_done' and course_id = $2)`, u.ID, ev.CourseID).Scan(&allDone); err != nil {
				return err
			}
			if allDone {
				id, err := social.IssueCourseCert(ctx, tx, s.certSecret(ctx), u.ID, ev.CourseID, b.Lang)
				if err != nil {
					return err
				}
				res.Cert = id
			}
		}
		return nil
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.writeResult(w, r, b.Lang, res, nil)
}

// maybeReviewDone logs review_done when the last exercise of a review passes.
func (s *Server) maybeReviewDone(ctx context.Context, tx pgx.Tx, userID string, id int, res *social.Result) error {
	var raw []byte
	if err := tx.QueryRow(ctx, `select coalesce(workbook::text, '')::bytea from review_workbooks where id = $1 and user_id = $2`, id, userID).Scan(&raw); err != nil || len(raw) == 0 {
		return nil
	}
	wb, err := workbook.Parse(raw)
	if err != nil {
		return nil
	}
	var passed int
	_ = tx.QueryRow(ctx, `select count(*)::int from exercise_attempts where user_id = $1 and key like $2 and passed`, userID, fmt.Sprintf("review-%d:%%", id)).Scan(&passed)
	if passed < len(wb.Exercises()) {
		return nil
	}
	var done bool
	_ = tx.QueryRow(ctx, `select exists(select 1 from activity where user_id = $1 and kind = 'review_done' and ref = $2)`, userID, strconv.Itoa(id)).Scan(&done)
	if done {
		return nil
	}
	r2, err := social.Record(ctx, tx, userID, social.Event{Kind: social.ReviewDone, Ref: strconv.Itoa(id)})
	res.Merge(r2)
	return err
}

// ---------- day progress ----------

func (s *Server) apiProgress(w http.ResponseWriter, r *http.Request) {
	u := UserOf(r)
	if u == nil {
		http.Error(w, "sign in first", http.StatusUnauthorized)
		return
	}
	var b struct {
		DayID  int    `json:"dayId"`
		Status string `json:"status"`
		Lang   string `json:"lang"`
	}
	if !readJSON(w, r, &b) {
		return
	}
	if b.DayID <= 0 || (b.Status != "started" && b.Status != "completed") {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	var res *social.Result
	var sum *daySummary
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		first, err := s.Learn.SetDayStatusQ(ctx, tx, u.ID, b.DayID, b.Status)
		if err != nil || !first {
			return err
		}
		f, err := social.DayFactsOf(ctx, tx, b.DayID)
		if err != nil {
			return err
		}
		if res, err = social.Record(ctx, tx, u.ID, social.Event{Kind: social.DayDone, DayID: b.DayID, CourseID: f.CourseID}); err != nil {
			return err
		}
		if err := s.flagFastDay(ctx, tx, u.ID, b.DayID, f); err != nil {
			return err
		}
		// The friend who invited this learner may earn "Bring a Friend".
		var inviter string
		_ = tx.QueryRow(ctx, `select coalesce(invited_by, '') from users where id = $1`, u.ID).Scan(&inviter)
		if inviter != "" {
			if _, err := social.Evaluate(ctx, tx, inviter, social.Event{Kind: "invite"}, 0, false); err != nil {
				return err
			}
		}
		sum = &daySummary{Exercises: f.Exercises}
		_ = tx.QueryRow(ctx, `select count(*) filter (where passed)::int, count(*) filter (where passed and attempts = 1)::int, coalesce(sum(hints_used), 0)::int
			from exercise_attempts where user_id = $1 and key like $2`, u.ID, fmt.Sprintf("%d:%%", b.DayID)).Scan(&sum.Passed, &sum.FirstTry, &sum.Hints)
		// The whole course?
		total, done, _, err := s.Learn.CourseDoneQ(ctx, tx, u.ID, f.CourseID)
		if err != nil {
			return err
		}
		if total > 0 && done >= total {
			var had bool
			_ = tx.QueryRow(ctx, `select exists(select 1 from activity where user_id = $1 and kind = 'course_done' and course_id = $2)`, u.ID, f.CourseID).Scan(&had)
			if !had {
				r2, err := social.Record(ctx, tx, u.ID, social.Event{Kind: social.CourseDone, CourseID: f.CourseID})
				if err != nil {
					return err
				}
				res.Merge(r2)
				id, err := social.IssueCourseCert(ctx, tx, s.certSecret(ctx), u.ID, f.CourseID, b.Lang)
				if err != nil {
					return err
				}
				res.Cert = id
			}
		}
		var tz string
		_ = tx.QueryRow(ctx, `select tz from users where id = $1`, u.ID).Scan(&tz)
		today := social.TodayOf(tz)
		_ = tx.QueryRow(ctx, `select coalesce(sum(points), 0)::int from activity_days where user_id = $1 and day_local >= $2`, u.ID, social.WeekStart(today)).Scan(&sum.Week)
		return nil
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.writeResult(w, r, b.Lang, res, sum)
}

// flagFastDay: a day finished faster than 20 s per exercise is flagged for
// the admin. It still counts for progress, not for boards or auto certificates.
func (s *Server) flagFastDay(ctx context.Context, tx pgx.Tx, userID string, dayID int, f social.DayFacts) error {
	if f.Exercises == 0 {
		return nil
	}
	var first *time.Time
	_ = tx.QueryRow(ctx, `select min(at) from activity where user_id = $1 and day_id = $2 and kind in ('exercise_passed','exercise_failed') and coalesce(data->>'merged','') <> 'true'`, userID, dayID).Scan(&first)
	if first == nil {
		return nil
	}
	took := time.Since(*first)
	if took >= time.Duration(f.Exercises)*20*time.Second {
		return nil
	}
	_, err := tx.Exec(ctx, `insert into flags (user_id, kind, course_id, day_id, data) values ($1, 'fast_day', $2, $3, $4)`,
		userID, f.CourseID, dayID, map[string]any{"seconds": int(took.Seconds()), "exercises": f.Exercises})
	return err
}

// ---------- quiz ----------

func (s *Server) apiQuiz(w http.ResponseWriter, r *http.Request) {
	u := UserOf(r)
	if u == nil {
		http.Error(w, "sign in first", http.StatusUnauthorized)
		return
	}
	var b struct {
		DayID   int    `json:"dayId"`
		Review  int    `json:"review"`
		Score   int    `json:"score"`
		Total   int    `json:"total"`
		Answers []int  `json:"answers"`
		Lang    string `json:"lang"`
	}
	if !readJSON(w, r, &b) {
		return
	}
	if (b.DayID <= 0 && b.Review <= 0) || b.Total <= 0 || b.Total > 50 || b.Score < 0 || b.Score > b.Total || len(b.Answers) > 50 {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if !attemptLimit.allow("q:"+u.ID, 60, time.Hour) {
		http.Error(w, "slow down", http.StatusTooManyRequests)
		return
	}
	ctx := r.Context()
	key := b.DayID
	if b.Review > 0 {
		key = -b.Review // reviews are stored with a negative day id
	}
	var res *social.Result
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		var first bool
		if err := tx.QueryRow(ctx, `select not exists(select 1 from quiz_results where user_id = $1 and day_id = $2)`, u.ID, key).Scan(&first); err != nil {
			return err
		}
		if b.Answers == nil {
			b.Answers = []int{}
		}
		if _, err := tx.Exec(ctx, `insert into quiz_results (user_id, day_id, score, total, answers) values ($1, $2, $3, $4, $5)`, u.ID, key, b.Score, b.Total, b.Answers); err != nil {
			return err
		}
		ev := social.Event{Kind: social.QuizDone, Data: map[string]any{"score": b.Score, "total": b.Total, "first": first}}
		if b.DayID > 0 {
			f, err := social.DayFactsOf(ctx, tx, b.DayID)
			if err != nil {
				return err
			}
			ev.DayID, ev.CourseID = b.DayID, f.CourseID
		} else {
			ev.Ref = "review-" + strconv.Itoa(b.Review)
			ev.Data["review"] = true
		}
		var err error
		res, err = social.Record(ctx, tx, u.ID, ev)
		return err
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.writeResult(w, r, b.Lang, res, nil)
}

// ---------- crew ----------

func (s *Server) apiCrew(w http.ResponseWriter, r *http.Request) {
	u := UserOf(r)
	if u == nil {
		http.Error(w, "sign in first", http.StatusUnauthorized)
		return
	}
	var b struct {
		Names []string         `json:"names"`
		At    map[string]int64 `json:"at"` // ms, from the browser's old list
		DayID int              `json:"dayId"`
		Lang  string           `json:"lang"`
	}
	if !readJSON(w, r, &b) || len(b.Names) > 200 {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	res := &social.Result{}
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		var fresh []string
		for _, n := range b.Names {
			if !crew.Known(n) {
				continue
			}
			at := time.Now()
			if ms := b.At[n]; ms > 0 && ms < at.UnixMilli() {
				at = time.UnixMilli(ms)
			}
			tag, err := tx.Exec(ctx, `insert into crew_met (user_id, crew, first_at, day_id) values ($1, $2, $3, nullif($4, 0)) on conflict do nothing`, u.ID, n, at, b.DayID)
			if err != nil {
				return err
			}
			if tag.RowsAffected() > 0 {
				fresh = append(fresh, n)
				if _, err := social.RecordQuiet(ctx, tx, u.ID, social.Event{Kind: social.CrewMet, At: at, Ref: n, DayID: b.DayID}); err != nil {
					return err
				}
			}
		}
		if len(fresh) == 0 {
			return nil
		}
		aw, err := social.Evaluate(ctx, tx, u.ID, social.Event{Kind: social.CrewMet}, 0, false)
		res.Awards = aw
		return err
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.writeResult(w, r, b.Lang, res, nil)
}

// ---------- time zone ----------

func (s *Server) apiTZ(w http.ResponseWriter, r *http.Request) {
	u := UserOf(r)
	if u == nil {
		http.Error(w, "sign in first", http.StatusUnauthorized)
		return
	}
	var b struct {
		TZ    string `json:"tz"`
		Force bool   `json:"force"` // from the settings form
	}
	if !readJSON(w, r, &b) || !social.ValidTZ(b.TZ) {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	// The browser sets it the first time; after that, once a day at most,
	// so a change can never make two "todays".
	q := `update users set tz = $2, tz_set_at = now() where id = $1 and tz <> $2 and (tz_set_at is null or tz_set_at < now() - interval '24 hours')`
	if !b.Force {
		q = `update users set tz = $2, tz_set_at = now() where id = $1 and tz_set_at is null`
	}
	if _, err := s.DB.Exec(r.Context(), q, u.ID, b.TZ); err != nil {
		s.fail(w, r, err)
		return
	}
	writeOK(w)
}

// ---------- guest merge ----------

func (s *Server) apiMerge(w http.ResponseWriter, r *http.Request) {
	u := UserOf(r)
	if u == nil {
		http.Error(w, "sign in first", http.StatusUnauthorized)
		return
	}
	var g learn.GuestData
	if !readJSON(w, r, &g) {
		return
	}
	ctx := r.Context()
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		return s.Learn.MergeGuest(ctx, tx, u.ID, g, func(m learn.Merged) error {
			ev := social.Event{At: m.At, Merged: true}
			switch m.Kind {
			case "day":
				ev.Kind, ev.DayID = social.DayDone, m.DayID
				if f, err := social.DayFactsOf(ctx, tx, m.DayID); err == nil {
					ev.CourseID = f.CourseID
				}
			case "pass":
				ev.Kind, ev.CourseID = social.CourseTestedOut, m.CourseID
			case "attempt":
				ev.Kind, ev.Ref = social.ExercisePassed, m.Key
				ev.Data = map[string]any{"tries": m.Attempts, "hints": m.Hints}
				if d := dayIDOfKey(m.Key); d > 0 {
					ev.DayID = d
					if f, err := social.DayFactsOf(ctx, tx, d); err == nil {
						ev.CourseID = f.CourseID
						if f.ChallengeID != "" && m.Key == fmt.Sprintf("%d:%s", d, f.ChallengeID) {
							ev.Data["challenge"] = true
						}
					}
				} else {
					ev.Data["review"] = true
				}
			default:
				return nil
			}
			_, err := social.RecordQuiet(ctx, tx, u.ID, ev)
			return err
		})
	})
	if err == nil {
		// One badge check at the end, quietly (old work).
		err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
			_, err := social.Evaluate(ctx, tx, u.ID, social.Event{Kind: "merge"}, 0, true)
			return err
		})
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeOK(w)
}

// ---------- placement ----------

func (s *Server) recordPlacement(ctx context.Context, tx pgx.Tx, userID string, passed []learn.Pass) error {
	for _, p := range passed {
		var had bool
		_ = tx.QueryRow(ctx, `select exists(select 1 from activity where user_id = $1 and kind = 'course_tested_out' and course_id = $2)`, userID, p.CourseID).Scan(&had)
		if had {
			continue
		}
		data := map[string]any{}
		if p.Score != nil {
			data["score"] = p.Score.Quiz
			data["of"] = p.Score.Of
		}
		if _, err := social.RecordQuiet(ctx, tx, userID, social.Event{Kind: social.CourseTestedOut, CourseID: p.CourseID, Data: data}); err != nil {
			return err
		}
	}
	_, err := social.Record(ctx, tx, userID, social.Event{Kind: social.PlacementDone, Data: map[string]any{"passed": len(passed)}})
	return err
}

// ---------- certificate secret ----------

var certKey struct {
	sync.Mutex
	key []byte
}

// certSecret signs certificates: CERT_SECRET when set, else a random key
// made once and kept in the settings table.
func (s *Server) certSecret(ctx context.Context) []byte {
	certKey.Lock()
	defer certKey.Unlock()
	if certKey.key != nil {
		return certKey.key
	}
	if v := os.Getenv("CERT_SECRET"); v != "" {
		certKey.key = []byte(v)
		return certKey.key
	}
	var v string
	if err := s.DB.QueryRow(ctx, `select value #>> '{}' from settings where key = 'cert_secret'`).Scan(&v); err != nil || v == "" {
		b := make([]byte, 32)
		_, _ = rand.Read(b)
		v = hex.EncodeToString(b)
		_, _ = s.DB.Exec(ctx, `insert into settings (key, value) values ('cert_secret', to_jsonb($1::text)) on conflict (key) do nothing`, v)
		_ = s.DB.QueryRow(ctx, `select value #>> '{}' from settings where key = 'cert_secret'`).Scan(&v)
	}
	certKey.key = []byte(v)
	return certKey.key
}

// barOf is the top bar's streak chip and bell: two small reads.
func (s *Server) barOf(ctx context.Context, userID string) *barInfo {
	b := &barInfo{}
	var tz string
	if err := s.DB.QueryRow(ctx, `select tz, coalesce(handle, '') from users where id = $1`, userID).Scan(&tz, &b.Handle); err != nil {
		return nil
	}
	_ = social.SettleStreak(ctx, s.DB, userID, tz)
	st := social.LoadStreak(ctx, s.DB, userID)
	now := time.Now()
	v := social.Show(st, social.DayOf(now, social.Loc(tz)), now)
	b.Streak, b.Done, b.Freezes = v.Current, v.DoneToday, v.Freezes
	evening := v.Current > 0 && !v.DoneToday && now.In(social.Loc(tz)).Hour() >= 18
	b.RiskToday, b.IceToday = evening && v.Freezes == 0, evening && v.Freezes > 0
	b.Unread = social.Unread(ctx, s.DB, userID)
	wl := social.LoadWallet(ctx, s.DB, userID)
	b.Coins, b.Term, b.Cursor = wl.Balance, wl.Term, wl.Cursor
	if wl.Term != "" {
		b.TermPal = social.TermThemeOf(wl.Term).JSON()
	}
	b.Public = social.LoadSettings(ctx, s.DB, userID).Profile
	return b
}

// onNewUser: a handle, the "joined" event, and the invite (both follow each
// other when both allow it).
func (s *Server) onNewUser(ctx context.Context, userID string, r *http.Request) {
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if c, err := r.Cookie("ll_tz"); err == nil && social.ValidTZ(c.Value) {
			if _, err := tx.Exec(ctx, `update users set tz = $2, tz_set_at = now() where id = $1`, userID, c.Value); err != nil {
				return err
			}
		}
		if _, err := social.EnsureHandle(ctx, tx, userID); err != nil {
			return err
		}
		if _, err := social.RecordQuiet(ctx, tx, userID, social.Event{Kind: social.Joined}); err != nil {
			return err
		}
		c, err := r.Cookie("ll_inv")
		if err != nil || c.Value == "" || c.Value == userID {
			return nil
		}
		var ok bool
		_ = tx.QueryRow(ctx, `select exists(select 1 from users where id = $1)`, c.Value).Scan(&ok)
		if !ok {
			return nil
		}
		if _, err := tx.Exec(ctx, `update users set invited_by = $2 where id = $1`, userID, c.Value); err != nil {
			return err
		}
		if social.LoadSettings(ctx, tx, c.Value).Follows {
			if _, err := tx.Exec(ctx, `insert into follows (follower_id, followee_id) values ($1, $2), ($2, $1) on conflict do nothing`, userID, c.Value); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		logErr(r, err)
	}
}
