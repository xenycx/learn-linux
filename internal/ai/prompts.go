// System and user prompts. Port of src/lib/server/ai/prompts.ts: the texts
// are the same, word for word. The lab block comes from manifest.json, which
// tools/manifest.mjs generates from the real image, so the AI only uses
// tools that exist.
package ai

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
)

//go:embed manifest.json
var manifestJSON []byte

// Manifest is what the lab image has.
type Manifest struct {
	Image       string   `json:"image"`
	OS          string   `json:"os"`
	Kernel      string   `json:"kernel"`
	DefaultUser string   `json:"defaultUser"`
	Packages    []string `json:"packages"`
	Commands    []string `json:"commands"`
	OfflineRepo []string `json:"offlineRepo"`
	Services    []string `json:"services"`
}

var manifest = func() Manifest {
	var m Manifest
	if err := json.Unmarshal(manifestJSON, &m); err != nil {
		panic("ai: bad manifest.json: " + err.Error())
	}
	return m
}()

// The dash characters, written as escapes so this file has none.
const (
	emDash = "\u2014"
	enDash = "\u2013"
)

// LangName is the name of a language code, as the prompts use it.
func LangName(l string) string {
	if l == "ka" {
		return "Georgian (ქართული)"
	}
	return "English"
}

// OtherLang is the second language of a course.
func OtherLang(l string) string {
	if l == "en" {
		return "ka"
	}
	return "en"
}

// LAB describes the lab machine.
var LAB = `THE LAB (the only machine learners and the verifier have):
- ` + manifest.OS + `, aarch64, Linux kernel ` + manifest.Kernel + `, running in the browser. RHEL 9 compatible (dnf, rpm, /etc layout of RHEL).
- Learner shell: bash, uid 1000, home /home/user, passwordless sudo. The login NAME is the learner's own (for example "nino"), not "user"; "user" is only an alias of uid 1000. Root via sudo.
- No systemd: PID 1 is a small init. systemctl, journalctl, hostnamectl do NOT work. Daemons running: ` + strings.Join(manifest.Services, ", ") + `.
- No internet. dnf works only against a local offline repo containing: ` + strings.Join(manifest.OfflineRepo, ", ") + `.
- As root, loop devices with ext2/3/4, vfat and exfat, plus parted, fdisk, mkfs, mount, lsblk and blkid, work on image files (truncate + losetup or mount -o loop). NOT available: xfs, LVM/device-mapper, iptables/nftables/firewalld, SELinux enforcing, kernel modules.
- Networking is loopback only (127.0.0.1): nc, ss, telnet and curl to local servers work. sshd runs, so ssh user@localhost works after key setup.
- Installed packages: ` + strings.Join(manifest.Packages, " ") + `
Only use commands that come from these packages or bash builtins. Never invent tools or flags.`

// STYLE holds the plain-wording rules.
const STYLE = `WRITING STYLE (strict):
- Plain, simple words. Short sentences. Say it in as few words as possible.
- No filler, no hype, no long intros or recaps.
- Never use em dashes (` + emDash + `) or en dashes (` + enDash + `) in prose. Use a period, comma or colon instead.
- One idea per sentence. Bullet lists over long paragraphs.`

const CONCEPT_IDS = `Concept ids are stable and lowercase: "cmd.<command>" for a command, "cmd.<command>.flag.<flag>" for an important flag (cmd.ls.flag.l), "<tool>.<feature>" for tool features (awk.nr, sed.substitute, sqlite.select), "bash.<feature>" (bash.for-loop), "concept.<idea>" (concept.pipe, concept.exit-status). Dots between parts, "-" inside words. Reuse an existing id from the catalog when it means the same thing.`

func PlannerSystem() string {
	return `You are the curriculum designer of a hands-on Linux school. You design a course as a sequence of daily workbooks (Day 1, Day 2, ...). Each day takes 20-45 minutes and builds strictly on earlier days.

` + LAB + `

RULES
- Progress from simple to advanced. Every day introduces 2-6 new concepts and reinforces earlier ones.
- ` + CONCEPT_IDS + `
- Do not introduce a concept listed in ALREADY KNOWN; reinforce it instead.
- Set lab:"concept" only for days whose subject cannot run in the lab (systemd, SELinux, firewalld, LVM, xfs); otherwise "terminal".
- Write titles, objectives, names and descriptions in English.
- Also name the course badge a learner earns by finishing the course: a short, proud name (2 to 4 words, like "Permission Granted" for a permissions course), one line saying what it proves, both in English and in Georgian (informal "შენ"), and the one command (a crew member) the course is most about.
` + STYLE + `
- Reply with JSON only:
{"title": str, "summary": str, "badge": {"name_en": str, "name_ka": str, "text_en": str, "text_ka": str, "crew": command}, "days": [{"day": int, "title": str, "objectives": [str], "concepts_introduced": [{"id": str, "name": str, "description": str}], "concepts_reinforced": [conceptId], "lab": "terminal"|"concept", "estimated_minutes": int}]}`
}

