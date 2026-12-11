package web

// MCP tools for the whole admin: read any page as the admin, run any admin
// form action, and typed tools for the autopilot, jobs, ideas and AI spend.
// Admin actions run in-process through the same handlers the admin UI uses.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

func init() {
	mcpTools = append(mcpTools,
		mcpTool{"page", "Read any page of the site as the admin (for example /admin, /admin/courses/19, /admin/users, /admin/ai, /c/slug/day/1). Returns the page as text, its forms (action, fields, current values, options) and its links. Use the forms to see what admin_action can do.", mcpObj(map[string]any{
			"path": mcpStr("path with optional query, for example /admin/courses/19 or /c/joining-tables?lang=en")}, "path")},
		mcpTool{"admin_action", "Run any admin action as the admin: a POST to an /admin path with form fields, exactly like pressing a button in the admin UI (course settings, publish, approve, delete, add or move days, subjects, casts, users, coins, certificates, reports, AI routes, tutor limits, path order). Find the action and its fields with page first. Returns the result message or the error.", mcpObj(map[string]any{
			"path": mcpStr("form action, for example /admin/courses/19/publish"),
			"form": map[string]any{"type": "object", "description": "form fields: values are strings, numbers, booleans (true sends \"on\") or arrays for repeated fields"},
			"json": map[string]any{"type": "object", "description": "send this JSON body instead of a form (for /admin/api/* endpoints)"}}, "path")},
		mcpTool{"autopilot", "Read the autopilot (settings, spend, next tick, newest log lines) and change it: turn it on or off, change settings, or run one step now.", mcpObj(map[string]any{
			"enabled":  map[string]any{"type": "boolean", "description": "turn on or off"},
			"settings": map[string]any{"type": "object", "description": "settings to change: dailyBudgetUsd, tickMinutes, maxCourses, minDays, maxDays, primaryLang (ka|en), release (all|on_complete|daily), translate, autoPublish"},
			"run_now":  map[string]any{"type": "boolean", "description": "run one autopilot step now (may start AI work)"},
			"log":      mcpNum("how many log lines to return (default 15)")})},
		mcpTool{"cancel_job", "Stop a queued or running job.", mcpObj(map[string]any{"job_id": mcpNum("job id")}, "job_id")},
		mcpTool{"list_ideas", "Course ideas (suggestions) with level, days, prerequisites and whether they are used or rejected.", mcpObj(map[string]any{
			"subject": mcpStr("only this subject (optional)"), "all": map[string]any{"type": "boolean", "description": "include used and rejected ideas"}})},
		mcpTool{"ai_spend", "AI spend and tokens per day, per label, per purpose and per model.", mcpObj(map[string]any{"days": mcpNum("how many days back (default 7, at most 90)")})},
	)
}

func (s *Server) mcpAdminTool(ctx context.Context, name string, raw json.RawMessage) (any, bool, error) {
	switch name {
	case "page":
		var a struct{ Path string }
		if err := mcpArgs(raw, &a); err != nil {
			return nil, true, err
		}
		out, err := s.mcpPage(ctx, a.Path)
		return out, true, err
	case "admin_action":
		var a struct {
			Path string
			Form map[string]any
			JSON json.RawMessage `json:"json"`
		}
		if err := mcpArgs(raw, &a); err != nil {
			return nil, true, err
		}
		out, err := s.mcpAction(ctx, a.Path, a.Form, a.JSON)
		return out, true, err
	case "autopilot":
		var a struct {
			Enabled  *bool          `json:"enabled"`
			Settings map[string]any `json:"settings"`
			RunNow   bool           `json:"run_now"`
			Log      int            `json:"log"`
		}
		if err := mcpArgs(raw, &a); err != nil {
			return nil, true, err
		}
		out, err := s.mcpAutopilot(ctx, a.Enabled, a.Settings, a.RunNow, a.Log)
		return out, true, err
	case "cancel_job":
		var a struct {
			JobID int `json:"job_id"`
		}
		if err := mcpArgs(raw, &a); err != nil {
			return nil, true, err
		}
		tag, err := s.DB.Exec(ctx, `update jobs set status = 'cancelled' where id = $1 and status in ('queued', 'running')`, a.JobID)
		if err != nil {
			return nil, true, err
		}
		if tag.RowsAffected() == 0 {
			return nil, true, errors.New("no queued or running job with that id")
		}
		return map[string]any{"cancelled": a.JobID}, true, nil
	case "list_ideas":
		var a struct {
			Subject string
			All     bool
		}
		if err := mcpArgs(raw, &a); err != nil {
			return nil, true, err
		}
		out, err := s.mcpIdeas(ctx, a.Subject, a.All)
		return out, true, err
	case "ai_spend":
		var a struct{ Days int }
		if err := mcpArgs(raw, &a); err != nil {
			return nil, true, err
		}
		out, err := s.mcpSpend(ctx, a.Days)
		return out, true, err
	}
	return nil, false, nil
}

