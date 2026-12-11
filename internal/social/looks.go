package social

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/xenycx/learn-linux/internal/db"
)

// Profile looks: banners, page backgrounds, accent colours, links and
// interests. Everything is drawn in CSS, so there are no uploads.

// Look is a banner or background. Free ones need no purchase.
type Look struct {
	Name  string
	Price int // 0: free
}

// Banners are the profile card banners, in picker order.
var Banners = []Look{{"grid", 0}, {"scan", 0}, {"circuit", PriceBanner}, {"topo", PriceBanner}, {"rain", PriceBanner}, {"dunes", PriceBanner}, {"stars", PriceBanner},
	{"waves", PriceBanner}, {"hex", PriceBanner}, {"zigzag", PriceBanner}, {"plaid", PriceBanner}, {"checker", PriceBanner}, {"bubbles", PriceBanner},
	{"bars", PriceBanner}, {"sine", PriceBanner}, {"prompt", PriceBanner}, {"confetti", PriceBannerRare}, {"mountains", PriceBannerRare},
	{"nebula", PriceBannerRare}, {"synth", PriceBannerRare}, {"matrix", PriceBannerRare}, {"sunrise", PriceBannerRare},
	{"keys", PriceBanner}, {"halftone", PriceBanner}, {"hazard", PriceBanner}, {"ripple", PriceBanner}, {"chevron", PriceBanner},
	{"hexdump", PriceBanner}, {"pixels", PriceBanner}, {"weave", PriceBanner}, {"skyline", PriceBannerRare}, {"aurora", PriceBannerRare},
	{"radar", PriceBannerRare}, {"crt", PriceBannerRare}, {"embers", PriceBannerRare}}

// Backdrops are the public profile page backgrounds.
var Backdrops = []Look{{"dots", 0}, {"blueprint", PriceBackdrop}, {"aurora", PriceBackdrop}, {"paper", PriceBackdrop},
	{"grid", PriceBackdrop}, {"diagonal", PriceBackdrop}, {"crosses", PriceBackdrop}, {"hex", PriceBackdrop}, {"waves", PriceBackdrop},
	{"rings", PriceBackdrop}, {"checker", PriceBackdrop}, {"zigzag", PriceBackdrop}, {"scanlines", PriceBackdrop}, {"rain", PriceBackdrop},
	{"stars", PriceBackdropRare}, {"nebula", PriceBackdropRare}, {"sunset", PriceBackdropRare}, {"spotlight", PriceBackdropRare},
	{"mountains", PriceBackdropRare}, {"confetti", PriceBackdropRare}, {"circuit", PriceBackdropRare}}

// Prices of the paid looks.
const (
	PriceBanner       = 60
	PriceBannerRare   = 120
	PriceBackdrop     = 70
	PriceBackdropRare = 140
)

// Accent is one swatch.
type Accent struct{ Key, Color string }

// Accents are the free accent colours ("" means the favourite command's colour).
var Accents = []Accent{{"amber", "#ffb547"}, {"phosphor", "#5ee08a"}, {"ice", "#8cc3ff"}, {"teal", "#4fd1c5"},
	{"violet", "#b49cff"}, {"rose", "#ff7a9a"}, {"coral", "#ff8a5c"}, {"lime", "#c6e86b"}}

// AccentColor is the colour of an accent key ("" when unknown).
func AccentColor(key string) string {
	for _, a := range Accents {
		if a.Key == key {
			return a.Color
		}
	}
	return ""
}

func lookIn(list []Look, name string) (Look, bool) {
	for _, l := range list {
		if l.Name == name {
			return l, true
		}
	}
	return Look{}, false
}

// FreeLook says whether an item id ("banner-grid") is free to wear.
func FreeLook(id string) bool {
	if n, ok := strings.CutPrefix(id, "banner-"); ok {
		l, ok := lookIn(Banners, n)
		return ok && l.Price == 0
	}
	if n, ok := strings.CutPrefix(id, "backdrop-"); ok {
		l, ok := lookIn(Backdrops, n)
		return ok && l.Price == 0
	}
	return false
}

// Interests are the preset interest keys. Learners may add their own words too.
var Interests = []string{"servers", "security", "networking", "devops", "cloud", "containers", "scripting", "selfhost", "homelab",
	"opensource", "databases", "hardware", "privacy", "ai", "webdev", "gamedev", "embedded", "design", "math", "languages", "music", "gaming"}

// Limits.
const (
	MaxLinks     = 5
	MaxInterests = 8
	maxLinkLen   = 200
	maxInterest  = 24
)

// Link is one profile link.
type Link struct {
	URL   string `json:"url"`
	Kind  string `json:"-"` // github, gitlab, linkedin, x, mastodon, youtube, codeberg, web
	Label string `json:"-"` // the user name on the site, or the host
}

