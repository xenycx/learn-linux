package web

import (
	"testing"

	"github.com/xenycx/learn-linux/internal/workbook"
)

func TestTryPrep(t *testing.T) {
	wb := &workbook.Workbook{Sections: []workbook.Section{
		{Type: "explain", Markdown: "x"},
		{Type: "example", Setup: "mk", Command: hd("CREATE TABLE t (n NUMBER);")},
		{Type: "example", Command: hd("SELECT * FROM nope;"), ExpectError: true},
		{Type: "example", Command: `sqlplus "$ORA_USER/$ORA_PASS@lab"`},
		{Type: "example", Command: hd("INSERT INTO t VALUES (1);")},
		{Type: "try", Prompt: "Run `SELECT * FROM ex_customers;` now"},
		{Type: "example", Command: "drop"},
		{Type: "try", Prompt: "look", Setup: "  own setup  "},
	}}
	want := "mk\n" + hd("CREATE TABLE t (n NUMBER);") + "\n" + hd("INSERT INTO t VALUES (1);")
	if s, replay := tryPrep(wb, 5); !replay || s != want {
		t.Errorf("replay: %q %v", s, replay)
	}
	if s, replay := tryPrep(wb, 7); replay || s != "own setup" {
		t.Errorf("own setup: %q %v", s, replay)
	}
	if q := trySQL(wb, 5); q != "SELECT * FROM ex_customers;" {
		t.Errorf("trySQL: %q", q)
	}
	// No query in the prompt: the nearest example above (not the error one).
	wb.Sections[5].Prompt = "Type `ls -l` and `DROP TABLE x;`"
	if q := trySQL(wb, 5); q != "INSERT INTO t VALUES (1);" {
		t.Errorf("example above: %q", q)
	}
}

func hd(sql string) string {
	return "sqlplus -s -l \"$ORA_USER/$ORA_PASS@lab\" <<'SQL'\n" + sql + "\nEXIT\nSQL"
}
