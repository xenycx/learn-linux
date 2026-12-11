package web

// /mcp: a small MCP server (streamable HTTP, JSON replies, no sessions) so
// Claude Code can read and fix courses on the live site. Bearer token only:
// a token made on /admin/ai (its sha256 is in settings "mcp_token") or the
// env MCP_TOKEN. Tools work like the admin pages: lesson edits keep the old
// version in day_versions, and rewrites keep a live day live until they pass.

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/xenycx/learn-linux/internal/ai"
	"github.com/xenycx/learn-linux/internal/jobs"
	"github.com/xenycx/learn-linux/internal/learn"
	"github.com/xenycx/learn-linux/internal/workbook"
)

const mcpTokenKey = "mcp_token"

func tokenHash(t string) string {
	h := sha256.Sum256([]byte(t))
	return hex.EncodeToString(h[:])
}

// NewMCPToken makes a token, stores its hash and returns it (shown once).
func (s *Server) NewMCPToken(ctx context.Context) (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	t := "llm_" + hex.EncodeToString(b)
	v, _ := json.Marshal(map[string]string{"hash": tokenHash(t), "created": time.Now().UTC().Format(time.RFC3339)})
	_, err := s.DB.Exec(ctx, `insert into settings (key, value) values ($1, $2::jsonb)
		on conflict (key) do update set value = excluded.value`, mcpTokenKey, string(v))
	return t, err
}

// mcpTokenInfo says when the stored token was made ("" for none).
func (s *Server) mcpTokenInfo(ctx context.Context) string {
	var v struct {
		Created string `json:"created"`
	}
	var raw []byte
	if s.DB.QueryRow(ctx, `select value from settings where key = $1`, mcpTokenKey).Scan(&raw) != nil {
		return ""
	}
	_ = json.Unmarshal(raw, &v)
	return v.Created
}

func (s *Server) mcpAuthOK(r *http.Request) bool {
	t, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	t = strings.TrimSpace(t)
	if !ok || len(t) < 16 {
		return false
	}
	if env := os.Getenv("MCP_TOKEN"); len(env) >= 16 && subtle.ConstantTimeCompare([]byte(env), []byte(t)) == 1 {
		return true
	}
	var v struct {
		Hash string `json:"hash"`
	}
	var raw []byte
	if s.DB.QueryRow(r.Context(), `select value from settings where key = $1`, mcpTokenKey).Scan(&raw) != nil {
		return false
	}
	if json.Unmarshal(raw, &v) != nil || v.Hash == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(v.Hash), []byte(tokenHash(t))) == 1
}

type rpcReq struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcErr struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResp struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcErr         `json:"error,omitempty"`
}

func (s *Server) serveMCP(w http.ResponseWriter, r *http.Request) {
	if !s.mcpAuthOK(r) {
		w.Header().Set("WWW-Authenticate", `Bearer realm="learn-mcp"`)
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 8<<20))
	if err != nil {
		http.Error(w, "bad body", http.StatusBadRequest)
		return
	}
	body = []byte(strings.TrimSpace(string(body)))
	batch := len(body) > 0 && body[0] == '['
	var reqs []rpcReq
	if batch {
		err = json.Unmarshal(body, &reqs)
	} else {
		var one rpcReq
		err = json.Unmarshal(body, &one)
		reqs = []rpcReq{one}
	}
	if err != nil {
		jsonOut(w, 400, rpcResp{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcErr{-32700, "parse error"}})
		return
	}
	var out []rpcResp
	for _, q := range reqs {
		if len(q.ID) == 0 { // a notification: no reply
			continue
		}
		res, e := s.mcpCall(r.Context(), q)
		out = append(out, rpcResp{JSONRPC: "2.0", ID: q.ID, Result: res, Error: e})
	}
	if len(out) == 0 {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	if batch {
		jsonOut(w, 200, out)
		return
	}
	jsonOut(w, 200, out[0])
}

func (s *Server) mcpCall(ctx context.Context, q rpcReq) (any, *rpcErr) {
	switch q.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(q.Params, &p)
		if p.ProtocolVersion == "" {
			p.ProtocolVersion = "2025-06-18"
		}
		return map[string]any{
			"protocolVersion": p.ProtocolVersion,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "learn-linux", "version": "1"},
			"instructions":    mcpInstructions,
		}, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return map[string]any{"tools": mcpTools}, nil
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(q.Params, &p); err != nil {
			return nil, &rpcErr{-32602, "bad params"}
		}
		if len(p.Arguments) == 0 || string(p.Arguments) == "null" {
			p.Arguments = json.RawMessage("{}")
		}
		v, err := s.mcpTool(ctx, p.Name, p.Arguments)
		if err != nil {
			return map[string]any{"content": []map[string]string{{"type": "text", "text": err.Error()}}, "isError": true}, nil
		}
		text, ok := v.(string)
		if !ok {
			b, _ := json.MarshalIndent(v, "", " ")
			text = string(b)
		}
		return map[string]any{"content": []map[string]string{{"type": "text", "text": text}}}, nil
	}
	return nil, &rpcErr{-32601, "method not found: " + q.Method}
}

