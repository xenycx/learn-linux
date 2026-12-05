package lab

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/xenycx/learn-linux/internal/config"
	"github.com/xenycx/learn-linux/internal/workbook"
)

// Boots real lab VMs, so it runs only with LAB_E2E=1. From the repo root:
// LAB_E2E=1 LAB_SCRIPT=$PWD/lab/server.mjs VM_DIR=$PWD/vm go test ./internal/lab/
func TestHelper(t *testing.T) {
	if os.Getenv("LAB_E2E") != "1" {
		t.Skip("set LAB_E2E=1 to boot the lab")
	}
	if os.Getenv("LAB_PORT") == "" {
		t.Setenv("LAB_PORT", "3197")
	}
	c := New(config.Load())
	defer c.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	r, err := c.Run(ctx, "echo hi", "user")
	if err != nil {
		t.Fatal(err)
	}
	if r.Stdout != "hi\n" || r.ExitCode == nil || *r.ExitCode != 0 {
		t.Fatalf("run: %+v", r)
	}
	wb := &workbook.Workbook{Day: 1, Title: "t", EstimatedMinutes: 5, Sections: []workbook.Section{
		{Type: "example", Command: "echo hello", Explanation: "e"},
		{Type: "exercise", ID: "a", Task: "Write `~/d1/a/out.txt`.", Setup: "rm -rf /home/user/d1/a; mkdir -p /home/user/d1/a; chown -R user:user /home/user/d1/a",
			Check: "test -f ~/d1/a/out.txt || { echo not yet; exit 1; }", Solution: "echo x > ~/d1/a/out.txt", Hints: []string{"h"}, Concepts: []string{"cmd.echo"}},
	}}
	var lines []string
	res, err := c.Verify(ctx, wb, Events{Log: func(s string) { lines = append(lines, s) }})
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK {
		t.Fatalf("verify: %+v", res)
	}
	if wb.Sections[0].Output == nil || *wb.Sections[0].Output != "hello\n" {
		t.Fatalf("example output not set: %v", wb.Sections[0].Output)
	}
	if !strings.Contains(strings.Join(lines, "\n"), "lab: ") {
		t.Fatalf("no lab line in %v", lines)
	}
}
