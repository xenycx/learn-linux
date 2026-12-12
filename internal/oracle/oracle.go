// Package oracle gives the Oracle SQL subject a real database: one Oracle
// Database Free (two pluggable databases, so DB links go between two real
// databases) shared by every learner, each with their own schema.
//
// The lab reaches it only through Proxy (a Wisp server that opens nothing but
// the database). sqlplus in the lab comes from vm/oracle.erofs.
//
// Settings: ORACLE_URL (oracle://sys:PASSWORD@host:1521/FREE, the CDB root
// as SYS), ORACLE_LAB_PDB (default FREEPDB1), ORACLE_REMOTE_PDB (default
// REMOTEPDB, created when missing). No ORACLE_URL: the subject is off.
//
// The database may be thrown away at any time: every account is re-made when
// it is missing, and the learner's lab then runs its setups again (epoch).
package oracle

import (
	"context"
	"crypto/rand"
	"crypto/sha1"
	"database/sql"
	"encoding/base32"
	"errors"
	"fmt"
	"log"
	"math/big"
	"net"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	goora "github.com/sijms/go-ora/v2"
)

// Settings say where the database is.
type Settings struct {
	URL       string // ORACLE_URL
	LabPDB    string // ORACLE_LAB_PDB
	RemotePDB string // ORACLE_REMOTE_PDB
}

// Creds is one learner's (or one check's) account. The same user and
// password exist in both databases, so every kind of DB link works.
type Creds struct {
	User      string `json:"user"`
	Pass      string `json:"pass"`
	Epoch     int64  `json:"epoch"` // changes when the schemas were made again (empty)
	LabPDB    string `json:"lab"`
	RemotePDB string `json:"remote"`
}

// Manager makes and keeps the accounts.
type Manager struct {
	S    Settings
	PG   *pgxpool.Pool
	Addr string // host:port of the listener, for the proxy

	once    sync.Mutex
	db      *sql.DB
	ensured time.Time
	seen    sync.Map // user id -> time the account was last found in both databases
	sql     sessions // the SQL window's and the checks' open sessions (sqlrun.go)
}

