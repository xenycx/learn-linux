package social

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/xenycx/learn-linux/internal/db"
)

// Person is a learner as others see them in lists.
type Person struct {
	ID         string
	Handle     string
	Name       string
	Avatar     string
	AvatarKind string // oauth or crew
	Fav        string // favourite command
	Frame      string // a bought profile frame item id, or ""
	Flair      string // a worn name badge, by name, or ""
}

// Uploaded says the picture is the learner's own upload (/media/avatar/...).
func (p Person) Uploaded() bool { return strings.HasPrefix(p.Avatar, "/media/") }

// Profile is the full profile row.
type Profile struct {
	Person
	Email    string
	Username string
	Bio      string
	Location string
	Goal     string
	TZ       string
	Joined   time.Time
	HandleAt *time.Time
	Banned   bool
	GitHub   string // the GitHub login, when signed in with GitHub
	Settings Settings

	Links     []Link
	Interests []string
	Accent    string // accent key, "" for the favourite command's colour
	Banner    string // worn banner name, "" for none
	Backdrop  string // worn page background name, "" for none
	BannerImg string // uploaded banner URL (/media/banner/...), "" for none
	OAuthAva  string // the sign-in provider's picture, "" for none
}

// Rib is the profile's accent colour as CSS.
func (p *Profile) Rib(favColor string) string {
	if c := AccentColor(p.Accent); c != "" {
		return c
	}
	if favColor != "" {
		return favColor
	}
	// A plain hex: html/template refuses var(...) in a style attribute
	// (it prints ZgotmplZ), which hid banners and backgrounds.
	return "#ffb547"
}

const personCols = `u.id, coalesce(u.handle, ''), u.name, coalesce(u.avatar, ''), u.avatar_kind, coalesce(u.fav_command, ''),
	coalesce((select w.frame from wallets w where w.user_id = u.id), ''), coalesce((select w.flair from wallets w where w.user_id = u.id), '')`

func scanPerson(r interface{ Scan(...any) error }) (Person, error) {
	var p Person
	err := r.Scan(&p.ID, &p.Handle, &p.Name, &p.Avatar, &p.AvatarKind, &p.Fav, &p.Frame, &p.Flair)
	return p, err
}

// LoadProfile reads a profile by user id.
func LoadProfile(ctx context.Context, q db.Q, userID string) (*Profile, error) {
	return loadProfile(ctx, q, `u.id = $1`, userID)
}

// ProfileByHandle reads a profile by handle (nil when none).
func ProfileByHandle(ctx context.Context, q db.Q, handle string) (*Profile, error) {
	p, err := loadProfile(ctx, q, `u.handle = $1`, strings.ToLower(handle))
	if db.NotFound(err) {
		return nil, nil
	}
	return p, err
}

func loadProfile(ctx context.Context, q db.Q, where string, arg any) (*Profile, error) {
	p := &Profile{}
	var gh bool
	var links []byte
	err := q.QueryRow(ctx, `select `+personCols+`, u.email, coalesce(u.username, ''), coalesce(u.bio, ''), coalesce(u.location, ''), coalesce(u.goal, ''),
		u.tz, u.created_at, u.handle_changed_at, u.social_banned, exists(select 1 from oauth_accounts o where o.user_id = u.id and o.provider = 'github'),
		u.links, u.interests, u.accent, coalesce(w.banner, ''), coalesce(w.backdrop, ''),
		u.banner_img, coalesce(u.oauth_avatar, '')
		from users u left join wallets w on w.user_id = u.id where `+where, arg).Scan(&p.ID, &p.Handle, &p.Name, &p.Avatar, &p.AvatarKind, &p.Fav, &p.Frame, &p.Flair, &p.Email, &p.Username, &p.Bio, &p.Location, &p.Goal,
		&p.TZ, &p.Joined, &p.HandleAt, &p.Banned, &gh, &links, &p.Interests, &p.Accent, &p.Banner, &p.Backdrop,
		&p.BannerImg, &p.OAuthAva)
	if err != nil {
		return nil, err
	}
	p.Links = decodeLinks(links)
	if gh {
		p.GitHub = p.Username
	}
	p.Settings = LoadSettings(ctx, q, p.ID)
	return p, nil
}

// OldHandle finds who used a handle in the last 90 days.
func OldHandle(ctx context.Context, q db.Q, handle string) string {
	var cur string
	_ = q.QueryRow(ctx, `select coalesce(u.handle, '') from handle_history h join users u on u.id = h.user_id where h.handle = $1 and h.until > now()`, strings.ToLower(handle)).Scan(&cur)
	return cur
}

var handleRe = regexp.MustCompile(`^[a-z][a-z0-9_-]{2,23}$`)

// Reserved handles: site paths and Linux system names.
var reserved = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`admin administrator api auth en ka u c me placement review root user users tester support help
		bin daemon adm lp sync shutdown halt mail operator games ftp nobody systemd dbus sshd postfix chrony polkitd tss
		badges cert certs feed people boards notifications settings login logout guest learn linux workshop xenyc staff mod moderator
		og assets vm healthz favicon static i invite null undefined anonymous system`) {
		reserved[w] = true
	}
}

// Handle errors.
var (
	ErrHandleBad      = errors.New("handle_bad")
	ErrHandleTaken    = errors.New("handle_taken")
	ErrHandleReserved = errors.New("handle_reserved")
	ErrHandleTooSoon  = errors.New("handle_soon")
)