var linkSites = map[string]string{"github.com": "github", "gitlab.com": "gitlab", "linkedin.com": "linkedin", "x.com": "x", "twitter.com": "x",
	"youtube.com": "youtube", "youtu.be": "youtube", "codeberg.org": "codeberg", "stackoverflow.com": "stackoverflow", "dev.to": "devto"}

// SiteName is the shown name of a link kind ("" for a plain website).
func SiteName(kind string) string {
	return map[string]string{"github": "GitHub", "gitlab": "GitLab", "linkedin": "LinkedIn", "x": "X", "mastodon": "Mastodon",
		"youtube": "YouTube", "codeberg": "Codeberg", "stackoverflow": "Stack Overflow", "devto": "DEV"}[kind]
}

// ParseLink checks one link. It returns false for anything that is not a
// plain https address.
func ParseLink(raw string) (Link, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > maxLinkLen || strings.ContainsAny(raw, " \t\n\"'<>") {
		return Link{}, false
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Host == "" || !strings.Contains(u.Hostname(), ".") || u.Port() != "" {
		return Link{}, false
	}
	u.Fragment = ""
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	host = strings.TrimPrefix(host, "m.")
	l := Link{URL: u.String(), Kind: "web", Label: host}
	first := strings.Split(strings.Trim(u.Path, "/"), "/")[0]
	if k, ok := linkSites[host]; ok {
		l.Kind = k
		if host == "linkedin.com" {
			parts := strings.Split(strings.Trim(u.Path, "/"), "/")
			if len(parts) > 1 {
				first = parts[1]
			}
		}
		if first != "" && k != "youtube" {
			l.Label = strings.TrimPrefix(first, "@")
		} else if first != "" {
			l.Label = first
		}
	} else if strings.HasPrefix(first, "@") && len(first) > 1 {
		l.Kind, l.Label = "mastodon", first+"@"+host
	}
	if utf8.RuneCountInString(l.Label) > 40 {
		l.Label = string([]rune(l.Label)[:40])
	}
	return l, true
}

// CleanLinks keeps the good, unique, unflagged links, at most MaxLinks.
// bad counts the ones dropped by the word filter.
func CleanLinks(raw []string) (out []Link, bad int) {
	seen := map[string]bool{}
	for _, r := range raw {
		l, ok := ParseLink(r)
		if !ok || seen[l.URL] {
			continue
		}
		if Flagged(l.URL) {
			bad++
			continue
		}
		seen[l.URL] = true
		out = append(out, l)
		if len(out) == MaxLinks {
			break
		}
	}
	return out, bad
}

// CleanInterests keeps preset keys and short own words, unique, at most MaxInterests.
func CleanInterests(picked []string, own string) (out []string, bad int) {
	seen := map[string]bool{}
	add := func(s string) {
		k := strings.ToLower(s)
		if s == "" || seen[k] || len(out) >= MaxInterests {
			return
		}
		seen[k] = true
		out = append(out, s)
	}
	for _, p := range picked {
		for _, k := range Interests {
			if p == k {
				add(k)
			}
		}
	}
	for _, w := range strings.Split(own, ",") {
		w = strings.Join(strings.Fields(w), " ")
		w = strings.Trim(w, "#")
		if w == "" {
			continue
		}
		if utf8.RuneCountInString(w) > maxInterest || strings.ContainsAny(w, "<>\"") {
			continue
		}
		if Flagged(w) {
			bad++
			continue
		}
		add(w)
	}
	return out, bad
}

// IsPresetInterest says whether s is a preset key (shown translated).
func IsPresetInterest(s string) bool {
	for _, k := range Interests {
		if k == s {
			return true
		}
	}
	return false
}

func decodeLinks(b []byte) []Link {
	var raw []Link
	_ = json.Unmarshal(b, &raw)
	out := make([]Link, 0, len(raw))
	for _, r := range raw {
		if l, ok := ParseLink(r.URL); ok {
			out = append(out, l)
		}
	}
	return out
}

// SaveExtras stores links and interests.
func SaveExtras(ctx context.Context, q db.Q, userID string, links []Link, interests []string) error {
	if links == nil {
		links = []Link{}
	}
	if interests == nil {
		interests = []string{}
	}
	b, err := json.Marshal(links)
	if err != nil {
		return err
	}
	_, err = q.Exec(ctx, `update users set links = $2, interests = $3 where id = $1`, userID, b, interests)
	return err
}

// SaveLooks wears a banner and a backdrop (each "" or a name) and sets the accent.
// A paid look must be owned.
func SaveLooks(ctx context.Context, q db.Q, userID, banner, backdrop, accent string) error {
	if AccentColor(accent) == "" {
		accent = ""
	}
	for _, c := range []struct{ group, name string }{{"banner", banner}, {"backdrop", backdrop}} {
		item := c.group + "-" + c.name
		if c.name == "" {
			item = c.group + "-"
		}
		if err := Equip(ctx, q, userID, item); err != nil {
			return err
		}
	}
	_, err := q.Exec(ctx, `update users set accent = $2 where id = $1`, userID, accent)
	return err
}
