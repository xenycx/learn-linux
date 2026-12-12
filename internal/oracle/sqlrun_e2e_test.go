package oracle

// ORACLE_E2E=1 ORACLE_E2E_USER=<a users.id> go test ./internal/oracle -run TestSQLRunE2E -v
// Needs DATABASE_URL and ORACLE_URL (from .env) and a running Oracle.

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestSQLRunE2E(t *testing.T) {
	if os.Getenv("ORACLE_E2E") != "1" || os.Getenv("ORACLE_E2E_USER") == "" {
		t.Skip("set ORACLE_E2E=1 and ORACLE_E2E_USER")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	pg, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer pg.Close()
	m, err := New(Settings{URL: os.Getenv("ORACLE_URL")}, pg)
	if err != nil || m == nil {
		t.Fatalf("oracle: %v", err)
	}
	uid, sid := os.Getenv("ORACLE_E2E_USER"), "e2e-test-sid-1"
	t0 := time.Now()
	if err := m.Warm(ctx, uid, sid); err != nil {
		t.Fatal(err)
	}
	t.Logf("warm (two logins): %v", time.Since(t0))
	defer m.CloseSessions(uid, sid)

	run := func(stmts ...Stmt) ([]Result, bool) {
		t.Helper()
		t0 := time.Now()
		res, pending, err := m.Run(ctx, uid, "lab", sid, stmts)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("run of %d: %v", len(stmts), time.Since(t0))
		return res, pending
	}
	res, pending := run(
		Stmt{"DROP TABLE IF EXISTS e2e_t PURGE", "ddl"},
		Stmt{"CREATE TABLE e2e_t (id NUMBER PRIMARY KEY, name VARCHAR2(20), price NUMBER(8,2), d DATE)", "ddl"},
		Stmt{"INSERT INTO e2e_t VALUES (1, 'Nino', 32.5, DATE '2024-01-05')", "dml"},
		Stmt{"INSERT INTO e2e_t VALUES (2, NULL, NULL, NULL)", "dml"},
		Stmt{"SELECT id, name, price, d FROM e2e_t ORDER BY id", "query"},
		Stmt{"SELECT id,\n  nme\nFROM e2e_t", "query"},
		Stmt{"BEGIN dbms_output.put_line('hi ' || 2); END;", "plsql"},
		Stmt{"CREATE OR REPLACE PROCEDURE e2e_p AS\nBEGIN\n  x := 1;\nEND;", "plsql"},
		Stmt{"SHOW ERRORS", "plus"},
		Stmt{"DESC e2e_t", "plus"},
		Stmt{"EXEC dbms_output.put_line('from exec')", "plus"},
		Stmt{"VAR x NUMBER", "plus"},
	)
	want := []struct {
		ok   bool
		has  string
		line int
	}{
		{true, "Table dropped.", 0},
		{true, "Table created.", 0},
		{true, "1 row created.", 0},
		{true, "1 row created.", 0},
		{true, "2 rows selected.", 0},
		{false, "ORA-00904", 2},
		{true, "PL/SQL procedure successfully completed.", 0},
		{false, "Procedure created with compilation errors", 3},
		{false, "PLS-00201", 3},
		{true, "4 rows selected.", 0},
		{true, "PL/SQL procedure successfully completed.", 0},
		{false, "needs sqlplus", 0},
	}
	for i, w := range want {
		r := res[i]
		if r.OK != w.ok || !strings.Contains(r.Message, w.has) || r.ErrLine != w.line {
			t.Errorf("statement %d: got ok=%v line=%d %q, want ok=%v line=%d %q", i, r.OK, r.ErrLine, r.Message, w.ok, w.line, w.has)
		}
	}
	if q := res[4]; len(q.Rows) != 2 || *q.Rows[0][1] != "Nino" || *q.Rows[0][2] != "32.5" || *q.Rows[0][3] != "2024-01-05 00:00:00" || q.Rows[1][1] != nil || !q.Num[0] || q.Num[1] {
		t.Errorf("grid: %+v", q)
	}
	if res[6].Output != "hi 2" || res[10].Output != "from exec" {
		t.Errorf("dbms_output: %q %q", res[6].Output, res[10].Output)
	}
	if d := res[9]; *d.Rows[2][2] != "NUMBER(8,2)" || *d.Rows[0][1] != "NOT NULL" {
		t.Errorf("desc: %v %v", *d.Rows[2][2], d.Rows[0][1])
	}
	// The procedure's DDL committed the inserts.
	if pending {
		t.Error("pending after DDL")
	}

	// A change waits for COMMIT, and the check session does not see it.
	_, pending = run(Stmt{"INSERT INTO e2e_t VALUES (3, 'Ana', 1, NULL)", "dml"})
	if !pending {
		t.Error("insert should be pending")
	}
	rows, err := m.Rows(ctx, uid, "lab", "SELECT id, name FROM e2e_t ORDER BY id", 100)
	if err != nil || len(rows) != 2 || rows[0] != `1,"Nino"` || rows[1] != `2,` {
		t.Errorf("check rows before commit: %v %v", rows, err)
	}
	_, pending = run(Stmt{"COMMIT", "tx"})
	if pending {
		t.Error("pending after commit")
	}
	rows, _ = m.Rows(ctx, uid, "lab", "SELECT id FROM e2e_t ORDER BY id", 100)
	if len(rows) != 3 {
		t.Errorf("check rows after commit: %v", rows)
	}

	// Warm timings: a SELECT and a check, many times.
	var worst, worstCheck time.Duration
	for range 20 {
		t0 := time.Now()
		if _, _, err := m.Run(ctx, uid, "lab", sid, []Stmt{{"SELECT * FROM e2e_t", "query"}}); err != nil {
			t.Fatal(err)
		}
		worst = max(worst, time.Since(t0))
		t0 = time.Now()
		_, _ = m.Rows(ctx, uid, "lab", "SELECT * FROM e2e_t", 100)
		_, _ = m.Rows(ctx, uid, "lab", "SELECT id, name, price, d FROM e2e_t", 100)
		worstCheck = max(worstCheck, time.Since(t0))
	}
	t.Logf("warm SELECT run, worst of 20: %v; check (two queries), worst of 20: %v", worst, worstCheck)
	run(Stmt{"DROP TABLE e2e_t PURGE", "ddl"}, Stmt{"DROP PROCEDURE e2e_p", "ddl"})
}