const mcpInstructions = `Admin tools for the Learn Linux course site (learn.xenyc.ge): subjects, courses, days (lessons with exercises), jobs.
- A day's lesson is a workbook JSON (sections: explain, example, try, exercise, quiz, plus an optional challenge). get_day returns it.
- To fix a day by hand: get_day, edit the JSON, check_day with your workbook (runs every exercise in a real lab VM), then save_day.
- To let the AI rewrite a day with your instructions: rewrite_day with a note. A live day stays live until the rewrite passes.
- Oracle exercises: prefer query tasks ({"query": "SELECT ...", "ordered": bool}, check and solution empty: the site builds them). Learners work in a SQL window, never in sqlplus.
- create_course takes one plain request; the AI picks the subject, the level and any courses that must come first.
- To write a whole course yourself, with no site AI: new_course with your own day plan (it is marked manual, so the autopilot never writes its days), then for each day save_day with workbook (primary language) and workbook_other (the same structure in the other language). A day that passes the lab check is published, and the course becomes visible with it. set_course hides or shows a course, or marks an AI course manual so you can take it over.
- Workbook shape: get_day on any published day of the same subject is the best template.
- Everything else the admin UI does: page reads any page as the admin (text, forms with current values, links), then admin_action posts the same form. autopilot, cancel_job, list_ideas and ai_spend are typed shortcuts.
- AI calls cost money (about $0.05 per day written). Lab checks are free but take a minute.`

type mcpTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

func mcpObj(props map[string]any, required ...string) map[string]any {
	m := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		m["required"] = required
	}
	return m
}

