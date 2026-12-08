package ai

import (
	"strings"
	"testing"

	"github.com/xenycx/learn-linux/internal/learn"
)

// allPrompts are the system prompts of a pack, by name.
func allPrompts(p Pack) map[string]string {
	f := []Failure{{ID: "ex-1", Phase: "check", Problem: "check failed"}}
	return map[string]string{
		"planner":         p.PlannerSystem(),
		"writerEn":        p.WriterSystem("en"),
		"writerKa":        p.WriterSystem("ka"),
		"repair":          p.RepairUser(f),
		"translate":       p.TranslateSystem("en", "ka", []GlossaryEntry{{"file", "ფაილი"}}),
		"suggest":         p.SuggestSystem(),
		"review":          p.ReviewSystem("en"),
		"placement":       p.PlacementSystem("ka"),
		"placementRepair": p.PlacementRepairUser(f),
	}
}

// noLongDash fails on an em or en dash outside the STYLE rule that names them.
func noLongDash(t *testing.T, name, s string) {
	t.Helper()
	rest := strings.ReplaceAll(s, STYLE, "")
	rest = strings.ReplaceAll(rest, "Never use em dashes ("+emDash+") or en dashes ("+enDash+")", "")
	if strings.ContainsAny(rest, emDash+enDash) {
		t.Errorf("%s: long dash in prompt", name)
	}
}

func TestLinuxPackIsToday(t *testing.T) {
	f := []Failure{{ID: "ex-1", Phase: "setup", Problem: "x"}}
	p := PackFor(nil)
	if p.ID != "linux" {
		t.Fatalf("nil subject: pack %q, want linux", p.ID)
	}
	p = PackFor(&learn.Subject{ID: "linux", Pack: "linux"})
	same := map[string][2]string{
		"planner":     {p.PlannerSystem(), PlannerSystem()},
		"writer":      {p.WriterSystem("ka"), WriterSystem("ka")},
		"suggest":     {p.SuggestSystem(), SuggestSystem()},
		"review":      {p.ReviewSystem("en"), ReviewSystem("en")},
		"placement":   {p.PlacementSystem("en"), PlacementSystem("en")},
		"repair":      {p.RepairUser(f), RepairUser(f)},
		"translate":   {p.TranslateSystem("en", "ka", nil), TranslateSystem("en", "ka", nil)},
		"suggestUser": {SuggestUserOthers("1. A", "none", "x", nil), SuggestUser("1. A", "none", "x")},
	}
	for k, v := range same {
		if v[0] != v[1] {
			t.Errorf("%s: linux pack differs from today's prompt", k)
		}
	}
	if !strings.Contains(p.PlannerSystem(), `"crew": command`) {
		t.Error("linux planner lost the crew field")
	}
}

func TestGenericPack(t *testing.T) {
	sub := &learn.Subject{ID: "net-tools", Pack: "generic", Practice: "vm", Title: learn.I18n{"en": "Networking " + emDash + " basics"},
		Scope: "ip, ss, ports, DNS, curl over loopback.", Foundation: `"first look at networks": ip addr, ping 127.0.0.1, ss`}
	p := PackFor(sub)
	if p.ID != "generic" {
		t.Fatalf("pack %q, want generic", p.ID)
	}
	for name, s := range allPrompts(p) {
		noLongDash(t, name, s)
		if name != "repair" && name != "placementRepair" && !strings.Contains(s, "Networking") {
			t.Errorf("%s: subject title missing", name)
		}
		if strings.Contains(s, "Linux school") || strings.Contains(s, "Linux instructor") {
			t.Errorf("%s: still says Linux school", name)
		}
	}
	if !strings.Contains(p.PlannerSystem(), `"nettools.concept.<idea>"`) {
		t.Error("generic concept namespace missing")
	}
	if strings.Contains(p.PlannerSystem(), `"crew"`) {
		t.Error("generic planner asks for a crew command")
	}
	sug := p.SuggestSystem()
	if !strings.Contains(sug, "ip, ss, ports") || !strings.Contains(sug, "first look at networks") {
		t.Error("generic suggest misses scope or foundation")
	}
	if !strings.Contains(p.WriterSystem("en"), CONTRACT) {
		t.Error("generic writer lost the vm contract")
	}
	// An empty row still gives a usable pack.
	e := PackFor(&learn.Subject{ID: "sql", Pack: "nope"})
	if e.Subject != "sql" || !strings.Contains(e.SuggestSystem(), `"first steps in sql"`) {
		t.Errorf("empty generic pack: %q", e.Subject)
	}
}

func TestGitPack(t *testing.T) {
	p := PackFor(&learn.Subject{ID: "git", Pack: "git", Practice: "vm"})
	if p.ID != "git" {
		t.Fatalf("pack %q, want git", p.ID)
	}
	for name, s := range allPrompts(p) {
		noLongDash(t, name, s)
	}
	w := p.WriterSystem("ka")
	for _, want := range []string{"GIT RULES", "git init -b main", "user.email", "Never use --global", "Never make ~ or ~/answers a repo", "chown -R user:user the exercise folder as the last step", "Never hard-code commit hashes", CONTRACT, STYLE} {
		if !strings.Contains(w, want) {
			t.Errorf("git writer misses %q", want)
		}
	}
	if !strings.Contains(p.PlacementSystem("en"), "GIT RULES") {
		t.Error("git placement misses the git rules")
	}
	pl := p.PlannerSystem()
	for _, want := range []string{"git.commit", "git.branch", "git.concept.<idea>"} {
		if !strings.Contains(pl, want) {
			t.Errorf("git planner misses %q", want)
		}
	}
	if !strings.Contains(p.SuggestSystem(), "your first Git repository") {
		t.Error("git foundation missing")
	}
	if strings.Contains(p.SuggestSystem(), "first steps in the Linux shell") {
		t.Error("git suggest still has the Linux foundation")
	}
}

func TestSuggestUserOthers(t *testing.T) {
	s := SuggestUserOthers("1. A", "none", "", []string{"Git", "Python"})
	if !strings.Contains(s, "OTHER SUBJECTS ON THIS SITE (do not propose courses that belong there): Git, Python") {
		t.Fatalf("others line missing:\n%s", s)
	}
	if strings.Contains(SuggestUserOthers("1. A", "none", "", nil), "OTHER SUBJECTS") {
		t.Fatal("no others should add no line")
	}
}
