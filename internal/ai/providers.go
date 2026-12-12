package ai

// AI providers: the built-in one from env (AI_BASE_URL, AI_MODEL,
// AI_API_KEY) plus the ones the admin adds in /admin/ai (table
// ai_providers). The settings key 'ai_routes' says which provider writes
// courses and which answers learners. 0 means the env provider.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/xenycx/learn-linux/internal/config"
)

// Provider is one place the model calls can go.
type Provider struct {
	ID          int // 0 = the env provider
	Name        string
	Kind        string // openai or anthropic
	BaseURL     string
	Model       string
	APIKey      string
	PriceIn     float64 // USD per 1M tokens
	PriceCached float64
	PriceOut    float64
	CreatedAt   time.Time
}

// Env reports whether this is the built-in provider from env.
func (p Provider) Env() bool { return p.ID == 0 }

// MaskedKey is the key for display: "set"/"missing" style hints never show
// more than the last 4 characters.
func (p Provider) MaskedKey() string {
	k := p.APIKey
	if k == "" {
		return "missing"
	}
	if len(k) <= 8 {
		return "set"
	}
	pre := ""
	if i := strings.IndexAny(k, "-_"); i > 0 && i <= 6 {
		pre = k[:i+1]
	}
	return pre + "..." + k[len(k)-4:]
}

// EnvProvider is the built-in provider from the environment.
func EnvProvider(cfg config.Config) Provider {
	base := cfg.AIBaseURL
	if base == "" {
		base = "https://api.deepseek.com"
	}
	model := cfg.AIModel
	if model == "" {
		model = "deepseek-flash"
	}
	return Provider{ID: 0, Name: "DeepSeek, from env", Kind: "openai", BaseURL: base, Model: model, APIKey: cfg.AIKey,
		PriceIn: cfg.AIPriceIn, PriceCached: cfg.AIPriceCached, PriceOut: cfg.AIPriceOut}
}

// Routes are the provider picks per purpose. 0 = env provider.
type Routes struct {
	Writer int `json:"writer"`
	Tutor  int `json:"tutor"`
}

// For is the provider id for a purpose.
func (r Routes) For(purpose string) int {
	if purpose == "tutor" {
		return r.Tutor
	}
	return r.Writer
}

// The cache of providers and routes, shared by every client in the process.
// Reloaded every 30 s, or at once after InvalidateProviders.
var provCache struct {
	sync.Mutex
	at     time.Time
	list   map[int]Provider
	routes Routes
}

const provTTL = 30 * time.Second

// InvalidateProviders drops the cache; call it after any change.
func InvalidateProviders() {
	provCache.Lock()
	provCache.at = time.Time{}
	provCache.Unlock()
}

