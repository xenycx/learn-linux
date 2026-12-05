package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/endpoints"
)

func lower(s string) string { return strings.ToLower(s) }

// SafeNext keeps redirects on this site.
func SafeNext(n string) string {
	if strings.HasPrefix(n, "/") && !strings.HasPrefix(n, "//") && !strings.HasPrefix(n, "/\\") {
		return n
	}
	return "/"
}

// Providers is which sign-in options are on.
type Providers struct{ GitHub, Google, Dev bool }

func (s *Store) Providers() Providers {
	return Providers{GitHub: s.Cfg.GitHubID != "", Google: s.Cfg.GoogleID != "", Dev: s.Cfg.DevLogin}
}

func (s *Store) oauthConfig(name string) *oauth2.Config {
	redirect := s.Cfg.Origin + "/auth/" + name + "/callback"
	switch name {
	case "github":
		if s.Cfg.GitHubID == "" {
			return nil
		}
		return &oauth2.Config{ClientID: s.Cfg.GitHubID, ClientSecret: s.Cfg.GitHubSecret, Endpoint: endpoints.GitHub, RedirectURL: redirect, Scopes: []string{"read:user", "user:email"}}
	case "google":
		if s.Cfg.GoogleID == "" {
			return nil
		}
		return &oauth2.Config{ClientID: s.Cfg.GoogleID, ClientSecret: s.Cfg.GoogleSecret, Endpoint: endpoints.Google, RedirectURL: redirect, Scopes: []string{"openid", "email", "profile"}}
	}
	return nil
}

func (s *Store) tmpCookie(w http.ResponseWriter, name, value string) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: 600, Secure: s.Cfg.Secure()})
}

// Start sends the browser to the provider.
func (s *Store) Start(w http.ResponseWriter, r *http.Request, name string) {
	c := s.oauthConfig(name)
	if c == nil {
		http.Error(w, name+" sign-in is not configured", http.StatusNotFound)
		return
	}
	state := randomToken(24)
	s.tmpCookie(w, "oauth_state", state)
	s.tmpCookie(w, "oauth_next", SafeNext(r.URL.Query().Get("next")))
	var opts []oauth2.AuthCodeOption
	if name == "google" {
		v := oauth2.GenerateVerifier()
		s.tmpCookie(w, "oauth_verifier", v)
		opts = append(opts, oauth2.S256ChallengeOption(v))
	}
	http.Redirect(w, r, c.AuthCodeURL(state, opts...), http.StatusFound)
}

// Callback finishes sign-in and starts a session.
func (s *Store) Callback(w http.ResponseWriter, r *http.Request, name string) {
	c := s.oauthConfig(name)
	q := r.URL.Query()
	st, _ := r.Cookie("oauth_state")
	if c == nil || q.Get("code") == "" || st == nil || q.Get("state") != st.Value {
		http.Error(w, "Invalid sign-in state", http.StatusBadRequest)
		return
	}
	var opts []oauth2.AuthCodeOption
	if v, err := r.Cookie("oauth_verifier"); err == nil && name == "google" {
		opts = append(opts, oauth2.VerifierOption(v.Value))
	}
	tok, err := c.Exchange(r.Context(), q.Get("code"), opts...)
	if err != nil {
		http.Error(w, "Sign-in failed", http.StatusBadRequest)
		return
	}
	var p Profile
	if name == "github" {
		p, err = githubProfile(r.Context(), tok.AccessToken)
	} else {
		p, err = googleProfile(r.Context(), tok.AccessToken)
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	userID, err := s.UpsertOAuthUser(r.Context(), name, p)
	if err != nil {
		http.Error(w, "Sign-in failed", http.StatusInternalServerError)
		return
	}
	if err := s.CreateSession(r.Context(), w, userID); err != nil {
		http.Error(w, "Sign-in failed", http.StatusInternalServerError)
		return
	}
	next := "/"
	if n, err := r.Cookie("oauth_next"); err == nil {
		next = SafeNext(n.Value)
	}
	for _, n := range []string{"oauth_state", "oauth_next", "oauth_verifier"} {
		http.SetCookie(w, &http.Cookie{Name: n, Path: "/", MaxAge: -1})
	}
	http.Redirect(w, r, next, http.StatusFound)
}

func getJSON(ctx context.Context, url, token string, out any) error {
	req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("User-Agent", "learn-linux")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("%s: %s", url, res.Status)
	}
	return json.NewDecoder(res.Body).Decode(out)
}

func githubProfile(ctx context.Context, token string) (Profile, error) {
	var u struct {
		ID        int64  `json:"id"`
		Login     string `json:"login"`
		Name      string `json:"name"`
		AvatarURL string `json:"avatar_url"`
	}
	if err := getJSON(ctx, "https://api.github.com/user", token, &u); err != nil {
		return Profile{}, err
	}
	var emails []struct {
		Email    string `json:"email"`
		Primary  bool   `json:"primary"`
		Verified bool   `json:"verified"`
	}
	if err := getJSON(ctx, "https://api.github.com/user/emails", token, &emails); err != nil {
		return Profile{}, err
	}
	email := ""
	for _, e := range emails {
		if e.Primary && e.Verified {
			email = e.Email
		}
	}
	for _, e := range emails {
		if email == "" && e.Verified {
			email = e.Email
		}
	}
	if email == "" {
		return Profile{}, errors.New("Your GitHub account has no verified email")
	}
	name := u.Name
	if name == "" {
		name = u.Login
	}
	return Profile{ID: fmt.Sprint(u.ID), Email: email, Name: name, Avatar: u.AvatarURL, Login: u.Login}, nil
}

func googleProfile(ctx context.Context, token string) (Profile, error) {
	var u struct {
		Sub           string `json:"sub"`
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
		Name          string `json:"name"`
		Picture       string `json:"picture"`
	}
	if err := getJSON(ctx, "https://openidconnect.googleapis.com/v1/userinfo", token, &u); err != nil {
		return Profile{}, err
	}
	if u.Email == "" || !u.EmailVerified {
		return Profile{}, errors.New("Your Google account has no verified email")
	}
	name := u.Name
	if name == "" {
		name = u.Email
	}
	return Profile{ID: u.Sub, Email: u.Email, Name: name, Avatar: u.Picture}, nil
}

// DevLogin signs in as the first admin email (DEV_LOGIN=1 only).
func (s *Store) DevLogin(w http.ResponseWriter, r *http.Request) {
	if !s.Cfg.DevLogin {
		http.NotFound(w, r)
		return
	}
	email := "admin@local"
	if len(s.Cfg.AdminEmails) > 0 {
		email = s.Cfg.AdminEmails[0]
	}
	id, err := s.UpsertOAuthUser(r.Context(), "dev", Profile{ID: email, Email: email, Name: "Dev Admin", Login: "devadmin"})
	if err == nil {
		err = s.CreateSession(r.Context(), w, id)
	}
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	http.Redirect(w, r, SafeNext(r.URL.Query().Get("next")), http.StatusSeeOther)
}