// New returns nil when ORACLE_URL is not set.
func New(s Settings, pg *pgxpool.Pool) (*Manager, error) {
	if strings.TrimSpace(s.URL) == "" {
		return nil, nil
	}
	u, err := url.Parse(s.URL)
	if err != nil || u.Host == "" {
		return nil, errors.New("ORACLE_URL: use oracle://sys:PASSWORD@host:1521/FREE")
	}
	if s.LabPDB == "" {
		s.LabPDB = "FREEPDB1"
	}
	if s.RemotePDB == "" {
		s.RemotePDB = "REMOTEPDB"
	}
	s.LabPDB, s.RemotePDB = strings.ToUpper(s.LabPDB), strings.ToUpper(s.RemotePDB)
	if !ident(s.LabPDB) || !ident(s.RemotePDB) {
		return nil, errors.New("ORACLE_LAB_PDB and ORACLE_REMOTE_PDB: letters, digits and _ only")
	}
	host, port := u.Hostname(), u.Port()
	if port == "" {
		port = "1521"
	}
	pass, _ := u.User.Password()
	user := u.User.Username()
	opts := map[string]string{}
	if strings.EqualFold(user, "sys") {
		opts["dba privilege"] = "sysdba"
	}
	p := 1521
	fmt.Sscan(port, &p)
	dsn := goora.BuildUrl(host, p, strings.TrimPrefix(u.Path, "/"), user, pass, opts)
	db, err := sql.Open("oracle", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(3)
	db.SetMaxIdleConns(1)
	db.SetConnMaxIdleTime(2 * time.Minute)
	return &Manager{S: s, PG: pg, Addr: net.JoinHostPort(host, port), db: db}, nil
}

// Enabled says whether the subject has a database.
func (m *Manager) Enabled() bool { return m != nil }

// ident: an upper-case Oracle name we may put into SQL text (A to Z, digits, _).
func ident(s string) bool {
	for i, r := range s {
		if !(r >= 'A' && r <= 'Z' || r == '_' || (i > 0 && r >= '0' && r <= '9')) {
			return false
		}
	}
	return s != "" && len(s) <= 30
}

// ---------------------------------------------------------------- setup

// Ensure makes the remote PDB, the learners' tablespace and profile, and the
// server's connect aliases LAB and REMOTE. Safe to repeat; it runs at most
// every 10 minutes unless force.
func (m *Manager) Ensure(ctx context.Context, force bool) error {
	m.once.Lock()
	defer m.once.Unlock()
	if !force && time.Since(m.ensured) < 10*time.Minute {
		return nil
	}
	start := time.Now()
	c, err := m.db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("oracle: %w", err)
	}
	defer c.Close()
	ex := func(q string, args ...any) error {
		_, err := c.ExecContext(ctx, q, args...)
		return err
	}
	if err := ex(`alter session set container = CDB$ROOT`); err != nil {
		return fmt.Errorf("oracle: %w", err)
	}
	// The second database, for DB links. About 13 s and 700 MB of disk, once.
	var n int
	if err := c.QueryRowContext(ctx, `select count(*) from v$pdbs where name = :1`, m.S.RemotePDB).Scan(&n); err != nil {
		return fmt.Errorf("oracle: %w", err)
	}
	if n == 0 {
		var seed string
		if err := c.QueryRowContext(ctx, `select substr(name, 1, instr(name, '/', -1)) from v$datafile where con_id = 2 and rownum = 1`).Scan(&seed); err != nil {
			return fmt.Errorf("oracle: seed path: %w", err)
		}
		dest := strings.TrimSuffix(seed, "/")
		dest = dest[:strings.LastIndex(dest, "/")+1] + m.S.RemotePDB + "/"
		log.Printf("oracle: creating %s", m.S.RemotePDB)
		if err := ex(fmt.Sprintf(`create pluggable database %s admin user lw_pdbadmin identified by "%s" file_name_convert = ('%s', '%s')`,
			m.S.RemotePDB, secret(20), seed, dest)); err != nil {
			return fmt.Errorf("oracle: create %s: %w", m.S.RemotePDB, err)
		}
	}
	_ = ex(fmt.Sprintf(`alter pluggable database %s open`, m.S.RemotePDB)) // ORA-65019 when already open
	_ = ex(fmt.Sprintf(`alter pluggable database %s save state`, m.S.RemotePDB))
	m.tune(ctx, c)
	if err := m.aliases(ctx, c); err != nil {
		log.Printf("oracle: aliases: %v", err)
	}
	for _, pdb := range []string{m.S.LabPDB, m.S.RemotePDB} {
		if err := m.preparePDB(ctx, c, pdb); err != nil {
			return err
		}
	}
	_ = ex(`alter session set container = CDB$ROOT`)
	m.ensured = time.Now()
	log.Printf("oracle: ready (%s and %s) in %.1f s", m.S.LabPDB, m.S.RemotePDB, time.Since(start).Seconds())
	go m.dropStale(context.WithoutCancel(ctx))
	return nil
}

// tune keeps Oracle small: about 1.1 GB instead of 2 GB. It only writes the
// spfile; Oracle uses it after its next restart.
func (m *Manager) tune(ctx context.Context, c *sql.Conn) {
	var sga int64
	if err := c.QueryRowContext(ctx, `select to_number(value) from v$parameter where name = 'sga_target'`).Scan(&sga); err != nil || sga <= 700<<20 {
		return
	}
	for _, q := range []string{
		`alter system set sga_max_size = 640M scope = spfile`,
		`alter system set sga_target = 640M scope = spfile`,
		`alter system set pga_aggregate_target = 128M scope = spfile`,
		`alter system set processes = 120 scope = spfile`,
	} {
		if _, err := c.ExecContext(ctx, q); err != nil {
			log.Printf("oracle: tune: %v", err)
			return
		}
	}
	log.Printf("oracle: memory settings lowered (SGA 640M); restart the Oracle container once to use them")
}

