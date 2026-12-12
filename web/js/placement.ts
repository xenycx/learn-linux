// The placement test. It walks the courses in path order. Each course with
// a test is one block: 3 questions, then 1 task in the real lab. A passed
// block moves on; the first miss (or "stop here") ends the test.
// Same rules as the old placement page.
import { lab } from './lab';
import { mountTerminal } from './terminal';
import { guest, savePlacement } from './progress';
import { icon } from './icons';
import { checkMessage } from './checkmsg';

type Quiz = { question: string; options: string[]; answer: number; explanation: string };
type Block = { courseId: number; quizzes: Quiz[]; task: { task: string; setup: string; check: string } | null };
type Course = { id: number; slug: string; title: string; prereqs: number[]; total: number; done: number; passed: boolean };
type Score = { quiz: number; of: number; task: boolean | null };
type Mark = '' | 'ok' | 'bad' | 'cur';
type Outcome = { courseId: number; passed: boolean; stopped?: boolean; score: Score; marks: Mark[] };

const D: { lang: string; signedIn: boolean; retake?: string; blocks: Block[]; courses: Course[]; t: Record<string, string>; user: { username: string; displayName: string; greeting: string[] }; oracle?: boolean; oracleText?: string[] } = JSON.parse(
	document.getElementById('pl-data')!.textContent!
);
const T = D.t;
const f = (s: string, a: unknown, b?: unknown) => s.replace('{a}', String(a)).replace('{b}', String(b ?? ''));
const $ = <E extends HTMLElement = HTMLElement>(s: string) => document.querySelector<E>(s)!;
const esc = (s: string) => s.replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c]!);
const ARROW = icon('arrow-right');
const run = $('#pl-run');
const main = $('#pl-main');
const title = (id: number) => D.courses.find((c) => c.id === id)?.title ?? '';
const calm = matchMedia('(prefers-reduced-motion: reduce)');

let bi = 0;
let qi = 0;
let answers: (number | null)[] = [];
let outcomes: Outcome[] = [];
let phase: 'quiz' | 'task' | 'passed' | 'result' = 'quiz';
let taskRan = false;
let setupFailed = false;
let termReady = false;
const labDown = () => lab.state === 'unsupported' || lab.state === 'error';
const block = () => D.blocks[bi];
const score = () => answers.filter((a, i) => a !== null && a === block().quizzes[i].answer).length;

lab.setIdentity(D.user);
if (D.oracle) lab.setOracle(D.oracleText ?? []);
lab.addEventListener('state', () => {
	const dot = $('#lab-dot');
	dot.className = 'dot ' + (lab.state === 'ready' ? 'ready' : labDown() ? 'bad' : 'busy');
	$('#lab-state').textContent = lab.state === 'ready' ? T.labReady : T.labBooting;
});

// Swap what the stage shows. Where the browser can, the old view slides out
// and the new one slides in (View Transitions); otherwise it just rises in.
function stage(render: () => void): Promise<void> {
	const vt = (document as Document & { startViewTransition?: (f: () => void) => { updateCallbackDone: Promise<void> } }).startViewTransition;
	if (vt && !calm.matches) return vt.call(document, render).updateCallbackDone.catch(() => {});
	render();
	main.classList.remove('rise');
	void main.offsetWidth;
	main.classList.add('rise');
	return Promise.resolve();
}
function setPhase(p: typeof phase) {
	phase = p;
	run.dataset.phase = p;
	layout();
}
// The rail is a column beside the stage on wide screens and a strip on top
// on narrow ones or while the lab takes the right side.
const wide = matchMedia('(min-width: 1200px)');
function layout() {
	run.classList.toggle('strip', !wide.matches || phase === 'task');
}
wide.addEventListener('change', layout);

