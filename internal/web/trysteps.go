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

// trySQL is the first query the prompt names in a code span, for the SQL
// window's "Try it" tab (the learner still presses Run).
func trySQL(prompt string) string {
	for _, m := range codeSpan.FindAllStringSubmatch(prompt, -1) {
		if q := strings.TrimSpace(m[1]); workbook.IsQuery(q) {
			return q
		}
	}
	return ""
}
