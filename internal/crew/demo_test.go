package crew

import (
	"strings"
	"testing"
	"time"
)

// Every demo belongs to a crew member, and no token is left behind.
func TestDemos(t *testing.T) {
	now := time.Date(2026, 12, 9, 10, 42, 0, 0, time.UTC)
	for name := range demos {
		if _, ok := catalog[name]; !ok {
			t.Errorf("demo %q has no crew member", name)
		}
		cmd, out, ok := Demo(name, "nino", now)
		if !ok || cmd == "" || out == "" {
			t.Errorf("demo %q is empty", name)
		}
		if strings.Contains(out, "{") {
			t.Errorf("demo %q keeps a token: %q", name, out)
		}
	}
	if _, out, _ := Demo("whoami", "", now); out != "guest" {
		t.Errorf("whoami without a name = %q", out)
	}
}
