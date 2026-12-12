package web

import (
	"context"
	"regexp"
	"strings"

	"github.com/xenycx/learn-linux/internal/learn"
)

// Python days have a code editor next to the terminal (web/js/pyws.ts).
// Every Python task names its file (~/py-dayN/<id>/<file>.py), so the page
// can open it for the learner; nothing in the workbook changes.

// pythonLab says whether a course's practice is the Python editor.
func (s *Server) pythonLab(ctx context.Context, c *learn.Course) bool {
	sub, _ := s.Learn.SubjectByID(ctx, c.SubjectID)
	return learn.PracticeOf(*c, sub) == "python"
}

// pythonSubject: the same for a subject (review workbooks).
func (s *Server) pythonSubject(ctx context.Context, id string) bool {
	sub, _ := s.Learn.SubjectByID(ctx, id)
	return sub != nil && sub.Practice == "python"
}

var (
	taskPyRe = regexp.MustCompile(`(?:~|/home/user)/[A-Za-z0-9_./-]*[A-Za-z0-9_-]\.py\b`)
	runPyRe  = regexp.MustCompile(`\bpython3?\s+(?:-u\s+)?([A-Za-z0-9_./~-]+\.py)\b`)
	cdRe     = regexp.MustCompile(`\bcd\s+([A-Za-z0-9_./~-]+)`)
)

// taskPyFile is the first .py path a task or try names, as ~/... ("" if none).
func taskPyFile(text string) string {
	p := taskPyRe.FindString(text)
	if strings.HasPrefix(p, "/home/user/") {
		p = "~" + strings.TrimPrefix(p, "/home/user")
	}
	return p
}

// examplePyFile is the file an example runs with python3: "cd ~/x && python3
// a.py" gives ~/x/a.py. "" for python3 -c and commands without Python.
func examplePyFile(cmd string) string {
	m := runPyRe.FindStringSubmatchIndex(cmd)
	if m == nil {
		return ""
	}
	f := cmd[m[2]:m[3]]
	if strings.HasPrefix(f, "~/") || strings.HasPrefix(f, "/") {
		return taskPyFile(f)
	}
	dir := "~"
	for _, c := range cdRe.FindAllStringSubmatchIndex(cmd[:m[0]], -1) {
		dir = cmd[c[2]:c[3]]
	}
	if strings.HasPrefix(dir, "/home/user") {
		dir = "~" + strings.TrimPrefix(dir, "/home/user")
	}
	if !strings.HasPrefix(dir, "~") && !strings.HasPrefix(dir, "/") {
		dir = "~/" + dir
	}
	return strings.TrimSuffix(dir, "/") + "/" + strings.TrimPrefix(f, "./")
}
