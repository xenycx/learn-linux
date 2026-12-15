package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/xenycx/learn-linux/internal/auth"
	"github.com/xenycx/learn-linux/internal/crew"
	"github.com/xenycx/learn-linux/internal/i18n"
	"github.com/xenycx/learn-linux/internal/social"
)

func (s *Server) socialRoutes() {
	m := s.mux
	for _, l := range i18n.Langs {
		m.HandleFunc("GET /"+l+"/me/activity", s.lang(l, s.meActivity))
		m.HandleFunc("GET /"+l+"/me/settings", s.lang(l, s.settingsPage))
		m.HandleFunc("POST /"+l+"/me/settings", s.lang(l, s.settingsPost))
		m.HandleFunc("GET /"+l+"/me/export", s.lang(l, s.exportData))
		m.HandleFunc("GET /"+l+"/u/{handle}", s.lang(l, s.publicProfile))
		m.HandleFunc("GET /"+l+"/u/{handle}/{tab}", s.lang(l, s.publicProfile))
		m.HandleFunc("GET /"+l+"/badges", s.lang(l, s.badgesPage))
		m.HandleFunc("GET /"+l+"/badges/{id}", s.lang(l, s.badgePage))
		m.HandleFunc("GET /"+l+"/cert/{id}", s.lang(l, s.certPage))
		m.HandleFunc("POST /"+l+"/cert/{id}", s.lang(l, s.certPost))
		m.HandleFunc("GET /"+l+"/feed", s.lang(l, s.feedPage))
		m.HandleFunc("GET /"+l+"/people", s.lang(l, s.peoplePage))
		m.HandleFunc("GET /"+l+"/boards", s.lang(l, s.boardsPage))
		m.HandleFunc("GET /"+l+"/notifications", s.lang(l, s.notesPage))
		m.HandleFunc("GET /"+l+"/i/{handle}", s.lang(l, s.invite))
	}
	m.HandleFunc("POST /api/follow", s.apiFollow)
	m.HandleFunc("POST /api/kudos", s.apiKudos)
	m.HandleFunc("POST /api/pin", s.apiPin)
	m.HandleFunc("POST /api/report", s.apiReport)
	m.HandleFunc("POST /api/notifications/read", s.apiNotesRead)
	m.HandleFunc("GET /api/notifications", s.apiNotes)
	m.HandleFunc("GET /badge/{file}", s.badgeSVG)
	m.HandleFunc("GET /cert/{file}", s.certPNG)
	m.HandleFunc("GET /og/{kind}/{file}", s.ogImage)
	m.HandleFunc("GET /og/{kind}/{handle}/{file}", s.ogImage)
}

func signInFirst(w http.ResponseWriter, r *http.Request, lang string) {
	http.Redirect(w, r, "/login?next="+url.QueryEscape(stripLang(r.URL.Path)), http.StatusSeeOther)
}

// ---------- settings ----------

type settingsView struct {
	P        *social.Profile
	S        social.Settings
	Streak   social.Streak
	Goals    []string
	Crew     []crew.Member
	Casts    []wallCast // subject casts the learner met someone from (fav picker)
	Levels   []social.Level
	Parts    []settingPart
	Kinds    []string
	Saved    string
	Err      string
	HandleOK bool // may change the handle now
	NextName string
	TZs      []string
	Tab      string

	Banners   []lookOpt
	Backdrops []lookOpt
	Accents   []social.Accent
	Interests []string // preset keys
	LinkRows  []string // MaxLinks rows, empty ones at the end
	OwnWords  string   // own interests, comma separated
}

// lookOpt is one banner or background in the settings picker.
type lookOpt struct {
	Name  string
	Price int
	Have  bool // free or owned
	On    bool
}

func lookOpts(list []social.Look, group, worn string, owned map[string]bool) []lookOpt {
	out := []lookOpt{{Name: "", Have: true, On: worn == ""}}
	for _, l := range list {
		if l.Price > 0 && !owned[group+"-"+l.Name] && worn != l.Name {
			continue // the pickers show what you have; the shop shows the rest
		}
		out = append(out, lookOpt{Name: l.Name, Price: l.Price, Have: l.Price == 0 || owned[group+"-"+l.Name], On: worn == l.Name})
	}
	return out
}

type settingPart struct {
	Key   string
	Level social.Level
}

var commonTZ = []string{"Asia/Tbilisi", "Europe/London", "Europe/Berlin", "Europe/Kyiv", "Europe/Istanbul", "Europe/Moscow", "Asia/Yerevan", "Asia/Baku", "Asia/Dubai",
	"America/New_York", "America/Chicago", "America/Los_Angeles", "Asia/Tokyo", "Australia/Sydney", "UTC"}

