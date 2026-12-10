package web

// Home page extras: the hero terminal, live numbers and fresh lessons.

import (
	"context"
	"strconv"
	"sync"
	"time"

	"github.com/xenycx/learn-linux/internal/crew"
	"github.com/xenycx/learn-linux/internal/i18n"
	"github.com/xenycx/learn-linux/internal/learn"
	"github.com/xenycx/learn-linux/internal/social"
)

// demoFace is one face under the hero terminal.
type demoFace struct {
	Key, Name, Color, Bio, Cmd, Out string
}

// homeStats are the numbers in the live strip.
type homeStats struct {
	Courses, Days, Exercises, Learners, Crew int
}

// freshDay is one newly published day.
type freshDay struct {
	Course, Title, Href, Ago string
	Day                      int
}

type freshRow struct {
	slug   string
	course learn.I18n
	title  learn.I18n
	day    int
	at     time.Time
}

type homeCached struct {
	stats homeStats
	fresh []freshRow
	at    time.Time
}

// homeCache keeps the numbers and fresh days for 5 minutes, per scope
// ("" is every live subject, else one subject id).
var homeCache struct {
	mu sync.Mutex
	m  map[string]homeCached
}

const homeCacheFor = 5 * time.Minute

// homeNumbers reads the strip and the fresh days for a scope, cached.
// Errors count as empty: the page still works without them.
func (s *Server) homeNumbers(ctx context.Context, scope string) homeCached {
	homeCache.mu.Lock()
	defer homeCache.mu.Unlock()
	if c, ok := homeCache.m[scope]; ok && time.Since(c.at) < homeCacheFor {
		return c
	}
	c := homeCached{at: time.Now()}
	// Courses, published days and the exercises in them (en, else ka),
	// the challenge counts as one too.
	_ = s.DB.QueryRow(ctx, `
		with wb as (
			select c.id as course_id, d.id as day_id, coalesce(d.workbook->'en', d.workbook->'ka') as w
			from courses c
			left join subjects su on su.id = c.subject_id
			left join course_days d on d.course_id = c.id and d.status = 'published'
			where c.published and (($1 = '' and coalesce(su.status, 'live') = 'live') or c.subject_id = $1)
		)
		select count(distinct course_id)::int, count(day_id)::int,
			coalesce(sum(
				jsonb_array_length(jsonb_path_query_array(coalesce(w, '{}'::jsonb), '$.sections[*] ? (@.type == "exercise")'))
				+ case when jsonb_typeof(w->'challenge') = 'object' then 1 else 0 end
			), 0)::int
		from wb`, scope).Scan(&c.stats.Courses, &c.stats.Days, &c.stats.Exercises)
	_ = s.DB.QueryRow(ctx, `select count(*)::int from users`).Scan(&c.stats.Learners)

	rows, err := s.DB.Query(ctx, `
		select c.slug, c.title, d.day, d.updated_at,
			coalesce(d.workbook->'ka'->>'title', ''), coalesce(d.workbook->'en'->>'title', ''), coalesce(d.plan->>'title', '')
		from course_days d
		join courses c on c.id = d.course_id
		left join subjects su on su.id = c.subject_id
		where d.status = 'published' and c.published
			and (($1 = '' and coalesce(su.status, 'live') = 'live') or c.subject_id = $1)
		order by d.updated_at desc, d.id desc
		limit 6`, scope)
	if err == nil {
		for rows.Next() {
			var f freshRow
			var ka, en, plan string
			if rows.Scan(&f.slug, &f.course, &f.day, &f.at, &ka, &en, &plan) != nil {
				continue
			}
			if en == "" {
				en = plan
			}
			f.title = learn.I18n{"ka": ka, "en": en}
			c.fresh = append(c.fresh, f)
		}
		rows.Close()
	}
	if homeCache.m == nil {
		homeCache.m = map[string]homeCached{}
	}
	homeCache.m[scope] = c
	return c
}

// crewCount is how many crew members the scope has on stage.
func (s *Server) crewCount(ctx context.Context, sub *learn.Subject) int {
	if sub != nil {
		if sub.ID == learn.DefaultSubject || sub.Pack == "linux" {
			return len(crew.All())
		}
		return len(crew.Cast(sub.ID))
	}
	n, linux := 0, false
	for _, l := range s.liveSubjects(ctx) {
		if l.ID == learn.DefaultSubject || l.Pack == "linux" {
			linux = true
			continue
		}
		n += len(crew.Cast(l.ID))
	}
	if linux || n == 0 {
		n += len(crew.All())
	}
	return n
}

// demoFaces: Linux crew members with a demo, in shelf order, at most 16.
// A subject cast shows its faces with their names only.
func demoFaces(roster []crew.Member, linux bool, lang, user string) []demoFace {
	now := time.Now().In(social.Loc("Asia/Tbilisi"))
	var out []demoFace
	for _, m := range roster {
		f := demoFace{Key: m.Key(), Name: m.Name, Color: m.Color(), Bio: m.Bio(lang), Cmd: m.Name}
		if linux {
			cmd, o, ok := crew.Demo(m.Name, user, now)
			if !ok {
				continue
			}
			f.Cmd, f.Out = cmd, o
		}
		out = append(out, f)
		if len(out) == 16 {
			break
		}
	}
	// ls opens the show: the first command most people know.
	for i, f := range out {
		if f.Name == "ls" && i > 0 {
			out[0], out[i] = out[i], out[0]
			break
		}
	}
	return out
}

// freshFor picks the page language for the cached fresh days.
func freshFor(rows []freshRow, lang string) []freshDay {
	out := make([]freshDay, 0, len(rows))
	for _, f := range rows {
		out = append(out, freshDay{
			Course: f.course.Pick(lang),
			Title:  f.title.Pick(lang),
			Href:   "/c/" + f.slug + "/day/" + strconv.Itoa(f.day),
			Ago:    agoText(lang, time.Since(f.at)),
			Day:    f.day,
		})
	}
	return out
}

// agoText says how long ago in simple words.
func agoText(lang string, d time.Duration) string {
	switch {
	case d < 2*time.Minute:
		return i18n.T(lang, "home.agoNow")
	case d < time.Hour:
		return i18n.T(lang, "home.agoMin", int(d.Minutes()))
	case d < 24*time.Hour:
		return i18n.T(lang, "home.agoHours", int(d.Hours()))
	case d < 48*time.Hour:
		return i18n.T(lang, "home.agoYesterday")
	case d < 60*24*time.Hour:
		return i18n.T(lang, "home.agoDays", int(d.Hours()/24))
	}
	return i18n.T(lang, "home.agoMonths", int(d.Hours()/24/30))
}
