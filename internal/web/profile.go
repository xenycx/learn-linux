package web

import (
	"context"
	"fmt"
	"html/template"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/xenycx/learn-linux/internal/auth"
	"github.com/xenycx/learn-linux/internal/crew"
	"github.com/xenycx/learn-linux/internal/i18n"
	"github.com/xenycx/learn-linux/internal/learn"
	"github.com/xenycx/learn-linux/internal/social"
)

// ---------- view types ----------

type statStrip struct {
	Streak, Longest, Days, Exercises, Courses, Met, CrewTotal int
}

type heatCell struct {
	X, Y   int
	Level  int
	Date   string
	Label  string
	Active bool
	Frozen bool // a streak freeze covered this day
}

type heatMonth struct {
	X    int
	Name string
}

type heatmap struct {
	Cells  []heatCell
	Months []heatMonth
	Active []heatCell
	Width  int
	Total  int // active days
}

type badgeCard struct {
	ID       string
	Name     string
	Text     string
	TierName string
	Tier     int
	Earned   bool
	Pinned   bool
	At       time.Time
	SVG      template.HTML
	Color    string
	Rarity   int // percent of learners, -1 when unknown
	Have     int
	Need     int
	Group    string
}

type pathStation struct {
	Slug, Title, State, Color string
	Index                     int
}

type feedItem struct {
	ID       int64
	Who      social.Person
	Kind     string
	Text     string
	Href     string
	Glyph    template.HTML
	At       time.Time
	Kudos    int
	Mine     bool
	CanKudos bool
	Count    int // summed exercise passes
}

type feedDay struct {
	Label string
	Items []feedItem
}

type skillBar struct {
	Name, Color string
	Pct         int
}

type privateStats struct {
	Hours     float64
	FirstTry  int // percent
	Hints     string
	QuizAvg   int // percent, -1 when none
	Weakest   string
	BestHour  int // -1 when unknown
	Exercises int
}

type profileView struct {
	P         *social.Profile
	Own       bool
	Preview   bool
	Viewer    *auth.User
	Show      map[string]bool
	Stats     statStrip
	Streak    social.View
	Heat      *heatmap
	Path      []pathStation
	Badges    []badgeCard
	BadgeN    int
	BadgeAll  int
	Certs     []*social.Cert
	Families  []rosterFamily
	Casts     []wallCast // subject casts the learner has met someone from
	LinuxMet  [2]int     // met and total of the Linux crew, for its wall heading
	Met       map[string]bool
	Feed      []feedDay
	Skills    []skillBar
	Follow    social.FollowState
	Close     []badgeCard
	Private   *privateStats
	Me        *meData
	Backfill  int
	GoalName  string
	URL       string
	CanFollow bool
	Tab       string
	MoreFeed  int64
	Settings  social.Settings
}

// ---------- helpers ----------

func monthName(lang string, m time.Month) string {
	return i18n.T(lang, fmt.Sprintf("month.%d", int(m)))
}

func shortDate(lang string, d time.Time) string {
	if lang == "ka" {
		return fmt.Sprintf("%d %s", d.Day(), monthName(lang, d.Month()))
	}
	return fmt.Sprintf("%d %s", d.Day(), monthName(lang, d.Month()))
}

func goalName(lang, g string) string {
	if g == "" {
		return ""
	}
	if slices.Contains(social.Goals, g) {
		return i18n.T(lang, "goal."+g)
	}
	return g
}

// avatar is a person's picture: their OAuth image, or their favourite
// command's face.
func avatar(p social.Person, size int) template.HTML {
	// A bought frame is a ring in a family colour.
	cls, ring := "ava", ""
	if c := social.FrameColor(p.Frame); c != "" {
		cls, ring = "ava framed", ";--frame:"+c
		if fc := social.FrameClass(p.Frame); fc != "" {
			cls += " " + fc
		}
	}
	if p.AvatarKind == "crew" && p.Fav != "" || p.Avatar == "" {
		name := p.Fav
		if name == "" {
			name = "bash"
		}
		return template.HTML(fmt.Sprintf(`<span class="%s crew" style="width:%dpx;height:%dpx%s">%s</span>`, cls, size, size, ring, crew.Face(name, size)))
	}
	return template.HTML(fmt.Sprintf(`<img class="%s" src="%s" alt="" width="%d" height="%d" style="%s" referrerpolicy="no-referrer" loading="lazy">`, cls, template.HTMLEscapeString(p.Avatar), size, size, strings.TrimPrefix(ring, ";")))
}

