// The generation pipeline: plan a course, write a day with course memory,
// verify and repair, translate, record concepts. Also course suggestions,
// personal review workbooks and placement tests. Port of generate.ts.
package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/xenycx/learn-linux/internal/learn"
	"github.com/xenycx/learn-linux/internal/workbook"
	"golang.org/x/text/unicode/norm"
)

// MaxRepairs is how often a failing day goes back to the AI.
const MaxRepairs = 3

func isSchema(err error) bool {
	var s *SchemaError
	return errors.As(err, &s)
}

// upsertConcepts adds new concepts to the catalog. A new concept belongs to
// subjectID; an existing one keeps its subject.
func (d Deps) upsertConcepts(ctx context.Context, list []Concept, subjectID string) error {
	for _, c := range list {
		if _, err := d.DB.Exec(ctx, `insert into concepts (id, name, description, subject_id) values ($1, $2, $3, $4) on conflict do nothing`, c.ID, c.Name, c.Description, subjectID); err != nil {
			return err
		}
	}
	return nil
}

// prereqConcepts: concept ids the learner of this course already knows from prerequisite courses.
func (d Deps) prereqConcepts(ctx context.Context, prereqIDs []int) ([]string, error) {
	if len(prereqIDs) == 0 {
		return []string{}, nil
	}
	rows, err := d.DB.Query(ctx, `select distinct dc.concept_id from day_concepts dc
		join course_days cd on cd.id = dc.day_id
		where cd.course_id = any($1) and dc.kind = 'introduced'`, prereqIDs)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// PlanCourse asks the AI for the course's days and stores them as planned.
func (d Deps) PlanCourse(ctx context.Context, r Run, courseID int) (map[string]any, error) {
	c, err := d.course(ctx, courseID)
	if err != nil {
		return nil, errors.New("course not found")
	}
	if _, err := d.DB.Exec(ctx, `update courses set status = 'planning' where id = $1`, courseID); err != nil {
		return nil, err
	}
	r.Progress("plan", 0, 1, "Planning")
	known, err := d.prereqConcepts(ctx, c.PrereqIDs)
	if err != nil {
		return nil, err
	}
	// The catalog: this subject's concepts plus what the prerequisites teach.
	subjectID, pack := d.subjectOfCourse(ctx, courseID)
	rows, err := d.DB.Query(ctx, `select id from concepts where subject_id = $1 or id = any($2) limit 800`, subjectID, known)
	if err != nil {
		return nil, err
	}
	catalog, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	title := pick(c.Title, "", "en", "ka")
	r.Log("Planning %q (%d days, %d known concepts)…", title, c.Brief.Days, len(known))
	msgs := []Msg{
		{"system", pack.PlannerSystem()},
		{"user", PlannerUser(PlannerInput{Title: title, Goal: c.Brief.Goal, Level: c.Brief.Level, Days: c.Brief.Days, Notes: c.Brief.Notes, Known: known, Catalog: catalog})},
	}
	var plan *CoursePlan
	for i := 0; i < 3 && plan == nil; i++ {
		raw, err := d.AI.ChatJSON(ctx, msgs, Opts{Label: "plan", JobID: r.JobID})
		if err != nil {
			return nil, err
		}
		p, err := parsePlan(raw)
		if err != nil {
			if !isSchema(err) {
				return nil, err
			}
			r.Log("  schema problem, asking again: %s", err)
			msgs = append(msgs, Msg{"assistant", string(raw)}, Msg{"user", "Invalid format: " + err.Error() + ". Return the complete corrected JSON."})
			continue
		}
		plan = p
	}
	if plan == nil {
		return nil, errors.New("the model did not return a valid plan")
	}
	for i := range plan.Days {
		plan.Days[i].Day = i + 1
	}
	summary := map[string]string{}
	for k, v := range c.Summary {
		summary[k] = v
	}
	summary["en"] = plan.Summary
	err = pgx.BeginFunc(ctx, d.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `delete from course_days where course_id = $1`, courseID); err != nil {
			return err
		}
		for _, day := range plan.Days {
			if _, err := tx.Exec(ctx, `insert into course_days (course_id, day, plan, status) values ($1, $2, $3::jsonb, 'planned')`, courseID, day.Day, js(day)); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `update courses set status = 'planned', summary = $2::jsonb where id = $1`, courseID, js(summary)); err != nil {
			return err
		}
		// The course badge: kept when the admin already wrote one.
		if b := plan.Badge; b != nil && b.NameEn != "" {
			cb := map[string]any{"name": map[string]string{"en": undash(b.NameEn), "ka": undash(b.NameKa)}, "text": map[string]string{"en": undash(b.TextEn), "ka": undash(b.TextKa)},
				"crew": strings.TrimSpace(b.Crew)}
			_, err := tx.Exec(ctx, `update courses set badge = $2::jsonb where id = $1 and badge is null`, courseID, js(cb))
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for _, day := range plan.Days {
		ids := make([]string, len(day.ConceptsIntroduced))
		for i, c := range day.ConceptsIntroduced {
			ids[i] = c.ID
		}
		r.Log("  Day %d: %s [+%s]", day.Day, day.Title, strings.Join(ids, ", "))
	}
	return map[string]any{"days": len(plan.Days)}, nil
}

// memoryFor is the course memory for a day: concepts from prerequisite
// courses and earlier days, and summaries of the recent days.
func (d Deps) memoryFor(ctx context.Context, courseID, dayNo int, prereqIDs []int) (known, recent []string, err error) {
	earlier, err := d.daysOf(ctx, courseID, "day < $2", dayNo)
	if err != nil {
		return nil, nil, err
	}
	var order []string
	when := map[string]string{}
	add := func(id, w string) {
		if _, ok := when[id]; !ok {
			when[id] = w
			order = append(order, id)
		}
	}
	pre, err := d.prereqConcepts(ctx, prereqIDs)
	if err != nil {
		return nil, nil, err
	}
	for _, id := range pre {
		add(id, "prerequisite course")
	}
	for _, day := range earlier {
		// What a day actually taught (recorded after generation), else what it planned to teach.
		rows, err := d.DB.Query(ctx, `select concept_id, kind from day_concepts where day_id = $1`, day.ID)
		if err != nil {
			return nil, nil, err
		}
		type dc struct{ ID, Kind string }
		list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (dc, error) {
			var x dc
			err := r.Scan(&x.ID, &x.Kind)
			return x, err
		})
		if err != nil {
			return nil, nil, err
		}
		var ids []string
		if len(list) > 0 {
			for _, x := range list {
				if x.Kind == "introduced" {
					ids = append(ids, x.ID)
				}
			}
		} else {
			for _, c := range day.Plan.ConceptsIntroduced {
				ids = append(ids, c.ID)
			}
		}
		for _, id := range ids {
			add(id, fmt.Sprintf("day %d", day.Day))
		}
	}
	for _, id := range order {
		known = append(known, id+" ("+when[id]+")")
	}
	start := max(0, len(earlier)-3)
	for _, day := range earlier[start:] {
		s := strings.Join(day.Plan.Objectives, "; ")
		if day.Summary != nil {
			s = *day.Summary
		}
		recent = append(recent, fmt.Sprintf("Day %d (%s): %s", day.Day, day.Plan.Title, s))
	}
	return known, recent, nil
}

func (d Deps) verify(ctx context.Context, r Run, wb *workbook.Workbook, pack Pack) (*Result, error) {
	if d.Lab == nil {
		return nil, errors.New("no lab configured")
	}
	return d.Lab.Verify(pack.labCtx(ctx), wb, r.events())
}

// WriteDay writes one day, checks it in the lab (repairs up to 3 times),
// records its concepts and translates it. A live day that the re-check
// flagged stays live until the rewrite passes.
func (d Deps) WriteDay(ctx context.Context, r Run, dayID int) (map[string]any, error) {
	day, err := d.day(ctx, dayID)
	if err != nil {
		return nil, errors.New("day not found")
	}
	c, err := d.course(ctx, day.CourseID)
	if err != nil {
		return nil, errors.New("course not found")
	}
	allDays, err := d.daysOf(ctx, c.ID, "")
	if err != nil {
		return nil, err
	}
	// A live day the re-check flagged: learners keep the old version (status stays
	// published) until the rewrite passes the lab check.
	live := day.Status == "published" && day.Workbook != nil && IsFlagged(day.Verification)
	setStatus := func(status string) error {
		if live {
			return nil
		}
		_, err := d.DB.Exec(ctx, `update course_days set status = $2, updated_at = now() where id = $1`, dayID, status)
		return err
	}

	if err := setStatus("generating"); err != nil {
		return nil, err
	}
	if r.outer == nil {
		r.Progress("write", 0, 1, fmt.Sprintf("Writing day %d", day.Day))
	}
	lang := c.PrimaryLang
	subjectID, pack := d.subjectOfCourse(ctx, c.ID)
	known, recent, err := d.memoryFor(ctx, c.ID, day.Day, c.PrereqIDs)
	if err != nil {
		return nil, err
	}
	r.Log("Writing Day %d %q in %s. Memory: %d known concepts", day.Day, day.Plan.Title, LangName(lang), len(known))
	plans := make([]DayPlan, len(allDays))
	for i, x := range allDays {
		plans[i] = x.Plan
	}
	note := ""
	if day.Note != nil {
		note = *day.Note
	}
	msgs := []Msg{
		{"system", pack.WriterSystem(lang)},
		{"user", WriterUser(WriterInput{
			CourseTitle: pick(c.Title, "", "en", "ka"), CourseSummary: pick(c.Summary, "", "en"),
			Days: plans, Day: day.Plan, Known: known, Recent: recent, Note: note,
		})},
	}

	raw, err := d.AI.ChatJSON(ctx, msgs, Opts{Label: fmt.Sprintf("write d%d", day.Day), JobID: r.JobID})
	if err != nil {
		return nil, err
	}
	var wb *workbook.Workbook
	var result *Result
	for attempt := 0; attempt <= MaxRepairs; attempt++ {
		parsed, err := parseWorkbook(raw, fmt.Sprintf("day %d", day.Day))
		if err != nil {
			if !isSchema(err) {
				return nil, err
			}
			r.Log("  format problem, asking for a fix: %s", err)
			msgs = append(msgs, Msg{"assistant", string(raw)}, Msg{"user", "Your JSON does not match the required format: " + err.Error() + ". Return the complete corrected workbook JSON."})
			if raw, err = d.AI.ChatJSON(ctx, msgs, Opts{Label: fmt.Sprintf("fix format d%d", day.Day), JobID: r.JobID}); err != nil {
				return nil, err
			}
			continue
		}
		wb = Plain(parsed)
		wb.Day = day.Day
		if err := setStatus("verifying"); err != nil {
			return nil, err
		}
		r.Log("  verifying in the lab (attempt %d)…", attempt+1)
		if result, err = d.verify(ctx, r, wb, pack); err != nil {
			return nil, err
		}
		// Check messages only in Georgian: one more round to add the English
		// half. On the last attempt they don't block the day (they still work).
		if result.OK && attempt < MaxRepairs {
			if f := CheckMessageFailures(wb); len(f) > 0 {
				result = &Result{Failures: f}
			}
		}
		if result.OK || attempt == MaxRepairs {
			break
		}
		r.Log("  %d failing, asking the AI to repair", len(result.Failures))
		if err := setStatus("generating"); err != nil {
			return nil, err
		}
		r.Progress("write", 0, 1, fmt.Sprintf("Repairing day %d", day.Day))
		msgs = append(msgs, Msg{"assistant", string(raw)}, Msg{"user", pack.RepairUser(result.Failures)})
		if raw, err = d.AI.ChatJSON(ctx, msgs, Opts{Label: fmt.Sprintf("repair d%d", day.Day), JobID: r.JobID}); err != nil {
			return nil, err
		}
	}
	if wb == nil {
		_ = setStatus("failed")
		return nil, errors.New("no valid workbook after repairs")
	}

	// Memory: record what this day introduced / reinforced (unknown ids get a catalog entry).
	if err := d.RecordConcepts(ctx, dayID, subjectID, day.Plan, wb); err != nil {
		return nil, err
	}

	verified := result != nil && result.OK
	if live && !verified {
		// Keep the old version live and flagged; the admin decides what to do next.
		v := map[string]any{}
		_ = json.Unmarshal(day.Verification, &v)
		if v == nil {
			v = map[string]any{}
		}
		fails := []Failure{}
		if result != nil {
			fails = result.Failures
		}
		v["rewrite"] = fails
		if _, err := d.DB.Exec(ctx, `update course_days set verification = $2::jsonb, updated_at = now() where id = $1`, dayID, js(v)); err != nil {
			return nil, err
		}
		r.Log("Day %d: rewrite still failing, the old version stays live", day.Day)
		return map[string]any{"verified": verified}, nil
	}
	// Keep the version this rewrite replaces (manual edits included).
	if len(day.Workbook) > 0 {
		if _, err := d.DB.Exec(ctx, `insert into day_versions (day_id, version, workbook, source) values ($1, $2, $3::jsonb, 'ai')`, dayID, day.Version, js(day.Workbook)); err != nil {
			return nil, err
		}
	}
	status := "needs_review"
	switch {
	case live:
		status = "published"
	case verified && c.Settings.Translate:
		status = "translating"
	case verified:
		status = "published"
	}
	var ver any // null when there was no lab run
	if result != nil {
		ver = js(result)
	}
	clearNote := live && day.Note != nil && strings.HasPrefix(*day.Note, RecheckNote)
	if _, err := d.DB.Exec(ctx, `update course_days set workbook = $2::jsonb, summary = $3, verification = $4::jsonb, verified_with = $5,
		version = $6, status = $7, note = case when $8 then null else note end, updated_at = now() where id = $1`,
		dayID, js(map[string]any{lang: wb}), wb.Summary, ver, VerifyVersion, day.Version+1, status, clearNote); err != nil {
		return nil, err
	}
	if verified {
		r.Log("Day %d: verified ✓", day.Day)
	} else {
		r.Log("Day %d: still failing after %d repairs → needs review", day.Day, MaxRepairs)
	}
	if verified && c.Settings.Translate {
		if err := d.TranslateDay(ctx, r, dayID); err != nil {
			return nil, err
		}
	}
	return map[string]any{"verified": verified}, nil
}

// TranslateDay translates a day's prose into the course's other language.
func (d Deps) TranslateDay(ctx context.Context, r Run, dayID int) error {
	day, err := d.day(ctx, dayID)
	var c *course
	if err == nil {
		c, err = d.course(ctx, day.CourseID)
	}
	if err != nil || day.Workbook == nil {
		if err != nil && !errors.Is(err, errNotFound) {
			return err
		}
		return errors.New("nothing to translate")
	}
	from := c.PrimaryLang
	to := OtherLang(from)
	src, err := parseWorkbook(day.Workbook[from], "source workbook")
	if err != nil {
		return err
	}
	// A day learners can already see stays visible while it is translated again.
	if day.Status != "published" {
		if _, err := d.DB.Exec(ctx, `update course_days set status = 'translating' where id = $1`, dayID); err != nil {
			return err
		}
	}
	r.Progress("translate", 0, 1, fmt.Sprintf("Translating day %d", day.Day))
	r.Log("  translating Day %d to %s…", day.Day, LangName(to))
	subjectID, pack := d.subjectOfCourse(ctx, c.ID)
	gl, err := d.glossary(ctx, subjectID)
	if err != nil {
		return err
	}
	prose := src.Prose()
	var out map[string]any
	if err := d.AI.chatInto(ctx, []Msg{{"system", pack.TranslateSystem(from, to, gl)}, {"user", js(prose)}},
		Opts{Label: fmt.Sprintf("translate d%d", day.Day), JobID: r.JobID}, &out); err != nil {
		return err
	}
	tr := stringsOf(out)
	missing := 0
	for k := range prose {
		if _, ok := tr[k]; !ok {
			missing++
		}
	}
	if missing > 0 {
		r.Log("  %d strings left untranslated", missing)
	}
	w, err := workbook.WithProse(*src, tr)
	if err != nil {
		return err
	}
	translated := Plain(&w)
	all := map[string]any{}
	for k, v := range day.Workbook {
		all[k] = v
	}
	all[to] = translated
	if _, err := d.DB.Exec(ctx, `update course_days set workbook = $2::jsonb, status = 'published', updated_at = now() where id = $1`, dayID, js(all)); err != nil {
		return err
	}
	// Course title and summary in the other language, once.
	if c.Title[to] == "" || c.Summary[to] == "" {
		var t map[string]any
		in := map[string]string{"title": pick(c.Title, "", from), "summary": pick(c.Summary, "", from)}
		if err := d.AI.chatInto(ctx, []Msg{{"system", pack.TranslateSystem(from, to, gl)}, {"user", js(in)}},
			Opts{Label: "translate course", JobID: r.JobID, MaxTokens: 4000}, &t); err != nil {
			return err
		}
		title, summary := copyI18n(c.Title), copyI18n(c.Summary)
		setOrDrop(title, to, t["title"])
		setOrDrop(summary, to, t["summary"])
		if _, err := d.DB.Exec(ctx, `update courses set title = $2::jsonb, summary = $3::jsonb where id = $1`, c.ID, js(title), js(summary)); err != nil {
			return err
		}
	}
	r.Log("  Day %d: translated ✓", day.Day)
	return nil
}

func copyI18n(m map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range m {
		out[k] = v
	}
	return out
}

// setOrDrop sets m[k] to v when v is a string, else drops k (like {...m, [k]: undefined} in JSON).
func setOrDrop(m map[string]string, k string, v any) {
	if s, ok := v.(string); ok {
		m[k] = s
	} else {
		delete(m, k)
	}
}

var nonWord = regexp.MustCompile(`[^\p{L}\p{N}]+`)

// NormTitle makes titles comparable: lower case, no accents or punctuation.
func NormTitle(s string) string {
	return strings.TrimSpace(nonWord.ReplaceAllString(norm.NFKD.String(strings.ToLower(s)), " "))
}

type pathCourse struct {
	id      int
	prereqs []int
	level   string
	pos     int
}

func (c pathCourse) CourseID() int  { return c.id }
func (c pathCourse) Prereqs() []int { return c.prereqs }
func (c pathCourse) Level() string  { return c.level }
func (c pathCourse) Position() int  { return c.pos }

// jsNumber is Number(v) of JavaScript for a decoded JSON value (NaN when not a number).
func jsNumber(v any) float64 {
	switch x := v.(type) {
	case nil:
		return 0
	case float64:
		return x
	case bool:
		if x {
			return 1
		}
		return 0
	case string:
		s := strings.TrimSpace(x)
		if s == "" {
			return 0
		}
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			return f
		}
	}
	return math.NaN()
}

