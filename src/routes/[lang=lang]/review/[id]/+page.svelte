<script lang="ts">
	import { onMount, tick } from 'svelte';
	import Terminal from '$lib/vm/Terminal.svelte';
	import WorkbookView from '$lib/components/WorkbookView.svelte';
	import QuizRunner from '$lib/components/QuizRunner.svelte';
	import Stepper, { type Step } from '$lib/components/Stepper.svelte';
	import Icon from '$lib/components/Icon.svelte';
	import { lab } from '$lib/vm/lab.svelte';
	import { DayState, asciiBar, type StepId } from '$lib/day.svelte';
	import { t } from '$lib/i18n';
	let { data } = $props();
	const T = $derived(t(data.lang));
	onMount(() => void lab.boot());

	// Same Learn → Practice → Quiz structure as a course day, as in-page steps.
	const ds = $derived(new DayState(data.wb, `review-${data.id}`, data.attempts));
	let step = $state<StepId>('learn');
	async function go(s: StepId) {
		step = s;
		await tick();
		window.scrollTo({ top: 0 });
	}
	const steps = $derived.by(() => {
		const out: (Step & { id: StepId })[] = [{ id: 'learn', label: T.stepLearn, icon: 'book', meta: T.minutes(data.wb.estimated_minutes), done: step !== 'learn', onclick: () => go('learn') }];
		if (ds.exerciseTotal)
			out.push({ id: 'practice', label: T.stepPractice, icon: 'flask', meta: `${asciiBar(ds.passedCount, ds.exerciseTotal)} ${ds.passedCount}/${ds.exerciseTotal}`, done: ds.passedCount === ds.exerciseTotal, onclick: () => go('practice') });
		if (ds.quizzes.length)
			out.push({ id: 'quiz', label: T.stepQuiz, icon: 'quiz', meta: T.questionsCount(ds.quizzes.length), done: ds.quizFinished, onclick: () => go('quiz') });
		return out;
	});
	const nextStep = $derived(steps[steps.findIndex((s) => s.id === step) + 1]);
</script>

<svelte:head><title>{data.wb.title} · {T.reviewWorkbook}</title></svelte:head>
<div class="split" class:solo={step === 'quiz'}>
	<article class="book">
		<a class="back" href="/{data.lang}/me"><Icon name="arrow-left" size={15} /> {T.profile}</a>
		<h1>{data.wb.title}</h1>
		<p class="kind">{T.reviewWorkbook}</p>
		{#if step === 'learn'}<p class="summary">{data.wb.summary}</p>{/if}
		<div class="steps-bar"><Stepper {steps} current={step} label={T.daySteps} /></div>
		{#if step === 'quiz'}
			<QuizRunner day={ds} lang={data.lang} />
		{:else}
			<WorkbookView wb={data.wb} part={step} lang={data.lang} keyPrefix="review-{data.id}" signedIn={true} attempts={data.attempts} onpass={(id) => ds.passed.add(id)} />
		{/if}
		{#if nextStep}
			<div class="end">
				<button class="accent" onclick={() => go(nextStep.id as StepId)}>{nextStep.id === 'practice' ? T.toPractice : T.toQuiz} <Icon name="arrow-right" size={16} /></button>
			</div>
		{/if}
	</article>
	<aside class="lab" hidden={step === 'quiz'}><Terminal lang={data.lang} /></aside>
</div>

<style>
	.split {
		display: grid;
		grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
		min-height: calc(100vh - 56px);
	}
	.split.solo {
		grid-template-columns: minmax(0, 1fr);
	}
	.book {
		padding: 1.4rem clamp(1rem, 3vw, 2.6rem) 4rem;
		max-width: 740px;
		width: 100%;
		justify-self: end;
	}
	.solo .book {
		justify-self: center;
	}
	.back {
		display: inline-flex;
		align-items: center;
		gap: 0.35rem;
		font-size: 0.85rem;
		color: var(--ink-2);
		text-decoration: none;
	}
	.book h1 {
		margin-top: 1.2rem;
	}
	.kind {
		font: 700 0.8rem/1 var(--mono);
		color: var(--accent-ink);
		margin: -0.2rem 0 0.8rem;
	}
	.summary {
		color: var(--ink-2);
	}
	.steps-bar {
		position: sticky;
		top: 56px;
		z-index: 5;
		background: var(--paper);
		margin: 0.8rem -0.4rem 1.2rem;
		padding: 0.4rem 0.4rem 0;
	}
	.end {
		display: flex;
		justify-content: flex-end;
		margin-top: 2rem;
		padding-top: 1.2rem;
		border-top: 2px solid var(--ink);
	}
	.lab {
		position: sticky;
		top: 56px;
		height: calc(100vh - 56px);
		padding: 0.8rem;
		background: var(--paper-2);
		border-left: 1px solid var(--rule);
	}
	.lab[hidden] {
		display: none;
	}
	@media (max-width: 960px) {
		.split {
			grid-template-columns: minmax(0, 1fr);
		}
		.book {
			max-width: none;
			justify-self: stretch;
		}
		.lab {
			position: static;
			height: 60vh;
			border-left: 0;
		}
	}
</style>
