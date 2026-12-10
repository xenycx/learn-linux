package social

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/xenycx/learn-linux/internal/db"
	"github.com/xenycx/learn-linux/internal/i18n"
)

// Cert is one certificate (or path milestone).
type Cert struct {
	ID         string
	UserID     string
	Kind       string // course or path
	CourseID   int
	PathID     string
	Title      map[string]string
	Name       string
	Lang       string
	Days       int
	Exercises  int
	HoursEst   float64
	Score      map[string]any
	Outline    map[string][]string
	IssuedAt   time.Time
	Status     string // issued, pending
	Renamed    bool
	RevokedAt  *time.Time
	Reason     string
	Views      int
	Sig        string
	CourseSlug string
}

// Crockford base32 without 0/O/1/I/L/U confusion.
const crock = "23456789ABCDEFGHJKMNPQRSTVWXYZ"

// NewCertID is LW-XXXX-XXXX.
func NewCertID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	out := make([]byte, 8)
	for i := range b {
		out[i] = crock[int(b[i])%len(crock)]
	}
	return "LW-" + string(out[:4]) + "-" + string(out[4:])
}

// NormCertID accepts lower case and missing dashes.
func NormCertID(s string) string {
	s = strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(s), "-", ""))
	s = strings.TrimSuffix(s, ".PNG")
	if len(s) != 10 || !strings.HasPrefix(s, "LW") {
		return ""
	}
	for _, r := range s[2:] {
		if !strings.ContainsRune(crock, r) {
			return ""
		}
	}
	return "LW-" + s[2:6] + "-" + s[6:]
}

func sign(secret []byte, c *Cert) string {
	m := hmac.New(sha256.New, secret)
	fmt.Fprintf(m, "%s|%s|%s|%d|%s|%s|%s|%s|%d|%d|%d", c.ID, c.UserID, c.Kind, c.CourseID, c.PathID, c.Name, c.Title["en"], c.Title["ka"], c.IssuedAt.Unix(), c.Days, c.Exercises)
	return hex.EncodeToString(m.Sum(nil))
}

// Valid checks the signature over the frozen fields.
func (c *Cert) Valid(secret []byte) bool {
	return hmac.Equal([]byte(sign(secret, c)), []byte(c.Sig))
}

const certCols = `c.id, c.user_id, c.kind, c.course_id, c.path_id, c.title_snapshot, c.name_snapshot, c.lang, c.days, c.exercises, c.hours_est, c.score, c.outline,
	c.issued_at, c.status, c.renamed, c.revoked_at, coalesce(c.revoke_reason, ''), c.views, c.sig, coalesce(co.slug, '')`

func scanCert(r interface{ Scan(...any) error }) (*Cert, error) {
	c := &Cert{}
	var hours float32
	err := r.Scan(&c.ID, &c.UserID, &c.Kind, &c.CourseID, &c.PathID, &c.Title, &c.Name, &c.Lang, &c.Days, &c.Exercises, &hours, &c.Score, &c.Outline,
		&c.IssuedAt, &c.Status, &c.Renamed, &c.RevokedAt, &c.Reason, &c.Views, &c.Sig, &c.CourseSlug)
	c.HoursEst = float64(hours)
	return c, err
}

// CertByID reads one certificate (nil when none).
func CertByID(ctx context.Context, q db.Q, id string) (*Cert, error) {
	c, err := scanCert(q.QueryRow(ctx, `select `+certCols+` from certificates c left join courses co on co.id = c.course_id where c.id = $1`, id))
	if db.NotFound(err) {
		return nil, nil
	}
	return c, err
}

