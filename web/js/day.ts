// The day page: Learn, Practice and Quiz on one page so the lab VM stays
// alive between steps. Server HTML is the source; this file adds the lab,
// step switching, checks, the quiz and the crew moments.
import { lab } from './lab';
import { mountTerminal } from './terminal';
import { guest, met, saveAttempt, saveCrew, saveDay, saveQuiz } from './progress';
import { celebrate } from './celebrate';
import { ask } from './ui';
import { heredocSQL, mountSqlWorkspace, sqlplusParts, type SqlWorkspace } from './sqlws';
import { icon } from './icons';
import { mountPyWorkspace, type PyWorkspace } from './pyws';
import { checkMessage } from './checkmsg';

type Ex = {
	key: string;
	setupKey: string;
	setup: string;
	check: string;
	hints: number;
	concepts: string[];
	passed: boolean;
	used: number;
	id: string;
	/** A query task: the page saves the learner's SELECT before the check. */
	query?: boolean;
	db?: 'lab' | 'remote';
	/** The right SELECT: the server compares the rows of both. */
	right?: string;
	ordered?: boolean;
	/** Python days: the file the task names (~/...). */
	file?: string;
};
type Data = {
	lang: string;
	dayId: number;
	prefix: string;
	review?: boolean;
	courseId: number;
	signedIn: boolean;
	met?: string[];
	base: string;
	step: Step;
	release: string;
	prevDayIds: number[];
	completed: boolean;
	concept: boolean;
	exercises: Ex[];
	examples: { i: number; setup?: string; cmd: string }[];
	answers: number[];
	user: { username: string; displayName: string; greeting: string[] };
	/** name is the crew key ("ls", "git:commit"); label is what learners see. */
	crew: { name: string; label?: string; family: string; color: string }[];
	/** the subject whose cast the lesson uses ("" or "linux": the Linux crew) */
	subject?: string;
	/** Oracle subject: the lab gets sqlplus and the database. */
	oracle?: boolean;
	oracleText?: string[];
	/** Python subject: the dock has a code editor. */
	python?: boolean;
	t: Record<string, string>;
};
type Step = 'learn' | 'practice' | 'quiz';

const D: Data = JSON.parse(document.getElementById('day-data')!.textContent!);
const T = D.t;
const $ = <E extends Element = HTMLElement>(s: string, root: ParentNode = document) => root.querySelector<E>(s);
const $$ = <E extends Element = HTMLElement>(s: string, root: ParentNode = document) => [...root.querySelectorAll<E>(s)];
const reduced = matchMedia('(prefers-reduced-motion: reduce)').matches;

// ---------- guests: lock and bookkeeping ----------
if (!D.signedIn) {
	const passed = guest.passed(D.courseId);
	const prev = D.prevDayIds[0];
	let lock = '';
	if (!passed && D.release !== 'all' && prev) {
		const p = guest.day(prev);
		if (p?.status !== 'completed') lock = 'after';
		else if (D.release === 'daily' && new Date(p.at).toDateString() === new Date().toDateString()) lock = 'tomorrow';
	}
	if (lock) {
		$('#locked')!.hidden = false;
		$('#day-body')!.hidden = true;
		$('#locked-why')!.textContent = lock === 'tomorrow' ? T.unlocksTomorrow : T.unlocksAfter;
	} else guest.setDay(D.dayId, D.courseId, 'started');
	if (guest.day(D.dayId)?.status === 'completed') D.completed = true;
	for (const e of D.exercises) {
		const a = guest.attempt(e.key);
		if (a) {
			e.passed = a.passed;
			e.used = a.hints;
		}
	}
}

// ---------- steps ----------
const steps = $$<HTMLElement>('section.step');
const tabs = $$<HTMLAnchorElement>('.tab');
let step: Step = D.step;

