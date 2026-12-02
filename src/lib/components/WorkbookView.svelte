<script lang="ts">
	import Markdown from './Markdown.svelte';
	import Exercise from './Exercise.svelte';
	import Icon from './Icon.svelte';
	import { lab } from '$lib/vm/lab.svelte';
	import { useDrawer } from '$lib/day.svelte';
	import { t, type Lang } from '$lib/i18n';
	import { exercisesOf, type Workbook } from '$lib/workbook';

	// Renders one part of a workbook: the reading part (explain, examples,
	// flags, try-its) or the practice part (exercises, then the challenge).
	// Quizzes have their own step (QuizRunner).
	let {
		wb,
		part,
		lang,
		keyPrefix,
		signedIn,
		attempts = {},
		onpass
	}: {
		wb: Workbook;
		part: 'learn' | 'practice';
		lang: Lang;
		keyPrefix: string;
		signedIn: boolean;
		attempts?: Record<string, { passed: boolean; hints: number }>;
		onpass?: (id: string) => void;
	} = $props();
	const T = $derived(t(lang));
	const drawer = useDrawer();
	const exercises = $derived(exercisesOf(wb).filter((e) => e !== wb.challenge));

	let running = $state(-1);
	// An example's files come from its own setup. Run it once before the
	// command. It may replace files that other setups of this day made, so it
	// clears their markers: they set up again when needed.
	async function run(cmd: string, setup: string | undefined, i: number) {
		drawer?.show();
		if (setup) {
			running = i;
			try {
				await lab.setupOnce(`${keyPrefix}-e-${i}`, setup, { clear: `${keyPrefix}-` });
			} catch {
				/* the lab can't run here */
			}
			running = -1;
		}
		lab.type(cmd);
	}
</script>

{#if part === 'learn'}
	{#each wb.sections as s, i (i)}
		{#if s.type === 'explain'}
			<Markdown src={s.markdown} />
		{:else if s.type === 'example'}
			<figure class="example">
				<figcaption>
					<span>{T.example}</span>
					<button class="ghost small run" onclick={() => run(s.command, s.setup, i)} disabled={lab.state !== 'ready' || running === i} title={lab.state !== 'ready' ? T.labBooting : undefined}>
						<Icon name="play" size={12} />
						{T.runInTerminal}
					</button>
				</figcaption>
				<pre class="cmd" class:alone={!s.output}><span class="ps">$</span> {s.command}</pre>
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
			<aside class="try">
				<span class="try-tag"><Icon name="terminal" size={15} /> {T.tryIt}</span>
				<Markdown src={s.prompt} />
			</aside>
		{/if}
	{/each}
{:else}
	{#each exercises as ex, i (ex.id)}
		<Exercise {ex} n={i + 1} attemptKey="{keyPrefix}:{ex.id}" {lang} {signedIn} initial={attempts[`${keyPrefix}:${ex.id}`]} onpass={() => onpass?.(ex.id)} />
	{/each}
	{#if wb.challenge}
		<Exercise ex={wb.challenge} challenge attemptKey="{keyPrefix}:{wb.challenge.id}" {lang} {signedIn} initial={attempts[`${keyPrefix}:${wb.challenge.id}`]} onpass={() => onpass?.(wb.challenge!.id)} />
	{/if}
{/if}

<style>
	.example {
		margin: 1.4rem 0;
	}
	figcaption {
		display: flex;
		justify-content: space-between;
		align-items: center;
		gap: 0.6rem;
		font: 700 0.72rem/1 var(--mono);
		text-transform: uppercase;
		letter-spacing: 0.1em;
		color: var(--ink-3);
		margin-bottom: 0.1rem;
	}
	.run {
		text-transform: none;
		letter-spacing: 0;
	}
	.cmd {
		margin-bottom: 0;
		border-radius: 8px 8px 0 0;
		white-space: pre-wrap;
	}
	.cmd.alone {
		border-radius: 8px;
	}
	.ps {
		color: var(--accent);
		user-select: none;
	}
	.out {
		margin-top: 0;
		border-radius: 0 0 8px 8px;
		background: #161513;
		border-top: 0;
		color: var(--ink-2);
		max-height: 320px;
	}
	.flags {
		margin: 1.2rem 0;
		overflow-x: auto;
	}
	.flags table {
		width: 100%;
		border-collapse: collapse;
		font-size: 0.92rem;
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
		display: grid;
		gap: 0.1rem;
		padding: 0.7rem 1rem 0.5rem;
		margin: 1.2rem 0;
		background: var(--paper-2);
		border: 1px solid var(--rule);
		border-radius: 8px;
	}
	.try-tag {
		display: inline-flex;
		align-items: center;
		gap: 0.4rem;
		font: 700 0.72rem/1 var(--mono);
		text-transform: uppercase;
		letter-spacing: 0.1em;
		color: var(--accent-ink);
	}
	.try :global(.md p) {
		margin: 0.35rem 0;
	}
</style>