func jsString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case nil:
		return "undefined"
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	}
	return fmt.Sprint(v)
}

// SuggestCourses asks the AI for new course ideas that continue the path of
// one subject ("" means linux). Ideas get that subject.
func (d Deps) SuggestCourses(ctx context.Context, r Run, subjectID string) (map[string]any, error) {
	if subjectID == "" {
		subjectID = learn.DefaultSubject
	}
	r.Progress("suggest", 0, 1, "Asking the AI for course ideas")
	pack := LinuxPack
	if sub := d.subjectByID(ctx, subjectID); sub != nil {
		pack = PackFor(sub)
	}
	// All courses: titles of other subjects still count as taken and as prereq names.
	rows, err := d.DB.Query(ctx, `select id, title::text, brief::text, prereq_course_ids::text, position, subject_id from courses`)
	if err != nil {
		return nil, err
	}
	type ex struct {
		id      int
		title   map[string]string
		brief   brief
		prereqs []int
		pos     int
		subject string
	}
	existing, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (ex, error) {
		var e ex
		var t, b, p string
		err := row.Scan(&e.id, &t, &b, &p, &e.pos, &e.subject)
		_ = json.Unmarshal([]byte(t), &e.title)
		_ = json.Unmarshal([]byte(b), &e.brief)
		_ = json.Unmarshal([]byte(p), &e.prereqs)
		return e, err
	})
	if err != nil {
		return nil, err
	}
	// What each course teaches (introduced concepts), so the AI builds on it.
	rows, err = d.DB.Query(ctx, `select cd.course_id, dc.concept_id from day_concepts dc
		join course_days cd on cd.id = dc.day_id join courses c on c.id = cd.course_id
		where dc.kind = 'introduced' and c.subject_id = $1`, subjectID)
	if err != nil {
		return nil, err
	}
	type taughtRow struct {
		course  int
		concept string
	}
	taught, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (taughtRow, error) {
		var t taughtRow
		err := row.Scan(&t.course, &t.concept)
		return t, err
	})
	if err != nil {
		return nil, err
	}
	byID := map[int]ex{}
	var pcs []pathCourse
	for _, e := range existing {
		byID[e.id] = e
		if e.subject == subjectID {
			pcs = append(pcs, pathCourse{e.id, e.prereqs, e.brief.Level, e.pos})
		}
	}
	titleOf := func(id int) string {
		e, ok := byID[id]
		if !ok {
			return "?"
		}
		return pick(e.title, "?", "en", "ka")
	}
	path := learn.OrderPath(pcs)
	pathText := "EMPTY (no courses yet)"
	if len(path) > 0 {
		lines := make([]string, len(path))
		for i, pc := range path {
			e := byID[pc.id]
			pre := make([]string, len(e.prereqs))
			for j, p := range e.prereqs {
				pre[j] = titleOf(p)
			}
			preText := strings.Join(pre, ", ")
			if preText == "" {
				preText = "nothing"
			}
			var cs []string
			seen := map[string]bool{}
			for _, t := range taught {
				if t.course == e.id && !seen[t.concept] {
					seen[t.concept] = true
					cs = append(cs, t.concept)
				}
			}
			if len(cs) > 25 {
				cs = cs[:25]
			}
			teaches := strings.Join(cs, ", ")
			if teaches == "" {
				teaches = e.brief.Goal
			}
			lines[i] = fmt.Sprintf("%d. %s [%s, %d days] needs: %s. Teaches: %s", i+1, titleOf(e.id), e.brief.Level, e.brief.Days, preText, teaches)
		}
		pathText = strings.Join(lines, "\n")
	}
	// Used ideas too (created or dismissed), so the AI does not offer them again.
	rows, err = d.DB.Query(ctx, `select title from course_ideas where not rejected and subject_id = $1 order by id desc limit 300`, subjectID)
	if err != nil {
		return nil, err
	}
	ideas, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	// Rejected ideas, with the admin's reason: never offer anything like them.
	rows, err = d.DB.Query(ctx, `select title, coalesce(reject_reason, '') from course_ideas where rejected and subject_id = $1 order by id desc limit 100`, subjectID)
	if err != nil {
		return nil, err
	}
	var rejected []string
	for rows.Next() {
		var t, why string
		if err := rows.Scan(&t, &why); err != nil {
			rows.Close()
			return nil, err
		}
		ideas = append(ideas, t)
		if why = strings.TrimSpace(why); why != "" {
			t += " (" + why + ")"
		}
		rejected = append(rejected, t)
	}
	rows.Close()
	ideaText := strings.Join(ideas[:len(ideas)-len(rejected)], "; ")
	if ideaText == "" {
		ideaText = "none"
	}
	others, err := d.otherSubjects(ctx, subjectID)
	if err != nil {
		return nil, err
	}
	var res struct {
		Ideas []map[string]any `json:"ideas"`
	}
	if err := d.AI.chatInto(ctx, []Msg{{"system", pack.SuggestSystem()}, {"user", SuggestUserOthers(pathText, ideaText, strings.Join(rejected, "; "), others)}},
		Opts{Label: "suggest courses", JobID: r.JobID, MaxTokens: 8000}, &res); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, e := range existing {
		for _, l := range []string{"en", "ka"} {
			if t := e.title[l]; t != "" {
				seen[NormTitle(t)] = true
			}
		}
	}
	for _, t := range ideas {
		if t != "" {
			seen[NormTitle(t)] = true
		}
	}
	var list []map[string]any
	for _, i := range res.Ideas {
		if !truthy(i["title"]) || !truthy(i["goal"]) {
			continue
		}
		k := NormTitle(jsString(i["title"]))
		if seen[k] {
			continue
		}
		seen[k] = true
		list = append(list, i)
	}
	if len(list) > 10 {
		list = list[:10]
	}
	for _, i := range list {
		level := strings.ToLower(jsString(i["level"]))
		if level != "beginner" && level != "intermediate" && level != "advanced" {
			level = "beginner"
		}
		days := jsNumber(i["days"])
		if math.IsNaN(days) || days == 0 {
			days = 7
		}
		days = math.Min(30, math.Max(3, days))
		rationale := ""
		if s, ok := i["rationale"].(string); ok {
			rationale = s
		} else if i["rationale"] != nil {
			rationale = jsString(i["rationale"])
		}
		prereqs := []string{}
		if arr, ok := i["prereqs"].([]any); ok {
			for _, p := range arr {
				if s, ok := p.(string); ok && strings.TrimSpace(s) != "" {
					prereqs = append(prereqs, s)
				}
			}
			if len(prereqs) > 5 {
				prereqs = prereqs[:5]
			}
		}
		if _, err := d.DB.Exec(ctx, `insert into course_ideas (title, goal, level, days, rationale, prereqs, subject_id) values ($1, $2, $3, $4, $5, $6::jsonb, $7)`,
			jsString(i["title"]), jsString(i["goal"]), level, int(days), rationale, js(prereqs), subjectID); err != nil {
			return nil, err
		}
	}
	dupes := len(res.Ideas) - len(list)
	extra := ""
	if dupes > 0 {
		extra = fmt.Sprintf(" (%d duplicates skipped)", dupes)
	}
	r.Log("%d course ideas added%s", len(list), extra)
	return map[string]any{"count": len(list)}, nil
}

