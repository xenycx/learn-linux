package oracle

// The SQL window and query checks, run on the server next to the database.
// A Run is one HTTP request: the statements go to a session the server keeps
// open for the learner (one per page and database), so a SELECT answers in a
// few milliseconds instead of going through sqlplus in the browser lab.
//
// A window session works like sqlplus: nothing is committed until COMMIT (or
// DDL), DBMS_OUTPUT is on, and dates show as YYYY-MM-DD HH24:MI:SS. Checks use
// a session of their own, so they see only committed rows, like before.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	goora "github.com/sijms/go-ora/v2"
	"github.com/sijms/go-ora/v2/network"
)

// Stmt is one statement from the window, already split by the page.
type Stmt struct {
	Text string `json:"text"`
	Kind string `json:"kind"` // query, dml, ddl, plsql, plus, tx
}

// Result is what one statement did. Rows hold strings; nil is NULL.
type Result struct {
	OK      bool        `json:"ok"`
	Message string      `json:"message"`
	Output  string      `json:"output,omitempty"`
	Cols    []string    `json:"cols,omitempty"`
	Num     []bool      `json:"num,omitempty"`
	Rows    [][]*string `json:"rows,omitempty"`
	Query   bool        `json:"query,omitempty"` // a grid, even with no rows
	Limited bool        `json:"limited,omitempty"`
	ErrLine int         `json:"errLine,omitempty"`
	Ms      float64     `json:"ms"`
}

// RowLimit is how many rows the window shows, like SET ROWLIMIT 500.
const RowLimit = 500

// session is one open database session of one learner.
type session struct {
	mu        sync.Mutex // one run at a time
	key       string
	user      string // learner id
	db        *sql.DB
	conn      *sql.Conn
	serverOut bool
	autoCom   bool
	lastObj   [2]string // type and name of the last compiled PL/SQL object
	used      time.Time
	cancel    context.CancelFunc
	cmu       sync.Mutex // guards cancel
}

type sessions struct {
	mu   sync.Mutex
	m    map[string]*session
	once sync.Once
}

const (
	sessionIdle  = 20 * time.Minute
	perUserLimit = 6 // the learner's profile allows 8; sqlplus in the lab needs some too
)

func (m *Manager) pool() *sessions {
	m.sql.once.Do(func() {
		m.sql.m = map[string]*session{}
		go m.janitor()
	})
	return &m.sql
}

// janitor ends sessions nobody used for a while (their changes roll back).
func (m *Manager) janitor() {
	for {
		time.Sleep(time.Minute)
		p := &m.sql
		p.mu.Lock()
		var old []*session
		for k, s := range p.m {
			if time.Since(s.used) > sessionIdle && s.mu.TryLock() {
				delete(p.m, k)
				old = append(old, s)
				s.mu.Unlock()
			}
		}
		p.mu.Unlock()
		for _, s := range old {
			s.close()
		}
	}
}

func (s *session) close() {
	if s.conn != nil {
		_, _ = s.conn.ExecContext(context.Background(), "rollback")
		_ = s.conn.Close()
	}
	if s.db != nil {
		_ = s.db.Close()
	}
}

// ident for the database choice: lab or remote.
func (m *Manager) pdbOf(c Creds, db string) string {
	if db == "remote" {
		return c.RemotePDB
	}
	return c.LabPDB
}

