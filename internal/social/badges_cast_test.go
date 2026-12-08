package social

import (
	"testing"

	"github.com/xenycx/learn-linux/internal/crew"
)

func TestBadgeCrewSubject(t *testing.T) {
	crew.Load(map[string][]crew.Family{"git": {{Key: "save", Colour: "#ff6fae"}}},
		map[string][]crew.Member{"git": {{Name: "commit", Family: "save"}}})
	plan := []byte(`{"concepts_introduced":[{"id":"git.commit"}]}`)
	if k := badgeCrew("git", "", plan); k != "git:commit" {
		t.Fatalf("from concepts: %q", k)
	}
	if k := badgeCrew("git", "commit", nil); k != "git:commit" {
		t.Fatalf("from pick: %q", k)
	}
	if k := badgeCrew("linux", "", []byte(`{"concepts_introduced":[{"id":"cmd.ls.flag.l"}]}`)); k != "ls" {
		t.Fatalf("linux: %q", k)
	}
	b := Badge{Family: "cast", Face: "git:commit"}
	if b.Color() != "#ff6fae" {
		t.Fatalf("colour %q", b.Color())
	}
	st := &Stats{Met: map[string]bool{"ls": true, "git:commit": true}}
	if st.linuxMet() != 1 {
		t.Fatal("linuxMet counts subject keys")
	}
}
