package crew

import (
	"slices"
	"testing"
)

func loadGit() {
	Load(map[string][]Family{"git": {{Key: "save", Colour: "#3dd6c6"}, {Key: "look", Colour: "#ff6fae"}}},
		map[string][]Member{"git": {
			{Name: "commit", Family: "save", Line: map[string]string{"en": "Saves a snapshot."}},
			{Name: "add", Family: "save"},
			{Name: "log", Family: "look"},
			{Name: "stash", Family: "save", Hidden: true},
		}})
}

func TestCastKeysAndLookup(t *testing.T) {
	loadGit()
	if !Known("git:commit") || Known("git:stash") || Known("git:nope") {
		t.Fatal("Known is wrong for subject keys")
	}
	if !Known("ls") || Known("commit") {
		t.Fatal("Linux keys must stay bare and separate")
	}
	m := Get("git:commit")
	if m.Name != "commit" || m.Key() != "git:commit" || m.Color() != "#3dd6c6" || m.Bio("ka") != "Saves a snapshot." {
		t.Fatalf("bad member %+v", m)
	}
	if Get("ls").Key() != "ls" {
		t.Fatal("Linux key changed")
	}
	if n := len(Cast("git")); n != 3 {
		t.Fatalf("cast has %d on stage, want 3", n)
	}
	if HasCast("python") || !HasCast("git") || !HasCast("linux") {
		t.Fatal("HasCast")
	}
}

func TestFromCodeAndConcepts(t *testing.T) {
	loadGit()
	got := FromCode("git", `git add notes.txt && git commit -m "x" && git stash && git log`)
	if want := []string{"git:add", "git:commit", "git:log"}; !slices.Equal(got, want) {
		t.Fatalf("FromCode = %v, want %v", got, want)
	}
	if got := FromCode("linux", "ls -l | grep x"); !slices.Equal(got, []string{"ls", "grep"}) {
		t.Fatalf("Linux FromCode = %v", got)
	}
	got = FromConceptsIn("git", []string{"git.commit", "git.log.flag.oneline", "git.concept.add", "cmd.ls", "git.concept.head"})
	if want := []string{"git:commit", "git:log", "git:add"}; !slices.Equal(got, want) {
		t.Fatalf("FromConceptsIn = %v, want %v", got, want)
	}
	if s := ShelfOf("git"); len(s) != 3 || s[0].Family == s[1].Family {
		t.Fatalf("shelf should mix families: %v", s)
	}
}

func TestChipOf(t *testing.T) {
	loadGit()
	for code, want := range map[string]string{
		"git add notes.txt":            "git:add",
		`git commit -m "Add a page"`:   "git:commit",
		"Add login notes":              "",
		"Update prices and add a page": "",
		"git stash":                    "",
	} {
		if got, _ := ChipOf("git", code); got != want {
			t.Errorf("ChipOf(%q) = %q, want %q", code, got, want)
		}
	}
}