// get returns the learner's session for (db, sid), opening it when needed.
// tx: a window session (no autocommit); else a check session.
func (m *Manager) get(ctx context.Context, userID, db, sid string, tx bool) (*session, error) {
	if db != "remote" {
		db = "lab"
	}
	key := userID + "|" + db + "|" + sid
	p := m.pool()
	p.mu.Lock()
	s := p.m[key]
	if s == nil {
		s = &session{key: key, user: userID, used: time.Now(), serverOut: true}
		p.m[key] = s
		// Keep each learner under their session limit: drop the oldest idle ones.
		var mine []*session
		for _, o := range p.m {
			if o.user == userID && o != s {
				mine = append(mine, o)
			}
		}
		for len(mine) >= perUserLimit {
			oldest := 0
			for i, o := range mine {
				if o.used.Before(mine[oldest].used) {
					oldest = i
				}
			}
			o := mine[oldest]
			mine = append(mine[:oldest], mine[oldest+1:]...)
			if o.mu.TryLock() {
				delete(p.m, o.key)
				go func() { o.close(); o.mu.Unlock() }()
			}
		}
	}
	p.mu.Unlock()
	s.mu.Lock()
	if s.conn != nil {
		return s, nil
	}
	if err := m.open(ctx, s, userID, db, tx); err != nil {
		s.mu.Unlock()
		p.mu.Lock()
		if p.m[key] == s {
			delete(p.m, key)
		}
		p.mu.Unlock()
		return nil, err
	}
	return s, nil
}

func (m *Manager) open(ctx context.Context, s *session, userID, db string, tx bool) error {
	c, err := m.Account(ctx, userID)
	if err != nil {
		return err
	}
	host, port := m.Addr, 1521
	if i := strings.LastIndex(m.Addr, ":"); i >= 0 {
		host = m.Addr[:i]
		fmt.Sscan(m.Addr[i+1:], &port)
	}
	d, err := sql.Open("oracle", goora.BuildUrl(host, port, m.pdbOf(c, db), c.User, c.Pass, nil))
	if err != nil {
		return err
	}
	d.SetMaxOpenConns(1)
	conn, err := d.Conn(ctx)
	if err != nil {
		d.Close()
		return friendly(err)
	}
	if tx {
		// Like sqlplus: changes wait for COMMIT.
		if err := conn.Raw(func(dc any) error {
			oc, ok := dc.(*goora.Connection)
			if !ok {
				return errors.New("oracle: unexpected driver")
			}
			_, err := oc.Begin()
			return err
		}); err != nil {
			conn.Close()
			d.Close()
			return err
		}
	}
	init := []string{`alter session set nls_date_format = 'YYYY-MM-DD HH24:MI:SS'`}
	if tx {
		init = append(init, `begin dbms_output.enable(null); end;`)
	}
	for _, q := range init {
		if _, err := conn.ExecContext(ctx, q); err != nil {
			conn.Close()
			d.Close()
			return err
		}
	}
	s.db, s.conn = d, conn
	return nil
}

// drop forgets a broken session; the next run opens a new one.
func (m *Manager) dropSession(s *session) {
	p := m.pool()
	p.mu.Lock()
	if p.m[s.key] == s {
		delete(p.m, s.key)
	}
	p.mu.Unlock()
	go s.close()
	s.conn, s.db = nil, nil
}

// Warm opens the learner's window session (and the check session) ahead of
// the first Run, so a Run never waits for a login.
func (m *Manager) Warm(ctx context.Context, userID, sid string) error {
	s, err := m.get(ctx, userID, "lab", sid, true)
	if err != nil {
		return err
	}
	s.mu.Unlock()
	c, err := m.get(ctx, userID, "lab", "~check", false)
	if err != nil {
		return err
	}
	c.mu.Unlock()
	return nil
}

// CloseSessions ends a page's sessions (its open changes roll back).
func (m *Manager) CloseSessions(userID, sid string) {
	p := m.pool()
	for _, db := range []string{"lab", "remote"} {
		key := userID + "|" + db + "|" + sid
		p.mu.Lock()
		s := p.m[key]
		if s != nil && s.mu.TryLock() {
			delete(p.m, key)
			go func() { s.close(); s.mu.Unlock() }()
		}
		p.mu.Unlock()
	}
}

// Stop cancels the statement a page's session is running.
func (m *Manager) Stop(userID, db, sid string) {
	if db != "remote" {
		db = "lab"
	}
	p := m.pool()
	p.mu.Lock()
	s := p.m[userID+"|"+db+"|"+sid]
	p.mu.Unlock()
	if s == nil {
		return
	}
	s.cmu.Lock()
	if s.cancel != nil {
		s.cancel()
	}
	s.cmu.Unlock()
}

