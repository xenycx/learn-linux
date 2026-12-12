package web

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

func (s *Server) adminTutorRoutes() {
	m := s.mux
	m.HandleFunc("GET /admin/tutor", s.admin(s.adminTutor))
	m.HandleFunc("POST /admin/tutor", s.admin(s.adminTutorSave))
	m.HandleFunc("POST /admin/tutor/user/{id}", s.admin(s.adminTutorUser))
	m.HandleFunc("POST /admin/tutor/user/{id}/quick", s.admin(s.adminTutorQuick))
}

type tutorUserRow struct {
	ID, Name, Email   string
	H5, D1, W1, Calls int // tokens that count against the limits (after "Clear used")
	Lim               [3]int
	Cost              float64
	Own               bool // has own limits
	Blocked           bool
}

type tutorQRow struct {
	UserID, Name, Page, Href, Question, Lang string
	Tokens                                   int
	Cost                                     float64
	At                                       time.Time
}

// ktok is a token count for people: 950, 12.3k, 1.2M.
func ktok(n int) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1e6)
	case n >= 10_000:
		return fmt.Sprintf("%dk", n/1000)
	case n >= 1000:
		return fmt.Sprintf("%.1fk", float64(n)/1000)
	}
	return strconv.Itoa(n)
}

func (r tutorUserRow) K(n int) string { return ktok(n) }

// Full says whether window i (0: 5 h, 1: 24 h, 2: 7 d) is used up.
func (r tutorUserRow) Full(i int) bool { return []int{r.H5, r.D1, r.W1}[i] >= r.Lim[i] }
func (r tutorQRow) K(n int) string    { return ktok(n) }

