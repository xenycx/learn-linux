package web

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/xenycx/learn-linux/internal/crew"
	"github.com/xenycx/learn-linux/internal/social"
)

func (s *Server) adminSocialRoutes() {
	m := s.mux
	m.HandleFunc("GET /admin/users", s.admin(s.adminUsers))
	m.HandleFunc("GET /admin/users/{id}", s.admin(s.adminUser))
	m.HandleFunc("POST /admin/users/{id}/{action}", s.admin(s.adminUserAction))
	m.HandleFunc("GET /admin/reports", s.admin(s.adminReports))
	m.HandleFunc("POST /admin/reports/{id}/{action}", s.admin(s.adminReportAction))
	m.HandleFunc("GET /admin/certs", s.admin(s.adminCerts))
	m.HandleFunc("POST /admin/certs/{id}/{action}", s.admin(s.adminCertAction))
	m.HandleFunc("GET /admin/social", s.admin(s.adminSocial))
	m.HandleFunc("POST /admin/courses/{id}/badge", s.admin(s.adminCourseBadge))
}

type adminUserRow struct {
	ID, Email, Name, Handle string
	Created                 time.Time
	Last                    *time.Time
	Days, Exercises, Flags  int
	Banned, Public          bool
}

func (s *Server) adminUsers(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	rows, err := s.DB.Query(ctx, `select u.id, u.email, u.name, coalesce(u.handle, ''), u.created_at, (select max(at) from activity a where a.user_id = u.id),
		(select count(*)::int from progress p where p.user_id = u.id and p.status = 'completed'),
		(select count(*)::int from exercise_attempts e where e.user_id = u.id and e.passed),
		(select count(*)::int from flags f where f.user_id = u.id and f.status = 'open'),
		u.social_banned, coalesce((select (value->>'profile')::boolean from user_settings st where st.user_id = u.id), false)
		from users u where $1 = '' or u.email ilike '%'||$1||'%' or u.name ilike '%'||$1||'%' or u.handle ilike '%'||$1||'%'
		order by 6 desc nulls last, u.created_at desc limit 300`, q)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	defer rows.Close()
	var list []adminUserRow
	for rows.Next() {
		var u adminUserRow
		if err := rows.Scan(&u.ID, &u.Email, &u.Name, &u.Handle, &u.Created, &u.Last, &u.Days, &u.Exercises, &u.Flags, &u.Banned, &u.Public); err != nil {
			s.fail(w, r, err)
			return
		}
		list = append(list, u)
	}
	s.render(w, r, 200, "admin/users", Page{Lang: "en", Title: "Learners · admin", Data: map[string]any{"Users": list, "Q": q}})
}

type adminFlag struct {
	ID       int
	Kind     string
	CourseID int
	DayID    int
	Data     map[string]any
	Status   string
	At       time.Time
}

type adminBadge struct {
	ID   string
	Name string
	Tier int
	At   time.Time
}

func (s *Server) adminUser(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	p, err := social.LoadProfile(ctx, s.DB, r.PathValue("id"))
	if err != nil {
		s.notFoundAdmin(w, r)
		return
	}
	d := map[string]any{"P": p, "Flash": r.URL.Query().Get("done")}
	st, _ := social.LoadStats(ctx, s.DB, p.ID)
	d["Stats"] = st
	d["Streak"] = social.Show(social.LoadStreak(ctx, s.DB, p.ID), social.TodayOf(p.TZ), time.Now())
	certs, _ := social.CertsOf(ctx, s.DB, p.ID)
	d["Certs"] = certs
	var flags []adminFlag
	if rows, err := s.DB.Query(ctx, `select id, kind, coalesce(course_id, 0), coalesce(day_id, 0), data, status, created_at from flags where user_id = $1 order by id desc limit 100`, p.ID); err == nil {
		for rows.Next() {
			var f adminFlag
			if rows.Scan(&f.ID, &f.Kind, &f.CourseID, &f.DayID, &f.Data, &f.Status, &f.At) == nil {
				flags = append(flags, f)
			}
		}
		rows.Close()
	}
	d["Flags"] = flags
	var badges []adminBadge
	if rows, err := s.DB.Query(ctx, `select badge_id, tier, earned_at from user_badges where user_id = $1 order by earned_at desc`, p.ID); err == nil {
		for rows.Next() {
			var b adminBadge
			if rows.Scan(&b.ID, &b.Tier, &b.At) == nil {
				if bb, ok := social.BadgeByID(ctx, s.DB, b.ID); ok {
					b.Name = badgeName(bb, "en")
				}
				badges = append(badges, b)
			}
		}
		rows.Close()
	}
	d["Badges"] = badges
	d["Wallet"] = social.LoadWallet(ctx, s.DB, p.ID)
	rows, _ := social.Rows(ctx, s.DB, social.Query{Users: []string{p.ID}, Kinds: append(social.ShownKinds, social.ExerciseFailed), Limit: 120})
	d["Feed"] = s.feedDays(ctx, "en", rows, map[string]social.Person{p.ID: p.Person}, "", social.TodayOf(p.TZ))
	s.render(w, r, 200, "admin/user", Page{Lang: "en", Title: displayName(p.Person) + " · admin", Data: d})
}

