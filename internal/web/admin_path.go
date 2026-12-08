package web

// Admin path board: one column per subject, courses in learner order.
// Drag to reorder (courses.position), drag to another column to move a
// course to that subject, and drag subjects on /admin/subjects.

import (
	"context"
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/xenycx/learn-linux/internal/learn"
)

func (s *Server) pathRoutes() {
	m := s.mux
	m.HandleFunc("GET /admin/path", s.admin(s.adminPath))
	m.HandleFunc("POST /admin/api/path/order", s.admin(s.adminPathOrder))
	m.HandleFunc("POST /admin/api/path/move", s.admin(s.adminPathMove))
	m.HandleFunc("POST /admin/api/path/unneed", s.admin(s.adminPathUnneed))
	m.HandleFunc("POST /admin/api/subjects/order", s.admin(s.adminSubjectsOrder))
}

// boardNeed is a prerequisite shown on a card.
type boardNeed struct {
	ID      int
	Title   string
	Subject string // set when the prerequisite is in another subject
}

// boardCard is one course on the board.
type boardCard struct {
	learn.Course
	Name         string
	Ready, Total int
	Needs        []boardNeed
	NeedIDs      []int // prerequisites in the same subject (the board checks these)
}

type boardColumn struct {
	adminSubjectRow
	Cards []boardCard
}

func (s *Server) adminPath(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	subs, err := s.Learn.Subjects(ctx, false)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	rows, err := s.DB.Query(ctx, `select `+courseColsAdmin+` from courses order by id`)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	courses, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (learn.Course, error) {
		c, err := scanCourseRow(r)
		if err != nil {
			return learn.Course{}, err
		}
		return *c, nil
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	type cnt struct{ total, ready int }
	counts := map[int]cnt{}
	crow, err := s.DB.Query(ctx, `select course_id, count(*)::int, count(*) filter (where status = 'published')::int from course_days group by course_id`)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	for crow.Next() {
		var id int
		var c cnt
		if err := crow.Scan(&id, &c.total, &c.ready); err != nil {
			s.fail(w, r, err)
			return
		}
		counts[id] = c
	}
	byID := map[int]learn.Course{}
	bySubject := map[string][]learn.Course{}
	for _, c := range courses {
		byID[c.ID] = c
		bySubject[c.SubjectID] = append(bySubject[c.SubjectID], c)
	}
	var cols []boardColumn
	for _, sub := range subs {
		if sub.Status == "archived" && len(bySubject[sub.ID]) == 0 {
			continue
		}
		col := boardColumn{adminSubjectRow: adminSubjectRow{Subject: sub}}
		for _, c := range learn.OrderPath(bySubject[sub.ID]) {
			card := boardCard{Course: c, Name: c.Title.Pick("en"), Total: counts[c.ID].total, Ready: counts[c.ID].ready, NeedIDs: []int{}}
			for _, p := range c.PrereqIDs {
				pc, ok := byID[p]
				if !ok || p == c.ID {
					continue
				}
				n := boardNeed{ID: p, Title: pc.Title.Pick("en")}
				if pc.SubjectID != c.SubjectID {
					n.Subject = pc.SubjectID
				} else {
					card.NeedIDs = append(card.NeedIDs, p)
				}
				card.Needs = append(card.Needs, n)
			}
			col.Cards = append(col.Cards, card)
		}
		cols = append(cols, col)
	}
	s.render(w, r, 200, "admin/path", Page{Lang: "en", Title: "Path board · admin", Path: "/admin/path", Class: "admin",
		Data: map[string]any{"Columns": cols}})
}

// pathConflict finds the first course placed before one of its prerequisites
// in the same subject (0, 0 when the order is fine).
func (s *Server) pathConflict(ctx context.Context, q pgx.Tx, ids []int) (course, need int, err error) {
	at := map[int]int{}
	for i, id := range ids {
		at[id] = i
	}
	rows, err := q.Query(ctx, `select id, prereq_course_ids from courses where id = any($1)`, ids)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int
		var pre []int
		if err := rows.Scan(&id, &pre); err != nil {
			return 0, 0, err
		}
		for _, p := range pre {
			if i, ok := at[p]; ok && p != id && i > at[id] {
				return id, p, nil
			}
		}
	}
	return 0, 0, rows.Err()
}

// adminPathOrder saves the order of one subject's column: positions 1..n.
func (s *Server) adminPathOrder(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Subject string `json:"subject"`
		IDs     []int  `json:"ids"`
	}
	if !readJSON(w, r, &b) {
		return
	}
	ctx := r.Context()
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		var have []int
		rows, err := tx.Query(ctx, `select id from courses where subject_id = $1 order by id for update`, b.Subject)
		if err != nil {
			return err
		}
		if have, err = pgx.CollectRows(rows, pgx.RowTo[int]); err != nil {
			return err
		}
		got := slices.Clone(b.IDs)
		slices.Sort(got)
		if !slices.Equal(have, got) {
			return errStale
		}
		if c, n, err := s.pathConflict(ctx, tx, b.IDs); err != nil {
			return err
		} else if c != 0 {
			return &needErr{c, n}
		}
		for i, id := range b.IDs {
			if _, err := tx.Exec(ctx, `update courses set position = $2 where id = $1`, id, i+1); err != nil {
				return err
			}
		}
		return nil
	})
	var ne *needErr
	switch {
	case err == errStale:
		writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "error": "The courses changed. Reload the page."})
	case asNeed(err, &ne):
		writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "error": "A course is above a course it needs.", "course": ne.course, "need": ne.need})
	case err != nil:
		s.fail(w, r, err)
	default:
		writeOK(w)
	}
}

// adminPathMove moves a course to another subject (it goes to the end there).
func (s *Server) adminPathMove(w http.ResponseWriter, r *http.Request) {
	var b struct {
		ID int    `json:"id"`
		To string `json:"to"`
	}
	if !readJSON(w, r, &b) {
		return
	}
	ctx := r.Context()
	sub, err := s.Learn.SubjectByID(ctx, b.To)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	c, err := s.courseByID(ctx, b.ID)
	if err != nil || c == nil || sub == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "Course or subject not found."})
		return
	}
	if err := s.moveCourseSubject(ctx, c, sub.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	writeOK(w)
}

// adminPathUnneed removes one prerequisite from a course.
func (s *Server) adminPathUnneed(w http.ResponseWriter, r *http.Request) {
	var b struct {
		ID   int `json:"id"`
		Need int `json:"need"`
	}
	if !readJSON(w, r, &b) {
		return
	}
	_, err := s.DB.Exec(r.Context(), `update courses set prereq_course_ids = coalesce((select jsonb_agg(x) from jsonb_array_elements(prereq_course_ids) x where x <> to_jsonb($2::int)), '[]'::jsonb) where id = $1`, b.ID, b.Need)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeOK(w)
}

// adminSubjectsOrder saves the subject order: positions 0..n-1.
func (s *Server) adminSubjectsOrder(w http.ResponseWriter, r *http.Request) {
	var b struct {
		IDs []string `json:"ids"`
	}
	if !readJSON(w, r, &b) {
		return
	}
	ctx := r.Context()
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		for i, id := range b.IDs {
			if _, err := tx.Exec(ctx, `update subjects set position = $2 where id = $1`, id, i); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeOK(w)
}

type stale struct{}

func (stale) Error() string { return "stale" }

var errStale error = stale{}

type needErr struct{ course, need int }

func (e *needErr) Error() string { return "prerequisite order" }

func asNeed(err error, out **needErr) bool {
	if e, ok := err.(*needErr); ok {
		*out = e
		return true
	}
	return false
}