// flair is a person's worn name badge, a small key cap after the name
// ("" when none). lang names it for screen readers.
func flair(lang string, p social.Person) template.HTML {
	f, ok := social.FlairOf(p.Flair)
	if !ok {
		return ""
	}
	return flairChip(f, i18n.T(lang, "item.flair-"+f.Name))
}

func flairChip(f social.Flair, title string) template.HTML {
	t := template.HTMLEscapeString(title)
	in := template.HTMLEscapeString(f.Glyph)
	if f.Icon != "" {
		in = `<svg viewBox="0 0 16 16" width="16" height="16" fill="currentColor" aria-hidden="true"><path d="` + f.Icon + `"/></svg>`
	}
	return template.HTML(fmt.Sprintf(`<span class="flair fl-%s" style="--fl:%s" title="%s" aria-label="%s">%s</span>`, f.Name, f.Color, t, t, in))
}

func displayName(p social.Person) string {
	if strings.TrimSpace(p.Name) != "" {
		return p.Name
	}
	return p.Handle
}

// ---------- heatmap ----------

func buildHeatmap(lang string, days map[social.Date]social.HeatDay, frozen map[social.Date]bool, today social.Date) *heatmap {
	h := &heatmap{}
	// 53 weeks ending this week; columns are weeks starting Monday.
	start := social.WeekStart(today).AddDate(0, 0, -52*7)
	lastMonth := time.Month(0)
	for d := start; !d.After(today); d = d.AddDate(0, 0, 1) {
		x := social.DaysBetween(start, d) / 7
		y := (int(d.Weekday()) + 6) % 7
		hd := days[d]
		c := heatCell{X: x, Y: y, Level: social.HeatLevel(hd.Points), Date: d.Format("2006-01-02")}
		var parts []string
		if hd.Exercises > 0 {
			parts = append(parts, i18n.T(lang, "heatEx", hd.Exercises))
		}
		if hd.DaysDone > 0 {
			parts = append(parts, i18n.T(lang, "heatDays", hd.DaysDone))
		}
		if hd.Quizzes > 0 {
			parts = append(parts, i18n.T(lang, "heatQuiz", hd.Quizzes))
		}
		if len(parts) == 0 {
			if frozen[d] {
				c.Frozen = true
				parts = append(parts, i18n.T(lang, "heatFrozen"))
			} else {
				parts = append(parts, i18n.T(lang, "heatNone"))
			}
		}
		c.Label = strings.Join(parts, ", ") + " · " + shortDate(lang, d)
		c.Active = hd.Points > 0 || hd.Exercises+hd.DaysDone+hd.Quizzes > 0
		if c.Active {
			h.Active = append(h.Active, c)
			h.Total++
		}
		if d.Day() <= 7 && y == 0 && d.Month() != lastMonth {
			h.Months = append(h.Months, heatMonth{X: x, Name: monthName(lang, d.Month())})
			lastMonth = d.Month()
		}
		h.Cells = append(h.Cells, c)
		h.Width = x + 1
	}
	slices.Reverse(h.Active)
	return h
}

// ---------- badges ----------

func (s *Server) rarities(ctx context.Context) map[string]int {
	out := map[string]int{}
	rows, err := s.DB.Query(ctx, `select badge_id, tier, rarity from badge_stats`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var t int
		var r float32
		if rows.Scan(&id, &t, &r) == nil {
			out[fmt.Sprintf("%s:%d", id, t)] = int(r*100 + 0.5)
		}
	}
	return out
}

func (s *Server) badgeCards(ctx context.Context, lang, userID string, withLocked bool) ([]badgeCard, int, error) {
	type got struct {
		tier   int
		at     time.Time
		pinned bool
	}
	have := map[string]got{}
	if userID != "" {
		rows, err := s.DB.Query(ctx, `select badge_id, tier, earned_at, pinned from user_badges where user_id = $1`, userID)
		if err != nil {
			return nil, 0, err
		}
		for rows.Next() {
			var id string
			var g got
			if err := rows.Scan(&id, &g.tier, &g.at, &g.pinned); err != nil {
				rows.Close()
				return nil, 0, err
			}
			have[id] = g
		}
		rows.Close()
	}
	rar := s.rarities(ctx)
	all := social.AllBadges(ctx, s.DB)
	var out []badgeCard
	for _, b := range all {
		g, ok := have[b.ID]
		if !ok && !withLocked {
			continue
		}
		c := badgeCard{ID: b.ID, Name: badgeName(b, lang), Tier: g.tier, Earned: ok, Pinned: g.pinned, At: g.at, Color: b.Color(), Group: b.Group, Rarity: -1}
		c.Text = badgeText(b, max(1, g.tier), lang)
		if ok {
			c.TierName = tierName(lang, b, g.tier)
			if r, has := rar[fmt.Sprintf("%s:%d", b.ID, g.tier)]; has {
				c.Rarity = r
			}
		} else {
			c.Text = badgeText(b, 0, lang)
		}
		c.SVG = social.Keycap(b, g.tier, !ok, 64, c.Name)
		out = append(out, c)
	}
	// Pinned first, then by rarity (rarest first), then earned time.
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Earned != b.Earned {
			return a.Earned
		}
		if a.Pinned != b.Pinned {
			return a.Pinned
		}
		if a.Earned && a.Rarity != b.Rarity && a.Rarity >= 0 && b.Rarity >= 0 {
			return a.Rarity < b.Rarity
		}
		return false
	})
	return out, len(all), nil
}

