package crew

import (
	"strings"
	"time"
)

// demo is one hand-written run for the home page terminal. In the output,
// {u} is the learner's lab name, {date} is the date as date prints it and
// {ls} is a time as ls -l prints it. The home is /home/user, like the real
// lab (uid 1000 keeps that home under every name).
type demo struct{ cmd, out string }

var demos = map[string]demo{
	"pwd":     {"pwd", "/home/user"},
	"ls":      {"ls", "answers  colors.txt  notes.txt  projects  todo.txt"},
	"cd":      {"cd projects && pwd && cd", "/home/user/projects"},
	"cat":     {"cat todo.txt", "buy coffee\nlearn grep\nback up notes.txt"},
	"echo":    {`echo "Hello, $USER"`, "Hello, {u}"},
	"whoami":  {"whoami", "{u}"},
	"date":    {"date", "{date}"},
	"mkdir":   {"mkdir -p projects/site && ls projects", "site"},
	"grep":    {"grep -n learn todo.txt", "2:learn grep"},
	"wc":      {"wc -l notes.txt", "12 notes.txt"},
	"head":    {"head -n 3 /etc/passwd", "root:x:0:0:root:/root:/bin/bash\nbin:x:1:1:bin:/bin:/sbin/nologin\ndaemon:x:2:2:daemon:/sbin:/sbin/nologin"},
	"sort":    {"sort todo.txt", "back up notes.txt\nbuy coffee\nlearn grep"},
	"uniq":    {"sort colors.txt | uniq -c", "      2 blue\n      1 green\n      3 red"},
	"find":    {"find . -name '*.txt'", "./colors.txt\n./notes.txt\n./todo.txt\n./projects/site/readme.txt"},
	"chmod":   {"chmod 600 notes.txt && ls -l notes.txt", "-rw-------. 1 {u} {u} 318 {ls} notes.txt"},
	"df":      {"df -h /home", "Filesystem      Size  Used Avail Use% Mounted on\n/dev/vdb        1.0G   26M  924M   3% /home"},
	"uname":   {"uname -o", "GNU/Linux"},
	"id":      {"id", "uid=1000({u}) gid=1000({u}) groups=1000({u})"},
	"history": {"history 4", "    1  pwd\n    2  ls\n    3  cat todo.txt\n    4  history 4"},
	"which":   {"which ls", "alias ls='ls --color=auto'\n\t/usr/bin/ls"},
}

// Demo is the hand-written command and Rocky Linux 9 output for a Linux
// crew member, with the lab name and the time filled in. ok is false when
// the member has no demo.
func Demo(name, user string, now time.Time) (cmd, out string, ok bool) {
	d, ok := demos[name]
	if !ok {
		return "", "", false
	}
	if user == "" {
		user = "guest"
	}
	r := strings.NewReplacer("{u}", user, "{date}", now.Format("Mon Jan _2 15:04:05 MST 2006"), "{ls}", now.Add(-3*time.Minute).Format("Jan _2 15:04"))
	return d.cmd, r.Replace(d.out), true
}
