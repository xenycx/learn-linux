// Re-checks published days against the current verifier rules (VM only, no AI).
// A day that passes keeps its status; its example outputs are refreshed.
// A day that fails stays published (learners are mid-course), but gets a
// `recheck` flag in `verification` and a note, so the autopilot rewrites it.
// The rewrite replaces the live version only once it passes (see WriteDay).
// Port of recheck.ts.
package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/xenycx/learn-linux/internal/workbook"
)

// RecheckNote starts a note that came from a re-check.
const RecheckNote = "Re-check:"

// RecheckNoteFor is the rewrite note for a day that failed the re-check.
func RecheckNoteFor(failures []Failure) string {
	if len(failures) > 8 {
		failures = failures[:8]
	}
	parts := make([]string, len(failures))
	for i, f := range failures {
		p := f.Problem
		if len([]rune(p)) > 140 {
			p = cut(p, 140) + "…"
		}
		parts[i] = f.ID + " (" + f.Phase + "): " + p
	}
	return RecheckNote + " this day was written under older rules and now fails the lab check: " + strings.Join(parts, "; ") + ". " +
		"Rewrite it under the new rules. Each exercise uses its own folder /home/user/<day-folder>/<exercise-id>/. " +
		"Examples use /home/user/<day-folder>/examples/. Never delete ~/answers. " +
		"Every path named in a task must exist after setup. Setups run together in page order, so a setup must only add its own files."
}

// outputs are the example outputs per section index (nil for other sections).
func outputs(wb *workbook.Workbook) []*string {
	out := make([]*string, len(wb.Sections))
	for i, s := range wb.Sections {
		if s.Type == "example" {
			o := ""
			if s.Output != nil {
				o = *s.Output
			}
			out[i] = &o
		}
	}
	return out
}

// RecheckDays re-checks published days. courseID 0 means all courses; force
// also re-checks days already checked with the current rules.
func (d Deps) RecheckDays(ctx context.Context, r Run, courseID int, force bool) (map[string]any, error) {
	q := `select id from course_days where status = 'published' and workbook is not null`
	args := []any{}
	if courseID != 0 {
		args = append(args, courseID)
		q += fmt.Sprintf(" and course_id = $%d", len(args))
	}
	if !force {
		args = append(args, VerifyVersion)
		q += fmt.Sprintf(" and verified_with < $%d", len(args))
	}
	rows, err := d.DB.Query(ctx, q+" order by course_id, day", args...)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int])
	if err != nil {
		return nil, err
	}
	s := "s"
	if len(ids) == 1 {
		s = ""
	}
	r.Log("Re-checking %d published day%s (rules v%d)", len(ids), s, VerifyVersion)
	passed, flagged := 0, 0
	for n, id := range ids {
		if r.Cancelled(ctx) {
			return map[string]any{"passed": passed, "flagged": flagged, "cancelled": true}, nil
		}
		// Read the day fresh: it may have changed while earlier days ran.
		day, err := d.day(ctx, id)
		if err != nil || day.Status != "published" || day.Workbook == nil {
			continue
		}
		c, err := d.course(ctx, day.CourseID)
		if err != nil {
			continue
		}
		lang := ""
		if v, ok := day.Workbook[c.PrimaryLang]; ok && string(v) != "null" {
			lang = c.PrimaryLang
		} else {
			for _, k := range []string{"en", "ka"} {
				if _, ok := day.Workbook[k]; ok {
					lang = k
					break
				}
			}
			for k := range day.Workbook {
				if lang == "" {
					lang = k
				}
			}
		}
		if lang == "" {
			continue
		}
		label := pick(c.Title, fmt.Sprintf("#%d", c.ID), "en", "ka") + fmt.Sprintf(" day %d", day.Day)
		r.Progress("recheck", n+1, len(ids), fmt.Sprintf("Re-checking day %d of %d", n+1, len(ids)))
		var failures []Failure
		wb, perr := workbook.Parse(day.Workbook[lang])
		if perr != nil {
			failures = []Failure{{ID: "workbook", Phase: "format", Problem: "the workbook does not match the format"}}
		} else {
			r.Log("%s: checking", label)
			_, pack := d.subjectOfCourse(ctx, c.ID)
			res, err := d.verify(ctx, r.within("recheck", n+1, len(ids)), wb, pack)
			if err != nil {
				return nil, err
			}
			failures = res.Failures
		}

		if len(failures) == 0 && wb != nil {
			// Passed: keep it live, refresh example outputs if the real run changed them.
			stored, _ := workbook.Parse(day.Workbook[lang])
			before, after := outputs(stored), outputs(wb)
			changed := false
			for i := range after {
				if !sameOut(after[i], before[i]) {
					changed = true
				}
			}
			all := map[string]any{}
			for k, v := range day.Workbook {
				all[k] = v
			}
			if changed {
				all[lang] = wb
				for l, raw := range day.Workbook {
					if l == lang || len(raw) == 0 || string(raw) == "null" {
						continue
					}
					var other map[string]any
					if json.Unmarshal(raw, &other) != nil {
						continue
					}
					if secs, ok := other["sections"].([]any); ok {
						for i, s := range secs {
							m, ok := s.(map[string]any)
							if ok && m["type"] == "example" && i < len(after) && after[i] != nil {
								m["output"] = *after[i]
							}
						}
					}
					all[l] = other
				}
			}
			wasFlagged := IsFlagged(day.Verification)
			clear := wasFlagged && day.Note != nil && strings.HasPrefix(*day.Note, RecheckNote)
			if _, err := d.DB.Exec(ctx, `update course_days set workbook = $2::jsonb, verification = '{"ok":true,"failures":[]}'::jsonb,
				verified_with = $3, note = case when $4 then null else note end where id = $1`,
				day.ID, js(all), VerifyVersion, clear); err != nil {
				return nil, err
			}
			extra := ""
			if changed {
				extra = " (example outputs updated)"
			}
			r.Log("%s: ok%s", label, extra)
			passed++
		} else {
			// Failed: stays published for learners, flagged for a rewrite with a note.
			// autoRetries starts over, so the autopilot retries it once even if it
			// was retried in the past for something else.
			v := map[string]any{"ok": false, "failures": failures, "recheck": true}
			if _, err := d.DB.Exec(ctx, `update course_days set verification = $2::jsonb, verified_with = $3, note = $4, auto_retries = 0 where id = $1`,
				day.ID, js(v), VerifyVersion, RecheckNoteFor(failures)); err != nil {
				return nil, err
			}
			r.Log("%s: FAILS (%d), flagged for a rewrite", label, len(failures))
			flagged++
		}
	}
	r.Log("Done: %d ok, %d flagged", passed, flagged)
	return map[string]any{"passed": passed, "flagged": flagged}, nil
}

func sameOut(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// StaleDays counts published days still checked with older rules (for the
// admin pages). courseIDs nil means all courses; an empty list counts none.
func StaleDays(ctx context.Context, pool *pgxpool.Pool, courseIDs []int) (int, error) {
	q := `select count(*)::int from course_days where status = 'published' and verified_with < $1`
	args := []any{VerifyVersion}
	if courseIDs != nil {
		ids := courseIDs
		if len(ids) == 0 {
			ids = []int{-1}
		}
		q += ` and course_id = any($2)`
		args = append(args, ids)
	}
	var n int
	err := pool.QueryRow(ctx, q, args...).Scan(&n)
	return n, err
}