// CertsOf lists a learner's certificates, newest first.
func CertsOf(ctx context.Context, q db.Q, userID string) ([]*Cert, error) {
	rows, err := q.Query(ctx, `select `+certCols+` from certificates c left join courses co on co.id = c.course_id where c.user_id = $1 order by c.issued_at desc`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Cert
	for rows.Next() {
		c, err := scanCert(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// CourseCertOf is the learner's certificate for a course (nil when none).
func CourseCertOf(ctx context.Context, q db.Q, userID string, courseID int) (*Cert, error) {
	c, err := scanCert(q.QueryRow(ctx, `select `+certCols+` from certificates c left join courses co on co.id = c.course_id where c.user_id = $1 and c.kind = 'course' and c.course_id = $2`, userID, courseID))
	if db.NotFound(err) {
		return nil, nil
	}
	return c, err
}

// Missing says why a learner can't get a course certificate yet.
type Missing struct {
	Days      int // days not finished
	Exercises int // exercises not passed on terminal days
}

func (m Missing) None() bool { return m.Days == 0 && m.Exercises == 0 }

// CourseMissing checks the trust rule: every day finished, and every
// exercise on a terminal day passed.
func CourseMissing(ctx context.Context, q db.Q, userID string, courseID int) (Missing, error) {
	var m Missing
	rows, err := q.Query(ctx, `select d.id, coalesce(p.status, '') from course_days d left join progress p on p.day_id = d.id and p.user_id = $1 where d.course_id = $2 order by d.day`, userID, courseID)
	if err != nil {
		return m, err
	}
	type day struct {
		id     int
		status string
	}
	var days []day
	for rows.Next() {
		var d day
		if err := rows.Scan(&d.id, &d.status); err != nil {
			rows.Close()
			return m, err
		}
		days = append(days, d)
	}
	rows.Close()
	if len(days) == 0 {
		return Missing{Days: 1}, nil
	}
	for _, d := range days {
		if d.status != "completed" {
			m.Days++
		}
		f, err := DayFactsOf(ctx, q, d.id)
		if err != nil {
			return m, err
		}
		if f.Concept || f.Exercises == 0 {
			continue
		}
		var passed int
		if err := q.QueryRow(ctx, `select count(*)::int from exercise_attempts where user_id = $1 and key like $2 and passed`, userID, fmt.Sprintf("%d:%%", d.id)).Scan(&passed); err != nil {
			return m, err
		}
		m.Exercises += max(0, f.Exercises-passed)
	}
	return m, nil
}

// IssueCourseCert makes the course certificate when the learner qualifies
// and has none yet. It returns the new id ("" when nothing was issued).
func IssueCourseCert(ctx context.Context, q db.Q, secret []byte, userID string, courseID int, lang string) (string, error) {
	if old, err := CourseCertOf(ctx, q, userID, courseID); err != nil || old != nil {
		return "", err
	}
	miss, err := CourseMissing(ctx, q, userID, courseID)
	if err != nil || !miss.None() {
		return "", err
	}
	return issueCourseCert(ctx, q, secret, userID, courseID, lang, "")
}

// IssueCertByAdmin gives a learner a course certificate by hand: no
// completion check and no flag hold. score.issuedBy records the admin.
// It fails when the learner already has one for this course.
func IssueCertByAdmin(ctx context.Context, q db.Q, secret []byte, userID string, courseID int, admin string) (string, error) {
	old, err := CourseCertOf(ctx, q, userID, courseID)
	if err != nil {
		return "", err
	}
	if old != nil {
		return "", fmt.Errorf("This learner already has certificate %s for this course", old.ID)
	}
	if admin == "" {
		admin = "admin"
	}
	return issueCourseCert(ctx, q, secret, userID, courseID, "", admin)
}

// issueCourseCert writes a course certificate. byAdmin is "" for the
// automatic path; else the issuer, and the certificate is issued at once.
func issueCourseCert(ctx context.Context, q db.Q, secret []byte, userID string, courseID int, lang, byAdmin string) (string, error) {
	if !i18n.IsLang(lang) {
		_ = q.QueryRow(ctx, `select lang from users where id = $1`, userID).Scan(&lang)
	}
	c := &Cert{ID: NewCertID(), UserID: userID, Kind: "course", CourseID: courseID, Lang: lang, Outline: map[string][]string{}, Score: map[string]any{}}
	var name, email string
	if err := q.QueryRow(ctx, `select name, email from users where id = $1`, userID).Scan(&name, &email); err != nil {
		return "", err
	}
	c.Name = strings.TrimSpace(name)
	if c.Name == "" {
		c.Name, _, _ = strings.Cut(email, "@")
	}
	var last *time.Time
	var minutes int
	if err := q.QueryRow(ctx, `select c.title, count(d.id)::int, max(p.completed_at), coalesce(sum((d.plan->>'estimated_minutes')::int), 0)::int
		from courses c join course_days d on d.course_id = c.id left join progress p on p.day_id = d.id and p.user_id = $1
		where c.id = $2 group by c.id`, userID, courseID).Scan(&c.Title, &c.Days, &last, &minutes); err != nil {
		return "", err
	}
	c.IssuedAt = time.Now()
	if last != nil && byAdmin == "" {
		c.IssuedAt = *last
	}
	c.IssuedAt = c.IssuedAt.Truncate(time.Second)
	c.HoursEst = math.Round(float64(minutes)/60*10) / 10
	// Day titles in both languages, frozen.
	rows, err := q.Query(ctx, `select d.plan->>'title', coalesce(d.workbook->'en'->>'title', ''), coalesce(d.workbook->'ka'->>'title', '') from course_days d where d.course_id = $1 order by d.day`, courseID)
	if err != nil {
		return "", err
	}
	for rows.Next() {
		var plan, en, ka string
		if err := rows.Scan(&plan, &en, &ka); err != nil {
			rows.Close()
			return "", err
		}
		c.Outline["en"] = append(c.Outline["en"], firstNonEmpty(en, plan))
		c.Outline["ka"] = append(c.Outline["ka"], firstNonEmpty(ka, en, plan))
	}
	rows.Close()
	var firstTry, quizScore, quizTotal int
	if err := q.QueryRow(ctx, `select count(*) filter (where ea.passed)::int, count(*) filter (where ea.passed and ea.attempts = 1)::int
		from exercise_attempts ea where ea.user_id = $1 and split_part(ea.key, ':', 1) in (select id::text from course_days where course_id = $2)`, userID, courseID).Scan(&c.Exercises, &firstTry); err != nil {
		return "", err
	}
	_ = q.QueryRow(ctx, `select coalesce(sum(score), 0)::int, coalesce(sum(total), 0)::int from (select distinct on (day_id) score, total from quiz_results
		where user_id = $1 and day_id in (select id from course_days where course_id = $2) order by day_id, score desc) best`, userID, courseID).Scan(&quizScore, &quizTotal)
	if c.Exercises > 0 {
		c.Score["firstTry"] = firstTry * 100 / c.Exercises
	}
	if quizTotal > 0 {
		c.Score["quiz"] = quizScore * 100 / quizTotal
	}
	// Flags on this course hold the certificate for an admin.
	var flagged bool
	_ = q.QueryRow(ctx, `select exists(select 1 from flags where user_id = $1 and course_id = $2 and status = 'open')`, userID, courseID).Scan(&flagged)
	c.Status = "issued"
	if flagged && byAdmin == "" {
		c.Status = "pending"
	}
	if byAdmin != "" {
		c.Score["issuedBy"] = byAdmin
	}
	if err := insertCert(ctx, q, secret, c); err != nil {
		return "", err
	}
	if c.Status == "pending" {
		return c.ID, Notify(ctx, q, userID, NCertPending, map[string]any{"cert": c.ID, "title": c.Title})
	}
	if err := certIssued(ctx, q, userID, c); err != nil {
		return "", err
	}
	_, err = IssuePathCerts(ctx, q, secret, userID, lang)
	return c.ID, err
}

func certIssued(ctx context.Context, q db.Q, userID string, c *Cert) error {
	if _, err := RecordQuiet(ctx, q, userID, Event{Kind: CertIssued, CourseID: c.CourseID, Ref: c.ID, Data: map[string]any{"kind": c.Kind, "path": c.PathID}}); err != nil {
		return err
	}
	return Notify(ctx, q, userID, NCert, map[string]any{"cert": c.ID, "title": c.Title})
}

func insertCert(ctx context.Context, q db.Q, secret []byte, c *Cert) error {
	c.Sig = sign(secret, c)
	title, _ := json.Marshal(c.Title)
	score, _ := json.Marshal(c.Score)
	outline, _ := json.Marshal(c.Outline)
	_, err := q.Exec(ctx, `insert into certificates (id, user_id, kind, course_id, path_id, title_snapshot, name_snapshot, lang, days, exercises, hours_est, score, outline, issued_at, status, sig)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16) on conflict do nothing`,
		c.ID, c.UserID, c.Kind, c.CourseID, c.PathID, title, c.Name, c.Lang, c.Days, c.Exercises, c.HoursEst, score, outline, c.IssuedAt, c.Status, c.Sig)
	return err
}

// Paths are groups of courses with their own milestone certificate: every
// published course of a level, when there are at least two.
var Paths = []struct{ ID, Level string }{{"basics", "beginner"}, {"admin", "intermediate"}, {"advanced", "advanced"}}

// IssuePathCerts gives path milestones the learner now qualifies for.
func IssuePathCerts(ctx context.Context, q db.Q, secret []byte, userID, lang string) ([]string, error) {
	var out []string
	for _, p := range Paths {
		var has bool
		_ = q.QueryRow(ctx, `select exists(select 1 from certificates where user_id = $1 and kind = 'path' and path_id = $2)`, userID, p.ID).Scan(&has)
		if has {
			continue
		}
		var total, done, days, exercises int
		var last *time.Time
		var hours float64
		err := q.QueryRow(ctx, `select count(*)::int, count(ct.id)::int, coalesce(sum(ct.days), 0)::int, coalesce(sum(ct.exercises), 0)::int, max(ct.issued_at), coalesce(sum(ct.hours_est), 0)::float8
			from courses c left join certificates ct on ct.course_id = c.id and ct.user_id = $1 and ct.kind = 'course' and ct.status = 'issued' and ct.revoked_at is null
			where c.published and c.brief->>'level' = $2`, userID, p.Level).Scan(&total, &done, &days, &exercises, &last, &hours)
		if err != nil {
			return out, err
		}
		if total < 2 || done < total || last == nil {
			continue
		}
		c := &Cert{ID: NewCertID(), UserID: userID, Kind: "path", PathID: p.ID, Lang: lang, Days: days, Exercises: exercises, HoursEst: hours,
			Title: map[string]string{"en": i18n.T("en", "path."+p.ID), "ka": i18n.T("ka", "path."+p.ID)}, Score: map[string]any{"courses": total}, Outline: map[string][]string{},
			IssuedAt: last.Truncate(time.Second), Status: "issued"}
		_ = q.QueryRow(ctx, `select name_snapshot from certificates where user_id = $1 and kind = 'course' order by issued_at desc limit 1`, userID).Scan(&c.Name)
		rows, err := q.Query(ctx, `select c.title from courses c where c.published and c.brief->>'level' = $1 order by c.position, c.id`, p.Level)
		if err != nil {
			return out, err
		}
		for rows.Next() {
			var t map[string]string
			_ = rows.Scan(&t)
			c.Outline["en"] = append(c.Outline["en"], firstNonEmpty(t["en"], t["ka"]))
			c.Outline["ka"] = append(c.Outline["ka"], firstNonEmpty(t["ka"], t["en"]))
		}
		rows.Close()
		if err := insertCert(ctx, q, secret, c); err != nil {
			return out, err
		}
		if err := certIssued(ctx, q, userID, c); err != nil {
			return out, err
		}
		out = append(out, c.ID)
	}
	return out, nil
}

// ApproveCert issues a pending certificate (admin).
func ApproveCert(ctx context.Context, q db.Q, secret []byte, id string) error {
	c, err := CertByID(ctx, q, id)
	if err != nil || c == nil || c.Status != "pending" {
		return err
	}
	if _, err := q.Exec(ctx, `update certificates set status = 'issued' where id = $1`, id); err != nil {
		return err
	}
	_, _ = q.Exec(ctx, `update flags set status = 'cleared' where user_id = $1 and course_id = $2 and status = 'open'`, c.UserID, c.CourseID)
	if err := certIssued(ctx, q, c.UserID, c); err != nil {
		return err
	}
	_, err = IssuePathCerts(ctx, q, secret, c.UserID, c.Lang)
	return err
}

// RevokeCert marks a certificate as removed, with a reason.
func RevokeCert(ctx context.Context, q db.Q, id, reason string) error {
	_, err := q.Exec(ctx, `update certificates set revoked_at = now(), revoke_reason = $2 where id = $1 and revoked_at is null`, id, reason)
	return err
}

// RenameCert puts a new name on a certificate, once.
func RenameCert(ctx context.Context, q db.Q, secret []byte, userID, id, name string) error {
	c, err := CertByID(ctx, q, id)
	if err != nil || c == nil || c.UserID != userID || c.Renamed || c.RevokedAt != nil {
		return err
	}
	c.Name = name
	_, err = q.Exec(ctx, `update certificates set name_snapshot = $2, renamed = true, sig = $3 where id = $1`, id, name, sign(secret, c))
	return err
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}
