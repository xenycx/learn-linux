package web

// "Try it" steps in a lesson. A try often asks the learner to look at what
// the examples above it made (an Oracle table such as ex_customers). The
// examples' outputs on the page were recorded by the checker, not run in the
// learner's account, so the page gets the try ready itself: the try's own
// setup, or on Oracle days the examples above it, replayed once.

import (
	"regexp"
	"strings"

	"github.com/xenycx/learn-linux/internal/workbook"
)

// tryPrep is the script that gets the try at index i ready: its own setup,
// else (replay = true) the examples above it in page order. Only examples
// that are one sqlplus heredoc are replayed (anything else could wait for
// input); those that show an error on purpose are left out.
func tryPrep(wb *workbook.Workbook, i int) (script string, replay bool) {
	if s := strings.TrimSpace(wb.Sections[i].Setup); s != "" {
		return s, false
	}
	var parts []string
	for _, ex := range wb.Sections[:i] {
		if ex.Type != "example" || ex.ExpectError {
			continue
		}
		if s := strings.TrimSpace(ex.Setup); s != "" {
			parts = append(parts, s)
		}
		if _, _, ok := workbook.HeredocSQL(ex.Command); ok {
			parts = append(parts, strings.TrimSpace(ex.Command))
		}
	}
	return strings.Join(parts, "\n"), true
}

var codeSpan = regexp.MustCompile("`([^`\n]+)`")

// trySQL is what the SQL window's "Try it" tab starts with (the learner
// still presses Run): the first query the try names in a code span, else the
// SQL of the nearest example above it, which the try usually asks to change.
func trySQL(wb *workbook.Workbook, i int) string {
	for _, m := range codeSpan.FindAllStringSubmatch(wb.Sections[i].Prompt, -1) {
		if q := strings.TrimSpace(m[1]); workbook.IsQuery(q) {
			return q
		}
	}
	for j := i - 1; j >= 0; j-- {
		ex := wb.Sections[j]
		if ex.Type != "example" || ex.ExpectError {
			continue
		}
		if _, q, ok := workbook.HeredocSQL(ex.Command); ok {
			return strings.TrimSpace(q)
		}
	}
	return ""
}
