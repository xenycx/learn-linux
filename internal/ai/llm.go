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

// ChatJSON sends the messages and returns the model's JSON reply (compact).
func (c *Client) ChatJSON(ctx context.Context, msgs []Msg, o Opts) (json.RawMessage, error) {
	label := o.Label
	if label == "" {
		label = "call"
	}
	// Tests only: AI_FAKE=1 makes every model call fail at once, with no cost.
	if c.Cfg.AIFake {
		return nil, fmt.Errorf("%s: AI_FAKE=1, model calls are off", label)
	}
	if c.Cfg.AIKey == "" {
		return nil, errors.New("AI_API_KEY is not set")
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
	base := c.Cfg.AIBaseURL
	if base == "" {
		base = "https://api.deepseek.com"
	}
	model := c.Cfg.AIModel
	if model == "" {
		model = "deepseek-flash"
	}
	body, err := json.Marshal(map[string]any{
		"model": model, "messages": msgs, "temperature": temp, "max_tokens": maxTokens,
		"response_format": map[string]string{"type": "json_object"},
	})
	if err != nil {
		return nil, err
	}
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 15 * time.Minute}
	}
	for attempt := 0; ; attempt++ {
		t0 := time.Now()
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/chat/completions", bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("content-type", "application/json")
		req.Header.Set("authorization", "Bearer "+c.Cfg.AIKey)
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
		cost := (float64(u.PromptTokens-u.CacheHit)*c.Cfg.AIPriceIn + float64(u.CacheHit)*c.Cfg.AIPriceCached + float64(u.CompletionTokens)*c.Cfg.AIPriceOut) / 1e6
		usedModel := out.Model
		if usedModel == "" {
			usedModel = model
		}
		var job any
		if o.JobID != 0 {
			job = o.JobID
		}
		if _, err := c.DB.Exec(ctx, `insert into ai_calls (job_id, label, model, tokens_in, tokens_cached, tokens_out, cost_usd, ms)
			values ($1, $2, $3, $4, $5, $6, $7, $8)`,
			job, label, usedModel, u.PromptTokens, u.CacheHit, u.CompletionTokens, cost, time.Since(t0).Milliseconds()); err != nil {
			return nil, err
		}
		text, finish := "", ""
		if len(out.Choices) > 0 {
			text, finish = out.Choices[0].Message.Content, out.Choices[0].FinishReason
		}
		var buf bytes.Buffer
		if json.Valid([]byte(text)) && json.Compact(&buf, []byte(text)) == nil {
			return buf.Bytes(), nil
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
