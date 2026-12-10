package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Preset is a known provider: the admin picks it and pastes a key, the rest
// is filled in. Custom has no base URL and needs one from the admin.
type Preset struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Kind     string `json:"kind"`    // openai or anthropic
	BaseURL  string `json:"base"`    // default API base
	KeyHint  string `json:"keyHint"` // how keys start, for the placeholder
	KeyURL   string `json:"keyUrl"`  // where to make a key
	Router   string `json:"-"`       // OpenRouter id prefix for prices
	Suggest  string `json:"suggest"` // a model to preselect when present
	Note     string `json:"note"`
	modelsOK func(id string) bool
}

var chatModel = regexp.MustCompile(`^(gpt-|o\d|chatgpt-)`)
var openaiSkip = regexp.MustCompile(`(audio|realtime|transcribe|tts|image|search|embedding|moderation|instruct)`)

// Presets are the providers the add dialog offers, in order.
var Presets = []Preset{
	{ID: "anthropic", Label: "Anthropic (Claude)", Kind: "anthropic", BaseURL: "https://api.anthropic.com", KeyHint: "sk-ant-...",
		KeyURL: "https://console.anthropic.com/settings/keys", Router: "anthropic/", Suggest: "claude-sonnet"},
	{ID: "openai", Label: "OpenAI", Kind: "openai", BaseURL: "https://api.openai.com/v1", KeyHint: "sk-...",
		KeyURL: "https://platform.openai.com/api-keys", Router: "openai/",
		modelsOK: func(id string) bool { return chatModel.MatchString(id) && !openaiSkip.MatchString(id) }},
	{ID: "deepseek", Label: "DeepSeek", Kind: "openai", BaseURL: "https://api.deepseek.com", KeyHint: "sk-...",
		KeyURL: "https://platform.deepseek.com/api_keys", Router: "deepseek/"},
	{ID: "gemini", Label: "Google Gemini", Kind: "openai", BaseURL: "https://generativelanguage.googleapis.com/v1beta/openai", KeyHint: "AIza...",
		KeyURL: "https://aistudio.google.com/apikey", Router: "google/",
		modelsOK: func(id string) bool { return strings.HasPrefix(id, "gemini-") && !strings.Contains(id, "embedding") }},
	{ID: "openrouter", Label: "OpenRouter", Kind: "openai", BaseURL: "https://openrouter.ai/api/v1", KeyHint: "sk-or-...",
		KeyURL: "https://openrouter.ai/keys", Suggest: "anthropic/claude-sonnet", Note: "One key for many providers."},
	{ID: "custom", Label: "Other (OpenAI compatible)", Kind: "openai", KeyHint: "your key",
		Note: "Any server with the OpenAI chat API, for example a local model server."},
}

// PresetByID finds a preset, or nil.
func PresetByID(id string) *Preset {
	for i := range Presets {
		if Presets[i].ID == id {
			return &Presets[i]
		}
	}
	return nil
}

// ModelInfo is one model the provider offers, with prices in USD per 1M
// tokens when the public price list knows it.
type ModelInfo struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	In     *float64 `json:"in,omitempty"`
	Cached *float64 `json:"cached,omitempty"`
	Out    *float64 `json:"out,omitempty"`
}

var catalogHTTP = &http.Client{Timeout: 20 * time.Second}

