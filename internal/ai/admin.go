// Helpers for the admin pages that touch courses, jobs and AI spend.
// Port of src/lib/server/admin.ts, the course create action and the lesson
// editor's "check in VM" action.
package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/xenycx/learn-linux/internal/jobs"
	"github.com/xenycx/learn-linux/internal/workbook"
	"golang.org/x/text/unicode/norm"
)

var (
	slugDrop  = regexp.MustCompile(`[^\w\s-]`)
	slugSpace = regexp.MustCompile(`[\s_-]+`)
)

// Slugify makes a url slug from a title.
func Slugify(s string) string {
	s = strings.ToLower(s)
	s = norm.NFKD.String(s)
	s = slugDrop.ReplaceAllString(s, "")
	s = strings.TrimSpace(s)
	s = slugSpace.ReplaceAllString(s, "-")
	if len(s) > 48 { // only ASCII is left here
		s = s[:48]
	}
	if s == "" {
		s = "course-" + strconv.FormatInt(time.Now().UnixMilli(), 36)
	}
	return s
}

// UniqueSlug is Slugify(base), with -2, -3, ... when it is taken.
func UniqueSlug(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, base string) (string, error) {
	slug := Slugify(base)
	for i := 2; ; i++ {
		var n int
		if err := q.QueryRow(ctx, `select count(*) from courses where slug = $1`, slug).Scan(&n); err != nil {
			return "", err
		}
		if n == 0 {
			return slug, nil
		}
		slug = fmt.Sprintf("%s-%d", Slugify(base), i)
	}
}

// NewCourse is a course to create (the admin form or an idea).
type NewCourse struct {
	Title       string
	Goal        string
	Level       string
	Days        int
	Notes       string
	PrimaryLang string // en or ka
	Release     string // all, on_complete or daily
	Translate   bool
	Prereqs     []int
	IdeaID      int    // 0 = none; else the idea is marked used
	SubjectID   string // "" = linux (learn.DefaultSubject)
}

// CreateCourse stores a draft course. It does not plan it: enqueue
// plan_course with {"courseId": id} for that (the admin form does).
func CreateCourse(ctx context.Context, pool *pgxpool.Pool, n NewCourse) (int, error) {
	if n.PrimaryLang != "ka" {
		n.PrimaryLang = "en"
	}
	if n.Release != "on_complete" && n.Release != "daily" {
		n.Release = "all"
	}
	if n.Prereqs == nil {
		n.Prereqs = []int{}
	}
	if n.SubjectID == "" {
		n.SubjectID = "linux"
	}
	slug, err := UniqueSlug(ctx, pool, n.Title)
	if err != nil {
		return 0, err
	}
	var id int
	err = pool.QueryRow(ctx, `insert into courses (slug, title, brief, primary_lang, prereq_course_ids, settings, idea_id, subject_id)
		values ($1, $2::jsonb, $3::jsonb, $4, $5::jsonb, $6::jsonb, nullif($7, 0), $8) returning id`,
		slug, js(map[string]string{n.PrimaryLang: n.Title}),
		js(brief{Goal: n.Goal, Level: n.Level, Days: n.Days, Notes: n.Notes}),
		n.PrimaryLang, js(n.Prereqs), js(courseSettings{Release: n.Release, Translate: n.Translate}), n.IdeaID, n.SubjectID).Scan(&id)
	if err != nil {
		return 0, err
	}
	if n.IdeaID != 0 {
		if _, err := pool.Exec(ctx, `update course_ideas set used = true where id = $1`, n.IdeaID); err != nil {
			return id, err
		}
	}
	return id, nil
}

// CreateAndPlan creates a course and queues its planning, like the admin form.
func CreateAndPlan(ctx context.Context, pool *pgxpool.Pool, q *jobs.Queue, n NewCourse, by string) (int, error) {
	id, err := CreateCourse(ctx, pool, n)
	if err != nil {
		return 0, err
	}
	_, err = q.Enqueue(ctx, jobs.PlanCourse, map[string]any{"courseId": id}, by)
	return id, err
}

// JobRow is one job for the admin lists, with its AI cost.
type JobRow struct {
	ID         int             `json:"id"`
	Type       string          `json:"type"`
	Payload    map[string]any  `json:"payload"`
	Status     string          `json:"status"`
	Log        []string        `json:"log"`
	Result     json.RawMessage `json:"result"`
	Error      *string         `json:"error"`
	CreatedBy  *string         `json:"createdBy"`
	CreatedAt  time.Time       `json:"createdAt"`
	StartedAt  *time.Time      `json:"startedAt"`
	FinishedAt *time.Time      `json:"finishedAt"`
	Cost       float64         `json:"cost"`
	TokensOut  int             `json:"tokensOut"`
}