// ---------- feed text ----------

type dayRef struct {
	N        int
	CourseID int
}

type courseRef struct {
	Slug  string
	Title learn.I18n
}

func (s *Server) refs(ctx context.Context) (map[int]dayRef, map[int]courseRef) {
	days, courses := map[int]dayRef{}, map[int]courseRef{}
	rows, err := s.DB.Query(ctx, `select id, slug, title from courses`)
	if err == nil {
		for rows.Next() {
			var id int
			var c courseRef
			if rows.Scan(&id, &c.Slug, &c.Title) == nil {
				courses[id] = c
			}
		}
		rows.Close()
	}
	rows, err = s.DB.Query(ctx, `select id, day, course_id from course_days`)
	if err == nil {
		for rows.Next() {
			var id int
			var d dayRef
			if rows.Scan(&id, &d.N, &d.CourseID) == nil {
				days[id] = d
			}
		}
		rows.Close()
	}
	return days, courses
}

func num(v any) int {
	switch x := v.(type) {
	case float64:
		return int(x)
	case int:
		return x
	}
	return 0
}

// feedDays turns rows into day groups with plain sentences. Exercise passes
// and crew meetings are summed per learner, day and course.
func (s *Server) feedDays(ctx context.Context, lang string, rows []social.Row, people map[string]social.Person, viewer string, today social.Date) []feedDay {
	days, courses := s.refs(ctx)
	cTitle := func(id int) (string, string) {
		c, ok := courses[id]
		if !ok {
			return "", ""
		}
		return c.Title.Pick(lang), "/c/" + c.Slug
	}
	var out []feedDay
	idx := map[string]int{}    // day label -> index in out
	groups := map[string]int{} // user|day|kind|course -> item index
	for _, r := range rows {
		label := shortDate(lang, r.Day)
		switch social.DaysBetween(r.Day, today) {
		case 0:
			label = i18n.T(lang, "today")
		case 1:
			label = i18n.T(lang, "yesterday")
		}
		di, ok := idx[label]
		if !ok {
			out = append(out, feedDay{Label: label})
			di = len(out) - 1
			idx[label] = di
		}
		it := feedItem{ID: r.ID, Who: people[r.UserID], Kind: r.Kind, At: r.At, Kudos: r.Kudos, Mine: r.Mine, CanKudos: viewer != "" && viewer != r.UserID}
		switch r.Kind {
		case social.ExercisePassed, social.CrewMet:
			key := fmt.Sprintf("%s|%s|%s|%d", r.UserID, label, r.Kind, r.CourseID)
			if gi, ok := groups[key]; ok {
				g := &out[di].Items[gi]
				if r.Kind == social.CrewMet {
					g.Text = g.Text + ", " + crew.NameOf(r.Ref)
				} else {
					g.Count++
					n := g.Count - 1
					t, _ := cTitle(r.CourseID)
					if t == "" {
						g.Text = i18n.T(lang, "feed.exercisesReview", n+1)
					} else {
						g.Text = i18n.T(lang, "feed.exercises", n+1, t)
					}
				}
				continue
			}
			if r.Kind == social.CrewMet {
				it.Text = crew.NameOf(r.Ref)
				it.Glyph = crew.Face(r.Ref, 22)
				it.CanKudos = false
			} else {
				it.Count = 1
				t, href := cTitle(r.CourseID)
				it.Href = href
				if t == "" {
					it.Text = i18n.T(lang, "feed.exercisesReview", 1)
				} else {
					it.Text = i18n.T(lang, "feed.exercises", 1, t)
				}
				it.CanKudos = false
			}
			out[di].Items = append(out[di].Items, it)
			groups[key] = len(out[di].Items) - 1
			continue
		case social.DayDone:
			t, href := cTitle(r.CourseID)
			it.Text, it.Href = i18n.T(lang, "feed.day", days[r.DayID].N, t), href
			it.Glyph = icon("check", 16)
		case social.CourseDone:
			t, href := cTitle(r.CourseID)
			it.Text, it.Href = i18n.T(lang, "feed.course", t), href
			it.Glyph = icon("flag", 16)
		case social.CourseTestedOut:
			t, href := cTitle(r.CourseID)
			it.Text, it.Href = i18n.T(lang, "feed.testedOut", t), href
			it.Glyph = icon("check", 16)
		case social.PlacementDone:
			it.Text, it.Href = i18n.T(lang, "feed.placement"), "/placement"
			it.Glyph = icon("route", 16)
		case social.BadgeEarned:
			b, ok := social.BadgeByID(ctx, s.DB, r.Ref)
			if !ok {
				continue
			}
			t := num(r.Data["tier"])
			name := badgeName(b, lang)
			if tn := tierName(lang, b, t); tn != "" {
				name += " · " + tn
			}
			it.Text, it.Href = i18n.T(lang, "feed.badge", name), "/badges/"+b.ID
			it.Glyph = social.Keycap(b, t, false, 26, name)
		case social.CertIssued:
			c, _ := social.CertByID(ctx, s.DB, r.Ref)
			if c == nil || c.RevokedAt != nil {
				continue
			}
			it.Text, it.Href = i18n.T(lang, "feed.cert", pickMap(c.Title, lang)), "/cert/"+c.ID
			it.Glyph = icon("shield", 16)
		case social.QuizDone:
			t, href := cTitle(r.CourseID)
			if t == "" {
				t = i18n.T(lang, "reviewWorkbook")
			}
			it.Text, it.Href = i18n.T(lang, "feed.quiz", t, num(r.Data["score"]), num(r.Data["total"])), href
			it.Glyph = icon("quiz", 16)
			it.CanKudos = false
		case social.ReviewDone:
			it.Text = i18n.T(lang, "feed.review")
			it.Glyph = icon("retry", 16)
		case social.StreakMilestone:
			it.Text = i18n.T(lang, "feed.streak", num(r.Data["length"]))
			it.Glyph = `<span class="streak-mark">` + icon("streak", 16) + `</span>`
		case social.StreakRepaired:
			it.Text = i18n.T(lang, "feed.repaired")
			it.Glyph = `<span class="streak-mark">` + icon("streak-fix", 16) + `</span>`
		case social.Joined:
			it.Text = i18n.T(lang, "feed.joined")
			it.Glyph = icon("user", 16)
			it.CanKudos = false
		default:
			continue
		}
		out[di].Items = append(out[di].Items, it)
	}
	for i := range out {
		for j := range out[i].Items {
			if out[i].Items[j].Kind == social.CrewMet {
				out[i].Items[j].Text = i18n.T(lang, "feed.crew", out[i].Items[j].Text)
			}
		}
	}
	return out
}