// otherSubjects are the English titles of the site's other subjects (archived ones left out).
func (d Deps) otherSubjects(ctx context.Context, subjectID string) ([]string, error) {
	rows, err := d.DB.Query(ctx, `select coalesce(nullif(title->>'en', ''), nullif(title->>'ka', ''), id) from subjects
		where id <> $1 and status <> 'archived' order by position, id`, subjectID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// WriteReview writes a personal review workbook for a learner's weak concepts.
func (d Deps) WriteReview(ctx context.Context, r Run, reviewID int) error {
	var userID, lang, conceptsText, subjectID string
	err := d.DB.QueryRow(ctx, `select user_id, lang, concepts::text, subject_id from review_workbooks where id = $1`, reviewID).Scan(&userID, &lang, &conceptsText, &subjectID)
	if err != nil {
		return errors.New("review not found")
	}
	var ids []string
	_ = json.Unmarshal([]byte(conceptsText), &ids)
	if _, err := d.DB.Exec(ctx, `update review_workbooks set status = 'generating' where id = $1`, reviewID); err != nil {
		return err
	}
	r.Progress("review", 0, 1, "Writing review workbook")
	rows, err := d.DB.Query(ctx, `select id, name, description from concepts where id = any($1)`, ids)
	if err != nil {
		return err
	}
	weak, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Concept, error) {
		var c Concept
		err := row.Scan(&c.ID, &c.Name, &c.Description)
		return c, err
	})
	if err != nil {
		return err
	}
	rows, err = d.DB.Query(ctx, `select concept_id from user_concepts where user_id = $1 order by strength desc limit 150`, userID)
	if err != nil {
		return err
	}
	known, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	pack := LinuxPack
	if sub := d.subjectByID(ctx, subjectID); sub != nil {
		pack = PackFor(sub)
	}
	msgs := []Msg{{"system", pack.ReviewSystem(lang)}, {"user", ReviewUser(weak, known)}}
	weakIDs := make([]string, len(weak))
	for i, w := range weak {
		weakIDs[i] = w.ID
	}
	r.Log("Review workbook for %s", strings.Join(weakIDs, ", "))
	raw, err := d.AI.ChatJSON(ctx, msgs, Opts{Label: "review", JobID: r.JobID})
	if err != nil {
		return err
	}
	var wb *workbook.Workbook
	for attempt := 0; attempt <= MaxRepairs; attempt++ {
		parsed, err := parseWorkbook(raw, "review")
		if err != nil {
			if !isSchema(err) {
				return err
			}
			msgs = append(msgs, Msg{"assistant", string(raw)}, Msg{"user", "Invalid format: " + err.Error() + ". Return the complete corrected JSON."})
			if raw, err = d.AI.ChatJSON(ctx, msgs, Opts{Label: "review fix", JobID: r.JobID}); err != nil {
				return err
			}
			continue
		}
		wb = Plain(parsed)
		res, err := d.verify(ctx, r, wb, pack)
		if err != nil {
			return err
		}
		if res.OK {
			break
		}
		if attempt == MaxRepairs {
			_, _ = d.DB.Exec(ctx, `update review_workbooks set status = 'failed' where id = $1`, reviewID)
			return errors.New("review workbook did not verify")
		}
		msgs = append(msgs, Msg{"assistant", string(raw)}, Msg{"user", pack.RepairUser(res.Failures)})
		if raw, err = d.AI.ChatJSON(ctx, msgs, Opts{Label: "review repair", JobID: r.JobID}); err != nil {
			return err
		}
	}
	if wb == nil {
		// Same as the old code: ready, but the workbook column stays as it was.
		_, err = d.DB.Exec(ctx, `update review_workbooks set status = 'ready' where id = $1`, reviewID)
	} else {
		_, err = d.DB.Exec(ctx, `update review_workbooks set status = 'ready', workbook = $2::jsonb where id = $1`, reviewID, js(wb))
	}
	if err != nil {
		return err
	}
	r.Log("review ready ✓")
	return nil
}

