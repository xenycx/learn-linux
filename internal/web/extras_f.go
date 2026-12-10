package web

// Review fixes (plan F 7 to 13): review workbook state and retry, course
// badges on course and day pages, the invite banner, empty state next
// steps, and the admin learner page extras.

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/xenycx/learn-linux/internal/jobs"
	"github.com/xenycx/learn-linux/internal/learn"
	"github.com/xenycx/learn-linux/internal/social"
)

// ---------- review workbooks ----------

// reviewBlock says why a learner can't ask for a review workbook now:
// "pending" (one is being written), "limit" (3 in a day), or "".
func (s *Server) reviewBlock(ctx context.Context, userID string) string {
	var pending, today int
	_ = s.DB.QueryRow(ctx, `select count(*) filter (where status in ('queued','generating'))::int, count(*) filter (where created_at > now() - interval '1 day')::int
		from review_workbooks where user_id = $1`, userID).Scan(&pending, &today)
	switch {
	case pending > 0:
		return "pending"
	case today >= 3:
		return "limit"
	}
	return ""
}

// reviewOffer is the "make a review workbook" box on the day finish card.
type reviewOffer struct {
	Weak  []learn.Concept
	Block string
}

func (s *Server) reviewOfferFor(ctx context.Context, userID string) *reviewOffer {
	if userID == "" {
		return nil
	}
	weak, _ := s.Learn.WeakConcepts(ctx, userID)
	if len(weak) == 0 {
		return nil
	}
	return &reviewOffer{Weak: weak, Block: s.reviewBlock(ctx, userID)}
}