func (s *Server) adminTutor(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	d := map[string]any{"S": s.loadTutorSettings(ctx), "Flash": r.URL.Query().Get("done"), "NoAI": s.AI == nil}
	var tot struct {
		Calls24, Tokens24, Learners7 int
		Cost24, Cost7                float64
	}
	_ = s.DB.QueryRow(ctx, `select
		count(*) filter (where created_at > now() - interval '24 hours')::int,
		coalesce(sum(tokens_in + tokens_out) filter (where created_at > now() - interval '24 hours'), 0)::int,
		count(distinct user_id)::int,
		coalesce(sum(cost_usd) filter (where created_at > now() - interval '24 hours'), 0)::float8,
		coalesce(sum(cost_usd), 0)::float8
		from ai_calls where purpose = 'tutor' and created_at > now() - interval '7 days'`).
		Scan(&tot.Calls24, &tot.Tokens24, &tot.Learners7, &tot.Cost24, &tot.Cost7)
	d["Tot"] = tot
	d["TotTokens24"] = ktok(tot.Tokens24)

	var users []tutorUserRow
	def := d["S"].(tutorSettings)
	rows, err := s.DB.Query(ctx, `select a.user_id, coalesce(u.name, ''), coalesce(u.email, ''),
		coalesce(sum(a.tokens_in + a.tokens_out) filter (where a.created_at > greatest(now() - interval '5 hours', coalesce(l.used_from, '-infinity'))), 0)::int,
		coalesce(sum(a.tokens_in + a.tokens_out) filter (where a.created_at > greatest(now() - interval '24 hours', coalesce(l.used_from, '-infinity'))), 0)::int,
		coalesce(sum(a.tokens_in + a.tokens_out) filter (where a.created_at > coalesce(l.used_from, '-infinity')), 0)::int,
		count(*)::int, coalesce(sum(a.cost_usd), 0)::float8,
		l.user_id is not null and (l.five_hour is not null or l.daily is not null or l.weekly is not null), coalesce(l.blocked, false),
		coalesce(l.five_hour, $1), coalesce(l.daily, $2), coalesce(l.weekly, $3)
		from ai_calls a join users u on u.id = a.user_id left join ai_limits l on l.user_id = a.user_id
		where a.purpose = 'tutor' and a.created_at > now() - interval '7 days'
		group by a.user_id, u.name, u.email, l.user_id, l.five_hour, l.daily, l.weekly, l.blocked, l.used_from
		order by sum(a.tokens_in + a.tokens_out) desc limit 200`, def.FiveHour, def.Daily, def.Weekly)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	for rows.Next() {
		var u tutorUserRow
		if rows.Scan(&u.ID, &u.Name, &u.Email, &u.H5, &u.D1, &u.W1, &u.Calls, &u.Cost, &u.Own, &u.Blocked, &u.Lim[0], &u.Lim[1], &u.Lim[2]) == nil {
			users = append(users, u)
		}
	}
	rows.Close()
	d["Users"] = users

	// Learners with their own limits or blocked, who did not ask this week.
	var quiet []tutorUserRow
	if rows, err := s.DB.Query(ctx, `select l.user_id, coalesce(u.name, ''), coalesce(u.email, ''), l.blocked
		from ai_limits l join users u on u.id = l.user_id
		where not exists (select 1 from ai_calls a where a.user_id = l.user_id and a.purpose = 'tutor' and a.created_at > now() - interval '7 days')
		and (l.blocked or l.five_hour is not null or l.daily is not null or l.weekly is not null)
		order by l.updated_at desc limit 100`); err == nil {
		for rows.Next() {
			u := tutorUserRow{Own: true}
			if rows.Scan(&u.ID, &u.Name, &u.Email, &u.Blocked) == nil {
				quiet = append(quiet, u)
			}
		}
		rows.Close()
	}
	d["Quiet"] = quiet

	var qs []tutorQRow
	if rows, err := s.DB.Query(ctx, `select q.user_id, coalesce(u.name, ''), coalesce(c.slug, ''), coalesce(cd.day, 0), q.question, q.lang, q.tokens, q.cost_usd, q.created_at
		from tutor_questions q join users u on u.id = q.user_id
		left join courses c on c.id = q.course_id left join course_days cd on cd.id = q.day_id
		order by q.id desc limit 50`); err == nil {
		for rows.Next() {
			var q tutorQRow
			var slug string
			var day int
			if rows.Scan(&q.UserID, &q.Name, &slug, &day, &q.Question, &q.Lang, &q.Tokens, &q.Cost, &q.At) == nil {
				q.Question = cut(oneLine(q.Question), 120)
				switch {
				case slug != "" && day > 0:
					q.Page, q.Href = fmt.Sprintf("%s / day %d", slug, day), fmt.Sprintf("/c/%s/day/%d", slug, day)
				case slug != "":
					q.Page, q.Href = slug, "/c/"+slug
				default:
					q.Page = "?"
				}
				qs = append(qs, q)
			}
		}
		rows.Close()
	}
	d["Questions"] = qs
	s.render(w, r, 200, "admin/tutor", Page{Lang: "en", Title: "AI helper · admin", Data: d})
}

func formInt(r *http.Request, k string, def int) int {
	n, err := strconv.Atoi(strings.TrimSpace(r.FormValue(k)))
	if err != nil || n < 0 {
		return def
	}
	return min(n, 100_000_000)
}

func (s *Server) adminTutorSave(w http.ResponseWriter, r *http.Request) {
	cur := s.loadTutorSettings(r.Context())
	t := tutorSettings{
		On:       r.FormValue("on") != "",
		FiveHour: formInt(r, "five_hour", cur.FiveHour),
		Daily:    formInt(r, "daily", cur.Daily),
		Weekly:   formInt(r, "weekly", cur.Weekly),
	}
	if err := s.saveTutorSettings(r.Context(), t); err != nil {
		s.fail(w, r, err)
		return
	}
	http.Redirect(w, r, "/admin/tutor?done=saved", http.StatusSeeOther)
}

// optInt reads a blank-or-number field: blank means "use the default".
func optInt(r *http.Request, k string) *int {
	v := strings.TrimSpace(r.FormValue(k))
	if v == "" {
		return nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return nil
	}
	n = min(n, 100_000_000)
	return &n
}

