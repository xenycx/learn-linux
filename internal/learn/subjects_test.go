package learn

import (
	"strings"
	"testing"
)

func TestValidSubjectID(t *testing.T) {
	for _, id := range []string{"git", "python", "sql-basics"} {
		if !ValidSubjectID(id) {
			t.Errorf("ValidSubjectID(%q) = false, want true", id)
		}
	}
	for _, id := range []string{"c", "me", "admin", "placement", "Git", "1abc", "", strings.Repeat("a", 30)} {
		if ValidSubjectID(id) {
			t.Errorf("ValidSubjectID(%q) = true, want false", id)
		}
	}
}

func TestPracticeOf(t *testing.T) {
	py := &Subject{ID: "python", Practice: "python"}
	var own Course
	own.Settings.Practice = "sql"
	cases := []struct {
		name string
		c    Course
		sub  *Subject
		want string
	}{
		{"course override wins", own, py, "sql"},
		{"override without subject", own, nil, "sql"},
		{"subject next", Course{}, py, "python"},
		{"subject with no practice", Course{}, &Subject{ID: "x"}, "vm"},
		{"no subject", Course{}, nil, "vm"},
	}
	for _, tc := range cases {
		if got := PracticeOf(tc.c, tc.sub); got != tc.want {
			t.Errorf("%s: PracticeOf = %q, want %q", tc.name, got, tc.want)
		}
	}
}