// ErrStopped: the learner pressed Stop.
var ErrStopped = errors.New("stopped")

// Run runs the window's statements in order on the page's session. It stops
// at nothing: like sqlplus, a failed statement does not stop the next one.
// pending: there are changes that are not committed.
func (m *Manager) Run(ctx context.Context, userID, db, sid string, stmts []Stmt) (out []Result, pending bool, err error) {
	s, err := m.get(ctx, userID, db, sid, true)
	if err != nil {
		return nil, false, err
	}
	defer s.mu.Unlock()
	s.used = time.Now()
	rctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	s.cmu.Lock()
	s.cancel = cancel
	s.cmu.Unlock()
	defer func() {
		s.cmu.Lock()
		s.cancel = nil
		s.cmu.Unlock()
	}()
	for _, st := range stmts {
		t0 := time.Now()
		r := m.one(rctx, s, st)
		r.Ms = float64(time.Since(t0).Microseconds()) / 1000
		out = append(out, r)
		if rctx.Err() != nil {
			if errors.Is(rctx.Err(), context.Canceled) && ctx.Err() == nil {
				out[len(out)-1] = Result{Message: ErrStopped.Error(), Ms: r.Ms}
			}
			m.dropSession(s)
			return out, false, nil
		}
		if s.conn == nil { // the session broke
			return out, false, nil
		}
	}
	var n string
	if err := s.conn.QueryRowContext(rctx, `select nvl2(dbms_transaction.local_transaction_id, 1, 0) from dual`).Scan(&n); err == nil {
		pending = n == "1"
	}
	return out, pending, nil
}

var (
	reExec     = regexp.MustCompile(`(?is)^EXEC(?:UTE)?\s+(.*?);?\s*$`)
	rePrompt   = regexp.MustCompile(`(?is)^PRO(?:MPT)?(?:\s+(.*))?$`)
	reDesc     = regexp.MustCompile(`(?is)^DESC(?:RIBE)?\s+("?[\w$#]+"?(?:\."?[\w$#]+"?)?)\s*;?\s*$`)
	reShow     = regexp.MustCompile(`(?is)^SHO(?:W)?\s+(\w+)(?:\s+(\w+(?:\s+BODY)?)\s+("?[\w$#.]+"?))?\s*;?\s*$`)
	reSet      = regexp.MustCompile(`(?is)^SET\s+(\w+)\s*(\w*)`)
	reCreatePL = regexp.MustCompile(`(?is)^CREATE\s+(?:OR\s+REPLACE\s+)?(?:(?:NON)?EDITIONABLE\s+)?(PROCEDURE|FUNCTION|PACKAGE\s+BODY|PACKAGE|TRIGGER|TYPE\s+BODY|TYPE|LIBRARY)\s+(?:"?[\w$#]+"?\.)?("?[\w$#]+"?)`)
	reErrPos   = regexp.MustCompile(`\s*error occur at position: \d+\s*$`)
)

// one runs one statement.
func (m *Manager) one(ctx context.Context, s *session, st Stmt) Result {
	text := strings.TrimSpace(st.Text)
	switch st.Kind {
	case "query":
		return m.query(ctx, s, text)
	case "plus":
		return m.plus(ctx, s, text)
	case "plsql":
		return m.plsql(ctx, s, text)
	}
	res, err := s.conn.ExecContext(ctx, strings.TrimRight(text, "; \t\n"))
	if err != nil {
		return m.fail(s, text, err)
	}
	r := Result{OK: true, Message: doneText(st.Kind, text, res)}
	if st.Kind == "dml" && s.autoCom {
		_, _ = s.conn.ExecContext(ctx, "commit")
		r.Message += "\nCommit complete."
	}
	r.Output = m.output(ctx, s)
	return r
}

