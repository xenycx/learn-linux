<script lang="ts">
	import { onMount } from 'svelte';
	import Terminal from '$lib/vm/Terminal.svelte';
	import WorkbookView from '$lib/components/WorkbookView.svelte';
	import { lab } from '$lib/vm/lab.svelte';
	import { guest, saveDay } from '$lib/progress.svelte';
	import { unlockState } from '$lib/unlock';
	import { exercisesOf } from '$lib/workbook';
	import { t, pick } from '$lib/i18n';
	let { data } = $props();
	const T = $derived(t(data.lang));
	const signedIn = $derived(!!data.user);
	let passedCount = $state(0);
	let completed = $state(false);
	let mounted = $state(false);
	let labOpen = $state(true);
	const total = $derived(exercisesOf(data.wb).length);

	const completedAt = (id: number) => data.days.find((d) => d.id === id)?.completedAt ?? (!signedIn && mounted ? (guest.day(id)?.status === 'completed' ? guest.day(id)!.at : null) : null);
	const unlock = $derived(data.isAdmin ? 'open' : unlockState(data.course.release, data.days, data.index, completedAt));
	const prev = $derived(data.days[data.index - 1]);
	const next = $derived(data.days[data.index + 1]);

	onMount(() => {
		mounted = true;
		completed = !!completedAt(data.day.id);
		if (!signedIn) guest.setDay(data.day.id, data.course.id, 'started');
		void lab.boot();
	});
	$effect(() => {
		void data.day.id;
		completed = !!completedAt(data.day.id);
	});

	async function finish() {
		await saveDay(signedIn, data.day.id, data.course.id, 'completed');
		completed = true;
	}
</script>

<svelte:head><title>{T.day} {data.day.day}: {data.wb.title} · {pick(data.course.title, data.lang)}</title></svelte:head>

<div class="split">
	<article class="book">
		<a class="back muted" href="/{data.lang}/c/{data.course.slug}">{T.backToCourse}</a>
		{#if mounted && unlock !== 'open'}
			<div class="locked">
				<h1>🔒 {T.locked}</h1>
				<p>{unlock === 'tomorrow' ? T.unlocksTomorrow : T.unlocksAfter}</p>
			</div>
		{:else}
			<p class="dayno"><span>{T.day}</span> {String(data.day.day).padStart(2, '0')}</p>
			<h1>{data.wb.title}</h1>
			<p class="summary">{data.wb.summary}</p>
			<p class="meta mono">{T.minutes(data.wb.estimated_minutes)}{#if !data.translated} · EN{/if}</p>
			{#if data.day.lab === 'concept'}<p class="note">{T.conceptDay}</p>{/if}

			<WorkbookView wb={data.wb} lang={data.lang} keyPrefix={String(data.day.id)} {signedIn} attempts={data.attempts} bind:passedCount />

			<footer class="end">
				{#if completed}
					<span class="pill ok">{T.dayComplete}</span>
				{:else}
					<button class="accent" onclick={finish}>{T.markComplete} ({passedCount}/{total})</button>
				{/if}
				<div class="nav">
					{#if prev}<a class="btn ghost" href="/{data.lang}/c/{data.course.slug}/day/{prev.day}">{T.prevDay}</a>{/if}
					{#if next && next.status === 'published'}<a class="btn" href="/{data.lang}/c/{data.course.slug}/day/{next.day}">{T.nextDay}</a>{/if}
				</div>
			</footer>
		{/if}
	</article>
	<aside class="lab" class:collapsed={!labOpen}>
		<button class="toggle" onclick={() => (labOpen = !labOpen)} aria-expanded={labOpen}>{labOpen ? '▾' : '▴'} {T.terminal}</button>
		<Terminal lang={data.lang} />
	</aside>
</div>

<style>
	.split {
		display: grid;
		grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
		gap: 0;
		overflow-x: clip;
		min-height: calc(100vh - 56px);
	}
	.book {
		padding: 1.6rem clamp(1rem, 3vw, 2.6rem) 4rem;
		max-width: 760px;
		justify-self: end;
		width: 100%;
	}
	.back {
		font-size: 0.85rem;
		text-decoration: none;
	}
	.dayno {
		font: 700 0.85rem/1 var(--mono);
		color: var(--accent);
		margin: 1.4rem 0 0.4rem;
		letter-spacing: 0.08em;
	}
	.dayno span {
		text-transform: uppercase;
	}
	.summary {
		font-size: 1.06rem;
		color: var(--ink-2);
	}
	.meta {
		font-size: 0.78rem;
		color: var(--ink-3);
	}
	.mono {
		font-family: var(--mono);
	}
	.note {
		background: var(--accent-soft);
		padding: 0.6rem 0.9rem;
		border-radius: 8px;
		font-size: 0.92rem;
	}
	.book :global(.md) {
		font-size: 1rem;
	}
	.lab {
		position: sticky;
		top: 56px;
		height: calc(100vh - 56px);
		padding: 0.8rem;
		background: var(--paper-2);
		border-left: 1px solid var(--rule);
	}
	.end {
		display: flex;
		justify-content: space-between;
		align-items: center;
		flex-wrap: wrap;
		gap: 1rem;
		margin-top: 2.5rem;
		padding-top: 1.5rem;
		border-top: 2px solid var(--ink);
	}
	.nav {
		display: flex;
		gap: 0.5rem;
	}
	.locked {
		padding: 3rem 0;
	}
	.toggle {
		display: none;
	}
	@media (max-width: 960px) {
		.split {
			grid-template-columns: minmax(0, 1fr);
		}
		.book {
			justify-self: stretch;
			max-width: none;
			padding-bottom: 48vh;
		}
		.lab {
			position: fixed;
			left: 0;
			right: 0;
			bottom: 0;
			top: auto;
			height: 44vh;
			z-index: 30;
			padding: 0 0.5rem 0.5rem;
			border-left: 0;
			border-top: 1px solid var(--rule);
			box-shadow: 0 -10px 30px -12px #0004;
			display: flex;
			flex-direction: column;
			transition: height 0.2s ease;
		}
		.lab.collapsed {
			height: 2.4rem;
			overflow: hidden;
		}
		.toggle {
			display: block;
			align-self: center;
			background: none;
			color: var(--ink-2);
			border: 0;
			padding: 0.45rem 1rem;
			font: 600 0.8rem/1 var(--mono);
		}
		.lab :global(.term-wrap) {
			flex: 1;
			min-height: 0;
		}
	}
</style>
