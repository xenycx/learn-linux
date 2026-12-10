// The placement test. It walks the courses in path order. Each course with
// a test is one block: 3 questions, then 1 task in the real lab. A passed
// block moves on; the first miss (or "stop here") ends the test.
// Same rules as the old placement page.
import { lab } from './lab';
import { mountTerminal } from './terminal';
import { guest, savePlacement } from './progress';

type Quiz = { question: string; options: string[]; answer: number; explanation: string };
type Block = { courseId: number; quizzes: Quiz[]; task: { task: string; setup: string; check: string } | null };
type Course = { id: number; slug: string; title: string; prereqs: number[]; total: number; done: number; passed: boolean };
type Score = { quiz: number; of: number; task: boolean | null };
type Outcome = { courseId: number; passed: boolean; stopped?: boolean; score: Score };

const D: { lang: string; signedIn: boolean; retake?: string; blocks: Block[]; courses: Course[]; t: Record<string, string>; user: { username: string; displayName: string; greeting: string[] }; oracle?: boolean; oracleText?: string[] } = JSON.parse(
	document.getElementById('pl-data')!.textContent!
);
const T = D.t;
const f = (s: string, a: unknown, b?: unknown) => s.replace('{a}', String(a)).replace('{b}', String(b ?? ''));
const $ = <E extends HTMLElement = HTMLElement>(s: string) => document.querySelector<E>(s)!;
const esc = (s: string) => s.replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c]!);
const icon = (p: string) => `<svg class="icon" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="${p}"/></svg>`;
const ARROW = icon('M5 12h14M13 6l6 6-6 6');
const main = $('#pl-main');
const title = (id: number) => D.courses.find((c) => c.id === id)?.title ?? '';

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

function rail() {
	$('#pl-rail').innerHTML = D.blocks
		.map((b, i) => {
			const o = outcomes.find((x) => x.courseId === b.courseId);
			const st = o ? (o.passed ? 'ok' : 'bad') : i === bi && phase !== 'result' ? 'cur' : 'todo';
			return `<li class="${st}" title="${esc(title(b.courseId))}"><span></span></li>`;
		})
		.join('');
}
function head(extra = '') {
	return `<p class="note num">${f(T.placementBlock, bi + 1, D.blocks.length)}${extra}</p><h1 class="pl-title">${esc(title(block().courseId))}</h1>`;
}
function focusTop() {
	scrollTo({ top: 0 });
	main.querySelector<HTMLElement>('[tabindex="-1"]')?.focus({ preventScroll: true });
}