func (m *Manager) plsql(ctx context.Context, s *session, text string) Result {
	text = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(text), "/"))
	_, err := s.conn.ExecContext(ctx, text)
	if err != nil {
		return m.fail(s, text, err)
	}
	if c := reCreatePL.FindStringSubmatch(text); c != nil {
		typ := strings.ToUpper(strings.Join(strings.Fields(c[1]), " "))
		name := unquote(c[2])
		s.lastObj = [2]string{typ, name}
		head := titleCase(typ) + " created"
		if errs, line := m.compileErrors(ctx, s, typ, name); errs != "" {
			return Result{Message: "Warning: " + head + " with compilation errors.\n\n" + errs, ErrLine: line}
		}
		return Result{OK: true, Message: head + "."}
	}
	r := Result{OK: true, Message: "PL/SQL procedure successfully completed."}
	if s.autoCom {
		_, _ = s.conn.ExecContext(ctx, "commit")
	}
	r.Output = m.output(ctx, s)
	return r
}

// compileErrors lists a PL/SQL object's errors like SHOW ERRORS; line is the
// first error's line.
func (m *Manager) compileErrors(ctx context.Context, s *session, typ, name string) (string, int) {
	rows, err := s.conn.QueryContext(ctx, `select line, position, text from user_errors where name = :1 and type = :2 and attribute = 'ERROR' order by sequence`, name, typ)
	if err != nil {
		return "", 0
	}
	defer rows.Close()
	var b strings.Builder
	first := 0
	for rows.Next() {
		var line, pos int
		var t string
		if rows.Scan(&line, &pos, &t) != nil {
			continue
		}
		if first == 0 {
			first = line
			b.WriteString("LINE/COL  ERROR\n")
		}
		fmt.Fprintf(&b, "%d/%d  %s\n", line, pos, strings.TrimSpace(t))
	}
	return strings.TrimSpace(b.String()), first
}

func (m *Manager) query(ctx context.Context, s *session, text string) Result {
	cols, num, rows, limited, err := fetch(ctx, s.conn, strings.TrimRight(text, "; \t\n"), RowLimit)
	if err != nil {
		return m.fail(s, text, err)
	}
	return Result{OK: true, Query: true, Cols: cols, Num: num, Rows: rows, Limited: limited, Message: rowsText(len(rows))}
}

// fetch runs a query and reads up to max rows as text.
func fetch(ctx context.Context, conn *sql.Conn, q string, max int) (cols []string, num []bool, rows [][]*string, limited bool, err error) {
	rs, err := conn.QueryContext(ctx, q)
	if err != nil {
		return nil, nil, nil, false, err
	}
	defer rs.Close()
	cts, err := rs.ColumnTypes()
	if err != nil {
		return nil, nil, nil, false, err
	}
	for _, ct := range cts {
		cols = append(cols, ct.Name())
		switch ct.DatabaseTypeName() {
		case "NUMBER", "IBDouble", "IBFloat", "FLOAT", "BINARY_DOUBLE", "BINARY_FLOAT":
			num = append(num, true)
		default:
			num = append(num, false)
		}
	}
	vals := make([]any, len(cts))
	ptrs := make([]any, len(cts))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	for rs.Next() {
		if len(rows) >= max {
			limited = true
			break
		}
		if err := rs.Scan(ptrs...); err != nil {
			return nil, nil, nil, false, err
		}
		row := make([]*string, len(cts))
		for i, v := range vals {
			row[i] = cell(v)
		}
		rows = append(rows, row)
	}
	return cols, num, rows, limited, rs.Err()
}

// cell is one value as the window shows it.
func cell(v any) *string {
	var s string
	switch x := v.(type) {
	case nil:
		return nil
	case string:
		s = x
	case []byte:
		s = fmt.Sprintf("%X", x)
	case time.Time:
		if x.Nanosecond() != 0 {
			s = strings.TrimRight(x.Format("2006-01-02 15:04:05.000000000"), "0")
		} else {
			s = x.Format("2006-01-02 15:04:05")
		}
	case float64:
		s = strconv.FormatFloat(x, 'g', -1, 64)
	case float32:
		s = strconv.FormatFloat(float64(x), 'g', -1, 32)
	case int64:
		s = strconv.FormatInt(x, 10)
	case bool:
		s = strings.ToUpper(strconv.FormatBool(x))
	default:
		s = fmt.Sprint(x)
	}
	return &s
}