// mcpAsAdmin runs a request through the site's handlers as the first admin.
func (s *Server) mcpAsAdmin(ctx context.Context, method, path string, body []byte, ctype string) (*httptest.ResponseRecorder, error) {
	if !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") {
		return nil, errors.New("path must start with /")
	}
	for _, p := range []string{"/mcp", "/auth", "/vm/", "/lab/"} {
		if strings.HasPrefix(path, p) {
			return nil, fmt.Errorf("%s is not reachable through MCP", p)
		}
	}
	id := s.firstAdminID(ctx)
	if id == "" {
		return nil, errors.New("no admin user: sign in once with an ADMIN_EMAILS address")
	}
	u, err := s.Auth.UserByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if !u.IsAdmin() {
		return nil, errors.New("the ADMIN_EMAILS user is not an admin yet")
	}
	req, err := http.NewRequestWithContext(context.WithValue(ctx, userKey, u), method, path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	if o, err := url.Parse(s.Cfg.Origin); err == nil && o.Host != "" {
		req.Host = o.Host
	}
	req.Header.Set("Origin", s.Cfg.Origin)
	req.Header.Set("Accept", "text/html,application/json")
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	rec := httptest.NewRecorder()
	if r2, ok := s.langPath(rec, req); ok {
		s.mux.ServeHTTP(rec, r2)
	}
	return rec, nil
}

func (s *Server) mcpPage(ctx context.Context, path string) (any, error) {
	rec, err := s.mcpAsAdmin(ctx, http.MethodGet, path, nil, "")
	if err != nil {
		return nil, err
	}
	out := map[string]any{"status": rec.Code}
	if loc := rec.Header().Get("Location"); loc != "" {
		out["redirect"] = loc
	}
	b := rec.Body.Bytes()
	if strings.Contains(rec.Header().Get("Content-Type"), "json") {
		out["json"] = json.RawMessage(b)
		return out, nil
	}
	page := string(b)
	out["text"] = cutText(pageText(page), 30000)
	out["forms"] = pageForms(page, 80)
	out["links"] = pageLinks(page, 150)
	return out, nil
}

func (s *Server) mcpAction(ctx context.Context, path string, form map[string]any, js json.RawMessage) (any, error) {
	if !strings.HasPrefix(path, "/admin/") {
		return nil, errors.New("admin_action only posts to /admin/... paths")
	}
	if strings.HasPrefix(path, "/admin/ai/mcp-token") {
		return nil, errors.New("a new MCP token would cut off this connection; make it on /admin/ai in the browser")
	}
	var body []byte
	ctype := "application/x-www-form-urlencoded"
	if len(js) > 0 && string(js) != "null" {
		body, ctype = js, "application/json"
	} else {
		v := url.Values{}
		for k, x := range form {
			switch t := x.(type) {
			case []any:
				for _, e := range t {
					v.Add(k, formValue(e))
				}
			case bool:
				if t {
					v.Set(k, "on")
				}
			default:
				v.Set(k, formValue(t))
			}
		}
		body = []byte(v.Encode())
	}
	rec, err := s.mcpAsAdmin(ctx, http.MethodPost, path, body, ctype)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"status": rec.Code}
	if loc := rec.Header().Get("Location"); loc != "" {
		out["redirect"] = loc
		if u, err := url.Parse(loc); err == nil {
			if m := u.Query().Get("ok"); m != "" {
				out["message"] = m
			}
			if m := u.Query().Get("err"); m != "" {
				out["error"] = m
			}
		}
	}
	b := rec.Body.Bytes()
	switch {
	case strings.Contains(rec.Header().Get("Content-Type"), "json"):
		out["json"] = json.RawMessage(b)
	case rec.Code >= 300 && rec.Code < 400:
	case len(b) > 0:
		out["text"] = cutText(pageText(string(b)), 6000)
	}
	out["ok"] = rec.Code < 400 && out["error"] == nil
	return out, nil
}

