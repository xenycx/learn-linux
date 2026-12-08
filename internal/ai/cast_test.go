package ai

import (
	"fmt"
	"strings"
	"testing"

	"github.com/xenycx/learn-linux/internal/learn"
)

func castRaw(members int, extra string) string {
	var ms []string
	for i := 0; i < members; i++ {
		fam := "basics"
		if i%2 == 1 {
			fam = "history"
		}
		ms = append(ms, fmt.Sprintf(`{"name":"cmd%d","family":"%s","year":2005,"en":"Line %d `+emDash+` short.","ka":"ხაზი %d."}`, i, fam, i, i))
	}
	if extra != "" {
		ms = append(ms, extra)
	}
	return `{"families":[{"key":"basics","title":{"en":"Basics","ka":"საფუძვლები"}},{"key":"history","title":{"en":"History"}},{"key":"Bad Key","title":{"en":"x"}},{"key":"empty","title":{"en":"Empty"}}],
	"members":[` + strings.Join(ms, ",") + `]}`
}

func TestParseCast(t *testing.T) {
	long := strings.Repeat("a", CastMaxLine+1)
	bad := []string{
		`{"name":"Has Space","family":"basics","en":"x","ka":"y"}`,
		`{"name":"cmd0","family":"basics","en":"twice","ka":"y"}`,
		`{"name":"ok","family":"nope","en":"x","ka":"y"}`,
		`{"name":"long","family":"basics","en":"` + long + `","ka":"y"}`,
		`{"name":"noka","family":"basics","en":"x","ka":""}`,
		`{"name":"Commit","family":"basics","year":1800,"en":"x","ka":"y"}`,
	}
	fams, mems, notes, err := ParseCast([]byte(castRaw(10, strings.Join(bad, ","))))
	if err != nil {
		t.Fatal(err)
	}
	if len(fams) != 2 || fams[0].Key != "basics" || fams[1].Title["en"] != "History" {
		t.Fatalf("families: %+v", fams)
	}
	if len(mems) != 11 {
		t.Fatalf("members: %d, want 11 (notes %v)", len(mems), notes)
	}
	last := mems[len(mems)-1]
	if last.Name != "commit" || last.Year != 0 {
		t.Fatalf("lowercased name and unsure year: %+v", last)
	}
	if strings.Contains(mems[0].Line["en"], emDash) || mems[0].Line["en"] != "Line 0, short." {
		t.Fatalf("dash not removed: %q", mems[0].Line["en"])
	}
	if len(notes) != 6 {
		t.Fatalf("notes: %v", notes)
	}
	if _, _, _, err := ParseCast([]byte(castRaw(7, ""))); err == nil {
		t.Fatal("7 members should fail")
	}
	if _, _, _, err := ParseCast([]byte(`{"families":[{"key":"a"}],"members":[]}`)); err == nil {
		t.Fatal("one family should fail")
	}
	if _, _, _, err := ParseCast([]byte(`nope`)); err == nil {
		t.Fatal("bad JSON should fail")
	}
}

func TestCastPromptNoDash(t *testing.T) {
	noLongDash(t, "cast", CastSystem([]string{"ls (nav): Shows files. | ფაილებს გაჩვენებს."}))
	noLongDash(t, "castUser", CastUser(CastInput{Title: "Git", Scope: "s", Foundation: "f"}))
}

func TestIsLinuxSubject(t *testing.T) {
	for _, c := range []struct {
		sub  *learn.Subject
		want bool
	}{
		{nil, true},
		{&learn.Subject{ID: "linux", Pack: "linux"}, true},
		{&learn.Subject{ID: "linux2", Pack: "linux"}, true},
		{&learn.Subject{ID: "git", Pack: "git"}, false},
		{&learn.Subject{ID: "python", Pack: "generic"}, false},
	} {
		if got := IsLinuxSubject(c.sub); got != c.want {
			t.Errorf("%+v: got %v", c.sub, got)
		}
	}
}