func rowsText(n int) string {
	switch n {
	case 0:
		return "no rows selected"
	case 1:
		return "1 row selected."
	}
	return strconv.Itoa(n) + " rows selected."
}

// output reads what DBMS_OUTPUT printed, when SERVEROUTPUT is on.
func (m *Manager) output(ctx context.Context, s *session) string {
	if !s.serverOut || s.conn == nil {
		return ""
	}
	var out string
	_, err := s.conn.ExecContext(ctx, `declare l varchar2(32767); st integer; b varchar2(32767); begin
  loop
    dbms_output.get_line(l, st);
    exit when st <> 0;
    if nvl(lengthb(b), 0) + nvl(lengthb(l), 0) > 32000 then exit; end if;
    b := b || l || chr(10);
  end loop;
  :1 := b;
end;`, goora.Out{Dest: &out, Size: 32767})
	if err != nil {
		return ""
	}
	return strings.TrimRight(out, "\n")
}

// plus runs the sqlplus commands the window knows; the page sends the
// others to sqlplus in the lab.
func (m *Manager) plus(ctx context.Context, s *session, text string) Result {
	text = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(text), ";"))
	up := strings.ToUpper(text)
	switch {
	case reExec.MatchString(text):
		body := reExec.FindStringSubmatch(text)[1]
		return m.plsql(ctx, s, "BEGIN "+strings.TrimRight(body, "; \t\n")+"; END;")
	case rePrompt.MatchString(text):
		return Result{OK: true, Message: "", Output: rePrompt.FindStringSubmatch(text)[1]}
	case reDesc.MatchString(text):
		return m.describe(ctx, s, reDesc.FindStringSubmatch(text)[1])
	case reShow.MatchString(text):
		c := reShow.FindStringSubmatch(text)
		switch strings.ToUpper(c[1]) {
		case "USER":
			var u string
			_ = s.conn.QueryRowContext(ctx, `select user from dual`).Scan(&u)
			return Result{OK: true, Message: `USER is "` + u + `"`}
		case "ERR", "ERROR", "ERRORS":
			typ, name := s.lastObj[0], s.lastObj[1]
			if c[3] != "" {
				typ, name = strings.ToUpper(strings.Join(strings.Fields(c[2]), " ")), unquote(c[3])
			}
			if name == "" {
				return Result{OK: true, Message: "No errors."}
			}
			errs, line := m.compileErrors(ctx, s, typ, name)
			if errs == "" {
				return Result{OK: true, Message: "No errors."}
			}
			return Result{Message: "Errors for " + typ + " " + name + ":\n\n" + errs, ErrLine: line}
		}
	case reSet.MatchString(text):
		c := reSet.FindStringSubmatch(text)
		on := !strings.EqualFold(c[2], "OFF")
		switch w := strings.ToUpper(c[1]); {
		case strings.HasPrefix(w, "SERVEROUT"):
			s.serverOut = on
			if on {
				_, _ = s.conn.ExecContext(ctx, `begin dbms_output.enable(null); end;`)
			} else {
				_, _ = s.conn.ExecContext(ctx, `begin dbms_output.disable; end;`)
			}
		case strings.HasPrefix(w, "AUTO"):
			s.autoCom = on
		}
		return Result{OK: true, Message: ""}
	case strings.HasPrefix(up, "REM"):
		return Result{OK: true, Message: ""}
	}
	return Result{Message: "SP2-0734: this command needs sqlplus: run it in the Terminal."}
}