// One stop per course with a test: a pin, the title, and a tick per question
// plus one for the task. The rail is built once and then only its classes
// change, so a CSS animation plays only on the stop or tick that just changed.
const tickCount = (b: Block) => b.quizzes.length + (b.task ? 1 : 0);
function stopHTML(b: Block, i: number) {
	const ticks = Array.from({ length: tickCount(b) }, (_, k) => (k === b.quizzes.length ? `<i class="tk">${icon('terminal', 9)}</i>` : '<i></i>')).join('');
	return `<li class="pl-stop"><span class="pin" aria-hidden="true"><span class="n num">${i + 1}</span>${icon('check', 15)}${icon('x', 13)}</span><span class="txt"><span class="t">${esc(title(b.courseId))}</span><span class="ticks" aria-hidden="true">${ticks}</span></span></li>`;
}
function marksNow(): Mark[] {
	const b = block();
	const m: Mark[] = b.quizzes.map((q, i) => (answers[i] === null ? (phase === 'quiz' && i === qi ? 'cur' : '') : answers[i] === q.answer ? 'ok' : 'bad'));
	if (b.task) m.push(phase === 'task' ? 'cur' : '');
	return m;
}
function rail() {
	const ol = $('#pl-rail');
	if (!ol.children.length) ol.innerHTML = D.blocks.map(stopHTML).join('');
	D.blocks.forEach((b, i) => {
		const li = ol.children[i] as HTMLElement;
		const o = outcomes.find((x) => x.courseId === b.courseId);
		const cur = i === bi && phase !== 'result' && !o;
		const st = o ? (o.passed ? 'ok' : 'bad') : cur ? 'cur' : 'todo';
		if (li.dataset.st !== st) {
			li.dataset.st = st;
			if (cur) li.setAttribute('aria-current', 'step');
			else li.removeAttribute('aria-current');
			if (cur) li.scrollIntoView({ block: 'nearest', inline: 'nearest', behavior: calm.matches ? 'auto' : 'smooth' });
		}
		const marks: Mark[] = o ? o.marks : cur ? marksNow() : [];
		li.querySelectorAll('.ticks i').forEach((t, k) => {
			const m = marks[k] ?? '';
			if ((t as HTMLElement).dataset.m !== m) (t as HTMLElement).dataset.m = m;
		});
	});
}
function head(extra = '') {
	return `<header class="pl-head"><p class="pl-count num">${f(T.placementBlock, bi + 1, D.blocks.length)}${extra}</p><h1 class="pl-title">${esc(title(block().courseId))}</h1></header>`;
}
function focusTop() {
	scrollTo({ top: 0, behavior: 'instant' as ScrollBehavior });
	main.querySelector<HTMLElement>('[tabindex="-1"]')?.focus({ preventScroll: true });
}

function start() {
	$('#pl-intro').hidden = true;
	run.hidden = false;
	void lab.boot();
	outcomes = [];
	bi = 0;
	beginBlock();
	focusTop();
}
function beginBlock() {
	qi = 0;
	answers = block().quizzes.map(() => null);
	taskRan = false;
	setupFailed = false;
	setPhase('quiz');
	renderQuiz();
}

