package web

// Admin subject casts: /admin/subjects/{id}/cast. The AI drafts a cast
// (job draft_cast) and it goes live at once; this page is the fallback to
// edit, hide, delete or add members, rename families, or redraft.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/xenycx/learn-linux/internal/ai"
	"github.com/xenycx/learn-linux/internal/crew"
	"github.com/xenycx/learn-linux/internal/jobs"
	"github.com/xenycx/learn-linux/internal/learn"
)

func (s *Server) castRoutes() {
	m := s.mux
	m.HandleFunc("GET /admin/subjects/{id}/cast", s.admin(s.adminCast))
	m.HandleFunc("POST /admin/subjects/{id}/cast/{do}", s.admin(s.adminCastAction))
}

// adminCastGroup is one family with its members, for the page.
type adminCastGroup struct {
	crew.Family
	Members []crew.Member
}

// adminCastJob is the newest draft_cast job of a subject.
type adminCastJob struct {
	ID     int
	Status string
	Error  string
}

// Busy: the job is waiting or running.
func (j adminCastJob) Busy() bool { return j.Status == "queued" || j.Status == "running" }

func (s *Server) lastCastJob(ctx context.Context, subjectID string) (*adminCastJob, error) {
	var j adminCastJob
	err := s.DB.QueryRow(ctx, `select id, status, coalesce(error, '') from jobs where type = $1 and payload->>'subjectId' = $2 order by id desc limit 1`,
		jobs.DraftCast, subjectID).Scan(&j.ID, &j.Status, &j.Error)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &j, nil
}

func (s *Server) adminCast(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	sub, err := s.Learn.SubjectByID(ctx, r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if sub == nil {
		http.NotFound(w, r)
		return
	}
	data := map[string]any{
		"Sub": sub, "Colour": adminSubjectRow{Subject: *sub}.Colour(), "Linux": ai.IsLinuxSubject(sub),
		"Flash": r.URL.Query().Get("ok"), "Error": r.URL.Query().Get("err"),
	}
	if !ai.IsLinuxSubject(sub) {
		fams := crew.FamiliesOf(sub.ID)
		mems := crew.CastAll(sub.ID)
		groups := make([]adminCastGroup, len(fams))
		at := map[string]int{}
		for i, f := range fams {
			groups[i] = adminCastGroup{Family: f}
			at[f.Key] = i
		}
		var lost []crew.Member
		hidden := 0
		for _, m := range mems {
			if m.Hidden {
				hidden++
			}
			if i, ok := at[m.Family]; ok {
				groups[i].Members = append(groups[i].Members, m)
			} else {
				lost = append(lost, m)
			}
		}
		if len(lost) > 0 {
			groups = append(groups, adminCastGroup{Family: crew.Family{Key: "", Title: map[string]string{"en": "No family"}, Colour: "#9a9aa6"}, Members: lost})
		}
		job, err := s.lastCastJob(ctx, sub.ID)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		data["Families"], data["Groups"], data["Count"], data["Hidden"], data["Job"] = fams, groups, len(mems), hidden, job
		data["Busy"] = job != nil && job.Busy()
	}
	s.render(w, r, 200, "admin/cast", Page{Lang: "en", Title: sub.Title.Pick("en") + " cast · admin", Path: "/admin/subjects", Class: "admin", Data: data})
}

// adminCastLine reads one line of a member form: one line, no long dashes, at most ai.CastMaxLine characters.
func adminCastLine(v string) (string, bool) {
	v = strings.Join(strings.Fields(ai.Undash(v)), " ")
	return v, utf8.RuneCountInString(v) <= ai.CastMaxLine
}

// adminCastYear reads a year: empty or 0 means unsure.
func adminCastYear(v string) (int, bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0, true
	}
	n, err := strconv.Atoi(v)
	if err != nil || (n != 0 && (n < 1950 || n > time.Now().Year())) {
		return 0, false
	}
	return n, true
}

