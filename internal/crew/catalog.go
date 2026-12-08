// Package crew turns commands into characters: each one has a family
// colour, a face drawn from its name, a year (when we are sure of it) and
// one line about what it is like. Lessons introduce them; the profile is
// the roster.
package crew

import (
	"regexp"
	"slices"
	"sort"
	"strings"
)

// Families and their ribbon colours.
var Families = map[string]string{
	"files":   "#3dd6c6",
	"text":    "#ff6fae",
	"nav":     "#ffb547",
	"system":  "#a98bff",
	"users":   "#ff8a4c",
	"network": "#5aa8ff",
	"help":    "#c6f36b",
}

// FamilyOrder is the roster order.
var FamilyOrder = []string{"nav", "files", "text", "users", "system", "network", "help"}

type Member struct {
	Name    string // what learners see: "ls", "commit", "print"
	Family  string
	Year    int // 0 when unsure
	Line    map[string]string
	Subject string // "" for the Linux crew
	Colour  string // family colour for a subject cast
	Hidden  bool   // an admin took it off stage (subject casts only)
}

// Key is how the member is stored (crew_met, badges, profiles): the bare
// name for the Linux crew, "subject:name" for a subject cast.
func (m Member) Key() string {
	if m.Subject == "" || m.Subject == Linux {
		return m.Name
	}
	return m.Subject + ":" + m.Name
}

func (m Member) Color() string {
	if m.Colour != "" {
		return m.Colour
	}
	if c, ok := Families[m.Family]; ok {
		return c
	}
	return Families["system"]
}

// Bio is the one line in lang (English when missing).
func (m Member) Bio(lang string) string {
	if s := m.Line[lang]; s != "" {
		return s
	}
	return m.Line["en"]
}

func m(name, fam string, year int, en, ka string) Member {
	return Member{Name: name, Family: fam, Year: year, Line: map[string]string{"en": en, "ka": ka}}
}

var catalog = map[string]Member{}

