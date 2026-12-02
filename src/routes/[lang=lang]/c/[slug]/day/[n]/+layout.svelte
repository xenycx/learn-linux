<script lang="ts">
	import { onMount, untrack } from 'svelte';
	import { page } from '$app/state';
	import Terminal from '$lib/vm/Terminal.svelte';
	import Icon from '$lib/components/Icon.svelte';
	import Stepper, { type Step } from '$lib/components/Stepper.svelte';
	import { lab } from '$lib/vm/lab.svelte';
	import { guest, saveDay } from '$lib/progress.svelte';
	import { unlockState } from '$lib/unlock';
	import { DayState, LabDrawer, asciiBar, setDay, setDrawer, type StepId } from '$lib/day.svelte';
	import { t, pick } from '$lib/i18n';

	// The day shell: header, step tabs (Learn → Practice → Quiz), the step
	// itself, a "what's next" footer and the terminal. It stays mounted while
	// the learner moves between steps, so the terminal view stays too.
	let { data, children } = $props();
	const T = $derived(t(data.lang));
	const signedIn = $derived(!!data.user);
	let mounted = $state(false);
	let completed = $state(false);
	let busy = $state(false);

	const ds = $derived(new DayState(data.wb, String(data.day.id), data.attempts));
	setDay(() => ds);
	const drawer = new LabDrawer();
	setDrawer(drawer);

	const base = $derived(`/${data.lang}/c/${data.course.slug}/day/${data.day.day}`);
	const courseHref = $derived(`/${data.lang}/c/${data.course.slug}`);
	const step = $derived<StepId>(page.route.id?.endsWith('/practice') ? 'practice' : page.route.id?.endsWith('/quiz') ? 'quiz' : 'learn');

	const steps = $derived.by(() => {
		const out: (Step & { id: StepId })[] = [
			{ id: 'learn', label: T.stepLearn, icon: 'book', meta: T.minutes(data.wb.estimated_minutes), href: base, done: completed || step !== 'learn' }
		];
		if (ds.exerciseTotal)
			out.push({
				id: 'practice',
				label: T.stepPractice,
				icon: 'flask',
				meta: `${asciiBar(ds.passedCount, ds.exerciseTotal)} ${ds.passedCount}/${ds.exerciseTotal}`,
				href: `${base}/practice`,
				done: ds.passedCount === ds.exerciseTotal
			});
		if (ds.quizzes.length)
			out.push({
				id: 'quiz',
				label: T.stepQuiz,
				icon: 'quiz',
				meta: ds.quizFinished ? `${asciiBar(ds.score, ds.quizzes.length)} ${ds.score}/${ds.quizzes.length}` : T.questionsCount(ds.quizzes.length),
				href: `${base}/quiz`,
				done: ds.quizFinished
			});
		return out;
	});
	const stepIdx = $derived(Math.max(0, steps.findIndex((s) => s.id === step)));
	const nextStep = $derived(steps[stepIdx + 1]);
	const prevStep = $derived(steps[stepIdx - 1]);

	const completedAt = (id: number) => data.days.find((d) => d.id === id)?.completedAt ?? (!signedIn && mounted ? (guest.day(id)?.status === 'completed' ? guest.day(id)!.at : null) : null);
	const passed = $derived(data.passed ?? (mounted && guest.passed(data.course.id)));
	const unlock = $derived(data.isAdmin ? 'open' : unlockState(passed ? 'all' : data.course.release, data.days, data.index, completedAt));
	const locked = $derived(mounted && unlock !== 'open');
	const prevDay = $derived(data.days[data.index - 1]);
	const nextDay = $derived(data.days[data.index + 1]);
	const nextDayReady = $derived(nextDay?.status === 'published');

	onMount(() => {
		mounted = true;
		void lab.boot();
	});
	$effect(() => {
		completed = !!completedAt(data.day.id);
	});
	// Guest bookkeeping once per day visit (untracked: it writes guest state).
	$effect(() => {
		const d = ds;
		const dayId = data.day.id;
		const courseId = data.course.id;
		if (!mounted || signedIn) return;
		untrack(() => {
			d.seedGuest();
			guest.setDay(dayId, courseId, 'started');
		});
	});
	// On phones the terminal is a drawer: open it where it is needed.
	$effect(() => {
		drawer.open = step === 'practice';
	});

	async function finish() {
		busy = true;
		try {
			await saveDay(signedIn, data.day.id, data.course.id, 'completed');
			completed = true;
		} finally {
			busy = false;
		}
	}

	const outro = $derived(
		step === 'learn' ? (nextStep?.id === 'practice' ? T.learnOutro : T.learnOutroQuiz) : step === 'practice' ? (ds.passedCount === ds.exerciseTotal ? T.practiceAllDone : T.practiceLeft(ds.exerciseTotal - ds.passedCount)) : ''
	);
	const showLab = $derived(!locked && step !== 'quiz');