func (s *Server) notFoundAdmin(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) }

func (s *Server) adminUserAction(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")
	act := r.PathValue("action")
	var q string
	var args []any
	switch act {
	case "ban":
		q, args = `update users set social_banned = true where id = $1`, []any{id}
	case "unban":
		q, args = `update users set social_banned = false where id = $1`, []any{id}
	case "hide-bio":
		q, args = `update users set bio = null, location = null where id = $1`, []any{id}
	case "reset-name":
		q, args = `update users set name = coalesce(handle, 'learner') where id = $1`, []any{id}
	case "hide-profile":
		set := social.LoadSettings(ctx, s.DB, id)
		set.Profile = false
		if err := social.SaveSettings(ctx, s.DB, id, set); err != nil {
			s.fail(w, r, err)
			return
		}
	case "coins":
		n, err := strconv.Atoi(strings.TrimSpace(r.FormValue("n")))
		if err != nil || n == 0 || n < -100000 || n > 100000 {
			http.Redirect(w, r, "/admin/users/"+id, http.StatusSeeOther)
			return
		}
		if err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error { return social.Grant(ctx, tx, id, n) }); err != nil {
			s.fail(w, r, err)
			return
		}
		http.Redirect(w, r, "/admin/users/"+id+"?done=coins", http.StatusSeeOther)
		return
	case "reset-streak":
		q, args = `update streaks set current = 0, last_day = null, broken_len = 0, broken_day = null where user_id = $1`, []any{id}
	case "clear-flags":
		q, args = `update flags set status = 'cleared' where user_id = $1 and status = 'open'`, []any{id}
	case "revoke-badge":
		q, args = `delete from user_badges where user_id = $1 and badge_id = $2`, []any{id, r.FormValue("badge")}
	default:
		http.Error(w, "unknown action", http.StatusBadRequest)
		return
	}
	if q != "" {
		if _, err := s.DB.Exec(ctx, q, args...); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	if act == "ban" || act == "unban" {
		set := social.LoadSettings(ctx, s.DB, id)
		_ = social.SaveSettings(ctx, s.DB, id, set) // re-marks public events
	}
	http.Redirect(w, r, "/admin/users/"+id+"?done="+act, http.StatusSeeOther)
}

type adminReport struct {
	ID         int
	Reporter   string
	Kind       string
	Target     string
	TargetName string
	Handle     string
	Reason     string
	Status     string
	At         time.Time
}

func (s *Server) adminReports(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rows, err := s.DB.Query(ctx, `select r.id, coalesce(ru.handle, ru.email, 'filter'), r.target_kind, r.target_id, r.reason, r.status, r.created_at,
		coalesce(tu.name, ''), coalesce(tu.handle, '')
		from reports r left join users ru on ru.id = r.reporter left join users tu on tu.id = r.target_id
		order by (r.status = 'open') desc, r.id desc limit 200`)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	defer rows.Close()
	var list []adminReport
	for rows.Next() {
		var a adminReport
		if err := rows.Scan(&a.ID, &a.Reporter, &a.Kind, &a.Target, &a.Reason, &a.Status, &a.At, &a.TargetName, &a.Handle); err != nil {
			s.fail(w, r, err)
			return
		}
		list = append(list, a)
	}
	s.render(w, r, 200, "admin/reports", Page{Lang: "en", Title: "Reports · admin", Data: map[string]any{"Reports": list}})
}

func (s *Server) adminReportAction(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(r.PathValue("id"))
	st := "closed"
	if r.PathValue("action") == "reopen" {
		st = "open"
	}
	if _, err := s.DB.Exec(r.Context(), `update reports set status = $2 where id = $1`, id, st); err != nil {
		s.fail(w, r, err)
		return
	}
	http.Redirect(w, r, "/admin/reports", http.StatusSeeOther)
}

func (s *Server) adminCerts(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rows, err := s.DB.Query(ctx, `select c.id, c.user_id, c.name_snapshot, c.title_snapshot->>'en', c.kind, c.status, c.issued_at, c.revoked_at, coalesce(c.revoke_reason, ''), c.views
		from certificates c order by (c.status = 'pending') desc, c.issued_at desc limit 300`)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	defer rows.Close()
	type row struct {
		ID, UserID, Name, Title, Kind, Status, Reason string
		At                                            time.Time
		Revoked                                       *time.Time
		Views                                         int
	}
	var list []row
	for rows.Next() {
		var c row
		if err := rows.Scan(&c.ID, &c.UserID, &c.Name, &c.Title, &c.Kind, &c.Status, &c.At, &c.Revoked, &c.Reason, &c.Views); err != nil {
			s.fail(w, r, err)
			return
		}
		list = append(list, c)
	}
	s.render(w, r, 200, "admin/certs", Page{Lang: "en", Title: "Certificates · admin", Data: map[string]any{"Certs": list}})
}