func mcpStr(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
func mcpNum(desc string) map[string]any {
	return map[string]any{"type": "integer", "description": desc}
}

var mcpTools = []mcpTool{
	{"site_status", "Autopilot, queue, AI spend and counts.", mcpObj(map[string]any{})},
	{"list_subjects", "All subjects with status (draft, building, live, archived) and course counts.", mcpObj(map[string]any{})},
	{"set_subject_status", "Change a subject's status. live = learners see it.", mcpObj(map[string]any{
		"subject": mcpStr("subject id, for example oracle"), "status": map[string]any{"type": "string", "enum": []string{"draft", "building", "live", "archived"}}}, "subject", "status")},
	{"list_courses", "Courses in path order with status, level, prerequisites and day counts.", mcpObj(map[string]any{"subject": mcpStr("only this subject id (optional)")})},
	{"get_course", "One course: brief, plan, and every day with status, title, exercise kinds and notes.", mcpObj(map[string]any{"course": mcpStr("course id or slug")}, "course")},
	{"get_day", "A day's full workbook JSON (primary language by default), with status, version and the last lab result.", mcpObj(map[string]any{
		"day_id": mcpNum("day id (from get_course)"), "lang": mcpStr("en or ka (optional)")}, "day_id")},
	{"check_day", "Run a workbook's exercises in a real lab VM (setup fails the check, the solution passes it). Free, about a minute. Without workbook: the stored one.", mcpObj(map[string]any{
		"day_id": mcpNum("day id"), "workbook": map[string]any{"type": "object", "description": "workbook JSON to test (optional)"}, "exercise": mcpStr("only this exercise id (optional)")}, "day_id")},
	{"save_day", "Save a new workbook for a day in its primary language. The old version is kept. By default it must pass the lab check first, and a day that passes is published (with its course). Give workbook_other to set the other language yourself; else the other language is kept when the structure is the same, or the site AI translates it.", mcpObj(map[string]any{
		"day_id": mcpNum("day id"), "workbook": map[string]any{"type": "object", "description": "the full workbook JSON, in the course's primary language"},
		"workbook_other": map[string]any{"type": "object", "description": "the same workbook in the other language (optional): same sections and ids, only the prose differs; code is taken from workbook"},
		"publish":        map[string]any{"type": "boolean", "description": "publish the day and its course (default: true when the lab check passes)"},
		"skip_check":     map[string]any{"type": "boolean", "description": "save without the lab check (not recommended)"}}, "day_id", "workbook")},
	{"new_course", "Make a course from your own plan, with no site AI. It is marked manual, so the autopilot never writes its days: write each one with save_day.", mcpObj(map[string]any{
		"subject":       mcpStr("subject id, for example oracle or linux"),
		"title":         mcpStr("title in the primary language"),
		"title_other":   mcpStr("title in the other language (optional)"),
		"goal":          mcpStr("one sentence: what the learner can do after the course"),
		"level":         map[string]any{"type": "string", "enum": []string{"beginner", "intermediate", "advanced"}},
		"lang":          map[string]any{"type": "string", "enum": []string{"ka", "en"}, "description": "primary language (default: the autopilot's)"},
		"summary":       mcpStr("short course summary in the primary language (optional)"),
		"summary_other": mcpStr("summary in the other language (optional)"),
		"prereqs":       map[string]any{"type": "array", "items": map[string]any{"type": "integer"}, "description": "ids of courses that must come first"},
		"days": map[string]any{"type": "array", "description": "the day plan in order", "items": mcpObj(map[string]any{
			"title":               mcpStr("day title"),
			"objectives":          map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
			"lab":                 map[string]any{"type": "string", "enum": []string{"terminal", "concept"}},
			"estimated_minutes":   mcpNum("minutes (optional)"),
			"concepts_introduced": map[string]any{"type": "array", "items": mcpObj(map[string]any{"id": mcpStr("subject.name, for example oracle.select"), "name": mcpStr("name"), "description": mcpStr("one line")}, "id", "name")},
			"concepts_reinforced": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
		}, "title")}}, "subject", "title", "goal", "days")},
	{"set_course", "Show or hide a course for learners, or mark it manual (the autopilot then never writes or rewrites its days).", mcpObj(map[string]any{
		"course": mcpStr("course id or slug"), "visible": map[string]any{"type": "boolean"}, "manual": map[string]any{"type": "boolean"}}, "course")},
	{"rewrite_day", "Queue an AI rewrite of a day with your instructions (about $0.05). A live day stays live until the rewrite passes.", mcpObj(map[string]any{
		"day_id": mcpNum("day id"), "note": mcpStr("what to change, in plain words")}, "day_id", "note")},
	{"rewrite_course", "Queue AI rewrites of every written day of a course, in order, with one note (about $0.05 per day).", mcpObj(map[string]any{
		"course": mcpStr("course id or slug"), "note": mcpStr("what to change, in plain words")}, "course", "note")},
	{"create_course", "Make a course from one plain request. The AI picks the subject, level and length, adds any missing courses that must come first, then plans and writes them.", mcpObj(map[string]any{
		"prompt": mcpStr("what learners should learn, for example: Oracle DB links for beginners"), "subject": mcpStr("subject id (optional, else the AI picks)")}, "prompt")},
	{"list_jobs", "Recent jobs with status, cost and last log line.", mcpObj(map[string]any{"limit": mcpNum("how many (default 15)")})},
	{"get_job", "One job with its full log.", mcpObj(map[string]any{"job_id": mcpNum("job id")}, "job_id")},
}

// mcpArgs decodes tool arguments into v.
func mcpArgs(raw json.RawMessage, v any) error {
	if err := json.Unmarshal(raw, v); err != nil {
		return fmt.Errorf("bad arguments: %v", err)
	}
	return nil
}

func (s *Server) mcpTool(ctx context.Context, name string, raw json.RawMessage) (any, error) {
	switch name {
	case "site_status":
		return s.mcpStatus(ctx)
	case "list_subjects":
		subs, err := s.Learn.Subjects(ctx, false)
		if err != nil {
			return nil, err
		}
		counts, _ := s.Learn.SubjectCounts(ctx)
		var out []map[string]any
		for _, x := range subs {
			c := counts[x.ID]
			out = append(out, map[string]any{"id": x.ID, "title": x.Title.Pick("en"), "status": x.Status, "pack": x.Pack, "practice": x.Practice,
				"courses": c.Courses, "published": c.Published, "ideas": c.Ideas})
		}
		return out, nil
	case "set_subject_status":
		var a struct{ Subject, Status string }
		if err := mcpArgs(raw, &a); err != nil {
			return nil, err
		}
		switch a.Status {
		case "draft", "building", "live", "archived":
		default:
			return nil, errors.New("status must be draft, building, live or archived")
		}
		tag, err := s.DB.Exec(ctx, `update subjects set status = $2 where id = $1`, a.Subject, a.Status)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() == 0 {
			return nil, errors.New("no such subject")
		}
		s.clearHomeCache()
		return "Subject " + a.Subject + " is now " + a.Status + ".", nil
	case "list_courses":
		var a struct{ Subject string }
		if err := mcpArgs(raw, &a); err != nil {
			return nil, err
		}
		return s.mcpCourses(ctx, a.Subject)
	case "get_course":
		var a struct{ Course string }
		if err := mcpArgs(raw, &a); err != nil {
			return nil, err
		}
		return s.mcpCourse(ctx, a.Course)
	case "get_day":
		var a struct {
			DayID int `json:"day_id"`
			Lang  string
		}
		if err := mcpArgs(raw, &a); err != nil {
			return nil, err
		}
		return s.mcpDay(ctx, a.DayID, a.Lang)
	case "check_day":
		var a struct {
			DayID    int             `json:"day_id"`
			Workbook json.RawMessage `json:"workbook"`
			Exercise string
		}
		if err := mcpArgs(raw, &a); err != nil {
			return nil, err
		}
		return s.mcpCheck(ctx, a.DayID, a.Workbook, a.Exercise)
	case "save_day":
		var a struct {
			DayID     int             `json:"day_id"`
			Workbook  json.RawMessage `json:"workbook"`
			Other     json.RawMessage `json:"workbook_other"`
			Publish   *bool           `json:"publish"`
			SkipCheck bool            `json:"skip_check"`
		}
		if err := mcpArgs(raw, &a); err != nil {
			return nil, err
		}
		return s.mcpSave(ctx, a.DayID, a.Workbook, a.Other, a.Publish, a.SkipCheck)
	case "new_course":
		var a mcpNewCourse
		if err := mcpArgs(raw, &a); err != nil {
			return nil, err
		}
		return s.mcpNewCourse(ctx, a)
	case "set_course":
		var a struct {
			Course  string `json:"course"`
			Visible *bool  `json:"visible"`
			Manual  *bool  `json:"manual"`
		}
		if err := mcpArgs(raw, &a); err != nil {
			return nil, err
		}
		c, err := s.mcpFindCourse(ctx, a.Course)
		if err != nil {
			return nil, err
		}
		if a.Visible != nil {
			if _, err := s.DB.Exec(ctx, `update courses set published = $2 where id = $1`, c.ID, *a.Visible); err != nil {
				return nil, err
			}
		}
		if a.Manual != nil {
			if _, err := s.DB.Exec(ctx, `update courses set settings = coalesce(settings, '{}'::jsonb) || jsonb_build_object('manual', $2::boolean) where id = $1`, c.ID, *a.Manual); err != nil {
				return nil, err
			}
		}
		s.clearHomeCache()
		return s.mcpCourse(ctx, strconv.Itoa(c.ID))
	case "rewrite_day":
		var a struct {
			DayID int `json:"day_id"`
			Note  string
		}
		if err := mcpArgs(raw, &a); err != nil {
			return nil, err
		}
		id, err := s.queueRewrite(ctx, a.DayID, a.Note)
		if err != nil {
			return nil, err
		}
		return fmt.Sprintf("Rewrite queued as job %d. Follow it with get_job.", id), nil
	case "rewrite_course":
		var a struct{ Course, Note string }
		if err := mcpArgs(raw, &a); err != nil {
			return nil, err
		}
		c, err := s.mcpFindCourse(ctx, a.Course)
		if err != nil {
			return nil, err
		}
		rows, err := s.DB.Query(ctx, `select id from course_days where course_id = $1 and workbook is not null order by day`, c.ID)
		if err != nil {
			return nil, err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[int])
		if err != nil {
			return nil, err
		}
		var jobsQ []int
		for _, id := range ids {
			j, err := s.queueRewrite(ctx, id, a.Note)
			if err != nil {
				return nil, fmt.Errorf("day %d: %v (queued so far: %v)", id, err, jobsQ)
			}
			jobsQ = append(jobsQ, j)
		}
		return map[string]any{"queued_jobs": jobsQ, "days": len(ids)}, nil
	case "create_course":
		var a struct{ Prompt, Subject string }
		if err := mcpArgs(raw, &a); err != nil {
			return nil, err
		}
		a.Prompt = strings.TrimSpace(a.Prompt)
		if len(a.Prompt) < 5 || len(a.Prompt) > 1000 {
			return nil, errors.New("prompt: 5 to 1000 characters")
		}
		id, err := s.Jobs.Enqueue(ctx, jobs.CreateFromPrompt, map[string]any{"prompt": a.Prompt, "subjectId": a.Subject, "by": s.firstAdminID(ctx)}, s.firstAdminID(ctx))
		if err != nil {
			return nil, err
		}
		return fmt.Sprintf("Queued as job %d. The AI picks the subject and the courses that must come first, then plans and writes them. Follow it with get_job.", id), nil
	case "list_jobs":
		var a struct{ Limit int }
		if err := mcpArgs(raw, &a); err != nil {
			return nil, err
		}
		if a.Limit <= 0 || a.Limit > 100 {
			a.Limit = 15
		}
		list, err := ai.RecentJobs(ctx, s.DB, nil, nil, a.Limit)
		if err != nil {
			return nil, err
		}
		var out []map[string]any
		for _, j := range list {
			last := ""
			if n := len(j.Log); n > 0 {
				last = j.Log[n-1]
			}
			out = append(out, map[string]any{"id": j.ID, "type": j.Type, "status": j.Status, "payload": j.Payload, "cost": j.Cost,
				"created": j.CreatedAt.Format(time.RFC3339), "last_log": last, "error": j.Error})
		}
		return out, nil
	case "get_job":
		var a struct {
			JobID int `json:"job_id"`
		}
		if err := mcpArgs(raw, &a); err != nil {
			return nil, err
		}
		var typ, status string
		var payload, result json.RawMessage
		var logs []string
		var errS *string
		err := s.DB.QueryRow(ctx, `select type, status, payload, coalesce(result, 'null'::jsonb), log, error from jobs where id = $1`, a.JobID).
			Scan(&typ, &status, &payload, &result, &logs, &errS)
		if err != nil {
			return nil, errors.New("no such job")
		}
		return map[string]any{"id": a.JobID, "type": typ, "status": status, "payload": payload, "result": result, "log": logs, "error": errS}, nil
	}
	if out, ok, err := s.mcpAdminTool(ctx, name, raw); ok {
		return out, err
	}
	return nil, errors.New("unknown tool: " + name)
}

// firstAdminID is the user jobs from MCP are filed under ("" if none).
func (s *Server) firstAdminID(ctx context.Context) string {
	for _, e := range s.Cfg.AdminEmails {
		var id string
		if s.DB.QueryRow(ctx, `select id from users where lower(email) = lower($1)`, e).Scan(&id) == nil {
			return id
		}
	}
	return ""
}

func (s *Server) mcpStatus(ctx context.Context) (any, error) {
	out := map[string]any{}
	var busy, queued int
	_ = s.DB.QueryRow(ctx, `select count(*) filter (where status = 'running')::int, count(*) filter (where status = 'queued')::int from jobs`).Scan(&busy, &queued)
	out["jobs_running"], out["jobs_queued"] = busy, queued
	var day, month float64
	_ = s.DB.QueryRow(ctx, `select coalesce(sum(cost_usd) filter (where created_at > now() - interval '24 hours'),0)::float8,
		coalesce(sum(cost_usd) filter (where created_at > now() - interval '30 days'),0)::float8 from ai_calls`).Scan(&day, &month)
	out["ai_usd_24h"], out["ai_usd_30d"] = day, month
	var raw []byte
	if s.DB.QueryRow(ctx, `select value from settings where key = 'autopilot'`).Scan(&raw) == nil {
		out["autopilot"] = json.RawMessage(raw)
	}
	var courses, days, review int
	_ = s.DB.QueryRow(ctx, `select (select count(*) from courses)::int, (select count(*) from course_days where status = 'published')::int,
		(select count(*) from course_days where status in ('needs_review','failed'))::int`).Scan(&courses, &days, &review)
	out["courses"], out["published_days"], out["days_to_review"] = courses, days, review
	out["lab"] = s.AI != nil
	return out, nil
}

func (s *Server) mcpFindCourse(ctx context.Context, ref string) (*learn.Course, error) {
	ref = strings.TrimSpace(ref)
	var c *learn.Course
	var err error
	if id, e := strconv.Atoi(ref); e == nil {
		var slug string
		if s.DB.QueryRow(ctx, `select slug from courses where id = $1`, id).Scan(&slug) == nil {
			ref = slug
		}
	}
	c, err = s.Learn.CourseBySlug(ctx, ref)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, errors.New("no such course: " + ref)
	}
	return c, nil
}