func (s *Server) adminCastAction(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	sub, err := s.Learn.SubjectByID(ctx, r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if sub == nil {
		http.NotFound(w, r)
		return
	}
	here := "/admin/subjects/" + sub.ID + "/cast"
	if ai.IsLinuxSubject(sub) {
		back(w, r, here+"?err="+urlQuery("The Linux crew is built in and cannot be edited here."), "")
		return
	}
	if err := r.ParseForm(); err != nil {
		formErr(w, "bad form")
		return
	}
	f := r.PostForm
	get := func(k string) string { return strings.TrimSpace(f.Get(k)) }
	bad := func(msg string) { back(w, r, here+"?err="+urlQuery(msg), "") }
	familyOK := func(key string) bool {
		for _, x := range crew.FamiliesOf(sub.ID) {
			if x.Key == key {
				return true
			}
		}
		return false
	}
	// done reloads the casts after a write and goes back with a message.
	done := func(tag adminCastTag, err error, msg string) {
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if tag != nil && tag.RowsAffected() == 0 {
			bad("Not found. Someone may have changed the cast.")
			return
		}
		if err := s.Learn.LoadCasts(ctx); err != nil {
			s.fail(w, r, err)
			return
		}
		back(w, r, here, msg)
	}
	name := strings.ToLower(get("name"))

	switch r.PathValue("do") {
	case "draft":
		job, err := s.lastCastJob(ctx, sub.ID)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if job != nil && job.Busy() {
			bad("A draft is already on its way.")
			return
		}
		msg := "Drafting the cast. It goes live when it is ready."
		if len(crew.CastAll(sub.ID)) > 0 {
			msg = "Redrafting the cast. The new one replaces this one when it is ready."
		}
		s.enqueueBack(w, r, jobs.DraftCast, map[string]any{"subjectId": sub.ID}, here, msg)

	case "add", "member":
		fam := get("family")
		year, okYear := adminCastYear(get("year"))
		en, okEn := adminCastLine(f.Get("en"))
		ka, okKa := adminCastLine(f.Get("ka"))
		switch {
		case !ai.CastNameRe.MatchString(name):
			bad("Name: 1 to 24 characters, a to z, 0 to 9, _ and -, starting with a letter.")
			return
		case !familyOK(fam):
			bad("Family: pick one from the list.")
			return
		case !okYear:
			bad("Year: 0 if unsure, else 1950 to this year.")
			return
		case en == "":
			bad("English line: required.")
			return
		case !okEn || !okKa:
			bad("Lines: up to 90 characters each.")
			return
		}
		line := map[string]string{"en": en}
		if ka != "" {
			line["ka"] = ka
		}
		lj, _ := json.Marshal(line)
		if r.PathValue("do") == "member" {
			tag, err := s.DB.Exec(ctx, `update cast_members set family = $3, year = $4, line = $5 where subject_id = $1 and name = $2`, sub.ID, name, fam, year, lj)
			done(tag, err, "Saved "+name)
			return
		}
		tag, err := s.DB.Exec(ctx, `insert into cast_members (subject_id, name, family, line, year, position)
			values ($1, $2, $3, $4, $5, (select coalesce(max(position), -1) + 1 from cast_members where subject_id = $1))
			on conflict do nothing`, sub.ID, name, fam, lj, year)
		if err == nil && tag.RowsAffected() == 0 {
			bad("A member named " + name + " is already in the cast.")
			return
		}
		done(tag, err, "Added "+name)

	case "hide":
		var hidden bool
		err := s.DB.QueryRow(ctx, `update cast_members set hidden = not hidden where subject_id = $1 and name = $2 returning hidden`, sub.ID, name).Scan(&hidden)
		if errors.Is(err, pgx.ErrNoRows) {
			bad("Not found. Someone may have changed the cast.")
			return
		}
		msg := "Showing " + name + " again"
		if hidden {
			msg = "Hid " + name
		}
		done(nil, err, msg)

	case "delete":
		tag, err := s.DB.Exec(ctx, `delete from cast_members where subject_id = $1 and name = $2`, sub.ID, name)
		done(tag, err, "Deleted "+name)

	case "family":
		key := get("key")
		en, ka := strings.Join(strings.Fields(ai.Undash(f.Get("title_en"))), " "), strings.Join(strings.Fields(ai.Undash(f.Get("title_ka"))), " ")
		switch {
		case !familyOK(key):
			bad("Family not found.")
			return
		case en == "" || utf8.RuneCountInString(en) > 40 || utf8.RuneCountInString(ka) > 40:
			bad("Family title: English required, up to 40 characters each.")
			return
		}
		title := learn.I18n{"en": en}
		if ka != "" {
			title["ka"] = ka
		}
		tj, _ := json.Marshal(title)
		tag, err := s.DB.Exec(ctx, `update cast_families set title = $3 where subject_id = $1 and key = $2`, sub.ID, key, tj)
		done(tag, err, "Saved the "+key+" family")

	default:
		http.NotFound(w, r)
	}
}

// adminCastTag is the part of a command tag the cast actions read.
type adminCastTag interface{ RowsAffected() int64 }
