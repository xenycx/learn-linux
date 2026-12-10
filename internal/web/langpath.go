package web

import (
	"net/http"
	"strings"
)

// Learner URLs carry no language. The routes are still registered as
// /{lang}/..., and langPath maps a clean URL onto them with the learner's
// language: the signed-in user's setting, else the "lang" cookie, else ka.
// An old /en/... or /ka/... link saves that language and redirects to the
// clean URL, so the language switch keeps working as plain links.

// prefLang is the language for a request without one in the URL.
func prefLang(r *http.Request) string {
	// ?lang=en picks the language for one page (search engines, shared links).
	if q := r.URL.Query().Get("lang"); q == "en" || q == "ka" {
		return q
	}
	if u := UserOf(r); u != nil && (u.Lang == "en" || u.Lang == "ka") {
		return u.Lang
	}
	if c, err := r.Cookie("lang"); err == nil && (c.Value == "en" || c.Value == "ka") {
		return c.Value
	}
	return "ka"
}

// splitLang returns the language prefix of p ("" when none) and the rest.
func splitLang(p string) (string, string) {
	for _, l := range []string{"ka", "en"} {
		if p == "/"+l {
			return l, "/"
		}
		if strings.HasPrefix(p, "/"+l+"/") {
			return l, p[len(l)+1:]
		}
	}
	return "", p
}

// stripLang drops a /ka or /en prefix.
func stripLang(p string) string {
	_, rest := splitLang(p)
	return rest
}

// langPath rewrites or redirects r. It returns false when it wrote a reply.
func (s *Server) langPath(w http.ResponseWriter, r *http.Request) (*http.Request, bool) {
	p := r.URL.Path
	if l, rest := splitLang(p); l != "" {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			return r, true // old form posts and API calls keep working
		}
		http.SetCookie(w, &http.Cookie{Name: "lang", Value: l, Path: "/", MaxAge: 31536000, SameSite: http.SameSiteLaxMode})
		if u := UserOf(r); u != nil && u.Lang != l {
			_, _ = s.DB.Exec(r.Context(), `update users set lang = $1 where id = $2`, l, u.ID)
		}
		to := rest
		if r.URL.RawQuery != "" {
			to += "?" + r.URL.RawQuery
		}
		http.Redirect(w, r, to, http.StatusFound)
		return r, false
	}
	// A route that exists without a language wins (admin, api, images...).
	if p != "/" {
		if _, pat := s.mux.Handler(r); pat != "" {
			return r, true
		}
	}
	l := prefLang(r)
	r2 := r.Clone(r.Context())
	if p == "/" {
		r2.URL.Path = "/" + l
	} else {
		r2.URL.Path = "/" + l + p
	}
	r2.URL.RawPath = ""
	if _, pat := s.mux.Handler(r2); pat != "" {
		return r2, true
	}
	return r, true
}
