// Prompt packs: the parts of the prompts that change per subject. STYLE and
// the JSON shapes stay shared. The Linux pack holds today's texts byte for
// byte (TestPromptsMatchTS). A subject with no hand-written pack gets the
// generic pack, built from its row, so the owner can add a subject with no
// deploy.
package ai

import (
	"context"
	"regexp"
	"strings"

	"github.com/xenycx/learn-linux/internal/learn"
)

// Pack is what the prompts of one subject need.
type Pack struct {
	ID         string // pack id: linux, git, generic
	Subject    string // "Linux": translate and placement say "a <Subject> course"
	School     string // "hands-on Linux school"
	Env        string // the practice place (LAB for vm)
	EnvName    string // repair prompts: "lab machine"
	ConceptIDs string // planner: how concept ids look
	LabRule    string // planner: when a day is "concept"
	Crew       bool   // planner asks for the badge's crew command (Linux only)
	Instructor string // writer: "an expert Linux instructor"
	Teaching   string // writer: the TEACHING RULES bullets
	Contract   string // writer and placement: exercise contract
	Schema     string // writer: workbook JSON shape
	Scope      string // suggest: what the subject covers
	Foundation string // suggest: the first course of an empty path
	Audience   string // translate: "sysadmins"
	// PlacementNote is added to the placement prompt ("" for none).
	PlacementNote string
}

const teachFirst = `- Teach exactly today's NEW concepts. Use KNOWN concepts freely without re-explaining them (a short reminder is fine). Never rely on a concept that is neither known nor taught today.`

const teachOrder = `- Order: explain -> example(s) -> try -> exercise, repeated per concept; then 1-3 quiz questions; then an optional "challenge" combining today with earlier days.`

// LinuxPack is today's Linux school.
var LinuxPack = Pack{
	ID:         "linux",
	Subject:    "Linux",
	School:     "hands-on Linux school",
	Env:        LAB,
	EnvName:    "lab machine",
	ConceptIDs: CONCEPT_IDS,
	LabRule:    `Set lab:"concept" only for days whose subject cannot run in the lab (systemd, SELinux, firewalld, LVM, xfs); otherwise "terminal".`,
	Crew:       true,
	Instructor: "an expert Linux instructor",
	Teaching: teachFirst + `
- Very short paragraphs (1-3 sentences), concrete examples, one idea at a time. Explain WHY in one line, then HOW. For flags give a mnemonic (the English word the letter comes from).
` + teachOrder + `
- 3 to 6 exercises. Realistic data (logs, CSVs, configs), not foo/bar.
- If today's lab is "concept" (the subject cannot run in this lab), say so briefly, show realistic RHEL output inside explain markdown code blocks, use quizzes, and only exercises that do work in the lab (or none).`,
	Contract:   CONTRACT,
	Schema:     SCHEMA,
	Scope:      `Linux is vast: shell basics, files, text processing (grep, sed, awk, cut, sort...), regular expressions, bash scripting, permissions and users, processes and signals, archives, disks and filesystems, package management (dnf/rpm), scheduling (cron, at), networking tools (ip, ss, nc, telnet, curl, dig), ssh and rsync, vim, tmux, git, sqlite3 and SQL on the command line, jq and JSON, make, security basics, performance troubleshooting, log analysis, one-liner mastery...`,
	Foundation: `"first steps in the Linux shell": what a terminal is, the prompt, pwd, ls, cd, files and directories, getting help`,
	Audience:   "sysadmins",
}

// GitPack teaches Git in the same Rocky 9 lab (git is in the image).
var GitPack = Pack{
	ID:      "git",
	Subject: "Git",
	School:  "hands-on Git school",
	Env: LAB + `
GIT IN THE LAB: git is installed (command line only, no GUI). There is no GitHub, GitLab or other hosting and no internet. To practise remotes, use a local bare repo (git init --bare) inside the exercise folder and clone, fetch, pull or push by its path. ssh to localhost also works.`,
	EnvName:    "lab machine",
	ConceptIDs: `Concept ids are stable and lowercase: "git.<command>" for a git command (git.init, git.commit, git.branch), "git.<command>.flag.<flag>" for an important flag (git.log.flag.oneline), "git.concept.<idea>" for an idea (git.concept.staging-area, git.concept.head). Shell commands keep their "cmd.<command>" ids (cmd.ls). Dots between parts, "-" inside words. Reuse an existing id from the catalog when it means the same thing.`,
	LabRule:    `Set lab:"concept" only for days whose subject cannot run in the lab (hosted services: pull requests, web UIs, CI on GitHub or GitLab); otherwise "terminal". Remotes run in the lab with local bare repos.`,
	Instructor: "an expert Git instructor",
	Teaching: teachFirst + `
- Very short paragraphs (1-3 sentences), concrete examples, one idea at a time. Explain WHY in one line, then HOW. For flags give a mnemonic (the English word the letter comes from).
- Show what git prints: run git status or git log --oneline after a change, so the learner sees the effect.
` + teachOrder + `
- 3 to 6 exercises. Realistic projects (a small website, a config repo, notes, a script), not foo/bar.
- If today's lab is "concept" (the subject cannot run in this lab), say so briefly, show realistic git output inside explain markdown code blocks, use quizzes, and only exercises that do work in the lab (or none).`,
	Contract: CONTRACT + `
GIT RULES (on top of the contract):
- Every repo is a throwaway repo inside the exercise's own folder (/home/user/<day-folder>/<exercise-id>/...), or inside the examples folder for examples. Never make ~ or ~/answers a repo and never run git there.
- Setup runs as ROOT: do all git work first (git -C REPO ...), then chown -R user:user the exercise folder as the last step, so the learner owns every .git folder.
- Name the branch: git init -b main. Never rely on the default branch name.
- Identity is local to each repo: git -C REPO config user.name "Nino Example" and git -C REPO config user.email "nino@example.com". Never use --global or --system. When the learner makes a new repo, the task says to set user.name and user.email in it, and the solution does it too.
- Never open an editor or a pager: use commit -m, merge --no-edit, GIT_EDITOR=true for rebase and similar.
- Checks read the repo state (git -C REPO status --porcelain, rev-parse, log --format, cat-file, show). Never hard-code commit hashes or dates; compute them from the repo.`,
	Schema:     SCHEMA,
	Scope:      `Git is vast: first repo, status, add, commit, log, diff, undoing changes (restore, reset, revert), .gitignore, branches, merging and conflicts, rebase, stash, tags, remotes with local bare repos (clone, fetch, pull, push), searching history (log options, blame, bisect), cherry-pick, reflog and recovery, hooks, config and aliases, worktrees, team workflows...`,
	Foundation: `"your first Git repository": what version control is, git init, status, add, commit, log`,
	Audience:   "developers",
}

