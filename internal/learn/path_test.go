package learn

import (
	"slices"
	"testing"
)

type pc struct {
	id, pos int
	level   string
	pre     []int
}

func (c pc) CourseID() int  { return c.id }
func (c pc) Prereqs() []int { return c.pre }
func (c pc) Level() string  { return c.level }
func (c pc) Position() int  { return c.pos }

func ids(cs []pc) []int {
	out := []int{}
	for _, c := range cs {
		out = append(out, c.id)
	}
	return out
}

func TestOrderPath(t *testing.T) {
	cases := []struct {
		name string
		in   []pc
		want []int
	}{
		{"no positions: level then id", []pc{{3, 0, "advanced", nil}, {2, 0, "beginner", nil}, {1, 0, "intermediate", nil}}, []int{2, 1, 3}},
		{"prereq beats level", []pc{{1, 0, "advanced", nil}, {2, 0, "beginner", []int{1}}}, []int{1, 2}},
		{"admin order beats level", []pc{{1, 2, "beginner", nil}, {2, 1, "advanced", nil}}, []int{2, 1}},
		{"admin order cannot break a prereq", []pc{{1, 2, "beginner", nil}, {2, 1, "beginner", []int{1}}}, []int{1, 2}},
		{"placed before not placed", []pc{{1, 0, "beginner", nil}, {2, 5, "advanced", nil}}, []int{2, 1}},
		{"unknown prereq is ignored", []pc{{1, 2, "beginner", []int{99}}, {2, 1, "beginner", nil}}, []int{2, 1}},
		{"loop does not hang", []pc{{1, 1, "beginner", []int{2}}, {2, 2, "beginner", []int{1}}}, []int{1, 2}},
		{"chain with order", []pc{{1, 1, "beginner", nil}, {2, 3, "beginner", []int{1}}, {3, 2, "beginner", nil}}, []int{1, 3, 2}},
	}
	for _, c := range cases {
		if got := ids(OrderPath(c.in)); !slices.Equal(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}
