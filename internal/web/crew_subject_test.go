package web

import (
	"strings"
	"testing"

	"github.com/xenycx/learn-linux/internal/crew"
)

func loadGitCast() {
	crew.Load(map[string][]crew.Family{"git": {{Key: "save", Title: map[string]string{"en": "Saving"}, Colour: "#3dd6c6"}}},
		map[string][]crew.Member{"git": {{Name: "commit", Family: "save"}, {Name: "add", Family: "save"}}})
}

func TestChipsLinuxUnchanged(t *testing.T) {
	loadGitCast()
	src := "Run `ls -l` then `git commit -m x` and `nope`."
	if a, b := markdown(src), markdownIn(src, "linux"); a != b {
		t.Fatalf("linux differs:\n%s\n%s", a, b)
	}
	if a, b := markdown(src), markdownIn(src, ""); a != b {
		t.Fatalf("empty subject differs")
	}
}

func TestChipsSubject(t *testing.T) {
	loadGitCast()
	out := string(markdownIn("Run `git commit -m x` and `ls -l`.", "git"))
	if strings.Count(out, `class="chip"`) != 1 || !strings.Contains(out, `data-type="git commit -m x"`) {
		t.Fatalf("want one git chip, got %s", out)
	}
	if st := string(markdownStaticIn("`git add .`", "git")); !strings.Contains(st, `<span class="chip"`) {
		t.Fatalf("static chip: %s", st)
	}
}

func TestCrewCount(t *testing.T) {
	loadGitCast()
	linux := len(crew.All())
	if h, a := crewCount(map[string]bool{"ls": true}); h != 1 || a != linux {
		t.Fatalf("linux only: %d/%d", h, a)
	}
	if h, a := crewCount(map[string]bool{"ls": true, "git:commit": true}); h != 2 || a != linux+2 {
		t.Fatalf("with git: %d/%d", h, a)
	}
	if ci := crewClient([]string{"git:commit"}, "en"); ci[0].Label != "commit" || ci[0].Name != "git:commit" {
		t.Fatalf("crewClient: %+v", ci)
	}
}

func TestTemplatesParse(t *testing.T) {
	s := &Server{Root: "../.."}
	if err := s.loadTemplates(); err != nil {
		t.Fatal(err)
	}
}
