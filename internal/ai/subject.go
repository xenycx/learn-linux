package ai

// Subject draft: the admin types one line ("Git", "SQL with sqlite3") and
// the AI drafts every field of a new subject, plus a practice plan that
// names the lab tools it would use and the ones the lab does not have.
// One synchronous call (about $0.005), no job.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/xenycx/learn-linux/internal/learn"
)

// labTool is a tool the lab may have, with a short note for the AI.
type labTool struct{ Name, Note string }

// subjectToolCandidates are tools worth naming to the subject drafter. Only
// the ones the image really has (manifest.json) reach the prompt.
var subjectToolCandidates = []labTool{
	{"python3", "Python 3.9, standard library only (no numpy, no pip installs)"},
	{"sqlite3", "SQLite command line, SQL on local database files"},
	{"git", "Git command line, local repos only"},
	{"bc", "calculator with any precision, has a math library (bc -l)"},
	{"dc", "stack calculator"},
	{"awk", "gawk, text and number processing"},
	{"perl", "Perl 5 with core modules"},
	{"jq", "JSON query tool"},
	{"sed", "stream editor"},
	{"grep", "text search with regular expressions"},
	{"make", "GNU make"},
	{"vim", "text editor"},
	{"nano", "simple text editor"},
	{"tmux", "terminal multiplexer"},
	{"curl", "HTTP client, loopback only"},
	{"openssl", "crypto and certificates"},
	{"xmllint", "XML checker"},
	{"ssh", "ssh to localhost"},
	{"nc", "netcat, loopback only"},
	{"tar", "archives"},
	{"rsync", "file sync"},
}

// SubjectLabTools are the candidate tools the image has.
var SubjectLabTools = func() []labTool {
	have := map[string]bool{}
	for _, c := range manifest.Commands {
		have[c] = true
	}
	var out []labTool
	for _, t := range subjectToolCandidates {
		if have[t.Name] {
			out = append(out, t)
		}
	}
	return out
}()

// labNotHave is what people often expect and the lab lacks.
const labNotHave = `no C or C++ compiler, no Java, no Node.js, no Go, no Rust, no R, no Octave, no other databases (Postgres, MySQL), no graphics or plotting tools, no GUI, no web browser, no internet (pip and npm cannot install anything), no systemd`

// SubjectDraftSystem is the system prompt of the subject drafter.
func SubjectDraftSystem(accents []string) string {
	var tools []string
	for _, t := range SubjectLabTools {
		tools = append(tools, "- "+t.Name+": "+t.Note)
	}
	return `You set up a new SUBJECT for a hands-on school. A subject is one learning path (like Linux or Git) with many courses that an AI writes later. The admin gives one line about what learners should learn. You draft every field.

PRACTICE: every exercise runs in one machine, a Rocky Linux 9 terminal in the browser (bash, no root needed for most things). Tools it has that matter for subjects:
` + strings.Join(tools, "\n") + `
- plus the usual Linux shell commands (ls, cat, sort, cut, find, ...)
It does NOT have: ` + labNotHave + `.

RULES
- "id": the URL name. Lowercase a to z, 0 to 9 and "-", 2 to 24 characters, a letter first. Short: "git", "sql", "math", "python".
- "title": 1 to 4 words, at most 40 characters. "tagline": one line, at most 90 characters. "summary": 2 or 3 short sentences, at most 400 characters, says what learners can do at the end.
- Each of title, tagline and summary in English ("en") and Georgian ("ka"). Georgian is informal (შენ), plain everyday words a Georgian speaker really uses. Do not translate word by word. Commands, code and tool names stay in English.
- "accent": one of ` + strings.Join(accents, ", ") + `. Pick one that fits the mood.
- "glyph": 1 to 3 characters that stand for the subject in a mono font, like ">_" for Linux, "git" for Git, "fx" for math, "py" for Python, "{}" for JSON. ASCII only.
- "pack": "git" only if the subject is Git itself, else "generic".
- "scope" (English, the course planner reads it): what the subject covers, from the first steps to advanced, as one paragraph listing topics, and what it leaves out. Name the lab tools the courses use.
- "foundation" (English): the first course of an empty path, in the form: "course name": topic, topic, topic. It assumes nothing.
- "tools": the lab tools from the list above that courses would use, each with one short line on what for. Only names from the list.
- "missing": things the subject really needs that the lab does not have (for example a graphing tool for math, a browser for web design, a compiler for C). For each, say the nearest thing the lab can do instead. Empty list when nothing is missing. Be honest: if most of the subject cannot run here, say so.
- "note": one or two short English sentences for the admin: how practice works in this lab for this subject, and the main limit if any.
` + STYLE + `

FORMAT: JSON only:
{"id": str, "title": {"en": str, "ka": str}, "tagline": {"en": str, "ka": str}, "summary": {"en": str, "ka": str},
 "accent": str, "glyph": str, "pack": "generic"|"git", "scope": str, "foundation": str,
 "tools": [{"name": str, "use": str}], "missing": [{"need": str, "instead": str}], "note": str}`
}

