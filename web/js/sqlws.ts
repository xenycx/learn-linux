// The SQL window on Oracle days, like a desktop SQL tool: tabs, an editor,
// Run, a results grid, objects, Commit and Rollback. Statements run on the
// server, in a session it keeps open for this page (one per database, LAB
// and REMOTE): one request per Run, and a transaction lasts until Commit.
// Only sqlplus commands the server does not know (VAR, PRINT, @, SPOOL ...)
// go to the learner's own sqlplus in the lab, which prints CSV; this file
// turns that into grids too.
import { lab, type Proc } from './lab';
import { icon } from './icons';

type T = Record<string, string>;
type Db = 'lab' | 'remote';
type Kind = 'query' | 'dml' | 'ddl' | 'plsql' | 'plus' | 'tx';
export type Stmt = { text: string; kind: Kind; from: number; to: number; skip?: 'format' | 'term' | 'session' };
type Cell = string | null;
type Result = {
	stmt: Stmt;
	ok: boolean;
	skipped?: boolean;
	message: string;
	output?: string;
	cols?: string[];
	rows?: Cell[][];
	num?: boolean[];
	limited?: boolean;
	errLine?: number;
	ms: number;
};

// ---------- splitting a script into statements ----------

const PLUS =
	/^(?:SET|SHO|SHOW|DESC|DESCRIBE|PRO|PROMPT|COL|COLUMN|SPO|SPOOL|EXEC|EXECUTE|VAR|VARIABLE|PRI|PRINT|CL|CLEAR|BRE|BREAK|COMP|COMPUTE|TTI|TTITLE|BTI|BTITLE|DEF|DEFINE|UNDEF|UNDEFINE|ACC|ACCEPT|WHENEVER|REM|REMARK|CONN|CONNECT|DISC|DISCONNECT|EXIT|QUIT|STA|START|HO|HOST|PAU|PAUSE|TIMI|TIMING|SAV|SAVE|GET|ED|EDIT|PASSW|PASSWORD|STORE|HIST|HISTORY|ATTRIBUTE|REPHEADER|REPFOOTER)(?=\s|;|$)|^[@!]/i;
const SQL_SET = /^SET\s+(?:TRANSACTION|CONSTRAINTS?|ROLE)\b/i;
const PLSQL = /^(?:DECLARE|BEGIN|<<)|^CREATE\s+(?:OR\s+REPLACE\s+)?(?:(?:NON)?EDITIONABLE\s+)?(?:PROCEDURE|FUNCTION|PACKAGE|TRIGGER|TYPE|LIBRARY)\b/i;
const SKIP_FORMAT = /^(?:SET|COL|COLUMN|TTI|TTITLE|BTI|BTITLE|BRE|BREAK|COMP|COMPUTE|CL|CLEAR|ATTRIBUTE|REPHEADER|REPFOOTER)\b/i;
const SKIP_SESSION = /^(?:EXIT|QUIT|DISC|DISCONNECT|CONN|CONNECT|PASSW|PASSWORD|WHENEVER)\b/i;
const SKIP_TERM = /^(?:ED|EDIT|PAU|PAUSE|ACC|ACCEPT|HO|HOST|HIST|HISTORY)\b|^!/i;
// SET lines the window keeps: they change what runs, not how it looks.
const SET_KEEP = /^SET\s+(?:SERVEROUT|SERVEROUTPUT|DEFINE|ESCAPE|AUTOCOMMIT|AUTO|TIMING)\b/i;

