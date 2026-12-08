package social

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/xenycx/learn-linux/internal/crew"
	"github.com/xenycx/learn-linux/internal/db"
)

// Badge is one badge in the catalog. Texts live in i18n under
// badge.<key>.name and badge.<key>.text.
type Badge struct {
	ID     string
	Group  string // start, progress, skill, streak, crew, course, social
	Family string // colour: a crew family, or "special"
	Tiers  []int  // thresholds; one value means no tiers
	Glyph  string // short mono text in the keycap
	Face   string // a crew face instead of the glyph
	Key    string // i18n key (badge.<Key>.name); defaults to ID
	Arg    string // i18n argument (a family name key, a course title)
	Have   func(st *Stats) int
	// Course badges carry their own texts.
	Name, Text map[string]string
}

// Tiered: bronze, silver, gold.
func (b Badge) Tiered() bool { return len(b.Tiers) > 1 }

// TierOf is how many thresholds n reaches.
func (b Badge) TierOf(n int) int {
	t := 0
	for _, x := range b.Tiers {
		if n >= x {
			t++
		}
	}
	return t
}

// Need is the threshold of the next tier above tier (0 when maxed).
func (b Badge) Need(tier int) int {
	if tier >= len(b.Tiers) {
		return 0
	}
	return b.Tiers[tier]
}

// Color is the rim colour. A course badge with a subject cast face takes
// that member's family colour.
func (b Badge) Color() string {
	if c, ok := crew.Families[b.Family]; ok {
		return c
	}
	if b.Face != "" && crew.SubjectOf(b.Face) != crew.Linux {
		return crew.Get(b.Face).Color()
	}
	return "#ecebf2"
}

func (b Badge) I18nKey() string {
	if b.Key != "" {
		return b.Key
	}
	return b.ID
}

// Stats are the learner's counters, read once per check.
type Stats struct {
	Exercises, ReviewExercises int
	NoHints, FirstTry          int
	Comeback                   bool
	Days, Courses              int
	CoursesDone                map[int]bool
	Challenges                 int
	Quizzes, FullQuizzes       int
	PerfectDays                int
	Reviews                    int
	Placement                  bool
	ProfileSet                 bool
	LabUsed                    bool
	Longest, WeekLongest       int
	FreezesUsed                int
	Repaired                   bool
	Met                        map[string]bool // crew keys: "ls", and "git:commit" for subject casts
	Mastered                   map[string]bool // crew families fully mastered
	Follows, KudosGiven        int
	KudosGot                   int
	Invites                    int
}

func n(b bool) int {
	if b {
		return 1
	}
	return 0
}

// linuxMet counts met members of the Linux crew (keys without a subject).
func (st *Stats) linuxMet() int {
	c := 0
	for k := range st.Met {
		if crew.SubjectOf(k) == crew.Linux {
			c++
		}
	}
	return c
}

func (st *Stats) metIn(fam string) (have, all int) {
	for _, m := range crew.All() {
		if m.Family == fam {
			all++
			if st.Met[m.Name] {
				have++
			}
		}
	}
	return
}