func pickMap(m map[string]string, lang string) string {
	if s := m[lang]; s != "" {
		return s
	}
	if s := m["en"]; s != "" {
		return s
	}
	return m["ka"]
}

// ---------- the profile ----------

// wallCast is one subject cast on the crew wall.
type wallCast struct {
	Subject, Title string
	Families       []rosterFamily
	Met, Total     int
}

// metIn counts the subject's members on stage and how many of them are met.
func metIn(subject string, met map[string]bool) (have, all int) {
	for _, m := range crew.Cast(subject) {
		all++
		if met[m.Key()] {
			have++
		}
	}
	return
}

// metSubjects are the subjects (not Linux) with a cast member in met.
func metSubjects(met map[string]bool) map[string]bool {
	out := map[string]bool{}
	for k := range met {
		if sub := crew.SubjectOf(k); sub != crew.Linux && crew.Known(k) {
			out[sub] = true
		}
	}
	return out
}

// crewCount is "met X of Y" on the profile: the Linux crew, plus every
// subject cast the learner has met at least one member of.
func crewCount(met map[string]bool) (have, all int) {
	have, all = metIn(crew.Linux, met)
	for sub := range metSubjects(met) {
		h, a := metIn(sub, met)
		have, all = have+h, all+a
	}
	return
}