// aliases adds LAB and REMOTE to the server's tnsnames.ora, so a DB link can
// say USING 'remote' like in the lab. The lab's own tnsnames.ora names the
// same aliases (host "oracle" there, localhost here).
func (m *Manager) aliases(ctx context.Context, c *sql.Conn) error {
	var home, ctl, name string
	if err := c.QueryRowContext(ctx, `select sys_context('USERENV', 'ORACLE_HOME'), (select name from v$controlfile where rownum = 1), (select name from v$database) from dual`).Scan(&home, &ctl, &name); err != nil {
		return err
	}
	// Where tnsnames.ora really is. UTL_FILE refuses symlinks, and the
	// container images link $ORACLE_HOME/network/admin/tnsnames.ora to a
	// file next to the data (gvenzl: oradata/dbconfig/<DB>).
	var dirs []string
	if i := strings.Index(ctl, "/oradata/"); i >= 0 {
		dirs = append(dirs, ctl[:i]+"/oradata/dbconfig/"+name)
	}
	dirs = append(dirs, home+"/network/admin")
	entry := func(alias, svc string) string {
		return fmt.Sprintf("%s =\n  (DESCRIPTION =\n    (ADDRESS = (PROTOCOL = TCP)(HOST = localhost)(PORT = 1521))\n    (CONNECT_DATA = (SERVER = DEDICATED)(SERVICE_NAME = %s))\n  )\n", alias, svc)
	}
	block := "\n# learn-linux: lab aliases\n" + entry("LAB", m.S.LabPDB) + "\n" + entry("REMOTE", m.S.RemotePDB)
	var last error
	for _, dir := range dirs {
		if strings.ContainsAny(dir, "'\n") {
			continue
		}
		if _, err := c.ExecContext(ctx, fmt.Sprintf(`create or replace directory LW_NET as '%s'`, dir)); err != nil {
			return err
		}
		_, err := c.ExecContext(ctx, `declare
  f utl_file.file_type;
  l varchar2(4000);
  found boolean := false;
begin
  f := utl_file.fopen('LW_NET', 'tnsnames.ora', 'r');
  begin
    loop
      utl_file.get_line(f, l);
      if regexp_like(l, '^LAB\s*=') then found := true; end if;
    end loop;
  exception when no_data_found then null;
  end;
  utl_file.fclose(f);
  if not found then
    f := utl_file.fopen('LW_NET', 'tnsnames.ora', 'a');
    utl_file.put(f, :1);
    utl_file.fclose(f);
  end if;
end;`, block)
		if err == nil {
			return nil
		}
		last = err
	}
	return last
}

func (m *Manager) preparePDB(ctx context.Context, c *sql.Conn, pdb string) error {
	ex := func(q string) error {
		_, err := c.ExecContext(ctx, q)
		return err
	}
	if err := ex(`alter session set container = ` + pdb); err != nil {
		return fmt.Errorf("oracle: %s: %w", pdb, err)
	}
	var n int
	_ = c.QueryRowContext(ctx, `select count(*) from dba_tablespaces where tablespace_name = 'LW_DATA'`).Scan(&n)
	if n == 0 {
		var dir string
		if err := c.QueryRowContext(ctx, `select substr(file_name, 1, instr(file_name, '/', -1)) from dba_data_files where tablespace_name = 'SYSTEM'`).Scan(&dir); err != nil {
			return fmt.Errorf("oracle: %s data dir: %w", pdb, err)
		}
		if err := ex(fmt.Sprintf(`create tablespace LW_DATA datafile '%slw_data01.dbf' size 20M autoextend on next 20M maxsize 4G`, dir)); err != nil {
			return fmt.Errorf("oracle: %s tablespace: %w", pdb, err)
		}
	}
	_ = c.QueryRowContext(ctx, `select count(*) from dba_profiles where profile = 'LW_LEARNER' and rownum = 1`).Scan(&n)
	if n == 0 {
		// Limits per call and per session keep one learner from slowing the others.
		if err := ex(`create profile LW_LEARNER limit sessions_per_user 8 cpu_per_call 6000 logical_reads_per_call 2000000
			connect_time 480 idle_time 60 failed_login_attempts unlimited password_life_time unlimited`); err != nil {
			return fmt.Errorf("oracle: %s profile: %w", pdb, err)
		}
	}
	return nil
}