func (s *Server) mcpCourses(ctx context.Context, subject string) (any, error) {
	rows, err := s.DB.Query(ctx, `select c.id, c.slug, coalesce(nullif(c.title->>'en',''), c.title->>'ka', ''), c.subject_id, c.status, c.published,
		c.brief->>'level', c.prereq_course_ids, c.position,
		(select count(*) from course_days d where d.course_id = c.id)::int,
		(select count(*) from course_days d where d.course_id = c.id and d.status = 'published')::int,
		(select count(*) from course_days d where d.course_id = c.id and d.status in ('needs_review','failed'))::int
		from courses c where ($1 = '' or c.subject_id = $1) order by c.subject_id, c.position, c.id`, subject)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var id, pos, total, pub, bad int
		var slug, title, sub, status string
		var level *string
		var published bool
		var pre []int
		if err := rows.Scan(&id, &slug, &title, &sub, &status, &published, &level, &pre, &pos, &total, &pub, &bad); err != nil {
			return nil, err
		}
		lv := ""
		if level != nil {
			lv = *level
		}
		out = append(out, map[string]any{"id": id, "slug": slug, "title": title, "subject": sub, "status": status, "visible": published,
			"level": lv, "prereqs": pre, "position": pos, "days": total, "published_days": pub, "days_to_review": bad})
	}
	return out, rows.Err()
}