function start() {
	$('#pl-intro').hidden = true;
	$('#pl-run').hidden = false;
	void lab.boot();
	outcomes = [];
	bi = 0;
	beginBlock();
}
function beginBlock() {
	qi = 0;
	answers = block().quizzes.map(() => null);
	taskRan = false;
	setupFailed = false;
	phase = 'quiz';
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
	<div class="quiz-q">
		<div class="qn num" tabindex="-1">${f(T.question, qi + 1, b.quizzes.length)}</div>
		<div class="question prose">${q.question}</div>
		<ul class="options">${opts}</ul>
		${chosen !== null ? `<div class="quiz-why prose"><p><strong>${chosen === q.answer ? T.correct : T.wrong}.</strong></p>${q.explanation}</div>` : ''}
		<div class="quiz-foot"><button class="btn plain" id="stop">${T.placementStop}</button>
		${chosen !== null ? `<button class="btn go" id="next">${T.nextQuestion} ${ARROW}</button>` : `<span>${T.quizKeys}</span>`}</div>
	</div>
	${note ? `<p class="note">${note}</p>` : ''}`;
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
	if (qi < block().quizzes.length - 1) {
		qi++;
		renderQuiz();
		focusTop();
	} else afterQuiz();
}
function afterQuiz() {
	const of = block().quizzes.length;
	if (score() < Math.min(of, 2)) return finishBlock(false);
	if (!block().task || labDown()) return finishBlock(score() >= of);
	phase = 'task';
	renderTask('', '');
	focusTop();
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
	<section class="ex">
		<div class="ex-head"><span class="ex-n">${icon('M4 5h16v14H4zM7.5 9.5l3 2.5-3 2.5M12.5 15h4')}</span><h3 tabindex="-1">${T.placementTask}</h3></div>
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
	renderTask(T.preparing, 'info', 'busy');
	const r = await lab.exec(block().task!.setup, 'root');
	if (r.exitCode === 0) {
		taskRan = true;
		renderTask(T.prepared, 'ok', 'ready');
	} else {
		setupFailed = true;
		renderTask(T.placementSetupFailed, 'no');
	}
}
async function checkTask() {
	renderTask(T.checking, 'info', 'busy');
	const r = await lab.exec(block().task!.check, 'user');
	if (r.exitCode === 0) finishBlock(true);
	else renderTask((r.stdout || r.stderr).trim().split('\n').slice(-3).join('\n') || T.notYet, 'no', 'ready');
}

function finishBlock(taskOk: boolean, stopped = false) {
	const b = block();
	const of = b.quizzes.length;
	const ran = !!b.task && !labDown() && !setupFailed && phase === 'task' && taskRan;
	const passed = !stopped && (ran ? score() >= Math.min(of, 2) && taskOk : score() >= of);
	outcomes.push({ courseId: b.courseId, passed, stopped, score: { quiz: score(), of, task: ran ? taskOk : null } });
	if (passed && bi < D.blocks.length - 1) {
		phase = 'passed';
		rail();
		$('#pl-dock').hidden = true;
		main.innerHTML = `<div class="finish done"><h2 tabindex="-1">${T.placementBlockPassed}</h2><p class="lead"><b>${esc(title(b.courseId))}</b>. ${T.placementBlockPassedLead}</p>
		<div class="row"><button class="btn go big" id="nextb">${T.nextCourse}: ${esc(title(D.blocks[bi + 1].courseId))} ${ARROW}</button><button class="btn plain" id="see">${T.placementSeeResult}</button></div></div>`;
		$('#nextb').onclick = () => {
			bi++;
			beginBlock();
			focusTop();
		};
		$('#see').onclick = () => void finish();
		focusTop();
	} else void finish();
}
function stopHere() {
	if (phase === 'quiz' || phase === 'task') finishBlock(false, true);
}

function nextCourse(done: (id: number) => boolean) {
	const known = new Set(D.courses.map((c) => c.id));
	return D.courses.find((c) => !done(c.id) && c.prereqs.every((p) => !known.has(p) || done(p))) ?? D.courses.find((c) => !done(c.id));
}

async function finish() {
	phase = 'result';
	rail();
	$('#pl-dock').hidden = true;
	const passedIds = new Set(outcomes.filter((o) => o.passed).map((o) => o.courseId));
	const guestDays = D.signedIn ? {} : guest.completedByCourse();
	const doneByDays = (id: number) => {
		const c = D.courses.find((x) => x.id === id);
		return !!c && c.total > 0 && (D.signedIn ? c.done : guestDays[id] ?? 0) >= c.total;
	};
	const rec = nextCourse((id) => passedIds.has(id) || doneByDays(id));
	const tested = new Set(D.blocks.map((b) => b.courseId));
	const lead =
		passedIds.size === 0 ? T.placementNonePassed : outcomes.length === D.blocks.length && outcomes.every((o) => o.passed) ? T.placementAllPassed : f(T.placementSomePassed, passedIds.size);
	const rows = D.courses
		.map((c, i) => {
			const o = outcomes.find((x) => x.courseId === c.id);
			const st = o?.passed ? T.passedByTest : o?.stopped ? T.placementStopped : o ? T.placementFailed : !tested.has(c.id) ? T.placementNoTest : T.placementNotReached;
			const sc = o && !o.stopped ? `${o.score.quiz}/${o.score.of}${o.score.task !== null ? ` · ${T.placementTaskShort} ${o.score.task ? 'ok' : 'no'}` : ''}` : '';
			return `<li class="${o ? (o.passed ? 'done' : '') : ''}"><a href="/c/${c.slug}"><span class="dn num">${i + 1}</span><div><div class="t">${esc(c.title)}</div><div class="m"><span>${st}</span><span class="num">${sc}</span></div></div><span class="st">${rec?.id === c.id ? ARROW : ''}</span></a></li>`;
		})
		.join('');
	main.innerHTML = `<h1 class="pl-title" tabindex="-1">${T.placementResult}</h1><p class="lead">${lead}</p>
	${rec ? `<p><a class="btn go big" href="/c/${rec.slug}">${T.placementContinueWith}: ${esc(rec.title)} ${ARROW}</a></p>` : ''}
	<ol class="days">${rows}</ol>
	<p class="note" id="saved">…</p>
	<div class="row"><a class="btn" href="${D.retake ?? `/placement`}">${T.placementRetake}</a>${D.signedIn ? '' : `<a class="btn plain" href="/login?next=/me">${T.signIn}</a>`}</div>`;
	focusTop();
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