// Catalog is every badge in display order. Course badges are added from the db.
func Catalog() []Badge {
	out := []Badge{
		{ID: "first-login", Group: "start", Family: "nav", Glyph: "~", Tiers: []int{1}, Have: func(s *Stats) int { return n(s.LabUsed) }},
		{ID: "first-command", Group: "start", Family: "nav", Glyph: "$_", Tiers: []int{1}, Have: func(s *Stats) int { return min(1, s.Exercises) }},
		{ID: "first-day", Group: "start", Family: "nav", Glyph: "1d", Tiers: []int{1}, Have: func(s *Stats) int { return min(1, s.Days) }},
		{ID: "first-quiz", Group: "start", Family: "nav", Glyph: "?", Tiers: []int{1}, Have: func(s *Stats) int { return min(1, s.Quizzes) }},
		{ID: "placement", Group: "start", Family: "nav", Glyph: "<>", Tiers: []int{1}, Have: func(s *Stats) int { return n(s.Placement) }},
		{ID: "profile-set", Group: "start", Family: "nav", Glyph: "@", Tiers: []int{1}, Have: func(s *Stats) int { return n(s.ProfileSet) }},

		{ID: "exercises", Group: "progress", Family: "files", Glyph: "#", Tiers: []int{10, 100, 500}, Have: func(s *Stats) int { return s.Exercises }},
		{ID: "days", Group: "progress", Family: "files", Glyph: "++", Tiers: []int{5, 30, 100}, Have: func(s *Stats) int { return s.Days }},
		{ID: "courses", Group: "progress", Family: "files", Glyph: "{}", Tiers: []int{1, 5, 15}, Have: func(s *Stats) int { return s.Courses }},
		{ID: "challenges", Group: "progress", Family: "files", Glyph: "!!", Tiers: []int{1, 10, 40}, Have: func(s *Stats) int { return s.Challenges }},
		{ID: "quizzes", Group: "progress", Family: "files", Glyph: "?!", Tiers: []int{5, 30, 100}, Have: func(s *Stats) int { return s.FullQuizzes }},

		{ID: "no-hints", Group: "skill", Family: "system", Glyph: "-q", Tiers: []int{10, 50, 200}, Have: func(s *Stats) int { return s.NoHints }},
		{ID: "first-try", Group: "skill", Family: "system", Glyph: "1x", Tiers: []int{10, 50, 200}, Have: func(s *Stats) int { return s.FirstTry }},
		{ID: "perfect-day", Group: "skill", Family: "system", Glyph: "**", Tiers: []int{1}, Have: func(s *Stats) int { return min(1, s.PerfectDays) }},
		{ID: "comeback", Group: "skill", Family: "system", Glyph: "^R", Tiers: []int{1}, Have: func(s *Stats) int { return n(s.Comeback) }},
		{ID: "reviewer", Group: "skill", Family: "system", Glyph: "<<", Tiers: []int{1}, Have: func(s *Stats) int { return min(1, s.Reviews) }},
	}
	for _, f := range crew.FamilyOrder {
		fam := f
		out = append(out, Badge{ID: "mastery-" + fam, Key: "mastery", Arg: "fam." + fam, Group: "skill", Family: fam, Face: familyFace(fam), Tiers: []int{1},
			Have: func(s *Stats) int { return n(s.Mastered[fam]) }})
	}
	out = append(out,
		Badge{ID: "streak", Group: "streak", Family: "users", Glyph: ">>", Tiers: []int{7, 30, 100}, Have: func(s *Stats) int { return s.Longest }},
		Badge{ID: "streak-365", Group: "streak", Family: "special", Glyph: "365", Tiers: []int{365}, Have: func(s *Stats) int { return s.Longest }},
		Badge{ID: "week-goal", Group: "streak", Family: "users", Glyph: "wk", Tiers: []int{4, 12, 52}, Have: func(s *Stats) int { return s.WeekLongest }},
		Badge{ID: "frozen", Group: "streak", Family: "users", Glyph: "^S", Tiers: []int{1}, Have: func(s *Stats) int { return min(1, s.FreezesUsed) }},
		Badge{ID: "repaired", Group: "streak", Family: "users", Glyph: "^Q", Tiers: []int{1}, Have: func(s *Stats) int { return n(s.Repaired) }},
	)
	for _, f := range crew.FamilyOrder {
		fam := f
		_, all := (&Stats{}).metIn(fam)
		out = append(out, Badge{ID: "crew-" + fam, Key: "crew-family", Arg: "fam." + fam, Group: "crew", Family: fam, Face: familyFace(fam), Tiers: []int{all},
			Have: func(s *Stats) int { h, _ := s.metIn(fam); return h }})
	}
	total := len(crew.All())
	out = append(out,
		Badge{ID: "crew-all", Group: "crew", Family: "special", Glyph: "*", Tiers: []int{total}, Have: func(s *Stats) int { return s.linuxMet() }},
		Badge{ID: "crew-old", Group: "crew", Family: "help", Glyph: "70s", Tiers: []int{10}, Have: func(s *Stats) int {
			c := 0
			for name := range s.Met {
				if crew.SubjectOf(name) != crew.Linux {
					continue
				}
				if y := crew.Get(name).Year; y > 0 && y < 1980 {
					c++
				}
			}
			return c
		}},
		Badge{ID: "crew-50", Group: "crew", Family: "help", Glyph: "50", Tiers: []int{50}, Have: func(s *Stats) int { return s.linuxMet() }},

		Badge{ID: "first-follow", Group: "social", Family: "network", Glyph: "->", Tiers: []int{1}, Have: func(s *Stats) int { return min(1, s.Follows) }},
		Badge{ID: "kudos-give", Group: "social", Family: "network", Glyph: `\a`, Tiers: []int{10, 50}, Have: func(s *Stats) int { return s.KudosGiven }},
		Badge{ID: "kudos-get", Group: "social", Family: "network", Glyph: `\a`, Tiers: []int{10, 100}, Have: func(s *Stats) int { return s.KudosGot }},
		Badge{ID: "invite", Group: "social", Family: "network", Glyph: "+1", Tiers: []int{1}, Have: func(s *Stats) int { return min(1, s.Invites) }},
	)
	return out
}