function renderQuiz() {
	rail();
	$('#pl-dock').hidden = true;
	const q = block().quizzes[qi];
	const chosen = answers[qi];
	const opts = q.options
		.map((o, k) => {
			let cls = '';
			if (chosen !== null && k === q.answer) cls = 'right';
			else if (chosen === k) cls = 'wrong';
			return `<li><button class="opt ${cls}" data-k="${k}" ${chosen !== null ? 'disabled' : ''}><span class="k">${String.fromCharCode(65 + k)}</span><span class="prose">${o}</span></button></li>`;
		})
		.join('');
	let note = '';
	const b = block();
	if (!b.task) note = T.placementNoTask;
	else if (labDown()) note = T.placementNoLab;
	else if (qi === b.quizzes.length - 1 && lab.state !== 'ready') note = T.placementLabWait;
	main.innerHTML = `${head()}
	<div class="quiz-q${chosen !== null ? ' answered' : ''}">
		<div class="qn num" tabindex="-1">${f(T.question, qi + 1, b.quizzes.length)}</div>
		<div class="question prose">${q.question}</div>
		<ul class="options">${opts}</ul>
		${chosen !== null ? `<div class="quiz-why prose" role="status"><p><strong>${chosen === q.answer ? T.correct : T.wrong}.</strong></p>${q.explanation}</div>` : ''}
		<div class="quiz-foot"><button class="btn plain" id="stop">${T.placementStop}</button>
		${chosen !== null ? `<button class="btn go" id="next">${T.nextQuestion} ${ARROW}</button>` : `<span class="keys">${T.quizKeys}</span>`}</div>
	</div>
	${note ? `<p class="note pl-note">${note}</p>` : ''}`;
	for (const btn of main.querySelectorAll<HTMLButtonElement>('.opt')) btn.onclick = () => choose(Number(btn.dataset.k));
	$('#stop').onclick = stopHere;
	const nb = document.getElementById('next');
	if (nb) {
		nb.onclick = nextQuestion;
		nb.focus({ preventScroll: true });
	}
}
function choose(k: number) {
	if (answers[qi] !== null) return;
	answers[qi] = k;
	renderQuiz();
}
function nextQuestion() {
	if (phase !== 'quiz' || answers[qi] === null) return;
	if (qi < block().quizzes.length - 1) {
		qi++;
		stage(() => {
			renderQuiz();
			focusTop();
		});
	} else afterQuiz();
}
function afterQuiz() {
	const of = block().quizzes.length;
	if (score() < Math.min(of, 2)) return finishBlock(false);
	if (!block().task || labDown()) return finishBlock(score() >= of);
	setPhase('task');
	void renderTask('', '').then(() => {
		main.classList.remove('rise');
		void main.offsetWidth;
		main.classList.add('rise');
		focusTop();
	});
}

async function renderTask(msg: string, kind: '' | 'ok' | 'no' | 'info', state: 'idle' | 'busy' | 'ready' = 'idle') {
	rail();
	const t = block().task!;
	$('#pl-dock').hidden = false;
	if (!termReady) {
		termReady = true;
		await mountTerminal($('#term'));
	}
	const actions =
		labDown() || setupFailed
			? `<button class="btn go" id="skip">${T.nextStep} ${ARROW}</button>`
			: state === 'idle'
				? `<button class="btn go" id="begin">${T.placementBeginTask}</button><button class="btn plain" id="skip">${T.placementSkipTask}</button>`
				: `<button class="btn" id="begin" ${state === 'busy' ? 'disabled' : ''}>${T.prepare}</button><button class="btn go check" id="check" ${state === 'busy' ? 'disabled' : ''}>${T.check}</button><button class="btn plain" id="skip">${T.placementSkipTask}</button>`;
	main.innerHTML = `${head(` · ${score()}/${block().quizzes.length}`)}
	<section class="ex pl-task">
		<div class="ex-head"><span class="ex-n">${icon('terminal')}</span><h3 tabindex="-1">${T.placementTask}</h3></div>
		<div class="task prose">${t.task}</div>
		<p class="note">${T.placementTaskLead}</p>
		<div class="ex-actions">${actions}</div>
		${msg ? `<div class="result show ${kind}" role="status">${esc(msg)}</div>` : ''}
	</section>
	<div class="quiz-foot"><button class="btn plain" id="stop">${T.placementStop}</button></div>`;
	$('#stop').onclick = stopHere;
	document.getElementById('skip')!.onclick = () => finishBlock(false);
	const begin = document.getElementById('begin');
	if (begin) begin.onclick = prepareTask;
	const check = document.getElementById('check');
	if (check) check.onclick = checkTask;
}
async function prepareTask() {
	void renderTask(T.preparing, 'info', 'busy');
	const r = await lab.exec(block().task!.setup, 'root');
	if (r.exitCode === 0) {
		taskRan = true;
		void renderTask(T.prepared, 'ok', 'ready');
	} else {
		setupFailed = true;
		void renderTask(T.placementSetupFailed, 'no');
	}
}
async function checkTask() {
	void renderTask(T.checking, 'info', 'busy');
	const r = await lab.exec(block().task!.check, 'user');
	if (r.exitCode === 0) finishBlock(true);
	else void renderTask(checkMessage(r.stdout || r.stderr, D.lang, T.notYet), 'no', 'ready');
}

