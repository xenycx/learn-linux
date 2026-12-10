// Package ai is the server side AI pipeline: the DeepSeek client, the
// prompts, course planning, day writing with lab checks and repairs,
// translation, suggestions, review workbooks, placement tests and the
// re-check of old days. Port of src/lib/server/ai/*.ts.
package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/xenycx/learn-linux/internal/config"
)

// Msg is one chat message.
type Msg struct {
	Role    string `json:"role"` // system, user or assistant
	Content string `json:"content"`
}

// Opts of one call. Zero values mean the defaults of llm.ts.
type Opts struct {
	Label       string   // default "call"
	JobID       int      // 0 = no job
	Temperature *float64 // default 0.4
	MaxTokens   int      // default 32000
	Retries     *int     // default 2
	// Purpose picks the provider: "" or "writer" for course work, "tutor"
	// for the learner explainer. Stored in ai_calls.purpose.
	Purpose string
	// UserID is the learner a call is for (tutor). Stored in ai_calls.user_id.
	UserID string
}

// Client is an OpenAI-compatible chat client (DeepSeek by default) in JSON
// mode. Every call is recorded in ai_calls with tokens and an estimated cost.
type Client struct {
	DB   *pgxpool.Pool
	Cfg  config.Config
	HTTP *http.Client
}

// NewClient makes a client.
func NewClient(pool *pgxpool.Pool, cfg config.Config) *Client {
	return &Client{DB: pool, Cfg: cfg, HTTP: &http.Client{Timeout: 15 * time.Minute}}
}

// ChatJSON sends the messages to the provider picked for o.Purpose (see
// providers.go) and returns the model's JSON reply (compact).
func (c *Client) ChatJSON(ctx context.Context, msgs []Msg, o Opts) (json.RawMessage, error) {
	label := o.Label
	if label == "" {
		label = "call"
	}
	// Tests only: AI_FAKE=1 makes every model call fail at once, with no cost.
	if c.Cfg.AIFake {
		return nil, fmt.Errorf("%s: AI_FAKE=1, model calls are off", label)
	}
	p, err := c.Resolve(ctx, o.Purpose)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", label, err)
	}
	return c.ChatWith(ctx, p, msgs, o)
}

