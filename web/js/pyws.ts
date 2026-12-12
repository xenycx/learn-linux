// The code editor on Python days: file tabs, an editor with Python colours
// and 4-space indent, Save, and Run with the output (and an input box for
// input()) under it. Files live in the lab, read and written as the learner,
// so the exercise checks read exactly what the editor saved. It shares the
// dock with the terminal (modes Editor and Terminal) and borrows the SQL
// window's look (the sqw-* classes).
import { lab, type Proc } from './lab';
import { icon } from './icons';

type T = Record<string, string>;
type Mode = 'ed' | 'term';
type Saved = { files: string[]; active: string; mode: Mode; resH: number };
type Buf = { text: string; disk: string; loaded: boolean; missing: boolean; errLines: Set<number> };

const HOME = '/home/user';
const KEY = 'll-py';
const OUT_MAX = 200_000;

const esc = (s: string) => s.replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c]!);
/** ~/a/b.py -> /home/user/a/b.py; a relative name goes under home. */
export const absPath = (p: string) => {
	p = p.trim();
	if (p.startsWith('~/')) return HOME + p.slice(1);
	if (p === '~') return HOME;
	return p.startsWith('/') ? p : `${HOME}/${p}`;
};
const shortPath = (p: string) => (p.startsWith(HOME + '/') ? '~' + p.slice(HOME.length) : p);
const baseName = (p: string) => p.slice(p.lastIndexOf('/') + 1);
const dirName = (p: string) => p.slice(0, p.lastIndexOf('/')) || '/';
/** A shell word in single quotes. */
const sq = (s: string) => `'${s.replace(/'/g, `'\\''`)}'`;
const b64 = (s: string) => {
	const bytes = new TextEncoder().encode(s);
	let bin = '';
	for (let i = 0; i < bytes.length; i += 0x8000) bin += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
	return btoa(bin);
};

// ---------- highlighting ----------
const KW = new Set(
	'False None True and as assert async await break class continue def del elif else except finally for from global if import in is lambda nonlocal not or pass raise return try while with yield match case'.split(' ')
);
const BUILTIN = new Set(
	'print input len range int float str bool list dict set tuple type abs min max sum round sorted reversed enumerate zip map filter open isinstance any all ord chr divmod pow help dir id format repr iter next super object Exception ValueError TypeError KeyError IndexError ZeroDivisionError NameError FileNotFoundError'.split(
		' '
	)
);
function highlight(src: string): string {
	const re =
		/(#[^\n]*)|((?:[rRbBuU]|[fF][rR]?|[rR][fFbB])?(?:"""[\s\S]*?(?:"""|$)|'''[\s\S]*?(?:'''|$)|"(?:\\.|[^"\\\n])*"?|'(?:\\.|[^'\\\n])*'?))|(\b\d[\d_]*(?:\.\d+)?(?:[eE][+-]?\d+)?\b)|(@[A-Za-z_][\w.]*)|([A-Za-z_]\w*)/g;
	let out = '';
	let last = 0;
	let afterDef = false;
	for (let m: RegExpExecArray | null; (m = re.exec(src)); ) {
		out += esc(src.slice(last, m.index));
		const [w] = m;
		if (m[1]) out += `<i class="c">${esc(w)}</i>`;
		else if (m[2]) out += `<i class="s">${esc(w)}</i>`;
		else if (m[3]) out += `<i class="n">${esc(w)}</i>`;
		else if (m[4]) out += `<i class="q">${esc(w)}</i>`;
		else if (KW.has(w)) out += `<i class="k">${esc(w)}</i>`;
		else if (afterDef) out += `<i class="f">${esc(w)}</i>`;
		else if (BUILTIN.has(w)) out += `<i class="b">${esc(w)}</i>`;
		else out += esc(w);
		afterDef = w === 'def' || w === 'class';
		last = m.index + w.length;
	}
	return out + esc(src.slice(last)) + '\n';
}

const I = {
	play: icon('play', 14),
	stop: icon('stop', 14),
	save: icon('save', 14),
	plus: icon('plus', 14),
	x: icon('x', 12),
	file: icon('code', 13)
};

export type PyWorkspace = {
	mode(): Mode;
	setMode(m: Mode): void;
	focus(): void;
	/** Opens a file (made empty when it does not exist yet) in its tab. */
	open(path: string): Promise<void>;
	/** Writes every changed file to the lab (Check calls this first). */
	saveAll(): Promise<void>;
	/** Reads open files again (after a Reset changed them on disk). */
	reload(): Promise<void>;
};

export function mountPyWorkspace(o: {
	dock: HTMLElement;
	term: HTMLElement;
	head: HTMLElement;
	grid: HTMLElement;
	t: T;
	user: string;
	/** The file the editor opens when nothing is open yet. */
	start?: string;
	/** Resolves when the exercise setups are done (they may empty a folder). */
	ready?: () => Promise<unknown>;
	onMode: (m: Mode) => void;
	/** The code of a run, so the page can meet the crew it uses. */
	onRun?: (code: string) => void;
}): PyWorkspace {
	const t = o.t;
	const key = `${KEY}:${o.user}`;
	// A phone gets a shorter output pane, so more code shows.
	let saved: Saved = { files: [], active: '', mode: 'ed', resH: matchMedia('(max-width: 680px)').matches ? 130 : 200 };
	try {
		const s = JSON.parse(localStorage.getItem(key) ?? '') as Saved;
		if (Array.isArray(s.files)) saved = { ...saved, ...s };
	} catch {}
	const save = () => localStorage.setItem(key, JSON.stringify(saved));
	const bufs = new Map<string, Buf>();
	let proc: Proc | null = null;
	let ranFile = '';

	// mode switch in the dock head
	const sw = document.createElement('div');
	sw.className = 'sqw-mode';
	sw.setAttribute('role', 'tablist');
	sw.innerHTML = `<button type="button" role="tab" data-mode="ed">${t.pyMode}</button><button type="button" role="tab" data-mode="term">${t.sqlTerminal}</button>`;
	o.head.querySelector('.state')?.before(sw);

	const root = document.createElement('div');
	root.className = 'sqlws pyws';
	root.innerHTML = `