// ---------------------------------------------------------------------------
// Placement test bank: quiz items and hands-on tasks for one course, written
// from what its days really teach. Tasks are checked in the lab like
// exercises (repaired up to 2 times, then dropped), then translated.

const bankRepairs = 2

// BankMinQuizzes is the fewest quiz items a usable bank has.
const BankMinQuizzes = 4

// shuffleAnswers moves the right answer to a random place, so it is not always A or B.
func shuffleAnswers(b *PlacementBank) {
	for i := range b.Quizzes {
		q := &b.Quizzes[i]
		right := q.Options[q.Answer]
		opts := slices.Clone(q.Options)
		for i := len(opts) - 1; i > 0; i-- {
			j := rand.IntN(i + 1)
			opts[i], opts[j] = opts[j], opts[i]
		}
		q.Options = opts
		q.Answer = slices.Index(opts, right)
	}
}

// tidyBank: unique ids, valid answers, at most 8 quizzes and 3 tasks.
func tidyBank(b *PlacementBank) *PlacementBank {
	seen := map[string]bool{}
	uniq := func(id string) string {
		out := id
		for i := 2; seen[out]; i++ {
			out = fmt.Sprintf("%s-%d", id, i)
		}
		seen[out] = true
		return out
	}
	out := &PlacementBank{Quizzes: []PlacementQuiz{}, Tasks: []PlacementTask{}}
	for _, q := range b.Quizzes {
		if len(q.Options) >= 2 && q.Answer < len(q.Options) {
			q.ID = uniq(q.ID)
			out.Quizzes = append(out.Quizzes, q)
		}
	}
	if len(out.Quizzes) > 8 {
		out.Quizzes = out.Quizzes[:8]
	}
	for _, t := range b.Tasks {
		t.ID = uniq(t.ID)
		out.Tasks = append(out.Tasks, t)
	}
	if len(out.Tasks) > 3 {
		out.Tasks = out.Tasks[:3]
	}
	return out
}