func (s *Server) adminTutorUser(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")
	h5, d1, w1 := optInt(r, "five_hour"), optInt(r, "daily"), optInt(r, "weekly")
	blocked := r.FormValue("blocked") != ""
	_, err := s.DB.Exec(ctx, `insert into ai_limits (user_id, five_hour, daily, weekly, blocked, updated_at) values ($1, $2, $3, $4, $5, now())
		on conflict (user_id) do update set five_hour = excluded.five_hour, daily = excluded.daily, weekly = excluded.weekly, blocked = excluded.blocked, updated_at = now()`,
		id, h5, d1, w1, blocked)
	if err == nil {
		err = s.dropEmptyTutorLimits(ctx, id)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	to := "/admin/users/" + id + "?done=AI+helper+limits"
	if r.FormValue("back") == "tutor" {
		to = "/admin/tutor?done=limits"
	}
	http.Redirect(w, r, to, http.StatusSeeOther)
}

// dropEmptyTutorLimits removes a learner's row when it holds nothing: no
// limits, not blocked, and no "Clear used" that still matters (7 days).
func (s *Server) dropEmptyTutorLimits(ctx context.Context, id string) error {
	_, err := s.DB.Exec(ctx, `delete from ai_limits where user_id = $1 and five_hour is null and daily is null and weekly is null
		and not blocked and (used_from is null or used_from < now() - interval '7 days')`, id)
	return err
}

// adminTutorQuick is the one-click buttons for a learner's helper limits:
// double (twice the limits they have now), clear (what they used so far no
// longer counts) and default (back to the defaults).
func (s *Server) adminTutorQuick(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")
	var err error
	done := ""
	switch r.FormValue("do") {
	case "double":
		b, _ := s.tutorBudgetOf(ctx, id)
		lim := [3]int{}
		for i, n := range b.Limit {
			lim[i] = min(max(n, 1000)*2, 100_000_000)
		}
		_, err = s.DB.Exec(ctx, `insert into ai_limits (user_id, five_hour, daily, weekly, updated_at) values ($1, $2, $3, $4, now())
			on conflict (user_id) do update set five_hour = excluded.five_hour, daily = excluded.daily, weekly = excluded.weekly, updated_at = now()`,
			id, lim[0], lim[1], lim[2])
		done = fmt.Sprintf("limits doubled to %s, %s, %s", ktok(lim[0]), ktok(lim[1]), ktok(lim[2]))
	case "clear":
		_, err = s.DB.Exec(ctx, `insert into ai_limits (user_id, used_from, updated_at) values ($1, now(), now())
			on conflict (user_id) do update set used_from = now(), updated_at = now()`, id)
		done = "used tokens cleared, the learner can ask again now"
	case "default":
		_, err = s.DB.Exec(ctx, `update ai_limits set five_hour = null, daily = null, weekly = null, updated_at = now() where user_id = $1`, id)
		if err == nil {
			err = s.dropEmptyTutorLimits(ctx, id)
		}
		done = "back to the default limits"
	default:
		http.Error(w, "unknown action", http.StatusBadRequest)
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	to := "/admin/tutor"
	if r.FormValue("back") == "user" {
		to = "/admin/users/" + id
	}
	http.Redirect(w, r, to+"?done="+url.QueryEscape(done), http.StatusSeeOther)
}

// tutorAdminUser is the "AI helper limits" panel on /admin/users/{id}.
type tutorAdminUser struct {
	ID       string
	Limits   tutorLimits
	Defaults tutorSettings
	Usage    tutorUsage
	Budget   tutorBudget
	UsedK    [3]string
	LimitK   [3]string
}

func (s *Server) tutorAdminUserOf(ctx context.Context, uid string) tutorAdminUser {
	t := tutorAdminUser{ID: uid, Limits: s.loadTutorLimits(ctx, uid), Defaults: s.loadTutorSettings(ctx)}
	t.Usage, _ = s.loadTutorUsage(ctx, uid)
	t.Budget, _ = s.tutorBudgetOf(ctx, uid)
	for i := range 3 {
		t.UsedK[i], t.LimitK[i] = ktok(t.Usage.Used[i]), ktok(t.Budget.Limit[i])
	}
	return t
}

// Val is limit i (0: 5 h, 1: 24 h, 2: 7 d) as a form value, "" when unset.
func (l tutorLimits) Val(i int) string {
	p := []*int{l.FiveHour, l.Daily, l.Weekly}[i]
	if p == nil {
		return ""
	}
	return strconv.Itoa(*p)
}