// CheckHandle validates a handle's shape.
func CheckHandle(h string) error {
	if !handleRe.MatchString(h) {
		return ErrHandleBad
	}
	if reserved[h] {
		return ErrHandleReserved
	}
	return nil
}

func slugify(s string) string {
	s = strings.ToLower(s)
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '-' || r == '_' || r == '.' || r == ' ':
			b.WriteRune('-')
		}
	}
	out := strings.Trim(b.String(), "-_")
	for strings.Contains(out, "--") {
		out = strings.ReplaceAll(out, "--", "-")
	}
	for len(out) > 0 && (out[0] < 'a' || out[0] > 'z') {
		out = out[1:]
	}
	if len(out) > 24 {
		out = strings.TrimRight(out[:24], "-_")
	}
	return out
}

func handleFree(ctx context.Context, q db.Q, h, userID string) bool {
	var taken bool
	_ = q.QueryRow(ctx, `select exists(select 1 from users where handle = $1 and id <> $2) or exists(select 1 from handle_history where handle = $1 and user_id <> $2 and until > now())`, h, userID).Scan(&taken)
	return !taken
}

// EnsureHandle gives a learner a handle if they have none: the GitHub login
// (username) when free, else from the name, else learner-<n>.
func EnsureHandle(ctx context.Context, q db.Q, userID string) (string, error) {
	var cur, username, name string
	if err := q.QueryRow(ctx, `select coalesce(handle, ''), coalesce(username, ''), name from users where id = $1`, userID).Scan(&cur, &username, &name); err != nil {
		return "", err
	}
	if cur != "" {
		return cur, nil
	}
	for _, c := range []string{slugify(username), slugify(name)} {
		if CheckHandle(c) == nil && handleFree(ctx, q, c, userID) {
			if _, err := q.Exec(ctx, `update users set handle = $2 where id = $1 and handle is null`, userID, c); err == nil {
				return c, nil
			}
		}
	}
	var n int
	_ = q.QueryRow(ctx, `select count(*)::int + 1 from users where handle like 'learner-%'`).Scan(&n)
	for i := 0; i < 50; i++ {
		c := fmt.Sprintf("learner-%d", n+i)
		if handleFree(ctx, q, c, userID) {
			if _, err := q.Exec(ctx, `update users set handle = $2 where id = $1 and handle is null`, userID, c); err == nil {
				return c, nil
			}
		}
	}
	return "", ErrHandleTaken
}

// ChangeHandle sets a new handle: once every 30 days; the old one redirects for 90.
func ChangeHandle(ctx context.Context, tx pgx.Tx, userID, h string) error {
	h = strings.ToLower(strings.TrimSpace(h))
	if err := CheckHandle(h); err != nil {
		return err
	}
	var cur string
	var at *time.Time
	if err := tx.QueryRow(ctx, `select coalesce(handle, ''), handle_changed_at from users where id = $1 for update`, userID).Scan(&cur, &at); err != nil {
		return err
	}
	if cur == h {
		return nil
	}
	if at != nil && time.Since(*at) < 30*24*time.Hour {
		return ErrHandleTooSoon
	}
	if !handleFree(ctx, tx, h, userID) {
		return ErrHandleTaken
	}
	if cur != "" {
		if _, err := tx.Exec(ctx, `insert into handle_history (handle, user_id, until) values ($1, $2, now() + interval '90 days')
			on conflict (handle) do update set user_id = $2, until = now() + interval '90 days'`, cur, userID); err != nil {
			return err
		}
	}
	_, _ = tx.Exec(ctx, `delete from handle_history where handle = $1`, h)
	_, err := tx.Exec(ctx, `update users set handle = $2, handle_changed_at = now() where id = $1`, userID, h)
	return err
}

// Goals a learner can pick.
var Goals = []string{"job", "rhcsa", "studies", "fun", "work"}

// Fields are the editable profile fields.
type Fields struct {
	Name, Bio, Location, Goal, Fav, AvatarKind string
}

// Clean trims and limits the fields. It returns false when a field is too long.
func (f *Fields) Clean() bool {
	tr := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	f.Name, f.Location, f.Goal = tr(f.Name), tr(f.Location), strings.TrimSpace(f.Goal)
	f.Bio = strings.TrimSpace(strings.ReplaceAll(f.Bio, "\r", ""))
	if f.AvatarKind != "crew" {
		f.AvatarKind = "oauth"
	}
	return utf8.RuneCountInString(f.Name) >= 1 && utf8.RuneCountInString(f.Name) <= 40 && utf8.RuneCountInString(f.Bio) <= 160 &&
		utf8.RuneCountInString(f.Location) <= 40 && utf8.RuneCountInString(f.Goal) <= 40 && len(f.Fav) <= 24
}

// SaveFields stores them.
func SaveFields(ctx context.Context, q db.Q, userID string, f Fields) error {
	_, err := q.Exec(ctx, `update users set name = $2, bio = nullif($3, ''), location = nullif($4, ''), goal = nullif($5, ''), fav_command = nullif($6, ''), avatar_kind = $7 where id = $1`,
		userID, f.Name, f.Bio, f.Location, f.Goal, f.Fav, f.AvatarKind)
	return err
}
