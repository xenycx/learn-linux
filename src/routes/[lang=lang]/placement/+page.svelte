<script lang="ts">
	import { onMount, tick } from 'svelte';
	import { invalidate, invalidateAll } from '$app/navigation';
	import Markdown from '$lib/components/Markdown.svelte';
	import Icon from '$lib/components/Icon.svelte';
	import Terminal from '$lib/vm/Terminal.svelte';
	import { lab } from '$lib/vm/lab.svelte';
	import { guest, savePlacement, type PassScore } from '$lib/progress.svelte';
	import { nextCourse } from '$lib/path';
	import { t, pick } from '$lib/i18n';

	// The placement test. It walks the courses in path order. Each course with
	// a test is one block: 3 questions, then 1 task in the real lab. A passed
	// block moves on; the first miss (or "stop here") ends the test.
	let { data } = $props();
	const T = $derived(t(data.lang));
	const signedIn = $derived(!!data.user);

	type Block = (typeof data.blocks)[number];
	type Outcome = { courseId: number; passed: boolean; stopped?: boolean; score: PassScore };
	type TaskState = 'idle' | 'preparing' | 'ready' | 'checking' | 'passed' | 'failed' | 'skipped' | 'setup_failed';

	let phase = $state<'intro' | 'quiz' | 'task' | 'passed' | 'result'>('intro');
	let blocks = $state<Block[]>([]);
	let bi = $state(0);
	let qi = $state(0);
	let answers = $state<(number | null)[]>([]);
	let taskState = $state<TaskState>('idle');
	let taskMsg = $state('');
	let outcomes = $state<Outcome[]>([]);
	let saving = $state(false);
	let saved = $state(false);
	let heading = $state<HTMLElement>();
	let nextBtn = $state<HTMLButtonElement>();

	const block = $derived(blocks[bi]);
	const course = (id: number) => data.courses.find((c) => c.id === id);
	const titleOf = (id: number) => pick(course(id)?.title, data.lang);
	const q = $derived(block?.quizzes[qi]);
	const chosen = $derived(answers[qi] ?? null);
	const score = $derived(answers.filter((a, i) => a !== null && a === block?.quizzes[i]?.answer).length);
	const letter = (k: number) => String.fromCharCode(65 + k);
	const labDown = $derived(lab.state === 'unsupported' || lab.state === 'error');

	onMount(() => {
		blocks = data.blocks;
	});

	async function focusHead() {
		await tick();
		window.scrollTo({ top: 0 });
		heading?.focus({ preventScroll: true });
	}

	function start() {
		blocks = data.blocks;
		bi = 0;
		outcomes = [];
		saved = false;
		void lab.boot();
		beginBlock();
	}

	function beginBlock() {
		qi = 0;
		answers = block.quizzes.map(() => null);
		taskState = 'idle';
		taskMsg = '';
		phase = 'quiz';
		void focusHead();
	}

	async function choose(k: number) {
		if (chosen !== null) return;
		answers[qi] = k;
		await tick();
		nextBtn?.focus();
	}

	function afterQuiz() {
		const of = block.quizzes.length;
		const need = Math.min(of, 2);
		// Too few right: no need for the task.
		if (score < need) return finishBlock(false);
		if (!block.task || labDown) return finishBlock(score >= of);
		phase = 'task';
		void focusHead();
	}

	function nextQuestion() {
		if (qi < block.quizzes.length - 1) {
			qi++;
			void focusHead();
		} else afterQuiz();
	}

	async function prepareTask() {
		if (!block.task) return;
		taskState = 'preparing';
		taskMsg = '';
		const r = await lab.exec(block.task.setup, 'root');
		if (r.exitCode === 0) {
			taskState = 'ready';
			taskMsg = T.prepared;
		} else {
			taskState = 'setup_failed';
			taskMsg = T.placementSetupFailed;
		}
	}

	async function checkTask() {
		if (!block.task) return;
		taskState = 'checking';
		taskMsg = '';
		const r = await lab.exec(block.task.check, 'user');
		if (r.exitCode === 0) {
			taskState = 'passed';
			taskMsg = T.passed;
			finishBlock(true);
		} else {
			taskState = 'failed';
			taskMsg = (r.stdout || r.stderr).trim().split('\n').slice(-3).join('\n') || T.notYet;
		}
	}

	/** Ends the current block. A task-less block (or a broken one) needs every answer right. */
	function finishBlock(taskOk: boolean, stopped = false) {
		const of = block.quizzes.length;
		const ran = !!block.task && !labDown && taskState !== 'setup_failed' && phase === 'task';
		const passed = !stopped && (ran ? score >= Math.min(of, 2) && taskOk : score >= of);
		outcomes = [...outcomes, { courseId: block.courseId, passed, stopped, score: { quiz: score, of, task: ran ? taskOk : null } }];
		if (passed && bi < blocks.length - 1) {
			phase = 'passed';
			void focusHead();
		} else void finish();
	}

	function stopHere() {
		if (phase === 'quiz' || phase === 'task') finishBlock(false, true);
	}

	function nextBlock() {
		bi++;
		beginBlock();
	}

	// Result: the courses passed now replace the last placement result.
	const passedIds = $derived(new Set(outcomes.filter((o) => o.passed).map((o) => o.courseId)));
	let guestDays = $state<Record<number, number>>({});
	const doneByDays = (id: number) => {
		const c = course(id);
		return !!c && c.total > 0 && (c.done ?? guestDays[id] ?? 0) >= c.total;
	};
	const recommended = $derived(nextCourse(data.courses, (id) => passedIds.has(id) || doneByDays(id)));

	async function finish() {
		phase = 'result';
		if (!signedIn) guestDays = guest.completedByCourse();
		void focusHead();
		saving = true;
		try {
			await savePlacement(
				signedIn,
				outcomes.filter((o) => o.passed).map((o) => ({ courseId: o.courseId, score: o.score }))
			);
			saved = true;
			if (signedIn) await invalidateAll();
		} catch (e) {
			console.error('placement save', e);
		} finally {
			saving = false;
		}
	}

	/** New random questions, then the intro again. */
	async function retake() {
		await invalidate('app:placement');
		blocks = data.blocks;
		phase = 'intro';
		void focusHead();
	}

	const outcomeOf = (id: number) => outcomes.find((o) => o.courseId === id);
	const tested = $derived(new Set(data.blocks.map((b) => b.courseId)));
	const rail = $derived(
		blocks.map((b, i) => {
			const o = outcomeOf(b.courseId);
			return { id: b.courseId, state: o ? (o.passed ? 'ok' : 'bad') : i === bi && phase !== 'intro' && phase !== 'result' ? 'cur' : 'todo' };
		})
	);

	function onkey(e: KeyboardEvent) {
		if (phase !== 'quiz' || !q || e.metaKey || e.ctrlKey || e.altKey) return;
		const el = e.target as HTMLElement | null;
		if (el && (el.closest('input, textarea, select, [contenteditable], .xterm') || (e.key === 'Enter' && el.tagName === 'BUTTON'))) return;
		const k = e.key.toUpperCase().charCodeAt(0) - 65;
		if (e.key.length === 1 && k >= 0 && k < q.options.length) {
			e.preventDefault();
			void choose(k);
		} else if (e.key === 'Enter' && chosen !== null) {
			e.preventDefault();
			nextQuestion();
		}
	}