func familyFace(fam string) string {
	pick := map[string]string{"nav": "cd", "files": "cp", "text": "grep", "users": "sudo", "system": "ps", "network": "ssh", "help": "man"}
	return pick[fam]
}

// CourseBadge is what the AI writes with a course plan (courses.badge).
type CourseBadge struct {
	Name map[string]string `json:"name"`
	Text map[string]string `json:"text"`
	Crew string            `json:"crew"`
}

// courseBadges are the badges of published courses, cached for a minute.
var courseCache struct {
	sync.Mutex
	at   time.Time
	list []Badge
}

// CourseBadges reads course badges (one per published course).
func CourseBadges(ctx context.Context, q db.Q) []Badge {
	courseCache.Lock()
	defer courseCache.Unlock()
	if time.Since(courseCache.at) < time.Minute && courseCache.list != nil {
		return courseCache.list
	}
	rows, err := q.Query(ctx, `select c.id, c.slug, c.title, c.badge, c.subject_id,
		(select d.plan from course_days d where d.course_id = c.id order by d.day limit 1)
		from courses c where c.published order by c.position, c.id`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []Badge
	for rows.Next() {
		var id int
		var slug, sub string
		var title map[string]string
		var raw, plan []byte
		if err := rows.Scan(&id, &slug, &title, &raw, &sub, &plan); err != nil {
			return nil
		}
		var cb CourseBadge
		_ = json.Unmarshal(raw, &cb)
		cb.Crew = badgeCrew(sub, cb.Crew, plan)
		cid := id
		fam := crew.Get(cb.Crew).Family
		if crew.SubjectOf(cb.Crew) != crew.Linux {
			fam = "cast" // not a Linux family: Color() reads the face's colour
		}
		b := Badge{ID: "course-" + slug, Group: "course", Family: fam, Face: cb.Crew, Tiers: []int{1}, Key: "course",
			Name: cb.Name, Text: cb.Text, Arg: title["en"], Have: func(s *Stats) int { return n(s.CoursesDone[cid]) }}
		if b.Name == nil {
			b.Name = title
		}
		out = append(out, b)
	}
	courseCache.at, courseCache.list = time.Now(), out
	return out
}

// badgeCrew is the crew key a course badge shows: the AI's pick when it is
// on stage ("commit" in a git course means "git:commit"), else the first
// member the first day introduces, else bash.
func badgeCrew(subject, pick string, plan []byte) string {
	if pick != "" {
		if subject != "" && subject != crew.Linux && !strings.Contains(pick, ":") {
			pick = subject + ":" + pick
		}
		if crew.Known(pick) {
			return pick
		}
	}
	var p struct {
		C []struct {
			ID string `json:"id"`
		} `json:"concepts_introduced"`
	}
	_ = json.Unmarshal(plan, &p)
	ids := make([]string, 0, len(p.C))
	for _, c := range p.C {
		ids = append(ids, c.ID)
	}
	if ks := crew.FromConceptsIn(subject, ids); len(ks) > 0 {
		return ks[0]
	}
	return "bash"
}

// ForgetCourseBadges drops the cache after an admin edit.
func ForgetCourseBadges() { courseCache.Lock(); courseCache.at = time.Time{}; courseCache.Unlock() }

// AllBadges is the catalog plus course badges.
func AllBadges(ctx context.Context, q db.Q) []Badge {
	return append(Catalog(), CourseBadges(ctx, q)...)
}

// BadgeByID finds a badge.
func BadgeByID(ctx context.Context, q db.Q, id string) (Badge, bool) {
	for _, b := range AllBadges(ctx, q) {
		if b.ID == id {
			return b, true
		}
	}
	return Badge{}, false
}

// LoadStats reads every counter a badge needs.
func LoadStats(ctx context.Context, q db.Q, userID string) (*Stats, error) {
	st := &Stats{Met: map[string]bool{}, Mastered: map[string]bool{}, CoursesDone: map[int]bool{}}
	err := q.QueryRow(ctx, `select
		count(*) filter (where passed and key not like 'review-%')::int,
		count(*) filter (where passed and key like 'review-%')::int,
		count(*) filter (where passed and hints_used = 0 and key not like 'review-%')::int,
		count(*) filter (where passed and attempts = 1 and key not like 'review-%')::int,
		coalesce(bool_or(passed and attempts >= 6), false)
		from exercise_attempts where user_id = $1`, userID).Scan(&st.Exercises, &st.ReviewExercises, &st.NoHints, &st.FirstTry, &st.Comeback)
	if err != nil {
		return nil, err
	}
	if err := q.QueryRow(ctx, `select count(*)::int from progress where user_id = $1 and status = 'completed'`, userID).Scan(&st.Days); err != nil {
		return nil, err
	}
	rows, err := q.Query(ctx, `select d.course_id from course_days d left join progress p on p.day_id = d.id and p.user_id = $1 and p.status = 'completed'
		group by d.course_id having count(*) > 0 and count(*) = count(p.day_id)`, userID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		st.CoursesDone[id] = true
	}
	rows.Close()
	st.Courses = len(st.CoursesDone)
	var bio, goal, fav string
	err = q.QueryRow(ctx, `select
		(select count(distinct ref)::int from activity where user_id = $1 and kind = 'exercise_passed' and data->>'challenge' = 'true'),
		(select count(*)::int from quiz_results where user_id = $1),
		(select count(distinct day_id)::int from quiz_results where user_id = $1 and total > 0 and score = total),
		(select count(*)::int from activity where user_id = $1 and kind = 'review_done'),
		(select count(*)::int from activity where user_id = $1 and kind = 'perfect_day'),
		exists(select 1 from course_passes where user_id = $1) or exists(select 1 from activity where user_id = $1 and kind = 'placement_done'),
		exists(select 1 from activity where user_id = $1 and kind in ('crew_met', 'exercise_passed')),
		exists(select 1 from activity where user_id = $1 and kind = 'streak_repaired'),
		coalesce(u.bio, ''), coalesce(u.goal, ''), coalesce(u.fav_command, ''),
		(select count(*)::int from follows where follower_id = $1),
		(select count(*)::int from kudos where from_user = $1),
		(select count(*)::int from kudos k join activity a on a.id = k.activity_id where a.user_id = $1),
		(select count(*)::int from users i where i.invited_by = $1 and exists(select 1 from progress p where p.user_id = i.id and p.status = 'completed'))
		from users u where u.id = $1`, userID).Scan(&st.Challenges, &st.Quizzes, &st.FullQuizzes, &st.Reviews, &st.PerfectDays, &st.Placement, &st.LabUsed,
		&st.Repaired, &bio, &goal, &fav, &st.Follows, &st.KudosGiven, &st.KudosGot, &st.Invites)
	if err != nil {
		return nil, err
	}
	st.ProfileSet = bio != "" && goal != "" && fav != ""
	s := LoadStreak(ctx, q, userID)
	st.Longest, st.WeekLongest, st.FreezesUsed = s.Longest, s.WeekLongest, s.FreezesUsed
	rows, err = q.Query(ctx, `select crew from crew_met where user_id = $1`, userID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			rows.Close()
			return nil, err
		}
		st.Met[c] = true
	}
	rows.Close()
	// Mastery: every command concept of a family that exists, at strength 4+.
	rows, err = q.Query(ctx, `select c.id, coalesce(uc.strength, 0) from concepts c left join user_concepts uc on uc.concept_id = c.id and uc.user_id = $1 where c.id like 'cmd.%'`, userID)
	if err != nil {
		return nil, err
	}
	type fam struct{ all, strong int }
	fams := map[string]*fam{}
	for rows.Next() {
		var id string
		var strength float32
		if err := rows.Scan(&id, &strength); err != nil {
			rows.Close()
			return nil, err
		}
		nm, _, _ := strings.Cut(strings.TrimPrefix(id, "cmd."), ".")
		if !crew.Known(nm) {
			continue
		}
		f := crew.Get(nm).Family
		if fams[f] == nil {
			fams[f] = &fam{}
		}
		fams[f].all++
		if strength >= 4 {
			fams[f].strong++
		}
	}
	rows.Close()
	for f, c := range fams {
		st.Mastered[f] = c.all >= 3 && c.strong == c.all
	}
	return st, nil
}