<div class="sqw-tabs" role="tablist"></div>
<div class="sqw-bar">
  <button type="button" class="btn small go pyw-run" title="${esc(t.pyRunTip)}">${I.play}<span>${t.pyRun}</span><kbd>F5</kbd></button>
  <button type="button" class="btn small plain pyw-stop" hidden>${I.stop}<span>${t.pyStop}</span></button>
  <button type="button" class="btn small plain pyw-save" title="${esc(t.pySaveTip)}">${I.save}<span>${t.pySave}</span></button>
  <span class="sqw-status num"></span>
</div>
<div class="pyw-keys" aria-label="${esc(t.pyKeys)}">
  <button type="button" data-key="indent" aria-label="${esc(t.pyIndent)}">⇥</button><button type="button" data-key="dedent" aria-label="${esc(t.pyDedent)}">⇤</button><button type="button" data-ins=":">:</button><button type="button" data-ins="()">( )</button><button type="button" data-ins='""'>" "</button><button type="button" data-ins="=">=</button><button type="button" data-ins="[]">[ ]</button><button type="button" data-ins="{}">{ }</button>
</div>
<div class="sqw-main">
  <div class="sqw-work">
    <div class="sqw-ed"><div class="sqw-gutter" aria-hidden="true"></div><div class="sqw-code"><pre aria-hidden="true"></pre><textarea spellcheck="false" autocapitalize="off" autocomplete="off" autocorrect="off" aria-label="${esc(t.pyMode)}"></textarea></div>
      <div class="pyw-empty" hidden><p>${esc(t.pyEmpty)}</p><button type="button" class="btn small">${I.plus} ${esc(t.pyNewFile)}</button></div></div>
    <div class="sqw-split" role="separator" aria-orientation="horizontal" tabindex="0"></div>
    <div class="sqw-res">
      <div class="sqw-rtabs" role="tablist"><button type="button" aria-selected="true">${t.pyOutput}</button><span class="pyw-exit num"></span></div>
      <div class="sqw-rbody"><pre class="pyw-out" aria-live="polite"></pre></div>
      <form class="pyw-in" hidden><span aria-hidden="true">&gt;</span><input type="text" autocomplete="off" autocapitalize="off" spellcheck="false" aria-label="${esc(t.pyInput)}" placeholder="${esc(t.pyInput)}"></form>
    </div>
  </div>
