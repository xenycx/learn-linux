package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/xenycx/learn-linux/internal/config"
)

func TestParseAnthropic(t *testing.T) {
	raw := []byte(`{"id":"msg_1","type":"message","role":"assistant","model":"claude-sonnet-5-5",
		"content":[{"type":"thinking","thinking":""},{"type":"text","text":"` + "```json\\n{\\\"ok\\\": true}\\n```" + `"}],
		"stop_reason":"end_turn","usage":{"input_tokens":12,"output_tokens":7,"cache_read_input_tokens":3}}`)
	text, r, err := parseAnthropic(raw)
	if err != nil {
		t.Fatal(err)
	}
	if r.Usage.InputTokens != 12 || r.Usage.OutputTokens != 7 || r.Usage.CacheReadTokens != 3 {
		t.Fatalf("usage: %+v", r.Usage)
	}
	if r.StopReason != "end_turn" || r.Model != "claude-sonnet-5-5" {
		t.Fatalf("meta: %q %q", r.StopReason, r.Model)
	}
	b, ok := compactJSON(stripFences(text))
	if !ok || string(b) != `{"ok":true}` {
		t.Fatalf("got %q ok=%v from %q", b, ok, text)
	}
}

func TestStripFences(t *testing.T) {
	cases := map[string]string{
		`{"a":1}`:                      `{"a":1}`,
		"```json\n{\"a\":1}\n```":      `{"a":1}`,
		"```\n{\"a\":1}\n```":          `{"a":1}`,
		"  ```json\n{\"a\": [1]}```  ": `{"a": [1]}`,
		"Here you go:\n{\"a\":1}\nBye": `{"a":1}`,
		"not json":                     "not json",
	}
	for in, want := range cases {
		if got := stripFences(in); got != want {
			t.Errorf("stripFences(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestAnthropicBody(t *testing.T) {
	b, err := anthropicBody("claude-sonnet-5-5", []Msg{{"system", "Be brief."}, {"user", "hi"}, {"system", "More."}, {"assistant", "x"}}, 100000)
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Model     string `json:"model"`
		MaxTokens int    `json:"max_tokens"`
		System    string `json:"system"`
		Messages  []Msg  `json:"messages"`
		Temp      *float64
	}
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	if v.MaxTokens != anthropicMaxTokens {
		t.Errorf("max_tokens %d", v.MaxTokens)
	}
	if !strings.HasPrefix(v.System, "Be brief.\n\nMore.") || !strings.HasSuffix(v.System, jsonOnly) {
		t.Errorf("system %q", v.System)
	}
	if len(v.Messages) != 2 || v.Messages[0].Role != "user" || v.Messages[1].Role != "assistant" {
		t.Errorf("messages %+v", v.Messages)
	}
	if strings.Contains(string(b), "temperature") {
		t.Error("temperature must not be sent")
	}
}

func TestMaskedKeyAndRoutes(t *testing.T) {
	p := Provider{APIKey: "sk-ant-api03-abcdefghijklmnop1234"}
	if got := p.MaskedKey(); got != "sk-...1234" {
		t.Errorf("mask %q", got)
	}
	if (Provider{}).MaskedKey() != "missing" {
		t.Error("empty key")
	}
	r := Routes{Writer: 2, Tutor: 5}
	if r.For("") != 2 || r.For("writer") != 2 || r.For("tutor") != 5 {
		t.Error("routes")
	}
	e := EnvProvider(config.Config{AIKey: "k"})
	if !e.Env() || e.Kind != "openai" || e.Model != "deepseek-flash" {
		t.Errorf("env %+v", e)
	}
}

// TestRouteDB needs a migrated database and the mock in LL_AI_MOCK (an
// Anthropic-shaped server). Run: LL_DB_TEST=1 DATABASE_URL=... LL_AI_MOCK=http://127.0.0.1:3199 go test -run RouteDB
func TestRouteDB(t *testing.T) {
	if os.Getenv("LL_DB_TEST") != "1" {
		t.Skip("LL_DB_TEST is not 1")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var id int
	if err := pool.QueryRow(ctx, `insert into ai_providers (name, kind, base_url, model, api_key, price_in, price_out) values ('route test', 'anthropic', $1, 'claude-sonnet-5-5', 'fake', 2, 10) returning id`, os.Getenv("LL_AI_MOCK")).Scan(&id); err != nil {
		t.Fatal(err)
	}
	old, _ := LoadRoutes(ctx, pool)
	defer func() {
		_ = SaveRoutes(ctx, pool, old)
		_, _ = pool.Exec(ctx, `delete from ai_providers where id = $1`, id)
		_, _ = pool.Exec(ctx, `delete from ai_calls where provider = 'route test'`)
	}()
	if err := SaveRoutes(ctx, pool, Routes{Writer: old.Writer, Tutor: id}); err != nil {
		t.Fatal(err)
	}
	c := NewClient(pool, config.Config{AIKey: "env"})
	raw, err := c.ChatJSON(ctx, []Msg{{"user", "hi"}}, Opts{Label: "route", Purpose: "tutor", UserID: "nobody"})
	if err != nil || string(raw) != `{"ok":true}` {
		t.Fatalf("%s %v", raw, err)
	}
	var purpose, user, prov string
	var cost float64
	if err := pool.QueryRow(ctx, `select purpose, coalesce(user_id, ''), provider, cost_usd::float8 from ai_calls where label = 'route' order by id desc limit 1`).Scan(&purpose, &user, &prov, &cost); err != nil {
		t.Fatal(err)
	}
	if purpose != "tutor" || user != "nobody" || prov != "route test" || cost <= 0 {
		t.Fatalf("row %q %q %q %v", purpose, user, prov, cost)
	}
	if p, _ := c.Resolve(ctx, "writer"); p.ID != old.Writer && !(p.ID == 0) {
		t.Fatalf("writer resolved to %d", p.ID)
	}
}

func TestBadReply(t *testing.T) {
	if !BadReply(fmt.Errorf("tutor: %w (finish_reason=stop, 3 chars)", ErrNoJSON)) {
		t.Error("no JSON should be a bad reply")
	}
	if !BadReply(fmt.Errorf("tutor: %w", errRefusal)) {
		t.Error("a refusal should be a bad reply")
	}
	if BadReply(errors.New("tutor: AI HTTP 503 busy")) || BadReply(nil) {
		t.Error("a provider error is not a bad reply")
	}
}
