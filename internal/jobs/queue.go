// Package jobs is a small Postgres job queue with one in-process worker,
// one job at a time (server lab VMs need memory). Same table and statuses
// as the old src/lib/server/jobs.ts. Rows are claimed with FOR UPDATE SKIP
// LOCKED, so two instances would also be safe.
package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Types of jobs.
const (
	PlanCourse       = "plan_course"
	WriteDay         = "write_day"
	TranslateDay     = "translate_day"
	GenerateCourse   = "generate_course"
	SuggestCourses   = "suggest_courses"
	WriteReview      = "write_review"
	PlacementBank    = "placement_bank"
	RecheckDays      = "recheck_days"
	DraftCast        = "draft_cast"
	CreateFromPrompt = "create_from_prompt"
)

// Job is a claimed row.
type Job struct {
	ID      int
	Type    string
	Payload map[string]any
	q       *Queue
}

// Int reads a number from the payload (0 when missing).
func (j *Job) Int(key string) int {
	switch v := j.Payload[key].(type) {
	case float64:
		return int(v)
	case int:
		return v
	}
	return 0
}

// Bool reads a flag from the payload.
func (j *Job) Bool(key string) bool { b, _ := j.Payload[key].(bool); return b }

// Log appends a stamped line to the job's log.
func (j *Job) Log(format string, args ...any) {
	line := time.Now().UTC().Format("15:04:05") + " " + fmt.Sprintf(format, args...)
	b, _ := json.Marshal([]string{line})
	if _, err := j.q.DB.Exec(context.Background(), `update jobs set log = log || $2::jsonb where id = $1`, j.ID, string(b)); err != nil {
		log.Printf("job log: %v", err)
	}
}

// Progress stores where a long job is, for the live view in admin.
func (j *Job) Progress(step string, cur, total int, label string) {
	p, _ := json.Marshal(map[string]any{"step": step, "current": cur, "total": total, "label": label, "at": time.Now().UnixMilli()})
	_, _ = j.q.DB.Exec(context.Background(), `update jobs set result = jsonb_set(coalesce(result, '{}'::jsonb), '{progress}', $2::jsonb) where id = $1 and status = 'running'`, j.ID, string(p))
}

// Cancelled says whether the admin cancelled the job.
func (j *Job) Cancelled(ctx context.Context) bool {
	var s string
	_ = j.q.DB.QueryRow(ctx, `select status from jobs where id = $1`, j.ID).Scan(&s)
	return s == "cancelled"
}

// Handler runs one job type. The result is stored as json.
type Handler func(ctx context.Context, j *Job) (any, error)

type Queue struct {
	DB       *pgxpool.Pool
	handlers map[string]Handler
	kick     chan struct{}
	mu       sync.Mutex
	running  bool
	// OnFail cleans up after a failed job (day status and so on).
	OnFail func(ctx context.Context, j *Job, err error)
}

func New(pool *pgxpool.Pool) *Queue {
	return &Queue{DB: pool, handlers: map[string]Handler{}, kick: make(chan struct{}, 1)}
}

func (q *Queue) Handle(typ string, h Handler) { q.handlers[typ] = h }

// Enqueue adds a job and wakes the worker.
func (q *Queue) Enqueue(ctx context.Context, typ string, payload map[string]any, createdBy string) (int, error) {
	if payload == nil {
		payload = map[string]any{}
	}
	var by any
	if createdBy != "" {
		by = createdBy
	}
	var id int
	err := q.DB.QueryRow(ctx, `insert into jobs (type, payload, created_by) values ($1, $2, $3) returning id`, typ, payload, by).Scan(&id)
	if err == nil {
		q.Kick()
	}
	return id, err
}

// Kick wakes the worker.
func (q *Queue) Kick() {
	select {
	case q.kick <- struct{}{}:
	default:
	}
}

// Busy: a job is queued or running.
func (q *Queue) Busy(ctx context.Context) bool {
	var n int
	_ = q.DB.QueryRow(ctx, `select count(*) from jobs where status in ('queued','running')`).Scan(&n)
	return n > 0
}

// Run is the worker loop. Jobs left "running" by a previous process go back
// to the queue first.
func (q *Queue) Run(ctx context.Context) {
	for _, s := range []string{
		`update jobs set status = 'queued' where status = 'running'`,
		`update course_days set status = 'failed' where status in ('generating','verifying','translating')`,
		`update placement_banks set status = 'queued' where status = 'writing'`,
	} {
		if _, err := q.DB.Exec(ctx, s); err != nil {
			log.Printf("jobs: %v", err)
		}
	}
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		q.drain(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-q.kick:
		}
	}
}

func (q *Queue) claim(ctx context.Context) (*Job, error) {
	j := &Job{q: q}
	err := q.DB.QueryRow(ctx, `update jobs set status = 'running', started_at = now()
		where id = (select id from jobs where status = 'queued' order by id for update skip locked limit 1)
		returning id, type, payload`).Scan(&j.ID, &j.Type, &j.Payload)
	if err != nil {
		return nil, err
	}
	return j, nil
}

func (q *Queue) drain(ctx context.Context) {
	for ctx.Err() == nil {
		j, err := q.claim(ctx)
		if err != nil {
			return // no rows, or the db is down: try again on the next tick
		}
		q.mu.Lock()
		q.running = true
		q.mu.Unlock()
		res, err := q.run(ctx, j)
		q.mu.Lock()
		q.running = false
		q.mu.Unlock()
		if err != nil {
			log.Printf("job %d (%s) failed: %v", j.ID, j.Type, err)
			j.Log("ERROR: %v", err)
			msg := err.Error()
			if len(msg) > 4000 {
				msg = msg[:4000]
			}
			_, _ = q.DB.Exec(context.Background(), `update jobs set status = 'failed', error = $2, finished_at = now() where id = $1`, j.ID, msg)
			if q.OnFail != nil {
				q.OnFail(context.Background(), j, err)
			}
			continue
		}
		b, _ := json.Marshal(res)
		_, _ = q.DB.Exec(context.Background(), `update jobs set status = case when status = 'cancelled' then 'cancelled' else 'done' end,
			result = coalesce(result, '{}'::jsonb) - 'progress' || coalesce($2::jsonb, '{}'::jsonb), finished_at = now() where id = $1`, j.ID, nullJSON(b))
	}
}

func nullJSON(b []byte) any {
	if len(b) == 0 || string(b) == "null" {
		return nil
	}
	if b[0] != '{' { // keep result an object
		w, _ := json.Marshal(map[string]json.RawMessage{"value": b})
		return string(w)
	}
	return string(b)
}

func (q *Queue) run(ctx context.Context, j *Job) (res any, err error) {
	h := q.handlers[j.Type]
	if h == nil {
		return nil, fmt.Errorf("unknown job type %s", j.Type)
	}
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	return h(ctx, j)
}

// ErrCancelled is returned by handlers that stop because of a cancel.
var ErrCancelled = errors.New("cancelled")