// Award is a badge given or moved up a tier.
type Award struct {
	ID   string `json:"id"`
	Tier int    `json:"tier"`
}

// Evaluate checks every badge and stores new ones. silent awards (backfill)
// are not public and make no toast.
func Evaluate(ctx context.Context, q db.Q, userID string, ev Event, eventID int64, silent bool) ([]Award, error) {
	if ev.Kind == DayDone || ev.Kind == QuizDone || ev.Kind == ExercisePassed {
		if err := checkPerfectDay(ctx, q, userID, ev.DayID, ev.At); err != nil {
			return nil, err
		}
	}
	st, err := LoadStats(ctx, q, userID)
	if err != nil {
		return nil, err
	}
	have := map[string]int{}
	rows, err := q.Query(ctx, `select badge_id, tier from user_badges where user_id = $1`, userID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id string
		var t int
		if err := rows.Scan(&id, &t); err != nil {
			rows.Close()
			return nil, err
		}
		have[id] = t
	}
	rows.Close()
	var out []Award
	var tz string
	var banned bool
	_ = q.QueryRow(ctx, `select tz, social_banned from users where id = $1`, userID).Scan(&tz, &banned)
	set := LoadSettings(ctx, q, userID)
	for _, b := range AllBadges(ctx, q) {
		t := b.TierOf(b.Have(st))
		if t <= have[b.ID] {
			continue
		}
		at := time.Now()
		if !ev.At.IsZero() && silent {
			at = ev.At
		}
		// The feed shows silver and up, and every single badge.
		pub := !silent && PublicFlag(set, banned) && (!b.Tiered() || t >= 2)
		eid, _, err := insertActivity(ctx, q, userID, Event{Kind: BadgeEarned, At: at, Ref: b.ID, Data: map[string]any{"tier": t}}, DayOf(at, Loc(tz)), pub)
		if err != nil {
			return nil, err
		}
		if _, err := q.Exec(ctx, `insert into user_badges (user_id, badge_id, tier, earned_at, event_id, seen) values ($1, $2, $3, $4, $5, $6)
			on conflict (user_id, badge_id) do update set tier = $3, earned_at = $4, event_id = $5, seen = $6`, userID, b.ID, t, at, eid, !silent); err != nil {
			return nil, err
		}
		out = append(out, Award{ID: b.ID, Tier: t})
	}
	return out, nil
}

