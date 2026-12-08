// Package learn is the learner's side of the data: the path of courses,
// days, unlock rules and progress. Port of src/lib/path.ts, unlock.ts and
// src/lib/server/progress.ts.
package learn

import (
	"slices"
	"strings"
	"time"
)

// I18n is a text in both languages, as stored in jsonb.
type I18n map[string]string

// Pick is the text in lang, then English, then Georgian.
func (t I18n) Pick(lang string) string {
	for _, l := range []string{lang, "en", "ka"} {
		if s := t[l]; s != "" {
			return s
		}
	}
	return ""
}

var levelRank = map[string]int{"beginner": 0, "intermediate": 1, "advanced": 2}

func rank(level string) int {
	if r, ok := levelRank[strings.ToLower(level)]; ok {
		return r
	}
	return 1
}

// PathCourse is what path ordering needs.
type PathCourse interface {
	CourseID() int
	Prereqs() []int
	Level() string
	Position() int
}

// Depths: 0 = needs nothing. Cycles and unknown ids are ignored.
func Depths[T PathCourse](courses []T) map[int]int {
	byID := map[int]T{}
	for _, c := range courses {
		byID[c.CourseID()] = c
	}
	memo := map[int]int{}
	var visit func(id int, seen map[int]bool) int
	visit = func(id int, seen map[int]bool) int {
		if d, ok := memo[id]; ok {
			return d
		}
		c, ok := byID[id]
		if !ok || seen[id] {
			return 0
		}
		seen[id] = true
		d := 0
		for _, p := range c.Prereqs() {
			if _, ok := byID[p]; ok && p != id {
				d = max(d, 1+visit(p, seen))
			}
		}
		delete(seen, id)
		memo[id] = d
		return d
	}
	for _, c := range courses {
		visit(c.CourseID(), map[int]bool{})
	}
	return memo
}

// OrderPath puts courses in path order: prerequisites first, then the admin's
// order (position, 0 = not placed), then level, then id.
func OrderPath[T PathCourse](courses []T) []T {
	// Prerequisites always come first. Among the courses that are ready
	// (all their prerequisites placed), the admin's order (position) wins,
	// then level, then age. Position 0 means "not placed by hand": it sorts
	// after the placed ones, so a new course never jumps the queue.
	less := func(a, b T) bool {
		pa, pb := a.Position(), b.Position()
		if (pa == 0) != (pb == 0) {
			return pb == 0
		}
		if pa != pb {
			return pa < pb
		}
		if x := rank(a.Level()) - rank(b.Level()); x != 0 {
			return x < 0
		}
		return a.CourseID() < b.CourseID()
	}
	byID := map[int]bool{}
	for _, c := range courses {
		byID[c.CourseID()] = true
	}
	placed := map[int]bool{}
	ready := func(c T) bool {
		for _, p := range c.Prereqs() {
			if p != c.CourseID() && byID[p] && !placed[p] {
				return false
			}
		}
		return true
	}
	left := slices.Clone(courses)
	out := make([]T, 0, len(courses))
	for len(left) > 0 {
		best := -1
		for i, c := range left {
			if ready(c) && (best < 0 || less(c, left[best])) {
				best = i
			}
		}
		if best < 0 { // a prerequisite loop: take the smallest and go on
			best = 0
			for i, c := range left {
				if less(c, left[best]) {
					best = i
				}
			}
		}
		placed[left[best].CourseID()] = true
		out = append(out, left[best])
		left = slices.Delete(left, best, best+1)
	}
	return out
}

// UnlockedBy: courses that list id as a prerequisite.
func UnlockedBy[T PathCourse](courses []T, id int) []T {
	var out []T
	for _, c := range courses {
		if slices.Contains(c.Prereqs(), id) {
			out = append(out, c)
		}
	}
	return OrderPath(out)
}

// NextCourse: in path order, the first unfinished course whose known
// prerequisites are all finished; else the first unfinished one.
func NextCourse[T PathCourse](courses []T, done func(int) bool) (T, bool) {
	known := map[int]bool{}
	for _, c := range courses {
		known[c.CourseID()] = true
	}
	ordered := OrderPath(courses)
	for _, c := range ordered {
		if done(c.CourseID()) {
			continue
		}
		ok := true
		for _, p := range c.Prereqs() {
			if known[p] && !done(p) {
				ok = false
			}
		}
		if ok {
			return c, true
		}
	}
	for _, c := range ordered {
		if !done(c.CourseID()) {
			return c, true
		}
	}
	var zero T
	return zero, false
}

// Unlock states of a day.
const (
	Open          = "open"
	AfterPrevious = "after_previous"
	Tomorrow      = "tomorrow"
	NotReady      = "not_ready"
)

// UnlockState says whether day index is open under the course's release rule.
// completedAt returns the previous day's completion time, or zero.
func UnlockState(release string, statuses []string, ids []int, index int, completedAt func(int) time.Time, now time.Time) string {
	if index >= len(statuses) || statuses[index] != "published" {
		return NotReady
	}
	if index == 0 || release == "all" || release == "" {
		return Open
	}
	prev := completedAt(ids[index-1])
	if prev.IsZero() {
		return AfterPrevious
	}
	if release == "daily" {
		py, pm, pd := prev.Local().Date()
		ny, nm, nd := now.Local().Date()
		if py == ny && pm == nm && pd == nd {
			return Tomorrow
		}
	}
	return Open
}