var packs = map[string]Pack{"linux": LinuxPack, "git": GitPack}

var nonID = regexp.MustCompile(`[^a-z0-9]+`)

// GenericPack builds a pack from a subject row. Only practice "vm" is
// supported for now, so it describes the same lab with the subject's focus.
func GenericPack(sub learn.Subject) Pack {
	title := strings.TrimSpace(undash(sub.Title["en"]))
	if title == "" {
		title = strings.TrimSpace(undash(sub.Title["ka"]))
	}
	if title == "" {
		title = sub.ID
	}
	ns := nonID.ReplaceAllString(strings.ToLower(sub.ID), "")
	if ns == "" {
		ns = "topic"
	}
	scope := strings.TrimSpace(undash(sub.Scope))
	if scope == "" {
		scope = "Cover " + title + " from the first steps to advanced daily use."
	}
	scope = "This school teaches " + title + ". " + scope
	found := strings.TrimSpace(undash(sub.Foundation))
	if found == "" {
		found = `"first steps in ` + title + `": the very basics, one small idea at a time`
	}
	return Pack{
		ID:      "generic",
		Subject: title,
		School:  "hands-on " + title + " school",
		Env: LAB + `
SUBJECT: this school teaches ` + title + `. The lab is only the place to practise it: teach ` + title + `, not Linux, and use the shell only as far as ` + title + ` needs it.`,
		EnvName:    "lab machine",
		ConceptIDs: `Concept ids are stable and lowercase: "` + ns + `.<feature>" for a command, keyword or feature of ` + title + ` (` + ns + `.<feature>.flag.<flag>` + ` for an important flag), "` + ns + `.concept.<idea>" for an idea. Shell commands keep their "cmd.<command>" ids (cmd.ls). Dots between parts, "-" inside words. Reuse an existing id from the catalog when it means the same thing.`,
		LabRule:    `Set lab:"concept" only for days whose subject cannot run in the lab (see THE LAB: no internet, no systemd, loopback only); otherwise "terminal".`,
		Instructor: "an expert " + title + " instructor",
		Teaching: teachFirst + `
- Very short paragraphs (1-3 sentences), concrete examples, one idea at a time. Explain WHY in one line, then HOW.
` + teachOrder + `
- 3 to 6 exercises. Realistic data and tasks from real work with ` + title + `, not foo/bar.
- If today's lab is "concept" (the subject cannot run in this lab), say so briefly, show realistic output inside explain markdown code blocks, use quizzes, and only exercises that do work in the lab (or none).`,
		Contract:   CONTRACT,
		Schema:     SCHEMA,
		Scope:      scope,
		Foundation: found,
		Audience:   "IT people",
	}
}

// PackFor is the pack of a subject: its hand-written pack, else the generic
// pack built from the row. No subject: the Linux pack.
func PackFor(sub *learn.Subject) Pack {
	if sub == nil {
		return LinuxPack
	}
	if p, ok := packs[sub.Pack]; ok {
		return p
	}
	return GenericPack(*sub)
}

// subjectByID reads a subject row (nil on any miss).
func (d Deps) subjectByID(ctx context.Context, id string) *learn.Subject {
	if d.DB == nil || id == "" {
		return nil
	}
	sub, err := (&learn.Store{DB: d.DB}).SubjectByID(ctx, id)
	if err != nil {
		return nil
	}
	return sub
}

// subjectOfCourse is the subject id and pack of a course. Any miss gives Linux.
func (d Deps) subjectOfCourse(ctx context.Context, courseID int) (string, Pack) {
	id := learn.DefaultSubject
	if d.DB != nil {
		_ = d.DB.QueryRow(ctx, `select subject_id from courses where id = $1`, courseID).Scan(&id)
	}
	if id == "" {
		id = learn.DefaultSubject
	}
	sub := d.subjectByID(ctx, id)
	if sub == nil {
		return id, LinuxPack
	}
	return id, PackFor(sub)
}
