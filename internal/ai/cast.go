package ai

// Subject casts: the AI drafts a small cast of characters for a subject
// other than Linux (job draft_cast). Members are the subject's real
// commands, keywords or functions, each with a family and one line in both
// languages. The cast goes live at once; admin edits are the fallback.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/xenycx/learn-linux/internal/crew"
	"github.com/xenycx/learn-linux/internal/learn"
)

// Limits of a drafted cast.
const (
	CastMinFamilies = 2
	CastMaxFamilies = 8
	CastMinMembers  = 8
	CastMaxMembers  = 48
	CastMaxLine     = 90 // characters per line, each language
	castMaxTitle    = 40
)

// CastNameRe is the shape of a member name; CastFamilyRe of a family key.
var (
	CastNameRe   = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,23}$`)
	CastFamilyRe = regexp.MustCompile(`^[a-z][a-z0-9-]{0,15}$`)
)

// castExamples are Linux crew members shown to the AI as the voice to match.
var castExamples = []string{"pwd", "ls", "rm", "grep", "sudo", "man"}

// IsLinuxSubject: the subject has the built-in Linux crew and never gets a drafted cast.
func IsLinuxSubject(sub *learn.Subject) bool {
	return sub == nil || sub.ID == crew.Linux || sub.Pack == "linux"
}

type castJSON struct {
	Families []struct {
		Key   string            `json:"key"`
		Title map[string]string `json:"title"`
	} `json:"families"`
	Members []struct {
		Name   string `json:"name"`
		Family string `json:"family"`
		Year   int    `json:"year"`
		En     string `json:"en"`
		Ka     string `json:"ka"`
	} `json:"members"`
}

// castLine tidies one line: no long dashes, one line, trimmed. "" when too long.
func castLine(s string) string {
	s = strings.Join(strings.Fields(undash(s)), " ")
	if utf8.RuneCountInString(s) > CastMaxLine {
		return ""
	}
	return s
}

// ParseCast reads and checks the AI's cast. Bad families and members are
// dropped (with a note each); it fails only when too little is left.
// Families with no members left are dropped too.
func ParseCast(raw []byte) ([]crew.Family, []crew.Member, []string, error) {
	var in castJSON
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, nil, nil, fmt.Errorf("not valid JSON: %v", err)
	}
	var notes []string
	var fams []crew.Family
	seenFam := map[string]bool{}
	for _, f := range in.Families {
		key := strings.ToLower(strings.TrimSpace(f.Key))
		switch {
		case !CastFamilyRe.MatchString(key):
			notes = append(notes, fmt.Sprintf("family %q: bad key", f.Key))
			continue
		case seenFam[key]:
			notes = append(notes, fmt.Sprintf("family %q: twice", key))
			continue
		case len(fams) >= CastMaxFamilies:
			notes = append(notes, fmt.Sprintf("family %q: more than %d families", key, CastMaxFamilies))
			continue
		}
		seenFam[key] = true
		title := map[string]string{}
		for _, l := range []string{"en", "ka"} {
			t := strings.Join(strings.Fields(undash(f.Title[l])), " ")
			if t != "" && utf8.RuneCountInString(t) <= castMaxTitle {
				title[l] = t
			}
		}
		if title["en"] == "" {
			title["en"] = key
		}
		fams = append(fams, crew.Family{Key: key, Title: title})
	}
	if len(fams) < CastMinFamilies {
		return nil, nil, notes, fmt.Errorf("%d valid families, need %d to %d", len(fams), CastMinFamilies, CastMaxFamilies)
	}
	var mems []crew.Member
	seen := map[string]bool{}
	used := map[string]bool{}
	thisYear := time.Now().Year()
	for _, m := range in.Members {
		name := strings.ToLower(strings.TrimSpace(m.Name))
		fam := strings.ToLower(strings.TrimSpace(m.Family))
		en, ka := castLine(m.En), castLine(m.Ka)
		bad := ""
		switch {
		case !CastNameRe.MatchString(name):
			bad = "bad name"
		case seen[name]:
			bad = "twice"
		case !seenFam[fam]:
			bad = fmt.Sprintf("unknown family %q", m.Family)
		case en == "" || ka == "":
			bad = fmt.Sprintf("a line is missing or longer than %d characters", CastMaxLine)
		case len(mems) >= CastMaxMembers:
			bad = fmt.Sprintf("more than %d members", CastMaxMembers)
		}
		if bad != "" {
			notes = append(notes, fmt.Sprintf("member %q: %s", m.Name, bad))
			continue
		}
		seen[name], used[fam] = true, true
		year := m.Year
		if year < 1950 || year > thisYear {
			year = 0
		}
		mems = append(mems, crew.Member{Name: name, Family: fam, Year: year, Line: map[string]string{"en": en, "ka": ka}})
	}
	if len(mems) < CastMinMembers {
		return nil, nil, notes, fmt.Errorf("%d valid members, need %d to %d", len(mems), CastMinMembers, CastMaxMembers)
	}
	kept := fams[:0]
	for _, f := range fams {
		if used[f.Key] {
			kept = append(kept, f)
		}
	}
	return kept, mems, notes, nil
}

// subjectConcepts are the concept ids a subject's courses use (catalog and
// plans), without the shared shell commands.
func (d Deps) subjectConcepts(ctx context.Context, subjectID string) ([]string, error) {
	rows, err := d.DB.Query(ctx, `select id from (
			select id from concepts where subject_id = $1
			union
			select c->>'id' from course_days cd join courses co on co.id = cd.course_id,
				jsonb_array_elements(case when jsonb_typeof(cd.plan->'concepts_introduced') = 'array' then cd.plan->'concepts_introduced' else '[]'::jsonb end) c
			where co.subject_id = $1
		) x where id is not null and id not like 'cmd.%' order by id limit 300`, subjectID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// DraftCast asks the AI for a subject's cast and replaces the stored one.
func (d Deps) DraftCast(ctx context.Context, r Run, subjectID string) (map[string]any, error) {
	sub := d.subjectByID(ctx, subjectID)
	if sub == nil {
		return nil, fmt.Errorf("subject %q not found", subjectID)
	}
	if IsLinuxSubject(sub) {
		return nil, errors.New("Linux has the built-in crew, it gets no drafted cast")
	}
	r.Progress("cast", 0, 1, "Drafting the cast")
	pack := PackFor(sub)
	title := strings.TrimSpace(undash(sub.Title.Pick("en")))
	if title == "" {
		title = sub.ID
	}
	concepts, err := d.subjectConcepts(ctx, sub.ID)
	if err != nil {
		return nil, err
	}
	examples := make([]string, 0, len(castExamples))
	for _, n := range castExamples {
		m := crew.Get(n)
		examples = append(examples, fmt.Sprintf("%s (%s): %s | %s", m.Name, m.Family, m.Line["en"], m.Line["ka"]))
	}
	r.Log("Drafting the cast of %q (%d concept ids)", title, len(concepts))
	msgs := []Msg{
		{"system", CastSystem(examples)},
		{"user", CastUser(CastInput{Title: title, Scope: pack.Scope, Foundation: pack.Foundation, Concepts: concepts})},
	}
	var fams []crew.Family
	var mems []crew.Member
	var notes []string
	for fixes := 0; ; fixes++ {
		raw, err := d.AI.ChatJSON(ctx, msgs, Opts{Label: "cast", JobID: r.JobID})
		if err != nil {
			return nil, err
		}
		fams, mems, notes, err = ParseCast(raw)
		if err == nil {
			break
		}
		if fixes >= 1 {
			return nil, fmt.Errorf("no usable cast: %v", err)
		}
		r.Log("  not usable (%v), asking for a fix", err)
		msgs = append(msgs, Msg{"assistant", string(raw)}, Msg{"user", "Your cast does not follow the rules: " + err.Error() +
			". Problems: " + orText(notes, "; ", "none") + ". Return the complete corrected JSON."})
	}
	if len(notes) > 0 {
		r.Log("  dropped: %s", cut(strings.Join(notes, "; "), 800))
	}
	if err := (&learn.Store{DB: d.DB}).ReplaceCast(ctx, sub.ID, fams, mems); err != nil {
		return nil, err
	}
	r.Log("Cast ready ✓ %d members in %d families", len(mems), len(fams))
	return map[string]any{"members": len(mems), "families": len(fams)}, nil
}

// Undash removes em and en dashes from one line of prose (admin edits).
func Undash(s string) string { return undash(s) }