</script>

<svelte:window onkeydown={onkey} />
<svelte:head><title>{T.placementTitle} · {T.siteName}</title></svelte:head>

<div class="container wrap" class:wide={phase === 'task'}>
	<header class="top">
		<p class="cmd mono" aria-hidden="true"><span class="pr">$</span> placement --from start</p>
		{#if phase !== 'intro' && blocks.length}
			<ol class="rail" aria-label={T.placementTitle}>
				{#each rail as r, i (r.id)}
					<li class={r.state} title={titleOf(r.id)}>
						<span class="seg"></span>
						<span class="lbl">{String(i + 1).padStart(2, '0')}</span>
					</li>
				{/each}
			</ol>
		{/if}
	</header>

	{#if phase === 'intro'}
		<section class="intro">
			<h1 tabindex="-1" bind:this={heading}>{T.placementTitle}</h1>
			<p class="lead">{T.placementLead}</p>
			{#if data.blocks.length}
				<ul class="rules">
					<li><span class="b mono">01</span>{T.placementRule1}</li>
					<li><span class="b mono">02</span>{T.placementRule2}</li>
					<li><span class="b mono">03</span>{T.placementRule3}</li>
				</ul>
				<p class="muted small-note">{T.placementNote} {T.placementReplaces}</p>
				<div class="go">
					<button class="accent big" onclick={start}>{T.placementStart} <Icon name="arrow-right" size={17} /></button>
					<span class="mono muted">{T.placementCount(data.blocks.length)}</span>
				</div>
			{:else}
				<div class="empty"><Icon name="terminal" size={20} /><p>{T.placementNone}</p></div>
			{/if}
		</section>
	{:else if phase === 'quiz' && q}
		<section class="block" aria-labelledby="qh">
			<div class="bh">
				<span class="mono kicker">{T.placementBlock(bi + 1, blocks.length)}</span>
				<h1 class="ct">{titleOf(block.courseId)}</h1>
			</div>
			<div class="qtop">
				<h2 class="qno" id="qh" tabindex="-1" bind:this={heading}>{T.question(qi + 1, block.quizzes.length)}</h2>
				<ol class="dots" aria-hidden="true">
					{#each block.quizzes as bq, k (k)}
						{@const a = answers[k]}
						<li class:cur={k === qi} class:right={a !== null && a === bq.answer} class:wrong={a !== null && a !== bq.answer}></li>
					{/each}
				</ol>
			</div>
			<div class="question"><Markdown src={q.question} /></div>
			<div class="opts" role="group" aria-labelledby="qh">
				{#each q.options as o, k (k)}
					<button
						class="opt"
						class:right={chosen !== null && k === q.answer}
						class:wrong={chosen === k && k !== q.answer}
						class:dim={chosen !== null && k !== q.answer && chosen !== k}
						aria-pressed={chosen === k}
						disabled={chosen !== null}
						onclick={() => choose(k)}
					>
						<span class="k">
							{#if chosen !== null && k === q.answer}<Icon name="check" size={14} />{:else if chosen === k}<Icon name="x" size={14} />{:else}{letter(k)}{/if}
						</span>
						<Markdown src={o} />
					</button>
				{/each}
			</div>
			{#if chosen !== null}
				<div class="exp" class:ok={chosen === q.answer} role="status">
					<b>{chosen === q.answer ? T.correct : T.wrong}.</b>
					{#if q.explanation}<Markdown src={q.explanation} />{/if}
				</div>
			{/if}
			<div class="actions">
				<button class="ghost stop" onclick={stopHere}><Icon name="stop" size={14} /> {T.placementStop}</button>
				{#if chosen !== null}
					<button class="accent" bind:this={nextBtn} onclick={nextQuestion}>{T.nextQuestion} <Icon name="arrow-right" size={16} /></button>
				{:else}
					<span class="keys muted">{T.quizKeys}</span>
				{/if}
			</div>
			{#if !block.task}
				<p class="muted labwait mono">{T.placementNoTask}</p>
			{:else if labDown}
				<p class="muted labwait mono">{T.placementNoLab}</p>
			{:else if qi === block.quizzes.length - 1 && lab.state !== 'ready'}
				<p class="muted labwait mono">{T.placementLabWait}</p>
			{/if}
		</section>
	{:else if phase === 'task' && block.task}
		<section class="taskgrid">
			<div class="block">
				<div class="bh">
					<span class="mono kicker">{T.placementBlock(bi + 1, blocks.length)} · {score}/{block.quizzes.length}</span>
					<h1 class="ct">{titleOf(block.courseId)}</h1>
				</div>
				<div class="card task">
					<h2 class="th" tabindex="-1" bind:this={heading}><Icon name="terminal" size={16} /> {T.placementTask}</h2>
					<div class="ttext"><Markdown src={block.task.task} /></div>
					<p class="muted tl">{T.placementTaskLead}</p>
					<div class="row">
						{#if labDown || taskState === 'setup_failed'}
							<button class="accent" onclick={() => finishBlock(false)}>{T.nextStep} <Icon name="arrow-right" size={16} /></button>
						{:else if taskState === 'idle' || taskState === 'preparing'}
							<button class="accent" onclick={prepareTask} disabled={taskState === 'preparing' || labDown}>{taskState === 'preparing' ? T.preparing : T.placementBeginTask}</button>
						{:else}
							<button class="ghost" onclick={prepareTask} disabled={taskState === 'checking'}><Icon name="retry" size={14} /> {T.prepare}</button>
							<button class="accent" onclick={checkTask} disabled={taskState === 'checking'}>{taskState === 'checking' ? T.checking : T.check}</button>
						{/if}
						{#if !labDown && taskState !== 'setup_failed'}
							<button class="ghost skip" onclick={() => finishBlock(false)} disabled={taskState === 'checking' || taskState === 'preparing'}>{T.placementSkipTask}</button>
						{/if}
					</div>
					{#if taskMsg}
						<pre class="msg" class:bad={taskState === 'failed' || taskState === 'setup_failed'} class:good={taskState === 'ready' || taskState === 'passed'} role="status">{taskMsg}</pre>
					{/if}
					{#if labDown}<p class="msg bad">{T.placementNoLab}</p>{/if}
				</div>
				<div class="actions">
					<button class="ghost stop" onclick={stopHere}><Icon name="stop" size={14} /> {T.placementStop}</button>
				</div>
			</div>
			<div class="termbox"><Terminal lang={data.lang} /></div>
		</section>
	{:else if phase === 'passed'}
		<section class="block passed-card">
			<span class="big-ok" aria-hidden="true"><Icon name="check" size={28} /></span>
			<h1 tabindex="-1" bind:this={heading}>{T.placementBlockPassed}</h1>
			<p class="lead"><b>{titleOf(block.courseId)}</b>. {T.placementBlockPassedLead}</p>
			<div class="actions">
				<button class="ghost stop" onclick={() => finish()}>{T.placementSeeResult}</button>
				<button class="accent big" onclick={nextBlock}>{T.nextCourse}: {titleOf(blocks[bi + 1].courseId)} <Icon name="arrow-right" size={17} /></button>
			</div>
		</section>
	{:else if phase === 'result'}
		<section class="result">
			<h1 tabindex="-1" bind:this={heading}>{T.placementResult}</h1>
			<p class="lead">
				{#if passedIds.size === 0}{T.placementNonePassed}
				{:else if outcomes.length === blocks.length && outcomes.every((o) => o.passed)}{T.placementAllPassed}
				{:else}{T.placementSomePassed(passedIds.size)}{/if}
			</p>
			{#if recommended}
				<div class="rec">
					<span class="mono kicker">{T.placementContinueWith}</span>
					<a class="btn accent big" href="/{data.lang}/c/{recommended.slug}">{pick(recommended.title, data.lang)} <Icon name="arrow-right" size={17} /></a>
				</div>
			{/if}
			<ol class="list">
				{#each data.courses as c, i (c.id)}
					{@const o = outcomeOf(c.id)}
					<li class={o ? (o.passed ? 'ok' : 'bad') : 'none'} class:here={recommended?.id === c.id}>
						<span class="n mono">{String(i + 1).padStart(2, '0')}</span>
						<a href="/{data.lang}/c/{c.slug}">{pick(c.title, data.lang)}</a>
						<span class="st mono">
							{#if o?.passed}<Icon name="check" size={13} /> {T.passedByTest}
							{:else if o?.stopped}{T.placementStopped}
							{:else if o}<Icon name="x" size={13} /> {T.placementFailed}
							{:else if !tested.has(c.id)}{T.placementNoTest}
							{:else}{T.placementNotReached}{/if}
						</span>
						{#if o && !o.stopped}
							<span class="sc mono">{o.score.quiz}/{o.score.of}{#if o.score.task !== null}{` · ${T.placementTaskShort} ${o.score.task ? '✓' : '✗'}`}{/if}</span>
						{/if}
					</li>
				{/each}
			</ol>
			<p class="muted small-note" role="status">
				{#if saving}…{:else if saved}{signedIn ? T.placementSaved : T.placementGuestSaved}{/if}
			</p>
			<div class="actions">
				<button class="ghost" onclick={retake}><Icon name="retry" size={14} /> {T.placementRetake}</button>
				{#if !signedIn}<a class="btn ghost" href="/{data.lang}/login?next=/{data.lang}/me">{T.signIn}</a>{/if}
			</div>
		</section>
	{/if}
</div>

<style>
	.wrap {
		max-width: 780px;
		padding-top: 2rem;
		padding-bottom: 2rem;
	}
	.wrap.wide {
		max-width: 1280px;
	}
	.top {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 1rem;
		flex-wrap: wrap;
		padding-bottom: 0.8rem;
		border-bottom: 1px dashed var(--rule-2);
		margin-bottom: 1.6rem;
	}
	.cmd {
		margin: 0;
		font-size: 0.82rem;
		color: var(--ink-3);
	}
	.pr {
		color: var(--accent);
	}
	.mono {
		font-family: var(--mono);
	}
	.rail {
		list-style: none;
		display: flex;
		gap: 0.3rem;
		margin: 0;
		padding: 0;
		flex-wrap: wrap;
	}
	.rail li {
		display: grid;
		gap: 0.25rem;
		justify-items: center;
		font: 600 0.62rem/1 var(--mono);
		color: var(--ink-3);
	}
	.seg {
		width: 2rem;
		height: 0.35rem;
		border-radius: 99px;
		background: var(--rule-2);
	}
	.rail .cur .seg {
		background: var(--accent);
		box-shadow: var(--glow);
	}
	.rail .cur {
		color: var(--accent-ink);
	}
	.rail .ok .seg {
		background: var(--ok);
	}
	.rail .ok {
		color: var(--ok);
	}
	.rail .bad .seg {
		background: var(--bad);
	}
	h1 {
		outline: none;
		letter-spacing: -0.03em;
	}
	.intro h1 {
		font-size: clamp(2rem, 4vw, 2.8rem);
		margin: 0 0 0.8rem;
	}
	.lead {
		color: var(--ink-2);
		font-size: 1.06rem;
		max-width: 62ch;
	}
	.rules {
		list-style: none;
		padding: 0;
		margin: 1.4rem 0 1rem;
		display: grid;
		gap: 0.5rem;
	}
	.rules li {
		display: flex;
		gap: 0.8rem;
		align-items: baseline;
		padding: 0.7rem 0.9rem;
		background: var(--card);
		border: 1px solid var(--rule);
		border-radius: var(--radius);
	}
	.rules .b {
		color: var(--accent);
		font-weight: 700;
		font-size: 0.8rem;
	}
	.small-note {
		font-size: 0.85rem;
	}
	.go {
		display: flex;
		align-items: center;
		gap: 1rem;
		flex-wrap: wrap;
		margin-top: 1.4rem;
	}
	.empty {
		display: flex;
		align-items: center;
		gap: 0.8rem;
		padding: 1.2rem;
		border: 1px dashed var(--rule-2);
		border-radius: var(--radius);
		color: var(--ink-3);
	}
	.empty p {
		margin: 0;
	}
	.bh {
		margin-bottom: 1.2rem;
	}
	.kicker {
		font-size: 0.72rem;
		letter-spacing: 0.08em;
		text-transform: uppercase;
		color: var(--accent);
	}
	.ct {
		font-size: clamp(1.5rem, 3vw, 2rem);
		margin: 0.3rem 0 0;
	}
	.qtop {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 1rem;
	}
	.qno {
		font: 700 0.8rem/1 var(--mono);
		letter-spacing: 0.06em;
		text-transform: uppercase;
		color: var(--ink-3);
		margin: 0;
		outline: none;
	}
	.dots {
		list-style: none;
		display: flex;
		gap: 0.3rem;
		margin: 0;
		padding: 0;
	}
	.dots li {
		width: 1.6rem;
		height: 0.3rem;
		border-radius: 99px;
		background: var(--rule);
	}
	.dots li.cur {
		background: var(--ink);
	}
	.dots li.right {
		background: var(--ok);
	}
	.dots li.wrong {
		background: var(--bad);
	}
	.question {
		font-size: 1.15rem;
		font-weight: 600;
		line-height: 1.45;
		margin: 0.9rem 0 1rem;
	}
	.opts {
		display: grid;
		gap: 0.5rem;
	}
	.opt {
		background: var(--card);
		color: var(--ink);
		border: 1px solid var(--rule);
		text-align: left;
		font-weight: 400;
		font-size: 0.98rem;
		justify-content: flex-start;
		align-items: center;
		gap: 0.75rem;
		line-height: 1.45;
		padding: 0.7rem 0.9rem;
		min-height: 3rem;
		transition: border-color 0.15s, background 0.15s, opacity 0.15s;
	}
	.opt:hover:not(:disabled) {
		background: var(--card);
		border-color: var(--ink-3);
	}
	.opt:disabled {
		opacity: 1;
	}
	.opt.dim {
		opacity: 0.55;
	}
	.opt :global(.md p) {
		margin: 0;
	}
	.k {
		width: 1.6rem;
		height: 1.6rem;
		flex: none;
		display: grid;
		place-items: center;
		border-radius: 6px;
		border: 1px solid var(--rule);
		font: 700 0.78rem/1 var(--mono);
		color: var(--ink-2);
		background: var(--paper);
	}
	.opt.right {
		background: var(--ok-soft);
		border-color: var(--ok);
	}
	.opt.right .k {
		background: var(--ok);
		border-color: var(--ok);
		color: var(--on-accent);
	}
	.opt.wrong {
		background: var(--bad-soft);
		border-color: var(--bad);
	}
	.opt.wrong .k {
		background: var(--bad);
		border-color: var(--bad);
		color: var(--on-accent);
	}
	.exp {
		margin-top: 0.9rem;
		padding: 0.6rem 0.9rem;
		border-radius: 8px;
		background: var(--bad-soft);
	}
	.exp.ok {
		background: var(--ok-soft);
	}
	.actions {
		display: flex;
		justify-content: space-between;
		align-items: center;
		gap: 0.6rem;
		flex-wrap: wrap;
		margin-top: 1.3rem;
	}
	.stop {
		color: var(--ink-3);
	}
	.stop:hover {
		color: var(--bad);
	}
	.keys {
		font-size: 0.8rem;
	}
	.labwait {
		font-size: 0.76rem;
		margin-top: 1rem;
	}
	.taskgrid {
		display: grid;
		grid-template-columns: minmax(0, 1fr) minmax(0, 1.1fr);
		gap: 1.6rem;
		align-items: start;
	}
	.card {
		border: 1px solid var(--rule);
		background: var(--card);
		border-radius: var(--radius);
		padding: 1rem 1.2rem 1.1rem;
	}
	.th {
		display: flex;
		align-items: center;
		gap: 0.5rem;
		margin: 0;
		font: 700 0.95rem/1.2 var(--display);
		color: var(--accent-ink);
		outline: none;
	}
	.ttext {
		margin-top: 0.5rem;
	}
	.tl {
		font-size: 0.85rem;
	}
	.row {
		display: flex;
		gap: 0.5rem;
		flex-wrap: wrap;
		margin-top: 0.7rem;
	}
	.skip {
		margin-left: auto;
	}
	.msg {
		white-space: pre-wrap;
		font-size: 0.82rem;
		margin: 0.7rem 0 0;
		padding: 0.5rem 0.7rem;
		border-radius: 6px;
	}
	.msg.good {
		background: var(--ok-soft);
		color: var(--ok);
	}
	.msg.bad {
		background: var(--bad-soft);
		color: var(--bad);
	}
	.termbox {
		position: sticky;
		top: 72px;
		height: min(560px, calc(100vh - 100px));
	}
	.passed-card {
		text-align: left;
	}
	.big-ok {
		display: inline-grid;
		place-items: center;
		width: 3.2rem;
		height: 3.2rem;
		border-radius: var(--radius);
		background: var(--ok-soft);
		color: var(--ok);
		border: 1px solid color-mix(in srgb, var(--ok) 45%, var(--rule));
		margin-bottom: 0.8rem;
	}
	.passed-card h1 {
		margin: 0 0 0.4rem;
	}
	.result h1 {
		margin: 0 0 0.5rem;
	}
	.rec {
		display: grid;
		gap: 0.5rem;
		justify-items: start;
		margin: 1.4rem 0 1.6rem;
		padding: 1rem 1.2rem;
		border: 1px solid var(--accent);
		border-radius: var(--radius);
		box-shadow: var(--glow);
		background: linear-gradient(180deg, color-mix(in srgb, var(--accent-soft) 50%, var(--card)), var(--card));
	}
	.list {
		list-style: none;
		padding: 0;
		margin: 0;
		border: 1px solid var(--rule);
		border-radius: var(--radius);
		background: var(--card);
	}
	.list li {
		display: grid;
		grid-template-columns: 2rem minmax(0, 1fr) auto auto;
		gap: 0.8rem;
		align-items: center;
		padding: 0.7rem 1rem;
	}
	.list li + li {
		border-top: 1px solid var(--rule);
	}
	.list .n {
		color: var(--ink-3);
		font-size: 0.8rem;
	}
	.list a {
		color: var(--ink);
		text-decoration: none;
		font-weight: 600;
	}
	.list a:hover {
		color: var(--accent-ink);
	}
	.list .st {
		display: inline-flex;
		align-items: center;
		gap: 0.3rem;
		font-size: 0.76rem;
		color: var(--ink-3);
	}
	.list .ok .st,
	.list .ok .n {
		color: var(--ok);
	}
	.list .bad .st {
		color: var(--bad);
	}
	.list li.here {
		background: color-mix(in srgb, var(--accent-soft) 40%, transparent);
	}
	.list li.here .n {
		color: var(--accent);
	}
	.sc {
		font-size: 0.74rem;
		color: var(--ink-3);
	}
	@media (max-width: 960px) {
		.taskgrid {
			grid-template-columns: minmax(0, 1fr);
		}
		.termbox {
			position: static;
			height: 55vh;
			min-height: 320px;
		}
	}
	@media (max-width: 560px) {
		.list li {
			grid-template-columns: 1.6rem minmax(0, 1fr);
			gap: 0.2rem 0.6rem;
		}
		.list .st,
		.list .sc {
			grid-column: 2;
		}
		.rail .lbl {
			display: none;
		}
		.seg {
			width: 1.3rem;
		}
	}
</style>
