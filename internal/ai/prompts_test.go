package ai

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// testdata/prompts.json holds the prompts of the old prompts.ts for fixed
// inputs. The Go prompts must be the same, word for word.
func TestPromptsMatchTS(t *testing.T) {
	raw, err := os.ReadFile("testdata/prompts.json")
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]string
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	day := DayPlan{Day: 2, Title: "Pipes", Objectives: []string{"a", "b"}, ConceptsIntroduced: []Concept{{"cmd.ls", "ls", "list"}, {"concept.pipe", "pipe", "join"}}, ConceptsReinforced: []string{}, Lab: "terminal", EstimatedMinutes: 30}
	day1 := day
	day1.Day, day1.Title, day1.ConceptsReinforced = 1, "Start", []string{"cmd.pwd"}
	f := []Failure{{ID: "ex-1", Phase: "setup", Problem: "setup exited 1", Stdout: strings.Repeat("x", 700), Stderr: "ერ"}}
	got := map[string]string{
		"lab": LAB, "style": STYLE,
		"planner":      PlannerSystem(),
		"plannerUser1": PlannerUser(PlannerInput{Title: "T", Goal: "G", Level: "beginner", Days: 5}),
		"plannerUser2": PlannerUser(PlannerInput{Title: "T", Goal: "G", Level: "beginner", Days: 5, Notes: "n", Known: []string{"a", "b"}, Catalog: []string{"c"}}),
		"writerEn":     WriterSystem("en"), "writerKa": WriterSystem("ka"),
		"writerUser1":     WriterUser(WriterInput{CourseTitle: "C", CourseSummary: "S", Days: []DayPlan{day1, day}, Day: day}),
		"writerUser2":     WriterUser(WriterInput{CourseTitle: "C", CourseSummary: "S", Days: []DayPlan{day1, day}, Day: day1, Known: []string{"x (day 1)"}, Recent: []string{"r1", "r2"}, Note: "fix it"}),
		"repair":          RepairUser(f),
		"translate1":      TranslateSystem("en", "ka", nil),
		"translate2":      TranslateSystem("ka", "en", []GlossaryEntry{{"file", "ფაილი"}, {"dir", "საქაღალდე"}}),
		"suggest":         SuggestSystem(),
		"reviewEn":        ReviewSystem("en"),
		"reviewUser1":     ReviewUser([]Concept{{ID: "cmd.ls", Name: "ls"}}, nil),
		"reviewUser2":     ReviewUser([]Concept{{ID: "cmd.ls", Name: "ls"}, {ID: "cmd.cd", Name: "cd"}}, []string{"a", "b"}),
		"placementKa":     PlacementSystem("ka"),
		"placementUser":   PlacementUser(PlacementInput{Title: "T", Summary: "S", Days: []string{"d1", "d2"}}),
		"placementRepair": PlacementRepairUser(f),
	}
	for k, w := range want {
		if got[k] != w {
			g := got[k]
			i := 0
			for i < len(g) && i < len(w) && g[i] == w[i] {
				i++
			}
			t.Errorf("%s differs at byte %d:\n got: %q\nwant: %q", k, i, g[max(0, i-40):min(len(g), i+60)], w[max(0, i-40):min(len(w), i+60)])
		}
	}
	if len(got) != len(want) {
		t.Errorf("%d prompts, want %d", len(got), len(want))
	}
}

func TestUndash(t *testing.T) {
	cases := map[string]string{
		"a " + emDash + " b":  "a, b",
		"1" + enDash + "5":    "1-5",
		"x" + emDash + "y":    "x, y",
		"plain":               "plain",
		"9 " + enDash + " 10": "9-10",
	}
	for in, want := range cases {
		if got := undash(in); got != want {
			t.Errorf("undash(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNormTitleAndSlug(t *testing.T) {
	if got := NormTitle("Shell  BASICS!"); got != "shell basics" {
		t.Errorf("NormTitle: %q", got)
	}
	if got := Slugify("Shell Basics & File Skills"); got != "shell-basics-file-skills" {
		t.Errorf("Slugify: %q", got)
	}
}
