package ai

// The Oracle SQL pack: SQL and PL/SQL with sqlplus in the same Rocky 9 lab,
// against a real Oracle Database 23ai Free (internal/oracle). Every learner
// has an own schema in two databases, LAB and REMOTE, so DB links are real.

import (
	"context"

	"github.com/xenycx/learn-linux/internal/lab"
)

// labCtx marks the lab checks of packs that need more than the plain lab.
func (p Pack) labCtx(ctx context.Context) context.Context {
	if p.ID == "oracle" {
		return lab.WithOracle(ctx)
	}
	return ctx
}

const oracleEnv = `
ORACLE IN THE LAB (this school's subject; the shell is only the way in):
- A real Oracle Database 23ai Free that all learners share. Each learner has their OWN schema (an Oracle user). There are TWO separate databases (pluggable databases): LAB, the main one, and REMOTE, a second database for DB links. The learner's user exists in both, with the same name and password, and starts EMPTY.
- Client: sqlplus only (Oracle Instant Client 23, command line). NOT available: SQL Developer, SQLcl, Java, sqlldr, expdp/impdp (Data Pump), exp/imp, RMAN, lsnrctl, tnsping, "/ as sysdba", any root or SYS access to the database.
- The environment variables ORA_USER and ORA_PASS hold the learner's own user name and password. They are set in every shell, setup, check and solution. Connect with sqlplus "$ORA_USER/$ORA_PASS@lab" (main database) or sqlplus "$ORA_USER/$ORA_PASS@remote". Never print the password, never write a real user name in tasks or checks.
- Connect identifiers from the lab terminal: the tnsnames.ora aliases LAB and REMOTE (file /etc/oracle/tnsnames.ora, TNS_ADMIN=/etc/oracle), or EZConnect oracle:1521/FREEPDB1 and oracle:1521/REMOTEPDB. The database host is called "oracle" in the lab.
- Inside the database the server reaches itself as localhost. So a DB link says USING 'remote' (the alias REMOTE also exists on the server), USING 'localhost:1521/REMOTEPDB' (EZConnect), or a full descriptor with HOST=localhost. Never USING 'oracle:...' in a DB link. GLOBAL_NAMES is FALSE, so a link may have any name.
- The learner's privileges: CREATE SESSION, TABLE, VIEW, SEQUENCE, PROCEDURE, TRIGGER, SYNONYM, TYPE, MATERIALIZED VIEW and (private) DATABASE LINK, quota 64 MB. NOT allowed: CREATE PUBLIC DATABASE LINK, PUBLIC SYNONYM, CREATE USER, ROLE, TABLESPACE, DIRECTORY, ALTER SYSTEM, DBA_ and V$ views, DBMS_ packages that need DBA rights. Use USER_ and ALL_ views (USER_TABLES, USER_OBJECTS, USER_DB_LINKS, USER_SOURCE, USER_ERRORS ...).
- Oracle 23ai syntax works: CREATE TABLE IF NOT EXISTS, DROP TABLE IF EXISTS, BOOLEAN columns, SELECT without FROM. Classic syntax works too (FROM DUAL).
- No sample schemas (no HR, no SCOTT). Setups create their own realistic data.
- No internet. The network reaches only the database.
- Two ways to work, side by side in the lab panel: a SQL WINDOW (like a desktop SQL tool: tabs, an editor, Run with F8, Ctrl+Enter for one statement, a results grid, an Objects list, Commit and Rollback buttons, a LAB or REMOTE switch per tab) and the TERMINAL with sqlplus. Most learners write SQL and PL/SQL in the SQL window. The SQL window keeps ONE session per database open: rows it inserts or changes are invisible to other sessions and to the checker until the learner COMMITs. It skips sqlplus formatting commands (SET, COLUMN, TTITLE, BREAK) because the grid formats results; DESCRIBE, PROMPT, EXEC, VARIABLE and PRINT work. Files (SPOOL, @script.sql, saving output) need the terminal.`