// describe lists a table's or view's columns like DESCRIBE.
func (m *Manager) describe(ctx context.Context, s *session, obj string) Result {
	owner, name := "", obj
	if i := strings.Index(obj, "."); i >= 0 {
		owner, name = unquote(obj[:i]), obj[i+1:]
	}
	name = unquote(name)
	q := `select column_name, decode(nullable, 'N', 'NOT NULL'), data_type, data_length, data_precision, data_scale, char_used, char_length
  from all_tab_columns where table_name = :1 and owner = nvl(:2, user) order by column_id`
	rows, err := s.conn.QueryContext(ctx, q, name, owner)
	if err != nil {
		return m.fail(s, "", err)
	}
	defer rows.Close()
	r := Result{OK: true, Query: true, Cols: []string{"Name", "Null?", "Type"}, Num: []bool{false, false, false}}
	for rows.Next() {
		var col, typ string
		var null, charUsed sql.NullString
		var length, prec, scale, charLen sql.NullInt64
		if rows.Scan(&col, &null, &typ, &length, &prec, &scale, &charUsed, &charLen) != nil {
			continue
		}
		switch {
		case typ == "NUMBER" && prec.Valid && scale.Valid && scale.Int64 > 0:
			typ = fmt.Sprintf("NUMBER(%d,%d)", prec.Int64, scale.Int64)
		case typ == "NUMBER" && prec.Valid:
			typ = fmt.Sprintf("NUMBER(%d)", prec.Int64)
		case typ == "NUMBER" && scale.Valid && scale.Int64 == 0:
			typ = "NUMBER(38)"
		case typ == "VARCHAR2" || typ == "CHAR" || typ == "NVARCHAR2" || typ == "NCHAR":
			n := length.Int64
			if charLen.Valid && charLen.Int64 > 0 {
				n = charLen.Int64
			}
			suffix := ""
			if charUsed.String == "C" && (typ == "VARCHAR2" || typ == "CHAR") {
				suffix = " CHAR"
			}
			typ = fmt.Sprintf("%s(%d%s)", typ, n, suffix)
		case typ == "RAW":
			typ = fmt.Sprintf("RAW(%d)", length.Int64)
		}
		r.Rows = append(r.Rows, []*string{&col, ptr(null.String), ptr(typ)})
	}
	if len(r.Rows) == 0 {
		return Result{Message: "ERROR:\nORA-04043: Object " + obj + " does not exist."}
	}
	r.Message = rowsText(len(r.Rows))
	return r
}

func ptr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func unquote(s string) string {
	if strings.HasPrefix(s, `"`) && strings.HasSuffix(s, `"`) && len(s) > 1 {
		return s[1 : len(s)-1]
	}
	return strings.ToUpper(s)
}

func titleCase(s string) string {
	s = strings.ToLower(s)
	return strings.ToUpper(s[:1]) + s[1:]
}

// fail turns a database error into the window's error: the ORA lines and the
// line of the statement where Oracle stopped.
func (m *Manager) fail(s *session, text string, err error) Result {
	var oe *network.OracleError
	line := 0
	if errors.As(err, &oe) && oe.ErrPos() > 0 && oe.ErrPos() <= len(text) {
		line = 1 + strings.Count(text[:oe.ErrPos()], "\n")
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return Result{Message: ErrStopped.Error()}
	}
	if isBroken(err) {
		m.dropSession(s)
	}
	msg := reErrPos.ReplaceAllString(strings.TrimSpace(err.Error()), "")
	if line > 0 {
		msg = fmt.Sprintf("ERROR at line %d:\n%s", line, msg)
	}
	return Result{Message: msg, ErrLine: line}
}

// isBroken: the session is gone (killed, timed out, the database restarted).
func isBroken(err error) bool {
	if errors.Is(err, sql.ErrConnDone) {
		return true
	}
	e := err.Error()
	for _, c := range []string{"ORA-03113", "ORA-03114", "ORA-03135", "ORA-02396", "ORA-00028", "ORA-01012", "broken pipe", "connection reset", "EOF", "bad connection"} {
		if strings.Contains(e, c) {
			return true
		}
	}
	return false
}

// friendly: a login error the learner can act on.
func friendly(err error) error {
	if strings.Contains(err.Error(), "ORA-02391") {
		return errors.New("too many open SQL windows: close a page and try again")
	}
	return err
}

