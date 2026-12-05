package social

import "strings"

// A small word list (both languages) for names, bios and places. A match
// is not shown; it goes to the admin's report queue instead.
var badWords = []string{
	"fuck", "shit", "bitch", "cunt", "nigger", "nigga", "faggot", "whore", "slut", "porn", "rape", "nazi", "hitler", "casino", "viagra",
	"ბოზ", "ყლე", "ნაბიჭვარ", "პიდარ",
}

// Flagged says whether s contains a word from the filter list.
func Flagged(s string) bool {
	l := strings.ToLower(s)
	for _, w := range badWords {
		if strings.Contains(l, w) {
			return true
		}
	}
	return false
}