// ListModels asks the provider which models this key can use, newest first
// where the provider says, and adds prices from the public price list.
func ListModels(ctx context.Context, p Preset, base, key string) ([]ModelInfo, error) {
	if base == "" {
		base = p.BaseURL
	}
	base = strings.TrimRight(base, "/")
	if base == "" {
		return nil, errors.New("give the base URL of the server")
	}
	var req *http.Request
	var err error
	if p.Kind == "anthropic" {
		req, err = http.NewRequestWithContext(ctx, http.MethodGet, base+"/v1/models?limit=100", nil)
		if err == nil {
			req.Header.Set("x-api-key", key)
			req.Header.Set("anthropic-version", "2023-06-01")
		}
	} else {
		req, err = http.NewRequestWithContext(ctx, http.MethodGet, base+"/models", nil)
		if err == nil {
			req.Header.Set("authorization", "Bearer "+key)
		}
	}
	if err != nil {
		return nil, err
	}
	res, err := catalogHTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("could not reach %s: %w", base, err)
	}
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	res.Body.Close()
	if res.StatusCode == 401 || res.StatusCode == 403 {
		return nil, errors.New("the provider did not accept this key")
	}
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return nil, fmt.Errorf("the provider answered HTTP %d: %s", res.StatusCode, cut(string(raw), 200))
	}
	var out struct {
		Data []struct {
			ID          string `json:"id"`
			DisplayName string `json:"display_name"`
			Name        string `json:"name"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, errors.New("the provider sent a model list this page can't read")
	}
	prices := routerPrices(ctx)
	var list []ModelInfo
	seen := map[string]bool{}
	for _, d := range out.Data {
		id := strings.TrimPrefix(d.ID, "models/")
		if id == "" || seen[id] || (p.modelsOK != nil && !p.modelsOK(id)) {
			continue
		}
		seen[id] = true
		m := ModelInfo{ID: id, Name: firstNonEmpty(d.DisplayName, d.Name, id)}
		k := normModel(p.Router + id)
		if p.ID == "openrouter" {
			k = normModel(d.ID)
		}
		if pr, ok := prices[k]; ok {
			m.In, m.Cached, m.Out = pr.in, pr.cached, pr.out
		}
		list = append(list, m)
	}
	if len(list) == 0 {
		return nil, errors.New("the key works, but the provider listed no chat models")
	}
	// Anthropic lists newest first already; sort the others by id.
	if p.Kind != "anthropic" {
		sort.SliceStable(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	}
	return list, nil
}

func firstNonEmpty(s ...string) string {
	for _, x := range s {
		if x != "" {
			return x
		}
	}
	return ""
}

var dateTail = regexp.MustCompile(`-(\d{8}|\d{4}-\d{2}-\d{2}|latest)$`)

// normModel makes provider and OpenRouter ids comparable:
// "anthropic/claude-sonnet-4-5-20250929" and "anthropic/claude-sonnet-4.5"
// both become "anthropic/claude-sonnet-4-5".
func normModel(id string) string {
	id = strings.ToLower(id)
	id = dateTail.ReplaceAllString(id, "")
	return strings.ReplaceAll(id, ".", "-")
}

type routerPrice struct{ in, cached, out *float64 }

var priceCache struct {
	sync.Mutex
	at time.Time
	m  map[string]routerPrice
}

// routerPrices reads OpenRouter's public model list (no key, no user data)
// and keeps it for 6 hours. Prices come per token as strings.
func routerPrices(ctx context.Context) map[string]routerPrice {
	priceCache.Lock()
	defer priceCache.Unlock()
	if priceCache.m != nil && time.Since(priceCache.at) < 6*time.Hour {
		return priceCache.m
	}
	m := map[string]routerPrice{}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://openrouter.ai/api/v1/models", nil)
	if err != nil {
		return m
	}
	res, err := catalogHTTP.Do(req)
	if err != nil {
		return priceCache.m // keep an older list when there is one
	}
	defer res.Body.Close()
	var out struct {
		Data []struct {
			ID      string `json:"id"`
			Pricing struct {
				Prompt     string `json:"prompt"`
				Completion string `json:"completion"`
				CacheRead  string `json:"input_cache_read"`
			} `json:"pricing"`
		} `json:"data"`
	}
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 32<<20)).Decode(&out) != nil {
		return priceCache.m
	}
	per1M := func(s string) *float64 {
		v, err := strconv.ParseFloat(s, 64)
		if err != nil || v < 0 {
			return nil
		}
		v = float64(int64(v*1e6*10000+0.5)) / 10000 // round to 4 places
		return &v
	}
	for _, d := range out.Data {
		k := normModel(d.ID)
		if _, dup := m[k]; dup {
			continue
		}
		m[k] = routerPrice{in: per1M(d.Pricing.Prompt), cached: per1M(d.Pricing.CacheRead), out: per1M(d.Pricing.Completion)}
	}
	priceCache.m, priceCache.at = m, time.Now()
	return m
}