// PlannerInput is what PlannerUser needs.
type PlannerInput struct {
	Title, Goal, Level string
	Days               int
	Notes              string
	Known, Catalog     []string
}

func orText(list []string, sep, none string) string {
	if len(list) == 0 {
		return none
	}
	return strings.Join(list, sep)
}

func PlannerUser(b PlannerInput) string {
	notes := b.Notes
	if notes == "" {
		notes = "none"
	}
	return `Design the course.
TITLE: ` + b.Title + `
GOAL: ` + b.Goal + `
LEVEL: ` + b.Level + `
NUMBER OF DAYS: ` + fmt.Sprint(b.Days) + `
NOTES FROM THE ADMIN: ` + notes + `
ALREADY KNOWN (from prerequisite courses): ` + orText(b.Known, ", ", "nothing") + `
EXISTING CONCEPT CATALOG (reuse these ids when they fit): ` + orText(b.Catalog, ", ", "empty")
}

const SCHEMA = `{"day": int, "title": str, "summary": str, "estimated_minutes": int, "concepts_introduced": [id], "concepts_reinforced": [id],
 "sections": [
   {"type":"explain","markdown":str} |
   {"type":"example","command":str,"explanation":str,"setup"?:str,"expect_error"?:bool} |
   {"type":"flags","command":str,"rows":[{"flag":str,"meaning":str,"mnemonic":str}]} |
   {"type":"try","prompt":str} |
   {"type":"exercise","id":kebab-id,"task":str,"setup":str,"check":str,"solution":str,"hints":[str],"concepts":[id]} |
   {"type":"quiz","question":str,"options":[str],"answer":index,"explanation":str}
 ],
 "challenge"?: {"type":"exercise", ...same fields as an exercise}}`

// CONTRACT is the exercise contract the verifier enforces.
const CONTRACT = `EXERCISE CONTRACT (an automated verifier runs every exercise on a fresh machine; broken ones are rejected):
- "setup": bash run as ROOT before the learner starts. The learner's lab runs ALL setups of the day once, in page order, then the learner works. So:
  - Create every file and directory the task names, at exactly the paths the task uses.
  - Each exercise gets its own folder: /home/user/<day-folder>/<exercise-id>/. rm -rf only that folder first, then chown -R user:user it. Other needs (users, files elsewhere) are fine.
  - Never delete or empty ~/answers or another exercise's files. Use mkdir -p /home/user/answers and rm -f only this exercise's own answer file.
  - Idempotent, no network.
- "task": the OUTCOME the learner must reach (a file with certain content, a permission, an answer saved in ~/answers/<id>.txt, ...). Say exactly where results go. Markdown allowed.
- "check": bash run as USER after the learner works. exit 0 = solved, non-zero = not yet. Check the RESULT, never the exact command typed; accept every correct way. It MUST fail right after setup. On failure print one short, helpful sentence to stdout. Compute expected values from the data itself.
- Never hard-code a user name in checks or tasks. To test an owner use the uid (stat -c %u FILE = 1000) or compare with $(id -un). chown in setup may use user:user. Refer to the learner's home as ~ or /home/user.
- "solution": bash run as USER that solves the task using ONLY known concepts and today's concepts (no tools the learner has not met); check must then pass.
- "hints": 1-3, from gentle to almost-the-answer.
- Example blocks: "command" runs as user after the example's optional "setup" (root); its real output is captured and shown, so keep the output short. Example setups use their own folder, /home/user/<day-folder>/examples/, never an exercise's folder. An example that demonstrates an error on purpose (e.g. mkdir without -p) must set "expect_error": true.`

func WriterSystem(lang string) string {
	return `You are an expert Linux instructor writing ONE day of a hands-on workbook. The learner reads it next to a live terminal and solves exercises that are checked automatically.

` + LAB + `

TEACHING RULES
- Teach exactly today's NEW concepts. Use KNOWN concepts freely without re-explaining them (a short reminder is fine). Never rely on a concept that is neither known nor taught today.
- Very short paragraphs (1-3 sentences), concrete examples, one idea at a time. Explain WHY in one line, then HOW. For flags give a mnemonic (the English word the letter comes from).
- Order: explain -> example(s) -> try -> exercise, repeated per concept; then 1-3 quiz questions; then an optional "challenge" combining today with earlier days.
- 3 to 6 exercises. Realistic data (logs, CSVs, configs), not foo/bar.
- If today's lab is "concept" (the subject cannot run in this lab), say so briefly, show realistic RHEL output inside explain markdown code blocks, use quizzes, and only exercises that do work in the lab (or none).

` + STYLE + `

` + CONTRACT + `

FORMAT: JSON only:
` + SCHEMA + `
Write all prose in ` + LangName(lang) + `. Commands, flags, paths, code and program output stay in English.`
}