// RecentJobs lists the newest jobs. With courseID set, only jobs of that
// course or of its days (dayIDs). limit 0 means 15.
func RecentJobs(ctx context.Context, pool *pgxpool.Pool, courseID *int, dayIDs []int, limit int) ([]JobRow, error) {
	if limit <= 0 {
		limit = 15
	}
	q := `select j.id, j.type, j.payload::text, j.status, j.log::text, j.result::text, j.error, j.created_by, j.created_at, j.started_at, j.finished_at,
		coalesce((select sum(cost_usd)::float from ai_calls a where a.job_id = j.id), 0),
		coalesce((select sum(tokens_out)::int from ai_calls a where a.job_id = j.id), 0)
		from jobs j`
	args := []any{}
	if courseID != nil {
		args = append(args, *courseID)
		q += ` where ((j.payload->>'courseId')::int = $1`
		if len(dayIDs) > 0 {
			args = append(args, dayIDs)
			q += ` or (j.payload->>'dayId')::int = any($2)`
		}
		q += `)`
	}
	args = append(args, limit)
	q += fmt.Sprintf(` order by j.id desc limit $%d`, len(args))
	rows, err := pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (JobRow, error) {
		var j JobRow
		var payload, logText string
		var result *string
		err := r.Scan(&j.ID, &j.Type, &payload, &j.Status, &logText, &result, &j.Error, &j.CreatedBy, &j.CreatedAt, &j.StartedAt, &j.FinishedAt, &j.Cost, &j.TokensOut)
		_ = json.Unmarshal([]byte(payload), &j.Payload)
		_ = json.Unmarshal([]byte(logText), &j.Log)
		if result != nil {
			j.Result = json.RawMessage(*result)
		}
		return j, err
	})
}

// Cost is the AI spend: all time, number of calls, last 30 days.
type Cost struct {
	Total float64 `json:"total"`
	Calls int     `json:"calls"`
	Month float64 `json:"month"`
}

// TotalCost sums ai_calls.
func TotalCost(ctx context.Context, pool *pgxpool.Pool) (Cost, error) {
	var c Cost
	err := pool.QueryRow(ctx, `select coalesce(sum(cost_usd),0)::float, count(*)::int,
		coalesce(sum(cost_usd) filter (where created_at > now() - interval '30 days'),0)::float from ai_calls`).Scan(&c.Total, &c.Calls, &c.Month)
	return c, err
}

// ErrLabBusy: another check or a job is using the lab.
var ErrLabBusy = errors.New("The lab is busy with another check or a job. Try again in a moment.")

// Check is the result of the lesson editor's "check in VM".
type Check struct {
	Only     string    `json:"only"` // the exercise id checked, or "" for all
	OK       bool      `json:"ok"`
	Failures []Failure `json:"failures"`
	Log      []string  `json:"log"`
	Outputs  []*string `json:"outputs"` // real example outputs per section index (null for other sections); empty when only one exercise ran
}

// CheckWorkbook runs one exercise (only != "") or every exercise and example
// of a workbook in fresh lab VMs. Nothing is saved. A bad workbook gives a
// *SchemaError, a busy lab gives ErrLabBusy.
func (d Deps) CheckWorkbook(ctx context.Context, courseID int, raw json.RawMessage, only string) (*Check, error) {
	wb, err := parseWorkbook(raw, "workbook")
	if err != nil {
		return nil, err
	}
	if only != "" {
		var keep []workbook.Section
		for _, s := range wb.Sections {
			if s.Type == "exercise" && s.ID == only {
				keep = append(keep, s)
			}
		}
		if wb.Challenge != nil && wb.Challenge.ID == only {
			keep = []workbook.Section{*wb.Challenge}
		}
		wb.Sections, wb.Challenge = keep, nil
		if len(keep) == 0 {
			return nil, &SchemaError{"No exercise " + only}
		}
	}
	// One lab user at a time (jobs too): the server has little memory.
	if d.Lab == nil {
		return nil, errors.New("no lab configured")
	}
	if d.Lab.Busy(ctx) {
		return nil, ErrLabBusy
	}
	var lines []string
	_, pack := d.subjectOfCourse(ctx, courseID)
	res, err := d.Lab.Verify(pack.labCtx(ctx), wb, NewRun(0, func(s string) { lines = append(lines, strings.TrimSpace(s)) }, nil).events())
	if err != nil {
		return nil, err
	}
	out := &Check{Only: only, OK: res.OK, Failures: res.Failures, Log: lines, Outputs: []*string{}}
	if only == "" {
		out.Outputs = outputs(wb)
	}
	return out, nil
}