// wallCasts are the subject casts for the crew wall, in subject order:
// only subjects where the learner met someone.
func (s *Server) wallCasts(ctx context.Context, lang string, met map[string]bool) []wallCast {
	subs := metSubjects(met)
	if len(subs) == 0 {
		return nil
	}
	all, _ := s.Learn.Subjects(ctx, false)
	titles := map[string]string{}
	var order []string
	for _, sb := range all {
		if subs[sb.ID] {
			titles[sb.ID] = sb.Title.Pick(lang)
			order = append(order, sb.ID)
		}
	}
	var rest []string // a subject missing from the table still shows
	for sub := range subs {
		if _, ok := titles[sub]; !ok {
			titles[sub] = sub
			rest = append(rest, sub)
		}
	}
	slices.Sort(rest)
	order = append(order, rest...)
	var out []wallCast
	for _, sub := range order {
		g := wallCast{Subject: sub, Title: titles[sub]}
		g.Met, g.Total = metIn(sub, met)
		by := map[string][]crew.Member{}
		for _, m := range crew.Cast(sub) {
			by[m.Family] = append(by[m.Family], m)
		}
		for _, f := range crew.FamiliesOf(sub) {
			if len(by[f.Key]) > 0 {
				g.Families = append(g.Families, rosterFamily{Name: f.Key, Color: f.Colour, Members: by[f.Key], Label: f.Label(lang)})
				delete(by, f.Key)
			}
		}
		for _, m := range crew.Cast(sub) { // members whose family is gone
			if ms := by[m.Family]; len(ms) > 0 {
				g.Families = append(g.Families, rosterFamily{Name: m.Family, Color: ms[0].Color(), Members: ms, Label: m.Family})
				delete(by, m.Family)
			}
		}
		out = append(out, g)
	}
	return out
}

