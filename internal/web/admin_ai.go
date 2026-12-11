package web

// /admin/ai: AI providers. The env provider (DeepSeek) always stays; the
// admin adds more (OpenAI compatible or Anthropic), picks which one writes
// courses and which answers learners, and tests each with a tiny call.
// Keys are write only: the page shows them masked, never in full.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/xenycx/learn-linux/internal/ai"
)

func (s *Server) adminAIRoutes() {
	m := s.mux
	m.HandleFunc("GET /admin/ai", s.admin(s.adminAI))
	m.HandleFunc("POST /admin/ai/mcp-token", s.admin(s.adminMCPToken))
	m.HandleFunc("POST /admin/ai/routes", s.admin(s.adminAIRoutesSave))
	m.HandleFunc("POST /admin/ai/providers", s.admin(s.adminAIProviderSave))
	m.HandleFunc("POST /admin/ai/providers/{id}", s.admin(s.adminAIProviderSave))
	m.HandleFunc("POST /admin/ai/providers/{id}/delete", s.admin(s.adminAIProviderDelete))
	m.HandleFunc("POST /admin/ai/providers/{id}/test", s.admin(s.adminAIProviderTest))
	m.HandleFunc("POST /admin/ai/models", s.admin(s.adminAIModels))
}

// aiTest is the last Test result of a provider, kept in memory.
type aiTest struct {
	OK  bool
	Ms  int64
	Msg string
	At  time.Time
}

var aiTests = struct {
	sync.Mutex
	m map[int]aiTest
}{m: map[int]aiTest{}}

type aiProviderRow struct {
	ai.Provider
	Test *aiTest
}

type aiSpendRow struct {
	Provider, Purpose string
	Calls, In, Out    int
	Cost              float64
}

func (s *Server) aiClient() *ai.Client {
	if s.AI != nil && s.AI.AI != nil {
		return s.AI.AI
	}
	return ai.NewClient(s.DB, s.Cfg)
}

func (s *Server) adminAI(w http.ResponseWriter, r *http.Request) { s.renderAI(w, r, "") }

