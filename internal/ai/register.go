package ai

import (
	"context"
	"fmt"

	"github.com/xenycx/learn-linux/internal/jobs"
)

// Register adds the handlers of all 10 job types to the queue and sets
// q.OnFail to put days, banks and courses back in a state the admin can act
// on. Port of runJob and the catch block in src/lib/server/jobs.ts.
func Register(q *jobs.Queue, d Deps) {
	q.Handle(jobs.PlanCourse, func(ctx context.Context, j *jobs.Job) (any, error) {
		return d.PlanCourse(ctx, RunOf(j), j.Int("courseId"))
	})
	q.Handle(jobs.WriteDay, func(ctx context.Context, j *jobs.Job) (any, error) {
		return d.WriteDay(ctx, RunOf(j), j.Int("dayId"))
	})
	q.Handle(jobs.TranslateDay, func(ctx context.Context, j *jobs.Job) (any, error) {
		return nil, d.TranslateDay(ctx, RunOf(j), j.Int("dayId"))
	})
	q.Handle(jobs.SuggestCourses, func(ctx context.Context, j *jobs.Job) (any, error) {
		sub, _ := j.Payload["subjectId"].(string)
		return d.SuggestCourses(ctx, RunOf(j), sub)
	})
	q.Handle(jobs.WriteReview, func(ctx context.Context, j *jobs.Job) (any, error) {
		return nil, d.WriteReview(ctx, RunOf(j), j.Int("reviewId"))
	})
	q.Handle(jobs.PlacementBank, func(ctx context.Context, j *jobs.Job) (any, error) {
		return d.WritePlacementBank(ctx, RunOf(j), j.Int("courseId"))
	})
	q.Handle(jobs.RecheckDays, func(ctx context.Context, j *jobs.Job) (any, error) {
		// VM only, no AI. Day by day, and it stops when the job is cancelled.
		return d.RecheckDays(ctx, RunOf(j), j.Int("courseId"), truthy(j.Payload["force"]))
	})
	q.Handle(jobs.DraftCast, func(ctx context.Context, j *jobs.Job) (any, error) {
		sub, _ := j.Payload["subjectId"].(string)
		return d.DraftCast(ctx, RunOf(j), sub)
	})
	q.Handle(jobs.CreateFromPrompt, func(ctx context.Context, j *jobs.Job) (any, error) {
		prompt, _ := j.Payload["prompt"].(string)
		sub, _ := j.Payload["subjectId"].(string)
		by, _ := j.Payload["by"].(string)
		return d.CreateFromPrompt(ctx, RunOf(j), q, prompt, sub, by)
	})
	q.Handle(jobs.GenerateCourse, func(ctx context.Context, j *jobs.Job) (any, error) {
		return d.generateCourse(ctx, j)
	})
	q.OnFail = func(ctx context.Context, j *jobs.Job, err error) {
		// A day left mid-way goes back to a state the admin can act on.
		if id := j.Int("dayId"); id != 0 {
			_, _ = d.DB.Exec(ctx, `update course_days set status = 'failed' where id = $1 and status in ('generating','verifying','translating','queued')`, id)
		}
		courseID := j.Int("courseId")
		switch j.Type {
		case jobs.GenerateCourse:
			_, _ = d.DB.Exec(ctx, `update course_days set status = 'failed' where course_id = $1 and status in ('generating','verifying','translating')`, courseID)
		case jobs.PlacementBank:
			_, _ = d.DB.Exec(ctx, `update placement_banks set status = 'failed', error = $2, updated_at = now() where course_id = $1 and status in ('queued','writing')`,
				courseID, cut(err.Error(), 500))
		case jobs.PlanCourse:
			_, _ = d.DB.Exec(ctx, `update courses set status = 'draft' where id = $1`, courseID)
		}
	}
}

// generateCourse writes the days of a course in order, each building on the
// memory of the ones before it.
func (d Deps) generateCourse(ctx context.Context, j *jobs.Job) (any, error) {
	r := RunOf(j)
	courseID := j.Int("courseId")
	fromDay := 1
	if _, ok := j.Payload["fromDay"]; ok {
		fromDay = j.Int("fromDay")
	}
	days, err := d.daysOf(ctx, courseID, "day > $2", fromDay-1)
	if err != nil {
		return nil, err
	}
	// The autopilot passes the exact days to (re)write, including needs_review days it retries.
	var only map[int]bool
	if list, ok := j.Payload["dayIds"].([]any); ok {
		only = map[int]bool{}
		for _, v := range list {
			if f, ok := v.(float64); ok {
				only[int(f)] = true
			}
		}
	}
	regenerate := truthy(j.Payload["regenerate"])
	var todo []*dayRow
	for _, day := range days {
		if only != nil {
			if !only[day.ID] {
				continue
			}
		} else if !regenerate && (day.Status == "published" || day.Status == "needs_review") {
			continue
		}
		todo = append(todo, day)
	}
	done := 0
	for i, day := range todo {
		if j.Cancelled(ctx) {
			return map[string]any{"done": done, "cancelled": true}, nil
		}
		inner := r.within("write", i+1, len(todo))
		inner.Progress("write", i+1, len(todo), fmt.Sprintf("Writing day %d of %d", day.Day, len(days)+fromDay-1))
		if _, err := d.WriteDay(ctx, inner, day.ID); err != nil {
			return nil, err
		}
		done++
	}
	return map[string]any{"done": done}, nil
}
