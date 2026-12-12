// System and user prompts. Port of src/lib/server/ai/prompts.ts: the Linux
// texts are the same, word for word. The lab block comes from manifest.json,
// which tools/manifest.mjs generates from the real image, so the AI only uses
// tools that exist. Each prompt is a method of a Pack (packs.go); the plain
// functions are the Linux pack, kept for old callers and the golden test.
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

// STYLE holds the plain-wording rules. Shared by every pack, never changed per pack.
const STYLE = `WRITING STYLE (strict):
- Plain, simple words. Short sentences. Say it in as few words as possible.
- No filler, no hype, no long intros or recaps.
- Never use em dashes (` + emDash + `) or en dashes (` + enDash + `) in prose. Use a period, comma or colon instead.
- One idea per sentence. Bullet lists over long paragraphs.`

// CHECK_MESSAGES: a check script is code, so both languages share it and the
// translator never sees it. Its messages must carry both languages; the page
// shows only the learner's half (web/js/checkmsg.ts).
const CHECK_MESSAGES = `CHECK MESSAGES (strict):
- Georgian and English pages run the SAME check script, and the translator never changes scripts. So every message a check prints is ONE line in BOTH languages: Georgian first, then " / ", then English. The page shows only the learner's half.
- Example: echo "ჯერ არა: ფაილი notes.txt არ არსებობს. / Not yet: the file notes.txt does not exist."
- Georgian is informal (შენ). Names, commands, paths and code stay the same in both halves. Never put a double quote inside the message.`

const CONCEPT_IDS = `Concept ids are stable and lowercase: "cmd.<command>" for a command, "cmd.<command>.flag.<flag>" for an important flag (cmd.ls.flag.l), "<tool>.<feature>" for tool features (awk.nr, sed.substitute, sqlite.select), "bash.<feature>" (bash.for-loop), "concept.<idea>" (concept.pipe, concept.exit-status). Dots between parts, "-" inside words. Reuse an existing id from the catalog when it means the same thing.`

// The plain functions below are the Linux pack.

func PlannerSystem() string              { return LinuxPack.PlannerSystem() }
func WriterSystem(lang string) string    { return LinuxPack.WriterSystem(lang) }
func RepairUser(f []Failure) string      { return LinuxPack.RepairUser(f) }
func SuggestSystem() string              { return LinuxPack.SuggestSystem() }
func ReviewSystem(lang string) string    { return LinuxPack.ReviewSystem(lang) }
func PlacementSystem(lang string) string { return LinuxPack.PlacementSystem(lang) }
func PlacementRepairUser(f []Failure) string {
	return LinuxPack.PlacementRepairUser(f)
}
func TranslateSystem(from, to string, glossary []GlossaryEntry) string {
	return LinuxPack.TranslateSystem(from, to, glossary)
}

// PlannerSystem is the system prompt of the course planner.
func (p Pack) PlannerSystem() string {
	badge := `- Also name the course badge a learner earns by finishing the course: a short, proud name (2 to 4 words, like "Permission Granted" for a permissions course), one line saying what it proves, both in English and in Georgian (informal "შენ")`
	shape := `"badge": {"name_en": str, "name_ka": str, "text_en": str, "text_ka": str}`
	if p.Crew {
		badge += `, and the one command (a crew member) the course is most about.`
		shape = `"badge": {"name_en": str, "name_ka": str, "text_en": str, "text_ka": str, "crew": command}`
	} else {
		badge += `.`
	}
	return `You are the curriculum designer of a ` + p.School + `. You design a course as a sequence of daily workbooks (Day 1, Day 2, ...). Each day takes 20-45 minutes and builds strictly on earlier days.

` + p.Env + `

RULES
- Progress from simple to advanced. Every day introduces 2-6 new concepts and reinforces earlier ones.
- ` + p.ConceptIDs + `
- Do not introduce a concept listed in ALREADY KNOWN; reinforce it instead.
- ` + p.LabRule + `
- Write titles, objectives, names and descriptions in English.
` + badge + `
` + STYLE + `
- Reply with JSON only:
{"title": str, "summary": str, ` + shape + `, "days": [{"day": int, "title": str, "objectives": [str], "concepts_introduced": [{"id": str, "name": str, "description": str}], "concepts_reinforced": [conceptId], "lab": "terminal"|"concept", "estimated_minutes": int}]}`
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
   {"type":"try","prompt":str,"setup"?:str} |
   {"type":"exercise","id":kebab-id,"task":str,"setup":str,"check":str,"solution":str,"hints":[str],"concepts":[id]} |
   {"type":"quiz","question":str,"options":[str],"answer":index,"explanation":str}
 ],
 "challenge"?: {"type":"exercise", ...same fields as an exercise}}
