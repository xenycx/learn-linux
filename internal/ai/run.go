package ai

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/xenycx/learn-linux/internal/jobs"
	"github.com/xenycx/learn-linux/internal/lab"
	"github.com/xenycx/learn-linux/internal/workbook"
)

// Lab is what the pipeline needs from the lab (lab.Client does it).
type Lab interface {
	Verify(ctx context.Context, wb *workbook.Workbook, ev lab.Events) (*lab.Result, error)
	Busy(ctx context.Context) bool
}

// Result of a lab check (ok and failures).
type Result = lab.Result

// Deps is what the pipeline needs.
type Deps struct {
	DB  *pgxpool.Pool
	AI  *Client
	Lab Lab
}

// Run is the job a step runs in: its id, log and live progress. The zero
// value works (no job, no log).
type Run struct {
	JobID     int
	log       func(string)
	progress  func(step string, cur, total int, label string)
	cancelled func(ctx context.Context) bool
	// outer keeps the bar of a longer job (day 3 of 8) while inner steps
	// (checking exercise 4 of 6) only change the label.
	outer *bar
}

type bar struct {
	step       string
	cur, total int
}

// RunOf makes a Run that logs into a job.
func RunOf(j *jobs.Job) Run {
	return Run{
		JobID:     j.ID,
		log:       func(s string) { j.Log("%s", s) },
		progress:  j.Progress,
		cancelled: j.Cancelled,
	}
}

// NewRun makes a Run from plain functions (any may be nil), for callers outside the queue.
func NewRun(jobID int, log func(string), progress func(step string, cur, total int, label string)) Run {
	return Run{JobID: jobID, log: log, progress: progress}
}

// Log writes a line to the job log.
func (r Run) Log(format string, args ...any) {
	if r.log != nil {
		r.log(fmt.Sprintf(format, args...))
	}
}

// Progress shows where the job is. Inside an outer bar only the label changes.
func (r Run) Progress(step string, cur, total int, label string) {
	if r.progress == nil {
		return
	}
	if r.outer != nil {
		r.progress(r.outer.step, r.outer.cur, r.outer.total, label)
		return
	}
	r.progress(step, cur, total, label)
}

// within returns a Run whose progress keeps this bar.
func (r Run) within(step string, cur, total int) Run {
	r.outer = &bar{step, cur, total}
	return r
}

// Cancelled says whether the admin cancelled the job.
func (r Run) Cancelled(ctx context.Context) bool {
	return r.cancelled != nil && r.cancelled(ctx)
}

// events turns the run into lab events.
func (r Run) events() lab.Events {
	return lab.Events{Log: func(s string) { r.Log("%s", s) }, Progress: r.Progress}
}
