package ai

import (
	"regexp"
	"strings"

	"github.com/xenycx/learn-linux/internal/workbook"
)

// Check scripts are shared by both languages (the translator only sees
// prose), so a check message must carry both: "ჯერ არა: ... / Not yet: ...".
// The page shows only the learner's half (web/js/checkmsg.ts).

var (
	echoMsgRe = regexp.MustCompile(`echo\s+(?:"((?:[^"\\]|\\.)*)"|'([^']*)')`)
	georgian  = regexp.MustCompile(`[\x{10A0}-\x{10FF}]`)
	latinWord = regexp.MustCompile(`[A-Za-z]{2,}`)
)

// bilingual reports whether a message with Georgian also has an English half.
func bilingual(msg string) bool {
	if !georgian.MatchString(msg) {
		return true // English only: fine on both pages
	}
	for rest := msg; ; {
		i := strings.Index(rest, " / ")
		if i < 0 {
			return false
		}
		a, b := rest[:i], rest[i+3:]
		if georgian.MatchString(a) && !georgian.MatchString(b) && latinWord.MatchString(b) {
			return true
		}
		if !georgian.MatchString(a) && latinWord.MatchString(a) && georgian.MatchString(b) {
			return true
		}
		rest = rest[i+3:]
	}
}

// CheckMessageFailures lists check messages that are in Georgian only.
func CheckMessageFailures(wb *workbook.Workbook) []Failure {
	var out []Failure
	for _, ex := range wb.Exercises() {
		var bad []string
		for _, m := range echoMsgRe.FindAllStringSubmatch(ex.Check, -1) {
			msg := m[1] + m[2]
			if !bilingual(msg) {
				bad = append(bad, msg)
			}
		}
		if len(bad) > 0 {
			out = append(out, Failure{ID: ex.ID, Phase: "check",
				Problem: `these check messages are only in Georgian, so English pages show Georgian: "` + strings.Join(bad, `", "`) +
					`". Write every check message on one line in both languages: Georgian, then " / ", then English.`})
		}
	}
	return out
}
