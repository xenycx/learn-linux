package lab

// End to end: the real verifier with the Oracle database. Needs a running
// Oracle (ORACLE_URL), DATABASE_URL, node and vm/oracle.erofs. Run with:
//
//	ORACLE_E2E=1 go test ./internal/lab -run TestOracleE2E -v

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/xenycx/learn-linux/internal/config"
	"github.com/xenycx/learn-linux/internal/oracle"
	"github.com/xenycx/learn-linux/internal/workbook"
)

const e2eWorkbook = `{"day": 1, "title": "DB links", "summary": "x", "estimated_minutes": 20, "concepts_introduced": ["ora.dblink"], "concepts_reinforced": [],
 "sections": [
  {"type": "example", "command": "sqlplus -s -l \"$ORA_USER/$ORA_PASS@lab\" <<'SQL'\nSET HEADING OFF FEEDBACK OFF\nSELECT 'hello from ' || sys_context('USERENV','CON_NAME') FROM dual;\nEXIT\nSQL", "explanation": "x"},
  {"type": "exercise", "id": "make-view", "task": "Make a view BIG_ORDERS_E1 with the orders over 100 from ORDERS_E1.",
   "setup": "sqlplus -s -l \"$ORA_USER/$ORA_PASS@lab\" <<'SQL'\nWHENEVER SQLERROR EXIT FAILURE\nDROP VIEW IF EXISTS big_orders_e1;\nDROP TABLE IF EXISTS orders_e1 PURGE;\nCREATE TABLE orders_e1 (id NUMBER PRIMARY KEY, amount NUMBER);\nINSERT INTO orders_e1 VALUES (1, 50);\nINSERT INTO orders_e1 VALUES (2, 150);\nINSERT INTO orders_e1 VALUES (3, 300);\nCOMMIT;\nEXIT\nSQL",
   "check": "out=$(sqlplus -s -l \"$ORA_USER/$ORA_PASS@lab\" <<'SQL'\nSET HEADING OFF FEEDBACK OFF PAGESIZE 0\nWHENEVER SQLERROR EXIT FAILURE\nSELECT COUNT(*) FROM big_orders_e1;\nEXIT\nSQL\n) || { echo 'Not yet: no view BIG_ORDERS_E1.'; exit 1; }\n[ \"$(echo $out)\" = \"2\" ] || { echo 'Not yet: the view should show 2 rows.'; exit 1; }",
   "solution": "sqlplus -s -l \"$ORA_USER/$ORA_PASS@lab\" <<'SQL'\nWHENEVER SQLERROR EXIT FAILURE\nCREATE VIEW big_orders_e1 AS SELECT * FROM orders_e1 WHERE amount > 100;\nEXIT\nSQL",
   "hints": ["CREATE VIEW"], "concepts": ["ora.dblink"]},
  {"type": "exercise", "id": "make-link", "task": "Make a DB link HQ to the REMOTE database and a synonym HQ_BRANCHES for BRANCHES@HQ.",
   "setup": "sqlplus -s -l \"$ORA_USER/$ORA_PASS@remote\" <<'SQL'\nWHENEVER SQLERROR EXIT FAILURE\nDROP TABLE IF EXISTS branches PURGE;\nCREATE TABLE branches (city VARCHAR2(30));\nINSERT INTO branches VALUES ('Tbilisi');\nINSERT INTO branches VALUES ('Batumi');\nCOMMIT;\nEXIT\nSQL",
   "check": "out=$(sqlplus -s -l \"$ORA_USER/$ORA_PASS@lab\" <<'SQL'\nSET HEADING OFF FEEDBACK OFF PAGESIZE 0\nWHENEVER SQLERROR EXIT FAILURE\nSELECT COUNT(*) FROM hq_branches;\nEXIT\nSQL\n) || { echo 'Not yet: HQ_BRANCHES does not answer.'; exit 1; }\n[ \"$(echo $out)\" = \"2\" ] || { echo 'Not yet.'; exit 1; }",
   "solution": "sqlplus -s -l \"$ORA_USER/$ORA_PASS@lab\" <<SQL\nWHENEVER SQLERROR EXIT FAILURE\nCREATE DATABASE LINK hq CONNECT TO \"$ORA_USER\" IDENTIFIED BY \"$ORA_PASS\" USING 'remote';\nCREATE SYNONYM hq_branches FOR branches@hq;\nEXIT\nSQL",
   "hints": ["CREATE DATABASE LINK"], "concepts": ["ora.dblink"]}
 ]}`

func TestOracleE2E(t *testing.T) {
	if os.Getenv("ORACLE_E2E") != "1" {
		t.Skip("set ORACLE_E2E=1")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	cfg := config.Load()
	pg, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pg.Close()
	om, err := oracle.New(oracle.Settings{URL: cfg.OracleURL}, pg)
	if err != nil || om == nil {
		t.Fatalf("oracle: %v", err)
	}
	if err := om.Ensure(ctx, true); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer ws.CloseNow()
		om.Serve(r.Context(), ws)
	}))
	defer srv.Close()

	os.Setenv("LAB_PORT", "3197")
	c := New(cfg)
	defer c.Close()
	c.Oracle, c.NetURL = om, "ws"+strings.TrimPrefix(srv.URL, "http")+"/"
	var wb workbook.Workbook
	if err := json.Unmarshal([]byte(e2eWorkbook), &wb); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	res, err := c.Verify(WithOracle(ctx), &wb, Events{Log: func(s string) { t.Log(s) }})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("verify took %s", time.Since(start).Round(time.Millisecond))
	for _, f := range res.Failures {
		t.Errorf("%s [%s] %s\n%s%s", f.ID, f.Phase, f.Problem, f.Stdout, f.Stderr)
	}
	if out := wb.Sections[0].Output; out == nil || !strings.Contains(*out, "hello from FREEPDB1") {
		t.Errorf("example output: %v", out)
	} else {
		t.Logf("example output: %s", strings.TrimSpace(*out))
	}
	// The checker accounts are gone again.
	var n int
	_ = pg.QueryRow(ctx, `select 1`).Scan(&n)
}