function kindOf(head: string): Kind {
	const w = /^\(*\s*([A-Za-z]+)/.exec(head)?.[1]?.toUpperCase() ?? '';
	if (w === 'SELECT' || w === 'WITH') return 'query';
	if (w === 'INSERT' || w === 'UPDATE' || w === 'DELETE' || w === 'MERGE') return 'dml';
	if (w === 'COMMIT' || w === 'ROLLBACK' || w === 'SAVEPOINT') return 'tx';
	return 'ddl';
}

/** Splits a script the way sqlplus reads it: SQL ends at ";" or a "/" line,
 *  PL/SQL at a "/" line, sqlplus commands at the end of their line. */
export function split(src: string): Stmt[] {
	const out: Stmt[] = [];
	const gap = /\s+|--[^\n]*|\/\*[\s\S]*?(?:\*\/|$)/y;
	const slashLine = /^[ \t]*\/[ \t]*$/m;
	let i = 0;
	const n = src.length;
	while (i < n) {
		// space, comments and stray "/" lines between statements
		gap.lastIndex = i;
		const g = gap.exec(src);
		if (g && g[0].length) {
			i += g[0].length;
			continue;
		}
		if (src[i] === '/' && (i === 0 || src[i - 1] === '\n') && /^\/[ \t]*(\n|$)/.test(src.slice(i, i + 40))) {
			i = src.indexOf('\n', i) < 0 ? n : src.indexOf('\n', i) + 1;
			continue;
		}
		const from = i;
		const head = src.slice(i, i + 120);
		if (PLUS.test(head) && !SQL_SET.test(head)) {
			let end = i;
			for (;;) {
				const nl = src.indexOf('\n', end);
				const lineEnd = nl < 0 ? n : nl;
				if (/\s-\s*$/.test(src.slice(end, lineEnd)) && nl >= 0) end = nl + 1;
				else {
					end = lineEnd;
					break;
				}
			}
			const text = src.slice(from, end).trim().replace(/;$/, '');
			const st: Stmt = { text, kind: 'plus', from, to: end };
			if (SKIP_FORMAT.test(text) && !SET_KEEP.test(text)) st.skip = 'format';
			else if (SKIP_SESSION.test(text)) st.skip = 'session';
			else if (SKIP_TERM.test(text)) st.skip = 'term';
			out.push(st);
			i = end;
			continue;
		}
		if (PLSQL.test(head)) {
			const rest = src.slice(i);
			const m = slashLine.exec(rest);
			const end = m ? i + m.index : n;
			out.push({ text: src.slice(from, end).trim(), kind: 'plsql', from, to: end });
			i = m ? end + m[0].length : n;
			continue;
		}
		// SQL: up to ";" outside quotes and comments, or a "/" line
		let k = i;
		let end = -1;
		let next = n;
		while (k < n) {
			const c = src[k];
			if (c === "'") {
				const q = (k > 0 && /[qQ]/.test(src[k - 1]) && !/\w/.test(src[k - 2] ?? '')) ? src[k + 1] : '';
				if (q) {
					const close = ({ '[': ']', '(': ')', '{': '}', '<': '>' } as Record<string, string>)[q] ?? q;
					const e = src.indexOf(close + "'", k + 2);
					k = e < 0 ? n : e + 2;
				} else {
					k++;
					while (k < n && !(src[k] === "'" && src[k + 1] !== "'")) k += src[k] === "'" ? 2 : 1;
					k++;
				}
				continue;
			}
			if (c === '"') {
				const e = src.indexOf('"', k + 1);
				k = e < 0 ? n : e + 1;
				continue;
			}
			if (c === '-' && src[k + 1] === '-') {
				const e = src.indexOf('\n', k);
				k = e < 0 ? n : e;
				continue;
			}
			if (c === '/' && src[k + 1] === '*') {
				const e = src.indexOf('*/', k + 2);
				k = e < 0 ? n : e + 2;
				continue;
			}
			if (c === ';') {
				end = k;
				next = k + 1;
				break;
			}
			if (c === '\n' && /^[ \t]*\/[ \t]*(\n|$)/.test(src.slice(k + 1, k + 40))) {
				end = k;
				const e = src.indexOf('\n', k + 1);
				next = e < 0 ? n : e + 1;
				break;
			}
			k++;
		}
		if (end < 0) end = n;
		const text = src.slice(from, end).trim();
		if (text) out.push({ text, kind: kindOf(text), from, to: end });
		i = next;
	}
	return out;
}

/** The SQL inside an example that is only one sqlplus heredoc, or null. */
export function heredocSQL(cmd: string): { db: Db; sql: string } | null {
	const m = /^sqlplus\b[^\n<]*?@(lab|remote)\b[^\n<]*<<-?\s*(['"]?)(\w+)\2[ \t]*\n([\s\S]*?)\n[ \t]*\3[ \t]*$/i.exec(cmd.trim());
	if (!m) return null;
	const body = m[4];
	if (/\$\w|\$\{/.test(body) && m[2] === '') return null; // needs the shell
	// Leave out the lines the window would skip anyway (SET, COLUMN, EXIT ...).
	const keep = split(body).filter((s) => !s.skip);
	if (!keep.length || keep.some((s) => /^SPO(OL)?\b/i.test(s.text))) return null;
	const sql = keep.map((s) => body.slice(s.from, s.to).trim() + (s.kind === 'plsql' ? '\n/' : s.kind === 'plus' ? '' : ';')).join('\n\n');
	return { db: m[1].toLowerCase() as Db, sql };
}

/** A script that is only sqlplus heredocs, one after another, as their SQL;
 *  null if anything else is in it. */
export function sqlplusParts(script: string): { db: Db; sql: string }[] | null {
	const re = /^[ \t]*sqlplus\b[^\n]*<<-?\s*(['"]?)(\w+)\1[ \t]*\n[\s\S]*?\n[ \t]*\2[ \t]*$/gm;
	const parts: { db: Db; sql: string }[] = [];
	let rest = script;
	for (const m of script.matchAll(re)) {
		const q = heredocSQL(m[0]);
		if (!q) return null;
		parts.push(q);
		rest = rest.replace(m[0], '');
	}
	return parts.length && !rest.trim() ? parts : null;
}

// ---------- CSV from sqlplus (SET MARKUP CSV ON QUOTE ON) ----------

function csv(text: string): { v: string; q: boolean }[][] {
	const rows: { v: string; q: boolean }[][] = [];
	let row: { v: string; q: boolean }[] = [];
	let i = 0;
	const n = text.length;
	while (i <= n) {
		let v = '';
		let q = false;
		if (text[i] === '"') {
			q = true;
			i++;
			for (;;) {
				const e = text.indexOf('"', i);
				if (e < 0) {
					v += text.slice(i);
					i = n;
					break;
				}
				v += text.slice(i, e);
				if (text[e + 1] === '"') {
					v += '"';
					i = e + 2;
				} else {
					i = e + 1;
					break;
				}
			}
		} else {
			let e = i;
			while (e < n && text[e] !== ',' && text[e] !== '\n') e++;
			v = text.slice(i, e);
			i = e;
		}
		row.push({ v, q });
		if (text[i] === ',') {
			i++;
			continue;
		}
		rows.push(row);
		row = [];
		i++;
		if (i >= n) break;
	}
	return rows;
}

const ERR = /^(?:ERROR at line (\d+):|ORA-\d{5}|SP2-\d{4}|PLS-\d{5}|Warning: .* with compilation errors)/m;
const FOOT = /\n*(?:no rows selected|(\d+) rows? selected\.( \(rowlimit reached\))?)\s*$/;

function parse(stmt: Stmt, raw: string, t: T): Omit<Result, 'ms'> {
	const text = raw.replace(/\r/g, '').replace(/^\n+/, '').replace(/\s+$/, '');
	const err = ERR.exec(text);
	if (err) {
		// Compile errors (SHOW ERRORS) come as CSV: "LINE/COL","ERROR".
		const lines = text.split('\n');
		const ci = lines.findIndex((l) => l.startsWith('"LINE/COL"'));
		let message = text;
		let errLine = err[1] ? Number(err[1]) : undefined;
		if (ci >= 0) {
			const rs = csv(lines.slice(ci + 1).join('\n')).filter((r) => r.length >= 2);
			message = lines.slice(0, ci).filter((l) => l && !l.startsWith('Errors for')).join('\n') + '\n' + rs.map((r) => `${r[0].v}  ${r[1].v}`).join('\n');
			const first = rs[0]?.[0].v.split('/')[0];
			if (first) errLine = Number(first);
		} else {
			message = lines.filter((l) => !/^\s*\*\s*$/.test(l) && !/^Help: https/.test(l)).join('\n');
			// the "ERROR at line" block starts after the echoed statement
			const at = message.search(/ERROR at line|ORA-|SP2-|PLS-/);
			if (at > 0) message = message.slice(at);
		}
		return { stmt, ok: false, message: message.trim(), errLine };
	}
	if (stmt.kind === 'query') {
		const f = FOOT.exec(text);
		if (f) {
			const body = text.slice(0, f.index);
			if (!f[1]) return { stmt, ok: true, message: t.sqlNoRows, cols: [], rows: [] };
			const recs = csv(body);
			const head = recs.shift() ?? [];
			const cols = head.map((c) => c.v);
			const rows = recs.map((r) => r.map((c) => (!c.q && c.v === '' ? null : c.v)));
			const num = cols.map((_, ci) => recs.length > 0 && recs.every((r) => r[ci] && (r[ci].v === '' || (!r[ci].q && /^-?[\d.,E+-]+$/i.test(r[ci].v)))));
			const n = rows.length;
			return { stmt, ok: true, message: rowsText(n, t) + (f[2] ? ` (${t.sqlLimited.replace('{n}', String(n))})` : ''), cols, rows, num, limited: !!f[2] };
		}
	}
	// DESCRIBE prints a fixed width table: the dashes show the columns.
	if (stmt.kind === 'plus' && /^DESC(RIBE)?\b/i.test(stmt.text)) {
		const ls = text.split('\n');
		const di = ls.findIndex((l) => /^\s*-+( +-+)+\s*$/.test(l));
		if (di > 0) {
			const starts = [...ls[di].matchAll(/-+/g)].map((m) => m.index!);
			const cut = (l: string) => starts.map((a, i) => l.slice(a, starts[i + 1] ?? l.length).trim());
			const rows = ls.slice(di + 1).filter((l) => l.trim()).map(cut);
			return { stmt, ok: true, message: rowsText(rows.length, t), cols: cut(ls[di - 1]), rows, num: starts.map(() => false) };
		}
	}
	// PL/SQL: DBMS_OUTPUT lines come before the "completed" line.
	const lines = text.split('\n');
	const last = [...lines].reverse().find((l) => l.trim()) ?? '';
	const before = lines.slice(0, lines.lastIndexOf(last)).join('\n').trim();
	if (stmt.kind === 'plsql' || stmt.kind === 'plus') {
		if (/^(Procedure|Function|Package|Package body|Trigger|Type|Type body|Library) (created|altered)\.$/.test(lines[0] ?? '') && last === 'No errors.')
			return { stmt, ok: true, message: lines[0] };
		if (stmt.kind === 'plsql') return { stmt, ok: true, message: last || t.sqlDone, output: before || undefined };
		return { stmt, ok: true, message: t.sqlDone, output: text || undefined };
	}
	return { stmt, ok: true, message: last || t.sqlDone, output: before || undefined };
}

function rowsText(n: number, t: T) {
	return n === 0 ? t.sqlNoRows : n === 1 ? t.sqlRow1 : t.sqlRows.replace('{n}', String(n));
}

// ---------- one sqlplus session in the lab ----------

const INIT = `SET MARKUP CSV ON QUOTE ON
SET FEEDBACK 1 SERVEROUTPUT ON SIZE UNLIMITED FORMAT WRAPPED SQLBLANKLINES ON DEFINE OFF VERIFY OFF ECHO OFF TAB OFF PAGESIZE 50000 LINESIZE 160 TRIMOUT ON NULL '' ROWLIMIT 500 HEADING ON
ALTER SESSION SET nls_date_format = 'YYYY-MM-DD HH24:MI:SS';
`;

class Session {
	pty: Proc | null = null;
	private input: WritableStreamDefaultWriter<Uint8Array | string> | null = null;
	pending = false;
	private buf = '';
	private wait: { mark: string; res: (s: string) => void; rej: (e: Error) => void } | null = null;
	private chain: Promise<unknown> = Promise.resolve();
	private opening: Promise<void> | null = null;
	private seq = 0;
	constructor(readonly db: Db) {}

	private open(): Promise<void> {
		if (this.pty) return Promise.resolve();
		this.opening ??= (async () => {
			const pty = await lab.spawnProc(`exec sqlplus -s -l "$ORA_USER/$ORA_PASS@${this.db}" 2>&1`);
			this.pty = pty;
			this.input = pty.stdin.getWriter();
			this.buf = '';
			this.pending = false;
			const read = async (stream: ReadableStream<Uint8Array>) => {
				const dec = new TextDecoder();
				const reader = stream.getReader();
				for (;;) {
					const { value, done } = await reader.read().catch(() => ({ value: undefined, done: true }));
					if (done) break;
					if (value) {
						this.buf += dec.decode(value, { stream: true });
						this.pump();
					}
				}
			};
			void read(pty.stdout);
			void read(pty.stderr);
			const gone = () => {
				if (this.pty !== pty) return;
				this.pty = null;
				this.input = null;
				const w = this.wait;
				this.wait = null;
				w?.rej(new Error(this.buf.trim().split('\n').filter((l) => /ORA-|SP2-|ERROR/.test(l)).join('\n') || 'sqlplus ended'));
			};
			pty.ended.then(gone, gone);
			await this.send(INIT);
		})().finally(() => (this.opening = null));
		return this.opening;
	}

	private pump() {
		const w = this.wait;
		if (!w) return;
		// the marker is a line of its own
		let at = 0;
		if (!this.buf.startsWith(w.mark + '\n')) {
			const i = this.buf.indexOf('\n' + w.mark + '\n');
			if (i < 0) return;
			at = i + 1;
		}
		const text = this.buf.slice(0, at);
		this.buf = this.buf.slice(at + w.mark.length + 1);
		this.wait = null;
		w.res(text);
	}

	/** Writes a piece of script and waits for its output. */
	private send(script: string): Promise<string> {
		const input = this.input;
		if (!this.pty || !input) return Promise.reject(new Error('no session'));
		const mark = `<<LW:${++this.seq}>>`;
		return new Promise<string>((res, rej) => {
			this.wait = { mark, res, rej };
			input.write(script.replace(/\n?$/, '\n') + `PROMPT ${mark}\n`).catch((e: unknown) => rej(e as Error));
			this.pump();
		});
	}

	/** Runs fn alone on this session (runs never overlap). */
	use<R>(fn: (send: (s: string) => Promise<string>) => Promise<R>): Promise<R> {
		const job = this.chain.then(async () => {
			await this.open();
			return fn((s) => this.send(s));
		});
		this.chain = job.catch(() => {});
		return job;
	}

	async checkTx(send: (s: string) => Promise<string>) {
		const out = await send(`SELECT 'LWTX' || NVL2(dbms_transaction.local_transaction_id, 1, 0) AS tx FROM dual;`);
		this.pending = /LWTX1/.test(out);
	}

	/** SIGINT stops the statement; if sqlplus does not come back, the session is dropped. */
	stop() {
		const pty = this.pty;
		if (!pty) return;
		pty.kill('INT');
		setTimeout(() => {
			if (this.pty === pty && this.wait) {
				this.pty = null;
				this.input = null;
				void pty.close().catch(() => {});
				const w = this.wait;
				this.wait = null;
				w?.rej(new Error('stopped'));
			}
		}, 3000);
	}
}

// ---------- the server's session ----------

/** sqlplus commands the server runs itself; the rest need real sqlplus. */
const SERVER_PLUS = /^(?:DESC|DESCRIBE|PRO|PROMPT|EXEC|EXECUTE|SHO|SHOW|SET|REM|REMARK)\b/i;
const onServer = (s: Stmt) => s.skip != null || s.kind !== 'plus' || SERVER_PLUS.test(s.text);

type ServerResult = { ok: boolean; message: string; output?: string; cols?: string[]; num?: boolean[]; rows?: Cell[][]; query?: boolean; limited?: boolean; errLine?: number; ms: number };

/** The page's id: its sessions on the server are its own. */
const SID = (crypto.randomUUID?.() ?? Math.random().toString(36).slice(2) + Date.now().toString(36)).replace(/[^A-Za-z0-9-]/g, '');

// A second session per page for lesson setups (an example's tables), so a
// setup's COMMIT or DDL never touches what the learner has open.
const PREP_SID = SID.slice(0, 40) + '-prep';

class ServerDb {
	pending = false;
	opened = false;
	private chain: Promise<unknown> = Promise.resolve();
	constructor(
		readonly db: Db,
		readonly sid = SID
	) {}

	/** Runs statements alone on this session (runs never overlap). */
	run(stmts: Stmt[]): Promise<ServerResult[]> {
		const job = this.chain.then(async () => {
			const r = await fetch('/api/oracle/sql', {
				method: 'POST',
				credentials: 'same-origin',
				headers: { 'Content-Type': 'application/json' },
				body: JSON.stringify({ sid: this.sid, db: this.db, stmts: stmts.map((x) => ({ text: payloadText(x), kind: x.kind })) })
			});
			const j = (await r.json().catch(() => ({}))) as { results?: ServerResult[]; pending?: boolean; error?: string };
			if (!r.ok || !j.results) throw new Error(r.status === 401 ? 'guest' : j.error || 'down');
			this.opened = true;
			this.pending = !!j.pending;
			return j.results;
		});
		this.chain = job.catch(() => {});
		return job;
	}

	stop() {
		void fetch('/api/oracle/sql/stop', { method: 'POST', credentials: 'same-origin', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ sid: this.sid, db: this.db }) }).catch(() => {});
	}
}

/** A statement's text for the server: PL/SQL without its "/" line. */
function payloadText(s: Stmt): string {
	if (s.kind === 'plsql') return s.text.replace(/\n[ \t]*\/[ \t]*$/, '');
	return s.text;
}

/** What to write for one statement. */
function payload(s: Stmt): string {
	if (s.kind === 'plus') return s.text;
	if (s.kind === 'plsql') {
		const create = /^CREATE\b/i.test(s.text);
		return s.text.replace(/\n[ \t]*\/[ \t]*$/, '') + '\n/' + (create ? '\nSHOW ERRORS' : '');
	}
	return s.text.replace(/;\s*$/, '') + '\n/';
}

// ---------- the window ----------

// page: the day a lesson tab (Example, Try it, Task) belongs to. Free tabs
// have none and show on every page.
type Tab = { id: number; name: string; db: Db; text: string; page?: string };
type Saved = { tabs: Tab[]; active: number; mode: 'sql' | 'term'; resH: number; objects: boolean };

const KEY = 'sqlws:v1';
const KW =
	'SELECT FROM WHERE AND OR NOT NULL IS IN EXISTS BETWEEN LIKE AS ON JOIN INNER LEFT RIGHT FULL OUTER CROSS NATURAL USING GROUP BY HAVING ORDER ASC DESC NULLS FIRST LAST DISTINCT UNIQUE ALL ANY UNION INTERSECT MINUS EXCEPT INSERT INTO VALUES UPDATE SET DELETE MERGE MATCHED WHEN THEN ELSE END CASE CREATE OR REPLACE ALTER DROP TRUNCATE RENAME TABLE VIEW INDEX SEQUENCE SYNONYM DATABASE LINK CONNECT TO IDENTIFIED USING PUBLIC PRIMARY FOREIGN KEY REFERENCES CONSTRAINT CHECK DEFAULT COMMIT ROLLBACK SAVEPOINT GRANT REVOKE BEGIN DECLARE EXCEPTION IF ELSIF LOOP FOR WHILE EXIT RETURN RETURNS PROCEDURE FUNCTION PACKAGE BODY TRIGGER TYPE IS CURSOR OPEN FETCH CLOSE BULK COLLECT FORALL RAISE OTHERS NO_DATA_FOUND TOO_MANY_ROWS PRAGMA AUTONOMOUS_TRANSACTION EXECUTE IMMEDIATE BEFORE AFTER EACH ROW OF NEW OLD WITH RECURSIVE PRIOR START LEVEL ROWNUM ROWID FETCH NEXT ROWS ONLY OFFSET PARTITION OVER IF EXISTS PURGE CASCADE CONSTRAINTS MATERIALIZED REFRESH COMPLETE FAST DEMAND COMMENT COLUMN ADD MODIFY GENERATED ALWAYS IDENTITY NUMBER VARCHAR2 CHAR DATE TIMESTAMP CLOB BLOB INTEGER BOOLEAN TRUE FALSE PLS_INTEGER ROWTYPE DBMS_OUTPUT PUT_LINE EXPLAIN PLAN'.split(
		' '
	);
const KWS = new Set(KW);
const esc = (s: string) => s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');

function highlight(src: string): string {
	const re = /(--[^\n]*|\/\*[\s\S]*?(?:\*\/|$))|('(?:[^']|'')*'?)|("[^"\n]*"?)|(\b\d+(?:\.\d+)?\b)|([A-Za-z_][A-Za-z0-9_$#]*)/g;
	let out = '';
	let last = 0;
	for (let m: RegExpExecArray | null; (m = re.exec(src)); ) {
		out += esc(src.slice(last, m.index));
		const [w] = m;
		if (m[1]) out += `<i class="c">${esc(w)}</i>`;
		else if (m[2]) out += `<i class="s">${esc(w)}</i>`;
		else if (m[3]) out += `<i class="q">${esc(w)}</i>`;
		else if (m[4]) out += `<i class="n">${esc(w)}</i>`;
		else if (KWS.has(w.toUpperCase())) out += `<i class="k">${esc(w)}</i>`;
		else out += esc(w);
		last = m.index + w.length;
	}
	return out + esc(src.slice(last)) + '\n';
}

const I = {
	play: icon('play', 14),
	stop: icon('stop', 14),
	plus: icon('plus', 14),
	x: icon('x', 12),
	tree: icon('tree', 14),
	refresh: icon('redo', 13),
	ok: icon('check', 13),
	bad: icon('warn-circle', 13),
	skip: icon('minus', 13)
};

export type SqlWorkspace = {
	mode(): 'sql' | 'term';
	setMode(m: 'sql' | 'term'): void;
	focus(): void;
	/** Opens an example's SQL in its tab and runs it; resolves when the result is in. */
	openExample(name: string, db: Db, sql: string): Promise<void>;
	/** Opens (or picks) the tab of a query task; start is its first text. */
	openTask(name: string, db: Db, start: string): void;
	/** The learner's SELECT for a task: from its own tab, else the open tab.
	 *  The query under the cursor wins, else the last one. */
	queryFor(name: string): string | null;
	/** Changes that are not committed yet, in either database. */
	pending(): boolean;
	/** Runs a lesson setup (sqlplus heredocs only) on the server, in a
	 *  session of its own, and commits: a few ms instead of sqlplus in the
	 *  lab. null: the script needs the lab. Resolves false on an error. */
	prep(script: string): Promise<boolean> | null;
};

export function mountSqlWorkspace(o: { dock: HTMLElement; term: HTMLElement; head: HTMLElement; grid: HTMLElement; t: T; signedIn: boolean; page: string; onMode: (m: 'sql' | 'term') => void }): SqlWorkspace {
	const t = o.t;
	const sessions: Record<Db, Session> = { lab: new Session('lab'), remote: new Session('remote') };
	const server: Record<Db, ServerDb> = { lab: new ServerDb('lab'), remote: new ServerDb('remote') };
	const prepDb: Record<Db, ServerDb> = { lab: new ServerDb('lab', PREP_SID), remote: new ServerDb('remote', PREP_SID) };
	const pendingIn = (db: Db) => server[db].pending || sessions[db].pending;
	if (o.signedIn) {
		// Log in ahead of the first Run, and let the page's sessions go with it.
		void fetch('/api/oracle/sql/warm', { method: 'POST', credentials: 'same-origin', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ sid: SID }) }).catch(() => {});
		addEventListener('pagehide', () => {
			for (const sid of [SID, PREP_SID]) navigator.sendBeacon?.('/api/oracle/sql/close', new Blob([JSON.stringify({ sid })], { type: 'application/json' }));
		});
	}
	let saved: Saved = { tabs: [{ id: 1, name: 'SQL 1', db: 'lab', text: '' }], active: 1, mode: 'sql', resH: 220, objects: false };
	try {
		const s = JSON.parse(localStorage.getItem(KEY) ?? '') as Saved;
		if (s.tabs?.length) saved = { ...saved, ...s };
	} catch {}
	// Only free tabs and this day's lesson tabs show here.
	const mine = (x: Tab) => !x.page || x.page === o.page;
	const shown = () => saved.tabs.filter(mine);
	if (!shown().length) saved.tabs.push({ id: Math.max(0, ...saved.tabs.map((x) => x.id)) + 1, name: 'SQL 1', db: 'lab', text: '' });
	if (!saved.tabs.some((x) => x.id === saved.active && mine(x))) saved.active = shown()[0].id;
	// A lesson tab of this day by name. Tabs from before lesson tabs had a
	// page are dropped: they could hold another day's SQL.
	const lessonTab = (name: string) => {
		for (const x of saved.tabs) if (!x.page && x.name === name) results.delete(x.id);
		saved.tabs = saved.tabs.filter((x) => x.page || x.name !== name);
		return saved.tabs.find((x) => x.page === o.page && x.name === name);
	};
	const results = new Map<number, { list: Result[]; pick: number; errLines: Set<number> }>();
	const save = () => localStorage.setItem(KEY, JSON.stringify(saved));
	let running: { stop(): void } | null = null;

	// mode switch in the dock head
	const sw = document.createElement('div');
	sw.className = 'sqw-mode';
	sw.setAttribute('role', 'tablist');
	sw.innerHTML = `<button type="button" role="tab" data-mode="sql">${t.sqlMode}</button><button type="button" role="tab" data-mode="term">${t.sqlTerminal}</button>`;
	o.head.querySelector('.state')?.before(sw);

	const root = document.createElement('div');
	root.className = 'sqlws';
	root.innerHTML = `
<div class="sqw-tabs" role="tablist"></div>
<div class="sqw-bar">
  <button type="button" class="btn small go sqw-run" title="${esc(t.sqlRunTip)}">${I.play}<span>${t.sqlRun}</span><kbd>F8</kbd></button>
  <button type="button" class="btn small plain sqw-stop" hidden>${I.stop}<span>${t.sqlStop}</span></button>
  <div class="sqw-db" role="radiogroup" title="${esc(t.sqlDbTip)}"><button type="button" data-db="lab">LAB</button><button type="button" data-db="remote">REMOTE</button></div>
  <button type="button" class="btn small plain sqw-objs" aria-pressed="false">${I.tree}<span>${t.sqlObjects}</span></button>
  <span class="sqw-tx" hidden><b>${t.sqlPending}</b><button type="button" class="btn small" data-tx="COMMIT">${t.sqlCommit}</button><button type="button" class="btn small plain" data-tx="ROLLBACK">${t.sqlRollback}</button></span>
  <span class="sqw-status num"></span>
</div>
<div class="sqw-main">
  <aside class="sqw-objects" hidden><div class="sqw-oh"><span>${t.sqlObjects}</span><button type="button" class="btn small plain" title="${t.sqlRefresh}" aria-label="${t.sqlRefresh}">${I.refresh}</button></div><div class="sqw-olist"></div></aside>
  <div class="sqw-work">
    <div class="sqw-ed"><div class="sqw-gutter" aria-hidden="true"></div><div class="sqw-code"><pre aria-hidden="true"></pre><textarea spellcheck="false" autocapitalize="off" autocomplete="off" aria-label="SQL"></textarea></div></div>
    <div class="sqw-split" role="separator" aria-orientation="horizontal" tabindex="0"></div>
    <div class="sqw-res"><div class="sqw-rtabs" role="tablist"></div><div class="sqw-rbody"></div></div>
  </div>
</div>`;
	o.term.after(root);
	const $ = <E extends HTMLElement = HTMLElement>(s: string) => root.querySelector<E>(s)!;
	const tabsEl = $('.sqw-tabs');
	const ta = $<HTMLTextAreaElement>('textarea');
	const pre = $('pre');
	const gutter = $('.sqw-gutter');
	const runBtn = $<HTMLButtonElement>('.sqw-run');
	const stopBtn = $<HTMLButtonElement>('.sqw-stop');
	const status = $('.sqw-status');
	const txEl = $('.sqw-tx');
	const rtabs = $('.sqw-rtabs');
	const rbody = $('.sqw-rbody');
	const res = $('.sqw-res');
	const objs = $('.sqw-objects');
	const olist = $('.sqw-olist');
	const objBtn = $('.sqw-objs');

	const tab = () => saved.tabs.find((x) => x.id === saved.active && mine(x)) ?? shown()[0];

	// ----- tabs -----
	function paintTabs() {
		tabsEl.replaceChildren(
			...shown().map((x) => {
				const b = document.createElement('div');
				b.className = 'sqw-tab' + (x.id === saved.active ? ' on' : '');
				b.setAttribute('role', 'tab');
				b.setAttribute('aria-selected', String(x.id === saved.active));
				b.tabIndex = 0;
				b.title = t.sqlRenameTip;
				b.innerHTML = `<span class="db ${x.db}">${x.db === 'lab' ? 'L' : 'R'}</span><span class="nm"></span>` + (shown().length > 1 ? `<button type="button" class="x" aria-label="${t.sqlCloseTab}">${I.x}</button>` : '');
				b.querySelector('.nm')!.textContent = x.name;
				b.addEventListener('click', (e) => {
					if ((e.target as HTMLElement).closest('.x')) return closeTab(x.id);
					pick(x.id);
				});
				b.addEventListener('keydown', (e) => e.key === 'Enter' && pick(x.id));
				b.addEventListener('dblclick', () => rename(b, x));
				return b;
			})
		);
		const add = document.createElement('button');
		add.type = 'button';
		add.className = 'sqw-add';
		add.title = add.ariaLabel = t.sqlNewTab;
		add.innerHTML = I.plus;
		add.addEventListener('click', () => newTab());
		tabsEl.append(add);
		tabsEl.querySelector('.on')?.scrollIntoView({ block: 'nearest', inline: 'nearest' });
	}
	function rename(el: HTMLElement, x: Tab) {
		const nm = el.querySelector<HTMLElement>('.nm')!;
		nm.contentEditable = 'plaintext-only';
		nm.focus();
		getSelection()?.selectAllChildren(nm);
		const done = () => {
			nm.contentEditable = 'false';
			x.name = (nm.textContent ?? '').trim().slice(0, 30) || x.name;
			save();
			paintTabs();
		};
		nm.addEventListener('blur', done, { once: true });
		nm.addEventListener('keydown', (e) => {
			if (e.key === 'Enter' || e.key === 'Escape') {
				e.preventDefault();
				nm.blur();
			}
		});
	}
	function newTab(text = '', name = '', db: Db = tab().db, page?: string) {
		const id = Math.max(0, ...saved.tabs.map((x) => x.id)) + 1;
		const n = shown().length + 1;
		saved.tabs.push({ id, name: name || `SQL ${n}`, db, text, ...(page ? { page } : {}) });
		pick(id);
		return id;
	}
	function closeTab(id: number) {
		const list = shown();
		const i = list.findIndex((x) => x.id === id);
		if (i < 0 || list.length < 2) return;
		saved.tabs = saved.tabs.filter((x) => x.id !== id);
		results.delete(id);
		if (saved.active === id) saved.active = list[i > 0 ? i - 1 : 1].id;
		pick(saved.active);
	}
	function pick(id: number) {
		saved.active = id;
		save();
		paintTabs();
		const x = tab();
		ta.value = x.text;
		paintEditor();
		paintDb();
		paintResults();
		if (!objs.hidden) void loadObjects();
		ta.focus({ preventScroll: true });
	}

	// ----- editor -----
	function paintEditor() {
		const r = results.get(saved.active);
		pre.innerHTML = highlight(ta.value);
		const n = ta.value.split('\n').length;
		let g = '';
		for (let i = 1; i <= n; i++) g += `<span${r?.errLines.has(i) ? ' class="bad"' : ''}>${i}</span>`;
		gutter.innerHTML = g;
		syncScroll();
	}
	function syncScroll() {
		pre.style.transform = `translate(${-ta.scrollLeft}px, ${-ta.scrollTop}px)`;
		gutter.style.transform = `translateY(${-ta.scrollTop}px)`;
	}
	ta.addEventListener('input', () => {
		tab().text = ta.value;
		save();
		paintEditor();
	});
	ta.addEventListener('scroll', syncScroll);
	ta.addEventListener('keydown', (e) => {
		if (e.key === 'F8' || ((e.ctrlKey || e.metaKey) && e.key === 'Enter')) {
			e.preventDefault();
			void run(e.key === 'F8' ? 'all' : 'one');
		} else if (e.key === 'Tab' && !e.shiftKey && !e.ctrlKey && !e.altKey) {
			e.preventDefault();
			document.execCommand('insertText', false, '  ');
		} else if (e.key === 'Escape' && running) running.stop();
	});

	// ----- database per tab -----
	function paintDb() {
		for (const b of root.querySelectorAll<HTMLButtonElement>('[data-db]')) b.setAttribute('aria-checked', String(b.dataset.db === tab().db));
		paintTx();
	}
	root.querySelector('.sqw-db')!.addEventListener('click', (e) => {
		const b = (e.target as HTMLElement).closest<HTMLButtonElement>('[data-db]');
		if (!b) return;
		tab().db = b.dataset.db as Db;
		save();
		paintTabs();
		paintDb();
		if (!objs.hidden) void loadObjects();
	});
	function paintTx() {
		txEl.hidden = !pendingIn(tab().db);
	}
	txEl.addEventListener('click', (e) => {
		const b = (e.target as HTMLElement).closest<HTMLButtonElement>('[data-tx]');
		if (b) void runTx(b.dataset.tx as 'COMMIT' | 'ROLLBACK');
	});
	/** Commit or Rollback: in every session of this database that has changes. */
	async function runTx(word: 'COMMIT' | 'ROLLBACK') {
		const db = tab().db;
		const st: Stmt = { text: word, kind: 'tx', from: 0, to: 0 };
		if (sessions[db].pending) await runStmts(tab().id, db, [st], true, true);
		if (server[db].pending || !sessions[db].pending) await runStmts(tab().id, db, [st], true);
	}

	// ----- running -----
	function setRunning(s: { stop(): void } | null) {
		running = s;
		runBtn.disabled = !!s;
		stopBtn.hidden = !s;
		root.classList.toggle('busy', !!s);
	}
	stopBtn.addEventListener('click', () => running?.stop());
	// Run uses the editor's selection if there is one, so focus goes back to
	// the editor (the selection stays visible and F8 keeps working).
	runBtn.addEventListener('click', () => {
		ta.focus({ preventScroll: true });
		void run('all');
	});
	// F8 and Ctrl+Enter also work when focus is elsewhere in the SQL window.
	root.addEventListener('keydown', (e) => {
		if (e.target === ta || (e.target as HTMLElement).closest('input, textarea, [contenteditable]')) return;
		if (e.key === 'F8' || ((e.ctrlKey || e.metaKey) && e.key === 'Enter')) {
			e.preventDefault();
			ta.focus({ preventScroll: true });
			void run(e.key === 'F8' ? 'all' : 'one');
		}
	});

	async function run(what: 'all' | 'one', src?: string, quiet = false) {
		if (running) return;
		if (!o.signedIn) {
			status.textContent = t.sqlGuest;
			return;
		}
		const x = tab();
		const id = x.id;
		let base = 0;
		let text = src ?? x.text;
		if (src == null) {
			const a = ta.selectionStart;
			const b = ta.selectionEnd;
			if (b > a) {
				base = a;
				text = x.text.slice(a, b);
			} else if (what === 'one') {
				const all = split(x.text);
				const hit = all.find((s) => a >= s.from && a <= s.to + 1) ?? [...all].reverse().find((s) => s.from <= a);
				if (hit) return runStmts(id, x.db, [hit], quiet);
			}
		}
		const stmts = split(text).map((s) => ({ ...s, from: s.from + base, to: s.to + base }));
		if (!stmts.length) {
			status.textContent = t.sqlEmpty;
			return;
		}
		return runStmts(id, x.db, stmts, quiet);
	}

	async function runStmts(id: number, db: Db, stmts: Stmt[], quiet: boolean, plus = false) {
		if (!plus && stmts.every(onServer)) return runOnServer(id, db, stmts, quiet);
		const s = sessions[db];
		setRunning(s);
		status.textContent = s.pty ? '…' : t.sqlConnecting.replace('{db}', db.toUpperCase());
		const start = performance.now();
		const list: Result[] = [];
		let changed = false;
		try {
			await s.use(async (send) => {
				for (const st of stmts) {
					if (st.skip) {
						list.push({ stmt: st, ok: true, skipped: true, message: st.skip === 'format' ? t.sqlSkipFormat : st.skip === 'term' ? t.sqlSkipTerm : t.sqlSkipSession, ms: 0 });
						continue;
					}
					const t0 = performance.now();
					const out = await send(payload(st));
					const r = { ...parse(st, out, t), ms: performance.now() - t0 };
					list.push(r);
					if (st.kind === 'ddl' || st.kind === 'plsql') changed = true;
					if (!quiet) paintRun(id, list, false);
				}
				await s.checkTx(send);
			});
		} catch (e) {
			const msg = String((e as Error).message);
			list.push({ stmt: stmts[list.length] ?? stmts[0], ok: false, message: msg === 'stopped' ? t.sqlStopped : /ORA-|SP2-/.test(msg) ? msg : t.sqlDown, ms: 0 });
		}
		finish(id, list, start, changed, quiet);
	}

	/** Runs statements on the server: one request for all of them. */
	async function runOnServer(id: number, db: Db, stmts: Stmt[], quiet: boolean) {
		const sv = server[db];
		setRunning(sv);
		if (!sv.opened) status.textContent = t.sqlConnecting.replace('{db}', db.toUpperCase());
		const start = performance.now();
		const list: Result[] = [];
		const send = stmts.filter((st) => !st.skip);
		let changed = false;
		try {
			const out = send.length ? await sv.run(send) : [];
			let k = 0;
			for (const st of stmts) {
				if (st.skip) {
					list.push({ stmt: st, ok: true, skipped: true, message: st.skip === 'format' ? t.sqlSkipFormat : st.skip === 'term' ? t.sqlSkipTerm : t.sqlSkipSession, ms: 0 });
					continue;
				}
				const r = out[k++];
				if (!r) break;
				if (st.kind === 'ddl' || st.kind === 'plsql') changed = true;
				if (r.message === 'stopped') {
					list.push({ stmt: st, ok: false, message: t.sqlStopped, ms: r.ms });
					break;
				}
				const res: Result = { stmt: st, ok: r.ok, message: r.message || t.sqlDone, output: r.output || undefined, errLine: r.errLine || undefined, ms: r.ms };
				if (r.query) {
					res.cols = r.cols ?? [];
					res.rows = r.rows ?? [];
					res.num = r.num ?? [];
					res.limited = r.limited;
					res.message = rowsText(res.rows.length, t) + (r.limited ? ` (${t.sqlLimited.replace('{n}', String(res.rows.length))})` : '');
				}
				list.push(res);
			}
		} catch (e) {
			const msg = String((e as Error).message);
			list.push({ stmt: stmts[list.length] ?? stmts[0], ok: false, message: msg === 'guest' ? t.sqlGuest : msg === 'down' ? t.sqlDown : msg, ms: 0 });
		}
		finish(id, list, start, changed, quiet);
	}

	function finish(id: number, list: Result[], start: number, changed: boolean, quiet: boolean) {
		setRunning(null);
		paintTx();
		const ms = performance.now() - start;
		paintRun(id, list, true, quiet);
		const bad = list.filter((r) => !r.ok).length;
		const q = [...list].reverse().find((r) => r.rows);
		const took = ms < 1000 ? `${Math.round(ms)} ms` : `${(ms / 1000).toFixed(2)} s`;
		status.textContent = bad
			? `${bad} ✗ · ${took}`
			: (list.length === 1 && q ? q.message : list.length > 1 ? t.sqlStatements.replace('{n}', String(list.length)) : list[0]?.message ?? t.sqlDone) + ` · ${took}`;
		if (changed && !objs.hidden) void loadObjects();
	}

	function lineOf(text: string, pos: number) {
		let n = 1;
		for (let i = 0; i < pos && i < text.length; i++) if (text.charCodeAt(i) === 10) n++;
		return n;
	}

	function paintRun(id: number, list: Result[], final: boolean, quiet = false) {
		const prev = results.get(id);
		if (quiet && prev) {
			// Commit / Rollback buttons: keep the grids, add a line to Output.
			if (final) {
				results.set(id, { list: [...prev.list, ...list], pick: 0, errLines: prev.errLines });
				if (id === saved.active) paintResults();
			}
			return;
		}
		const x = saved.tabs.find((tb) => tb.id === id);
		const errLines = new Set<number>();
		if (x)
			for (const r of list)
				if (!r.ok && !r.skipped && r.stmt.text) {
					const first = lineOf(x.text, r.stmt.from);
					errLines.add(first + Math.max(0, (r.errLine ?? 1) - 1));
				}
		const grids = list.filter((r) => r.rows);
		const firstBad = list.findIndex((r) => !r.ok);
		const pick = firstBad >= 0 || !grids.length ? 0 : grids.length;
		results.set(id, { list, pick: final ? pick : (prev?.pick ?? 0), errLines });
		if (id === saved.active) {
			paintResults();
			paintEditor();
		}
	}

	// ----- results -----
	function paintResults() {
		const r = results.get(saved.active);
		const list = r?.list ?? [];
		const grids = list.filter((x) => x.rows);
		const bad = list.some((x) => !x.ok);
		rtabs.replaceChildren();
		const mk = (label: string, i: number, cls = '') => {
			const b = document.createElement('button');
			b.type = 'button';
			b.setAttribute('role', 'tab');
			b.className = cls;
			b.setAttribute('aria-selected', String((r?.pick ?? 0) === i));
			b.innerHTML = label;
			b.addEventListener('click', () => {
				if (r) r.pick = i;
				paintResults();
			});
			rtabs.append(b);
		};
		mk(`${t.sqlOutput}${list.length ? ` <span class="num">${list.length}</span>` : ''}`, 0, bad ? 'bad' : '');
		grids.forEach((g, i) => mk(`${t.sqlResult}${grids.length > 1 ? ' ' + (i + 1) : ''} <span class="num">${g.rows!.length}</span>`, i + 1));
		const p = r?.pick ?? 0;
		if (!list.length) {
			rbody.innerHTML = `<p class="sqw-empty">${t.sqlEmpty}</p>`;
			return;
		}
		if (p === 0) return paintOutput(list);
		paintGrid(grids[p - 1]);
	}

	function paintOutput(list: Result[]) {
		const ul = document.createElement('ol');
		ul.className = 'sqw-log';
		for (const r of list) {
			const li = document.createElement('li');
			li.className = r.skipped ? 'skip' : r.ok ? 'ok' : 'bad';
			const first = r.stmt.text.split('\n')[0].slice(0, 90) + (r.stmt.text.length > 90 || r.stmt.text.includes('\n') ? ' …' : '');
			li.innerHTML = `<span class="ic">${r.skipped ? I.skip : r.ok ? I.ok : I.bad}</span><code class="st"></code><span class="ms num">${r.ms ? (r.ms < 1000 ? Math.max(1, Math.round(r.ms)) + ' ms' : (r.ms / 1000).toFixed(2) + ' s') : ''}</span><div class="msg"></div>`;
			li.querySelector('.st')!.textContent = first;
			li.querySelector('.msg')!.textContent = r.message;
			if (r.output) {
				const pre = document.createElement('pre');
				pre.className = 'out';
				pre.textContent = r.output;
				li.append(pre);
			}
			if (r.stmt.text && r.stmt.to > r.stmt.from)
				li.querySelector('.st')!.addEventListener('click', () => {
					ta.focus();
					ta.setSelectionRange(r.stmt.from, r.stmt.to);
				});
			ul.append(li);
		}
		rbody.replaceChildren(ul);
		rbody.scrollTop = rbody.scrollHeight;
	}

	function paintGrid(g: Result) {
		const cols = g.cols ?? [];
		if (!cols.length) {
			rbody.innerHTML = `<p class="sqw-empty">${t.sqlNoRows}</p>`;
			return;
		}
		const wrap = document.createElement('div');
		wrap.className = 'sqw-gridwrap';
		const table = document.createElement('table');
		table.className = 'sqw-grid';
		let sortCol = -1;
		let asc = true;
		const rows = [...(g.rows ?? [])];
		const head = `<thead><tr><th class="rn">#</th>${cols.map((c, i) => `<th data-c="${i}"${g.num?.[i] ? ' class="r"' : ''}>${esc(c)}</th>`).join('')}</tr></thead>`;
		const body = () =>
			'<tbody>' +
			rows
				.map(
					(r, i) =>
						`<tr><td class="rn num">${i + 1}</td>${r
							.map((v, ci) => (v == null ? `<td class="null"></td>` : `<td${g.num?.[ci] ? ' class="r num"' : ''} title="${esc(v.length > 40 ? v : '')}">${esc(v)}</td>`))
							.join('')}</tr>`
				)
				.join('') +
			'</tbody>';
		table.innerHTML = head + body();
		table.querySelector('thead')!.addEventListener('click', (e) => {
			const th = (e.target as HTMLElement).closest<HTMLElement>('th[data-c]');
			if (!th) return;
			const c = Number(th.dataset.c);
			asc = sortCol === c ? !asc : true;
			sortCol = c;
			const numeric = g.num?.[c];
			rows.sort((a, b) => {
				const x = a[c];
				const y = b[c];
				if (x == null) return 1;
				if (y == null) return -1;
				const d = numeric ? Number(x.replace(/,/g, '')) - Number(y.replace(/,/g, '')) : x.localeCompare(y);
				return asc ? d : -d;
			});
			table.querySelector('tbody')!.outerHTML = body();
			for (const h of table.querySelectorAll('th')) h.removeAttribute('aria-sort');
			th.setAttribute('aria-sort', asc ? 'ascending' : 'descending');
		});
		wrap.append(table);
		if (g.limited) {
			const p = document.createElement('p');
			p.className = 'sqw-limit';
			p.textContent = t.sqlLimited.replace('{n}', String(rows.length));
			wrap.append(p);
		}
		rbody.replaceChildren(wrap);
	}

	// ----- results height -----
	const split_ = $('.sqw-split');
	const setH = (h: number) => {
		const max = Math.max(120, root.clientHeight - 150);
		saved.resH = Math.round(Math.min(Math.max(h, 90), max));
		res.style.height = saved.resH + 'px';
	};
	split_.addEventListener('pointerdown', (e) => {
		e.preventDefault();
		split_.setPointerCapture(e.pointerId);
		const top = res.getBoundingClientRect().bottom;
		const move = (ev: PointerEvent) => setH(top - ev.clientY);
		const up = () => {
			split_.removeEventListener('pointermove', move);
			save();
		};
		split_.addEventListener('pointermove', move);
		split_.addEventListener('pointerup', up, { once: true });
	});
	split_.addEventListener('keydown', (e) => {
		if (e.key === 'ArrowUp') setH(saved.resH + 24);
		else if (e.key === 'ArrowDown') setH(saved.resH - 24);
		else return;
		e.preventDefault();
		save();
	});

	// ----- objects -----
	const OBJ_SQL = `SELECT object_type, object_name, status FROM user_objects WHERE object_type IN ('TABLE','VIEW','SEQUENCE','PROCEDURE','FUNCTION','PACKAGE','TRIGGER','SYNONYM','TYPE','MATERIALIZED VIEW','DATABASE LINK') AND object_name NOT LIKE 'BIN$%' ORDER BY 1, 2`;
	async function loadObjects() {
		if (!o.signedIn) {
			olist.innerHTML = `<p class="sqw-empty">${t.sqlGuest}</p>`;
			return;
		}
		const db = tab().db;
		const st: Stmt = { text: OBJ_SQL, kind: 'query', from: 0, to: 0 };
		try {
			const [r] = await server[db].run([st]);
			const groups = new Map<string, { name: string; ok: boolean }[]>();
			for (const row of r.rows ?? []) {
				const g = groups.get(row[0] ?? '') ?? [];
				g.push({ name: row[1] ?? '', ok: row[2] === 'VALID' });
				groups.set(row[0] ?? '', g);
			}
			if (!groups.size) {
				olist.innerHTML = `<p class="sqw-empty">${t.sqlNoObjects}</p>`;
				return;
			}
			olist.replaceChildren(
				...[...groups].map(([type, items]) => {
					const d = document.createElement('details');
					d.open = true;
					d.innerHTML = `<summary>${esc(type)} <span class="num">${items.length}</span></summary>`;
					for (const it of items) {
						const b = document.createElement('button');
						b.type = 'button';
						b.className = it.ok ? '' : 'bad';
						b.textContent = it.name;
						b.title = it.name;
						b.addEventListener('click', () => {
							ta.focus();
							document.execCommand('insertText', false, it.name);
						});
						b.addEventListener('dblclick', () => {
							const name = it.name.includes(' ') || /[a-z]/.test(it.name) ? `"${it.name}"` : it.name;
							const sql = /TABLE|VIEW|SYNONYM/.test(type)
								? `SELECT * FROM ${name};`
								: type === 'SEQUENCE'
									? `SELECT ${name}.NEXTVAL FROM dual;`
									: type === 'DATABASE LINK'
										? `SELECT * FROM dual@${name};`
										: `SELECT line, text FROM user_source WHERE name = '${it.name.replace(/'/g, "''")}' ORDER BY type, line;`;
							newTab(sql, it.name.toLowerCase().slice(0, 24), db);
							void run('all');
						});
						d.append(b);
					}
					return d;
				})
			);
		} catch {
			olist.innerHTML = `<p class="sqw-empty">${t.sqlDown}</p>`;
		}
	}
	objBtn.addEventListener('click', () => {
		saved.objects = !saved.objects;
		objs.hidden = !saved.objects;
		objBtn.setAttribute('aria-pressed', String(saved.objects));
		save();
		if (saved.objects) void loadObjects();
	});
	objs.querySelector('.sqw-oh button')!.addEventListener('click', () => void loadObjects());

	// ----- mode -----
	function setMode(m: 'sql' | 'term') {
		saved.mode = m;
		save();
		o.dock.classList.toggle('sql', m === 'sql');
		o.grid.classList.toggle('sql-mode', m === 'sql');
		for (const b of sw.querySelectorAll<HTMLButtonElement>('button')) b.setAttribute('aria-selected', String(b.dataset.mode === m));
		root.hidden = m !== 'sql';
		o.term.hidden = m === 'sql';
		if (m === 'sql') requestAnimationFrame(() => setH(saved.resH));
		o.onMode(m);
	}
	sw.addEventListener('click', (e) => {
		const b = (e.target as HTMLElement).closest<HTMLButtonElement>('[data-mode]');
		if (b) setMode(b.dataset.mode as 'sql' | 'term');
	});

	paintTabs();
	ta.value = tab().text;
	paintEditor();
	paintDb();
	paintResults();
	if (saved.objects) {
		objs.hidden = false;
		objBtn.setAttribute('aria-pressed', 'true');
		void loadObjects();
	}
	setMode(saved.mode);

	return {
		mode: () => saved.mode,
		setMode,
		focus: () => ta.focus({ preventScroll: true }),
		openExample(name, db, sql) {
			setMode('sql');
			const same = lessonTab(name);
			if (same) {
				same.text = sql;
				same.db = db;
				pick(same.id);
			} else newTab(sql, name, db, o.page);
			return run('all');
		},
		openTask(name, db, start) {
			setMode('sql');
			const same = lessonTab(name);
			if (same) pick(same.id);
			else newTab(start, name, db, o.page);
			ta.selectionStart = ta.selectionEnd = ta.value.length;
		},
		queryFor(name) {
			const x = saved.tabs.find((y) => y.page === o.page && y.name === name) ?? tab();
			const qs = split(x.text).filter((s) => s.kind === 'query' && !s.skip);
			if (!qs.length) return null;
			if (x.id === saved.active) {
				const a = ta.selectionStart;
				const hit = qs.find((s) => a >= s.from && a <= s.to + 1);
				if (hit) return hit.text;
			}
			return qs[qs.length - 1].text;
		},
		pending: () => pendingIn('lab') || pendingIn('remote'),
		prep(script) {
			const jobs = sqlplusParts(script)?.map((p) => ({ db: p.db, stmts: split(p.sql).filter((x) => !x.skip) }));
			if (!jobs || !o.signedIn || jobs.some((j) => !j.stmts.every(onServer))) return null;
			return (async () => {
				let ok = true;
				for (const j of jobs) {
					if (!j.stmts.length) continue;
					// sqlplus commits when it exits; so does this.
					const out = await prepDb[j.db].run([...j.stmts, ...split('COMMIT;')]);
					if (out.some((x) => !x.ok)) ok = false;
				}
				return ok;
			})().catch(() => false);
		}
	};
}
