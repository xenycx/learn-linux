package ai

import (
	"strings"
	"testing"
)

func TestParseSubjectDraft(t *testing.T) {
	accents := []string{"#ffb547", "#5aa8ff"}
	raw := []byte(`{"id": "Admin", "title": {"en": "Math \u2014 for coders", "ka": "მათემატიკა"}, "tagline": {"en": "Numbers you can use."},
		"accent": "#123456", "glyph": "ƒx", "pack": "git", "scope": "Algebra.", "foundation": "\"first numbers\": bc",
		"tools": [{"name": "bc", "use": "math"}, {"name": "gnuplot", "use": "graphs"}, {"name": "bc", "use": "twice"}],
		"missing": [{"need": "a graphing tool", "instead": "ASCII charts with awk"}], "note": "Practice with bc."}`)
	d, err := ParseSubjectDraft(raw, "math", accents)
	if err != nil {
		t.Fatal(err)
	}
	if d.ID != "math-for-coders" {
		t.Errorf("id %q: a reserved id must fall back to the title slug", d.ID)
	}
	if strings.ContainsAny(d.Title["en"], "\u2013\u2014") {
		t.Errorf("title keeps a dash: %q", d.Title["en"])
	}
	if d.Accent != accents[0] && d.Accent != accents[1] {
		t.Errorf("accent %q not from the list", d.Accent)
	}
	if d.Glyph != "ma" {
		t.Errorf("glyph %q: non-ASCII must fall back", d.Glyph)
	}
	if d.Pack != "generic" {
		t.Errorf("pack %q: git only for Git", d.Pack)
	}
	if len(d.Tools) != 1 || d.Tools[0].Name != "bc" {
		t.Errorf("tools %+v", d.Tools)
	}
	if len(d.Missing) != 2 {
		t.Errorf("missing %+v: gnuplot moves there", d.Missing)
	}
	if !strings.Contains(d.PracticeNote(), "Not in the lab: gnuplot") {
		t.Errorf("note %q", d.PracticeNote())
	}
	if _, err := ParseSubjectDraft([]byte("nope"), "x", accents); err == nil {
		t.Error("bad JSON must fail")
	}
}

func TestSubjectLabTools(t *testing.T) {
	names := map[string]bool{}
	for _, tl := range SubjectLabTools {
		names[tl.Name] = true
	}
	for _, n := range []string{"python3", "sqlite3", "git", "bc"} {
		if !names[n] {
			t.Errorf("%s should be in the lab tool list", n)
		}
	}
	if strings.ContainsAny(strings.Replace(SubjectDraftSystem([]string{"#fff"}), STYLE, "", 1), "\u2013\u2014") {
		t.Error("prompt has a long dash")
	}
}