func init() {
	for _, c := range []Member{
		m("pwd", "nav", 1974, "Always knows where you are. Never gets lost.", "ყოველთვის იცის, სად ხარ. არასდროს იკარგება."),
		m("cd", "nav", 1971, "Takes you anywhere. Type cd alone to go home.", "სადაც გინდა, იქ წაგიყვანს. მარტო cd სახლში გაბრუნებს."),
		m("ls", "nav", 1971, "Shows what is in a folder. Talks more with -l.", "გაჩვენებს, რა დევს საქაღალდეში. -l-ით მეტს ყვება."),
		m("tree", "nav", 0, "Draws the whole folder like a family tree.", "მთელ საქაღალდეს გენეალოგიურ ხესავით ხატავს."),
		m("find", "nav", 1974, "Searches every corner. Patient and very exact.", "ყველა კუთხეს ჩხრეკს. მომთმენი და ზუსტია."),
		m("locate", "nav", 0, "Fast, because it reads from its own notebook.", "სწრაფია, რადგან საკუთარი რვეულიდან კითხულობს."),
		m("which", "nav", 0, "Tells you which program a name really runs.", "გეტყვის, რომელ პროგრამას უშვებს ეს სახელი."),

		m("touch", "files", 1979, "Makes an empty file, or wakes up an old one.", "ცარიელ ფაილს ქმნის ან ძველს აღვიძებს."),
		m("mkdir", "files", 1971, "Builds folders. With -p it builds the whole road.", "საქაღალდეებს აშენებს. -p-ით მთელ გზას."),
		m("rmdir", "files", 1971, "Removes a folder, but only an empty one.", "საქაღალდეს შლის, ოღონდ მხოლოდ ცარიელს."),
		m("cp", "files", 1971, "Makes copies. Use -r for whole folders.", "ასლებს აკეთებს. მთელი საქაღალდისთვის -r."),
		m("mv", "files", 1971, "Moves and renames. Same job, really.", "გადააქვს და არქმევს სახელს. სინამდვილეში ერთი საქმეა."),
		m("rm", "files", 1971, "Deletes for good. There is no trash can.", "სამუდამოდ შლის. ნაგვის ყუთი არ არსებობს."),
		m("ln", "files", 1971, "Makes shortcuts. -s makes the soft kind.", "მალსახმობებს ქმნის. -s რბილს აკეთებს."),
		m("chmod", "files", 1971, "Decides who may read, write and run.", "წყვეტს, ვის შეუძლია წაკითხვა, ჩაწერა და გაშვება."),
		m("chown", "files", 1971, "Hands a file to a new owner.", "ფაილს ახალ მფლობელს გადასცემს."),
		m("stat", "files", 0, "Knows every detail of a file, even its times.", "ფაილის ყველა დეტალი იცის, დროებიც კი."),
		m("file", "files", 1973, "Looks inside and tells you what it really is.", "შიგნით იხედება და გეტყვის, რა არის სინამდვილეში."),
		m("tar", "files", 1979, "Packs many files into one box.", "ბევრ ფაილს ერთ ყუთში ალაგებს."),
		m("gzip", "files", 1992, "Squeezes files small. gunzip lets them out.", "ფაილებს კუმშავს. gunzip ისევ ხსნის."),
		m("du", "files", 1971, "Weighs folders. -h says it in human sizes.", "საქაღალდეებს წონის. -h ადამიანურად გეტყვის."),
		m("df", "files", 1973, "Tells you how full each disk is.", "გეტყვის, რამდენად სავსეა თითო დისკი."),
		m("mount", "files", 1971, "Plugs a disk into a folder.", "დისკს საქაღალდეზე აერთებს."),

		m("cat", "text", 1971, "Prints files. Joins them too, hence the name.", "ფაილებს ბეჭდავს. აერთებს კიდეც, აქედანაა სახელი."),
		m("echo", "text", 1971, "Says back whatever you tell it.", "რასაც ეტყვი, იმას გიმეორებს."),
		m("less", "text", 1983, "Lets you scroll a long file. q to leave.", "გრძელ ფაილს გაფურცლავს. გასასვლელად q."),
		m("head", "text", 0, "Reads only the start. Ten lines by default.", "მხოლოდ დასაწყისს კითხულობს. ჩვეულებრივ ათ ხაზს."),
		m("tail", "text", 0, "Reads the end. With -f it keeps watching.", "ბოლოს კითხულობს. -f-ით არ ჩერდება და აკვირდება."),
		m("grep", "text", 1973, "Finds lines that match. Sharp eyes.", "ეძებს შესაბამის ხაზებს. მახვილი თვალი აქვს."),
		m("sed", "text", 1974, "Edits text as it flows past.", "ტექსტს არედაქტირებს, სანამ ის გადის."),
		m("awk", "text", 1977, "Thinks in columns. A small language of its own.", "სვეტებით ფიქრობს. საკუთარი პატარა ენაა."),
		m("sort", "text", 1971, "Puts lines in order. -n for numbers.", "ხაზებს ალაგებს. რიცხვებისთვის -n."),
		m("uniq", "text", 1973, "Drops repeated lines. Sort first.", "განმეორებულ ხაზებს აშორებს. ჯერ დაალაგე."),
		m("wc", "text", 1971, "Counts lines, words and bytes.", "ითვლის ხაზებს, სიტყვებს და ბაიტებს."),
		m("cut", "text", 0, "Takes just the columns you ask for.", "მხოლოდ იმ სვეტებს იღებს, რასაც სთხოვ."),
		m("tr", "text", 1973, "Swaps one set of letters for another.", "ერთ ასოებს მეორეებით ცვლის."),
		m("diff", "text", 1974, "Spots what changed between two files.", "ორ ფაილს შორის ცვლილებას პოულობს."),
		m("tee", "text", 0, "Writes to a file and the screen at once.", "ერთდროულად წერს ფაილში და ეკრანზე."),
		m("xargs", "text", 0, "Turns lines into arguments for another command.", "ხაზებს სხვა ბრძანების არგუმენტებად აქცევს."),
		m("vi", "text", 1976, "The editor on every machine. Esc, then :wq.", "რედაქტორი ყველა მანქანაზე. Esc, მერე :wq."),
		m("vim", "text", 1991, "vi with more tricks. Same keys.", "vi მეტი ხრიკით. იგივე ღილაკები."),
		m("nano", "text", 1999, "The friendly editor. Help is at the bottom.", "მეგობრული რედაქტორი. დახმარება ქვემოთაა."),

		m("whoami", "users", 0, "Says your name. Short and honest.", "შენს სახელს გეტყვის. მოკლედ და პატიოსნად."),
		m("id", "users", 0, "Shows your number and your groups.", "გაჩვენებს შენს ნომერს და ჯგუფებს."),
		m("who", "users", 1971, "Lists who is signed in right now.", "ჩამოთვლის, ვინ არის ახლა შესული."),
		m("su", "users", 1971, "Becomes another user. Needs their password.", "სხვა მომხმარებლად იქცევა. მისი პაროლი სჭირდება."),
		m("sudo", "users", 1980, "Runs one command as root. Use with care.", "ერთ ბრძანებას root-ად უშვებს. ფრთხილად."),
		m("useradd", "users", 0, "Adds a new person to the machine.", "მანქანას ახალ ადამიანს ამატებს."),
		m("usermod", "users", 0, "Changes a user. -aG adds a group.", "მომხმარებელს ცვლის. -aG ჯგუფს ამატებს."),
		m("userdel", "users", 0, "Removes a user. -r takes the home too.", "მომხმარებელს შლის. -r სახლსაც წაიღებს."),
		m("groupadd", "users", 0, "Starts a new group.", "ახალ ჯგუფს ქმნის."),
		m("passwd", "users", 1971, "Sets or changes a password.", "პაროლს აყენებს ან ცვლის."),

		m("ps", "system", 1973, "Takes a photo of running programs.", "გაშვებულ პროგრამებს ფოტოს უღებს."),
		m("top", "system", 1984, "A live view of what keeps the CPU busy.", "ცოცხლად გაჩვენებს, რა ტვირთავს პროცესორს."),
		m("kill", "system", 1973, "Sends a signal. Not always a deadly one.", "სიგნალს აგზავნის. ყოველთვის სასიკვდილოს არა."),
		m("jobs", "system", 0, "Lists what this shell runs in the back.", "ჩამოთვლის, რას უშვებს ეს შელი ფონზე."),
		m("crontab", "system", 0, "Keeps a schedule. Runs jobs on time.", "განრიგს ინახავს. საქმეებს დროზე უშვებს."),
		m("at", "system", 0, "Runs a job once, at the time you say.", "საქმეს ერთხელ უშვებს, შენს მითითებულ დროს."),
		m("date", "system", 1971, "Knows the time. Formats it any way you like.", "დრო იცის. როგორც გინდა, ისე დაწერს."),
		m("uname", "system", 0, "Tells you about the kernel.", "კერნელზე გიამბობს."),
		m("free", "system", 0, "Shows how much memory is left.", "გაჩვენებს, რამდენი მეხსიერება დარჩა."),
		m("dnf", "system", 2015, "Installs and updates software on Rocky.", "Rocky-ზე პროგრამებს აყენებს და აახლებს."),
		m("rpm", "system", 1997, "Knows every package already installed.", "ყველა დაყენებული პაკეტი იცის."),
		m("bash", "system", 1989, "The shell itself. Reads what you type.", "თავად შელი. კითხულობს, რასაც წერ."),
		m("export", "system", 0, "Shares a variable with child programs.", "ცვლადს შვილ პროგრამებს უზიარებს."),
		m("history", "system", 0, "Remembers what you typed before.", "ახსოვს, რაც ადრე აკრიფე."),
		m("alias", "system", 0, "Gives a long command a short name.", "გრძელ ბრძანებას მოკლე სახელს არქმევს."),
		m("lsblk", "system", 0, "Draws your disks and their parts.", "შენს დისკებს და მათ ნაწილებს ხატავს."),
		m("fdisk", "system", 0, "Cuts a disk into partitions.", "დისკს დანაყოფებად ჭრის."),
		m("mkfs", "system", 0, "Puts a fresh filesystem on a partition.", "დანაყოფზე ახალ ფაილურ სისტემას აყენებს."),

		m("ping", "network", 1983, "Knocks on a machine to see if it answers.", "მანქანას აკაკუნებს, პასუხობს თუ არა."),
		m("ssh", "network", 1995, "Opens a safe shell on another machine.", "სხვა მანქანაზე უსაფრთხო შელს ხსნის."),
		m("scp", "network", 0, "Copies files over ssh.", "ფაილებს ssh-ით აკოპირებს."),
		m("curl", "network", 1998, "Talks to web servers and prints the reply.", "ვებ სერვერებს ესაუბრება და პასუხს ბეჭდავს."),
		m("nc", "network", 1995, "Opens a raw line to any port.", "ნებისმიერ პორტთან უბრალო ხაზს ხსნის."),
		m("ip", "network", 0, "Shows addresses and routes.", "მისამართებს და მარშრუტებს გაჩვენებს."),
		m("ss", "network", 0, "Lists open ports and connections.", "ღია პორტებს და კავშირებს ჩამოთვლის."),

		m("man", "help", 1971, "The manual. Every command has a page.", "სახელმძღვანელო. ყველა ბრძანებას აქვს გვერდი."),
		m("help", "help", 0, "Explains the shell's own built-in commands.", "შელის ჩაშენებულ ბრძანებებს ხსნის."),
		m("whatis", "help", 0, "One line about any command.", "ერთი ხაზი ნებისმიერ ბრძანებაზე."),
		m("type", "help", 0, "Says what kind of thing a name is.", "გეტყვის, რა სახის არის ეს სახელი."),
		m("clear", "help", 0, "Wipes the screen clean. Ctrl+L too.", "ეკრანს წმენდს. Ctrl+L-იც იგივეს აკეთებს."),
	} {
		catalog[c.Name] = c
	}
}