Quiz items: 4 options, exactly one correct, all plausible. The page shuffles the options, so never point to another option by its letter or place ("B and C", "all of the above").`

// CONTRACT is the exercise contract the verifier enforces (practice kind vm).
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
- Example blocks: "command" runs as user after the example's optional "setup" (root); its real output is captured and shown, so keep the output short. Example setups use their own folder, /home/user/<day-folder>/examples/, never an exercise's folder. An example that demonstrates an error on purpose (e.g. mkdir without -p) must set "expect_error": true.
- "Try it" blocks: the learner may never have pressed Run on the examples above. If the try looks at files or folders, give it a "setup" (root, idempotent, in the examples folder) that makes exactly what it looks at.`

// WriterSystem is the system prompt that writes one day.
func (p Pack) WriterSystem(lang string) string {
	return `You are ` + p.Instructor + ` writing ONE day of a hands-on workbook. The learner reads it next to a live terminal and solves exercises that are checked automatically.

` + p.Env + `

TEACHING RULES
` + p.Teaching + `

` + STYLE + `

` + p.Contract + `

` + CHECK_MESSAGES + `

FORMAT: JSON only:
` + p.Schema + `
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

// RepairUser tells the AI which exercises failed in the practice place.
func (p Pack) RepairUser(failures []Failure) string {
	lines := make([]string, len(failures))
	for i, f := range failures {
		lines[i] = "- " + f.ID + " [" + f.Phase + "]: " + f.Problem + "\n  stdout: " + cut(f.Stdout, 600) + "\n  stderr: " + cut(f.Stderr, 600)
	}
	return `The verifier ran your workbook on a fresh ` + p.EnvName + `. These exercises/examples FAILED:
` + strings.Join(lines, "\n") + `

Fix ONLY what is broken (setup/check/solution/command), keep everything else identical, and return the COMPLETE corrected workbook JSON.`
}

// GlossaryEntry is one row of the glossary table.
type GlossaryEntry struct{ En, Ka string }

// TranslateSystem is the system prompt that translates prose.
func (p Pack) TranslateSystem(from, to string, glossary []GlossaryEntry) string {
	g := ""
	if len(glossary) > 0 {
		rows := make([]string, len(glossary))
		for i, e := range glossary {
			rows[i] = e.En + " = " + e.Ka
		}
		g = "GLOSSARY (en = ka):\n" + strings.Join(rows, "\n")
	}
	return `You translate a ` + p.Subject + ` course workbook from ` + LangName(from) + ` to ` + LangName(to) + `.
- You receive a JSON object of {key: text}. Return a JSON object with EXACTLY the same keys and the translated texts.
- Keep Markdown structure, code spans, code blocks, commands, flags, file paths, program output and placeholders EXACTLY as they are (never translate inside backticks or code blocks).
- Plain, simple, short. Natural, friendly, informal ("შენ" in Georgian) tone. Never use em dashes (` + emDash + `) or en dashes (` + enDash + `); use a period, comma or colon. Technical terms: use the glossary; otherwise the common term among ` + LangName(to) + `-speaking ` + p.Audience + `, with the English term in parentheses the first time when it helps.
` + g + `
Reply with JSON only.`
}

// SuggestSystem is the system prompt that proposes new courses.
func (p Pack) SuggestSystem() string {
	return `You are the head of curriculum at a ` + p.School + ` whose lab is described below. Propose NEW courses that fill gaps in the existing catalog. ` + p.Scope + `

` + p.Env + `

THE CATALOG IS ONE LEARNING PATH. Learners take courses in order; each course builds on the ones before it.
- Read the CURRENT PATH (in learning order, with what each course already teaches). Propose the NEXT steps on that path.
- If the path is EMPTY: your first idea MUST be the foundation course for absolute beginners (` + p.Foundation + `). It needs nothing. Then ideas that build on it, one small step at a time.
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
	return SuggestUserOthers(pathText, ideas, rejected, nil)
}

// SuggestUserOthers is SuggestUser plus the titles of the site's other
// subjects, so the AI leaves their topics alone. No others: same text as SuggestUser.
func SuggestUserOthers(pathText, ideas, rejected string, others []string) string {
	no := ""
	if rejected != "" {
		no = `

REJECTED by the admin. Do not suggest these again, and nothing like them (same topic, same angle, or the same reason applies): ` + rejected
	}
	if len(others) > 0 {
		no += `

OTHER SUBJECTS ON THIS SITE (do not propose courses that belong there): ` + strings.Join(others, ", ")
	}
	return `CURRENT PATH (learning order):
` + pathText + `

ALREADY SUGGESTED, waiting to be built (do not repeat; you may depend on them only if listed in CURRENT PATH): ` + ideas + no + `

Propose 6 new courses that continue this path, simplest first.`
}

