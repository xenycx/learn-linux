package web

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"github.com/xenycx/learn-linux/internal/assets"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/xenycx/learn-linux/internal/auth"
	"github.com/xenycx/learn-linux/internal/crew"
	"github.com/xenycx/learn-linux/internal/i18n"
	"github.com/xenycx/learn-linux/internal/learn"
	"github.com/xenycx/learn-linux/internal/social"
)

// Page is what every template gets.
type Page struct {
	Lang    string
	User    *auth.User
	Title   string
	Path    string // the path without the language, for the language switch
	Class   string // body class
	Data    any
	Assets  func(string) string
	Fonts   []string
	DevMode bool
	Bar     *barInfo  // streak chip and bell, signed in only
	Meta    *ogMeta   // share preview tags
	ANav    *adminNav // admin sidebar counts, admin pages only

	Backdrop string // a profile page background name
	Rib      string // the profile's accent colour, for the background
}

// adminNav is what the admin sidebar counts.
type adminNav struct {
	Path                                  string
	Reports, Certs, Flags, Review, Queued int
}

type barInfo struct {
	Streak    int
	Done      bool
	Unread    int
	Handle    string
	Freezes   int
	RiskToday bool // evening, streak alive, nothing done today, no freeze
	IceToday  bool // the same, but a freeze will cover today
	Coins     int
	Term      string // lab terminal theme ("" is the default)
	TermPal   string // its palette as JSON, for xterm ("" for the default)
	Cursor    string // lab cursor style ("" is a blinking block)
	Admin     bool
	Public    bool // the profile page /u/{handle} is on
}

type ogMeta struct {
	Title, Description, Image, URL string
}

func (p Page) T(key string, args ...any) string { return i18n.T(p.Lang, key, args...) }
func (p Page) Other() string {
	if p.Lang == "ka" {
		return "en"
	}
	return "ka"
}

var (
	tmplMu sync.Mutex
	tmpl   map[string]*template.Template
)

func funcs() template.FuncMap {
	return template.FuncMap{
		"face":  func(name string, size int) template.HTML { return crew.Face(name, size) },
		"crew":  crew.Get,
		"md":    markdown,
		"mdopt": markdownStatic,
		// mdin and mdoptin take a subject: chips come from its cast.
		"mdin":     markdownIn,
		"mdoptin":  markdownStaticIn,
		"cname":    crew.NameOf,
		"crewWord": crewWord,
		"pick":     func(t learn.I18n, lang string) string { return t.Pick(lang) },
		"json":     func(v any) (template.JS, error) { b, err := json.Marshal(v); return template.JS(b), err },
		"add":      func(a, b int) int { return a + b },
		"seq": func(n int) []int {
			s := make([]int, n)
			for i := range s {
				s[i] = i
			}
			return s
		},
		"pct": func(a, b int) int {
			if b == 0 {
				return 0
			}
			return a * 100 / b
		},
		"lower":     strings.ToLower,
		"hasPrefix": strings.HasPrefix,
		"money": func(f float64) string {
			if f >= 10 {
				return fmt.Sprintf("$%.2f", f)
			}
			return fmt.Sprintf("$%.3f", f)
		},
		"cost":    func(f float64) string { return fmt.Sprintf("$%.4f", f) },
		"when":    func(t time.Time) string { return t.UTC().Format("01-02 15:04") },
		"join":    strings.Join,
		"release": releaseLabel,
		"has": func(list []string, v string) bool {
			for _, x := range list {
				if strings.EqualFold(strings.TrimSpace(x), v) {
					return true
				}
			}
			return false
		},
		"plural": func(n int, one, many string) string {
			if n == 1 {
				return one
			}
			return many
		},
		"list":  func(v ...string) []string { return v },
		"human": func(s string) string { return strings.ReplaceAll(s, "_", " ") },
		"deref": func(b *bool) bool { return b != nil && *b },
		"pad2":  func(n int) string { return fmt.Sprintf("%02d", n) },
		"bar": func(a, b, w int) string {
			if b <= 0 {
				return "[" + strings.Repeat("-", w) + "]"
			}
			n := min(w, a*w/b)
			return "[" + strings.Repeat("#", n) + strings.Repeat("-", w-n) + "]"
		},
		"letter": func(i int) string { return string(rune('A' + i)) },
		"icon":   icon,
		"dict": func(kv ...any) map[string]any {
			m := map[string]any{}
			for i := 0; i+1 < len(kv); i += 2 {
				k, _ := kv[i].(string)
				m[k] = kv[i+1]
			}
			return m
		},
		"ava":   avatar,
		"dname": displayName,
		"flair": flair,
		"sdate": shortDate,
		"ymd":   func(t time.Time) string { return t.Format("2006-01-02") },
		"ym":    func(t time.Time) string { return t.Format("2006-01") },
		"pickm": pickMap,
		"cellx": func(x int) int { return x*14 + 30 },
		"celly": func(y int) int { return y*14 + 18 },
		"heatw": func(w int) int { return w*14 + 34 },
		"hour":  func(h int) string { return fmt.Sprintf("%02d:00", h) },
		"lvl":   func(l any) string { return fmt.Sprint(l) },
		"mul":   func(a, b int) int { return a * b },
		"rib":   ribOf,
		"site":  social.SiteName,
		"interest": func(lang, s string) string {
			if social.IsPresetInterest(s) {
				return i18n.T(lang, "int."+s)
			}
			return s
		},
		"mem": func(name, lang string, unmet bool) map[string]any {
			return map[string]any{"Name": name, "Lang": lang, "Unmet": unmet}
		},
	}
}

