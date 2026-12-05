package web

import (
	"bytes"
	"encoding/json"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/xenycx/learn-linux/internal/auth"
	"github.com/xenycx/learn-linux/internal/crew"
	"github.com/xenycx/learn-linux/internal/i18n"
	"github.com/xenycx/learn-linux/internal/learn"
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
		"face": func(name string, size int) template.HTML { return crew.Face(name, size) },
		"crew": crew.Get,
		"md":   markdown,
		"pick": func(t learn.I18n, lang string) string { return t.Pick(lang) },
		"json": func(v any) (template.JS, error) { b, err := json.Marshal(v); return template.JS(b), err },
		"add":  func(a, b int) int { return a + b },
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
		"lower":  strings.ToLower,
		"letter": func(i int) string { return string(rune('A' + i)) },
		"icon":   icon,
		"mem": func(name, lang string, unmet bool) map[string]any {
			return map[string]any{"Name": name, "Lang": lang, "Unmet": unmet}
		},
	}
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
	if err := t.ExecuteTemplate(&buf, "base", p); err != nil {
		log.Printf("render %s: %v", name, err)
		http.Error(w, "render error", 500)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = buf.WriteTo(w)
}
