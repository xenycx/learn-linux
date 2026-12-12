package web

import (
	"strings"
	"testing"
)

// Follow-ups go as one user message: DeepSeek's JSON mode returned only
// spaces when earlier turns were sent as chat turns.
func TestTutorMessagesFollowUp(t *testing.T) {
	tc := tutorCtx{CourseID: 1, DayID: 2, Course: "C", Day: "Day 1: X", Lesson: "INSERT adds a row."}
	req := tutorReq{Selection: "Number without quotes: 1.", Question: "how do I do it?",
		History: []tutorTurn{{Q: "q1", A: "a1"}, {Q: "", A: "skipped"}, {Q: "q2", A: "a2"}, {Q: "q3", A: "a3"}, {Q: "q4", A: "a4"}}}
	msgs := tutorMessages(tc, req, "en")
	if len(msgs) != 2 || msgs[0].Role != "system" || msgs[1].Role != "user" {
		t.Fatalf("want system + one user message, got %+v", msgs)
	}
	u := msgs[1].Content
	for _, want := range []string{"Earlier in this chat:", "Learner: q2\nYou: a2", "Learner: q4\nYou: a4", "New question: how do I do it?", "INSERT adds a row."} {
		if !strings.Contains(u, want) {
			t.Errorf("missing %q in:\n%s", want, u)
		}
	}
	if strings.Contains(u, "q1") || strings.Contains(u, "skipped") {
		t.Errorf("only the last 3 turns, without empty ones:\n%s", u)
	}
	if strings.Index(u, "Earlier in this chat") > strings.Index(u, "New question") {
		t.Error("history must come before the new question")
	}

	first := tutorMessages(tc, tutorReq{Selection: "x y z", Question: "what?"}, "en")
	if len(first) != 2 || !strings.HasSuffix(first[1].Content, "\nQuestion: what?") || strings.Contains(first[1].Content, "Earlier") {
		t.Errorf("first question: %q", first[1].Content)
	}
}