// Get is the member for a key (see Member.Key). Unknown Linux commands
// still get a face, in the system family, with no line.
func Get(key string) Member {
	if c, ok := catalog[key]; ok {
		return c
	}
	if sub, name, ok := strings.Cut(key, ":"); ok {
		if c, ok := casts().byKey[key]; ok {
			return c
		}
		return Member{Name: name, Subject: sub, Family: "other", Colour: "#9a9aa6"}
	}
	return Member{Name: key, Family: guessFamily(key)}
}

// Known says whether the key is a member on stage: in the Linux catalog or
// in a subject cast and not hidden.
func Known(key string) bool {
	if _, ok := catalog[key]; ok {
		return true
	}
	c, ok := casts().byKey[key]
	return ok && !c.Hidden
}

func guessFamily(name string) string {
	switch {
	case strings.HasPrefix(name, "mkfs") || strings.HasPrefix(name, "system"):
		return "system"
	case strings.HasPrefix(name, "user") || strings.HasPrefix(name, "group"):
		return "users"
	}
	return "system"
}

// All Linux crew members in roster order.
func All() []Member {
	out := make([]Member, 0, len(catalog))
	for _, c := range catalog {
		out = append(out, c)
	}
	fam := map[string]int{}
	for i, f := range FamilyOrder {
		fam[f] = i
	}
	sort.Slice(out, func(i, j int) bool {
		if fam[out[i].Family] != fam[out[j].Family] {
			return fam[out[i].Family] < fam[out[j].Family]
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// Shelf mixes the families, so a row of faces shows every colour.
func Shelf() []Member {
	by := map[string][]Member{}
	for _, c := range All() {
		by[c.Family] = append(by[c.Family], c)
	}
	var out []Member
	for i := 0; len(out) < len(catalog); i++ {
		for _, f := range FamilyOrder {
			if i < len(by[f]) {
				out = append(out, by[f][i])
			}
		}
	}
	return out
}

var wordRe = regexp.MustCompile(`^[a-z][a-z0-9_.+-]*$`)

// FromCommand is the commands a shell line uses, in order: the first word
// of each pipe or && part, skipping sudo, env assignments and builtins
// that are noise.
func FromCommand(line string) []string {
	var out []string
	seen := map[string]bool{}
	for _, part := range splitLine(line) {
		f := strings.Fields(part)
		for len(f) > 0 && (f[0] == "sudo" || strings.Contains(f[0], "=") || f[0] == "time" || f[0] == "!" || f[0] == "(" || f[0] == "{") {
			if f[0] == "sudo" && !seen["sudo"] {
				seen["sudo"] = true
				out = append(out, "sudo")
			}
			f = f[1:]
		}
		if len(f) == 0 {
			continue
		}
		w := strings.TrimLeft(f[0], "({")
		if w == "gunzip" {
			w = "gzip"
		}
		if strings.HasPrefix(w, "mkfs.") {
			w = "mkfs"
		}
		if !wordRe.MatchString(w) || seen[w] || noise[w] {
			continue
		}
		seen[w] = true
		out = append(out, w)
	}
	return out
}

var noise = map[string]bool{"if": true, "then": true, "else": true, "fi": true, "for": true, "do": true, "done": true, "while": true, "true": true, "false": true, "test": true, "exit": true, "set": true, "local": true, "return": true, "read": true}

func splitLine(s string) []string {
	r := strings.NewReplacer("&&", "\n", "||", "\n", "|", "\n", ";", "\n", "$(", "\n", "`", "\n")
	return strings.Split(r.Replace(s), "\n")
}

// FromConcepts picks command names from concept ids like cmd.ls.
func FromConcepts(ids []string) []string {
	var out []string
	for _, c := range ids {
		n, ok := strings.CutPrefix(c, "cmd.")
		if !ok {
			continue
		}
		n, _, _ = strings.Cut(n, ".") // cmd.ls.flag.l -> ls
		if Known(n) && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}
