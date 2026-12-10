package web

// The lesson editor: both languages side by side. Structure and scripts come
// from the primary language; the other language only adds its words. Every
// save and restore keeps the old version in day_versions.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/xenycx/learn-linux/internal/ai"
	"github.com/xenycx/learn-linux/internal/learn"
	"github.com/xenycx/learn-linux/internal/workbook"
)

func (s *Server) adminDayRoutes() {
	m := s.mux
	m.HandleFunc("GET /admin/days/{id}", s.admin(s.adminDay))
	m.HandleFunc("POST /admin/days/{id}/save", s.admin(s.adminDaySave))
	m.HandleFunc("POST /admin/days/{id}/check", s.admin(s.adminDayCheck))
	m.HandleFunc("POST /admin/days/{id}/restore", s.admin(s.adminDayRestore))
}

type editDay struct {
	ID           int
	CourseID     int
	Day          int
	Plan         learn.DayPlan
	Status       string
	Version      int
	Workbook     map[string]json.RawMessage
	Verification json.RawMessage
	Primary      string
	Slug         string
	CourseName   string
}

func (s *Server) loadEditDay(ctx context.Context, id int) (*editDay, error) {
	var d editDay
	var title learn.I18n
	err := s.DB.QueryRow(ctx, `select d.id, d.course_id, d.day, d.plan, d.status, d.version, coalesce(d.workbook, '{}'::jsonb), coalesce(d.verification, 'null'::jsonb),
		c.primary_lang, c.slug, c.title from course_days d join courses c on c.id = d.course_id where d.id = $1`, id).
		Scan(&d.ID, &d.CourseID, &d.Day, &d.Plan, &d.Status, &d.Version, &d.Workbook, &d.Verification, &d.Primary, &d.Slug, &title)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if d.Primary != "ka" {
		d.Primary = "en"
	}
	d.CourseName = title.Pick("en")
	return &d, err
}

// dayBusy: a job works on this day now, or will soon.
func (s *Server) dayBusy(ctx context.Context, d *editDay) bool {
	switch d.Status {
	case "queued", "generating", "verifying", "translating":
		return true
	}
	var n int
	_ = s.DB.QueryRow(ctx, `select count(*)::int from jobs where status in ('queued','running')
		and ((payload->>'dayId')::int = $1 or ((payload->>'courseId')::int = $2 and type = 'generate_course'))`, d.ID, d.CourseID).Scan(&n)
	return n > 0
}

type dayVersion struct {
	ID        int
	Version   int
	Source    string
	CreatedAt time.Time
}

func (v dayVersion) By() string {
	switch v.Source {
	case "manual":
		return "your edit"
	case "ai":
		return "AI rewrite"
	}
	return "a restore"
}

type verifyView struct {
	OK       *bool             `json:"ok"`
	Failures []json.RawMessage `json:"failures"`
}

type adminDayData struct {
	D        *editDay
	Versions []dayVersion
	Busy     bool
	Verify   *verifyView
	Langs    []string
	HasWB    bool
	Flash    string
	JSON     map[string]string // pretty json per tab: verification, plan, workbook.<lang>
	Editor   map[string]any
}

func pretty(raw any) string {
	b, err := json.MarshalIndent(raw, "", "  ")
	if err != nil {
		return ""
	}
	return string(b)
}