func (s *Server) settingsPage(w http.ResponseWriter, r *http.Request, lang string) {
	ctx := r.Context()
	u := UserOf(r)
	if u == nil {
		signInFirst(w, r, lang)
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
	v := settingsView{P: p, S: p.Settings, Streak: social.LoadStreak(ctx, s.DB, u.ID), Goals: social.Goals, Crew: crew.All(),
		Levels: []social.Level{social.Off, social.Friends, social.Public}, Kinds: social.MutableKinds, Saved: r.URL.Query().Get("saved"), Err: r.URL.Query().Get("err"),
		HandleOK: p.HandleAt == nil || time.Since(*p.HandleAt) > 30*24*time.Hour, TZs: commonTZ, Tab: "settings"}
	if p.HandleAt != nil {
		v.NextName = p.HandleAt.Add(30 * 24 * time.Hour).Format("2006-01-02")
	}
	met := map[string]bool{}
	for _, k := range s.metNames(ctx, u.ID) {
		met[k] = true
	}
	if p.Fav != "" {
		met[p.Fav] = true // the current pick stays on the list
	}
	v.Casts = s.wallCasts(ctx, lang, met)
	if !contains(v.TZs, p.TZ) {
		v.TZs = append([]string{p.TZ}, v.TZs...)
	}
	owned := social.Owned(ctx, s.DB, u.ID)
	v.Banners, v.Backdrops = lookOpts(social.Banners, "banner", p.Banner, owned), lookOpts(social.Backdrops, "backdrop", p.Backdrop, owned)
	v.Accents, v.Interests = social.Accents, social.Interests
	for _, l := range p.Links {
		v.LinkRows = append(v.LinkRows, l.URL)
	}
	for len(v.LinkRows) < social.MaxLinks {
		v.LinkRows = append(v.LinkRows, "")
	}
	var own []string
	for _, w := range p.Interests {
		if !social.IsPresetInterest(w) {
			own = append(own, w)
		}
	}
	v.OwnWords = strings.Join(own, ", ")
	st := p.Settings
	v.Parts = []settingPart{{"courses", st.Courses}, {"badges", st.Badges}, {"certs", st.Certs}, {"heatmap", st.Heatmap}, {"feed", st.Feed}, {"crew", st.Crew}, {"skills", st.Skills}}
	s.render(w, r, 200, "settings", Page{Lang: lang, Title: i18n.T(lang, "settings"), Path: "/me/settings", Class: "me", Data: v})
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func lvl(v string) social.Level { return social.Level(v) }

func (s *Server) settingsPost(w http.ResponseWriter, r *http.Request, lang string) {
	ctx := r.Context()
	u := UserOf(r)
	if u == nil {
		signInFirst(w, r, lang)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	back := func(q string) { http.Redirect(w, r, "/me/settings?"+q, http.StatusSeeOther) }
	f := r.PostForm
	switch f.Get("section") {
	case "profile":
		fl := social.Fields{Name: f.Get("name"), Bio: f.Get("bio"), Location: f.Get("location"), Goal: f.Get("goal"), Fav: f.Get("fav"), AvatarKind: f.Get("avatar")}
		if f.Get("goal") == "own" {
			fl.Goal = f.Get("goal_own")
		}
		if fl.Fav != "" && !crew.Known(fl.Fav) {
			fl.Fav = ""
		}
		if !fl.Clean() {
			back("err=tooLong#profile")
			return
		}
		// Words on the filter list go to the admin instead of showing.
		if social.Flagged(fl.Name) || social.Flagged(fl.Bio) || social.Flagged(fl.Location) {
			// Keep the blocked text in the report, so the admin sees what was tried.
			var hit []string
			for _, x := range [][2]string{{"name", fl.Name}, {"bio", fl.Bio}, {"location", fl.Location}} {
				if social.Flagged(x[1]) {
					hit = append(hit, x[0]+": \""+cutRunes(x[1], 160)+"\"")
				}
			}
			_, _ = s.DB.Exec(ctx, `insert into reports (reporter, target_kind, target_id, reason) values (null, 'profile', $1, $2)`, u.ID, "word filter, "+strings.Join(hit, "; "))
			fl.Bio = ""
			if social.Flagged(fl.Name) {
				fl.Name = u.Name
			}
			if social.Flagged(fl.Location) {
				fl.Location = ""
			}
		}
		links, badL := social.CleanLinks(f["link"])
		interests, badI := social.CleanInterests(f["interest"], f.Get("interest_own"))
		if badL+badI > 0 {
			_, _ = s.DB.Exec(ctx, `insert into reports (reporter, target_kind, target_id, reason) values (null, 'profile', $1, 'word filter, links or interests')`, u.ID)
		}
		err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
			if err := social.SaveFields(ctx, tx, u.ID, fl); err != nil {
				return err
			}
			if err := social.SaveExtras(ctx, tx, u.ID, links, interests); err != nil {
				return err
			}
			_, err := social.Evaluate(ctx, tx, u.ID, social.Event{Kind: "profile"}, 0, false)
			return err
		})
		if err != nil {
			s.fail(w, r, err)
			return
		}
		back("saved=profile#profile")
	case "looks":
		err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
			return social.SaveLooks(ctx, tx, u.ID, f.Get("banner"), f.Get("backdrop"), f.Get("accent"))
		})
		if errors.Is(err, social.ErrNotNow) || errors.Is(err, social.ErrUnknown) {
			back("err=notOwned#looks")
			return
		}
		if err != nil {
			s.fail(w, r, err)
			return
		}
		back("saved=looks#looks")
	case "handle":
		err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error { return social.ChangeHandle(ctx, tx, u.ID, f.Get("handle")) })
		if err != nil {
			for _, e := range []error{social.ErrHandleBad, social.ErrHandleTaken, social.ErrHandleReserved, social.ErrHandleTooSoon} {
				if errors.Is(err, e) {
					back("err=" + e.Error() + "#handle")
					return
				}
			}
			s.fail(w, r, err)
			return
		}
		back("saved=handle#handle")
	case "privacy":
		set := social.LoadSettings(ctx, s.DB, u.ID)
		set.Profile = f.Get("profile") == "on"
		set.Courses, set.Badges, set.Certs, set.Heatmap = lvl(f.Get("courses")), lvl(f.Get("badges")), lvl(f.Get("certs")), lvl(f.Get("heatmap"))
		set.Feed, set.Skills, set.Crew = lvl(f.Get("feed")), lvl(f.Get("skills")), lvl(f.Get("crew"))
		set.Boards, set.Follows, set.Kudos, set.GitHub = f.Get("boards") == "on", f.Get("follows") == "on", f.Get("kudos") == "on", f.Get("github") == "on"
		if err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
			if _, err := social.EnsureHandle(ctx, tx, u.ID); err != nil {
				return err
			}
			return social.SaveSettings(ctx, tx, u.ID, set)
		}); err != nil {
			s.fail(w, r, err)
			return
		}
		back("saved=privacy#privacy")
	case "notify":
		set := social.LoadSettings(ctx, s.DB, u.ID)
		set.Mute = map[string]bool{}
		for _, k := range social.MutableKinds {
			if f.Get("n_"+k) != "on" {
				set.Mute[k] = true
			}
		}
		if err := social.SaveSettings(ctx, s.DB, u.ID, set); err != nil {
			s.fail(w, r, err)
			return
		}
		back("saved=notify#notify")
	case "streak":
		kind := f.Get("goal_kind")
		if kind != "weekly" {
			kind = "daily"
		}
		target, _ := strconv.Atoi(f.Get("weekly_target"))
		target = max(3, min(7, target))
		if _, err := s.DB.Exec(ctx, `insert into streaks (user_id, goal_kind, weekly_target) values ($1, $2, $3)
			on conflict (user_id) do update set goal_kind = $2, weekly_target = $3, updated_at = now()`, u.ID, kind, target); err != nil {
			s.fail(w, r, err)
			return
		}
		tz := f.Get("tz")
		if tz != "" && social.ValidTZ(tz) {
			tag, err := s.DB.Exec(ctx, `update users set tz = $2, tz_set_at = now() where id = $1 and tz <> $2 and (tz_set_at is null or tz_set_at < now() - interval '24 hours')`, u.ID, tz)
			if err != nil {
				s.fail(w, r, err)
				return
			}
			var cur string
			_ = s.DB.QueryRow(ctx, `select tz from users where id = $1`, u.ID).Scan(&cur)
			if tag.RowsAffected() == 0 && cur != tz {
				back("err=tzSoon#streak")
				return
			}
		}
		back("saved=streak#streak")
	case "delete":
		var h string
		_ = s.DB.QueryRow(ctx, `select coalesce(handle, '') from users where id = $1`, u.ID).Scan(&h)
		if h == "" || strings.TrimSpace(strings.ToLower(f.Get("confirm"))) != h || u.IsAdmin() {
			back("err=deleteConfirm#delete")
			return
		}
		err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
			// The handle is held for 90 days.
			if _, err := tx.Exec(ctx, `insert into handle_history (handle, user_id, until) values ($1, $2, now() + interval '90 days') on conflict (handle) do nothing`, h, u.ID); err != nil {
				return err
			}
			// Certificate links then say "removed by its owner".
			if _, err := tx.Exec(ctx, `insert into settings (key, value) select 'removed_cert:' || id, to_jsonb(now()) from certificates where user_id = $1 on conflict do nothing`, u.ID); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, `delete from users where id = $1`, u.ID)
			return err
		})
		if err != nil {
			s.fail(w, r, err)
			return
		}
		s.Auth.DestroySession(w, r)
		http.Redirect(w, r, "/", http.StatusSeeOther)
	default:
		http.Error(w, "bad request", http.StatusBadRequest)
	}
}