func formValue(x any) string {
	switch t := x.(type) {
	case string:
		return t
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case nil:
		return ""
	default:
		b, _ := json.Marshal(t)
		return string(b)
	}
}

func (s *Server) mcpAutopilot(ctx context.Context, enabled *bool, set map[string]any, runNow bool, logN int) (any, error) {
	if s.Pilot == nil {
		return nil, errors.New("the autopilot is not running in this server")
	}
	status := func() (map[string]any, error) {
		st, err := s.Pilot.Status(ctx)
		if err != nil {
			return nil, err
		}
		b, _ := json.Marshal(st)
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		return m, nil
	}
	cur, err := status()
	if err != nil {
		return nil, err
	}
	res := map[string]any{}
	if len(set) > 0 {
		sets, _ := cur["settings"].(map[string]any)
		if sets == nil {
			sets = map[string]any{}
		}
		for k, v := range set {
			sets[k] = v
		}
		if enabled != nil {
			sets["enabled"] = *enabled
		}
		form := map[string]string{}
		for _, k := range []string{"dailyBudgetUsd", "tickMinutes", "maxCourses", "minDays", "maxDays", "primaryLang", "release"} {
			form[k] = formValue(sets[k])
		}
		b := func(k string) bool { v, _ := sets[k].(bool); return v }
		if err := s.Pilot.Save(ctx, form, b("enabled"), b("translate"), b("autoPublish")); err != nil {
			return nil, err
		}
	} else if enabled != nil {
		if err := s.Pilot.Toggle(ctx, *enabled); err != nil {
			return nil, err
		}
	}
	if runNow {
		msg, err := s.Pilot.RunNow(ctx)
		res["run_now"] = msg
		if err != nil {
			res["run_now_error"] = err.Error()
		}
	}
	if cur, err = status(); err != nil {
		return nil, err
	}
	if logN <= 0 {
		logN = 15
	}
	if l, ok := cur["log"].([]any); ok && len(l) > logN {
		cur["log"] = l[:logN]
	}
	for k, v := range res {
		cur[k] = v
	}
	return cur, nil
}