// SubjectDraftUser is the user prompt of the subject drafter.
func SubjectDraftUser(topic string, taken []string) string {
	return `WHAT LEARNERS SHOULD LEARN: ` + topic + `
IDS ALREADY TAKEN (do not use): ` + orText(taken, ", ", "none") + `

Draft the subject.`
}

// SubjectDraft is the AI's draft, tidied.
type SubjectDraft struct {
	ID         string
	Title      learn.I18n
	Tagline    learn.I18n
	Summary    learn.I18n
	Accent     string
	Glyph      string
	Pack       string
	Scope      string
	Foundation string
	Tools      []DraftTool
	Missing    []DraftMissing
	Note       string
}

type DraftTool struct{ Name, Use string }
type DraftMissing struct{ Need, Instead string }

type subjectDraftJSON struct {
	ID         string            `json:"id"`
	Title      map[string]string `json:"title"`
	Tagline    map[string]string `json:"tagline"`
	Summary    map[string]string `json:"summary"`
	Accent     string            `json:"accent"`
	Glyph      string            `json:"glyph"`
	Pack       string            `json:"pack"`
	Scope      string            `json:"scope"`
	Foundation string            `json:"foundation"`
	Tools      []struct {
		Name string `json:"name"`
		Use  string `json:"use"`
	} `json:"tools"`
	Missing []struct {
		Need    string `json:"need"`
		Instead string `json:"instead"`
	} `json:"missing"`
	Note string `json:"note"`
}

var slugBad = regexp.MustCompile(`[^a-z0-9]+`)

// Slug makes a subject id from any text ("" when nothing usable is left).
func Slug(s string) string {
	s = strings.Trim(slugBad.ReplaceAllString(strings.ToLower(s), "-"), "-")
	for s != "" && (s[0] < 'a' || s[0] > 'z') {
		s = s[1:]
	}
	if len(s) > 24 {
		s = strings.TrimRight(s[:24], "-")
	}
	return s
}

// prose tidies one field: no long dashes, one line, at most n characters.
func prose(s string, n int) string {
	s = strings.Join(strings.Fields(undash(s)), " ")
	if utf8.RuneCountInString(s) > n {
		r := []rune(s)
		s = strings.TrimSpace(string(r[:n]))
	}
	return s
}