// ChatWith sends the messages to one given provider (the admin Test button
// uses it directly).
func (c *Client) ChatWith(ctx context.Context, p Provider, msgs []Msg, o Opts) (json.RawMessage, error) {
	label := o.Label
	if label == "" {
		label = "call"
	}
	if c.Cfg.AIFake {
		return nil, fmt.Errorf("%s: AI_FAKE=1, model calls are off", label)
	}
	if p.APIKey == "" {
		if p.Env() {
			return nil, errors.New("AI_API_KEY is not set")
		}
		return nil, fmt.Errorf("%s: provider %q has no API key", label, p.Name)
	}
	temp := 0.4
	if o.Temperature != nil {
		temp = *o.Temperature
	}
	maxTokens := o.MaxTokens
	if maxTokens == 0 {
		maxTokens = 32000
	}
	retries := 2
	if o.Retries != nil {
		retries = *o.Retries
	}
	anthropic := p.Kind == "anthropic"
	base := strings.TrimRight(p.BaseURL, "/")
	model := p.Model
	var body []byte
	var url string
	var err error
	if anthropic {
		if base == "" {
			base = "https://api.anthropic.com"
		}
		if model == "" {
			model = "claude-sonnet-5-5"
		}
		url = base + "/v1/messages"
		body, err = anthropicBody(model, msgs, maxTokens)
	} else {
		if base == "" {
			base = "https://api.deepseek.com"
		}
		if model == "" {
			model = "deepseek-flash"
		}
		url = base + "/chat/completions"
		body, err = json.Marshal(map[string]any{
			"model": model, "messages": msgs, "temperature": temp, "max_tokens": maxTokens,
			"response_format": map[string]string{"type": "json_object"},
		})
	}
	if err != nil {
		return nil, err
	}
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 15 * time.Minute}
	}
	for attempt := 0; ; attempt++ {
		t0 := time.Now()
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("content-type", "application/json")
		if anthropic {
			req.Header.Set("x-api-key", p.APIKey)
			req.Header.Set("anthropic-version", "2023-06-01")
		} else {
			req.Header.Set("authorization", "Bearer "+p.APIKey)
		}
		res, err := hc.Do(req)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", label, err)
		}
		raw, err := io.ReadAll(res.Body)
		res.Body.Close()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", label, err)
		}
		if res.StatusCode < 200 || res.StatusCode > 299 {
			if (res.StatusCode == 429 || res.StatusCode >= 500) && attempt < retries {
				select {
				case <-ctx.Done():
					return nil, ctx.Err()
				case <-time.After(time.Duration(5*(attempt+1)) * time.Second):
				}
				continue
			}
			return nil, fmt.Errorf("%s: AI HTTP %d %s", label, res.StatusCode, cut(string(raw), 300))
		}
		// tokensIn counts all prompt tokens, cached ones included (like DeepSeek).
		var text, finish, usedModel string
		var tokensIn, cached, tokensOut int
		if anthropic {
			t, out, err := parseAnthropic(raw)
			if err != nil {
				return nil, fmt.Errorf("%s: bad reply from the AI: %w", label, err)
			}
			u := out.Usage
			text, finish, usedModel = t, out.StopReason, out.Model
			tokensIn, cached, tokensOut = u.InputTokens+u.CacheCreationTokens+u.CacheReadTokens, u.CacheReadTokens, u.OutputTokens
		} else {
			var out struct {
				Model string `json:"model"`
				Usage struct {
					PromptTokens     int `json:"prompt_tokens"`
					CompletionTokens int `json:"completion_tokens"`
					CacheHit         int `json:"prompt_cache_hit_tokens"`
				} `json:"usage"`
				Choices []struct {
					Message struct {
						Content string `json:"content"`
					} `json:"message"`
					FinishReason string `json:"finish_reason"`
				} `json:"choices"`
			}
			if err := json.Unmarshal(raw, &out); err != nil {
				return nil, fmt.Errorf("%s: bad reply from the AI: %w", label, err)
			}
			u := out.Usage
			usedModel = out.Model
			tokensIn, cached, tokensOut = u.PromptTokens, u.CacheHit, u.CompletionTokens
			if len(out.Choices) > 0 {
				text, finish = out.Choices[0].Message.Content, out.Choices[0].FinishReason
			}
		}
		cost := (float64(tokensIn-cached)*p.PriceIn + float64(cached)*p.PriceCached + float64(tokensOut)*p.PriceOut) / 1e6
		if usedModel == "" {
			usedModel = model
		}
		var job, user any
		if o.JobID != 0 {
			job = o.JobID
		}
		if o.UserID != "" {
			user = o.UserID
		}
		purpose := o.Purpose
		if purpose == "" {
			purpose = "writer"
		}
		if c.DB != nil {
			if _, err := c.DB.Exec(ctx, `insert into ai_calls (job_id, label, model, tokens_in, tokens_cached, tokens_out, cost_usd, ms, user_id, purpose, provider)
				values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
				job, label, usedModel, tokensIn, cached, tokensOut, cost, time.Since(t0).Milliseconds(), user, purpose, p.Name); err != nil {
				return nil, err
			}
		}
		if anthropic && finish == "refusal" {
			return nil, fmt.Errorf("%s: %w", label, errRefusal)
		}
		if b, ok := compactJSON(text); ok {
			return b, nil
		}
		if b, ok := compactJSON(stripFences(text)); ok {
			return b, nil
		}
		if attempt >= retries {
			return nil, fmt.Errorf("%s: no JSON from the model (finish_reason=%s, %d chars)", label, finish, len([]rune(text)))
		}
	}
}

// chatInto calls the model and decodes the reply into v.
func (c *Client) chatInto(ctx context.Context, msgs []Msg, o Opts, v any) error {
	raw, err := c.ChatJSON(ctx, msgs, o)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, v)
}
