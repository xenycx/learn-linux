<script lang="ts">
	import Markdown from './Markdown.svelte';
	import Exercise from './Exercise.svelte';
	import Quiz from './Quiz.svelte';
	import { lab } from '$lib/vm/lab.svelte';
	import { t, type Lang } from '$lib/i18n';
	import { exercisesOf, type Workbook } from '$lib/workbook';

	let {
		wb,
		lang,
		keyPrefix,
		signedIn,
		attempts = {},
		passedCount = $bindable(0)
	}: {
		wb: Workbook;
		lang: Lang;
		keyPrefix: string;
		signedIn: boolean;
		attempts?: Record<string, { passed: boolean; hints: number }>;
		passedCount?: number;
	} = $props();
	const T = $derived(t(lang));
	const passed = new Set<string>();
	const onpass = (id: string) => () => {
		passed.add(id);
		passedCount = passed.size;
	};
	const total = $derived(exercisesOf(wb).length);
</script>

<p class="count mono">{T.exercisesDone(passedCount, total)}</p>

{#each wb.sections as s, i (i)}
	{#if s.type === 'explain'}
		<Markdown src={s.markdown} />
	{:else if s.type === 'example'}
		<figure class="example">
			<figcaption><span>{T.example}</span>
				<button class="ghost small" onclick={() => lab.type(s.command)} disabled={lab.state !== 'ready'}>▶ {T.runInTerminal}</button>
			</figcaption>
			<pre class="cmd"><span class="ps">$</span> {s.command}</pre>
			{#if s.output}<pre class="out" aria-label={T.output}>{s.output}</pre>{/if}
			<Markdown src={s.explanation} />
		</figure>
	{:else if s.type === 'flags'}
		<div class="flags">
			<table>
				<thead><tr><th>{T.flag}</th><th>{T.meaning}</th><th>{T.mnemonic}</th></tr></thead>
				<tbody>
					{#each s.rows as r, j (j)}
						<tr><td><code>{r.flag}</code></td><td>{r.meaning}</td><td class="mn">{r.mnemonic}</td></tr>
					{/each}
				</tbody>
			</table>
			<p class="muted cap"><code>{s.command}</code></p>
		</div>
	{:else if s.type === 'try'}
		<aside class="try"><b>{T.tryIt} →</b> <Markdown src={s.prompt} /></aside>
	{:else if s.type === 'exercise'}
		<Exercise ex={s} attemptKey="{keyPrefix}:{s.id}" {lang} {signedIn} initial={attempts[`${keyPrefix}:${s.id}`]} onpass={onpass(s.id)} />
	{:else if s.type === 'quiz'}
		<Quiz q={s} {lang} />
	{/if}
{/each}

{#if wb.challenge}
	<Exercise ex={wb.challenge} challenge attemptKey="{keyPrefix}:{wb.challenge.id}" {lang} {signedIn} initial={attempts[`${keyPrefix}:${wb.challenge.id}`]} onpass={onpass(wb.challenge.id)} />
{/if}

<style>
	.count {
		font: 600 0.78rem/1 var(--mono);
		color: var(--ink-3);
	}
	.example {
		margin: 1rem 0;
	}
	figcaption {
		display: flex;
		justify-content: space-between;
		align-items: center;
		font: 700 0.72rem/1 var(--mono);
		text-transform: uppercase;
		letter-spacing: 0.1em;
		color: var(--ink-3);
	}
	.cmd {
		margin-bottom: 0;
		border-radius: 8px 8px 0 0;
		white-space: pre-wrap;
	}
	.ps {
		color: var(--accent);
		user-select: none;
	}
	.out {
		margin-top: 0;
		border-radius: 0 0 8px 8px;
		background: #23262c;
		color: #b9b5a8;
		max-height: 320px;
	}
	.cmd:only-of-type {
		border-radius: 8px;
	}
	.flags table {
		width: 100%;
		border-collapse: collapse;
		font-size: 0.92rem;
		margin-top: 0.8rem;
	}
	.flags th {
		text-align: left;
		font: 700 0.72rem/1 var(--mono);
		text-transform: uppercase;
		letter-spacing: 0.08em;
		color: var(--ink-3);
		border-bottom: 2px solid var(--ink);
		padding: 0.4rem;
	}
	.flags td {
		border-bottom: 1px solid var(--rule);
		padding: 0.45rem 0.4rem;
		vertical-align: top;
	}
	.mn {
		color: var(--accent-ink);
		font-style: italic;
	}
	.cap {
		font-size: 0.8rem;
		margin-top: 0.3rem;
	}
	.try {
		border-left: 3px solid var(--ink);
		padding: 0.3rem 0.9rem;
		margin: 1rem 0;
		background: var(--paper-2);
		border-radius: 0 8px 8px 0;
	}
	.try :global(.md p:first-child) {
		display: inline;
	}
</style>