// crewWord swaps a Linux crew string ("N new commands") for its plain
// version when the subject has a cast of its own.
func crewWord(subject, key string) string {
	if subject == "" || subject == crew.Linux {
		return key
	}
	switch key {
	case "newCrew":
		return "newCast"
	case "crewNone":
		return "crewNoneCast"
	}
	return key
}

// loadTemplates parses web/templates: base.html and partials/*.html are
// shared; every other file is one page.
func (s *Server) loadTemplates() error {
	dir := filepath.Join(s.Root, "web", "templates")
	fsys := os.DirFS(dir)
	shared, _ := fs.Glob(fsys, "partials/*.html")
	shared = append([]string{"base.html"}, shared...)
	pages, _ := fs.Glob(fsys, "*.html")
	out := map[string]*template.Template{}
	for _, p := range pages {
		if p == "base.html" {
			continue
		}
		t, err := template.New(p).Funcs(funcs()).ParseFS(fsys, append(shared, p)...)
		if err != nil {
			return err
		}
		out[strings.TrimSuffix(p, ".html")] = t
	}
	// Admin pages: admin/_layout.html plus one file per page.
	apages, _ := fs.Glob(fsys, "admin/*.html")
	for _, p := range apages {
		if p == "admin/_layout.html" {
			continue
		}
		t, err := template.New(p).Funcs(funcs()).ParseFS(fsys, append([]string{"admin/_layout.html", "partials/admin.html"}, p)...)
		if err != nil {
			return err
		}
		out[strings.TrimSuffix(p, ".html")] = t
	}
	tmplMu.Lock()
	tmpl = out
	tmplMu.Unlock()
	return nil
}

func (s *Server) render(w http.ResponseWriter, r *http.Request, status int, name string, p Page) {
	if s.Dev {
		if err := s.loadTemplates(); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		if err := s.Assets.Rebuild(); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
	}
	p.User = UserOf(r)
	if p.User != nil {
		p.Bar = s.barOf(r.Context(), p.User.ID)
		if p.Bar != nil {
			p.Bar.Admin = p.User.IsAdmin()
		}
	}
	p.Assets = s.Assets.URL
	p.Fonts = s.Assets.Fonts()
	p.DevMode = s.Dev
	tmplMu.Lock()
	t := tmpl[name]
	tmplMu.Unlock()
	if t == nil {
		http.Error(w, "no template "+name, 500)
		return
	}
	var buf bytes.Buffer
	root := "base"
	if strings.HasPrefix(name, "admin/") {
		root = "abase"
		n := &adminNav{Path: r.URL.Path}
		_ = s.DB.QueryRow(r.Context(), `select (select count(*)::int from reports where status = 'open'),
			(select count(*)::int from certificates where status = 'pending'),
			(select count(*)::int from flags where status = 'open'),
			(select count(*)::int from course_days where status in ('needs_review','failed')),
			(select count(*)::int from jobs where status in ('queued','running'))`).Scan(&n.Reports, &n.Certs, &n.Flags, &n.Review, &n.Queued)
		p.ANav = n
	}
	if err := t.ExecuteTemplate(&buf, root, p); err != nil {
		log.Printf("render %s: %v", name, err)
		http.Error(w, "render error", 500)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Vary", "Accept-Encoding")
	if buf.Len() > 1400 && assets.AcceptsGzip(r) {
		w.Header().Set("Content-Encoding", "gzip")
		w.WriteHeader(status)
		zw := gzipPool.Get().(*gzip.Writer)
		zw.Reset(w)
		_, _ = buf.WriteTo(zw)
		_ = zw.Close()
		gzipPool.Put(zw)
		return
	}
	w.WriteHeader(status)
	_, _ = buf.WriteTo(w)
}

// gzipPool reuses page compressors (level 5: fast, still small).
var gzipPool = sync.Pool{New: func() any { zw, _ := gzip.NewWriterLevel(nil, 5); return zw }}
