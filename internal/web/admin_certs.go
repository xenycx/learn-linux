package web

// Admin certificates: how they are made, a hand issue form, and the list
// of all of them (issued, pending, revoked).

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/xenycx/learn-linux/internal/social"
)

type adminCertRow struct {
	ID, UserID, Name, Email, Title, Kind, Status, Reason, IssuedBy string
	At                                                             time.Time
	Revoked                                                        *time.Time
	Views                                                          int
}

type certPick struct {
	ID, Label string
}

func (s *Server) adminCerts(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rows, err := s.DB.Query(ctx, `select c.id, c.user_id, c.name_snapshot, coalesce(u.email, ''), coalesce(c.title_snapshot->>'en', c.title_snapshot->>'ka', ''), c.kind, c.status,
		c.issued_at, c.revoked_at, coalesce(c.revoke_reason, ''), c.views, coalesce(c.score->>'issuedBy', '')
		from certificates c left join users u on u.id = c.user_id
		order by (c.status = 'pending' and c.revoked_at is null) desc, c.issued_at desc limit 500`)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var list []adminCertRow
	counts := map[string]int{}
	for rows.Next() {
		var c adminCertRow
		if err := rows.Scan(&c.ID, &c.UserID, &c.Name, &c.Email, &c.Title, &c.Kind, &c.Status, &c.At, &c.Revoked, &c.Reason, &c.Views, &c.IssuedBy); err != nil {
			rows.Close()
			s.fail(w, r, err)
			return
		}
		switch {
		case c.Revoked != nil:
			counts["revoked"]++
		default:
			counts[c.Status]++
		}
		list = append(list, c)
	}
	rows.Close()

	// Form choices: learners active lately, and published courses.
	var learners, courses []certPick
	if lr, err := s.DB.Query(ctx, `select u.id, u.email, u.name, coalesce(u.handle, '') from users u
		order by (select max(at) from activity a where a.user_id = u.id) desc nulls last, u.created_at desc limit 50`); err == nil {
		for lr.Next() {
			var id, email, name, handle string
			if lr.Scan(&id, &email, &name, &handle) != nil {
				continue
			}
			label := strings.TrimSpace(name)
			if label == "" {
				label, _, _ = strings.Cut(email, "@")
			}
			if handle != "" {
				label += " @" + handle
			}
			learners = append(learners, certPick{ID: id, Label: label + " (" + email + ")"})
		}
		lr.Close()
	}
	if cr, err := s.DB.Query(ctx, `select id, subject_id || ': ' || coalesce(title->>'en', title->>'ka', slug) from courses where published order by subject_id, position, id`); err == nil {
		for cr.Next() {
			var id int
			var title string
			if cr.Scan(&id, &title) == nil {
				courses = append(courses, certPick{ID: strconv.Itoa(id), Label: title})
			}
		}
		cr.Close()
	}
	s.render(w, r, 200, "admin/certs", Page{Lang: "en", Title: "Certificates · admin", Path: "/admin/certs", Class: "admin", Data: map[string]any{
		"Certs": list, "Counts": counts, "Learners": learners, "Courses": courses,
		"Flash": r.URL.Query().Get("ok"), "Error": r.URL.Query().Get("err"), "Who": r.URL.Query().Get("who"),
	}})
}

// adminCertIssue gives a learner a course certificate by hand.
func (s *Server) adminCertIssue(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if err := r.ParseForm(); err != nil {
		formErr(w, "bad form")
		return
	}
	who := strings.TrimSpace(r.PostForm.Get("who"))
	userID := r.PostForm.Get("user")
	bad := func(msg string) {
		http.Redirect(w, r, "/admin/certs?err="+url.QueryEscape(msg)+"&who="+url.QueryEscape(who)+"#issue", http.StatusSeeOther)
	}
	if who != "" {
		key := strings.TrimPrefix(who, "@")
		var ids []string
		rows, err := s.DB.Query(ctx, `select id from users where lower(email) = lower($1) or lower(handle) = lower($2) or id = $1 limit 2`, who, key)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		ids, err = pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if len(ids) != 1 {
			bad("No learner with that email or handle.")
			return
		}
		userID = ids[0]
	}
	if userID == "" {
		bad("Pick a learner, or type an email or handle.")
		return
	}
	courseID, _ := strconv.Atoi(r.PostForm.Get("course"))
	var published bool
	if err := s.DB.QueryRow(ctx, `select published from courses where id = $1`, courseID).Scan(&published); err != nil || !published {
		bad("Pick a published course.")
		return
	}
	admin := "admin"
	if u := UserOf(r); u != nil && u.Email != "" {
		admin = u.Email
	}
	var id string
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		var err error
		id, err = social.IssueCertByAdmin(ctx, tx, s.certSecret(ctx), userID, courseID, admin)
		return err
	})
	if err != nil {
		if strings.Contains(err.Error(), "already has certificate") {
			bad(err.Error() + ".")
			return
		}
		s.fail(w, r, err)
		return
	}
	back(w, r, "/admin/certs", "Issued "+id)
}

// bankCounts: published courses with a usable placement bank, all
// published courses, and the first one without a bank (0 when none).
func (s *Server) bankCounts(ctx context.Context) (have, total, missing int) {
	_ = s.DB.QueryRow(ctx, `select count(b.course_id)::int, count(*)::int,
		coalesce((array_agg(c.id order by c.position, c.id) filter (where b.course_id is null))[1], 0)
		from courses c left join placement_banks b on b.course_id = c.id and b.version > 0 where c.published`).Scan(&have, &total, &missing)
	return
}