func (s *Server) mcpIdeas(ctx context.Context, subject string, all bool) (any, error) {
	rows, err := s.DB.Query(ctx, `select id, subject_id, title, goal, level, days, rationale, prereqs, used, rejected, coalesce(reject_reason, ''), created_at
		from course_ideas where ($1 = '' or subject_id = $1) and ($2 or (not used and not rejected)) order by id desc limit 200`, subject, all)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, days int
		var sub, title, goal, level, why, reason string
		var pre json.RawMessage
		var used, rejected bool
		var at any
		if err := rows.Scan(&id, &sub, &title, &goal, &level, &days, &why, &pre, &used, &rejected, &reason, &at); err != nil {
			return nil, err
		}
		m := map[string]any{"id": id, "subject": sub, "title": title, "goal": goal, "level": level, "days": days, "why": why, "prereqs": pre, "used": used, "rejected": rejected}
		if reason != "" {
			m["reject_reason"] = reason
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Server) mcpSpend(ctx context.Context, days int) (any, error) {
	if days <= 0 || days > 90 {
		days = 7
	}
	group := func(expr string, limit int) ([]map[string]any, error) {
		rows, err := s.DB.Query(ctx, `select `+expr+` as k, count(*)::int, coalesce(sum(cost_usd), 0)::float8, coalesce(sum(tokens_in), 0)::bigint, coalesce(sum(tokens_out), 0)::bigint
			from ai_calls where created_at > now() - make_interval(days => $1) group by 1 order by 3 desc limit `+strconv.Itoa(limit), days)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []map[string]any
		for rows.Next() {
			var k string
			var n int
			var usd float64
			var in, outT int64
			if err := rows.Scan(&k, &n, &usd, &in, &outT); err != nil {
				return nil, err
			}
			out = append(out, map[string]any{"key": k, "calls": n, "usd": float64(int(usd*10000)) / 10000, "tokens_in": in, "tokens_out": outT})
		}
		return out, rows.Err()
	}
	res := map[string]any{"days": days}
	for name, expr := range map[string]string{
		"per_day":     `to_char(created_at at time zone 'Asia/Tbilisi', 'YYYY-MM-DD')`,
		"per_label":   `regexp_replace(label, '[0-9]+', 'N', 'g')`,
		"per_purpose": `coalesce(nullif(purpose, ''), 'writer')`,
		"per_model":   `model`,
	} {
		g, err := group(expr, 40)
		if err != nil {
			return nil, err
		}
		if name == "per_day" {
			sort.Slice(g, func(i, j int) bool { return g[i]["key"].(string) > g[j]["key"].(string) })
		}
		res[name] = g
	}
	return res, nil
}

// ---------- reading pages ----------

var (
	reDrop   = regexp.MustCompile(`(?is)<(script|style|svg|template|noscript)\b.*?</(script|style|svg|template|noscript)>`)
	reHead   = regexp.MustCompile(`(?is)<head\b.*?</head>`)
	reBreak  = regexp.MustCompile(`(?i)<br\s*/?>|</(p|div|li|tr|h[1-6]|section|article|header|footer|summary|details|dialog|form|table|ul|ol|pre|label|nav|aside|main)>`)
	reCell   = regexp.MustCompile(`(?i)</(td|th)>`)
	reTag    = regexp.MustCompile(`(?s)<[^>]*>`)
	reSpaces = regexp.MustCompile(`[ \t\r\f\v]+`)
	reForm   = regexp.MustCompile(`(?is)<form\b([^>]*)>(.*?)</form>`)
	reAttr   = regexp.MustCompile(`([a-zA-Z_:][-a-zA-Z0-9_:.]*)(?:\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+)))?`)
	reInput  = regexp.MustCompile(`(?is)<input\b([^>]*)>`)
	reSelect = regexp.MustCompile(`(?is)<select\b([^>]*)>(.*?)</select>`)
	reOption = regexp.MustCompile(`(?is)<option\b([^>]*)>(.*?)</option>`)
	reArea   = regexp.MustCompile(`(?is)<textarea\b([^>]*)>(.*?)</textarea>`)
	reButton = regexp.MustCompile(`(?is)<button\b([^>]*)>(.*?)</button>`)
	reLink   = regexp.MustCompile(`(?is)<a\b([^>]*)>(.*?)</a>`)
	reLegend = regexp.MustCompile(`(?is)<(legend|h[1-6])\b[^>]*>(.*?)</(legend|h[1-6])>`)
)

func attrs(s string) map[string]string {
	m := map[string]string{}
	for _, a := range reAttr.FindAllStringSubmatch(s, -1) {
		v := a[2] + a[3] + a[4]
		m[strings.ToLower(a[1])] = html.UnescapeString(v)
	}
	return m
}

func inlineText(s string) string {
	s = reDrop.ReplaceAllString(s, " ")
	s = reTag.ReplaceAllString(s, " ")
	return strings.TrimSpace(reSpaces.ReplaceAllString(html.UnescapeString(s), " "))
}

func pageText(page string) string {
	s := reHead.ReplaceAllString(page, "")
	s = reDrop.ReplaceAllString(s, " ")
	s = reCell.ReplaceAllString(s, " | ")
	s = reBreak.ReplaceAllString(s, "\n")
	s = reTag.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)
	var lines []string
	for _, l := range strings.Split(s, "\n") {
		l = strings.TrimSpace(reSpaces.ReplaceAllString(l, " "))
		l = strings.Trim(l, "| ")
		if l != "" && (len(lines) == 0 || lines[len(lines)-1] != l) {
			lines = append(lines, l)
		}
	}
	return strings.Join(lines, "\n")
}