const oracleContract = `EXERCISE CONTRACT (an automated verifier runs every exercise on a fresh machine with a fresh, EMPTY Oracle user in both databases; broken ones are rejected):
- All database work runs sqlplus from bash, like this, so an error ends the script with a non-zero status:
    sqlplus -s -l "$ORA_USER/$ORA_PASS@lab" <<'SQL'
    WHENEVER SQLERROR EXIT FAILURE
    CREATE TABLE ...;
    EXIT
    SQL
  -s is silent, -l tries the login once (it never waits for input). Always end with EXIT. Quote the heredoc word ('SQL') so bash leaves $ and & alone. When the SQL itself needs the user name or password (CREATE DATABASE LINK ... CONNECT TO "$ORA_USER" IDENTIFIED BY "$ORA_PASS"), use an unquoted heredoc (<<SQL) and write every other $ as \$. Start with SET DEFINE OFF when the SQL contains "&". Always put the password in double quotes: IDENTIFIED BY "$ORA_PASS".
  PL/SQL blocks, procedures, functions, packages and triggers end with a line holding only "/". After CREATE of PL/SQL, a check reads USER_OBJECTS status or USER_ERRORS.
- "setup": bash run as ROOT, before the learner starts; it does its database work with sqlplus as the learner ("$ORA_USER/$ORA_PASS"). The learner's lab runs ALL setups of the day once, in page order, then the learner works, all in ONE schema. So:
  - Each exercise has its OWN object names, never shared with another exercise of the day (for example orders_e1, orders_e2, or names that fit the story: jan_sales, feb_sales).
  - Idempotent: drop only this exercise's own objects first (DROP TABLE IF EXISTS x PURGE, DROP VIEW IF EXISTS, DROP DATABASE LINK only when it exists, or CREATE OR REPLACE), then create them. Never drop another exercise's objects, never DROP USER, never empty the whole schema.
  - When the task needs files (a .sql script to fix, a CSV), put them in /home/user/<day-folder>/<exercise-id>/ and chown -R user:user that folder. Never delete or empty ~/answers or another exercise's files.
  - Objects on the REMOTE side (for DB link work) are made in setup with sqlplus ...@remote.
  - Setup never makes the learner's result (the check must still fail after it).
- "task": the OUTCOME the learner must reach, best a result IN THE DATABASE, so it can be done from the SQL window or the terminal: a table with certain columns and rows, a view, a procedure or function that works, a DB link that reaches REMOTE, an answer saved in ~/answers/<id>.txt, a script file ... Name every object exactly as the check expects. Oracle keeps unquoted names in UPPER CASE: checks compare with upper case names. The learner may work in the SQL window, an interactive sqlplus session or a heredoc; all must pass. A task that needs a file (a spooled result, a .sql script) says to use the terminal.
- "check": bash run as USER after the learner works. exit 0 = solved, non-zero = not yet. Read the RESULT from the database (USER_TABLES, USER_TAB_COLUMNS, USER_CONSTRAINTS, USER_OBJECTS with status = 'VALID', USER_DB_LINKS, the rows themselves, or call the learner's function), never the exact SQL typed. Accept every correct way. Use this shape:
    out=$(sqlplus -s -l "$ORA_USER/$ORA_PASS@lab" <<'SQL'
    SET HEADING OFF FEEDBACK OFF PAGESIZE 0 VERIFY OFF TRIMSPOOL ON
    WHENEVER SQLERROR EXIT FAILURE
    SELECT COUNT(*) FROM user_tables WHERE table_name = 'ORDERS_E1';
    EXIT
    SQL
    ) || { echo "Not yet: the table ORDERS_E1 is missing."; exit 1; }
    [ "$(echo $out)" = "1" ] || { echo "Not yet: ..."; exit 1; }
  Squeeze spaces before comparing (echo $out). A missing object makes sqlplus fail with ORA-00942: handle it with || as above. Compute expected values in SQL from the data, never hard-code them. On failure print one short, helpful sentence to stdout. A check only reads: never INSERT, UPDATE, DELETE, DROP or COMMIT in a check.
- "solution": bash run as USER: the sqlplus commands that solve the task using ONLY known concepts and today's concepts; the check must then pass. COMMIT after DML.
- Each exercise is checked on its own fresh, empty user: a task may rely only on what its own setup made (and Oracle built-ins like DUAL).
- "hints": 1-3, from gentle to almost-the-answer.
- Example blocks: "command" is bash run as user, usually ONE sqlplus -s heredoc and nothing else: then its Run button opens the SQL inside in the SQL window (SET, COLUMN and EXIT lines are dropped there). Add shell around it (cat, a second command) only when the example is about the terminal; its real output is captured and shown, so keep it short and readable (SET LINESIZE 120 PAGESIZE 50, COLUMN x FORMAT A20). An example's optional "setup" (root) makes its own objects, named with the prefix ex_. Examples run one after another in one schema; they never use an exercise's objects. An example that shows an ORA- error on purpose uses WHENEVER SQLERROR EXIT FAILURE and sets "expect_error": true.`

