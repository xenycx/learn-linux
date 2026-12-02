<script lang="ts">
	import WorkbookView from '$lib/components/WorkbookView.svelte';
	import Icon from '$lib/components/Icon.svelte';
	import Ascii from '$lib/components/Ascii.svelte';
	import { useDay } from '$lib/day.svelte';
	import { exercisesOf } from '$lib/workbook';
	import { t } from '$lib/i18n';
	let { data } = $props();
	const T = $derived(t(data.lang));
	const day = useDay();
	const list = $derived(exercisesOf(data.wb));
	// The layout's attempts are loaded once per day; exercises passed since
	// then (on this visit) live in the day state. An exercise shown as passed
	// also does not set up its files again.
	const attempts = $derived.by(() => {
		const out = { ...data.attempts };
		for (const id of day.passed) {
			const k = `${data.day.id}:${id}`;
			out[k] = out[k] ? { ...out[k], passed: true } : { attempts: 1, hints: 0, passed: true };
		}
		return out;
	});
</script>

<svelte:head><title>{T.stepPractice} · {T.day} {data.day.day}: {data.wb.title}</title></svelte:head>

{#if !list.length}
	<p class="muted">{T.noExercises}</p>
{:else}
	<div class="intro">
		<p>{T.practiceIntro}</p>
		<ol class="jump">
			{#each list as ex, i (ex.id)}
				{@const ch = ex === data.wb.challenge}
				<li>
					<a href="#ex-{ex.id}" class:ok={day.passed.has(ex.id)} class:ch title={ch ? T.challenge : `${T.exercise} ${i + 1}`}>
						{#if day.passed.has(ex.id)}<Icon name="check" size={14} />{:else if ch}<Icon name="spark" size={14} />{:else}{i + 1}{/if}
					</a>
				</li>
			{/each}
			<li class="count"><Ascii value={day.passedCount} max={day.exerciseTotal} width={10} label={T.exercisesDone(day.passedCount, day.exerciseTotal)} /></li>
		</ol>
	</div>
	<WorkbookView wb={data.wb} part="practice" lang={data.lang} keyPrefix={String(data.day.id)} signedIn={!!data.user} {attempts} onpass={(id) => day.passed.add(id)} />
{/if}

<style>
	.intro {
		margin-bottom: 1.4rem;
	}
	.intro p {
		margin: 0 0 0.8rem;
		color: var(--ink-2);
	}
	.jump {
		list-style: none;
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.35rem;
		margin: 0.7rem 0 0;
		padding: 0;
	}
	.jump a {
		width: 2rem;
		height: 2rem;
		display: grid;
		place-items: center;
		border-radius: 4px;
		border: 1px solid var(--rule-2);
		background: var(--card);
		color: var(--ink-2);
		font: 700 0.78rem/1 var(--mono);
		text-decoration: none;
	}
	.jump a:hover {
		border-color: var(--ink-3);
	}
	.jump a.ch {
		background: var(--ink);
		color: var(--on-accent);
		border-color: var(--ink);
	}
	.jump a.ok {
		background: var(--ok-soft);
		border-color: var(--ok);
		color: var(--ok);
	}
	.count {
		margin-left: auto;
	}
</style>
