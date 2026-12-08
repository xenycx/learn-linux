package crew

// Subject casts: every subject other than Linux has its own small cast,
// drafted by the AI and stored in cast_families and cast_members. The
// server loads them into memory with Load; keys are "subject:name".

import (
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
)

// Linux is the subject whose crew is the built-in catalog.
const Linux = "linux"

// Family is one family of a subject cast.
type Family struct {
	Key    string
	Title  map[string]string
	Colour string
}

// Label is the family title in lang (English, then the key, when missing).
func (f Family) Label(lang string) string {
	if s := f.Title[lang]; s != "" {
		return s
	}
	if s := f.Title["en"]; s != "" {
		return s
	}
	return f.Key
}

// Palette is the colours a new cast's families get, in order. They match
// the Linux family colours, so every cast sits well on the same pages.
var Palette = []string{"#3dd6c6", "#ff6fae", "#ffb547", "#a98bff", "#ff8a4c", "#5aa8ff", "#c6f36b", "#f25f5c"}

type castSet struct {
	byKey    map[string]Member
	families map[string][]Family // subject -> families in order
	members  map[string][]Member // subject -> members in order (hidden too)
}

var loaded atomic.Pointer[castSet]

var version atomic.Int64

// Version changes on every Load, so caches built from casts can tell.
func Version() int64 { return version.Load() }

func casts() *castSet {
	if c := loaded.Load(); c != nil {
		return c
	}
	return &castSet{}
}

// Load replaces every subject cast. families and members are keyed by
// subject id and already in order.
func Load(families map[string][]Family, members map[string][]Member) {
	c := &castSet{byKey: map[string]Member{}, families: families, members: map[string][]Member{}}
	for sub, ms := range members {
		col := map[string]string{}
		for _, f := range families[sub] {
			col[f.Key] = f.Colour
		}
		for _, m := range ms {
			m.Subject = sub
			if m.Colour == "" {
				m.Colour = col[m.Family]
			}
			c.members[sub] = append(c.members[sub], m)
			c.byKey[m.Key()] = m
		}
	}
	loaded.Store(c)
	version.Add(1)
}

// HasCast says whether the subject has any member on stage. Linux always does.
func HasCast(subject string) bool {
	if subject == "" || subject == Linux {
		return true
	}
	return len(Cast(subject)) > 0
}

// Cast is the subject's members on stage, in order. For Linux it is All().
func Cast(subject string) []Member {
	if subject == "" || subject == Linux {
		return All()
	}
	var out []Member
	for _, m := range casts().members[subject] {
		if !m.Hidden {
			out = append(out, m)
		}
	}
	return out
}

// CastAll is every member of a subject cast, hidden ones too (admin).
func CastAll(subject string) []Member { return slices.Clone(casts().members[subject]) }

// FamiliesOf is the subject's families in order. For Linux it is the
// built-in families with their keys as titles.
func FamiliesOf(subject string) []Family {
	if subject == "" || subject == Linux {
		out := make([]Family, 0, len(FamilyOrder))
		for _, k := range FamilyOrder {
			out = append(out, Family{Key: k, Colour: Families[k]})
		}
		return out
	}
	return slices.Clone(casts().families[subject])
}

// ShelfOf mixes the families, so a row of faces shows every colour.
func ShelfOf(subject string) []Member {
	if subject == "" || subject == Linux {
		return Shelf()
	}
	ms := Cast(subject)
	by := map[string][]Member{}
	var order []string
	for _, m := range ms {
		if _, ok := by[m.Family]; !ok {
			order = append(order, m.Family)
		}
		by[m.Family] = append(by[m.Family], m)
	}
	var out []Member
	for i := 0; len(out) < len(ms); i++ {
		for _, f := range order {
			if i < len(by[f]) {
				out = append(out, by[f][i])
			}
		}
	}
	return out
}

var tokenRe = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_-]*`)

// FromCode is the members a piece of code uses, as keys, in the order they
// first appear. Linux reads it as a shell line. Other subjects look for
// their members' names as words in the code ("git commit -m" finds commit,
// "<div class=x>" finds div, "print(x)" finds print).
func FromCode(subject, code string) []string {
	if subject == "" || subject == Linux {
		return FromCommand(code)
	}
	cs := casts()
	var out []string
	for _, w := range tokenRe.FindAllString(code, -1) {
		k := subject + ":" + w // case matters: "Add notes" is prose, "add" is git
		if m, ok := cs.byKey[k]; ok && !m.Hidden && !slices.Contains(out, k) {
			out = append(out, k)
		}
	}
	return out
}

// ChipOf is the member an inline code span is about, for a subject cast:
// one of its first two words ("git add notes.txt", "print(x)", "<div>").
// Later words are often prose, like a commit message.
func ChipOf(subject, code string) (string, bool) {
	if subject == "" || subject == Linux {
		f := strings.Fields(code)
		if len(f) > 0 && Known(f[0]) {
			return f[0], true
		}
		return "", false
	}
	cs := casts()
	for _, w := range tokenRe.FindAllString(code, 2) {
		if m, ok := cs.byKey[subject+":"+w]; ok && !m.Hidden {
			return m.Key(), true
		}
	}
	return "", false
}

// FromConceptsIn picks members from concept ids. Linux uses "cmd.ls";
// other subjects use "<subject>.<name>" (git.commit, python.print) and
// "<subject>.concept.<name>" when an idea has a member of its own.
func FromConceptsIn(subject string, ids []string) []string {
	if subject == "" || subject == Linux {
		return FromConcepts(ids)
	}
	var out []string
	for _, id := range ids {
		parts := strings.Split(id, ".")
		if len(parts) < 2 {
			continue
		}
		name := parts[1]
		if name == "concept" && len(parts) > 2 {
			name = parts[2]
		}
		k := subject + ":" + name
		if Known(k) && !slices.Contains(out, k) {
			out = append(out, k)
		}
	}
	return out
}

// SubjectOf is the subject a key belongs to.
func SubjectOf(key string) string {
	if sub, _, ok := strings.Cut(key, ":"); ok {
		return sub
	}
	return Linux
}

// NameOf is the name learners see for a key.
func NameOf(key string) string {
	if _, n, ok := strings.Cut(key, ":"); ok {
		return n
	}
	return key
}