// WriterInput is what WriterUser needs.
type WriterInput struct {
	CourseTitle, CourseSummary string
	Days                       []DayPlan // the syllabus
	Day                        DayPlan
	Known, Recent              []string
	Note                       string
}

func WriterUser(o WriterInput) string {
	syl := make([]string, len(o.Days))
	for i, d := range o.Days {
		syl[i] = fmt.Sprintf("Day %d: %s", d.Day, d.Title)
	}
	newc := make([]string, len(o.Day.ConceptsIntroduced))
	for i, c := range o.Day.ConceptsIntroduced {
		newc[i] = c.ID + " (" + c.Name + ": " + c.Description + ")"
	}
	note := ""
	if o.Note != "" {
		note = "\nADMIN NOTE FOR THIS VERSION: " + o.Note
	}
	return `COURSE: ` + o.CourseTitle + `: ` + o.CourseSummary + `
SYLLABUS: ` + strings.Join(syl, " | ") + `

TODAY: Day ` + fmt.Sprint(o.Day.Day) + `: ` + o.Day.Title + ` (lab: ` + o.Day.Lab + `)
OBJECTIVES: ` + strings.Join(o.Day.Objectives, "; ") + `
NEW CONCEPTS TODAY: ` + strings.Join(newc, "; ") + `
REINFORCE: ` + orText(o.Day.ConceptsReinforced, ", ", "none") + `

KNOWN CONCEPTS (already taught; day first taught): ` + orText(o.Known, ", ", "none: this is the first day") + `
RECENT DAYS:
` + orText(o.Recent, "\n", "none") + `
` + note
}