func cutText(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8Start(s[n]) {
		n--
	}
	return s[:n] + "\n…(cut)"
}

func utf8Start(b byte) bool { return b&0xC0 != 0x80 }

func pageForms(page string, max int) []map[string]any {
	page = reDrop.ReplaceAllString(page, " ")
	var out []map[string]any
	for _, f := range reForm.FindAllStringSubmatch(page, -1) {
		if len(out) >= max {
			break
		}
		fa := attrs(f[1])
		method := strings.ToUpper(fa["method"])
		if method == "" {
			method = "GET"
		}
		form := map[string]any{"action": fa["action"], "method": method}
		if c := fa["data-confirm"]; c != "" {
			form["confirm"] = c
		}
		if l := reLegend.FindStringSubmatch(f[2]); l != nil {
			form["title"] = inlineText(l[2])
		}
		var fields []map[string]any
		for _, in := range reInput.FindAllStringSubmatch(f[2], -1) {
			a := attrs(in[1])
			if a["name"] == "" {
				continue
			}
			typ := a["type"]
			if typ == "" {
				typ = "text"
			}
			fl := map[string]any{"name": a["name"], "type": typ}
			if v, ok := a["value"]; ok {
				fl["value"] = v
			}
			if _, ok := a["checked"]; ok {
				fl["checked"] = true
			}
			if p := a["placeholder"]; p != "" {
				fl["placeholder"] = p
			}
			fields = append(fields, fl)
		}
		for _, se := range reSelect.FindAllStringSubmatch(f[2], -1) {
			a := attrs(se[1])
			if a["name"] == "" {
				continue
			}
			var opts []string
			sel := ""
			for _, o := range reOption.FindAllStringSubmatch(se[2], -1) {
				oa := attrs(o[1])
				v, ok := oa["value"]
				if !ok {
					v = inlineText(o[2])
				}
				label := inlineText(o[2])
				if label != v && label != "" {
					opts = append(opts, v+" ("+label+")")
				} else {
					opts = append(opts, v)
				}
				if _, ok := oa["selected"]; ok {
					sel = v
				}
			}
			if len(opts) > 40 {
				opts = append(opts[:40], "…")
			}
			fields = append(fields, map[string]any{"name": a["name"], "type": "select", "value": sel, "options": opts})
		}
		for _, ta := range reArea.FindAllStringSubmatch(f[2], -1) {
			a := attrs(ta[1])
			if a["name"] == "" {
				continue
			}
			fields = append(fields, map[string]any{"name": a["name"], "type": "textarea", "value": cutText(html.UnescapeString(ta[2]), 2000)})
		}
		var buttons []map[string]any
		for _, b := range reButton.FindAllStringSubmatch(f[2], -1) {
			a := attrs(b[1])
			if a["type"] == "button" {
				continue
			}
			bt := map[string]any{"text": inlineText(b[2])}
			if a["name"] != "" {
				bt["name"], bt["value"] = a["name"], a["value"]
			}
			if a["formaction"] != "" {
				bt["formaction"] = a["formaction"]
			}
			buttons = append(buttons, bt)
		}
		if fields != nil {
			form["fields"] = fields
		}
		if buttons != nil {
			form["buttons"] = buttons
		}
		out = append(out, form)
	}
	return out
}

func pageLinks(page string, max int) []string {
	seen := map[string]bool{}
	var out []string
	for _, l := range reLink.FindAllStringSubmatch(page, -1) {
		h := attrs(l[1])["href"]
		if !strings.HasPrefix(h, "/") || strings.HasPrefix(h, "//") || seen[h] {
			continue
		}
		seen[h] = true
		t := inlineText(l[2])
		if len(t) > 60 {
			t = cutText(t, 60)
		}
		out = append(out, h+"  "+t)
		if len(out) >= max {
			break
		}
	}
	return out
}