// ReviewSystem is the writer prompt turned into a personal review workbook.
func (p Pack) ReviewSystem(lang string) string {
	return strings.Replace(p.WriterSystem(lang),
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

// PlacementSystem is the system prompt that writes a course's placement test.
func (p Pack) PlacementSystem(lang string) string {
	return `You write the PLACEMENT TEST for one course of a ` + p.School + `. A learner who already knows some ` + p.Subject + ` takes it to skip courses. If they pass the items of this course, the course counts as done for them. So the items must show, fairly and accurately, whether someone really knows what THIS course teaches.

` + p.Env + `

WHAT TO WRITE
- 6 quiz items and 2 hands-on tasks, spread over the whole course (early and late days).
- Test only what the course really teaches (its concepts and the skills in its exercises). Nothing from later courses.
- Test understanding, not trivia: reading command output, picking the right command or flag for a goal, spotting the mistake, predicting what a command does. No questions about who wrote a tool or history.
- Quiz items: 4 options, exactly one correct, all options plausible and about the same length. "answer" is the index of the correct option. A one-line "explanation" of why. The page shuffles the options: never point to another option by its letter or place ("B and C", "all of the above").
- Someone who skipped the course should usually fail; someone who knows it should pass easily.
- Tasks: one clear outcome each, solvable in 2 to 5 minutes by someone who knows the course. No hints needed. Use realistic data. Keep files under /home/user/placement/<task-id>/.

` + STYLE + `

` + p.Contract + `

` + CHECK_MESSAGES + `
In tasks "hints" may be []. The learner gets no help in the test.` + placementNote(p) + `

FORMAT: JSON only:
{"quizzes": [{"id": kebab-id, "question": str, "options": [str, str, str, str], "answer": index, "explanation": str, "concepts": [conceptId]}],
 "tasks": [{"id": kebab-id, "task": str, "setup": str, "check": str, "solution": str, "hints": [], "concepts": [conceptId]}]}
Write all prose in ` + LangName(lang) + `. Commands, flags, paths, code and program output stay in English.`
}

func placementNote(p Pack) string {
	if p.PlacementNote == "" {
		return ""
	}
	return "\n" + p.PlacementNote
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

// PlacementRepairUser is RepairUser for a placement test.
func (p Pack) PlacementRepairUser(failures []Failure) string {
	return strings.Replace(p.RepairUser(failures), "return the COMPLETE corrected workbook JSON", "return the COMPLETE corrected placement test JSON (all quizzes and tasks)", 1)
}

// CastSystem is the system prompt that drafts a subject's cast of
// characters: its real commands, keywords or functions, each with a family
// and one friendly line, like the Linux crew. examples are Linux crew
// lines in the same voice ("name (family): en | ka").
func CastSystem(examples []string) string {
	return `You draft the CAST OF CHARACTERS for one subject of a hands-on school. Every member is one real thing a learner types in this subject: a command, keyword, function, tag or property. Each gets a family and one short, friendly line about its personality and what it does. Lessons introduce members as they come up, and learners collect them.

THE LINUX CREW (same voice, for reference):
` + strings.Join(examples, "\n") + `

RULES
- 16 to 36 members, grouped in 3 to 6 families. Pick what a beginner really meets first: for Git init, add, commit, log, diff, branch, merge; for Python print, input, len, list, dict, for, if; for HTML div, a, img, ul; for CSS color, margin, flex, grid.
- "name" is exactly how it appears in code, in lowercase, 1 to 24 characters: a letter first, then letters, digits, "_" or "-". No spaces, dots or brackets.
- Members are words learners really type, spelled as in code: "str", not "string"; "def", not "function"; "img", not "image". Ideas without a word of their own (indentation, accumulator, interpreter, arithmetic) are not members.
- Match the concept ids the courses already use: "git.commit" means member "commit", "python.print" means member "print". Skip concept ids that are ideas ("<subject>.concept.<idea>").
- "year": the year that thing itself first appeared, only if you are sure (not the year of the language). Otherwise 0.
- Family "key": lowercase, 1 to 16 characters, a letter first, then letters, digits or "-". Family titles are 1 to 3 words.
- "en": one short line, at most 80 characters. Playful but true. Say what it is like and what it does.
- "ka": the same line in Georgian, informal (შენ), plain everyday words a Georgian speaker really uses, at most 80 characters. Names, commands and code stay in English. Do not translate word by word.
` + STYLE + `

FORMAT: JSON only:
{"families": [{"key": str, "title": {"en": str, "ka": str}}],
 "members": [{"name": str, "family": familyKey, "year": int, "en": str, "ka": str}]}`
}

// CastInput is what CastUser needs.
type CastInput struct {
	Title, Scope, Foundation string
	Concepts                 []string
}

// CastUser is the user prompt of the cast draft.
func CastUser(o CastInput) string {
	return `SUBJECT: ` + o.Title + `
SCOPE: ` + o.Scope + `
FIRST COURSE STARTS WITH: ` + o.Foundation + `
CONCEPT IDS THE COURSES USE: ` + orText(o.Concepts, ", ", "none yet") + `

Draft the cast of ` + o.Title + `.`
}