// OraclePack teaches Oracle SQL, PL/SQL and DB links with sqlplus.
var OraclePack = Pack{
	ID:         "oracle",
	Subject:    "Oracle SQL",
	School:     "hands-on Oracle SQL and PL/SQL school",
	Env:        LAB + "\n" + oracleEnv,
	EnvName:    "lab machine and its Oracle database",
	ConceptIDs: `Concept ids are stable and lowercase: "sql.<keyword>" for SQL (sql.select, sql.group-by, sql.merge), "plsql.<feature>" for PL/SQL (plsql.cursor, plsql.exception, plsql.bulk-collect), "sqlplus.<command>" for sqlplus commands (sqlplus.set.linesize, sqlplus.spool, sqlplus.describe), "ora.<feature>" for Oracle objects and features (ora.sequence, ora.dual, ora.dblink, ora.dblink.connected-user, ora.synonym), "ora.concept.<idea>" for ideas (ora.concept.schema, ora.concept.pdb, ora.concept.tnsnames). Shell commands keep "cmd.<command>" ids (cmd.ls). Dots between parts, "-" inside words. Reuse an existing id from the catalog when it means the same thing.`,
	LabRule:    `Set lab:"concept" only for days whose subject cannot run here: work that needs DBA or SYS rights (creating users, roles, tablespaces, init parameters, RMAN backup, Data Pump, ASM, RAC, PUBLIC links and synonyms, V$ views) or tools the lab lacks (SQL Developer, SQLcl). Everything a schema owner can do runs in the lab, DB links between LAB and REMOTE included: set "terminal".`,
	Instructor: "an expert Oracle SQL and PL/SQL instructor and DBA",
	Teaching: teachFirst + `
- Very short paragraphs (1-3 sentences), concrete examples, one idea at a time. Explain WHY in one line, then HOW.
- Learners mostly type SQL in the SQL window and see a grid. Say when something needs the terminal (sqlplus commands, scripts, SPOOL). After DML, remind them to COMMIT, or the check (another session) cannot see the rows.
- For sqlplus itself (connect strings, SET LINESIZE, PAGESIZE, COLUMN ... FORMAT, SPOOL, @script, substitution variables), show what sqlplus prints in the terminal.
- When a common ORA- error fits the topic (ORA-00942, ORA-00001, ORA-01403, ORA-02291, ORA-12154 ...), show it once and say how to fix it.
- DB links: show the different ways (fixed user CONNECT TO ... IDENTIFIED BY, connected user, CURRENT_USER, tnsnames alias, EZConnect, full connect descriptor), querying table@link, synonyms over links, DML over a link and COMMIT, USER_DB_LINKS, closing a link (ALTER SESSION CLOSE DATABASE LINK). Spread them over the days that fit.
` + teachOrder + `
- 3 to 6 exercises. Realistic data (orders, employees, invoices, branches in two cities, bank accounts), not foo/bar.
- If today's lab is "concept" (DBA work the learner cannot run), say so briefly, show realistic sqlplus output inside explain markdown code blocks, use quizzes, and only exercises that do work for a schema owner (or none).`,
	Contract:   oracleContract,
	Schema:     SCHEMA,
	Scope:      `Oracle SQL and PL/SQL with sqlplus, from zero to advanced: sqlplus basics (connect, SET, COLUMN, DESCRIBE, scripts with @ and @@, SPOOL, substitution variables), SELECT, WHERE, ORDER BY, single row functions (strings, numbers, dates, NVL, CASE, DECODE), joins (ANSI and the old (+) syntax), GROUP BY and HAVING, subqueries, set operators, DDL and data types, constraints, DML and transactions (COMMIT, ROLLBACK, SAVEPOINT), sequences and identity columns, views, synonyms, indexes, the data dictionary (USER_ and ALL_ views), analytic functions, hierarchical queries (CONNECT BY), MERGE, PL/SQL blocks, variables, control flow, cursors, exceptions, procedures, functions, packages, triggers, collections and BULK COLLECT, dynamic SQL, DB links between two databases (every way to create and use them, distributed queries and DML, synonyms and views over links, materialized views over a link), sqlplus scripting from bash, EXPLAIN PLAN and tuning basics. DBA work (users, tablespaces, RMAN, Data Pump, init parameters, public links) is taught only as concept days.`,
	Foundation: `"first steps with Oracle SQL and sqlplus": what a database, a user and a schema are, connecting with sqlplus, SELECT from DUAL, CREATE TABLE, INSERT, SELECT, COMMIT`,
	Audience:   "database developers and DBAs",
}

func init() { packs["oracle"] = OraclePack }