function finishBlock(taskOk: boolean, stopped = false) {
	const b = block();
	const of = b.quizzes.length;
	const ran = !!b.task && !labDown() && !setupFailed && phase === 'task' && taskRan;
	const passed = !stopped && (ran ? score() >= Math.min(of, 2) && taskOk : score() >= of);
	const marks: Mark[] = b.quizzes.map((q, i) => (answers[i] === null ? '' : answers[i] === q.answer ? 'ok' : 'bad'));
	if (b.task) marks.push(ran ? (taskOk ? 'ok' : 'bad') : phase === 'task' ? 'bad' : '');
	outcomes.push({ courseId: b.courseId, passed, stopped, score: { quiz: score(), of, task: ran ? taskOk : null }, marks });
	if (passed && bi < D.blocks.length - 1) {
		setPhase('passed');
		stage(() => {
			rail();
			$('#pl-dock').hidden = true;
			main.innerHTML = `<div class="pl-pass" role="status"><span class="pl-seal" aria-hidden="true">${icon('check', 30)}</span><h2 tabindex="-1">${T.placementBlockPassed}</h2><p class="lead"><b>${esc(title(b.courseId))}</b>. ${T.placementBlockPassedLead}</p>
			<div class="pl-actions"><button class="btn go big" id="nextb">${T.nextCourse}: ${esc(title(D.blocks[bi + 1].courseId))} ${ARROW}</button><button class="btn plain" id="see">${T.placementSeeResult}</button></div></div>`;
			$('#nextb').onclick = () => {
				bi++;
				stage(() => {
					beginBlock();
					focusTop();
				});
			};
			$('#see').onclick = () => void finish();
			focusTop();
			$('#nextb').focus({ preventScroll: true });
		});
	} else void finish();
}
function stopHere() {
	if (phase === 'quiz' || phase === 'task') finishBlock(false, true);
}

function nextCourse(done: (id: number) => boolean) {
	const known = new Set(D.courses.map((c) => c.id));
	return D.courses.find((c) => !done(c.id) && c.prereqs.every((p) => !known.has(p) || done(p))) ?? D.courses.find((c) => !done(c.id));
}

// The result is the whole path. The green line runs down through what the
// learner has, each passed pin lights as the line reaches it, then the amber
// pin drops on the course to start with.
async function finish() {
	const passedIds = new Set(outcomes.filter((o) => o.passed).map((o) => o.courseId));
	const guestDays = D.signedIn ? {} : guest.completedByCourse();
	const doneByDays = (id: number) => {
		const c = D.courses.find((x) => x.id === id);
		return !!c && c.total > 0 && (D.signedIn ? c.done : guestDays[id] ?? 0) >= c.total;
	};
	const has = (id: number) => passedIds.has(id) || doneByDays(id);
	const rec = nextCourse(has);
	const tested = new Set(D.blocks.map((b) => b.courseId));
	const lead =
		passedIds.size === 0 ? T.placementNonePassed : outcomes.length === D.blocks.length && outcomes.every((o) => o.passed) ? T.placementAllPassed : f(T.placementSomePassed, passedIds.size);
	const rows = D.courses
		.map((c, i) => {
			const o = outcomes.find((x) => x.courseId === c.id);
			const ok = has(c.id);
			const st = o?.passed ? T.passedByTest : ok ? T.completed : o?.stopped ? T.placementStopped : o ? T.placementFailed : !tested.has(c.id) ? T.placementNoTest : T.placementNotReached;
			const sc = o && !o.stopped ? `${o.score.quiz}/${o.score.of}${o.score.task !== null ? ` · ${T.placementTaskShort} ${o.score.task ? 'ok' : 'no'}` : ''}` : '';
			const cls = rec?.id === c.id ? 'next' : ok ? 'ok' : o ? 'bad' : 'todo';
			return `<li class="pl-res ${cls}" style="--i:${Math.min(i, 12)}"><a href="/c/${c.slug}"${rec?.id === c.id ? ' aria-current="step"' : ''}>
			<span class="pin" aria-hidden="true"><span class="n num">${i + 1}</span>${icon('check', 18)}${icon('x', 15)}</span>
			<span class="body"><span class="t">${esc(c.title)}</span><span class="m"><span>${st}</span>${sc ? `<span class="num">${sc}</span>` : ''}</span></span>
			${rec?.id === c.id ? `<span class="tag">${T.startHere} ${ARROW}</span>` : ''}</a></li>`;
		})
		.join('');
	setPhase('result');
	await stage(() => {
		rail();
		$('#pl-dock').hidden = true;
		main.innerHTML = `<header class="pl-head"><h1 class="pl-title" tabindex="-1">${T.placementResult}</h1><p class="lead">${lead}</p></header>
		${rec ? `<p class="pl-go"><a class="btn go big" href="/c/${rec.slug}">${T.placementContinueWith}: ${esc(rec.title)} ${ARROW}</a></p>` : ''}
		<div class="pl-path"><span class="pl-line" aria-hidden="true"><span class="pl-fill"></span></span><ol class="pl-results">${rows}</ol></div>
		<p class="note" id="saved">…</p>
		<div class="pl-actions"><a class="btn" href="${D.retake ?? `/placement`}">${T.placementRetake}</a>${D.signedIn ? '' : `<a class="btn plain" href="/login?next=/me">${T.signIn}</a>`}</div>`;
		drawPath();
		focusTop();
	});
	try {
		await savePlacement(
			D.signedIn,
			outcomes.filter((o) => o.passed).map((o) => ({ courseId: o.courseId, score: o.score }))
		);
		$('#saved').textContent = D.signedIn ? T.placementSaved : T.placementGuestSaved;
	} catch {
		$('#saved').textContent = '';
	}
}