// adminMCPToken makes a new MCP token (the old one stops working) and shows it once.
func (s *Server) adminMCPToken(w http.ResponseWriter, r *http.Request) {
	t, err := s.NewMCPToken(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	s.renderAI(w, r, t)
}

func (s *Server) renderAI(w http.ResponseWriter, r *http.Request, newToken string) {
	ctx := r.Context()
	list, err := ai.ListProviders(ctx, s.DB)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	routes, err := ai.LoadRoutes(ctx, s.DB)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	aiTests.Lock()
	row := func(p ai.Provider) aiProviderRow {
		x := aiProviderRow{Provider: p}
		if t, ok := aiTests.m[p.ID]; ok {
			x.Test = &t
		}
		return x
	}
	env := row(ai.EnvProvider(s.Cfg))
	var rows []aiProviderRow
	for _, p := range list {
		rows = append(rows, row(p))
	}
	aiTests.Unlock()

	var spend []aiSpendRow
	var total float64
	if q, err := s.DB.Query(ctx, `select provider, purpose, count(*)::int, coalesce(sum(tokens_in), 0)::int, coalesce(sum(tokens_out), 0)::int, coalesce(sum(cost_usd), 0)::float8
		from ai_calls where created_at > now() - interval '24 hours' group by 1, 2 order by 6 desc, 3 desc`); err == nil {
		for q.Next() {
			var x aiSpendRow
			if q.Scan(&x.Provider, &x.Purpose, &x.Calls, &x.In, &x.Out, &x.Cost) == nil {
				total += x.Cost
				spend = append(spend, x)
			}
		}
		q.Close()
	}
	qs := r.URL.Query()
	s.render(w, r, 200, "admin/ai", Page{Lang: "en", Title: "AI models · admin", Data: map[string]any{
		"Env": env, "Providers": rows, "Routes": routes, "Spend": spend, "Total": total, "Presets": ai.Presets,
		"Flash": qs.Get("done"), "Err": qs.Get("err"), "Fake": s.Cfg.AIFake,
		"MCPToken": newToken, "MCPSince": s.mcpTokenInfo(ctx), "MCPURL": strings.TrimRight(s.Cfg.Origin, "/") + "/mcp",
	}})
}

func aiBack(w http.ResponseWriter, r *http.Request, done, errMsg string) {
	v := url.Values{}
	if done != "" {
		v.Set("done", done)
	}
	if errMsg != "" {
		v.Set("err", errMsg)
	}
	to := "/admin/ai"
	if len(v) > 0 {
		to += "?" + v.Encode()
	}
	http.Redirect(w, r, to, http.StatusSeeOther)
}

// providerExists: 0 (env) or an id in the table.
func (s *Server) providerExists(ctx context.Context, id int) bool {
	if id == 0 {
		return true
	}
	var ok bool
	_ = s.DB.QueryRow(ctx, `select exists(select 1 from ai_providers where id = $1)`, id).Scan(&ok)
	return ok
}

func (s *Server) adminAIRoutesSave(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	wr, _ := strconv.Atoi(r.FormValue("writer"))
	tu, _ := strconv.Atoi(r.FormValue("tutor"))
	if !s.providerExists(ctx, wr) || !s.providerExists(ctx, tu) {
		aiBack(w, r, "", "That provider no longer exists.")
		return
	}
	if err := ai.SaveRoutes(ctx, s.DB, ai.Routes{Writer: wr, Tutor: tu}); err != nil {
		s.fail(w, r, err)
		return
	}
	aiBack(w, r, "Picks saved. New calls use them now.", "")
}

func price(r *http.Request, k string) (float64, error) {
	v := strings.TrimSpace(r.FormValue(k))
	if v == "" {
		return 0, nil
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || f < 0 || f > 10000 {
		return 0, errors.New("Prices must be numbers of 0 or more (USD per 1M tokens).")
	}
	return f, nil
}

// adminAIProviderSave adds a provider (no id) or edits one. On edit a blank
// key keeps the old key.
func (s *Server) adminAIProviderSave(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := 0
	if v := r.PathValue("id"); v != "" {
		id, _ = strconv.Atoi(v)
		if id <= 0 {
			aiBack(w, r, "", "The built-in provider is set in env, not here.")
			return
		}
	}
	name := strings.TrimSpace(r.FormValue("name"))
	kind := r.FormValue("kind")
	base := strings.TrimRight(strings.TrimSpace(r.FormValue("base_url")), "/")
	model := strings.TrimSpace(r.FormValue("model"))
	key := strings.TrimSpace(r.FormValue("api_key"))
	pin, e1 := price(r, "price_in")
	pca, e2 := price(r, "price_cached")
	pout, e3 := price(r, "price_out")
	switch {
	case name == "" || len(name) > 60:
		aiBack(w, r, "", "Give the provider a name (up to 60 characters).")
		return
	case kind != "openai" && kind != "anthropic":
		aiBack(w, r, "", "Kind must be OpenAI compatible or Anthropic.")
		return
	case model == "" || len(model) > 100:
		aiBack(w, r, "", "Give the model id, for example claude-sonnet-5-5.")
		return
	case base != "" && !strings.HasPrefix(base, "https://") && !strings.HasPrefix(base, "http://"):
		aiBack(w, r, "", "Base URL must start with https:// (or leave it blank).")
		return
	case e1 != nil || e2 != nil || e3 != nil:
		aiBack(w, r, "", "Prices must be numbers of 0 or more (USD per 1M tokens).")
		return
	case id == 0 && key == "":
		aiBack(w, r, "", "A new provider needs an API key.")
		return
	}
	var err error
	if id == 0 {
		_, err = s.DB.Exec(ctx, `insert into ai_providers (name, kind, base_url, model, api_key, price_in, price_cached, price_out)
			values ($1, $2, $3, $4, $5, $6, $7, $8)`, name, kind, base, model, key, pin, pca, pout)
	} else {
		var tag interface{ RowsAffected() int64 }
		tag, err = s.DB.Exec(ctx, `update ai_providers set name = $2, kind = $3, base_url = $4, model = $5,
			api_key = case when $6 = '' then api_key else $6 end, price_in = $7, price_cached = $8, price_out = $9 where id = $1`,
			id, name, kind, base, model, key, pin, pca, pout)
		if err == nil && tag.RowsAffected() == 0 {
			aiBack(w, r, "", "That provider no longer exists.")
			return
		}
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	ai.InvalidateProviders()
	if id == 0 {
		aiBack(w, r, "Provider added: "+name+". Test it, then pick it below.", "")
		return
	}
	aiTests.Lock()
	delete(aiTests.m, id)
	aiTests.Unlock()
	aiBack(w, r, "Provider saved: "+name+".", "")
}

func (s *Server) adminAIProviderDelete(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, _ := strconv.Atoi(r.PathValue("id"))
	if id <= 0 {
		aiBack(w, r, "", "The built-in provider can't be deleted.")
		return
	}
	routes, err := ai.LoadRoutes(ctx, s.DB)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var name string
	if err := s.DB.QueryRow(ctx, `delete from ai_providers where id = $1 returning name`, id).Scan(&name); err != nil {
		aiBack(w, r, "", "That provider no longer exists.")
		return
	}
	msg := "Provider deleted: " + name + "."
	if routes.Writer == id || routes.Tutor == id {
		if routes.Writer == id {
			routes.Writer = 0
		}
		if routes.Tutor == id {
			routes.Tutor = 0
		}
		if err := ai.SaveRoutes(ctx, s.DB, routes); err != nil {
			s.fail(w, r, err)
			return
		}
		msg += " Its picks went back to the env provider."
	}
	ai.InvalidateProviders()
	aiTests.Lock()
	delete(aiTests.m, id)
	aiTests.Unlock()
	aiBack(w, r, msg, "")
}

// adminAIProviderTest sends a tiny JSON prompt (label "test") and keeps the
// result for the page: ok and time, or the error.
func (s *Server) adminAIProviderTest(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, _ := strconv.Atoi(r.PathValue("id"))
	p := ai.EnvProvider(s.Cfg)
	if id != 0 {
		list, err := ai.ListProviders(ctx, s.DB)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		found := false
		for _, x := range list {
			if x.ID == id {
				p, found = x, true
			}
		}
		if !found {
			aiBack(w, r, "", "That provider no longer exists.")
			return
		}
	}
	tctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	zero := 0
	t0 := time.Now()
	raw, err := s.aiClient().ChatWith(tctx, p, []ai.Msg{
		{Role: "system", Content: "You answer health checks. Reply in JSON."},
		{Role: "user", Content: `Reply with exactly {"ok": true}.`},
	}, ai.Opts{Label: "test", Purpose: "test", MaxTokens: 1024, Retries: &zero})
	res := aiTest{Ms: time.Since(t0).Milliseconds(), At: time.Now()}
	if err != nil {
		res.Msg = err.Error()
		if len(res.Msg) > 300 {
			res.Msg = res.Msg[:300] + "..."
		}
	} else {
		res.OK = true
		res.Msg = string(raw)
		if len(res.Msg) > 120 {
			res.Msg = res.Msg[:120] + "..."
		}
	}
	aiTests.Lock()
	aiTests.m[id] = res
	aiTests.Unlock()
	http.Redirect(w, r, "/admin/ai#prov-"+strconv.Itoa(id), http.StatusSeeOther)
}

// adminAIModels lists the models a key can use, with prices, for the add
// dialog. JSON in: preset, base, key. The key is only used for this call.
func (s *Server) adminAIModels(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Preset string `json:"preset"`
		Base   string `json:"base"`
		Key    string `json:"key"`
	}
	if !readJSON(w, r, &b) {
		return
	}
	reply := func(code int, v any) {
		w.Header().Set("content-type", "application/json")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(v)
	}
	p := ai.PresetByID(b.Preset)
	b.Key, b.Base = strings.TrimSpace(b.Key), strings.TrimSpace(b.Base)
	switch {
	case p == nil:
		reply(400, map[string]string{"error": "Pick a provider first."})
		return
	case b.Key == "":
		reply(400, map[string]string{"error": "Paste the API key first."})
		return
	case b.Base != "" && !strings.HasPrefix(b.Base, "https://") && !strings.HasPrefix(b.Base, "http://"):
		reply(400, map[string]string{"error": "The base URL must start with https://."})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	list, err := ai.ListModels(ctx, *p, b.Base, b.Key)
	if err != nil {
		msg := err.Error()
		msg = strings.ToUpper(msg[:1]) + msg[1:] + "."
		if strings.Contains(msg, "did not accept") {
			msg = "The provider did not accept this key. Check that you copied all of it."
		}
		reply(200, map[string]string{"error": msg})
		return
	}
	reply(200, map[string]any{"models": list})
}
