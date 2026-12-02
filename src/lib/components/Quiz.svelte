<script lang="ts">
	import Markdown from './Markdown.svelte';
	import { t, type Lang } from '$lib/i18n';
	let { q, lang }: { q: { question: string; options: string[]; answer: number; explanation: string }; lang: Lang } = $props();
	const T = $derived(t(lang));
	let chosen = $state<number | null>(null);
</script>

<section class="quiz">
	<span class="tag">{T.quiz}</span>
	<Markdown src={q.question} />
	<div class="opts">
		{#each q.options as o, i (i)}
			<button
				class="opt"
				class:right={chosen !== null && i === q.answer}
				class:wrong={chosen === i && i !== q.answer}
				disabled={chosen !== null}
				onclick={() => (chosen = i)}><span class="k">{String.fromCharCode(65 + i)}</span> <Markdown src={o} /></button
			>
		{/each}
	</div>
	{#if chosen !== null}
		<div class="exp" class:ok={chosen === q.answer}>
			<b>{chosen === q.answer ? T.correct : T.wrong}.</b>
			<Markdown src={q.explanation} />
		</div>
	{/if}
</section>

<style>
	.quiz {
		margin: 1.2rem 0;
		padding: 1rem 1.2rem;
		border: 1px dashed var(--ink-3);
		border-radius: var(--radius);
	}
	.tag {
		font: 700 0.72rem/1 var(--mono);
		text-transform: uppercase;
		letter-spacing: 0.1em;
		color: var(--ink-3);
	}
	.opts {
		display: grid;
		gap: 0.4rem;
		margin-top: 0.5rem;
	}
	.opt {
		background: var(--card);
		color: var(--ink);
		border: 1px solid var(--rule);
		text-align: left;
		font-weight: 400;
		justify-content: flex-start;
		align-items: baseline;
		line-height: 1.45;
	}
	.opt:hover:not(:disabled) {
		background: var(--paper-2);
	}
	.opt:disabled {
		opacity: 1;
	}
	.opt :global(.md p) {
		margin: 0;
	}
	.k {
		font: 700 0.8rem/1 var(--mono);
		color: var(--ink-3);
	}
	.opt.right {
		background: var(--ok-soft);
		border-color: var(--ok);
	}
	.opt.wrong {
		background: var(--bad-soft);
		border-color: var(--bad);
	}
	.exp {
		margin-top: 0.7rem;
		padding: 0.5rem 0.8rem;
		border-radius: 8px;
		background: var(--bad-soft);
	}
	.exp.ok {
		background: var(--ok-soft);
	}
</style>
