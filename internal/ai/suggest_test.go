package ai

import (
	"strings"
	"testing"
)

func TestSuggestUserRejected(t *testing.T) {
	if s := SuggestUser("1. A", "none", ""); strings.Contains(s, "REJECTED") {
		t.Fatal("no rejected ideas should add no REJECTED block")
	}
	s := SuggestUser("1. A", "none", "vim survival (editors come later)")
	if !strings.Contains(s, "REJECTED by the admin") || !strings.Contains(s, "vim survival (editors come later)") {
		t.Fatalf("rejected ideas missing from prompt:\n%s", s)
	}
	if strings.ContainsAny(s, "—–") {
		t.Fatal("dash in prompt")
	}
}
