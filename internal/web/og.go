package web

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/xenycx/learn-linux/internal/crew"
	"github.com/xenycx/learn-linux/internal/i18n"
	"github.com/xenycx/learn-linux/internal/og"
	"github.com/xenycx/learn-linux/internal/social"
)

// ogImage serves /og/{kind}/{file} (and /og/badge/{handle}/{file}) as a
// PNG made once and kept on disk by a hash of what it shows.
func (s *Server) ogImage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	kind := r.PathValue("kind")
	file := strings.TrimSuffix(r.PathValue("file"), ".png")
	lang := r.URL.Query().Get("lang")
	if !i18n.IsLang(lang) {
		lang = "en"
	}
	T := func(k string, a ...any) string { return i18n.T(lang, k, a...) }
	host := strings.TrimPrefix(strings.TrimPrefix(s.Cfg.Origin, "https://"), "http://")
	var key string
	var draw func() []byte
	generic := func() {
		key = "site|" + lang
		draw = func() []byte {
			c := og.New(og.Amber)
			c.Frame(T("siteName"), host)
			c.Text(72, 300, T("tagline"), og.Bold, 64, og.Text)
			x := 72
			for _, n := range []string{"ls", "cd", "grep", "chmod", "sudo", "ps", "ssh", "man"} {
				x += c.Plate(x, 380, n, og.Hex(crew.Get(n).Color())) + 12
			}
			return c.PNG()
		}
	}
	switch kind {
	case "site":
		generic()
	case "u":
		p, err := social.ProfileByHandle(ctx, s.DB, file)
		if err != nil || p == nil || !social.Visible(social.Stranger, p.Settings, p.Banned, social.PartProfile) {
			generic()
			break
		}
		st, err := social.LoadStats(ctx, s.DB, p.ID)
		if err != nil {
			generic()
			break
		}
		v := social.Show(social.LoadStreak(ctx, s.DB, p.ID), social.TodayOf(p.TZ), time.Now())
		var badges int
		_ = s.DB.QueryRow(ctx, `select count(*)::int from user_badges where user_id = $1`, p.ID).Scan(&badges)
		showBadges := social.Visible(social.Stranger, p.Settings, p.Banned, social.PartBadges)
		showHeat := social.Visible(social.Stranger, p.Settings, p.Banned, social.PartHeatmap)
		showCourses := social.Visible(social.Stranger, p.Settings, p.Banned, social.PartCourses)
		name := displayName(p.Person)
		key = fmt.Sprintf("u|%s|%s|%s|%d|%d|%d|%d|%d|%s|%v%v%v", lang, p.Handle, name, v.Current, st.Exercises, st.Courses, badges, len(st.Met), p.Fav, showBadges, showHeat, showCourses)
		draw = func() []byte {
			accent := og.Amber
			if p.Fav != "" {
				accent = og.Hex(crew.Get(p.Fav).Color())
			}
			c := og.New(accent)
			c.Frame(T("siteName"), host)
			c.Text(72, 180, "["+p.Handle+"@rocky9 ~]$ whoami", og.Mono, 30, og.Amber)
			n, size := og.Fit(name, og.Bold, 96, 54, og.W-144)
			c.Text(72, 290, n, og.Bold, size, og.Text)
			if p.Bio != "" {
				for i, l := range og.Wrap(p.Bio, og.Regular, 28, og.W-144, 1) {
					c.Text(72, 344+i*36, l, og.Regular, 28, og.Quiet)
				}
			}
			x := 72
			stat := func(val, label string) {
				w := max(og.Measure(val, og.Bold, 64), og.Measure(label, og.Regular, 22))
				c.Text(x, 480, val, og.Bold, 64, og.Text)
				c.Text(x, 516, label, og.Regular, 22, og.Faint)
				x += w + 64
			}
			if showHeat {
				stat(fmt.Sprint(v.Current), T("statStreak"))
			}
			stat(fmt.Sprint(st.Exercises), T("statExercises"))
			if showCourses {
				stat(fmt.Sprint(st.Courses), T("statCourses"))
			}
			if showBadges {
				stat(fmt.Sprint(badges), T("statBadges"))
			}
			met, total := crewCount(st.Met)
			stat(fmt.Sprintf("%d/%d", met, total), T("statCrew"))
			return c.PNG()
		}
	case "cert":
		c0, err := social.CertByID(ctx, s.DB, social.NormCertID(file))
		if err != nil || c0 == nil || c0.Status != "issued" || c0.RevokedAt != nil {
			generic()
			break
		}
		title := pickMap(c0.Title, lang)
		key = fmt.Sprintf("cert|%s|%s|%s|%s", lang, c0.ID, c0.Name, title)
		draw = func() []byte {
			c := og.New(og.Amber)
			c.Frame(T("certIssuer"), host)
			c.Text(72, 190, T("certificate"), og.Bold, 34, og.Amber)
			n, size := og.Fit(c0.Name, og.Bold, 88, 52, og.W-144)
			c.Text(72, 290, n, og.Bold, size, og.Text)
			for i, l := range og.Wrap(title, og.Bold, 40, og.W-144, 2) {
				c.Text(72, 360+i*50, l, og.Bold, 40, og.Quiet)
			}
			c.Text(72, 520, "$ verify "+c0.ID, og.Mono, 26, og.Faint)
			ok := "OK  " + T("certExercisesChecked", c0.Exercises) + "  ·  " + c0.IssuedAt.Format("2006-01-02")
			c.Text(72, 556, ok, og.Mono, 24, og.OK)
			return c.PNG()
		}
	case "badge":
		h := r.PathValue("handle")
		b, ok := social.BadgeByID(ctx, s.DB, file)
		if !ok {
			generic()
			break
		}
		tier := len(b.Tiers)
		who := ""
		if h != "" {
			p, err := social.ProfileByHandle(ctx, s.DB, h)
			if err == nil && p != nil && social.Visible(social.Stranger, p.Settings, p.Banned, social.PartBadges) {
				var t int
				if s.DB.QueryRow(ctx, `select tier from user_badges where user_id = $1 and badge_id = $2`, p.ID, b.ID).Scan(&t) == nil {
					tier, who = t, displayName(p.Person)
				}
			}
		}
		name := badgeName(b, lang)
		text := badgeText(b, tier, lang)
		key = fmt.Sprintf("badge|%s|%s|%d|%s|%s", lang, b.ID, tier, who, name)
		draw = func() []byte {
			rim := og.Hex(b.Color())
			if b.Family == "special" {
				rim = og.Amber
			}
			c := og.New(rim)
			c.Frame(T("siteName"), host)
			glyph := b.Glyph
			if glyph == "" {
				glyph = crew.NameOf(b.Face)
			}
			t := tier
			if !b.Tiered() {
				t = 0
			}
			c.Keycap(72, 170, 260, rim, glyph, t)
			x := 380
			if who != "" {
				c.Text(x, 210, who, og.Regular, 30, og.Quiet)
			}
			n, size := og.Fit(name, og.Bold, 72, 40, og.W-x-72)
			c.Text(x, 300, n, og.Bold, size, og.Text)
			if tn := tierName(lang, b, tier); tn != "" {
				c.Text(x, 350, tn, og.Mono, 26, rim)
			}
			for i, l := range og.Wrap(text, og.Regular, 30, og.W-x-72, 3) {
				c.Text(x, 410+i*40, l, og.Regular, 30, og.Quiet)
			}
			return c.PNG()
		}
	case "course":
		co, err := s.Learn.CourseBySlug(ctx, file)
		if err != nil || co == nil || !co.Published {
			generic()
			break
		}
		crews, _ := s.courseCrews(ctx)
		cs := crews[co.ID]
		title, sum := co.Title.Pick(lang), co.Summary.Pick(lang)
		key = fmt.Sprintf("course|%s|%s|%s|%s|%v|%d", lang, co.Slug, title, sum, cs, co.Brief.Days)
		draw = func() []byte {
			accent := og.Amber
			if len(cs) > 0 {
				accent = og.Hex(crew.Get(cs[0]).Color())
			}
			c := og.New(accent)
			c.Frame(T("siteName"), host)
			c.Text(72, 170, T("level."+strings.ToLower(co.Brief.Level))+"  ·  "+T("days", max(co.Brief.Days, 1)), og.Mono, 26, og.Amber)
			lines := og.Wrap(title, og.Bold, 76, og.W-144, 2)
			for i, l := range lines {
				c.Text(72, 260+i*84, l, og.Bold, 76, og.Text)
			}
			y := 260 + len(lines)*84
			for i, l := range og.Wrap(sum, og.Regular, 28, og.W-144, 2) {
				c.Text(72, y+i*38, l, og.Regular, 28, og.Quiet)
			}
			x := 72
			for i, n := range cs {
				if i >= 9 || x > og.W-200 {
					break
				}
				x += c.Plate(x, 500, crew.NameOf(n), og.Hex(crew.Get(n).Color())) + 12
			}
			return c.PNG()
		}
	default:
		http.NotFound(w, r)
		return
	}
	sum := sha256.Sum256([]byte(key))
	path := filepath.Join(s.Root, ".cache", "og", hex.EncodeToString(sum[:12])+".png")
	body, err := os.ReadFile(path)
	if err != nil {
		body = draw()
		_ = os.MkdirAll(filepath.Dir(path), 0o755)
		_ = os.WriteFile(path, body, 0o644)
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write(body)
}

// certPNG: /cert/{id}.png, the certificate's share image.
func (s *Server) certPNG(w http.ResponseWriter, r *http.Request) {
	// /cert/{id} without .png is the certificate page in the learner's language.
	if !strings.HasSuffix(r.PathValue("file"), ".png") {
		r.SetPathValue("id", r.PathValue("file"))
		s.lang(prefLang(r), s.certPage)(w, r)
		return
	}
	r.SetPathValue("kind", "cert")
	r.SetPathValue("file", r.PathValue("file"))
	s.ogImage(w, r)
}
