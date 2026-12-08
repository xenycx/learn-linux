// Package web is the HTTP side: routes, middleware, pages and the JSON API.
package web

import (
	"context"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/xenycx/learn-linux/internal/ai"
	"github.com/xenycx/learn-linux/internal/assets"
	"github.com/xenycx/learn-linux/internal/auth"
	"github.com/xenycx/learn-linux/internal/config"
	"github.com/xenycx/learn-linux/internal/jobs"
	"github.com/xenycx/learn-linux/internal/learn"
)

type Server struct {
	Cfg    config.Config
	DB     *pgxpool.Pool
	Auth   *auth.Store
	Learn  *learn.Store
	Assets *assets.Bundle
	Jobs   *jobs.Queue
	Pilot  Autopilot // nil when the autopilot is not wired
	AI     *ai.Deps  // nil without AI and lab
	Root   string    // the repo root (web/, node_modules/)
	Dev    bool      // reload templates and assets on every page
	mux    *http.ServeMux
}

type ctxKey int

const userKey ctxKey = 0

// UserOf is the signed-in user of a request, or nil.
func UserOf(r *http.Request) *auth.User {
	u, _ := r.Context().Value(userKey).(*auth.User)
	return u
}

func New(cfg config.Config, pool *pgxpool.Pool) (*Server, error) {
	root, _ := os.Getwd()
	dev := os.Getenv("DEV") == "1"
	b, err := assets.Build(root, dev)
	if err != nil {
		return nil, err
	}
	s := &Server{Cfg: cfg, DB: pool, Auth: &auth.Store{DB: pool, Cfg: cfg}, Learn: &learn.Store{DB: pool}, Jobs: jobs.New(pool),
		Assets: b, Root: root, Dev: dev, mux: http.NewServeMux()}
	if err := s.loadTemplates(); err != nil {
		return nil, err
	}
	s.Auth.OnNew = s.onNewUser
	s.routes()
	return s, nil
}

func (s *Server) routes() {
	m := s.mux
	m.HandleFunc("GET /vm/{file}", s.serveVM)
	m.HandleFunc("GET /healthz", s.healthz)
	m.Handle("GET /assets/", s.Assets)
	m.HandleFunc("GET /favicon.svg", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=86400")
		http.ServeFile(w, r, "static/brand/logo.svg")
	})

	m.HandleFunc("GET /auth/{provider}", func(w http.ResponseWriter, r *http.Request) { s.Auth.Start(w, r, r.PathValue("provider")) })
	m.HandleFunc("GET /auth/{provider}/callback", func(w http.ResponseWriter, r *http.Request) { s.Auth.Callback(w, r, r.PathValue("provider")) })
	m.HandleFunc("POST /auth/dev", s.Auth.DevLogin)
	m.HandleFunc("POST /auth/logout", func(w http.ResponseWriter, r *http.Request) {
		s.Auth.DestroySession(w, r)
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})

	m.HandleFunc("GET /{$}", s.rootRedirect)
	s.pageRoutes()
	s.adminRoutes()
	s.pathRoutes()
	s.castRoutes()
	s.adminDayRoutes()
	s.socialRoutes()
	s.adminSocialRoutes()
	s.shopRoutes()
}

func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	if err := s.DB.Ping(ctx); err != nil {
		http.Error(w, "db down", http.StatusServiceUnavailable)
		return
	}
	_, _ = w.Write([]byte("ok"))
}

// rootRedirect sends / to the learner's language.
func (s *Server) rootRedirect(w http.ResponseWriter, r *http.Request) {
	lang := ""
	if c, err := r.Cookie("lang"); err == nil {
		lang = c.Value
	}
	if lang == "" {
		if u := UserOf(r); u != nil {
			lang = u.Lang
		}
	}
	if lang != "en" {
		lang = "ka"
	}
	http.Redirect(w, r, "/"+lang, http.StatusTemporaryRedirect)
}

// ServeHTTP: session, security headers, origin check, logging.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	p := r.URL.Path
	if strings.HasPrefix(p, "/vm/") || p == "/healthz" || p == "/favicon.svg" || strings.HasPrefix(p, "/assets/") {
		s.mux.ServeHTTP(w, r)
		return
	}
	// Form posts and API calls must come from this site (CSRF).
	if r.Method != http.MethodGet && r.Method != http.MethodHead && !s.sameOrigin(r) {
		http.Error(w, "Cross-site request refused", http.StatusForbidden)
		return
	}
	if u := s.Auth.FromRequest(r); u != nil {
		r = r.WithContext(context.WithValue(r.Context(), userKey, u))
	}
	// The lab needs cross-origin isolation (SharedArrayBuffer). credentialless
	// keeps avatars from GitHub and Google loading.
	if !strings.HasPrefix(p, "/auth") && !strings.HasPrefix(p, "/api") {
		w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
		w.Header().Set("Cross-Origin-Embedder-Policy", "credentialless")
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
	s.mux.ServeHTTP(w, r)
	if d := time.Since(start); d > time.Second {
		log.Printf("slow %s %s %s", r.Method, p, d.Round(time.Millisecond))
	}
}

func (s *Server) sameOrigin(r *http.Request) bool {
	o := r.Header.Get("Origin")
	if o == "" {
		// Old browsers: fall back to Referer; no header at all is refused.
		ref, err := url.Parse(r.Header.Get("Referer"))
		if err != nil || ref.Host == "" {
			return false
		}
		o = ref.Scheme + "://" + ref.Host
	}
	if o == s.Cfg.Origin {
		return true
	}
	// Local dev: any localhost port.
	u, err := url.Parse(o)
	return err == nil && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1") && u.Host == r.Host
}