// checkPerfectDay marks a day where every exercise passed first try with no
// hints and the quiz had a full score.
func checkPerfectDay(ctx context.Context, q db.Q, userID string, dayID int, at time.Time) error {
	if dayID == 0 {
		return nil
	}
	var done bool
	if err := q.QueryRow(ctx, `select exists(select 1 from activity where user_id = $1 and kind = 'perfect_day' and day_id = $2)`, userID, dayID).Scan(&done); err != nil || done {
		return err
	}
	f, err := DayFactsOf(ctx, q, dayID)
	if err != nil || f.Exercises == 0 {
		return err
	}
	var clean, full int
	err = q.QueryRow(ctx, `select
		(select count(*)::int from exercise_attempts where user_id = $1 and key like $2 and passed and attempts = 1 and hints_used = 0),
		(select count(*)::int from quiz_results where user_id = $1 and day_id = $3 and total > 0 and score = total)`,
		userID, fmt.Sprintf("%d:%%", dayID), dayID).Scan(&clean, &full)
	if err != nil {
		return err
	}
	if clean >= f.Exercises && (full > 0 || !f.HasQuiz) {
		var tz string
		_ = q.QueryRow(ctx, `select tz from users where id = $1`, userID).Scan(&tz)
		_, _, err = insertActivity(ctx, q, userID, Event{Kind: "perfect_day", At: at, DayID: dayID, CourseID: f.CourseID}, DayOf(at, Loc(tz)), false)
	}
	return err
}

