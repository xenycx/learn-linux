<script lang="ts">
	import { onMount } from 'svelte';
	import { t, pick } from '$lib/i18n';
	import { guest } from '$lib/progress.svelte';
	import { unlockState } from '$lib/unlock';
	let { data } = $props();
	const T = $derived(t(data.lang));
	let mounted = $state(false);
	onMount(() => (mounted = true));
	const completedAt = (id: number) => {
		const d = data.days.find((x) => x.id === id);
		if (d?.completedAt) return d.completedAt;
		if (!data.user && mounted) {
			const g = guest.day(id);
			return g?.status === 'completed' ? g.at : null;
		}
		return null;
	};
	const rows = $derived(
		data.days.map((d, i) => ({ ...d, unlock: unlockState(data.course.release, data.days, i, completedAt), done: !!completedAt(d.id) }))
	);
	const doneCount = $derived(rows.filter((r) => r.done).length);
	const next = $derived(rows.find((r) => !r.done && r.unlock === 'open'));
</script>

<svelte:head><title>{pick(data.course.title, data.lang)} · {T.siteName}</title></svelte:head>

<div class="container wrap">
	<header class="head">
		<a href="/{data.lang}" class="muted back">{T.courses}</a>
		<h1>{pick(data.course.title, data.lang)}</h1>
		<p class="lead">{pick(data.course.summary, data.lang)}</p>
		<div class="actions">
			{#if next}
				<a class="btn accent" href="/{data.lang}/c/{data.course.slug}/day/{next.day}">{doneCount ? T.continue : T.start} · {T.day} {next.day}</a>
			{/if}
			<span class="muted mono">{doneCount}/{rows.length} {T.completed.toLowerCase()}</span>
			{#if rows.length && doneCount === rows.length}
				<a class="btn ghost" href="/{data.lang}/c/{data.course.slug}/certificate">{T.certificate}</a>
			{/if}
		</div>
		{#if !data.user}<p class="muted small-note">{T.guestNote}</p>{/if}
	</header>

	<ol class="days">
		{#each rows as d (d.id)}
			{@const open = d.unlock === 'open'}
			<li class:done={d.done} class:closed={!open}>
				<span class="n">{String(d.day).padStart(2, '0')}</span>
				<div class="info">
					{#if open}
						<a href="/{data.lang}/c/{data.course.slug}/day/{d.day}"><h3>{d.title}</h3></a>
					{:else}
						<h3>{d.title}</h3>
					{/if}
					{#if d.summary}<p class="muted">{d.summary}</p>{/if}
					<p class="concepts">{d.concepts.join(' · ')}</p>
				</div>
				<div class="state">
					{#if d.done}<span class="pill ok">{T.completed}</span>
					{:else if d.unlock === 'not_ready'}<span class="pill">{T.comingSoon}</span>
					{:else if d.unlock === 'tomorrow'}<span class="pill warn">{T.unlocksTomorrow}</span>
					{:else if d.unlock === 'after_previous'}<span class="pill" title={T.unlocksAfter}>🔒 {T.locked}</span>
					{:else}<span class="mono muted">{T.minutes(d.minutes)}</span>{/if}
				</div>
			</li>
		{/each}
	</ol>
</div>

<style>
	.wrap {
		max-width: 860px;
		padding-top: 2.2rem;
	}
	.back {
		font-size: 0.85rem;
		text-decoration: none;
	}
	.head h1 {
		margin-top: 0.4rem;
	}
	.lead {
		color: var(--ink-2);
		font-size: 1.05rem;
	}
	.actions {
		display: flex;
		align-items: center;
		gap: 1rem;
		flex-wrap: wrap;
		margin: 1.2rem 0 0.5rem;
	}
	.mono {
		font-family: var(--mono);
		font-size: 0.82rem;
	}
	.small-note {
		font-size: 0.82rem;
	}
	.days {
		list-style: none;
		padding: 0;
		margin: 2rem 0 0;
		border-left: 2px solid var(--rule);
	}
	.days li {
		display: grid;
		grid-template-columns: 56px 1fr auto;
		gap: 1rem;
		align-items: start;
		padding: 1rem 0 1rem 0;
		position: relative;
		border-bottom: 1px dashed var(--rule);
	}
	.n {
		font: 700 1.25rem/1.3 var(--mono);
		color: var(--ink-3);
		padding-left: 1rem;
	}
	.done .n {
		color: var(--ok);
	}
	.days li:not(.closed) .n {
		color: var(--accent);
	}
	.done .n {
		color: var(--ok) !important;
	}
	.info h3 {
		margin: 0.1rem 0 0.25rem;
	}
	.info a {
		color: var(--ink);
		text-decoration: none;
	}
	.info a:hover h3 {
		text-decoration: underline;
		text-decoration-color: var(--accent);
	}
	.info p {
		margin: 0;
		font-size: 0.9rem;
	}
	.concepts {
		font: 0.75rem/1.5 var(--mono);
		color: var(--ink-3);
		margin-top: 0.3rem !important;
	}
	.closed .info h3 {
		color: var(--ink-3);
	}
	.state {
		padding-top: 0.2rem;
	}
</style>
