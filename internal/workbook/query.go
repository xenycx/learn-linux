package workbook

// Query exercises: the learner writes one SELECT in the SQL window, the page
// saves it to a file and the check compares its rows with the rows of the
// right query. The AI only writes the right query; the scripts are built
// here, so they are always the same and always work.

import (
	"regexp"
	"slices"
	"strings"
)

// AnswerDir is where the page saves a learner's query, one file per exercise.
const AnswerDir = "$HOME/.sql"

// AnswerFile is the file of one exercise's answer.
func AnswerFile(id string) string { return AnswerDir + "/" + id + ".sql" }

var (
	lineComment = regexp.MustCompile(`--[^\n]*`)
	blockComm   = regexp.MustCompile(`(?s)/\*.*?\*/`)
	queryHead   = regexp.MustCompile(`(?i)^\(*\s*(select|with)\b`)
)

// CleanQuery trims space and any ";" or "/" at the end of a statement.
func CleanQuery(q string) string {
	q = strings.TrimSpace(q)
	for {
		t := strings.TrimSpace(strings.TrimRight(q, ";/"))
		if t == q {
			return q
		}
		q = t
	}
}

// IsQuery says if q is one SELECT or WITH statement.
func IsQuery(q string) bool {
	q = CleanQuery(q)
	bare := strings.TrimSpace(blockComm.ReplaceAllString(lineComment.ReplaceAllString(q, ""), ""))
	if !queryHead.MatchString(bare) {
		return false
	}
	// One statement: no ";" left outside quotes.
	in := false
	for _, r := range bare {
		switch {
		case r == '\'':
			in = !in
		case r == ';' && !in:
			return false
		}
	}
	return true
}

// FillQueries builds Check and Solution of every query exercise.
func (w *Workbook) FillQueries() {
	for _, e := range w.Exercises() {
		e.FillQuery()
	}
}

// FillQuery builds Check and Solution from Query. No Query: nothing changes.
func (s *Section) FillQuery() {
	if s.Type != "exercise" || strings.TrimSpace(s.Query) == "" {
		return
	}
	s.Query = CleanQuery(s.Query)
	if s.DB != "remote" {
		s.DB = ""
	}
	s.Check = QueryCheck(s.ID, s.Query, s.DB, s.Ordered)
	s.Solution = QuerySolution(s.ID, s.Query)
}

const sqlEOF = "__LL_RIGHT_SQL__"

// QuerySolution saves the right query as the answer, like the page does.
func QuerySolution(id, query string) string {
	return `mkdir -p "` + AnswerDir + `"
cat > "` + AnswerFile(id) + `" <<'` + sqlEOF + `'
` + CleanQuery(query) + `
` + sqlEOF + `
`
}

// QueryCheck runs the learner's saved query and the right one and compares
// the rows (values only: column names and aliases do not matter).
func QueryCheck(id, query, db string, ordered bool) string {
	if db != "remote" {
		db = "lab"
	}
	ord := "0"
	if ordered {
		ord = "1"
	}
	return `# Built by the site from the exercise's right query.
ans="` + AnswerFile(id) + `"
ordered=` + ord + `
[ -s "$ans" ] || { echo "Not yet: write your SELECT in the SQL window, then press Check."; exit 1; }
run() {
  d=$(mktemp -d) || return 2
  { echo "SET HEADING OFF FEEDBACK OFF PAGESIZE 0 VERIFY OFF TRIMSPOOL ON TRIMOUT ON LINESIZE 32767 TAB OFF SQLBLANKLINES ON DEFINE OFF"
    echo "SET MARKUP CSV ON"
    echo "WHENEVER SQLERROR EXIT FAILURE"
    printf '%s\n/\nEXIT\n' "$1"; } > "$d/q.sql"
  sqlplus -s -l "$ORA_USER/$ORA_PASS@` + db + `" @"$d/q.sql"
  rc=$?; rm -rf "$d"; return $rc
}
q=$(cat "$ans")
while :; do
  t="${q%"${q##*[![:space:]]}"}"; t="${t%;}"; t="${t%/}"
  [ "$t" = "$q" ] && break; q="$t"
done
head=$(printf '%s\n' "$q" | sed -e 's/--.*$//' | tr -s '[:space:]' ' ' | sed -e 's/^[ (]*//' | cut -c1-7 | tr '[:lower:]' '[:upper:]')
case "$head" in SELECT*|WITH\ *) ;; *) echo "Not yet: this task wants one SELECT query."; exit 1;; esac
got=$(run "$q") || { e=$(printf '%s\n' "$got" | grep -m1 -E 'ORA-|SP2-'); echo "Your query has an error: ${e:-it did not run}"; exit 1; }
want=$(run "$(cat <<'` + sqlEOF + `'
` + CleanQuery(query) + `
` + sqlEOF + `
)") || { echo "The checker could not run the right query. Press Reset and try again."; exit 1; }
[ "$got" = "$want" ] && exit 0
gs=$(printf '%s\n' "$got" | sort); ws=$(printf '%s\n' "$want" | sort)
if [ "$ordered" = 0 ] && [ "$gs" = "$ws" ]; then exit 0; fi
gn=$(printf '%s\n' "$got" | grep -c .); wn=$(printf '%s\n' "$want" | grep -c .)
if [ "$gs" = "$ws" ]; then echo "Almost: the rows are right, but not in the right order. Check ORDER BY."
elif [ "$gn" != "$wn" ]; then echo "Not yet: your query returns $gn rows, the task wants $wn."
else echo "Not yet: the number of rows is right ($wn), but the values differ. Check the columns and the filter."
fi
exit 1
`
}