// exerciseKinds says per exercise if it is a query task, a check script, or uses files.
func exerciseKinds(wb *workbook.Workbook) []map[string]any {
	var out []map[string]any
	for _, e := range wb.Exercises() {
		k := "check"
		if e.Query != "" {
			k = "query"
		}
		m := map[string]any{"id": e.ID, "kind": k, "task": cut(e.Task, 160)}
		if t := strings.ToLower(e.Task); strings.Contains(t, "answers/") || strings.Contains(t, "sqlplus") || strings.Contains(t, "spool") || strings.Contains(t, ".txt") {
			m["warning"] = "task mentions files, ~/answers or sqlplus"
		}
		out = append(out, m)
	}
	return out
}

func (s *Server) mcpCourse(ctx context.Context, ref string) (any, error) {
	c, err := s.mcpFindCourse(ctx, ref)
	if err != nil {
		return nil, err
	}
	var plan json.RawMessage
	_ = s.DB.QueryRow(ctx, `select coalesce(plan, 'null'::jsonb) from courses where id = $1`, c.ID).Scan(&plan)
	rows, err := s.DB.Query(ctx, `select id, day, status, coalesce(plan->>'title',''), coalesce(workbook, '{}'::jsonb), coalesce(note,''), coalesce(verification, 'null'::jsonb), version
		from course_days where course_id = $1 order by day`, c.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var days []map[string]any
	for rows.Next() {
		var id, day, ver int
		var status, title, note string
		var wbs map[string]json.RawMessage
		var verif json.RawMessage
		if err := rows.Scan(&id, &day, &status, &title, &wbs, &note, &verif, &ver); err != nil {
			return nil, err
		}
		m := map[string]any{"id": id, "day": day, "status": status, "title": title, "version": ver}
		if note != "" {
			m["note"] = note
		}
		if ai.IsFlagged(verif) {
			m["recheck_failed"] = true
		}
		if raw, ok := wbs[c.PrimaryLang]; ok {
			if wb, err := workbook.Parse(raw); err == nil {
				m["exercises"] = exerciseKinds(wb)
			}
		}
		days = append(days, m)
	}
	return map[string]any{"id": c.ID, "slug": c.Slug, "title": c.Title, "summary": c.Summary, "subject": c.SubjectID, "status": c.Status,
		"visible": c.Published, "primary_lang": c.PrimaryLang, "brief": c.Brief, "prereqs": c.PrereqIDs, "settings": c.Settings,
		"url": "/c/" + c.Slug, "plan": plan, "days": days}, rows.Err()
}

func (s *Server) mcpDay(ctx context.Context, id int, lang string) (any, error) {
	d, err := s.loadEditDay(ctx, id)
	if err != nil {
		return nil, err
	}
	if d == nil {
		return nil, errors.New("no such day")
	}
	if lang != "en" && lang != "ka" {
		lang = d.Primary
	}
	out := map[string]any{"id": d.ID, "course_id": d.CourseID, "course": d.CourseName, "day": d.Day, "status": d.Status, "version": d.Version,
		"primary_lang": d.Primary, "lang": lang, "plan": d.Plan, "busy": s.dayBusy(ctx, d), "url": fmt.Sprintf("/c/%s/day/%d", d.Slug, d.Day)}
	var langs []string
	for l, raw := range d.Workbook {
		if string(raw) != "null" {
			langs = append(langs, l)
		}
	}
	out["languages"] = langs
	if raw, ok := d.Workbook[lang]; ok {
		out["workbook"] = raw
	}
	if string(d.Verification) != "null" {
		out["verification"] = d.Verification
	}
	return out, nil
}

func (s *Server) mcpCheck(ctx context.Context, id int, wb json.RawMessage, only string) (any, error) {
	if s.AI == nil {
		return nil, errors.New("the lab is not running on this server")
	}
	d, err := s.loadEditDay(ctx, id)
	if err != nil {
		return nil, err
	}
	if d == nil {
		return nil, errors.New("no such day")
	}
	if len(wb) == 0 || string(wb) == "null" {
		wb = d.Workbook[d.Primary]
	}
	if len(wb) == 0 {
		return nil, errors.New("this day has no workbook yet")
	}
	return s.AI.CheckWorkbook(ctx, d.CourseID, wb, only)
}

// sameShape: two workbooks have the same sections and exercises, so the
// prose of one language can be laid over the other.
func sameShape(a, b *workbook.Workbook) bool {
	if len(a.Sections) != len(b.Sections) || (a.Challenge == nil) != (b.Challenge == nil) {
		return false
	}
	for i := range a.Sections {
		x, y := a.Sections[i], b.Sections[i]
		if x.Type != y.Type || x.ID != y.ID || len(x.Hints) != len(y.Hints) || len(x.Options) != len(y.Options) || len(x.Rows) != len(y.Rows) {
			return false
		}
	}
	return true
}

func (s *Server) mcpSave(ctx context.Context, id int, raw, otherRaw json.RawMessage, publish *bool, skipCheck bool) (any, error) {
	d, err := s.loadEditDay(ctx, id)
	if err != nil {
		return nil, err
	}
	if d == nil {
		return nil, errors.New("no such day")
	}
	if s.dayBusy(ctx, d) {
		return nil, errors.New("the AI is working on this day; try again when it is done")
	}
	a, err := parseWB(raw, d.Primary)
	if err != nil {
		return nil, err
	}
	a.Day = d.Day
	a = ai.Plain(a)
	seen := map[string]bool{}
	for _, e := range a.Exercises() {
		if seen[e.ID] {
			return nil, errors.New("two exercises have the same id: " + e.ID)
		}
		seen[e.ID] = true
	}
	var check *ai.Check
	if !skipCheck {
		if s.AI == nil {
			return nil, errors.New("the lab is not running here; pass skip_check to save anyway")
		}
		b, _ := json.Marshal(a)
		check, err = s.AI.CheckWorkbook(ctx, d.CourseID, b, "")
		if err != nil {
			return nil, err
		}
		if !check.OK {
			return map[string]any{"saved": false, "why": "the lab check failed; fix these and try again", "check": check}, nil
		}
		// Show the real example outputs from this run.
		for i, o := range check.Outputs {
			if o != nil && i < len(a.Sections) && a.Sections[i].Type == "example" {
				a.Sections[i].Output = o
			}
		}
	}
	other := "ka"
	if d.Primary == "ka" {
		other = "en"
	}
	out := map[string]*workbook.Workbook{d.Primary: a}
	translate := false
	if len(otherRaw) > 0 && string(otherRaw) != "null" {
		// The other language from the caller: its prose over this structure.
		o, err := parseWB(otherRaw, "workbook_other")
		if err != nil {
			return nil, err
		}
		if !sameShape(a, o) {
			return nil, errors.New("workbook_other must have the same sections, ids, hints, options and rows as workbook")
		}
		merged, err := workbook.WithProse(*a, o.Prose())
		if err != nil {
			return nil, fmt.Errorf("workbook_other: %v", err)
		}
		merged.FillQueries()
		out[other] = ai.Plain(&merged)
	} else if oraw, ok := d.Workbook[other]; ok && string(oraw) != "null" {
		if old, err := workbook.Parse(oraw); err == nil && sameShape(a, old) {
			if merged, err := workbook.WithProse(*a, old.Prose()); err == nil {
				merged.FillQueries()
				out[other] = ai.Plain(&merged)
			} else {
				translate = true
			}
		} else {
			translate = true
		}
	} else {
		translate = true // a new day: the site AI translates it
	}
	pub := check != nil && check.OK
	if publish != nil {
		pub = *publish
	}
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if len(d.Workbook) > 0 {
		if _, err := tx.Exec(ctx, `insert into day_versions (day_id, version, workbook, source) values ($1, $2, $3, 'manual')`, d.ID, d.Version, d.Workbook); err != nil {
			return nil, err
		}
	}
	var ver any
	if check != nil {
		ver = check
	}
	if _, err := tx.Exec(ctx, `update course_days set workbook = $2, summary = $3, version = $4,
		verification = coalesce($5::jsonb, verification), verified_with = case when $5::jsonb is null then verified_with else $6 end,
		status = case when $7 then 'published' else status end, updated_at = now() where id = $1`,
		d.ID, out, a.Summary, d.Version+1, ver, ai.VerifyVersion, pub); err != nil {
		return nil, err
	}
	if pub {
		if _, err := tx.Exec(ctx, `update courses set published = true,
			status = case when status in ('draft', 'planning', 'planned') then 'approved' else status end where id = $1`, d.CourseID); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	// Memory: later days and courses build on what this day teaches.
	var subject string
	_ = s.DB.QueryRow(ctx, `select subject_id from courses where id = $1`, d.CourseID).Scan(&subject)
	var plan ai.DayPlan
	if b, err := json.Marshal(d.Plan); err == nil {
		_ = json.Unmarshal(b, &plan)
	}
	if err := (ai.Deps{DB: s.DB}).RecordConcepts(ctx, d.ID, subject, plan, a); err != nil {
		return nil, fmt.Errorf("saved, but the concepts were not recorded: %v", err)
	}
	s.clearHomeCache()
	res := map[string]any{"saved": true, "version": d.Version + 1, "published": pub}
	if translate {
		if j, err := s.Jobs.Enqueue(ctx, jobs.TranslateDay, map[string]any{"dayId": d.ID}, s.firstAdminID(ctx)); err == nil {
			res["translate_job"] = j
			res["note"] = "the structure changed, so the other language is being re-translated"
		}
	}
	return res, nil
}

// queueRewrite queues an AI rewrite of one day with a note. A published day
// is flagged first, so WriteDay keeps it live until the rewrite passes.
func (s *Server) queueRewrite(ctx context.Context, dayID int, note string) (int, error) {
	note = strings.TrimSpace(note)
	if len(note) > 2000 {
		note = note[:2000]
	}
	d, err := s.loadEditDay(ctx, dayID)
	if err != nil {
		return 0, err
	}
	if d == nil {
		return 0, errors.New("no such day")
	}
	if s.dayBusy(ctx, d) {
		return 0, errors.New("a job already works on this day")
	}
	_, err = s.DB.Exec(ctx, `update course_days set note = nullif($2, ''),
		verification = case when status = 'published' and workbook is not null
			then jsonb_set(coalesce(nullif(verification, 'null'::jsonb), '{}'::jsonb), '{recheck}', 'true'::jsonb) else verification end,
		status = case when status = 'published' and workbook is not null then status else 'queued' end
		where id = $1`, dayID, note)
	if err != nil {
		return 0, err
	}
	return s.Jobs.Enqueue(ctx, jobs.WriteDay, map[string]any{"dayId": dayID}, s.firstAdminID(ctx))
}

type mcpNewCourse struct {
	Subject      string       `json:"subject"`
	Title        string       `json:"title"`
	TitleOther   string       `json:"title_other"`
	Goal         string       `json:"goal"`
	Level        string       `json:"level"`
	Lang         string       `json:"lang"`
	Summary      string       `json:"summary"`
	SummaryOther string       `json:"summary_other"`
	Prereqs      []int        `json:"prereqs"`
	Days         []ai.DayPlan `json:"days"`
}

// mcpNewCourse stores a course and its day plan as given: no AI. The course is
// manual, so the autopilot leaves its days to save_day.
func (s *Server) mcpNewCourse(ctx context.Context, a mcpNewCourse) (any, error) {
	a.Title, a.Goal = strings.TrimSpace(a.Title), strings.TrimSpace(a.Goal)
	if a.Title == "" || a.Goal == "" {
		return nil, errors.New("title and goal are needed")
	}
	if len(a.Days) == 0 || len(a.Days) > 30 {
		return nil, errors.New("give 1 to 30 days")
	}
	var known bool
	if err := s.DB.QueryRow(ctx, `select exists (select 1 from subjects where id = $1)`, a.Subject).Scan(&known); err != nil || !known {
		return nil, fmt.Errorf("no such subject: %q", a.Subject)
	}
	for _, p := range a.Prereqs {
		var ok bool
		if err := s.DB.QueryRow(ctx, `select exists (select 1 from courses where id = $1)`, p).Scan(&ok); err != nil || !ok {
			return nil, fmt.Errorf("no such prerequisite course: %d", p)
		}
	}
	level := a.Level
	if level != "intermediate" && level != "advanced" {
		level = "beginner"
	}
	lang := a.Lang
	if lang != "ka" && lang != "en" {
		lang = "ka"
		var raw []byte
		if s.DB.QueryRow(ctx, `select value from settings where key = 'autopilot'`).Scan(&raw) == nil {
			var v map[string]any
			if json.Unmarshal(raw, &v) == nil && v["primaryLang"] == "en" {
				lang = "en"
			}
		}
	}
	other := "en"
	if lang == "en" {
		other = "ka"
	}
	id, err := ai.CreateCourse(ctx, s.DB, ai.NewCourse{Title: ai.Undash(a.Title), Goal: ai.Undash(a.Goal), Level: level, Days: len(a.Days),
		PrimaryLang: lang, Release: "all", Translate: true, Prereqs: a.Prereqs, SubjectID: a.Subject})
	if err != nil {
		return nil, err
	}
	title := map[string]string{lang: ai.Undash(a.Title)}
	if t := strings.TrimSpace(a.TitleOther); t != "" {
		title[other] = ai.Undash(t)
	}
	summary := map[string]string{}
	if t := strings.TrimSpace(a.Summary); t != "" {
		summary[lang] = ai.Undash(t)
	}
	if t := strings.TrimSpace(a.SummaryOther); t != "" {
		summary[other] = ai.Undash(t)
	}
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `update courses set title = $2, summary = $3, status = 'approved',
		settings = coalesce(settings, '{}'::jsonb) || '{"manual": true}'::jsonb where id = $1`, id, title, summary); err != nil {
		return nil, err
	}
	var dayIDs []int
	for i, d := range a.Days {
		d.Day = i + 1
		d.Title = ai.Undash(strings.TrimSpace(d.Title))
		if d.Lab != "concept" {
			d.Lab = "terminal"
		}
		if d.EstimatedMinutes == 0 {
			d.EstimatedMinutes = 45
		}
		var did int
		if err := tx.QueryRow(ctx, `insert into course_days (course_id, day, plan, status) values ($1, $2, $3, 'planned') returning id`, id, d.Day, d).Scan(&did); err != nil {
			return nil, err
		}
		dayIDs = append(dayIDs, did)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	var slug string
	_ = s.DB.QueryRow(ctx, `select slug from courses where id = $1`, id).Scan(&slug)
	return map[string]any{"id": id, "slug": slug, "primary_lang": lang, "day_ids": dayIDs, "manual": true,
		"next": "write each day with save_day (workbook plus workbook_other); a day that passes the lab check is published"}, nil
}

// clearHomeCache drops the cached home numbers after a catalog change.
func (s *Server) clearHomeCache() {
	homeCache.mu.Lock()
	homeCache.m = nil
	homeCache.mu.Unlock()
}