// dropStale removes checker accounts left by a crash (LV_ users older than an hour).
func (m *Manager) dropStale(ctx context.Context) {
	rows, err := m.db.QueryContext(ctx, `select distinct username from cdb_users where username like 'LV\_%' escape '\' and created < sysdate - 1/24`)
	if err != nil {
		return
	}
	var names []string
	for rows.Next() {
		var s string
		if rows.Scan(&s) == nil {
			names = append(names, s)
		}
	}
	rows.Close()
	for _, s := range names {
		_ = m.drop(ctx, s)
	}
}

// ---------------------------------------------------------------- accounts

const alnum = "abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// secret is a password: letters and digits only (no quoting trouble), a letter first.
func secret(n int) string {
	b := make([]byte, n)
	for i := range b {
		max := len(alnum)
		if i == 0 {
			max = 48 // letters only
		}
		k, _ := rand.Int(rand.Reader, big.NewInt(int64(max)))
		b[i] = alnum[k.Int64()]
	}
	return string(b)
}

// userName is a learner's Oracle user: LW_ and 10 characters from their id.
func userName(userID string) string {
	h := sha1.Sum([]byte("learn-linux:" + userID))
	return "LW_" + base32.StdEncoding.EncodeToString(h[:])[:10]
}

func (m *Manager) creds(user, pass string, epoch int64) Creds {
	return Creds{User: user, Pass: pass, Epoch: epoch, LabPDB: m.S.LabPDB, RemotePDB: m.S.RemotePDB}
}

// Account is a learner's account, made (or made again) when needed.
func (m *Manager) Account(ctx context.Context, userID string) (Creds, error) {
	if err := m.Ensure(ctx, false); err != nil {
		return Creds{}, err
	}
	var user, pass string
	var epoch int64
	err := m.PG.QueryRow(ctx, `select username, password, epoch from oracle_accounts where user_id = $1`, userID).Scan(&user, &pass, &epoch)
	if errors.Is(err, pgx.ErrNoRows) {
		user, pass, epoch = userName(userID), secret(16), time.Now().UnixMilli()
		if _, err := m.PG.Exec(ctx, `insert into oracle_accounts (user_id, username, password, epoch) values ($1, $2, $3, $4) on conflict do nothing`, userID, user, pass, epoch); err != nil {
			return Creds{}, err
		}
		if err := m.PG.QueryRow(ctx, `select username, password, epoch from oracle_accounts where user_id = $1`, userID).Scan(&user, &pass, &epoch); err != nil {
			return Creds{}, err
		}
	} else if err != nil {
		return Creds{}, err
	}
	if t, ok := m.seen.Load(userID); ok && time.Since(t.(time.Time)) < 10*time.Minute {
		return m.creds(user, pass, epoch), nil
	}
	made, err := m.ensureUser(ctx, user, pass)
	if err != nil {
		return Creds{}, err
	}
	if made {
		// New or lost schemas: the lab runs its setups again.
		epoch = time.Now().UnixMilli()
		_, _ = m.PG.Exec(ctx, `update oracle_accounts set epoch = $2, last_at = now() where user_id = $1`, userID, epoch)
	} else {
		_, _ = m.PG.Exec(ctx, `update oracle_accounts set last_at = now() where user_id = $1`, userID)
	}
	m.seen.Store(userID, time.Now())
	return m.creds(user, pass, epoch), nil
}

// Reset drops a learner's schemas in both databases and makes them again, empty.
func (m *Manager) Reset(ctx context.Context, userID string) (Creds, error) {
	c, err := m.Account(ctx, userID)
	if err != nil {
		return c, err
	}
	if err := m.drop(ctx, c.User); err != nil {
		return c, err
	}
	m.seen.Delete(userID)
	return m.Account(ctx, userID)
}