// doneText is sqlplus's line after a statement: "1 row created.", "Table created." ...
func doneText(kind, text string, res sql.Result) string {
	words := strings.Fields(strings.ToUpper(text))
	if len(words) == 0 {
		return "Statement processed."
	}
	n := int64(0)
	if res != nil {
		n, _ = res.RowsAffected()
	}
	rows := func(verb string) string {
		if n == 1 {
			return "1 row " + verb + "."
		}
		return strconv.FormatInt(n, 10) + " rows " + verb + "."
	}
	switch words[0] {
	case "INSERT":
		return rows("created")
	case "UPDATE":
		return rows("updated")
	case "DELETE":
		return rows("deleted")
	case "MERGE":
		return rows("merged")
	case "COMMIT":
		return "Commit complete."
	case "ROLLBACK":
		return "Rollback complete."
	case "SAVEPOINT":
		return "Savepoint created."
	case "GRANT":
		return "Grant succeeded."
	case "REVOKE":
		return "Revoke succeeded."
	case "COMMENT":
		return "Comment created."
	case "RENAME":
		return "Table renamed."
	case "TRUNCATE":
		return "Table truncated."
	case "LOCK":
		return "Table(s) Locked."
	case "SET":
		if len(words) > 1 && words[1] == "TRANSACTION" {
			return "Transaction set."
		}
	case "ALTER":
		if len(words) > 1 && words[1] == "SESSION" {
			return "Session altered."
		}
	case "PURGE":
		return "Recyclebin purged."
	case "FLASHBACK":
		return "Flashback complete."
	case "ANALYZE":
		return "Table analyzed."
	}
	verb := map[string]string{"CREATE": "created", "DROP": "dropped", "ALTER": "altered"}[words[0]]
	if verb == "" {
		return "Statement processed."
	}
	return objectWord(words[1:]) + " " + verb + "."
}

// objectWord: the kind of object a CREATE, DROP or ALTER names ("Table", "Materialized view").
func objectWord(w []string) string {
	skip := map[string]bool{"OR": true, "REPLACE": true, "FORCE": true, "NOFORCE": true, "EDITIONABLE": true, "NONEDITIONABLE": true,
		"GLOBAL": true, "PRIVATE": true, "TEMPORARY": true, "UNIQUE": true, "BITMAP": true, "PUBLIC": true, "IF": true, "NOT": true, "EXISTS": true, "SHARED": true}
	for len(w) > 0 && skip[w[0]] {
		w = w[1:]
	}
	if len(w) == 0 {
		return "Statement"
	}
	two := ""
	if len(w) > 1 {
		two = w[0] + " " + w[1]
	}
	switch two {
	case "MATERIALIZED VIEW", "DATABASE LINK", "PACKAGE BODY", "TYPE BODY":
		return titleCase(two)
	}
	return titleCase(w[0])
}

// Rows runs one query in the learner's check session (only committed rows)
// and returns each row as one line: values in order, text quoted, NULL
// empty, like the CSV the old checker compared.
func (m *Manager) Rows(ctx context.Context, userID, db, q string, max int) ([]string, error) {
	s, err := m.get(ctx, userID, db, "~check", false)
	if err != nil {
		return nil, err
	}
	defer s.mu.Unlock()
	s.used = time.Now()
	_, num, rows, _, err := fetch(ctx, s.conn, q, max)
	if err != nil {
		if isBroken(err) {
			m.dropSession(s)
		}
		return nil, err
	}
	out := make([]string, len(rows))
	var b strings.Builder
	for i, row := range rows {
		b.Reset()
		for j, v := range row {
			if j > 0 {
				b.WriteByte(',')
			}
			switch {
			case v == nil:
			case num[j]:
				b.WriteString(*v)
			default:
				b.WriteString(strconv.Quote(*v))
			}
		}
		out[i] = b.String()
	}
	return out, nil
}

// OraMessage is an error as the learner should see it (no driver noise).
func OraMessage(err error) string {
	msg := reErrPos.ReplaceAllString(strings.TrimSpace(err.Error()), "")
	if i := strings.Index(msg, "\n"); i > 0 && strings.HasPrefix(msg, "ORA-") {
		return msg[:i]
	}
	return msg
}
