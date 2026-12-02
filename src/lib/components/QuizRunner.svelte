<script lang="ts">
	import { tick } from 'svelte';
	import Markdown from './Markdown.svelte';
	import Icon from './Icon.svelte';
	import type { DayState } from '$lib/day.svelte';
	import { t, type Lang } from '$lib/i18n';

	// All of a day's quiz questions, one at a time, then a score summary.
	let { day, lang }: { day: DayState; lang: Lang } = $props();
	const T = $derived(t(lang));
	const qs = $derived(day.quizzes);
	const i = $derived(Math.min(day.quizIndex, qs.length - 1));
	const q = $derived(qs[i]);
	const chosen = $derived(day.answers[i] ?? null);
	const last = $derived(i === qs.length - 1);
	const letter = (k: number) => String.fromCharCode(65 + k);
	let nextBtn = $state<HTMLButtonElement>();
	let heading = $state<HTMLElement>();

	async function choose(k: number) {
		if (chosen !== null) return;
		day.answer(i, k);
		await tick();
		nextBtn?.focus();
	}
	async function next() {
		if (last) day.quizFinished = true;
		else day.quizIndex = i + 1;
		await tick();
		heading?.focus();
	}
	async function retake() {
		day.resetQuiz();
		await tick();
		heading?.focus();
	}
	function onkey(e: KeyboardEvent) {
		if (day.quizFinished || e.metaKey || e.ctrlKey || e.altKey) return;
		const el = e.target as HTMLElement | null;
		if (el && (el.closest('input, textarea, select, [contenteditable], .xterm') || (e.key === 'Enter' && el.tagName === 'BUTTON'))) return;
		const k = e.key.toUpperCase().charCodeAt(0) - 65;
		if (e.key.length === 1 && k >= 0 && k < q.options.length) {
			e.preventDefault();
			void choose(k);
		} else if (e.key === 'Enter' && chosen !== null) {
			e.preventDefault();
			void next();
		}
	}
	const verdict = $derived(day.score === qs.length ? T.quizPerfect : day.score / qs.length >= 0.5 ? T.quizGood : T.quizLow);
</script>

<svelte:window onkeydown={onkey} />

{#if !day.quizFinished}
	<section class="runner" aria-labelledby="qhead">
		<div class="top">
			<h2 class="qno" id="qhead" tabindex="-1" bind:this={heading}>{T.question(i + 1, qs.length)}</h2>
			<ol class="dots" aria-hidden="true">
				{#each qs as _, k (k)}
					{@const a = day.answers[k]}
					<li class:cur={k === i} class:right={a !== null && a === qs[k].answer} class:wrong={a !== null && a !== qs[k].answer}></li>
				{/each}
			</ol>
		</div>
		<div class="question"><Markdown src={q.question} /></div>
		<div class="opts" role="group" aria-labelledby="qhead">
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
				<Markdown src={q.explanation} />
			</div>
			<div class="go">
				<button class="accent" bind:this={nextBtn} onclick={next}>
					{last ? T.seeResults : T.nextQuestion}
					<Icon name="arrow-right" size={16} />
				</button>
			</div>
		{:else}
			<p class="keys muted">{T.quizKeys}</p>
		{/if}
	</section>
{:else}
	<section class="summary" aria-labelledby="score">
		<div class="score">
			<p class="big" id="score" tabindex="-1" bind:this={heading}>
				<span class="num">{day.score}</span><span class="of">/ {qs.length}</span>
			</p>
			<div>
				<p class="verdict">{T.quizScore(day.score, qs.length)}</p>
				<p class="muted">{verdict}</p>
			</div>
		</div>
		<ol class="review">
			{#each qs as rq, k (k)}
				{@const a = day.answers[k]}
				{@const ok = a === rq.answer}
				<li class:ok>
					<span class="res" aria-label={ok ? T.correct : T.wrong}><Icon name={ok ? 'check' : 'x'} size={15} /></span>
					<div class="rq">
						<Markdown src={rq.question} />
						{#if !ok && a !== null}
							<p class="ans bad"><span>{T.yourAnswer}:</span> <Markdown src={rq.options[a]} /></p>
						{/if}
						<p class="ans good"><span>{T.rightAnswer}:</span> <Markdown src={rq.options[rq.answer]} /></p>
						{#if !ok}<div class="why"><Markdown src={rq.explanation} /></div>{/if}
					</div>
				</li>
			{/each}
		</ol>
		<button class="ghost" onclick={retake}><Icon name="retry" size={16} /> {T.retakeQuiz}</button>
	</section>
{/if}

<style>
	.runner,
	.summary {
		margin: 0.5rem 0 1rem;
	}
	.top {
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
	.exp :global(.md p:first-child) {
		margin-top: 0.2rem;
	}
	.go {
		margin-top: 1rem;
		display: flex;
		justify-content: flex-end;
	}
	.keys {
		font-size: 0.8rem;
		margin-top: 0.9rem;
	}
	.score {
		display: flex;
		align-items: center;
		gap: 1.4rem;
		padding: 1.2rem 1.4rem;
		background: var(--card);
		border: 1px solid var(--rule);
		border-radius: var(--radius);
	}
	.big {
		margin: 0;
		font-family: var(--mono);
		line-height: 1;
		white-space: nowrap;
		outline: none;
	}
	.num {
		font-size: 3rem;
		font-weight: 700;
		color: var(--accent);
	}
	.of {
		font-size: 1.3rem;
		color: var(--ink-3);
		margin-left: 0.2rem;
	}
	.verdict {
		font-weight: 700;
		margin: 0;
		font-size: 1.1rem;
	}
	.score .muted {
		margin: 0.2rem 0 0;
	}
	.review {
		list-style: none;
		padding: 0;
		margin: 1.4rem 0 1.2rem;
	}
	.review li {
		display: grid;
		grid-template-columns: 1.6rem 1fr;
		gap: 0.7rem;
		padding: 0.8rem 0;
		border-bottom: 1px solid var(--rule);
	}
	.res {
		width: 1.6rem;
		height: 1.6rem;
		border-radius: 50%;
		display: grid;
		place-items: center;
		background: var(--bad-soft);
		color: var(--bad);
		margin-top: 0.4rem;
	}
	.ok .res {
		background: var(--ok-soft);
		color: var(--ok);
	}
	.rq > :global(.md:first-child) {
		font-weight: 600;
	}
	.ans {
		margin: 0.2rem 0;
		font-size: 0.92rem;
		display: flex;
		gap: 0.4rem;
		flex-wrap: wrap;
		align-items: baseline;
	}
	.ans span {
		font-weight: 600;
		color: var(--ink-3);
	}
	.ans :global(.md p) {
		margin: 0;
	}
	.ans.bad :global(.md) {
		color: var(--bad);
		text-decoration: line-through;
		text-decoration-thickness: 1px;
	}
	.ans.good :global(.md) {
		color: var(--ok);
	}
	.why {
		font-size: 0.92rem;
		color: var(--ink-2);
	}
	@media (max-width: 520px) {
		.score {
			flex-direction: column;
			align-items: flex-start;
			gap: 0.6rem;
		}
	}
</style>