// Temp makes n fresh accounts for the checker. done drops them.
func (m *Manager) Temp(ctx context.Context, n int) (out []Creds, done func(), err error) {
	if err := m.Ensure(ctx, false); err != nil {
		return nil, func() {}, err
	}
	done = func() {
		dctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		for _, c := range out {
			if err := m.drop(dctx, c.User); err != nil {
				log.Printf("oracle: drop %s: %v", c.User, err)
			}
		}
	}
	for range n {
		user := "LV_" + strings.ToUpper(secret(10))
		c := m.creds(user, secret(16), time.Now().UnixMilli())
		if _, err := m.ensureUser(ctx, c.User, c.Pass); err != nil {
			done()
			return nil, func() {}, err
		}
		out = append(out, c)
	}
	return out, done, nil
}

// ensureUser makes the user in each database where it is missing. made: at
// least one was missing (its data is gone).
func (m *Manager) ensureUser(ctx context.Context, user, pass string) (made bool, err error) {
	if !ident(user) {
		return false, errors.New("oracle: bad user name")
	}
	c, err := m.db.Conn(ctx)
	if err != nil {
		return false, err
	}
	defer c.Close()
	defer c.ExecContext(context.WithoutCancel(ctx), `alter session set container = CDB$ROOT`)
	for _, pdb := range []string{m.S.LabPDB, m.S.RemotePDB} {
		if _, err := c.ExecContext(ctx, `alter session set container = `+pdb); err != nil {
			return made, fmt.Errorf("oracle: %s: %w", pdb, err)
		}
		var n int
		if err := c.QueryRowContext(ctx, `select count(*) from dba_users where username = :1`, user).Scan(&n); err != nil {
			return made, err
		}
		if n > 0 {
			continue
		}
		made = true
		for _, q := range []string{
			fmt.Sprintf(`create user %s identified by "%s" default tablespace LW_DATA temporary tablespace TEMP quota 64M on LW_DATA profile LW_LEARNER`, user, pass),
			// Granted straight to the user (not through a role), so PL/SQL can use them too.
			`grant create session, create table, create view, create sequence, create procedure, create trigger,
			 create synonym, create type, create materialized view, create database link to ` + user,
		} {
			if _, err := c.ExecContext(ctx, q); err != nil {
				if strings.Contains(err.Error(), "LW_") || strings.Contains(err.Error(), "ORA-02380") || strings.Contains(err.Error(), "ORA-00959") {
					m.ensured = time.Time{} // profile or tablespace gone: set up again next time
				}
				return made, fmt.Errorf("oracle: %s: %w", pdb, err)
			}
		}
	}
	return made, nil
}

// drop removes a user (and its sessions) from both databases.
func (m *Manager) drop(ctx context.Context, user string) error {
	if !ident(user) {
		return errors.New("oracle: bad user name")
	}
	c, err := m.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer c.Close()
	defer c.ExecContext(context.WithoutCancel(ctx), `alter session set container = CDB$ROOT`)
	var last error
	for _, pdb := range []string{m.S.LabPDB, m.S.RemotePDB} {
		if _, err := c.ExecContext(ctx, `alter session set container = `+pdb); err != nil {
			last = err
			continue
		}
		for try := 0; try < 3; try++ {
			_, err := c.ExecContext(ctx, `drop user `+user+` cascade`)
			if err == nil || strings.Contains(err.Error(), "ORA-01918") { // gone, or never there
				break
			}
			if try == 2 {
				last = err
				break
			}
			// ORA-01940: still connected. End its sessions and try again.
			_, _ = c.ExecContext(ctx, `begin
  for s in (select sid, serial# sn from v$session where username = :1) loop
    execute immediate 'alter system kill session ''' || s.sid || ',' || s.sn || ''' immediate';
  end loop;
end;`, user)
			time.Sleep(time.Second)
		}
	}
	return last
}

// Close ends the admin connections.
func (m *Manager) Close() error {
	if m == nil {
		return nil
	}
	return m.db.Close()
}