// ListProviders reads the added providers (not the env one), oldest first.
func ListProviders(ctx context.Context, db *pgxpool.Pool) ([]Provider, error) {
	rows, err := db.Query(ctx, `select id, name, kind, base_url, model, api_key, price_in::numeric::float8, price_cached::numeric::float8, price_out::numeric::float8, created_at
		from ai_providers order by id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Provider
	for rows.Next() {
		var p Provider
		if err := rows.Scan(&p.ID, &p.Name, &p.Kind, &p.BaseURL, &p.Model, &p.APIKey, &p.PriceIn, &p.PriceCached, &p.PriceOut, &p.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// LoadRoutes reads the 'ai_routes' setting. Missing means env for both.
func LoadRoutes(ctx context.Context, db *pgxpool.Pool) (Routes, error) {
	var r Routes
	var raw []byte
	err := db.QueryRow(ctx, `select value::text from settings where key = 'ai_routes'`).Scan(&raw)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return r, nil
		}
		return r, err
	}
	_ = json.Unmarshal(raw, &r)
	return r, nil
}

// SaveRoutes writes the 'ai_routes' setting and drops the cache.
func SaveRoutes(ctx context.Context, db *pgxpool.Pool, r Routes) error {
	b, _ := json.Marshal(r)
	_, err := db.Exec(ctx, `insert into settings (key, value) values ('ai_routes', $1::jsonb)
		on conflict (key) do update set value = excluded.value, updated_at = now()`, string(b))
	InvalidateProviders()
	return err
}

// Resolve picks the provider for a purpose ("" or "writer", "tutor").
// A pick that points to a deleted provider falls back to env.
func (c *Client) Resolve(ctx context.Context, purpose string) (Provider, error) {
	env := EnvProvider(c.Cfg)
	if c.DB == nil {
		return env, nil
	}
	provCache.Lock()
	defer provCache.Unlock()
	if provCache.list == nil || time.Since(provCache.at) > provTTL {
		list, err := ListProviders(ctx, c.DB)
		if err != nil {
			return env, fmt.Errorf("ai providers: %w", err)
		}
		routes, err := LoadRoutes(ctx, c.DB)
		if err != nil {
			return env, fmt.Errorf("ai routes: %w", err)
		}
		provCache.list = map[int]Provider{}
		for _, p := range list {
			provCache.list[p.ID] = p
		}
		provCache.routes = routes
		provCache.at = time.Now()
	}
	if p, ok := provCache.list[provCache.routes.For(purpose)]; ok {
		return p, nil
	}
	return env, nil
}

// ---------- Anthropic Messages API ----------

// anthropicMaxTokens caps max_tokens for one non-streaming call.
const anthropicMaxTokens = 32000

// jsonOnly is added to the system prompt: the Messages API has no JSON mode.
const jsonOnly = "Reply with one JSON object only, no prose, no code fences."

// anthropicBody builds the request: system messages are joined into the
// top-level system field, only user and assistant turns stay in messages.
// No temperature: current Claude models reject sampling parameters.
func anthropicBody(model string, msgs []Msg, maxTokens int) ([]byte, error) {
	var sys []string
	type m struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	}
	var turns []m
	for _, x := range msgs {
		switch x.Role {
		case "system":
			sys = append(sys, x.Content)
		case "user", "assistant":
			turns = append(turns, m{x.Role, x.Content})
		}
	}
	sys = append(sys, jsonOnly)
	if maxTokens <= 0 || maxTokens > anthropicMaxTokens {
		maxTokens = anthropicMaxTokens
	}
	return json.Marshal(map[string]any{
		"model": model, "max_tokens": maxTokens,
		"system": strings.Join(sys, "\n\n"), "messages": turns,
	})
}

// anthropicReply is the part of a Messages API reply we use.
type anthropicReply struct {
	Model      string `json:"model"`
	StopReason string `json:"stop_reason"`
	Content    []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	Usage struct {
		InputTokens         int `json:"input_tokens"`
		OutputTokens        int `json:"output_tokens"`
		CacheReadTokens     int `json:"cache_read_input_tokens"`
		CacheCreationTokens int `json:"cache_creation_input_tokens"`
	} `json:"usage"`
}

// parseAnthropic decodes a reply: the joined text blocks (thinking blocks
// are skipped), the stop reason and the usage.
func parseAnthropic(raw []byte) (text string, r anthropicReply, err error) {
	if err := json.Unmarshal(raw, &r); err != nil {
		return "", r, err
	}
	var b strings.Builder
	for _, c := range r.Content {
		if c.Type == "text" {
			b.WriteString(c.Text)
		}
	}
	return b.String(), r, nil
}

// stripFences removes a ``` or ```json fence around a reply, and any text
// before the first { or after the last } when the rest is not JSON.
func stripFences(s string) string {
	t := strings.TrimSpace(s)
	if strings.HasPrefix(t, "```") {
		t = t[3:]
		if i := strings.IndexByte(t, '\n'); i >= 0 {
			t = t[i+1:] // drop the language tag line
		} else {
			t = strings.TrimPrefix(t, "json")
		}
		t = strings.TrimSpace(t)
		t = strings.TrimSuffix(t, "```")
		t = strings.TrimSpace(t)
	}
	if json.Valid([]byte(t)) {
		return t
	}
	if i, j := strings.IndexByte(t, '{'), strings.LastIndexByte(t, '}'); i >= 0 && j > i && json.Valid([]byte(t[i:j+1])) {
		return t[i : j+1]
	}
	return t
}

// compactJSON returns the compact JSON of text, or false.
func compactJSON(text string) ([]byte, bool) {
	var buf bytes.Buffer
	if json.Valid([]byte(text)) && json.Compact(&buf, []byte(text)) == nil {
		return buf.Bytes(), true
	}
	return nil, false
}

var errRefusal = errors.New("the model declined the request (stop_reason refusal)")

// ErrNoJSON: the model answered, but not with JSON (after all retries).
var ErrNoJSON = errors.New("no JSON from the model")

// BadReply says the model did answer, but with nothing usable (no JSON, or a
// refusal), as opposed to the provider not answering at all.
func BadReply(err error) bool { return errors.Is(err, ErrNoJSON) || errors.Is(err, errRefusal) }