func (s *Server) adminCertAction(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")
	var err error
	switch r.PathValue("action") {
	case "approve":
		err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error { return social.ApproveCert(ctx, tx, s.certSecret(ctx), id) })
	case "revoke":
		reason := strings.TrimSpace(r.FormValue("reason"))
		if reason == "" {
			reason = "Revoked by the admin."
		}
		err = social.RevokeCert(ctx, s.DB, id, reason)
	case "restore":
		_, err = s.DB.Exec(ctx, `update certificates set revoked_at = null, revoke_reason = null where id = $1`, id)
	default:
		http.Error(w, "unknown action", http.StatusBadRequest)
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	back := r.FormValue("back")
	if !strings.HasPrefix(back, "/admin/") {
		back = "/admin/certs"
	}
	http.Redirect(w, r, back, http.StatusSeeOther)
}

// adminSocial: real numbers only, from our own tables.
func (s *Server) adminSocial(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	d := map[string]any{}
	var users, d1, d7, d30, streak3, public, certs, certViews, followsWeek, kudosWeek, cohort1, cohort7, cohort30 int
	_ = s.DB.QueryRow(ctx, `select count(*)::int from users`).Scan(&users)
	// Return rates: learners who came back on day 1, within 7 and 30 days after sign-up (among those old enough).
	_ = s.DB.QueryRow(ctx, `with u as (select id, created_at from users)
		select
		count(*) filter (where created_at < now() - interval '1 day')::int,
		count(*) filter (where created_at < now() - interval '1 day' and exists(select 1 from activity a where a.user_id = u.id and a.at between u.created_at + interval '1 day' and u.created_at + interval '2 days' and a.kind <> 'joined'))::int,
		count(*) filter (where created_at < now() - interval '7 days')::int,
		count(*) filter (where created_at < now() - interval '7 days' and exists(select 1 from activity a where a.user_id = u.id and a.at between u.created_at + interval '1 day' and u.created_at + interval '7 days' and a.kind <> 'joined'))::int,
		count(*) filter (where created_at < now() - interval '30 days')::int,
		count(*) filter (where created_at < now() - interval '30 days' and exists(select 1 from activity a where a.user_id = u.id and a.at between u.created_at + interval '7 days' and u.created_at + interval '30 days' and a.kind <> 'joined'))::int
		from u`).Scan(&cohort1, &d1, &cohort7, &d7, &cohort30, &d30)
	_ = s.DB.QueryRow(ctx, `select count(*)::int from streaks where current >= 3 and last_day >= current_date - 1`).Scan(&streak3)
	_ = s.DB.QueryRow(ctx, `select count(*)::int from user_settings where (value->>'profile')::boolean`).Scan(&public)
	_ = s.DB.QueryRow(ctx, `select count(*)::int, coalesce(sum(views), 0)::int from certificates where revoked_at is null`).Scan(&certs, &certViews)
	_ = s.DB.QueryRow(ctx, `select count(*)::int from follows where created_at > now() - interval '7 days'`).Scan(&followsWeek)
	_ = s.DB.QueryRow(ctx, `select count(*)::int from kudos where created_at > now() - interval '7 days'`).Scan(&kudosWeek)
	pct := func(a, b int) int {
		if b == 0 {
			return -1
		}
		return a * 100 / b
	}
	d["Users"], d["Streak3"], d["Public"], d["Certs"], d["CertViews"], d["Follows"], d["Kudos"] = users, streak3, public, certs, certViews, followsWeek, kudosWeek
	d["D1"], d["D7"], d["D30"] = pct(d1, cohort1), pct(d7, cohort7), pct(d30, cohort30)
	d["C1"], d["C7"], d["C30"] = cohort1, cohort7, cohort30
	var open, pending, flags int
	_ = s.DB.QueryRow(ctx, `select (select count(*)::int from reports where status = 'open'), (select count(*)::int from certificates where status = 'pending'), (select count(*)::int from flags where status = 'open')`).Scan(&open, &pending, &flags)
	d["OpenReports"], d["Pending"], d["Flags"] = open, pending, flags
	s.render(w, r, 200, "admin/social", Page{Lang: "en", Title: "Learners and social · admin", Data: d})
}

// adminCourseBadge saves the course badge (name and text per language, crew face).
func (s *Server) adminCourseBadge(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(r.PathValue("id"))
	cb := social.CourseBadge{Name: map[string]string{}, Text: map[string]string{}, Crew: strings.TrimSpace(r.FormValue("crew"))}
	if cb.Crew != "" && !crew.Known(cb.Crew) {
		cb.Crew = ""
	}
	for _, l := range []string{"en", "ka"} {
		if v := strings.TrimSpace(r.FormValue("name_" + l)); v != "" {
			cb.Name[l] = cut(v, 40)
		}
		if v := strings.TrimSpace(r.FormValue("text_" + l)); v != "" {
			cb.Text[l] = cut(v, 160)
		}
	}
	b, _ := json.Marshal(cb)
	if _, err := s.DB.Exec(r.Context(), `update courses set badge = $2 where id = $1`, id, b); err != nil {
		s.fail(w, r, err)
		return
	}
	social.ForgetCourseBadges()
	http.Redirect(w, r, "/admin/courses/"+strconv.Itoa(id)+"?flash=badge", http.StatusSeeOther)
}

func cut(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}