function show(next: Step, push = true) {
	if (next === step && push) return;
	const swap = () => {
		step = next;
		for (const s of steps) s.hidden = s.dataset.step !== next;
		for (const t of tabs) t.setAttribute('aria-selected', String(t.dataset.step === next));
		if (next === 'practice') openDock(true);
	};
	const vt = (document as Document & { startViewTransition?: (f: () => void) => unknown }).startViewTransition;
	if (vt && !reduced) vt.call(document, swap);
	else swap();
	if (push) history.pushState({ step: next }, '', next === 'learn' ? D.base : `${D.base}/${next}`);
	const tabsEl = $('.tabs')!;
	if (tabsEl.getBoundingClientRect().top < 0 || scrollY > tabsEl.offsetTop) scrollTo({ top: tabsEl.offsetTop - 56, behavior: reduced ? 'auto' : 'smooth' });
}
for (const t of tabs)
	t.addEventListener('click', (e) => {
		if (e.metaKey || e.ctrlKey || e.shiftKey) return;
		e.preventDefault();
		show(t.dataset.step as Step);
	});
for (const a of $$<HTMLAnchorElement>('[data-go]'))
	a.addEventListener('click', (e) => {
		e.preventDefault();
		show(a.dataset.go as Step);
	});
addEventListener('popstate', (e) => show((e.state?.step as Step) ?? 'learn', false));
history.replaceState({ step }, '');

const typing = (t: EventTarget | null) => t instanceof HTMLElement && (t.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(t.tagName) || !!t.closest('.term'));
addEventListener('keydown', (e) => {
	if (e.metaKey || e.ctrlKey || e.altKey || typing(e.target)) return;
	if (e.key === '1') show('learn');
	else if (e.key === '2') show('practice');
	else if (e.key === '3') show('quiz');
	else if (step === 'quiz') quizKey(e);
});

// ---------- terminal dock ----------
const dock = $('#dock')!;
const dot = $('#lab-dot')!;
const stateEl = $('#lab-state')!;
const bootEl = $('#term-boot')!;
const bootText = $('#boot-text')!;
const bootProg = $('#boot-progress')!;

function openDock(open: boolean) {
	if (open && grid.classList.contains('dock-off')) hideDock(false);
	dock.classList.toggle('open', open);
	const btn = $('#dock-toggle');
	if (btn) btn.innerHTML = open ? chevron('down') : chevron('up');
	if (open) requestAnimationFrame(() => fit?.());
}
const chevron = (d: 'up' | 'down') => icon(d === 'up' ? 'chevron-up' : 'chevron-down');
$('#dock-head')!.addEventListener('click', (e) => {
	if ((e.target as HTMLElement).closest('#lab-reset, #dock-hide, .sqw-mode')) return;
	if (matchMedia('(max-width: 1080px)').matches) openDock(!dock.classList.contains('open'));
});
// Desktop: drag the left edge to resize the lab, or hide it. Saved per browser.
const grid = dock.parentElement!;
const grip = $('#dock-grip')!;
const showBtn = $<HTMLButtonElement>('#dock-show')!;
const DOCK_MIN = 320;
const LESSON_MIN = 420;
const wide = () => !matchMedia('(max-width: 1080px)').matches;
function setWidth(px: number | null, save = true) {
	if (px == null) {
		grid.style.removeProperty('--dock-w');
		localStorage.removeItem('dockW');
		return;
	}
	const w = Math.round(Math.max(DOCK_MIN, Math.min(px, innerWidth - LESSON_MIN)));
	grid.style.setProperty('--dock-w', w + 'px');
	if (save) localStorage.setItem('dockW', String(w));
}
function hideDock(off: boolean) {
	grid.classList.toggle('dock-off', off);
	showBtn.hidden = !off;
	localStorage.setItem('dockOff', off ? '1' : '');
	if (off) showBtn.focus({ preventScroll: true });
	else requestAnimationFrame(() => {
		fit?.();
		focusTerm();
	});
}
{
	const w = Number(localStorage.getItem('dockW'));
	if (w) setWidth(w, false);
	if (localStorage.getItem('dockOff') === '1') {
		grid.classList.add('dock-off');
		showBtn.hidden = false;
	}
}
grip.addEventListener('pointerdown', (e) => {
	if (!wide() || e.button !== 0) return;
	e.preventDefault();
	grip.setPointerCapture(e.pointerId);
	document.body.classList.add('dragging');
	const move = (ev: PointerEvent) => {
		const w = innerWidth - ev.clientX;
		// Drag far enough right and the lab hides.
		if (w < DOCK_MIN - 120) {
			stop();
			hideDock(true);
			return;
		}
		setWidth(w);
	};
	const stop = () => {
		document.body.classList.remove('dragging');
		grip.removeEventListener('pointermove', move);
		grip.removeEventListener('pointerup', stop);
		grip.removeEventListener('pointercancel', stop);
	};
	grip.addEventListener('pointermove', move);
	grip.addEventListener('pointerup', stop);
	grip.addEventListener('pointercancel', stop);
});
grip.addEventListener('dblclick', () => setWidth(null));
grip.addEventListener('keydown', (e) => {
	const step = e.shiftKey ? 80 : 24;
	if (e.key === 'ArrowLeft') setWidth(dock.offsetWidth + step);
	else if (e.key === 'ArrowRight') setWidth(dock.offsetWidth - step);
	else if (e.key === 'Home') setWidth(null);
	else return;
	e.preventDefault();
});
$('#dock-hide')!.addEventListener('click', () => hideDock(true));
showBtn.addEventListener('click', () => hideDock(false));
addEventListener('resize', () => {
	const w = Number(localStorage.getItem('dockW'));
	if (w && wide()) setWidth(w, false);
});