// tasksWorkbook is a bank's tasks as a workbook, so the verifier can run them.
func tasksWorkbook(b *PlacementBank) *workbook.Workbook {
	wb := &workbook.Workbook{Day: 1, Title: "placement", EstimatedMinutes: 10, ConceptsIntroduced: []string{}, ConceptsReinforced: []string{}}
	for _, t := range b.Tasks {
		wb.Sections = append(wb.Sections, workbook.Section{Type: "exercise", ID: t.ID, Task: t.Task, Setup: t.Setup, Check: t.Check, Solution: t.Solution, Hints: t.Hints, Concepts: t.Concepts})
	}
	return wb
}

var spaces = regexp.MustCompile(jsSpace + `+`)

func (d Deps) setBank(ctx context.Context, courseID int, status string, errMsg *string, items any, version *int) error {
	if items == nil {
		_, err := d.DB.Exec(ctx, `insert into placement_banks (course_id, status, error) values ($1, $2, $3)
			on conflict (course_id) do update set status = excluded.status, error = excluded.error, updated_at = now()`, courseID, status, errMsg)
		return err
	}
	_, err := d.DB.Exec(ctx, `insert into placement_banks (course_id, status, error, items, version) values ($1, $2, $3, $4::jsonb, $5)
		on conflict (course_id) do update set status = excluded.status, error = excluded.error, items = excluded.items, version = excluded.version, updated_at = now()`,
		courseID, status, errMsg, js(items), *version)
	return err
}