// ParseSubjectDraft reads the AI's draft and fixes what it can: bad ids,
// accents, glyphs and packs get safe values, long text is cut, and tools
// the lab does not have move to "missing". It fails only on bad JSON.
func ParseSubjectDraft(raw []byte, topic string, accents []string) (*SubjectDraft, error) {
	var in subjectDraftJSON
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, fmt.Errorf("not valid JSON: %v", err)
	}
	d := &SubjectDraft{Title: learn.I18n{}, Tagline: learn.I18n{}, Summary: learn.I18n{}}
	for _, l := range []string{"en", "ka"} {
		if v := prose(in.Title[l], 60); v != "" {
			d.Title[l] = v
		}
		if v := prose(in.Tagline[l], 160); v != "" {
			d.Tagline[l] = v
		}
		if v := prose(in.Summary[l], 1200); v != "" {
			d.Summary[l] = v
		}
	}
	if d.Title["en"] == "" {
		d.Title["en"] = prose(topic, 60)
	}
	d.ID = Slug(in.ID)
	if !learn.ValidSubjectID(d.ID) {
		d.ID = Slug(d.Title["en"])
	}
	if !learn.ValidSubjectID(d.ID) {
		d.ID = "subject"
	}
	d.Accent = strings.ToLower(strings.TrimSpace(in.Accent))
	if !oneOfStr(d.Accent, accents) && len(accents) > 0 {
		h := fnv.New32a()
		h.Write([]byte(d.ID))
		d.Accent = accents[int(h.Sum32()%uint32(len(accents)))]
	}
	g := strings.TrimSpace(in.Glyph)
	ascii := g != ""
	for _, r := range g {
		if r < 0x21 || r > 0x7e {
			ascii = false
		}
	}
	if !ascii || utf8.RuneCountInString(g) > 3 {
		g = d.ID
		if len(g) > 2 {
			g = g[:2]
		}
	}
	d.Glyph = g
	d.Pack = "generic"
	if in.Pack == "git" && strings.Contains(strings.ToLower(d.Title["en"]+" "+d.ID), "git") {
		d.Pack = "git"
	}
	d.Scope = strings.TrimSpace(undash(in.Scope))
	if len(d.Scope) > 4000 {
		d.Scope = d.Scope[:4000]
	}
	d.Foundation = strings.TrimSpace(undash(in.Foundation))
	if len(d.Foundation) > 4000 {
		d.Foundation = d.Foundation[:4000]
	}
	have := map[string]bool{}
	for _, t := range SubjectLabTools {
		have[t.Name] = true
	}
	seen := map[string]bool{}
	for _, t := range in.Tools {
		name := strings.ToLower(strings.TrimSpace(t.Name))
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		if !have[name] {
			d.Missing = append(d.Missing, DraftMissing{Need: name, Instead: "not in the lab; the AI named it as a tool"})
			continue
		}
		d.Tools = append(d.Tools, DraftTool{Name: name, Use: prose(t.Use, 120)})
	}
	for _, m := range in.Missing {
		if need := prose(m.Need, 120); need != "" {
			d.Missing = append(d.Missing, DraftMissing{Need: need, Instead: prose(m.Instead, 200)})
		}
	}
	d.Note = prose(in.Note, 400)
	return d, nil
}

func oneOfStr(v string, list []string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// PracticeNote is the draft's practice plan as one plain text, kept with
// the subject so the edit page can show it later.
func (d *SubjectDraft) PracticeNote() string {
	var b strings.Builder
	if d.Note != "" {
		b.WriteString(d.Note)
	}
	if len(d.Tools) > 0 {
		names := make([]string, len(d.Tools))
		for i, t := range d.Tools {
			names[i] = t.Name
		}
		if b.Len() > 0 {
			b.WriteString("\n")
		}
		b.WriteString("Lab tools: " + strings.Join(names, ", ") + ".")
	}
	for _, m := range d.Missing {
		if b.Len() > 0 {
			b.WriteString("\n")
		}
		b.WriteString("Not in the lab: " + m.Need)
		if m.Instead != "" {
			b.WriteString(". Instead: " + strings.TrimRight(m.Instead, ". "))
		}
		b.WriteString(".")
	}
	return b.String()
}

// DraftSubject asks the AI once for a new subject's fields.
func (d Deps) DraftSubject(ctx context.Context, topic string, taken, accents []string) (*SubjectDraft, error) {
	if d.AI == nil {
		return nil, errors.New("the AI is not set up on this server")
	}
	topic = strings.TrimSpace(topic)
	if topic == "" {
		return nil, errors.New("say what learners should learn")
	}
	retries := 1
	raw, err := d.AI.ChatJSON(ctx, []Msg{
		{"system", SubjectDraftSystem(accents)},
		{"user", SubjectDraftUser(topic, taken)},
	}, Opts{Label: "subject draft", Purpose: "writer", MaxTokens: 16000, Retries: &retries})
	if err != nil {
		return nil, err
	}
	return ParseSubjectDraft(raw, topic, accents)
}