$('#lab-reset')!.addEventListener('click', () => {
	void ask({ title: T.resetConfirm, danger: true }).then((ok) => ok && lab.reset());
});

function paintState() {
	const s = lab.state;
	dot.className = 'dot ' + (s === 'ready' ? 'ready' : s === 'error' || s === 'unsupported' ? 'bad' : 'busy');
	const text = s === 'ready' ? T.labReady : s === 'unsupported' ? T.labUnsupported : s === 'error' ? T.labError : lab.message ? T.labDownloading : T.labBooting;
	stateEl.textContent = text;
	bootEl.hidden = s === 'ready';
	bootText.textContent = text;
	bootProg.textContent = s === 'booting' ? lab.message : s === 'error' || s === 'unsupported' ? lab.message : '';
	for (const b of $$<HTMLButtonElement>('[data-run], [data-check], [data-reset]')) b.disabled = s === 'unsupported' || s === 'error';
}
lab.addEventListener('state', paintState);

let fit: (() => void) | null = null;
async function startTerminal() {
	const t = await mountTerminal($('#term')!);
	fit = t.fit;
	termFocus = t.focus;
}
let termFocus = () => {};
// Oracle days: the SQL window shares the dock with the terminal.
let sql: SqlWorkspace | null = null;
// Python days: the code editor shares the dock with the terminal.
let py: PyWorkspace | null = null;
const focusTerm = () => (sql?.mode() === 'sql' ? sql.focus() : py?.mode() === 'ed' ? py.focus() : termFocus());
// Commands typed into the terminal: the editor steps aside first.
const toTerm = () => {
	sql?.setMode('term');
	py?.setMode('term');
};

// ---------- crew ----------
const lineup = new Map($$<HTMLElement>('.lineup .member').map((m) => [m.dataset.crew!, m]));
const faceSVG = new Map([...lineup].map(([n, m]) => [n, $('svg.face', m)!.outerHTML]));
const dockCrew = $('#dock-crew')!;
const usedNow = new Set<string>();
const castOf = D.subject && D.subject !== 'linux' ? D.subject : '';
const labelOf = (name: string) => D.crew.find((c) => c.name === name)?.label ?? name.slice(name.indexOf(':') + 1);
met.seed(D.met);
for (const [name, m] of lineup) if (met.has(name)) m.classList.replace('unmet', 'lit');