// Measure the pins, size the line from the first pin to the last, and time
// each pin's light to the moment the green fill reaches it.
function drawPath() {
	const box = main.querySelector<HTMLElement>('.pl-path')!;
	const pins = [...box.querySelectorAll<HTMLElement>('.pin')];
	if (pins.length < 2) return box.classList.add('single');
	const top = box.getBoundingClientRect().top;
	const ys = pins.map((p) => {
		const r = p.getBoundingClientRect();
		return r.top + r.height / 2 - top;
	});
	const lis = [...box.querySelectorAll<HTMLElement>('.pl-res')];
	let end = lis.findIndex((li) => li.classList.contains('next'));
	if (end < 0) end = lis.length - 1;
	const span = ys[ys.length - 1] - ys[0];
	const reach = ys[end] - ys[0];
	const dur = Math.min(0.35 * end + 0.2, 2.2);
	box.style.setProperty('--y0', `${ys[0]}px`);
	box.style.setProperty('--len', `${span}px`);
	box.style.setProperty('--reach', `${span ? reach / span : 0}`);
	box.style.setProperty('--dur', `${end ? dur : 0}s`);
	lis.forEach((li, i) => li.style.setProperty('--d', `${0.25 + (reach ? ((ys[i] - ys[0]) / reach) * dur : 0)}s`));
}
window.addEventListener('resize', () => {
	if (phase === 'result') drawPath();
});

addEventListener('keydown', (e) => {
	if (phase !== 'quiz' || $('#pl-run').hidden || e.metaKey || e.ctrlKey || e.altKey) return;
	const el = e.target as HTMLElement;
	if (el.closest('input, textarea, .term') || (e.key === 'Enter' && el.tagName === 'BUTTON')) return;
	const q = block().quizzes[qi];
	const k = e.key.toUpperCase().charCodeAt(0) - 65;
	if (e.key.length === 1 && k >= 0 && k < q.options.length) {
		e.preventDefault();
		choose(k);
	} else if (e.key === 'Enter' && answers[qi] !== null) {
		e.preventDefault();
		nextQuestion();
	}
});
document.getElementById('pl-start')?.addEventListener('click', start);
const preview = document.getElementById('pl-preview');
if (preview) preview.innerHTML = D.blocks.map(stopHTML).join('');