// WritePlacementBank writes the placement test of a course.
func (d Deps) WritePlacementBank(ctx context.Context, r Run, courseID int) (map[string]any, error) {
	c, err := d.course(ctx, courseID)
	if err != nil {
		return nil, errors.New("course not found")
	}
	days, err := d.daysOf(ctx, courseID, "status = 'published' and workbook is not null")
	if err != nil {
		return nil, err
	}
	if len(days) == 0 {
		return nil, errors.New("the course has no published days to test")
	}
	prevVersion := 0
	_ = d.DB.QueryRow(ctx, `select version from placement_banks where course_id = $1`, courseID).Scan(&prevVersion)
	if err := d.setBank(ctx, courseID, "writing", nil, nil, nil); err != nil {
		return nil, err
	}
	r.Progress("placement", 0, 1, "Writing placement test")

	lang := c.PrimaryLang
	subjectID, pack := d.subjectOfCourse(ctx, courseID)
	title := pick(c.Title, "", lang, "en", "ka")
	known, err := d.prereqConcepts(ctx, c.PrereqIDs)
	if err != nil {
		return nil, err
	}
	// What each day really teaches: plan concepts plus the exercises' tasks.
	dayText := make([]string, 0, len(days))
	for _, day := range days {
		raw, ok := day.Workbook[lang]
		if !ok || string(raw) == "null" {
			raw = firstValue(day.Workbook)
		}
		var wb workbook.Workbook
		_ = json.Unmarshal(raw, &wb)
		if wb.Challenge != nil {
			wb.Challenge.Type = "exercise"
		}
		lines := []string{
			fmt.Sprintf("Day %d: %s", day.Day, wb.Title),
			"  objectives: " + strings.Join(day.Plan.Objectives, "; "),
		}
		nc := make([]string, len(day.Plan.ConceptsIntroduced))
		for i, x := range day.Plan.ConceptsIntroduced {
			nc[i] = x.ID + " (" + x.Name + ": " + x.Description + ")"
		}
		lines = append(lines, "  new concepts: "+strings.Join(nc, "; "))
		for _, e := range wb.Exercises() {
			lines = append(lines, "  - exercise: "+cut(spaces.ReplaceAllString(e.Task, " "), 260))
		}
		for _, q := range wb.Quizzes() {
			lines = append(lines, "  - quiz: "+cut(spaces.ReplaceAllString(q.Question, " "), 160))
		}
		dayText = append(dayText, strings.Join(lines, "\n"))
	}
	r.Log("Placement test for %q (%d days, in %s)", title, len(days), LangName(lang))
	msgs := []Msg{
		{"system", pack.PlacementSystem(lang)},
		{"user", PlacementUser(PlacementInput{Title: title, Summary: pick(c.Summary, "", lang, "en"), Known: known, Days: dayText})},
	}
	raw, err := d.AI.ChatJSON(ctx, msgs, Opts{Label: "placement", JobID: r.JobID})
	if err != nil {
		return nil, err
	}
	var bank *PlacementBank
	failing := map[string]bool{}
	for attempt, fixes := 0, 0; attempt <= bankRepairs; {
		parsed, err := parseBank(raw)
		if err != nil {
			if !isSchema(err) || fixes >= 2 {
				return nil, err
			}
			fixes++
			r.Log("  format problem, asking for a fix: %s", err)
			msgs = append(msgs, Msg{"assistant", string(raw)}, Msg{"user", "Your JSON does not match the required format: " + err.Error() + ". Return the complete corrected JSON."})
			if raw, err = d.AI.ChatJSON(ctx, msgs, Opts{Label: "placement fix", JobID: r.JobID}); err != nil {
				return nil, err
			}
			continue
		}
		bank = plainBank(tidyBank(parsed))
		if len(bank.Tasks) == 0 {
			break
		}
		r.Log("  checking %d task(s) in the lab (attempt %d)…", len(bank.Tasks), attempt+1)
		res, err := d.verify(ctx, r, tasksWorkbook(bank), pack)
		if err != nil {
			return nil, err
		}
		failing = map[string]bool{}
		for _, f := range res.Failures {
			failing[f.ID] = true
		}
		if res.OK || attempt == bankRepairs {
			break
		}
		r.Log("  %d task(s) failing, asking the AI to repair", len(res.Failures))
		msgs = append(msgs, Msg{"assistant", string(raw)}, Msg{"user", pack.PlacementRepairUser(res.Failures)})
		if raw, err = d.AI.ChatJSON(ctx, msgs, Opts{Label: "placement repair", JobID: r.JobID}); err != nil {
			return nil, err
		}
		attempt++
	}
	if bank == nil {
		return nil, errors.New("no valid placement test")
	}
	if len(failing) > 0 {
		var ids []string
		for _, t := range bank.Tasks {
			if failing[t.ID] {
				ids = append(ids, t.ID)
			}
		}
		for id := range failing {
			if !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
		r.Log("  dropping %d task(s) that still fail: %s", len(failing), strings.Join(ids, ", "))
		kept := []PlacementTask{}
		for _, t := range bank.Tasks {
			if !failing[t.ID] {
				kept = append(kept, t)
			}
		}
		bank.Tasks = kept
	}
	shuffleAnswers(bank)
	if len(bank.Quizzes) < BankMinQuizzes {
		msg := fmt.Sprintf("only %d quiz items (need %d)", len(bank.Quizzes), BankMinQuizzes)
		_ = d.setBank(ctx, courseID, "failed", &msg, nil, nil)
		return nil, errors.New(msg)
	}

	items := map[string]*PlacementBank{lang: bank}
	if c.Settings.Translate {
		to := OtherLang(lang)
		r.Log("  translating to %s…", LangName(to))
		gl, err := d.glossary(ctx, subjectID)
		if err != nil {
			return nil, err
		}
		prose := BankProse(bank)
		var out map[string]any
		if err := d.AI.chatInto(ctx, []Msg{{"system", pack.TranslateSystem(lang, to, gl)}, {"user", js(prose)}},
			Opts{Label: "translate placement", JobID: r.JobID}, &out); err != nil {
			return nil, err
		}
		tr := stringsOf(out)
		missing := 0
		for k := range prose {
			if _, ok := tr[k]; !ok {
				missing++
			}
		}
		if missing > 0 {
			r.Log("  %d strings left untranslated", missing)
		}
		tb, err := workbook.WithProse(*bank, tr)
		if err != nil {
			return nil, err
		}
		items[to] = plainBank(&tb)
	}
	version := prevVersion + 1
	if err := d.setBank(ctx, courseID, "ready", nil, items, &version); err != nil {
		return nil, err
	}
	r.Log("Placement test ready ✓ %d quiz items, %d task(s)", len(bank.Quizzes), len(bank.Tasks))
	return map[string]any{"quizzes": len(bank.Quizzes), "tasks": len(bank.Tasks)}, nil
}

// firstValue is the first workbook stored (in JSON key order is lost, so en, then ka, then any).
func firstValue(m map[string]json.RawMessage) json.RawMessage {
	for _, k := range []string{"en", "ka"} {
		if v, ok := m[k]; ok {
			return v
		}
	}
	for _, v := range m {
		return v
	}
	return nil
}

// RecordConcepts stores what a day introduced and reinforced, the memory later
// days and courses build on. Ids the plan does not name get a catalog entry.
func (d Deps) RecordConcepts(ctx context.Context, dayID int, subjectID string, plan DayPlan, wb *workbook.Workbook) error {
	planned := map[string]Concept{}
	for _, x := range plan.ConceptsIntroduced {
		if _, ok := planned[x.ID]; !ok {
			planned[x.ID] = x
		}
	}
	var ups []Concept
	seen := map[string]bool{}
	for _, id := range append(slices.Clone(wb.ConceptsIntroduced), wb.ConceptsReinforced...) {
		if seen[id] {
			continue
		}
		seen[id] = true
		if p, ok := planned[id]; ok {
			ups = append(ups, p)
		} else {
			parts := strings.Split(id, ".")
			ups = append(ups, Concept{ID: id, Name: strings.Join(parts[1:], " ")})
		}
	}
	if err := d.upsertConcepts(ctx, ups, subjectID); err != nil {
		return err
	}
	if _, err := d.DB.Exec(ctx, `delete from day_concepts where day_id = $1`, dayID); err != nil {
		return err
	}
	for _, id := range wb.ConceptsIntroduced {
		if _, err := d.DB.Exec(ctx, `insert into day_concepts (day_id, concept_id, kind) values ($1, $2, 'introduced') on conflict do nothing`, dayID, id); err != nil {
			return err
		}
	}
	for _, id := range wb.ConceptsReinforced {
		if slices.Contains(wb.ConceptsIntroduced, id) {
			continue
		}
		if _, err := d.DB.Exec(ctx, `insert into day_concepts (day_id, concept_id, kind) values ($1, $2, 'reinforced') on conflict do nothing`, dayID, id); err != nil {
			return err
		}
	}
	return nil
}