</div>`;
	o.term.after(root);
	const $ = <E extends HTMLElement = HTMLElement>(s: string) => root.querySelector<E>(s)!;
	const tabsEl = $('.sqw-tabs');
	const ta = $<HTMLTextAreaElement>('textarea');
	const pre = $('.sqw-code pre');
	const gutter = $('.sqw-gutter');
	const runBtn = $<HTMLButtonElement>('.pyw-run');
	const stopBtn = $<HTMLButtonElement>('.pyw-stop');
	const saveBtn = $<HTMLButtonElement>('.pyw-save');
	const status = $('.sqw-status');
	const res = $('.sqw-res');
	const outEl = $('.pyw-out');
	const rbody = $('.sqw-rbody');
	const exitEl = $('.pyw-exit');
	const inForm = $<HTMLFormElement>('.pyw-in');
	const inBox = $<HTMLInputElement>('.pyw-in input');
	const empty = $('.pyw-empty');
	outEl.textContent = t.pyOutHint;
	outEl.classList.add('dim');

	const buf = (p: string) => {
		let b = bufs.get(p);
		if (!b) bufs.set(p, (b = { text: '', disk: '', loaded: false, missing: false, errLines: new Set() }));
		return b;
	};
	const cur = () => (saved.active ? buf(saved.active) : null);

	// ----- files in the lab -----
	async function load(p: string, force = false) {
		const b = buf(p);
		if (b.loaded && !force) return;
		const r = await lab.exec(`if [ -f ${sq(p)} ]; then cat -- ${sq(p)}; else exit 3; fi`, 'user');
		const text = r.exitCode === 0 ? r.stdout : '';
		b.missing = r.exitCode === 3;
		if (r.exitCode !== 0 && r.exitCode !== 3) throw new Error(r.stderr || 'read failed');
		// Keep what the learner typed if the file changed under an unsaved edit? No:
		// a forced load (Reset) means the disk wins.
		b.text = b.disk = text;
		b.loaded = true;
	}
	async function write(p: string) {
		const b = buf(p);
		if (!b.loaded) return true;
		if (b.text === b.disk && !b.missing) return true;
		const text = b.text;
		const r = await lab.exec(`mkdir -p -- ${sq(dirName(p))} && printf %s ${sq(b64(text))} | base64 -d > ${sq(p)}`, 'user');
		if (r.exitCode !== 0) {
			setStatus((r.stderr || r.stdout).trim().split('\n').pop() || t.pySaveFailed, true);
			return false;
		}
		b.disk = text;
		b.missing = false;
		paintTabs();
		return true;
	}
	let autoTimer = 0;
	const autosave = () => {
		clearTimeout(autoTimer);
		autoTimer = window.setTimeout(() => void (saved.active && write(saved.active)), 900);
	};
	async function saveAll() {
		clearTimeout(autoTimer);
		for (const p of saved.files) await write(p);
	}

	// ----- tabs -----
	const MAX_TABS = 5;
	function paintTabs() {
		tabsEl.replaceChildren(
			...saved.files.map((p) => {
				const b = bufs.get(p);
				const dirty = !!b && b.loaded && b.text !== b.disk;
				const el = document.createElement('div');
				el.className = 'sqw-tab' + (p === saved.active ? ' on' : '') + (dirty ? ' dirty' : '');
				el.setAttribute('role', 'tab');
				el.setAttribute('aria-selected', String(p === saved.active));
				el.tabIndex = 0;
				el.title = shortPath(p);
				el.innerHTML = `<span class="fi" aria-hidden="true">${I.file}</span><span class="nm"></span><span class="dot" aria-hidden="true"></span><button type="button" class="x" aria-label="${esc(t.pyCloseTab)}">${I.x}</button>`;
				// Two tabs with one name: show the folder too.
				const same = saved.files.some((q) => q !== p && baseName(q) === baseName(p));
				el.querySelector('.nm')!.textContent = same ? `${baseName(dirName(p))}/${baseName(p)}` : baseName(p);
				el.addEventListener('click', (e) => {
					if ((e.target as HTMLElement).closest('.x')) return void closeTab(p);
					void pick(p);
				});
				el.addEventListener('keydown', (e) => e.key === 'Enter' && void pick(p));
				return el;
			})
		);
		const add = document.createElement('button');
		add.type = 'button';
		add.className = 'sqw-add';
		add.title = add.ariaLabel = t.pyNewFile;
		add.innerHTML = I.plus;
		add.addEventListener('click', askNew);
		tabsEl.append(add);
		tabsEl.querySelector('.on')?.scrollIntoView({ block: 'nearest', inline: 'nearest' });
		empty.hidden = saved.files.length > 0;
		ta.hidden = !saved.files.length;
	}
	function askNew() {
		const add = tabsEl.querySelector<HTMLElement>('.sqw-add')!;
		const f = document.createElement('form');
		f.className = 'pyw-new';
		const dir = saved.active ? shortPath(dirName(saved.active)) : '~';
		f.innerHTML = `<input type="text" spellcheck="false" autocapitalize="off" aria-label="${esc(t.pyNewFile)}" value="${esc(dir)}/">`;
		add.replaceWith(f);
		const inp = f.querySelector('input')!;
		inp.focus();
		inp.setSelectionRange(inp.value.length, inp.value.length);
		const done = () => paintTabs();
		f.addEventListener('submit', (e) => {
			e.preventDefault();
			const v = inp.value.trim();
			if (!v || v.endsWith('/')) return done();
			void open(v.includes('.') ? v : v + '.py');
		});
		inp.addEventListener('keydown', (e) => e.key === 'Escape' && done());
		inp.addEventListener('blur', () => setTimeout(() => f.isConnected && done(), 150));
	}
	function closeTab(p: string) {
		void write(p);
		const i = saved.files.indexOf(p);
		saved.files = saved.files.filter((x) => x !== p);
		bufs.delete(p);
		if (saved.active === p) saved.active = saved.files[Math.max(0, i - 1)] ?? '';
		save();
		paintTabs();
		if (saved.active) void pick(saved.active);
		else {
			ta.value = '';
			paintEditor();
		}
	}
	async function pick(p: string) {
		if (saved.active && saved.active !== p) void write(saved.active);
		saved.active = p;
		if (!saved.files.includes(p)) {
			saved.files.push(p);
			// Keep the tab row short: the oldest saved tabs close by themselves.
			for (const old of [...saved.files]) {
				if (saved.files.length <= MAX_TABS) break;
				const b = bufs.get(old);
				if (old === p || (b && b.loaded && b.text !== b.disk)) continue;
				saved.files = saved.files.filter((x) => x !== old);
				bufs.delete(old);
			}
		}
		save();
		paintTabs();
		ta.value = buf(p).text;
		paintEditor();
		ta.focus({ preventScroll: true });
		if (!buf(p).loaded) {
			ta.readOnly = true;
			setStatus(t.pyLoading);
			try {
				await lab.boot();
				await o.ready?.();
				await load(p);
				setStatus(buf(p).missing ? t.pyNewHere : '');
			} catch {
				setStatus(t.labError, true);
			} finally {
				ta.readOnly = false;
			}
			if (saved.active === p) {
				ta.value = buf(p).text;
				paintEditor();
			}
		}
	}
	async function open(path: string) {
		setMode('ed');
		await pick(absPath(path));
	}

	// ----- editor -----
	function paintEditor() {
		const b = cur();
		pre.innerHTML = highlight(ta.value);
		const n = ta.value.split('\n').length;
		let g = '';
		for (let i = 1; i <= n; i++) g += `<span${b?.errLines.has(i) ? ' class="bad"' : ''}>${i}</span>`;
		gutter.innerHTML = g;
		syncScroll();
	}
	function syncScroll() {
		pre.style.transform = `translate(${-ta.scrollLeft}px, ${-ta.scrollTop}px)`;
		gutter.style.transform = `translateY(${-ta.scrollTop}px)`;
	}
	ta.addEventListener('input', () => {
		const b = cur();
		if (!b) return;
		const wasClean = b.text === b.disk;
		b.text = ta.value;
		if (b.errLines.size) b.errLines.clear();
		paintEditor();
		if (wasClean) paintTabs();
		autosave();
	});
	ta.addEventListener('scroll', syncScroll);

	const ins = (s: string) => document.execCommand('insertText', false, s);
	const lineStart = (i: number) => ta.value.lastIndexOf('\n', i - 1) + 1;
	/** Indents (or dedents) every line the selection touches by 4 spaces. */
	function shiftLines(out: boolean) {
		const v = ta.value;
		const a = lineStart(ta.selectionStart);
		let e = ta.selectionEnd;
		if (e > a && v[e - 1] === '\n') e--;
		const z = v.indexOf('\n', e) < 0 ? v.length : v.indexOf('\n', e);
		const lines = v.slice(a, z).split('\n');
		const next = lines.map((l) => (out ? l.replace(/^ {1,4}|^\t/, '') : l.length ? '    ' + l : l)).join('\n');
		if (next === v.slice(a, z)) return;
		ta.setSelectionRange(a, z);
		ins(next);
		ta.setSelectionRange(a, a + next.length);
	}
	function indent() {
		if (ta.value.slice(ta.selectionStart, ta.selectionEnd).includes('\n')) return shiftLines(false);
		const col = ta.selectionStart - lineStart(ta.selectionStart);
		ins(' '.repeat(4 - (col % 4)));
	}
	ta.addEventListener('keydown', (e) => {
		const mod = e.ctrlKey || e.metaKey;
		if (e.key === 'F5' || (mod && e.key === 'Enter')) {
			e.preventDefault();
			void run();
		} else if (mod && (e.key === 's' || e.key === 'S')) {
			e.preventDefault();
			void saveNow();
		} else if (e.key === 'Tab' && !mod && !e.altKey) {
			e.preventDefault();
			if (e.shiftKey) shiftLines(true);
			else indent();
		} else if (e.key === 'Enter' && !mod && !e.shiftKey && !e.altKey) {
			// Keep the indent; one level more after a colon.
			e.preventDefault();
			const a = lineStart(ta.selectionStart);
			const before = ta.value.slice(a, ta.selectionStart);
			let pad = /^[ \t]*/.exec(before)![0];
			if (/:\s*(#.*)?$/.test(before)) pad += '    ';
			ins('\n' + pad);
		} else if (e.key === 'Backspace' && !mod && ta.selectionStart === ta.selectionEnd) {
			// In the indent: back one level.
			const a = lineStart(ta.selectionStart);
			const before = ta.value.slice(a, ta.selectionStart);
			if (before.length && /^ +$/.test(before)) {
				e.preventDefault();
				const n = before.length % 4 || 4;
				ta.setSelectionRange(ta.selectionStart - n, ta.selectionStart);
				document.execCommand('delete');
			}
		} else if (e.key === 'Escape' && proc) stop();
	});
	// Phone keys: Tab and the signs that are far away on a touch keyboard.
	root.querySelector('.pyw-keys')!.addEventListener('pointerdown', (e) => {
		const b = (e.target as HTMLElement).closest<HTMLButtonElement>('button');
		if (!b) return;
		e.preventDefault(); // keep the keyboard open
		ta.focus({ preventScroll: true });
		if (b.dataset.key === 'indent') indent();
		else if (b.dataset.key === 'dedent') shiftLines(true);
		else if (b.dataset.ins) {
			const s = b.dataset.ins;
			ins(s);
			if (s.length === 2) ta.setSelectionRange(ta.selectionStart - 1, ta.selectionStart - 1);
		}
	});

	// ----- status -----
	function setStatus(s: string, bad = false) {
		status.textContent = s;
		status.classList.toggle('bad', bad);
	}
	async function saveNow() {
		if (!saved.active) return;
		clearTimeout(autoTimer);
		const ok = await write(saved.active);
		if (ok) setStatus(`${t.pySaved} ${shortPath(saved.active)}`);
	}
	saveBtn.addEventListener('click', () => {
		ta.focus({ preventScroll: true });
		void saveNow();
	});

	// ----- run -----
	let outLen = 0;
	function out(s: string, cls = '') {
		if (outEl.classList.contains('dim')) {
			outEl.classList.remove('dim');
			outEl.textContent = '';
		}
		if (outLen > OUT_MAX) return;
		outLen += s.length;
		const span = document.createElement('span');
		if (cls) span.className = cls;
		span.textContent = outLen > OUT_MAX ? s + `\n${t.pyTooMuch}\n` : s;
		outEl.append(span);
		rbody.scrollTop = rbody.scrollHeight;
		if (outLen > OUT_MAX) stop();
	}
	function setRunning(on: boolean) {
		runBtn.disabled = on;
		stopBtn.hidden = !on;
		inForm.hidden = !on;
		root.classList.toggle('busy', on);
		if (!on) inBox.value = '';
	}
	function stop() {
		try {
			proc?.kill('INT');
			setTimeout(() => proc?.kill('KILL'), 600);
		} catch {}
	}
	stopBtn.addEventListener('click', stop);

	/** File "x.py", line N: marks the line in the file's gutter. */
	function markErrors(text: string) {
		for (const b of bufs.values()) b.errLines.clear();
		const re = /File "([^"]+)", line (\d+)/g;
		for (let m: RegExpExecArray | null; (m = re.exec(text)); ) {
			const f = m[1].startsWith('/') ? m[1] : `${dirName(ranFile)}/${m[1]}`;
			bufs.get(f)?.errLines.add(Number(m[2]));
		}
		paintEditor();
	}

	async function run() {
		if (proc || !saved.active) return;
		const p = saved.active;
		await lab.boot();
		if (lab.state !== 'ready') return setStatus(t.labError, true);
		await saveAll();
		const b = buf(p);
		o.onRun?.(b.text);
		ranFile = p;
		outEl.replaceChildren();
		outEl.classList.remove('dim');
		outLen = 0;
		exitEl.textContent = '';
		exitEl.className = 'pyw-exit num';
		out(`$ python3 ${baseName(p)}\n`, 'cmd');
		setStatus(t.pyRunning);
		setRunning(true);
		const t0 = performance.now();
		let errText = '';
		try {
			// stderr goes into stdout at the source: two pipes could swap the
			// order (python -u writes a print's text and its newline apart).
			proc = await lab.spawnProc(`cd ${sq(dirName(p))} && exec python3 -u ${sq(baseName(p))} 2>&1`);
			const td = new TextDecoder();
			let lineStart = true;
			let inErr = false;
			const sink = new WritableStream<Uint8Array>({
				write(chunk) {
					const s = td.decode(chunk, { stream: true });
					// A traceback (or a SyntaxError's File line) turns the rest red.
					for (const piece of s.split(/(?<=\n)/)) {
						if (!piece) continue;
						if (lineStart && !inErr && /^(Traceback \(most recent call last\):|  File ")/.test(piece)) inErr = true;
						if (inErr) errText += piece;
						out(piece, inErr ? 'err' : '');
						lineStart = piece.endsWith('\n');
					}
					// A prompt (output with no newline at the end): the program waits for input.
					if (!inErr && !lineStart) inBox.focus({ preventScroll: true });
				}
			});
			proc.stderr.cancel().catch(() => {});
			const pipes = proc.stdout.pipeTo(sink).catch(() => {});
			const end = (await proc.ended) as { type: string; code?: number; signal?: number };
			await pipes;
			const ms = Math.round(performance.now() - t0);
			const code = end.type === 'exit' ? (end.code ?? 0) : -1;
			exitEl.textContent = code === 0 ? `${t.pyExitOk} · ${ms} ms` : code < 0 ? t.pyStopped : `${t.pyExit.replace('{n}', String(code))} · ${ms} ms`;
			exitEl.classList.add(code === 0 ? 'ok' : 'bad');
			setStatus('');
		} catch {
			setStatus(t.labError, true);
		} finally {
			proc = null;
			setRunning(false);
			markErrors(errText);
			if (document.activeElement === inBox || !root.contains(document.activeElement)) ta.focus({ preventScroll: true });
		}
	}
	runBtn.addEventListener('click', () => {
		ta.focus({ preventScroll: true });
		void run();
	});
	// One writer at a time: it is let go after each line.
	const stdinWrite = async (s: string) => {
		if (!proc) return;
		const w = proc.stdin.getWriter();
		try {
			await w.write(s);
		} finally {
			w.releaseLock();
		}
	};
	inForm.addEventListener('submit', (e) => {
		e.preventDefault();
		if (!proc) return;
		const line = inBox.value;
		inBox.value = '';
		out(line + '\n', 'in');
		void stdinWrite(line + '\n').catch(() => {});
	});
	inBox.addEventListener('keydown', (e) => {
		if ((e.ctrlKey || e.metaKey) && (e.key === 'c' || e.key === 'C') && inBox.selectionStart === inBox.selectionEnd && proc) stop();
		if ((e.ctrlKey || e.metaKey) && (e.key === 'd' || e.key === 'D') && proc) {
			e.preventDefault();
			const w = proc.stdin.getWriter();
			void w.close().catch(() => {}).finally(() => w.releaseLock());
		}
	});
	// F5 and Ctrl+Enter anywhere in the editor window.
	root.addEventListener('keydown', (e) => {
		if (e.target === ta || e.target === inBox || (e.target as HTMLElement).closest('input, textarea, [contenteditable]')) return;
		if (e.key === 'F5' || ((e.ctrlKey || e.metaKey) && e.key === 'Enter')) {
			e.preventDefault();
			ta.focus({ preventScroll: true });
			void run();
		}
	});
	empty.querySelector('button')!.addEventListener('click', askNew);

	// ----- output height -----
	const split = $('.sqw-split');
	const setH = (h: number) => {
		const max = Math.max(120, root.clientHeight - 150);
		saved.resH = Math.round(Math.min(Math.max(h, 90), max));
		res.style.height = saved.resH + 'px';
	};
	split.addEventListener('pointerdown', (e) => {
		e.preventDefault();
		split.setPointerCapture(e.pointerId);
		const top = res.getBoundingClientRect().bottom;
		const move = (ev: PointerEvent) => setH(top - ev.clientY);
		split.addEventListener('pointermove', move);
		split.addEventListener(
			'pointerup',
			() => {
				split.removeEventListener('pointermove', move);
				save();
			},
			{ once: true }
		);
	});
	split.addEventListener('keydown', (e) => {
		if (e.key === 'ArrowUp') setH(saved.resH + 24);
		else if (e.key === 'ArrowDown') setH(saved.resH - 24);
		else return;
		e.preventDefault();
		save();
	});

	// ----- mode -----
	function setMode(m: Mode) {
		saved.mode = m;
		save();
		o.dock.classList.toggle('sql', m === 'ed');
		o.grid.classList.toggle('sql-mode', m === 'ed');
		for (const b of sw.querySelectorAll<HTMLButtonElement>('button')) b.setAttribute('aria-selected', String(b.dataset.mode === m));
		root.hidden = m !== 'ed';
		o.term.hidden = m === 'ed';
		if (m === 'ed') requestAnimationFrame(() => setH(saved.resH));
		o.onMode(m);
	}
	sw.addEventListener('click', (e) => {
		const b = (e.target as HTMLElement).closest<HTMLButtonElement>('[data-mode]');
		if (b) setMode(b.dataset.mode as Mode);
	});
	// Save before the page goes (an edit in the last second).
	addEventListener('pagehide', () => void saveAll());

	// ----- start -----
	if (!saved.files.length && o.start) saved.files = [absPath(o.start)];
	if (o.start && !saved.files.includes(absPath(o.start)) && !saved.active) saved.files.push(absPath(o.start));
	if (!saved.files.includes(saved.active)) saved.active = saved.files[0] ?? '';
	paintTabs();
	paintEditor();
	setMode(saved.mode === 'term' ? 'term' : 'ed');
	if (saved.active) void pick(saved.active);

	return {
		mode: () => saved.mode,
		setMode,
		focus: () => ta.focus({ preventScroll: true }),
		open,
		saveAll,
		async reload() {
			for (const p of saved.files) {
				const b = bufs.get(p);
				if (b?.loaded) await load(p, true).catch(() => {});
			}
			const b = cur();
			if (b) {
				ta.value = b.text;
				paintEditor();
				paintTabs();
			}
		}
	};
}