// buildProfile gathers everything one profile page shows. rel decides what
// is visible; Own adds private parts.
func (s *Server) buildProfile(ctx context.Context, lang string, viewer *auth.User, p *social.Profile, rel social.Relation, preview bool) (*profileView, error) {
	own := rel == social.Self && !preview
	if preview {
		rel = social.Stranger
	}
	v := &profileView{P: p, Own: own, Preview: preview, Viewer: viewer, Show: map[string]bool{}, Met: map[string]bool{}, Settings: p.Settings,
		GoalName: goalName(lang, p.Goal), URL: s.Cfg.Origin + "/u/" + p.Handle}
	for _, part := range []social.Part{social.PartCourses, social.PartBadges, social.PartCerts, social.PartHeatmap, social.PartFeed, social.PartSkills, social.PartCrew} {
		v.Show[string(part)] = social.Visible(rel, p.Settings, p.Banned, part)
	}
	vid := ""
	if viewer != nil {
		vid = viewer.ID
	}
	loc := social.Loc(p.TZ)
	now := time.Now()
	today := social.DayOf(now, loc)

	// Stat strip and streak.
	st, err := social.LoadStats(ctx, s.DB, p.ID)
	if err != nil {
		return nil, err
	}
	if own {
		_ = social.SettleStreak(ctx, s.DB, p.ID, p.TZ)
	}
	sk := social.LoadStreak(ctx, s.DB, p.ID)
	v.Streak = social.Show(sk, today, now)
	heat, err := social.HeatDays(ctx, s.DB, p.ID, social.WeekStart(today).AddDate(0, 0, -52*7))
	if err != nil {
		return nil, err
	}
	frozen := social.FrozenDays(ctx, s.DB, p.ID, social.WeekStart(today).AddDate(0, 0, -52*7))
	for i := 13; i >= 0; i-- {
		d := today.AddDate(0, 0, -i)
		h := heat[d]
		on := h.Exercises+h.DaysDone+h.Quizzes > 0
		v.Streak.Last14 = append(v.Streak.Last14, on)
		v.Streak.Froze14 = append(v.Streak.Froze14, !on && frozen[d])
	}
	ws := social.WeekStart(today)
	for d := ws; !d.After(today); d = d.AddDate(0, 0, 1) {
		if h := heat[d]; h.Exercises+h.DaysDone+h.Quizzes > 0 {
			v.Streak.ThisWeek++
		}
	}
	met, total := crewCount(st.Met)
	v.Stats = statStrip{Streak: v.Streak.Current, Longest: v.Streak.Longest, Days: st.Days, Exercises: st.Exercises, Courses: st.Courses, Met: met, CrewTotal: total}
	if v.Show["heatmap"] {
		v.Heat = buildHeatmap(lang, heat, frozen, today)
	}

	// Path map.
	if v.Show["courses"] {
		entries, err := s.Learn.PathCourses(ctx, p.ID)
		if err != nil {
			return nil, err
		}
		crews, _ := s.courseCrews(ctx)
		for i, e := range entries {
			ps := pathStation{Slug: e.Slug, Title: e.Title.Pick(lang), Index: i + 1, State: "later", Color: "#ffb547"}
			if cs := crews[e.ID]; len(cs) > 0 {
				ps.Color = crew.Get(cs[0]).Color()
			}
			switch {
			case e.Total > 0 && e.Done >= e.Total:
				ps.State = "done"
			case e.Passed:
				ps.State = "tested"
			case e.Done > 0:
				ps.State = "current"
			}
			v.Path = append(v.Path, ps)
		}
	}

	// Badges.
	if v.Show["badges"] {
		cards, all, err := s.badgeCards(ctx, lang, p.ID, false)
		if err != nil {
			return nil, err
		}
		v.Badges, v.BadgeN, v.BadgeAll = cards, len(cards), all
	}
	// Certificates.
	if v.Show["certs"] {
		certs, err := social.CertsOf(ctx, s.DB, p.ID)
		if err != nil {
			return nil, err
		}
		for _, c := range certs {
			if c.RevokedAt == nil && (c.Status == "issued" || own) {
				v.Certs = append(v.Certs, c)
			}
		}
	}
	// Crew wall.
	if v.Show["crew"] {
		v.Met = st.Met
		by := map[string][]crew.Member{}
		for _, m := range crew.All() {
			by[m.Family] = append(by[m.Family], m)
		}
		for _, f := range crew.FamilyOrder {
			v.Families = append(v.Families, rosterFamily{Name: f, Color: crew.Families[f], Members: by[f]})
		}
		v.Casts = s.wallCasts(ctx, lang, st.Met)
		v.LinuxMet[0], v.LinuxMet[1] = metIn(crew.Linux, st.Met)
	}
	// Recent activity.
	if v.Show["feed"] {
		q := social.Query{Users: []string{p.ID}, Kinds: social.ShownKinds, Limit: 60, Viewer: vid, PublicOnly: false}
		if !own {
			q.Kinds = social.BigKinds
			q.Kinds = append(slices.Clone(q.Kinds), social.CrewMet, social.Joined, social.ReviewDone)
		}
		rows, err := social.Rows(ctx, s.DB, q)
		if err != nil {
			return nil, err
		}
		people := map[string]social.Person{p.ID: p.Person}
		v.Feed = s.feedDays(ctx, lang, rows, people, vid, today)
		if !p.Settings.Kudos || own {
			for i := range v.Feed {
				for j := range v.Feed[i].Items {
					v.Feed[i].Items[j].CanKudos = false
				}
			}
		}
		if len(v.Feed) > 8 {
			v.Feed = v.Feed[:8]
		}
	}
	// Skill bars: average strength of practiced command concepts per family.
	if v.Show["skills"] {
		v.Skills = s.skillBars(ctx, lang, p.ID)
	}
	v.Follow = social.FollowStateOf(ctx, s.DB, vid, p.ID)
	v.CanFollow = viewer != nil && !own && !preview && p.Settings.Follows && rel != social.Blocked

	if own {
		close, err := social.CloseTo(ctx, s.DB, p.ID, 3)
		if err == nil {
			for _, c := range close {
				v.Close = append(v.Close, badgeCard{ID: c.Badge.ID, Name: badgeName(c.Badge, lang), Text: badgeText(c.Badge, c.Tier+1, lang), Have: c.Have, Need: c.Need,
					SVG: social.Keycap(c.Badge, c.Tier+1, true, 48, badgeName(c.Badge, lang)), Color: c.Badge.Color(), TierName: tierName(lang, c.Badge, c.Tier+1)})
			}
		}
		v.Private = s.privateStats(ctx, lang, p, st, loc)
		_ = s.DB.QueryRow(ctx, `select coalesce(sum((data->>'count')::int), 0)::int from notifications where user_id = $1 and kind = 'backfill_badges' and read_at is null`, p.ID).Scan(&v.Backfill)
	}
	return v, nil
}