// exportData streams everything we keep about the learner as JSON.
func (s *Server) exportData(w http.ResponseWriter, r *http.Request, lang string) {
	ctx := r.Context()
	u := UserOf(r)
	if u == nil {
		signInFirst(w, r, lang)
		return
	}
	out := map[string]any{"exportedAt": time.Now().UTC()}
	tables := []struct{ name, q string }{
		{"profile", `select id, email, name, username, handle, bio, location, goal, fav_command, tz, lang, created_at from users where id = $1`},
		{"settings", `select value from user_settings where user_id = $1`},
		{"streak", `select * from streaks where user_id = $1`},
		{"progress", `select day_id, status, completed_at from progress where user_id = $1`},
		{"attempts", `select key, passed, attempts, hints_used, last_at from exercise_attempts where user_id = $1`},
		{"quizzes", `select day_id, score, total, answers, at from quiz_results where user_id = $1`},
		{"crew", `select crew, first_at from crew_met where user_id = $1`},
		{"badges", `select badge_id, tier, earned_at, pinned from user_badges where user_id = $1`},
		{"certificates", `select id, kind, course_id, path_id, title_snapshot, name_snapshot, issued_at, status, revoked_at from certificates where user_id = $1`},
		{"activity", `select kind, at, day_local, course_id, day_id, ref, data from activity where user_id = $1 order by id`},
		{"follows", `select followee_id, created_at from follows where follower_id = $1`},
		{"concepts", `select concept_id, strength from user_concepts where user_id = $1`},
	}
	for _, t := range tables {
		rows, err := s.DB.Query(ctx, `select coalesce(json_agg(row_to_json(x)), '[]'::json) from (`+t.q+`) x`, u.ID)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		var raw json.RawMessage
		if rows.Next() {
			_ = rows.Scan(&raw)
		}
		rows.Close()
		out[t.name] = raw
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="learn-linux-`+u.LabName()+`.json"`)
	enc := json.NewEncoder(w)
	enc.SetIndent("", " ")
	_ = enc.Encode(out)
}

// ---------- badges ----------

type badgesView struct {
	Cards    []badgeCard
	Groups   []badgeGroup
	Filter   string
	Earned   int
	Total    int
	SignedIn bool
}

type badgeGroup struct {
	Key   string
	Cards []badgeCard
}

func (s *Server) badgesPage(w http.ResponseWriter, r *http.Request, lang string) {
	ctx := r.Context()
	uid := userID(r)
	cards, total, err := s.badgeCards(ctx, lang, uid, true)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	v := badgesView{Filter: r.URL.Query().Get("show"), Total: total, SignedIn: uid != ""}
	close := map[string]social.Progress{}
	if uid != "" {
		if cs, err := social.CloseTo(ctx, s.DB, uid, 100); err == nil {
			for _, c := range cs {
				close[c.Badge.ID] = c
			}
		}
	}
	order := []string{"start", "progress", "skill", "streak", "crew", "course", "social"}
	by := map[string][]badgeCard{}
	for _, c := range cards {
		if c.Earned {
			v.Earned++
		}
		if p, ok := close[c.ID]; ok {
			c.Have, c.Need = p.Have, p.Need
		}
		switch v.Filter {
		case "earned":
			if !c.Earned {
				continue
			}
		case "close":
			if c.Need == 0 {
				continue
			}
		case "locked":
			if c.Earned {
				continue
			}
		default:
			v.Filter = ""
		}
		by[c.Group] = append(by[c.Group], c)
	}
	for _, g := range order {
		if len(by[g]) > 0 {
			v.Groups = append(v.Groups, badgeGroup{g, by[g]})
		}
	}
	s.render(w, r, 200, "badges", Page{Lang: lang, Title: i18n.T(lang, "badgesTitle"), Path: "/badges", Class: "me", Data: v})
}

type badgeView struct {
	Card    badgeCard
	Big     template.HTML
	Tiers   []tierRow
	Recent  []social.Person
	Holders int
}

type tierRow struct {
	Name   string
	Need   int
	Rarity int
	Mine   bool
}

func (s *Server) badgePage(w http.ResponseWriter, r *http.Request, lang string) {
	ctx := r.Context()
	b, ok := social.BadgeByID(ctx, s.DB, r.PathValue("id"))
	if !ok {
		s.notFound(w, r, lang)
		return
	}
	uid := userID(r)
	card := badgeCard{ID: b.ID, Name: badgeName(b, lang), Text: badgeText(b, 0, lang), Color: b.Color(), Group: b.Group, Rarity: -1}
	if uid != "" {
		_ = s.DB.QueryRow(ctx, `select tier, earned_at from user_badges where user_id = $1 and badge_id = $2`, uid, b.ID).Scan(&card.Tier, &card.At)
		card.Earned = card.Tier > 0
		if card.Earned {
			card.TierName = tierName(lang, b, card.Tier)
		}
	}
	v := badgeView{Card: card, Big: social.Keycap(b, max(card.Tier, len(b.Tiers)), !card.Earned, 160, card.Name)}
	if card.Earned {
		v.Big = social.Keycap(b, card.Tier, false, 160, card.Name)
	}
	rar := s.rarities(ctx)
	if b.Tiered() {
		for i, need := range b.Tiers {
			v.Tiers = append(v.Tiers, tierRow{Name: i18n.T(lang, fmt.Sprintf("tier.%d", i+1)), Need: need, Rarity: rarOr(rar, b.ID, i+1), Mine: card.Tier >= i+1})
		}
	} else {
		v.Card.Rarity = rarOr(rar, b.ID, 1)
	}
	_ = s.DB.QueryRow(ctx, `select count(*)::int from user_badges where badge_id = $1`, b.ID).Scan(&v.Holders)
	// Recently earned by: public profiles only.
	rows, err := s.DB.Query(ctx, `select ub.user_id from user_badges ub join users u on u.id = ub.user_id join user_settings st on st.user_id = u.id
		where ub.badge_id = $1 and (st.value->>'profile')::boolean and coalesce(st.value->>'badges', 'public') = 'public' and not u.social_banned and u.handle is not null
		order by ub.earned_at desc limit 12`, b.ID)
	if err == nil {
		var ids []string
		for rows.Next() {
			var id string
			if rows.Scan(&id) == nil {
				ids = append(ids, id)
			}
		}
		rows.Close()
		ppl, _ := social.People(ctx, s.DB, ids)
		for _, id := range ids {
			v.Recent = append(v.Recent, ppl[id])
		}
	}
	s.render(w, r, 200, "badge", Page{Lang: lang, Title: card.Name + " · " + i18n.T(lang, "badgesTitle"), Path: "/badges/" + b.ID, Class: "me", Data: v,
		Meta: &ogMeta{Title: card.Name, Description: card.Text, Image: s.Cfg.Origin + "/og/badge/" + b.ID + ".png?lang=" + lang, URL: s.Cfg.Origin + "/badges/" + b.ID}})
}

func rarOr(r map[string]int, id string, t int) int {
	if v, ok := r[fmt.Sprintf("%s:%d", id, t)]; ok {
		return v
	}
	return -1
}

// badgeSVG serves a keycap: /badge/<id>.svg or /badge/<id>-<tier>.svg.
func (s *Server) badgeSVG(w http.ResponseWriter, r *http.Request) {
	f := strings.TrimSuffix(r.PathValue("file"), ".svg")
	tier := 0
	if i := strings.LastIndex(f, "~"); i > 0 {
		tier, _ = strconv.Atoi(f[i+1:])
		f = f[:i]
	}
	b, ok := social.BadgeByID(r.Context(), s.DB, f)
	if !ok {
		http.NotFound(w, r)
		return
	}
	if tier <= 0 {
		tier = len(b.Tiers)
	}
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	svg := strings.Replace(string(social.Keycap(b, tier, false, 128, badgeName(b, "en"))), "<svg ", `<svg xmlns="http://www.w3.org/2000/svg" `, 1)
	_, _ = w.Write([]byte(svg))
}

func (s *Server) apiPin(w http.ResponseWriter, r *http.Request) {
	u := UserOf(r)
	if u == nil {
		http.Error(w, "sign in first", http.StatusUnauthorized)
		return
	}
	var b struct {
		ID  string `json:"id"`
		Pin bool   `json:"pin"`
	}
	if !readJSON(w, r, &b) {
		return
	}
	ctx := r.Context()
	if b.Pin {
		var n int
		_ = s.DB.QueryRow(ctx, `select count(*)::int from user_badges where user_id = $1 and pinned`, u.ID).Scan(&n)
		if n >= 6 {
			http.Error(w, "six at most", http.StatusConflict)
			return
		}
	}
	if _, err := s.DB.Exec(ctx, `update user_badges set pinned = $3 where user_id = $1 and badge_id = $2`, u.ID, b.ID, b.Pin); err != nil {
		s.fail(w, r, err)
		return
	}
	writeOK(w)
}

// ---------- certificates ----------

type certView struct {
	C        *social.Cert
	Valid    bool
	Removed  bool
	Title    string
	Outline  []string
	Owner    *social.Profile
	Public   bool // owner's profile is public
	Own      bool
	Lang     string // shown language
	Crew     []string
	URL      string
	LinkedIn string
	QR       template.HTML
	Issuer   string
}

// certificate (old URL /c/{slug}/certificate): issue if needed, then go to /cert/{id}.
func (s *Server) certificate(w http.ResponseWriter, r *http.Request, lang string) {
	ctx := r.Context()
	u := UserOf(r)
	if u == nil {
		signInFirst(w, r, lang)
		return
	}
	c, ok := s.loadCourse(ctx, r, r.PathValue("slug"))
	if !ok {
		s.notFound(w, r, lang)
		return
	}
	var id string
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		old, err := social.CourseCertOf(ctx, tx, u.ID, c.ID)
		if err != nil {
			return err
		}
		if old != nil {
			id = old.ID
			return nil
		}
		id, err = social.IssueCourseCert(ctx, tx, s.certSecret(ctx), u.ID, c.ID, lang)
		return err
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if id != "" {
		http.Redirect(w, r, "/cert/"+id, http.StatusSeeOther)
		return
	}
	miss, err := social.CourseMissing(ctx, s.DB, u.ID, c.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	d := map[string]any{"Slug": c.Slug, "Title": c.Title.Pick(lang), "Days": miss.Days, "Exercises": miss.Exercises}
	s.render(w, r, 200, "cert_missing", Page{Lang: lang, Title: i18n.T(lang, "certificate"), Path: "/c/" + c.Slug + "/certificate", Class: "cert-body", Data: d})
}

func (s *Server) certPage(w http.ResponseWriter, r *http.Request, lang string) {
	ctx := r.Context()
	id := social.NormCertID(r.PathValue("id"))
	if id == "" {
		s.notFound(w, r, lang)
		return
	}
	if id != r.PathValue("id") {
		http.Redirect(w, r, "/cert/"+id, http.StatusMovedPermanently)
		return
	}
	c, err := social.CertByID(ctx, s.DB, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if c == nil {
		// A deleted account's certificate: say so instead of a bare 404.
		var gone bool
		_ = s.DB.QueryRow(ctx, `select exists(select 1 from settings where key = $1)`, "removed_cert:"+id).Scan(&gone)
		if gone {
			s.render(w, r, 410, "cert", Page{Lang: lang, Title: i18n.T(lang, "certificate"), Path: "/cert/" + id, Class: "cert-body", Data: certView{Removed: true, Lang: lang}})
			return
		}
		s.notFound(w, r, lang)
		return
	}
	u := UserOf(r)
	own := u != nil && u.ID == c.UserID
	if c.Status == "pending" && !own && (u == nil || !u.IsAdmin()) {
		s.notFound(w, r, lang)
		return
	}
	show := r.URL.Query().Get("in")
	if !i18n.IsLang(show) {
		show = lang
	}
	v := certView{C: c, Valid: c.Valid(s.certSecret(ctx)), Title: pickMap(c.Title, show), Outline: c.Outline[show], Own: own, Lang: show,
		URL: s.Cfg.Origin + "/cert/" + c.ID, Issuer: i18n.T(show, "certIssuer")}
	if len(v.Outline) == 0 {
		v.Outline = c.Outline["en"]
	}
	if p, err := social.LoadProfile(ctx, s.DB, c.UserID); err == nil {
		v.Owner = p
		v.Public = social.Visible(social.Stranger, p.Settings, p.Banned, social.PartCerts)
	}
	if c.CourseID > 0 {
		crews, _ := s.courseCrews(ctx)
		v.Crew = crews[c.CourseID]
	}
	v.QR = qrSVG(v.URL)
	li := url.Values{}
	li.Set("startTask", "CERTIFICATION_NAME")
	li.Set("name", v.Title)
	li.Set("organizationName", i18n.T("en", "certIssuerOrg"))
	li.Set("issueYear", strconv.Itoa(c.IssuedAt.Year()))
	li.Set("issueMonth", strconv.Itoa(int(c.IssuedAt.Month())))
	li.Set("certUrl", s.Cfg.Origin+"/cert/"+c.ID)
	li.Set("certId", c.ID)
	v.LinkedIn = "https://www.linkedin.com/profile/add?" + li.Encode()
	if !own && c.Status == "issued" && c.RevokedAt == nil {
		_, _ = s.DB.Exec(ctx, `update certificates set views = views + 1 where id = $1`, c.ID)
	}
	s.render(w, r, 200, "cert", Page{Lang: lang, Title: v.Title + " · " + i18n.T(lang, "certificate"), Path: "/cert/" + c.ID, Class: "cert-body", Data: v,
		Meta: &ogMeta{Title: i18n.T(lang, "ogCert", c.Name, v.Title), Description: i18n.T(lang, "certVerified", i18n.T(lang, "certIssuerOrg"), c.IssuedAt.Format("2006-01-02"), c.Name),
			Image: s.Cfg.Origin + "/og/cert/" + c.ID + ".png?lang=" + lang, URL: v.URL}})
}

// certPost: the owner renames their certificate once.
func (s *Server) certPost(w http.ResponseWriter, r *http.Request, lang string) {
	u := UserOf(r)
	if u == nil {
		signInFirst(w, r, lang)
		return
	}
	id := social.NormCertID(r.PathValue("id"))
	name := strings.Join(strings.Fields(r.FormValue("name")), " ")
	if id == "" || name == "" || len([]rune(name)) > 60 {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if err := social.RenameCert(r.Context(), s.DB, s.certSecret(r.Context()), u.ID, id, name); err != nil {
		s.fail(w, r, err)
		return
	}
	http.Redirect(w, r, "/cert/"+id, http.StatusSeeOther)
}

// ---------- feed, people, boards ----------

type feedView struct {
	Feed      []feedDay
	Following int
	OnPath    []social.Person
	More      int64
}

func (s *Server) feedPage(w http.ResponseWriter, r *http.Request, lang string) {
	ctx := r.Context()
	u := UserOf(r)
	if u == nil {
		signInFirst(w, r, lang)
		return
	}
	ids, err := social.Followees(ctx, s.DB, u.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	v := feedView{Following: len(ids)}
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	if len(ids) > 0 {
		feed, more, err := s.followFeed(ctx, lang, u, ids, before, 200)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		v.Feed, v.More = feed, more
	}
	v.OnPath, _ = social.OnPath(ctx, s.DB, u.ID, 12)
	s.render(w, r, 200, "feed", Page{Lang: lang, Title: i18n.T(lang, "feedTitle"), Path: "/feed", Class: "me", Data: v})
}

// followFeed: what people the viewer follows did, if they let the viewer see it.
func (s *Server) followFeed(ctx context.Context, lang string, u *auth.User, ids []string, before int64, limit int) ([]feedDay, int64, error) {
	people, err := social.People(ctx, s.DB, ids)
	if err != nil {
		return nil, 0, err
	}
	allowed := []string{}
	for _, id := range ids {
		p, err := social.LoadProfile(ctx, s.DB, id)
		if err != nil {
			continue
		}
		if social.Visible(social.RelationOf(ctx, s.DB, u.ID, id), p.Settings, p.Banned, social.PartFeed) {
			allowed = append(allowed, id)
		}
	}
	if len(allowed) == 0 {
		return nil, 0, nil
	}
	rows, err := social.Rows(ctx, s.DB, social.Query{Users: allowed, Kinds: social.BigKinds, Before: before, Limit: limit, Viewer: u.ID})
	if err != nil {
		return nil, 0, err
	}
	var more int64
	if len(rows) == limit {
		more = rows[len(rows)-1].ID
	}
	// Bronze badges stay out of others' feeds (silver and up, and single badges).
	kept := rows[:0]
	for _, r := range rows {
		if r.Kind == social.BadgeEarned && !r.Public {
			b, ok := social.BadgeByID(ctx, s.DB, r.Ref)
			if ok && b.Tiered() && num(r.Data["tier"]) < 2 {
				continue
			}
		}
		kept = append(kept, r)
	}
	var tz string
	_ = s.DB.QueryRow(ctx, `select tz from users where id = $1`, u.ID).Scan(&tz)
	feed := s.feedDays(ctx, lang, kept, people, u.ID, social.TodayOf(tz))
	for i := range feed {
		for j := range feed[i].Items {
			it := &feed[i].Items[j]
			if p, err := social.LoadProfile(ctx, s.DB, it.Who.ID); err == nil && !p.Settings.Kudos {
				it.CanKudos = false
			}
		}
	}
	return feed, more, nil
}

type peopleView struct {
	Q      string
	People []personRow
	OnPath []personRow
	Empty  emptyNext // next steps when there is nobody to show
}

type personRow struct {
	social.Person
	Following bool
}

func (s *Server) peoplePage(w http.ResponseWriter, r *http.Request, lang string) {
	ctx := r.Context()
	uid := userID(r)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if len(q) > 40 {
		q = q[:40]
	}
	v := peopleView{Q: q}
	following := map[string]bool{}
	if uid != "" {
		ids, _ := social.Followees(ctx, s.DB, uid)
		for _, id := range ids {
			following[id] = true
		}
		if q == "" {
			on, _ := social.OnPath(ctx, s.DB, uid, 12)
			for _, p := range on {
				v.OnPath = append(v.OnPath, personRow{p, following[p.ID]})
			}
		}
	}
	list, err := social.PublicPeople(ctx, s.DB, uid, q, 60)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	for _, p := range list {
		v.People = append(v.People, personRow{p, following[p.ID]})
	}
	if q == "" && len(v.People) == 0 && len(v.OnPath) == 0 {
		v.Empty = s.emptyNextFor(ctx, uid, lang)
	}
	s.render(w, r, 200, "people", Page{Lang: lang, Title: i18n.T(lang, "peopleTitle"), Path: "/people", Class: "me", Data: v})
}

type boardsView struct {
	Tab    string
	Lines  []social.BoardLine
	Mine   *social.BoardLine
	OptIn  bool
	Course []courseBoard
	Signed bool
}

type courseBoard struct {
	Title, Slug string
	People      []social.Person
	Dates       []time.Time
}

func (s *Server) boardsPage(w http.ResponseWriter, r *http.Request, lang string) {
	ctx := r.Context()
	u := UserOf(r)
	v := boardsView{Tab: r.URL.Query().Get("tab"), Signed: u != nil}
	if u != nil {
		v.OptIn = social.LoadSettings(ctx, s.DB, u.ID).Boards
	}
	vid := ""
	if u != nil {
		vid = u.ID
	}
	switch v.Tab {
	case "friends":
		if u == nil {
			signInFirst(w, r, lang)
			return
		}
		ids, _ := social.Followees(ctx, s.DB, u.ID)
		ids = append(ids, u.ID)
		lines, err := social.WeekBoard(ctx, s.DB, vid, ids)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		v.Lines = lines
	case "courses":
		rows, err := s.DB.Query(ctx, `select c.slug, c.title, a.user_id, a.at from activity a join courses c on c.id = a.course_id
			join users u on u.id = a.user_id join user_settings st on st.user_id = u.id
			where a.kind = 'course_done' and a.at > now() - interval '30 days' and (st.value->>'boards')::boolean and (st.value->>'profile')::boolean and not u.social_banned
			order by c.position, c.id, a.at`)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		idx := map[string]int{}
		var ids []string
		type fin struct {
			slug string
			uid  string
			at   time.Time
		}
		var fins []fin
		for rows.Next() {
			var slug string
			var title map[string]string
			var f fin
			if rows.Scan(&slug, &title, &f.uid, &f.at) != nil {
				continue
			}
			f.slug = slug
			if _, ok := idx[slug]; !ok {
				idx[slug] = len(v.Course)
				v.Course = append(v.Course, courseBoard{Title: pickMap(title, lang), Slug: slug})
			}
			fins = append(fins, f)
			ids = append(ids, f.uid)
		}
		rows.Close()
		ppl, _ := social.People(ctx, s.DB, ids)
		for _, f := range fins {
			cb := &v.Course[idx[f.slug]]
			cb.People = append(cb.People, ppl[f.uid])
			cb.Dates = append(cb.Dates, f.at)
		}
	default:
		v.Tab = "week"
		lines, err := social.WeekBoard(ctx, s.DB, vid, nil)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		v.Lines = lines
	}
	for i := range v.Lines {
		if v.Lines[i].Me {
			l := v.Lines[i]
			v.Mine = &l
		}
	}
	if len(v.Lines) > 50 {
		v.Lines = v.Lines[:50]
	}
	s.render(w, r, 200, "boards", Page{Lang: lang, Title: i18n.T(lang, "boardsTitle"), Path: "/boards", Class: "me", Data: v})
}

// invite: /i/{handle} remembers who invited the visitor for 30 days.
func (s *Server) invite(w http.ResponseWriter, r *http.Request, lang string) {
	h := strings.ToLower(r.PathValue("handle"))
	p, err := social.ProfileByHandle(r.Context(), s.DB, h)
	if err == nil && p != nil && UserOf(r) == nil {
		http.SetCookie(w, &http.Cookie{Name: "ll_inv", Value: p.ID, Path: "/", MaxAge: 30 * 24 * 3600, HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: s.Cfg.Secure()})
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// ---------- follow, kudos, report ----------

func (s *Server) apiFollow(w http.ResponseWriter, r *http.Request) {
	u := UserOf(r)
	if u == nil {
		http.Error(w, "sign in first", http.StatusUnauthorized)
		return
	}
	var b struct {
		ID     string `json:"id"`
		Action string `json:"action"` // follow, unfollow, block, unblock
		Lang   string `json:"lang"`
	}
	if !readJSON(w, r, &b) || b.ID == "" {
		return
	}
	ctx := r.Context()
	var res *social.Result
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		var err error
		switch b.Action {
		case "follow":
			res, err = social.Follow(ctx, tx, u.ID, b.ID)
		case "unfollow":
			err = social.Unfollow(ctx, tx, u.ID, b.ID)
		case "block", "unblock":
			err = social.Block(ctx, tx, u.ID, b.ID, b.Action == "block")
		default:
			err = errors.New("bad action")
		}
		return err
	})
	switch {
	case errors.Is(err, social.ErrFollowLimit):
		http.Error(w, i18n.T(b.Lang, "followLimit"), http.StatusTooManyRequests)
		return
	case errors.Is(err, social.ErrFollowOff), errors.Is(err, social.ErrBanned):
		http.Error(w, i18n.T(b.Lang, "followOff"), http.StatusForbidden)
		return
	case err != nil:
		s.fail(w, r, err)
		return
	}
	st := social.FollowStateOf(ctx, s.DB, u.ID, b.ID)
	v := map[string]any{"ok": true, "following": st.Following, "followers": st.Followers, "blocked": st.Blocked}
	if res != nil && len(res.Awards) > 0 {
		v["awards"] = s.awardViews(ctx, b.Lang, res.Awards)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) apiKudos(w http.ResponseWriter, r *http.Request) {
	u := UserOf(r)
	if u == nil {
		http.Error(w, "sign in first", http.StatusUnauthorized)
		return
	}
	var b struct {
		ID   int64  `json:"id"`
		Lang string `json:"lang"`
	}
	if !readJSON(w, r, &b) || b.ID <= 0 {
		return
	}
	var n int
	err := pgx.BeginFunc(r.Context(), s.DB, func(tx pgx.Tx) error {
		var err error
		n, err = social.Kudos(r.Context(), tx, u.ID, b.ID)
		return err
	})
	switch {
	case errors.Is(err, social.ErrFollowLimit):
		http.Error(w, "limit", http.StatusTooManyRequests)
		return
	case errors.Is(err, social.ErrFollowOff), errors.Is(err, social.ErrBanned), errors.Is(err, pgx.ErrNoRows):
		http.Error(w, "not allowed", http.StatusForbidden)
		return
	case err != nil:
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "kudos": n})
}

func (s *Server) apiReport(w http.ResponseWriter, r *http.Request) {
	u := UserOf(r)
	if u == nil {
		http.Error(w, "sign in first", http.StatusUnauthorized)
		return
	}
	var b struct {
		Kind   string `json:"kind"`
		ID     string `json:"id"`
		Reason string `json:"reason"`
	}
	if !readJSON(w, r, &b) || (b.Kind != "profile" && b.Kind != "cert") || b.ID == "" || len(b.Reason) > 500 {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if !attemptLimit.allow("r:"+u.ID, 10, 24*time.Hour) {
		http.Error(w, "slow down", http.StatusTooManyRequests)
		return
	}
	if _, err := s.DB.Exec(r.Context(), `insert into reports (reporter, target_kind, target_id, reason) values ($1, $2, $3, $4)`, u.ID, b.Kind, b.ID, b.Reason); err != nil {
		s.fail(w, r, err)
		return
	}
	writeOK(w)
}

// ---------- notifications ----------

type noteView struct {
	Notes []noteRow
	Empty emptyNext // next steps when there are no notes
}

type noteRow struct {
	social.Note
	Text string
	Href string
	Ava  template.HTML
}

func (s *Server) noteRows(ctx context.Context, lang, userID string, limit int) ([]noteRow, error) {
	notes, err := social.Notes(ctx, s.DB, userID, limit)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, n := range notes {
		if f, ok := n.Data["from"].(string); ok {
			ids = append(ids, f)
		}
	}
	ppl, _ := social.People(ctx, s.DB, ids)
	var out []noteRow
	for _, n := range notes {
		row := noteRow{Note: n}
		who := social.Person{}
		if f, ok := n.Data["from"].(string); ok {
			who = ppl[f]
			row.Ava = avatar(who, 28)
		}
		title := func() string {
			if m, ok := n.Data["title"].(map[string]any); ok {
				t := map[string]string{}
				for k, v := range m {
					t[k], _ = v.(string)
				}
				return pickMap(t, lang)
			}
			return ""
		}
		switch n.Kind {
		case social.NFollower:
			row.Text, row.Href = i18n.T(lang, "note.follower", displayName(who)), "/u/"+who.Handle
		case social.NKudos:
			row.Text, row.Href = i18n.T(lang, "note.kudos", displayName(who)), "/me/activity"
		case social.NBadge:
			row.Text, row.Href = i18n.T(lang, "note.badge"), "/badges"
		case social.NCert:
			row.Text, row.Href = i18n.T(lang, "note.cert", title()), "/cert/"+fmt.Sprint(n.Data["cert"])
		case social.NCertPending:
			row.Text, row.Href = i18n.T(lang, "note.certPending", title()), "/cert/"+fmt.Sprint(n.Data["cert"])
		case social.NStreakRisk:
			row.Text, row.Href = i18n.T(lang, "note.streakRisk", num(n.Data["streak"])), "/"
		case social.NStreakFrozen:
			row.Text, row.Href = i18n.T(lang, "note.streakFrozen", num(n.Data["days"]), num(n.Data["streak"]), num(n.Data["left"])), "/me"
		case social.NReview:
			row.Text, row.Href = i18n.T(lang, "note.review"), "/me"
		case social.NBackfillBadge:
			row.Text, row.Href = i18n.T(lang, "note.backfill", num(n.Data["count"])), "/badges?show=earned"
		default:
			continue
		}
		if row.Ava == "" {
			row.Ava = template.HTML(`<span class="note-ico">`) + icon(noteIcon(n.Kind), 16) + template.HTML(`</span>`)
		}
		out = append(out, row)
	}
	return out, nil
}

func noteIcon(kind string) string {
	switch kind {
	case social.NCert, social.NCertPending:
		return "shield"
	case social.NStreakRisk:
		return "bell"
	case social.NStreakFrozen:
		return "snow"
	case social.NReview:
		return "retry"
	}
	return "spark"
}

func (s *Server) notesPage(w http.ResponseWriter, r *http.Request, lang string) {
	u := UserOf(r)
	if u == nil {
		signInFirst(w, r, lang)
		return
	}
	ctx := r.Context()
	s.streakRiskNote(ctx, u.ID)
	rows, err := s.noteRows(ctx, lang, u.ID, 100)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	v := noteView{Notes: rows}
	if len(rows) == 0 {
		v.Empty = emptyNext{Next: s.nextStep(ctx, u.ID, lang)}
	}
	s.render(w, r, 200, "notifications", Page{Lang: lang, Title: i18n.T(lang, "notesTitle"), Path: "/notifications", Class: "me", Data: v})
	_ = social.MarkRead(ctx, s.DB, u.ID, 0)
}

func (s *Server) apiNotes(w http.ResponseWriter, r *http.Request) {
	u := UserOf(r)
	if u == nil {
		http.Error(w, "sign in first", http.StatusUnauthorized)
		return
	}
	lang := r.URL.Query().Get("lang")
	if !i18n.IsLang(lang) {
		lang = "ka"
	}
	s.streakRiskNote(r.Context(), u.ID)
	rows, err := s.noteRows(r.Context(), lang, u.ID, 12)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	type out struct {
		ID   int64         `json:"id"`
		Text string        `json:"text"`
		Href string        `json:"href"`
		Ava  template.HTML `json:"ava"`
		Read bool          `json:"read"`
		When string        `json:"when"`
	}
	list := []out{}
	for _, n := range rows {
		list = append(list, out{n.ID, n.Text, n.Href, n.Ava, n.Read, shortDate(lang, n.At)})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"notes": list, "all": i18n.T(lang, "notesAll"), "none": i18n.T(lang, "notesNone"), "markRead": i18n.T(lang, "markRead")})
}

func (s *Server) apiNotesRead(w http.ResponseWriter, r *http.Request) {
	u := UserOf(r)
	if u == nil {
		http.Error(w, "sign in first", http.StatusUnauthorized)
		return
	}
	var b struct {
		ID int64 `json:"id"`
	}
	if !readJSON(w, r, &b) {
		return
	}
	if err := social.MarkRead(r.Context(), s.DB, u.ID, b.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	writeOK(w)
}

// streakRiskNote: after 18:00 local, a live streak with nothing done today
// gets one note per day.
func (s *Server) streakRiskNote(ctx context.Context, userID string) {
	var tz string
	if s.DB.QueryRow(ctx, `select tz from users where id = $1`, userID).Scan(&tz) != nil {
		return
	}
	loc := social.Loc(tz)
	now := time.Now()
	if now.In(loc).Hour() < 18 {
		return
	}
	today := social.DayOf(now, loc)
	v := social.Show(social.LoadStreak(ctx, s.DB, userID), today, now)
	if v.Current == 0 || v.DoneToday || v.Freezes > 0 {
		return // a freeze covers today
	}
	var had bool
	_ = s.DB.QueryRow(ctx, `select exists(select 1 from notifications where user_id = $1 and kind = 'streak_risk' and data->>'day' = $2)`, userID, today.Format("2006-01-02")).Scan(&had)
	if !had {
		_ = social.Notify(ctx, s.DB, userID, social.NStreakRisk, map[string]any{"streak": v.Current, "day": today.Format("2006-01-02")})
	}
}

// cutRunes keeps at most n runes of s.
func cutRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "..."
}
