package auth

import (
	"regexp"
	"strings"

	"golang.org/x/text/unicode/norm"
)

var reserved = map[string]bool{
	"root": true, "bin": true, "daemon": true, "adm": true, "lp": true, "sync": true, "shutdown": true,
	"halt": true, "mail": true, "operator": true, "games": true, "ftp": true, "nobody": true, "sshd": true,
	"user": true, "wheel": true, "tss": true, "systemd": true, "dbus": true,
}

var (
	badChars = regexp.MustCompile(`[^a-z0-9_-]+`)
	badStart = regexp.MustCompile(`^[^a-z_]+`)
)

// LinuxUsername is a valid Linux login name from a GitHub login, email or
// display name (the first that works). Same rules as the browser lab.
func LinuxUsername(candidates ...string) string {
	for _, c := range candidates {
		if c == "" {
			continue
		}
		s := strings.ToLower(strings.SplitN(c, "@", 2)[0])
		s = norm.NFKD.String(s)
		s = badChars.ReplaceAllString(s, "")
		s = badStart.ReplaceAllString(s, "")
		if len(s) > 24 {
			s = s[:24]
		}
		if len(s) >= 2 && !reserved[s] {
			return s
		}
	}
	return "learner"
}