</script>

<svelte:head><title>{T.day} {data.day.day}: {data.wb.title} · {pick(data.course.title, data.lang)}</title></svelte:head>

<div class="split" class:solo={!showLab}>
	<article class="book">
		<div class="crumbs">
			<a class="back" href={courseHref}><Icon name="arrow-left" size={15} /> {pick(data.course.title, data.lang)}</a>
			<span class="mono">{T.dayOf(data.day.day, data.days.length)}</span>
		</div>

		{#if locked}
			<section class="locked">
				<span class="lock-ic"><Icon name="lock" size={22} /></span>
				<h1>{T.lockedTitle}</h1>
				<p class="lead">{unlock === 'tomorrow' ? T.unlocksTomorrow : unlock === 'not_ready' ? T.comingSoon : T.unlocksAfter}.</p>
				<div class="btns">
					{#if unlock === 'after_previous' && prevDay}
						<a class="btn accent" href="/{data.lang}/c/{data.course.slug}/day/{prevDay.day}">{T.day} {prevDay.day} <Icon name="arrow-right" size={16} /></a>
					{/if}
					<a class="btn ghost" href={courseHref}>{T.backToCourse}</a>
				</div>
			</section>
		{:else}
			<header class="head">
				<h1><span class="dn">{String(data.day.day).padStart(2, '0')}</span> {data.wb.title}</h1>
				{#if step === 'learn'}
					<p class="summary">{data.wb.summary}</p>
					{#if data.day.lab === 'concept'}<p class="note">{T.conceptDay}</p>{/if}
					{#if !data.translated}<p class="note">{T.notTranslated}</p>{/if}
				{/if}
			</header>

			<div class="steps-bar">
				<Stepper {steps} current={step} label={T.daySteps} />
			</div>

			{#key data.day.id}
				<div class="step-body">{@render children()}</div>
			{/key}

			<footer class="end">
				{#if nextStep}
					<p class="outro">{outro}{#if step === 'practice' && nextStep.id === 'quiz'} {T.practiceOutroQuiz}{/if}</p>
					<div class="btns">
						{#if prevStep}<a class="btn ghost" href={prevStep.href}><Icon name="arrow-left" size={16} /> {prevStep.label}</a>{/if}
						<a class="btn accent big" href={nextStep.href}>
							{nextStep.id === 'practice' ? T.toPractice : T.toQuiz}
							<Icon name="arrow-right" size={17} />
						</a>
					</div>
				{:else}
					{#if outro}<p class="outro">{outro}</p>{/if}
					<div class="finish" class:done={completed}>
						{#if completed}
							<div class="finish-txt">
								<span class="pill ok"><Icon name="check" size={13} /> {T.completed}</span>
								<p>{nextDay ? T.dayDoneLead : T.courseDoneLead}</p>
							</div>
							<div class="btns">
								{#if nextDay && nextDayReady}
									<a class="btn accent big" href="/{data.lang}/c/{data.course.slug}/day/{nextDay.day}">{T.nextDay} <Icon name="arrow-right" size={17} /></a>
								{:else}
									<a class="btn accent big" href={courseHref}>{T.openCourse} <Icon name="arrow-right" size={17} /></a>
								{/if}
							</div>
						{:else}
							<div class="finish-txt">
								<p>{ds.exerciseTotal && ds.passedCount < ds.exerciseTotal ? T.finishLeadPartial(ds.passedCount, ds.exerciseTotal) : T.finishLead}</p>
							</div>
							<div class="btns">
								<button class="accent big" onclick={finish} disabled={busy}><Icon name="check" size={17} /> {T.markComplete}</button>
							</div>
						{/if}
					</div>
					<div class="btns daynav">
						{#if prevStep}<a class="btn ghost" href={prevStep.href}><Icon name="arrow-left" size={16} /> {prevStep.label}</a>{/if}
						{#if prevDay}<a class="text-link" href="/{data.lang}/c/{data.course.slug}/day/{prevDay.day}"><Icon name="arrow-left" size={14} /> {T.prevDay}</a>{/if}
						{#if nextDay && nextDayReady && !completed}<a class="text-link" href="/{data.lang}/c/{data.course.slug}/day/{nextDay.day}">{T.nextDay} <Icon name="arrow-right" size={14} /></a>{/if}
					</div>
				{/if}
			</footer>
		{/if}
	</article>

	<aside class="lab" class:collapsed={!drawer.open} hidden={!showLab} aria-label={T.terminal}>
		<button class="toggle" onclick={() => (drawer.open = !drawer.open)} aria-expanded={drawer.open}>
			<Icon name="terminal" size={16} />
			<span>{drawer.open ? T.hideTerminal : T.openTerminal}</span>
			<span class="st" data-state={lab.state}>{lab.state === 'ready' ? T.labReady : lab.state === 'error' ? T.labError : lab.state === 'unsupported' ? '' : T.labBooting}</span>
			<Icon name={drawer.open ? 'chevron-down' : 'chevron-up'} size={16} />
		</button>
		<div class="term-slot"><Terminal lang={data.lang} /></div>
	</aside>
</div>

<style>
	.split {
		display: grid;
		grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
		overflow-x: clip;
		min-height: calc(100vh - 56px);
	}
	.split.solo {
		grid-template-columns: minmax(0, 1fr);
	}
	.book {
		padding: 1.4rem clamp(1rem, 3vw, 2.6rem) 4rem;
		max-width: 740px;
		justify-self: end;
		width: 100%;
	}
	.solo .book {
		justify-self: center;
		max-width: 720px;
	}
	.crumbs {
		display: flex;
		justify-content: space-between;
		align-items: center;
		gap: 1rem;
		font-size: 0.85rem;
		color: var(--ink-3);
	}
	.back {
		display: inline-flex;
		align-items: center;
		gap: 0.35rem;
		color: var(--ink-2);
		text-decoration: none;
		min-width: 0;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.back:hover {
		color: var(--ink);
	}
	.mono {
		font-family: var(--mono);
		font-size: 0.78rem;
		white-space: nowrap;
	}
	.head {
		margin: 1.3rem 0 1rem;
	}
	.head h1 {
		text-wrap: balance;
		margin-bottom: 0.35rem;
	}
	.dn {
		color: var(--accent);
		font-weight: 800;
		margin-right: 0.15em;
		text-shadow: 0 0 20px color-mix(in srgb, var(--accent) 45%, transparent);
	}
	.summary {
		font-size: 1.06rem;
		color: var(--ink-2);
		margin: 0 0 0.5rem;
		max-width: 68ch;
	}
	.note {
		background: var(--accent-soft);
		padding: 0.6rem 0.9rem;
		border-radius: 8px;
		font-size: 0.92rem;
	}
	.steps-bar {
		position: sticky;
		top: 56px;
		z-index: 5;
		background: var(--paper);
		margin: 0 -0.4rem 1.2rem;
		padding: 0.4rem 0.4rem 0;
	}
	.step-body :global(.md) {
		font-size: 1rem;
	}
	.step-body {
		max-width: 70ch;
	}
	.solo .step-body {
		max-width: none;
	}
	.end {
		margin-top: 2.5rem;
		padding-top: 1.4rem;
		border-top: 2px solid var(--ink);
		display: grid;
		gap: 1rem;
	}
	.outro {
		margin: 0;
		color: var(--ink-2);
		max-width: 60ch;
	}
	.btns {
		display: flex;
		gap: 0.6rem;
		flex-wrap: wrap;
		align-items: center;
	}
	.end > .btns:not(.daynav) {
		justify-content: space-between;
	}
	.end > .btns:not(.daynav) > :only-child {
		margin-left: auto;
	}
	.finish {
		display: flex;
		align-items: center;
		justify-content: space-between;
		flex-wrap: wrap;
		gap: 1rem;
		padding: 1.1rem 1.2rem;
		background: var(--card);
		border: 1px solid var(--rule);
		border-radius: var(--radius);
	}
	.finish.done {
		background: color-mix(in srgb, var(--ok-soft) 55%, var(--card));
		border-color: color-mix(in srgb, var(--ok) 35%, var(--rule));
	}
	.finish-txt {
		display: grid;
		gap: 0.4rem;
		justify-items: start;
		flex: 1 1 16rem;
	}
	.finish-txt p {
		margin: 0;
	}
	.pill :global(.icon) {
		vertical-align: -0.15em;
	}
	.daynav {
		font-size: 0.88rem;
		gap: 1.2rem;
	}
	.text-link {
		display: inline-flex;
		align-items: center;
		gap: 0.3rem;
		color: var(--ink-2);
		text-decoration: none;
	}
	.text-link:hover {
		color: var(--ink);
	}
	.locked {
		padding: 3rem 0 2rem;
		max-width: 52ch;
	}
	.lock-ic {
		display: inline-grid;
		place-items: center;
		width: 3rem;
		height: 3rem;
		border-radius: 50%;
		background: var(--paper-2);
		color: var(--ink-2);
		margin-bottom: 1rem;
	}
	.locked .lead {
		color: var(--ink-2);
		font-size: 1.05rem;
	}
	.lab {
		position: sticky;
		top: 56px;
		height: calc(100vh - 56px);
		padding: 0.8rem;
		background: var(--paper-2);
		border-left: 1px solid var(--rule);
		display: flex;
		flex-direction: column;
	}
	.lab[hidden] {
		display: none;
	}
	.term-slot {
		flex: 1;
		min-height: 0;
	}
	.toggle {
		display: none;
	}
	@media (max-width: 600px) {
		.head h1 {
			font-size: 1.45rem;
		}
		.summary {
			font-size: 1rem;
		}
	}
	@media (max-width: 960px) {
		.split,
		.split.solo {
			grid-template-columns: minmax(0, 1fr);
		}
		.book,
		.solo .book {
			justify-self: stretch;
			max-width: none;
			padding-bottom: calc(52vh + 2rem);
		}
		.split:has(.lab.collapsed) .book,
		.solo .book {
			padding-bottom: 5rem;
		}
		.step-body {
			max-width: none;
		}
		.lab {
			position: fixed;
			left: 0;
			right: 0;
			bottom: 0;
			top: auto;
			height: 52vh;
			z-index: 30;
			padding: 0 0.5rem 0.5rem;
			border-left: 0;
			border-top: 1px solid var(--rule);
			border-radius: 14px 14px 0 0;
			box-shadow: 0 -12px 32px -12px #000;
			transition: height 0.22s cubic-bezier(0.2, 0.8, 0.2, 1);
		}
		.lab.collapsed {
			height: 3rem;
		}
		.lab.collapsed .term-slot {
			display: none;
		}
		.toggle {
			display: flex;
			align-items: center;
			gap: 0.5rem;
			width: 100%;
			min-height: 3rem;
			background: none;
			color: var(--ink);
			border: 0;
			border-radius: 0;
			padding: 0 0.6rem;
			font: 600 0.88rem/1 var(--sans);
		}
		.toggle:hover:not(:disabled) {
			background: none;
		}
		.toggle > span:first-of-type {
			flex: 1;
			text-align: left;
		}
		.st {
			font: 600 0.72rem/1 var(--mono);
			color: var(--ink-3);
		}
		.st[data-state='ready'] {
			color: var(--ok);
		}
		.st[data-state='error'] {
			color: var(--bad);
		}
	}
	@media (prefers-reduced-motion: reduce) {
		.lab {
			transition: none;
		}
	}
</style>