var (
	plusSkip = regexp.MustCompile(`(?i)^\s*(SET|COL|COLUMN|TTI|TTITLE|BTI|BTITLE|BRE|BREAK|COMP|COMPUTE|CL|CLEAR|EXIT|QUIT|WHENEVER)\b`)
	plusKeep = regexp.MustCompile(`(?i)^\s*SET\s+(SERVEROUT|SERVEROUTPUT|DEFINE|ESCAPE|TIMING)\b`)
	spool    = regexp.MustCompile(`(?im)^\s*SPO(OL)?\b`)
	shellVar = regexp.MustCompile(`\$\w|\$\{`)
	heredoc  = regexp.MustCompile(`(?i)^sqlplus\b[^\n<]*?@(lab|remote)\b[^\n<]*<<-?\s*(['"]?)(\w+)['"]?[ \t]*$`)
)

// HeredocSQL is the SQL inside an example that is only one sqlplus heredoc,
// without the lines that only format sqlplus output (SET, COLUMN, EXIT ...).
// Learners see this, not the bash around it. Same rules as heredocSQL in
// web/js/sqlws.ts.
func HeredocSQL(cmd string) (db, sql string, ok bool) {
	lines := strings.Split(strings.TrimSpace(cmd), "\n")
	if len(lines) < 3 {
		return "", "", false
	}
	m := heredoc.FindStringSubmatch(strings.TrimSpace(lines[0]))
	if m == nil || strings.TrimSpace(lines[len(lines)-1]) != m[3] {
		return "", "", false
	}
	body := lines[1 : len(lines)-1]
	joined := strings.Join(body, "\n")
	if (m[2] == "" && shellVar.MatchString(joined)) || spool.MatchString(joined) {
		return "", "", false
	}
	var keep []string
	for _, l := range body {
		if plusSkip.MatchString(l) && !plusKeep.MatchString(l) {
			continue
		}
		keep = append(keep, l)
	}
	sql = strings.TrimSpace(strings.Join(keep, "\n"))
	if sql == "" {
		return "", "", false
	}
	return strings.ToLower(m[1]), sql, true
}

// Table is one table a query task reads, with its columns in setup order.
type Table struct {
	Name string
	Cols []string
}

var createTable = regexp.MustCompile(`(?i)\bcreate\s+(?:global\s+temporary\s+)?table\s+(?:if\s+not\s+exists\s+)?"?([a-z][a-z0-9_$#]*)"?\s*(\(|as\b)`)

// QueryTables lists the tables the setup creates that the right query reads,
// in the order the query names them. The page shows them next to the task, so
// the learner always knows where the rows are.
func QueryTables(query, setup string) []Table {
	q := strings.ToLower(blockComm.ReplaceAllString(lineComment.ReplaceAllString(query, ""), ""))
	made := map[string]Table{}
	for _, m := range createTable.FindAllStringSubmatchIndex(setup, -1) {
		name := strings.ToLower(setup[m[2]:m[3]])
		t := Table{Name: name}
		if strings.HasPrefix(setup[m[4]:m[5]], "(") {
			t.Cols = tableCols(setup[m[5]:])
		}
		made[name] = t
	}
	type hit struct {
		at int
		t  Table
	}
	var hits []hit
	for name, t := range made {
		re := regexp.MustCompile(`(^|[^a-z0-9_$#])` + regexp.QuoteMeta(name) + `($|[^a-z0-9_$#])`)
		if loc := re.FindStringIndex(q); loc != nil {
			hits = append(hits, hit{loc[0], t})
		}
	}
	for i := 1; i < len(hits); i++ {
		for j := i; j > 0 && hits[j].at < hits[j-1].at; j-- {
			hits[j], hits[j-1] = hits[j-1], hits[j]
		}
	}
	out := make([]Table, len(hits))
	for i, h := range hits {
		out[i] = h.t
	}
	return out
}

// tableCols reads column names from a CREATE TABLE body (the text after "(").
func tableCols(body string) []string {
	depth, start := 0, 0
	var items []string
	closed := false
	for i, r := range body {
		if closed {
			break
		}
		switch r {
		case '(':
			depth++
		case ')':
			if depth == 0 {
				items = append(items, body[start:i])
				closed = true
			}
			depth--
		case ',':
			if depth == 0 {
				items = append(items, body[start:i])
				start = i + 1
			}
		}
	}
	if !closed {
		return nil
	}
	var cols []string
	for _, it := range items {
		f := strings.Fields(it)
		if len(f) == 0 {
			continue
		}
		switch strings.ToUpper(f[0]) {
		case "CONSTRAINT", "PRIMARY", "FOREIGN", "UNIQUE", "CHECK":
			continue
		}
		cols = append(cols, strings.ToLower(strings.Trim(f[0], `"`)))
	}
	return cols
}

// Verdict is how a learner's rows compare with the right rows, the same
// rules as QueryCheck: unordered tasks accept any order.
type Verdict struct {
	OK   bool   `json:"ok"`
	Why  string `json:"why,omitempty"` // order, count, values
	Got  int    `json:"got"`
	Want int    `json:"want"`
}

// CompareRows compares two results, one line per row.
func CompareRows(got, want []string, ordered bool) Verdict {
	v := Verdict{Got: len(got), Want: len(want)}
	if slices.Equal(got, want) {
		v.OK = true
		return v
	}
	gs, ws := slices.Clone(got), slices.Clone(want)
	slices.Sort(gs)
	slices.Sort(ws)
	same := slices.Equal(gs, ws)
	switch {
	case same && !ordered:
		v.OK = true
	case same:
		v.Why = "order"
	case len(got) != len(want):
		v.Why = "count"
	default:
		v.Why = "values"
	}
	return v
}