func (s *Server) adminDay(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, _ := strconv.Atoi(r.PathValue("id"))
	d, err := s.loadEditDay(ctx, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if d == nil {
		http.NotFound(w, r)
		return
	}
	data := adminDayData{D: d, Busy: s.dayBusy(ctx, d), Flash: r.URL.Query().Get("ok"), JSON: map[string]string{}}
	rows, err := s.DB.Query(ctx, `select id, version, source, created_at from day_versions where day_id = $1 order by id desc limit 30`, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	data.Versions, err = pgx.CollectRows(rows, pgx.RowToStructByPos[dayVersion])
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if string(d.Verification) != "null" {
		data.Verify = &verifyView{}
		_ = json.Unmarshal(d.Verification, data.Verify)
	}
	for _, l := range []string{"en", "ka"} {
		if raw, ok := d.Workbook[l]; ok && string(raw) != "null" {
			data.Langs = append(data.Langs, l)
			var v any
			_ = json.Unmarshal(raw, &v)
			data.JSON["workbook."+l] = pretty(v)
		}
	}
	var v any
	_ = json.Unmarshal(d.Verification, &v)
	data.JSON["verification"] = pretty(v)
	data.JSON["plan"] = pretty(d.Plan)
	raw, ok := d.Workbook[d.Primary]
	data.HasWB = ok && string(raw) != "null"
	other := "ka"
	if d.Primary == "ka" {
		other = "en"
	}
	data.Editor = map[string]any{
		"primary": d.Primary, "other": other, "busy": data.Busy, "a": d.Workbook[d.Primary], "b": d.Workbook[other],
		"preview": fmt.Sprintf("/%s/c/%s/day/%d", d.Primary, d.Slug, d.Day), "base": fmt.Sprintf("/admin/days/%d", d.ID),
	}
	if data.Editor["b"] == nil {
		data.Editor["b"] = json.RawMessage("null")
	}
	s.render(w, r, 200, "admin/day", Page{Lang: "en", Title: fmt.Sprintf("Admin · Day %d", d.Day), Path: "/admin", Class: "admin", Data: data})
}

func jsonOut(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func jsonMsg(w http.ResponseWriter, status int, msg string) {
	jsonOut(w, status, map[string]string{"message": msg})
}

// parseWB reads and checks one workbook.
func parseWB(raw json.RawMessage, label string) (*workbook.Workbook, error) {
	wb, err := workbook.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %v", label, err)
	}
	if err := wb.Validate(); err != nil {
		return nil, fmt.Errorf("%s: %v", label, err)
	}
	return wb, nil
}

func (s *Server) adminDaySave(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, _ := strconv.Atoi(r.PathValue("id"))
	d, err := s.loadEditDay(ctx, id)
	if err != nil || d == nil {
		jsonMsg(w, 404, "Day not found")
		return
	}
	if s.dayBusy(ctx, d) {
		jsonMsg(w, 409, "The AI is working on this day. Try again when it is done.")
		return
	}
	var body map[string]json.RawMessage
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(&body); err != nil {
		jsonMsg(w, 400, "Bad JSON")
		return
	}
	a, err := parseWB(body[d.Primary], d.Primary)
	if err != nil {
		jsonMsg(w, 400, err.Error())
		return
	}
	a.Day = d.Day
	a = ai.Plain(a)
	out := map[string]*workbook.Workbook{d.Primary: a}
	for lang, raw := range body {
		if lang == d.Primary || (lang != "en" && lang != "ka") || len(raw) == 0 || string(raw) == "null" {
			continue
		}
		b, err := parseWB(raw, lang)
		if err != nil {
			jsonMsg(w, 400, err.Error())
			return
		}
		// Same sections, scripts and answers as the primary; only the words differ.
		merged, err := workbook.WithProse(*a, b.Prose())
		if err != nil {
			jsonMsg(w, 400, lang+": "+err.Error())
			return
		}
		out[lang] = ai.Plain(&merged)
	}
	seen := map[string]bool{}
	for _, e := range a.Exercises() {
		if seen[e.ID] {
			jsonMsg(w, 400, "Two exercises have the same id: "+e.ID)
			return
		}
		seen[e.ID] = true
	}
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		jsonMsg(w, 500, err.Error())
		return
	}
	defer tx.Rollback(ctx)
	if len(d.Workbook) > 0 {
		if _, err := tx.Exec(ctx, `insert into day_versions (day_id, version, workbook, source) values ($1, $2, $3, 'manual')`, d.ID, d.Version, d.Workbook); err != nil {
			jsonMsg(w, 500, err.Error())
			return
		}
	}
	if _, err := tx.Exec(ctx, `update course_days set workbook = $2, summary = $3, version = $4, updated_at = now() where id = $1`,
		d.ID, out, a.Summary, d.Version+1); err != nil {
		jsonMsg(w, 500, err.Error())
		return
	}
	if err := tx.Commit(ctx); err != nil {
		jsonMsg(w, 500, err.Error())
		return
	}
	jsonOut(w, 200, map[string]any{"saved": true, "version": d.Version + 1})
}

func (s *Server) adminDayCheck(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Workbook json.RawMessage `json:"workbook"`
		Exercise string          `json:"exercise"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(&body); err != nil {
		jsonMsg(w, 400, "Bad JSON")
		return
	}
	if s.AI == nil {
		jsonMsg(w, 503, "The lab is not running in this server.")
		return
	}
	var courseID int
	if id, err := strconv.Atoi(r.PathValue("id")); err == nil {
		_ = s.DB.QueryRow(r.Context(), `select course_id from course_days where id = $1`, id).Scan(&courseID)
	}
	res, err := s.AI.CheckWorkbook(r.Context(), courseID, body.Workbook, body.Exercise)
	var se *ai.SchemaError
	switch {
	case errors.As(err, &se):
		jsonMsg(w, 400, se.Error())
	case errors.Is(err, ai.ErrLabBusy):
		jsonMsg(w, 429, "The lab is busy with another check or a job. Try again in a moment.")
	case err != nil:
		jsonMsg(w, 500, err.Error())
	default:
		jsonOut(w, 200, res)
	}
}

func (s *Server) adminDayRestore(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, _ := strconv.Atoi(r.PathValue("id"))
	d, err := s.loadEditDay(ctx, id)
	if err != nil || d == nil {
		http.NotFound(w, r)
		return
	}
	here := fmt.Sprintf("/admin/days/%d", id)
	if s.dayBusy(ctx, d) {
		formErr(w, "The AI is working on this day. Try again when it is done.")
		return
	}
	vid, _ := strconv.Atoi(r.FormValue("versionId"))
	var ver int
	var wb json.RawMessage
	if err := s.DB.QueryRow(ctx, `select version, workbook from day_versions where id = $1 and day_id = $2`, vid, id).Scan(&ver, &wb); err != nil {
		http.NotFound(w, r)
		return
	}
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	defer tx.Rollback(ctx)
	if len(d.Workbook) > 0 {
		_, _ = tx.Exec(ctx, `insert into day_versions (day_id, version, workbook, source) values ($1, $2, $3, 'restore')`, d.ID, d.Version, d.Workbook)
	}
	if _, err := tx.Exec(ctx, `update course_days set workbook = $2, version = $3, updated_at = now() where id = $1`, d.ID, wb, d.Version+1); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		s.fail(w, r, err)
		return
	}
	back(w, r, here+"?tab=history", fmt.Sprintf("Restored version %d", ver))
}