const toast = $('#toast')!;
let toastTimer = 0;
function hop(el: Element | null) {
	if (!el || reduced) return;
	el.classList.remove('hop');
	void (el as HTMLElement).offsetWidth;
	el.classList.add('hop');
}
function meet(name: string) {
	const m = lineup.get(name);
	if (!m) return;
	if (!usedNow.has(name)) {
		usedNow.add(name);
		$('#crew-none')?.remove();
		const b = document.createElement('button');
		b.type = 'button';
		b.title = labelOf(name);
		b.innerHTML = faceSVG.get(name)!;
		b.addEventListener('click', () => m.scrollIntoView({ behavior: reduced ? 'auto' : 'smooth', inline: 'center', block: 'nearest' }));
		dockCrew.append(b);
		hop(b);
	}
	const first = met.add(name);
	if (first) void saveCrew(D.signedIn, name, D.dayId).then(celebrate).catch(() => {});
	if (first || m.classList.contains('unmet')) {
		m.classList.replace('unmet', 'lit');
		hop(m);
		const color = D.crew.find((c) => c.name === name)?.color ?? '#ffb547';
		toast.style.setProperty('--rib', color);
		toast.innerHTML = `${faceSVG.get(name)} <span>${T.crewMet ?? ''} <b>${labelOf(name)}</b></span>`;
		toast.hidden = false;
		hop(toast);
		clearTimeout(toastTimer);
		toastTimer = window.setTimeout(() => (toast.hidden = true), 2600);
	}
}
function commandsOf(line: string) {
	const out: string[] = [];
	for (const part of line.split(/\|\||&&|[|;]|\$\(|`/)) {
		const words = part.trim().split(/\s+/).filter((w) => !w.includes('=') && w !== 'sudo' && w !== 'time');
		if (words[0]) out.push(words[0].replace(/^[({]+/, ''));
	}
	return out;
}
// The crew keys a typed line uses. Linux: the first word of each part. A
// subject cast: any word that names a member ("git commit" meets commit).
function crewOf(line: string) {
	if (!castOf) return commandsOf(line);
	return (line.match(/[A-Za-z_][A-Za-z0-9_-]*/g) ?? []).map((w) => castOf + ':' + w.toLowerCase());
}
// The crew key of a concept id: cmd.ls -> ls, git.commit or git.concept.x -> git:x.
function conceptCrew(id: string) {
	if (!castOf) return id.startsWith('cmd.') ? id.slice(4) : '';
	const p = id.split('.');
	if (p.length < 2) return '';
	return castOf + ':' + (p[1] === 'concept' && p[2] ? p[2] : p[1]);
}
lab.addEventListener('command', (e) => {
	for (const c of crewOf((e as CustomEvent<string>).detail)) meet(c);
});

// Command chips in the text: type it, don't run it.
document.addEventListener('click', (e) => {
	const chip = (e.target as HTMLElement).closest<HTMLElement>('.chip');
	if (!chip) return;
	openDock(true);
	if (lab.state !== 'ready') return;
	toTerm();
	lab.input('\x15'); // clear the current line first
	lab.type(chip.dataset.type!, false);
	focusTerm();
});

// ---------- examples ----------
// A button that is working shows a spinner and waits.
function busy(b: HTMLButtonElement, on: boolean) {
	b.disabled = on;
	if (on) b.setAttribute('aria-busy', 'true');
	else b.removeAttribute('aria-busy');
}
for (const b of $$<HTMLButtonElement>('[data-run]')) {
	b.addEventListener('click', async () => {
		const ex = D.examples.find((x) => x.i === Number(b.dataset.run));
		if (!ex) return;
		openDock(true);
		// Oracle: the setup and the SQL both run on the server, next to the
		// database (ms). Each Run makes the example's tables fresh again, so
		// the result matches the one on the page.
		const q = sql ? heredocSQL(ex.cmd) : null;
		const prep = sql && q ? (ex.setup ? sql.prep(ex.setup) : Promise.resolve(true)) : null;
		if (sql && q && prep) {
			busy(b, true);
			try {
				await prep;
				await sql.openExample(`${T.sqlExample} ${D.examples.indexOf(ex) + 1}`, q.db, q.sql);
			} finally {
				busy(b, false);
			}
			return;
		}
		await lab.boot();
		if (lab.state !== 'ready') return;
		if (ex.setup) {
			busy(b, true);
			try {
				await lab.setupOnce(`${D.prefix}-e-${ex.i}`, ex.setup, { clear: `${D.prefix}-e-` });
			} catch {
				/* the lab can't run here */
			}
			busy(b, false);
		}
		if (sql && q) return sql.openExample(`${T.sqlExample} ${D.examples.indexOf(ex) + 1}`, q.db, q.sql);
		toTerm();
		lab.input('\x15');
		lab.type(ex.cmd);
		focusTerm();
	});
}

// Python days: an example's file opens in the editor (its setup makes it).
for (const b of $$<HTMLButtonElement>('[data-pyopen]')) {
	b.addEventListener('click', async () => {
		const ex = D.examples.find((x) => x.i === Number(b.dataset.ex));
		openDock(true);
		await lab.boot();
		if (lab.state !== 'ready') return;
		if (ex?.setup) {
			busy(b, true);
			await lab.setupOnce(`${D.prefix}-e-${ex.i}`, ex.setup, { clear: `${D.prefix}-e-` }).catch(() => null);
			busy(b, false);
		}
		await py?.open(b.dataset.pyopen!);
	});
}
// A try or a task that names a file: write it in the editor.
for (const b of $$<HTMLButtonElement>('.try [data-pyfile]')) {
	b.addEventListener('click', () => {
		openDock(true);
		void py?.open(b.dataset.pyfile!);
	});
}

// ---------- try it ----------
// A try step often looks at what the examples above it made (an Oracle
// table). The outputs on the page were recorded by the checker, so the page
// gets the try ready itself: its own setup, or on Oracle days the examples
// above it (the server decides, data-prep). Once, the first time the box is
// on screen; the button runs it again, then opens the SQL window or the
// terminal.
const tryBtns = $$<HTMLButtonElement>('[data-try]');
// Oracle setups run on the server (sql.prep, a few ms); a marker in the
// browser keeps the automatic run to once. Anything else runs in the lab.
const tryOnServer = (b: HTMLButtonElement) => !!sql && (!b.dataset.prep || !!sqlplusParts(b.dataset.prep));
const prepTry = (b: HTMLButtonElement, force: boolean): Promise<unknown> => {
	const script = b.dataset.prep;
	if (!script) return Promise.resolve(null);
	if (sql && sqlplusParts(script)) {
		const key = `ll-prep:${D.user.username}:${D.prefix}-t-${b.dataset.try}`;
		if (!force && localStorage.getItem(key)) return Promise.resolve(null);
		const p = sql.prep(script);
		if (p) return p.then((ok) => ok && localStorage.setItem(key, '1'));
	}
	return lab.setupOnce(`${D.prefix}-t-${b.dataset.try}`, script, { force }).catch(() => null);
};
for (const b of tryBtns) {
	b.addEventListener('click', async () => {
		openDock(true);
		if (!tryOnServer(b)) {
			await lab.boot();
			if (lab.state !== 'ready') return;
		}
		busy(b, true);
		await prepTry(b, true);
		busy(b, false);
		if (sql) {
			sql.openTask(`${b.dataset.name ?? ''} ${tryBtns.indexOf(b) + 1}`.trim(), 'lab', b.dataset.sql ?? '');
			sql.focus();
			return;
		}
		focusTerm();
	});
}
const autoTry = tryBtns.filter((b) => b.dataset.prep);
if (autoTry.length && 'IntersectionObserver' in window) {
	const io = new IntersectionObserver((entries) => {
		for (const e of entries) {
			if (!e.isIntersecting) continue;
			io.unobserve(e.target);
			const b = e.target as HTMLButtonElement;
			// Oracle days start the lab anyway; elsewhere only use a running one.
			if (tryOnServer(b)) void prepTry(b, false);
			else if (D.oracle) void lab.boot().then(() => lab.state === 'ready' && prepTry(b, false));
			else if (lab.state === 'ready') void prepTry(b, false);
		}
	});
	for (const b of autoTry) io.observe(b);
}

// ---------- exercises ----------
// Exercise files are set up once, in page order, when the lab is ready.
const queuePrepare: (() => Promise<unknown>)[] = [];
const exEls = $$<HTMLElement>('section.ex');
const countEl = $('#ex-count');
const leftEl = $('#practice-left');
function paintCount() {
	const n = D.exercises.filter((e) => e.passed).length;
	const all = D.exercises.length;
	if (countEl) {
		countEl.textContent = `${n}/${all}`;
		countEl.classList.toggle('all', n === all && all > 0);
	}
	if (leftEl) leftEl.textContent = n === all ? T.practiceAllDone ?? '' : (T.practiceLeft ?? '').replace('{n}', String(all - n));
}

exEls.forEach((el, i) => {
	const ex = D.exercises[i];
	const res = $('.result', el)!;
	const hintBtn = $<HTMLButtonElement>('[data-hint-btn]', el)!;
	const hintCount = $('[data-hint-count]', el)!;
	const checkBtn = $<HTMLButtonElement>('[data-check]', el)!;
	const hints = $$<HTMLLIElement>('[data-hint]', el);
	const say = (kind: 'ok' | 'no' | 'info', text: string) => {
		res.className = `result show ${kind}`;
		res.textContent = text;
	};
	const paintHints = () => {
		hints.forEach((h, j) => (h.hidden = j >= ex.used));
		hintBtn.hidden = ex.used >= ex.hints;
		hintCount.textContent = `${ex.used}/${ex.hints}`;
		$('span', hintBtn)!.textContent = ex.used ? T.nextHint : T.hint;
	};
	const paintPassed = () => el.classList.toggle('passed', ex.passed);
	paintHints();
	paintPassed();

	// Set once the files are in place on this page. Check never runs the
	// setup again after that, so it can't undo the learner's work.
	let ready = false;
	async function prepare(force = false): Promise<'ran' | 'done' | 'failed'> {
		try {
			const r = await lab.setupOnce(ex.setupKey, ex.setup, { force });
			if (r && r.exitCode !== 0) {
				say('no', `${r.stdout}${r.stderr}`.trim() || `setup exited ${r.exitCode}`);
				return 'failed';
			}
			ready = true;
			if (force) say('info', T.resetDone);
			return r ? 'ran' : 'done';
		} catch {
			return 'failed';
		}
	}
	ex.passed || queuePrepare.push(() => prepare());

	hintBtn.addEventListener('click', () => {
		ex.used = Math.min(ex.hints, ex.used + 1);
		paintHints();
	});
	const taskTab = `${T.sqlTask} ${i + 1}`;
	$('[data-sqltask]', el)?.addEventListener('click', () => {
		openDock(true);
		sql?.openTask(taskTab, ex.db ?? 'lab', (T.sqlTaskStart ?? '').replace('{n}', String(i + 1)) + '\n');
	});
	$('[data-pyfile]', el)?.addEventListener('click', async () => {
		openDock(true);
		// The setup makes (and empties) the folder: let it run first, so it
		// can't remove what the learner writes.
		if (!ex.passed && !ready) await prepare();
		await py?.open(ex.file!);
	});
	$('[data-reset]', el)!.addEventListener('click', async () => {
		openDock(true);
		say('info', T.preparing);
		await prepare(true);
		await py?.reload();
	});
	checkBtn.addEventListener('click', async () => {
		openDock(true);
		checkBtn.disabled = true;
		const label = $('span', checkBtn)!;
		try {
			if (!ex.passed && !ready) {
				label.textContent = T.preparing;
				const p = await prepare();
				if (p === 'failed') return;
				if (p === 'ran') {
					say('info', T.prepared);
					return;
				}
			}
			label.textContent = T.checking;
			if (ex.query) {
				// Save the learner's SELECT where the check reads it.
				const q = sql?.queryFor(taskTab);
				if (!q) {
					say('no', T.sqlNoQuery);
					return;
				}
				const fast = ex.right ? await serverCheck(ex, q) : null;
				if (!fast) {
					// No answer from the server: check in the lab, the old way.
					const b64 = btoa(String.fromCharCode(...new TextEncoder().encode(q)));
					await lab.exec(`mkdir -p "$HOME/.sql" && printf %s '${b64}' | base64 -d > "$HOME/.sql/${ex.id}.sql"`, 'user');
				} else {
					await finishCheck(fast.ok, fast.why);
					return;
				}
			}
			// The editor's last changes go to the file the check reads.
			await py?.saveAll();
			const r = await lab.exec(ex.check, 'user');
			const ok = r.exitCode === 0;
			await finishCheck(ok, ok ? '' : checkMessage(r.stdout || r.stderr, D.lang, T.notYet));
		} catch {
			say('no', T.labError);
		} finally {
			label.textContent = T.check;
			checkBtn.disabled = false;
		}
	});
	async function finishCheck(ok: boolean, why: string) {
		if (ok) say('ok', T.passed);
		// Rows the SQL window changed stay invisible to the check until Commit.
		else say('no', !ex.query && sql?.pending() ? `${why}\n${T.sqlUncommitted}` : why);
		if (ok && !ex.passed) {
			ex.passed = true;
			paintPassed();
			paintCount();
			for (const f of $$('.ex-head .face', el)) hop(f);
			for (const c of ex.concepts) {
				const k = conceptCrew(c);
				if (k) meet(k);
			}
		}
		// The answer shows now; saving it does not hold the button.
		void saveAttempt(D.signedIn, ex.key, ok, ex.used, ex.concepts)
			.catch(() => null)
			.then(celebrate);
	}
});
paintCount();

// ---------- quiz ----------
const qs = $$<HTMLElement>('.quiz-q');
let qi = 0;
let score = 0;
const picked: (number | null)[] = qs.map(() => null);
function answer(i: number, j: number) {
	if (picked[i] !== null) return;
	picked[i] = j;
	const q = qs[i];
	const right = D.answers[i];
	if (j === right) score++;
	for (const o of $$<HTMLButtonElement>('.opt', q)) {
		const k = Number(o.dataset.opt);
		o.disabled = true;
		if (k === right) o.classList.add('right');
		else if (k === j) o.classList.add('wrong');
	}
	$('.quiz-why', q)!.hidden = false;
	const nb = $<HTMLButtonElement>('[data-next]', q)!;
	nb.hidden = false;
	nb.focus({ preventScroll: true });
}
function nextQ() {
	if (picked[qi] === null) return;
	qs[qi].hidden = true;
	qi++;
	if (qi < qs.length) {
		qs[qi].hidden = false;
		return;
	}
	const done = $('.quiz-done')!;
	done.hidden = false;
	$('#quiz-score')!.textContent = `${score}/${qs.length}`;
	const ratio = score / qs.length;
	$('#quiz-word')!.textContent = ratio === 1 ? T.quizPerfect : ratio >= 0.6 ? T.quizGood : T.quizLow;
	if (ratio === 1) for (const f of $$('#finish .face')) hop(f);
	const review = D.review ? Number(D.prefix.replace('review-', '')) || 0 : 0;
	void saveQuiz(D.signedIn, { dayId: D.review ? 0 : D.dayId, review, score, total: qs.length, answers: picked.map((p) => p ?? -1) })
		.then(celebrate)
		.catch(() => {});
}
qs.forEach((q, i) => {
	for (const o of $$<HTMLButtonElement>('.opt', q)) o.addEventListener('click', () => answer(i, Number(o.dataset.opt)));
	$('[data-next]', q)!.addEventListener('click', nextQ);
});
$('[data-retake]')?.addEventListener('click', () => {
	qi = 0;
	score = 0;
	picked.fill(null);
	$('.quiz-done')!.hidden = true;
	qs.forEach((q, i) => {
		q.hidden = i !== 0;
		$('.quiz-why', q)!.hidden = true;
		$('[data-next]', q)!.hidden = true;
		for (const o of $$<HTMLButtonElement>('.opt', q)) {
			o.disabled = false;
			o.classList.remove('right', 'wrong');
		}
	});
});
function quizKey(e: KeyboardEvent) {
	if (qi >= qs.length) return;
	const k = e.key.toUpperCase();
	if (k.length === 1 && k >= 'A' && k <= 'F') {
		const j = k.charCodeAt(0) - 65;
		if ($(`.opt[data-opt="${j}"]`, qs[qi])) answer(qi, j);
	} else if (e.key === 'Enter' && picked[qi] !== null) {
		e.preventDefault();
		nextQ();
	}
}

// ---------- finish ----------
const finishBtn = $<HTMLButtonElement>('#finish-btn');
function paintFinish() {
	if (!D.completed) return;
	$('#finish')!.classList.add('done');
	$('#finish-title')!.textContent = T.dayComplete;
	if (finishBtn) finishBtn.hidden = true;
	$('#next-day')?.classList.add('go');
}
paintFinish();
finishBtn?.addEventListener('click', async () => {
	finishBtn.disabled = true;
	try {
		const res = await saveDay(D.signedIn, D.dayId, D.courseId, 'completed');
		D.completed = true;
		paintFinish();
		if (res?.summary && res.t?.summary) {
			const p = document.createElement('p');
			p.className = 'finish-sum';
			p.textContent = res.t.summary;
			$('#finish')!.append(p);
		}
		celebrate(res);
		for (const f of $$('#finish .face')) hop(f);
	} catch {
		finishBtn.disabled = false;
	}
});

// ---------- go ----------
lab.setIdentity(D.user);
if (D.oracle) {
	lab.setOracle(D.oracleText ?? []);
	sql = mountSqlWorkspace({
		dock,
		grid,
		term: $('#term')!,
		head: $('#dock-head')!,
		t: T,
		signedIn: D.signedIn,
		page: D.prefix,
		onMode: (m) => m === 'term' && requestAnimationFrame(() => fit?.())
	});
}
// The exercise setups, in page order, once the lab is up.
let prepared: Promise<unknown> = Promise.resolve();
if (D.python) {
	// Start with the first task's file that is not done yet.
	const start = (D.exercises.find((e) => e.file && !e.passed) ?? D.exercises.find((e) => e.file))?.file;
	py = mountPyWorkspace({
		dock,
		grid,
		term: $('#term')!,
		head: $('#dock-head')!,
		t: T,
		user: D.user.username,
		start,
		ready: () => prepared,
		onMode: (m) => m === 'term' && requestAnimationFrame(() => fit?.()),
		onRun: (code) => {
			for (const c of crewOf(code)) meet(c);
		}
	});
}
paintState();
if (!$('#day-body')!.hidden) {
	void startTerminal();
	prepared = lab.boot().then(async () => {
		if (lab.state !== 'ready') return;
		for (const p of queuePrepare) await p();
	});
}
if (step === 'practice') openDock(true);

/** A query task checked on the server: both queries run next to the
 *  database in one request. null: no answer, so the page checks in the lab. */
async function serverCheck(ex: Ex, query: string): Promise<{ ok: boolean; why: string } | null> {
	try {
		const r = await fetch('/api/oracle/check', {
			method: 'POST',
			credentials: 'same-origin',
			headers: { 'Content-Type': 'application/json' },
			body: JSON.stringify({ db: ex.db ?? 'lab', right: ex.right, query, ordered: !!ex.ordered })
		});
		if (!r.ok) return null;
		const v = (await r.json()) as { ok: boolean; why?: string; got?: number; want?: number; error?: string };
		const fill = (s: string) => s.replace('{got}', String(v.got ?? 0)).replace('{want}', String(v.want ?? 0)).replace('{error}', v.error ?? '');
		const why = v.ok
			? ''
			: fill(
					{ order: T.sqlChkOrder, count: T.sqlChkCount, values: T.sqlChkValues, error: T.sqlChkError, notquery: T.sqlChkNotQuery, right: T.sqlChkRight }[v.why ?? ''] ?? T.notYet
				);
		return { ok: v.ok, why };
	} catch {
		return null;
	}
}