// retryReview: POST /me/review/{id}/retry writes a failed workbook again.
func (s *Server) retryReview(w http.ResponseWriter, r *http.Request, lang string) {
	ctx := r.Context()
	u := UserOf(r)
	if u == nil {
		http.Redirect(w, r, "/login?next=/me", http.StatusSeeOther)
		return
	}
	id, _ := strconv.Atoi(r.PathValue("id"))
	if s.reviewBlock(ctx, u.ID) == "pending" {
		http.Redirect(w, r, "/me#rev-h", http.StatusSeeOther)
		return
	}
	tag, err := s.DB.Exec(ctx, `update review_workbooks set status = 'queued' where id = $1 and user_id = $2 and status = 'failed'`, id, u.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if tag.RowsAffected() == 1 {
		if _, err := s.Jobs.Enqueue(ctx, jobs.WriteReview, map[string]any{"reviewId": id}, u.ID); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	http.Redirect(w, r, "/me?review=queued#rev-h", http.StatusSeeOther)
}

// ---------- course badges ----------

// courseBadge is the course's badge as a card, earned or not.
func (s *Server) courseBadge(ctx context.Context, slug, userID, lang string) *badgeCard {
	b, ok := social.BadgeByID(ctx, s.DB, "course-"+slug)
	if !ok {
		return nil
	}
	c := &badgeCard{ID: b.ID, Name: badgeName(b, lang), Text: badgeText(b, 0, lang), Color: b.Color(), Group: b.Group, Rarity: -1}
	if userID != "" {
		_ = s.DB.QueryRow(ctx, `select tier, earned_at from user_badges where user_id = $1 and badge_id = $2`, userID, b.ID).Scan(&c.Tier, &c.At)
		c.Earned = c.Tier > 0
	}
	c.SVG = social.Keycap(b, 1, !c.Earned, 72, c.Name)
	return c
}

// ---------- invite banner ----------

// inviter is the handle of who invited a guest (cookie ll_inv), or "".
func (s *Server) inviter(r *http.Request) string {
	if UserOf(r) != nil {
		return ""
	}
	c, err := r.Cookie("ll_inv")
	if err != nil || c.Value == "" {
		return ""
	}
	var h string
	_ = s.DB.QueryRow(r.Context(), `select coalesce(handle, '') from users where id = $1 and not social_banned`, c.Value).Scan(&h)
	return h
}

// ---------- empty states ----------

// nextStep is the course a learner should open next, for empty states.
func (s *Server) nextStep(ctx context.Context, userID, lang string) *courseLink {
	entries, err := s.Learn.PathCourses(ctx, userID)
	if err != nil || len(entries) == 0 {
		return nil
	}
	next, ok := learn.NextCourse(entries, func(id int) bool {
		for _, e := range entries {
			if e.ID == id {
				return e.Passed || (e.Total > 0 && e.Done >= e.Total)
			}
		}
		return false
	})
	if !ok {
		return nil
	}
	return &courseLink{next.Slug, next.Title.Pick(lang)}
}

// emptyNext is what an empty people or notifications page offers.
type emptyNext struct {
	Private bool        // signed in with a private profile
	Next    *courseLink // the next course on the path
}

func (s *Server) emptyNextFor(ctx context.Context, userID, lang string) emptyNext {
	var e emptyNext
	if userID != "" {
		e.Private = !social.LoadSettings(ctx, s.DB, userID).Profile
	}
	e.Next = s.nextStep(ctx, userID, lang)
	return e
}

// ---------- admin learner page ----------

type adminLearnerCourse struct {
	ID                 int
	Slug, Title        string
	Total, Done, Begun int
	Last               *time.Time
	Passed             bool
}

type adminPass struct {
	CourseID    int
	Slug, Title string
	Via         string
	Score       string
	At          time.Time
}

type adminReview struct {
	ID       int
	Status   string
	Lang     string
	Concepts []string
	At       time.Time
}

// adminUserExtras adds course progress, placement passes and review
// workbooks to the admin learner page.
func (s *Server) adminUserExtras(ctx context.Context, userID string, d map[string]any) {
	var courses []adminLearnerCourse
	if rows, err := s.DB.Query(ctx, `select c.id, c.slug, coalesce(c.title->>'en', c.slug), count(d.id)::int,
		count(p.day_id) filter (where p.status = 'completed')::int, count(p.day_id)::int, max(p.updated_at),
		exists (select 1 from course_passes cp where cp.user_id = $1 and cp.course_id = c.id)
		from courses c join course_days d on d.course_id = c.id
		left join progress p on p.day_id = d.id and p.user_id = $1
		group by c.id
		having count(p.day_id) > 0 or exists (select 1 from course_passes cp where cp.user_id = $1 and cp.course_id = c.id)
		order by max(p.updated_at) desc nulls last, c.position, c.id`, userID); err == nil {
		for rows.Next() {
			var c adminLearnerCourse
			if rows.Scan(&c.ID, &c.Slug, &c.Title, &c.Total, &c.Done, &c.Begun, &c.Last, &c.Passed) == nil {
				courses = append(courses, c)
			}
		}
		rows.Close()
	}
	d["Courses"] = courses
	var passes []adminPass
	if rows, err := s.DB.Query(ctx, `select cp.course_id, c.slug, coalesce(c.title->>'en', c.slug), cp.via, coalesce(cp.score::text, ''), cp.created_at
		from course_passes cp join courses c on c.id = cp.course_id where cp.user_id = $1 order by cp.created_at desc`, userID); err == nil {
		for rows.Next() {
			var p adminPass
			if rows.Scan(&p.CourseID, &p.Slug, &p.Title, &p.Via, &p.Score, &p.At) == nil {
				passes = append(passes, p)
			}
		}
		rows.Close()
	}
	d["Passes"] = passes
	var reviews []adminReview
	if rows, err := s.DB.Query(ctx, `select id, status, lang, concepts, created_at from review_workbooks where user_id = $1 order by id desc limit 30`, userID); err == nil {
		for rows.Next() {
			var v adminReview
			if rows.Scan(&v.ID, &v.Status, &v.Lang, &v.Concepts, &v.At) == nil {
				reviews = append(reviews, v)
			}
		}
		rows.Close()
	}
	d["Reviews"] = reviews
}

// nameFlags fills course and day titles and a readable data line.
func (s *Server) nameFlags(ctx context.Context, flags []adminFlag) {
	if len(flags) == 0 {
		return
	}
	type place struct {
		slug, title string
		n           int
	}
	days := map[int]place{}
	courses := map[int]place{}
	if rows, err := s.DB.Query(ctx, `select c.id, c.slug, coalesce(c.title->>'en', c.slug), coalesce(d.id, 0), coalesce(d.day, 0)
		from courses c left join course_days d on d.course_id = c.id`); err == nil {
		for rows.Next() {
			var cid, did, n int
			var slug, title string
			if rows.Scan(&cid, &slug, &title, &did, &n) == nil {
				courses[cid] = place{slug, title, 0}
				if did != 0 {
					days[did] = place{slug, title, n}
				}
			}
		}
		rows.Close()
	}
	for i := range flags {
		f := &flags[i]
		if c, ok := courses[f.CourseID]; ok {
			f.CourseSlug, f.CourseTitle = c.slug, c.title
		}
		if dd, ok := days[f.DayID]; ok {
			f.DayN = dd.n
			if f.CourseSlug == "" {
				f.CourseSlug, f.CourseTitle = dd.slug, dd.title
			}
		}
		f.Note = flagNote(f.Kind, f.Data)
	}
}

// flagNote turns flag data into a short line.
func flagNote(kind string, data map[string]any) string {
	if kind == "fast_day" {
		sec, _ := data["seconds"].(float64)
		ex, _ := data["exercises"].(float64)
		return fmt.Sprintf("finished %d %s in %d s", int(ex), plural(int(ex), "exercise", "exercises"), int(sec))
	}
	keys := make([]string, 0, len(data))
	for k := range data {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s: %v", k, data[k]))
	}
	return strings.Join(parts, ", ")
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