func (s *Server) skillBars(ctx context.Context, lang, userID string) []skillBar {
	rows, err := s.DB.Query(ctx, `select c.id, uc.strength from user_concepts uc join concepts c on c.id = uc.concept_id where uc.user_id = $1 and c.id like 'cmd.%'`, userID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	sum, n := map[string]float64{}, map[string]int{}
	for rows.Next() {
		var id string
		var st float32
		if rows.Scan(&id, &st) != nil {
			continue
		}
		nm, _, _ := strings.Cut(strings.TrimPrefix(id, "cmd."), ".")
		if !crew.Known(nm) {
			continue
		}
		f := crew.Get(nm).Family
		sum[f] += float64(st)
		n[f]++
	}
	var out []skillBar
	for _, f := range crew.FamilyOrder {
		if n[f] == 0 {
			continue
		}
		out = append(out, skillBar{Name: i18n.T(lang, "fam."+f), Color: crew.Families[f], Pct: int(sum[f] / float64(n[f]) / 5 * 100)})
	}
	return out
}

func (s *Server) privateStats(ctx context.Context, lang string, p *social.Profile, st *social.Stats, loc *time.Location) *privateStats {
	ps := &privateStats{QuizAvg: -1, BestHour: -1, Exercises: st.Exercises}
	if st.Exercises > 0 {
		ps.FirstTry = st.FirstTry * 100 / st.Exercises
	}
	var hints float64
	_ = s.DB.QueryRow(ctx, `select coalesce(avg(hints_used), 0)::float8 from exercise_attempts where user_id = $1 and passed`, p.ID).Scan(&hints)
	ps.Hints = strconv.FormatFloat(hints, 'f', 1, 64)
	var qa *float64
	_ = s.DB.QueryRow(ctx, `select avg(score::float8 / total) from quiz_results where user_id = $1 and total > 0`, p.ID).Scan(&qa)
	if qa != nil {
		ps.QuizAvg = int(*qa*100 + 0.5)
	}
	_ = s.DB.QueryRow(ctx, `select c.name from user_concepts uc join concepts c on c.id = uc.concept_id where uc.user_id = $1 order by uc.strength, uc.updated_at desc limit 1`, p.ID).Scan(&ps.Weakest)
	// Time: gaps between events on a day, each capped at 20 minutes, plus 5 per session.
	rows, err := s.DB.Query(ctx, `select at from activity where user_id = $1 and kind in ('exercise_passed','exercise_failed','quiz_done','day_done','crew_met')
		and coalesce(data->>'merged','') <> 'true' and coalesce(data->>'backfill','') <> 'true' order by at desc limit 5000`, p.ID)
	if err == nil {
		var prev time.Time
		var total time.Duration
		hours := map[int]int{}
		for rows.Next() {
			var at time.Time
			if rows.Scan(&at) != nil {
				continue
			}
			hours[at.In(loc).Hour()]++
			if !prev.IsZero() {
				gap := prev.Sub(at)
				if gap > 20*time.Minute {
					total += 5 * time.Minute
				} else {
					total += gap
				}
			} else {
				total += 5 * time.Minute
			}
			prev = at
		}
		rows.Close()
		ps.Hours = float64(int(total.Hours()*10)) / 10
		best, bestN := -1, 0
		for h, n := range hours {
			if n > bestN || (n == bestN && h < best) {
				best, bestN = h, n
			}
		}
		if bestN >= 3 {
			ps.BestHour = best
		}
	}
	return ps
}

// ---------- pages ----------

func (s *Server) me(w http.ResponseWriter, r *http.Request, lang string) {
	ctx := r.Context()
	u := UserOf(r)
	if u == nil {
		s.meGuest(w, r, lang)
		return
	}
	if _, err := social.EnsureHandle(ctx, s.DB, u.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	p, err := social.LoadProfile(ctx, s.DB, u.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	v, err := s.buildProfile(ctx, lang, u, p, social.Self, false)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	v.Tab = "overview"
	md, err := s.meExtras(ctx, u, r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	v.Me = md
	s.render(w, r, 200, "me", Page{Lang: lang, Title: i18n.T(lang, "profile"), Path: "/me", Class: "me", Data: v, Backdrop: p.Backdrop, Rib: ribOf(p)})
}

// meExtras: the private learning tools that were on /me before.
func (s *Server) meExtras(ctx context.Context, u *auth.User, r *http.Request) (*meData, error) {
	d := &meData{SignedIn: true, Placement: s.Learn.PlacementAvailable(ctx), Learned: map[string]bool{}, Queued: r.URL.Query().Get("review") == "queued"}
	entries, err := s.Learn.PathCourses(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		d.Passed = d.Passed || e.Passed
	}
	d.Known, _ = s.Learn.KnownConcepts(ctx, u.ID)
	d.Weak, _ = s.Learn.WeakConcepts(ctx, u.ID)
	d.Reviews, _ = s.Learn.ReviewsOf(ctx, u.ID)
	d.CanReview = s.Learn.CanRequestReview(ctx, u.ID)
	d.Block = s.reviewBlock(ctx, u.ID)
	return d, nil
}

// meGuest is /me for guests: the roster lit from this browser.
func (s *Server) meGuest(w http.ResponseWriter, r *http.Request, lang string) {
	d := meData{Placement: s.Learn.PlacementAvailable(r.Context()), Learned: map[string]bool{}}
	by := map[string][]crew.Member{}
	for _, m := range crew.All() {
		by[m.Family] = append(by[m.Family], m)
		d.Total++
	}
	for _, f := range crew.FamilyOrder {
		d.Families = append(d.Families, rosterFamily{Name: f, Color: crew.Families[f], Members: by[f]})
	}
	s.render(w, r, 200, "me_guest", Page{Lang: lang, Title: i18n.T(lang, "profile"), Path: "/me", Class: "me", Data: d})
}

func (s *Server) meActivity(w http.ResponseWriter, r *http.Request, lang string) {
	ctx := r.Context()
	u := UserOf(r)
	if u == nil {
		http.Redirect(w, r, "/login?next=/"+lang+"/me/activity", http.StatusSeeOther)
		return
	}
	p, err := social.LoadProfile(ctx, s.DB, u.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	kinds := social.ShownKinds
	filter := r.URL.Query().Get("kind")
	switch filter {
	case "exercises":
		kinds = []string{social.ExercisePassed}
	case "days":
		kinds = []string{social.DayDone, social.CourseDone, social.CourseTestedOut}
	case "badges":
		kinds = []string{social.BadgeEarned, social.CertIssued, social.StreakMilestone}
	default:
		filter = ""
	}
	rows, err := social.Rows(ctx, s.DB, social.Query{Users: []string{u.ID}, Kinds: kinds, Before: before, Limit: 150, Viewer: u.ID})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	v := &profileView{P: p, Own: true, Viewer: u, Tab: "activity"}
	v.Feed = s.feedDays(ctx, lang, rows, map[string]social.Person{u.ID: p.Person}, u.ID, social.TodayOf(p.TZ))
	for i := range v.Feed {
		for j := range v.Feed[i].Items {
			v.Feed[i].Items[j].CanKudos = false
		}
	}
	if len(rows) == 150 {
		v.MoreFeed = rows[len(rows)-1].ID
	}
	v.GoalName = filter
	s.render(w, r, 200, "me_activity", Page{Lang: lang, Title: i18n.T(lang, "tabActivity"), Path: "/me/activity", Class: "me", Data: v})
}

func (s *Server) publicProfile(w http.ResponseWriter, r *http.Request, lang string) {
	ctx := r.Context()
	h := strings.ToLower(r.PathValue("handle"))
	p, err := social.ProfileByHandle(ctx, s.DB, h)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if p == nil {
		if cur := social.OldHandle(ctx, s.DB, h); cur != "" {
			http.Redirect(w, r, "/u/"+cur+strings.TrimPrefix(stripLang(r.URL.Path), "/u/"+h), http.StatusMovedPermanently)
			return
		}
		s.notFound(w, r, lang)
		return
	}
	u := UserOf(r)
	vid := ""
	if u != nil {
		vid = u.ID
	}
	rel := social.RelationOf(ctx, s.DB, vid, p.ID)
	preview := rel == social.Self && r.URL.Query().Get("as") == "public"
	// 404, not 403: a private profile does not leak its handle.
	if !preview && !social.Visible(rel, p.Settings, p.Banned, social.PartProfile) {
		s.notFound(w, r, lang)
		return
	}
	if preview && (!p.Settings.Profile || p.Banned) {
		v := &profileView{P: p, Preview: true, Viewer: u}
		s.render(w, r, 200, "profile_private", Page{Lang: lang, Title: displayName(p.Person), Path: "/u/" + p.Handle, Class: "me", Data: v})
		return
	}
	v, err := s.buildProfile(ctx, lang, u, p, rel, preview)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	tmpl := "profile"
	if r.PathValue("tab") == "badges" {
		cards, all, err := s.badgeCards(ctx, lang, p.ID, false)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if !v.Show["badges"] {
			s.notFound(w, r, lang)
			return
		}
		v.Badges, v.BadgeN, v.BadgeAll = cards, len(cards), all
		tmpl = "profile_badges"
	}
	desc := i18n.T(lang, "ogProfile", v.Stats.Streak, v.Stats.Exercises, v.Stats.Courses)
	pg := Page{Lang: lang, Title: displayName(p.Person) + " (@" + p.Handle + ")", Path: "/u/" + p.Handle, Class: "me profile", Data: v,
		Meta: &ogMeta{Title: displayName(p.Person) + " · " + i18n.T(lang, "siteName"), Description: desc, Image: s.Cfg.Origin + "/og/u/" + p.Handle + ".png?lang=" + lang, URL: v.URL}}
	if !p.Banned {
		pg.Backdrop, pg.Rib = p.Backdrop, ribOf(p)
	}
	s.render(w, r, 200, tmpl, pg)
}

// ribOf is a profile's accent colour.
func ribOf(p *social.Profile) string {
	fav := ""
	if p.Fav != "" {
		fav = crew.Get(p.Fav).Color()
	}
	return p.Rib(fav)
}