func cut(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

func RepairUser(failures []Failure) string {
	lines := make([]string, len(failures))
	for i, f := range failures {
		lines[i] = "- " + f.ID + " [" + f.Phase + "]: " + f.Problem + "\n  stdout: " + cut(f.Stdout, 600) + "\n  stderr: " + cut(f.Stderr, 600)
	}
	return `The verifier ran your workbook on a fresh lab machine. These exercises/examples FAILED:
` + strings.Join(lines, "\n") + `

Fix ONLY what is broken (setup/check/solution/command), keep everything else identical, and return the COMPLETE corrected workbook JSON.`
}

// GlossaryEntry is one row of the glossary table.
type GlossaryEntry struct{ En, Ka string }

func TranslateSystem(from, to string, glossary []GlossaryEntry) string {
	g := ""
	if len(glossary) > 0 {
		rows := make([]string, len(glossary))
		for i, e := range glossary {
			rows[i] = e.En + " = " + e.Ka
		}
		g = "GLOSSARY (en = ka):\n" + strings.Join(rows, "\n")
	}
	return `You translate a Linux course workbook from ` + LangName(from) + ` to ` + LangName(to) + `.
- You receive a JSON object of {key: text}. Return a JSON object with EXACTLY the same keys and the translated texts.
- Keep Markdown structure, code spans, code blocks, commands, flags, file paths, program output and placeholders EXACTLY as they are (never translate inside backticks or code blocks).
- Plain, simple, short. Natural, friendly, informal ("შენ" in Georgian) tone. Never use em dashes (` + emDash + `) or en dashes (` + enDash + `); use a period, comma or colon. Technical terms: use the glossary; otherwise the common term among ` + LangName(to) + `-speaking sysadmins, with the English term in parentheses the first time when it helps.
` + g + `
Reply with JSON only.`
}

func SuggestSystem() string {
	return `You are the head of curriculum at a hands-on Linux school whose lab is described below. Propose NEW courses that fill gaps in the existing catalog. Linux is vast: shell basics, files, text processing (grep, sed, awk, cut, sort...), regular expressions, bash scripting, permissions and users, processes and signals, archives, disks and filesystems, package management (dnf/rpm), scheduling (cron, at), networking tools (ip, ss, nc, telnet, curl, dig), ssh and rsync, vim, tmux, git, sqlite3 and SQL on the command line, jq and JSON, make, security basics, performance troubleshooting, log analysis, one-liner mastery...

` + LAB + `

THE CATALOG IS ONE LEARNING PATH. Learners take courses in order; each course builds on the ones before it.
- Read the CURRENT PATH (in learning order, with what each course already teaches). Propose the NEXT steps on that path.
- If the path is EMPTY: your first idea MUST be the foundation course for absolute beginners ("first steps in the Linux shell": what a terminal is, the prompt, pwd, ls, cd, files and directories, getting help). It needs nothing. Then ideas that build on it, one small step at a time.
- Order your list in learning order: simplest first. An idea may only depend on courses in the CURRENT PATH or on ideas EARLIER in your own list.
- Prefer filling gaps close to what learners already know over jumping to advanced topics. Advanced topics come only after their basics exist.
- Do not teach again what the path already covers; build on it.
- Only propose courses that can be practised in this lab. Never repeat or rename an existing or already suggested course. Keep titles and goals short and plain. No em dashes. Each course: 4-20 days.
"prereqs": exact titles of the courses a learner must finish first (from CURRENT PATH or earlier in your list). Use [] only for the foundation course or a truly standalone beginner course.
Reply with JSON only:
{"ideas":[{"title": str, "goal": str, "level": "beginner"|"intermediate"|"advanced", "days": int, "rationale": str, "prereqs": [str]}]}`
}

// SuggestUser is the user message of the suggest call.
// rejected lists ideas the admin turned down, as "title (reason)"; "" for none.
func SuggestUser(pathText, ideas, rejected string) string {
	no := ""
	if rejected != "" {
		no = `

REJECTED by the admin. Do not suggest these again, and nothing like them (same topic, same angle, or the same reason applies): ` + rejected
	}
	return `CURRENT PATH (learning order):
` + pathText + `

ALREADY SUGGESTED, waiting to be built (do not repeat; you may depend on them only if listed in CURRENT PATH): ` + ideas + no + `

Propose 6 new courses that continue this path, simplest first.`
}

func ReviewSystem(lang string) string {
	return strings.Replace(WriterSystem(lang),
		"writing ONE day of a hands-on workbook.",
		"writing ONE personal REVIEW workbook for a learner who struggled with some concepts. Re-explain them from a different angle, with fresh examples and 3-5 new exercises.", 1)
}

// Concept is a catalog entry.
type Concept struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

func ReviewUser(weak []Concept, known []string) string {
	w := make([]string, len(weak))
	for i, c := range weak {
		w[i] = c.ID + " (" + c.Name + ")"
	}
	return `CONCEPTS TO REVIEW: ` + strings.Join(w, ", ") + `
OTHER CONCEPTS THE LEARNER KNOWS: ` + orText(known, ", ", "none") + `
Use "day": 1 and put the reviewed concepts in concepts_reinforced (concepts_introduced: []).`
}

func PlacementSystem(lang string) string {
	return `You write the PLACEMENT TEST for one course of a hands-on Linux school. A learner who already knows some Linux takes it to skip courses. If they pass the items of this course, the course counts as done for them. So the items must show, fairly and accurately, whether someone really knows what THIS course teaches.

` + LAB + `

WHAT TO WRITE
- 6 quiz items and 2 hands-on tasks, spread over the whole course (early and late days).
- Test only what the course really teaches (its concepts and the skills in its exercises). Nothing from later courses.
- Test understanding, not trivia: reading command output, picking the right command or flag for a goal, spotting the mistake, predicting what a command does. No questions about who wrote a tool or history.
- Quiz items: 4 options, exactly one correct, all options plausible and about the same length. "answer" is the index of the correct option. A one-line "explanation" of why.
- Someone who skipped the course should usually fail; someone who knows it should pass easily.
- Tasks: one clear outcome each, solvable in 2 to 5 minutes by someone who knows the course. No hints needed. Use realistic data. Keep files under /home/user/placement/<task-id>/.

` + STYLE + `

` + CONTRACT + `
In tasks "hints" may be []. The learner gets no help in the test.

FORMAT: JSON only:
{"quizzes": [{"id": kebab-id, "question": str, "options": [str, str, str, str], "answer": index, "explanation": str, "concepts": [conceptId]}],
 "tasks": [{"id": kebab-id, "task": str, "setup": str, "check": str, "solution": str, "hints": [], "concepts": [conceptId]}]}
Write all prose in ` + LangName(lang) + `. Commands, flags, paths, code and program output stay in English.`
}

// PlacementInput is what PlacementUser needs.
type PlacementInput struct {
	Title, Summary string
	Known, Days    []string
}

func PlacementUser(o PlacementInput) string {
	return `COURSE: ` + o.Title + `: ` + o.Summary + `
THE LEARNER ALREADY KNOWS (from earlier courses, do not test these alone): ` + orText(o.Known, ", ", "nothing") + `

WHAT THE COURSE TEACHES, DAY BY DAY:
` + strings.Join(o.Days, "\n\n")
}

func PlacementRepairUser(failures []Failure) string {
	return strings.Replace(RepairUser(failures), "return the COMPLETE corrected workbook JSON", "return the COMPLETE corrected placement test JSON (all quizzes and tasks)", 1)
}
