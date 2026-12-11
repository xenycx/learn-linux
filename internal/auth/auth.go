// Package auth: sessions (a random token in the ll_session cookie, its sha256
// in the sessions table) and users. Same format as the old app, so people
// stay signed in across the switch.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/xenycx/learn-linux/internal/config"
	"github.com/xenycx/learn-linux/internal/db"
)

const SessionCookie = "ll_session"

type User struct {
	ID       string
	Email    string
	Name     string
	Username string // may be empty; see LabName
	Avatar   string
	Role     string
	Lang     string
}

func (u *User) IsAdmin() bool { return u != nil && u.Role == "admin" }

// LabName is the learner's Linux name in the lab.
func (u *User) LabName() string {
	if u.Username != "" {
		return u.Username
	}
	return LinuxUsername(u.Email, u.Name)
}

type Store struct {
	DB  *pgxpool.Pool
	Cfg config.Config
	// OnNew runs once after a new account is made (activity log, handle, invites).
	OnNew func(ctx context.Context, userID string, r *http.Request)
}

func hash(t string) string {
	s := sha256.Sum256([]byte(t))
	return hex.EncodeToString(s[:])
}

func randomToken(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func (s *Store) CreateSession(ctx context.Context, w http.ResponseWriter, userID string) error {
	token := randomToken(32)
	exp := time.Now().Add(30 * 24 * time.Hour)
	if _, err := s.DB.Exec(ctx, `insert into sessions (id, user_id, expires_at) values ($1, $2, $3)`, hash(token), userID, exp); err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{Name: SessionCookie, Value: token, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: s.Cfg.Secure(), Expires: exp})
	return nil
}

const userCols = `u.id, u.email, u.name, coalesce(u.username, ''), coalesce(u.avatar, ''), u.role, u.lang`

func scanUser(row interface{ Scan(...any) error }) (*User, error) {
	u := &User{}
	if err := row.Scan(&u.ID, &u.Email, &u.Name, &u.Username, &u.Avatar, &u.Role, &u.Lang); err != nil {
		return nil, err
	}
	return u, nil
}

// FromRequest is the signed-in user, or nil.
// UserByID loads one user.
func (s *Store) UserByID(ctx context.Context, id string) (*User, error) {
	return scanUser(s.DB.QueryRow(ctx, `select `+userCols+` from users u where u.id = $1`, id))
}

func (s *Store) FromRequest(r *http.Request) *User {
	c, err := r.Cookie(SessionCookie)
	if err != nil || c.Value == "" {
		return nil
	}
	u, err := scanUser(s.DB.QueryRow(r.Context(),
		`select `+userCols+` from sessions s join users u on u.id = s.user_id where s.id = $1 and s.expires_at > now()`, hash(c.Value)))
	if err != nil {
		return nil
	}
	return u
}

func (s *Store) DestroySession(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(SessionCookie); err == nil {
		_, _ = s.DB.Exec(r.Context(), `delete from sessions where id = $1`, hash(c.Value))
	}
	http.SetCookie(w, &http.Cookie{Name: SessionCookie, Value: "", Path: "/", MaxAge: -1})
}

type Profile struct {
	ID, Email, Name, Avatar, Login string
}

// UpsertOAuthUser finds or creates the user for an OAuth identity, linking by email.
func (s *Store) UpsertOAuthUser(ctx context.Context, provider string, p Profile) (string, error) {
	id, _, err := s.upsertOAuthUser(ctx, provider, p)
	return id, err
}

// signIn finds or makes the user and runs OnNew for a new one.
func (s *Store) signIn(r *http.Request, provider string, p Profile) (string, error) {
	id, created, err := s.upsertOAuthUser(r.Context(), provider, p)
	if err == nil && created && s.OnNew != nil {
		s.OnNew(r.Context(), id, r)
	}
	return id, err
}

func (s *Store) upsertOAuthUser(ctx context.Context, provider string, p Profile) (string, bool, error) {
	var userID string
	created := false
	err := s.DB.QueryRow(ctx, `select user_id from oauth_accounts where provider = $1 and provider_user_id = $2`, provider, p.ID).Scan(&userID)
	if err != nil && !db.NotFound(err) {
		return "", false, err
	}
	if userID == "" {
		err = s.DB.QueryRow(ctx, `select id from users where email = $1`, lower(p.Email)).Scan(&userID)
		if err != nil && !db.NotFound(err) {
			return "", false, err
		}
		if userID == "" {
			userID = newUUID()
			role := "learner"
			if s.Cfg.IsAdminEmail(p.Email) {
				role = "admin"
			}
			if _, err := s.DB.Exec(ctx, `insert into users (id, email, name, avatar, oauth_avatar, username, role) values ($1, $2, $3, nullif($4, ''), nullif($4, ''), $5, $6)`,
				userID, lower(p.Email), p.Name, p.Avatar, LinuxUsername(p.Login, p.Email, p.Name), role); err != nil {
				return "", false, err
			}
			created = true
		}
		if _, err := s.DB.Exec(ctx, `insert into oauth_accounts (provider, provider_user_id, user_id) values ($1, $2, $3) on conflict do nothing`, provider, p.ID, userID); err != nil {
			return "", false, err
		}
	}
	if s.Cfg.IsAdminEmail(p.Email) {
		_, _ = s.DB.Exec(ctx, `update users set role = 'admin' where id = $1`, userID)
	}
	if p.Avatar != "" {
		// Keep the provider picture in oauth_avatar. A custom upload (/media/...) stays.
		_, _ = s.DB.Exec(ctx, `update users set oauth_avatar = $2,
			avatar = case when coalesce(avatar, '') like '/media/%' then avatar else $2 end where id = $1`, userID, p.Avatar)
	}
	if p.Login != "" {
		_, _ = s.DB.Exec(ctx, `update users set username = $2 where id = $1`, userID, LinuxUsername(p.Login, p.Email))
	}
	return userID, created, nil
}

func newUUID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b)
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}