// DayFacts are what the server knows about a day's workbook.
type DayFacts struct {
	CourseID    int
	ChallengeID string
	Exercises   int
	HasQuiz     bool
	Concept     bool
}

// DayFactsOf reads them in one query.
func DayFactsOf(ctx context.Context, q db.Q, dayID int) (DayFacts, error) {
	var f DayFacts
	var lab string
	err := q.QueryRow(ctx, `with w as (select course_id, plan, coalesce(nullif(workbook->'en', 'null'::jsonb), workbook->'ka') wb from course_days where id = $1)
		select course_id, coalesce(wb->'challenge'->>'id', ''),
		(select count(*)::int from jsonb_array_elements(coalesce(wb->'sections', '[]'::jsonb)) s where s->>'type' = 'exercise')
		  + case when jsonb_typeof(wb->'challenge') = 'object' then 1 else 0 end,
		exists(select 1 from jsonb_array_elements(coalesce(wb->'sections', '[]'::jsonb)) s where s->>'type' = 'quiz'),
		coalesce(plan->>'lab', '')
		from w`, dayID).Scan(&f.CourseID, &f.ChallengeID, &f.Exercises, &f.HasQuiz, &lab)
	f.Concept = lab == "concept"
	return f, err
}

// Progress toward a badge, for "close to earning".
type Progress struct {
	Badge      Badge
	Tier       int // current tier
	Have, Need int
}

// CloseTo lists badges not yet maxed with the most progress, best first.
func CloseTo(ctx context.Context, q db.Q, userID string, limit int) ([]Progress, error) {
	st, err := LoadStats(ctx, q, userID)
	if err != nil {
		return nil, err
	}
	tiers := map[string]int{}
	rows, err := q.Query(ctx, `select badge_id, tier from user_badges where user_id = $1`, userID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id string
		var t int
		_ = rows.Scan(&id, &t)
		tiers[id] = t
	}
	rows.Close()
	var out []Progress
	for _, b := range AllBadges(ctx, q) {
		if b.Group == "social" || b.Group == "course" {
			continue
		}
		t := tiers[b.ID]
		need := b.Need(t)
		h := b.Have(st)
		if need == 0 || h <= 0 || h >= need {
			continue
		}
		out = append(out, Progress{Badge: b, Tier: t, Have: h, Need: need})
	}
	slices.SortStableFunc(out, func(a, b Progress) int {
		ra, rb := float64(a.Have)/float64(a.Need), float64(b.Have)/float64(b.Need)
		switch {
		case ra > rb:
			return -1
		case ra < rb:
			return 1
		}
		return 0
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
