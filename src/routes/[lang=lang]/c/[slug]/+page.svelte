<script lang="ts">
	import { onMount } from 'svelte';
	import { t, pick } from '$lib/i18n';
	import { guest } from '$lib/progress.svelte';
	import { unlockState } from '$lib/unlock';
	import Ascii from '$lib/components/Ascii.svelte';
	import Icon from '$lib/components/Icon.svelte';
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
	const allDone = $derived(rows.length > 0 && doneCount === rows.length);
	const dayHref = (n: number) => `/${data.lang}/c/${data.course.slug}/day/${n}`;
</script>

<svelte:head><title>{pick(data.course.title, data.lang)} · {T.siteName}</title></svelte:head>

<div class="container wrap">
	<a href="/{data.lang}" class="back"><Icon name="arrow-left" size={15} /> {T.courses}</a>
	<header class="head">
		<h1>{pick(data.course.title, data.lang)}</h1>
		<p class="lead">{pick(data.course.summary, data.lang)}</p>
	</header>

	<section class="status" aria-label={T.progress}>
		<div class="st-txt">
			<Ascii value={doneCount} max={rows.length} width={16} count={false} label={T.courseProgress(doneCount, rows.length)} />
			<span class="muted">{T.courseProgress(doneCount, rows.length)}</span>
		</div>
		<div class="st-act">
			{#if allDone}
				<a class="btn accent big" href="/{data.lang}/c/{data.course.slug}/certificate">{T.certificate} <Icon name="arrow-right" size={17} /></a>
			{:else if next}
				<a class="btn accent big" href={dayHref(next.day)}>{doneCount ? T.continue : T.start} · {T.day} {next.day} <Icon name="arrow-right" size={17} /></a>
			{/if}
		</div>
		{#if !data.user}<p class="muted guest">{T.guestNote}</p>{/if}
	</section>

	<ol class="days">
		{#each rows as d (d.id)}
			{@const open = d.unlock === 'open'}
			{@const isNext = next?.id === d.id}
			<li class:done={d.done} class:closed={!open} class:next={isNext}>
				<span class="n">{String(d.day).padStart(2, '0')}</span>
				<div class="info">
					{#if isNext}<span class="up">{T.upNext}</span>{/if}
					<h3>
						{#if open}<a href={dayHref(d.day)}>{d.title}</a>{:else}{d.title}{/if}
					</h3>
					{#if d.summary}<p class="sum">{d.summary}</p>{/if}
					<p class="meta">
						<span>{T.minutes(d.minutes)}</span>
						{#if d.exercises}<span>{T.exercisesCount(d.exercises)}</span>{/if}
						{#if d.quizzes}<span>{T.questionsCount(d.quizzes)}</span>{/if}
					</p>
					{#if d.concepts.length}
						<ul class="concepts">
							{#each d.concepts as c (c)}<li>{c}</li>{/each}
						</ul>
					{/if}
				</div>
				<div class="state">
					{#if d.done}<span class="pill ok"><Icon name="check" size={12} /> {T.completed}</span>
					{:else if d.unlock === 'not_ready'}<span class="pill">{T.comingSoon}</span>
					{:else if d.unlock === 'tomorrow'}<span class="pill warn"><Icon name="lock" size={12} /> {T.unlocksTomorrow}</span>
					{:else if d.unlock === 'after_previous'}<span class="pill" title={T.unlocksAfter}><Icon name="lock" size={12} /> {T.locked}</span>
					{:else}<Icon name="arrow-right" size={18} />{/if}
				</div>
			</li>
		{/each}
	</ol>
</div>

<style>
	.wrap {
		max-width: 880px;
		padding-top: 2rem;
	}
	.back {
		display: inline-flex;
		align-items: center;
		gap: 0.35rem;
		font-size: 0.85rem;
		color: var(--ink-2);
		text-decoration: none;
	}
	.back:hover {
		color: var(--ink);
	}
	.head h1 {
		margin: 1rem 0 0.6rem;
		font-size: clamp(2rem, 4vw, 3rem);
		letter-spacing: -0.035em;
	}
	.lead {
		color: var(--ink-2);
		font-size: 1.06rem;
		max-width: 68ch;
	}
	.status {
		display: flex;
		align-items: center;
		justify-content: space-between;
		flex-wrap: wrap;
		gap: 1rem;
		margin: 1.6rem 0 0;
		padding: 1rem 1.2rem;
		background: var(--paper-2);
		border: 1px solid var(--rule);
		border-radius: var(--radius);
	}
	.st-txt {
		display: grid;
		gap: 0.4rem;
		font-size: 0.88rem;
	}
	.status :global(.ascii) {
		font-size: 0.95rem;
	}
	.guest {
		flex-basis: 100%;
		margin: 0;
		font-size: 0.82rem;
	}
	.days {
		list-style: none;
		padding: 0;
		margin: 2rem 0 0;
		position: relative;
	}
	.days::before {
		content: '';
		position: absolute;
		left: 1.6rem;
		top: 1.5rem;
		bottom: 1.5rem;
		border-left: 1px dashed var(--rule-2);
	}
	.days > li {
		display: grid;
		grid-template-columns: 3.2rem minmax(0, 1fr) auto;
		gap: 1.1rem;
		align-items: start;
		padding: 1.1rem 1rem 1.1rem 0;
		position: relative;
		border-radius: var(--radius);
		transition: background 0.15s;
	}
	.days > li:not(.closed):hover {
		background: var(--paper-2);
	}
	.n {
		position: relative;
		z-index: 1;
		justify-self: center;
		display: grid;
		place-items: center;
		width: 3.2rem;
		height: 3.2rem;
		border-radius: var(--radius);
		background: var(--paper);
		border: 1px solid var(--rule-2);
		font: 800 1.15rem/1 var(--mono);
		color: var(--ink-2);
	}
	.next .n {
		background: var(--accent);
		border-color: var(--accent);
		color: var(--on-accent);
		box-shadow: var(--glow);
	}
	.done .n {
		color: var(--ok);
		border-color: color-mix(in srgb, var(--ok) 50%, var(--rule));
	}
	.closed .n {
		color: var(--ink-3);
		border-style: dashed;
	}
	.up {
		display: inline-block;
		font: 700 0.72rem/1 var(--mono);
		color: var(--accent-ink);
		text-transform: uppercase;
		letter-spacing: 0.08em;
		margin-bottom: 0.35rem;
	}
	.info h3 {
		margin: 0.15rem 0 0.3rem;
		font-size: 1.12rem;
	}
	.info a {
		color: var(--ink);
		text-decoration: none;
	}
	.info a::after {
		content: '';
		position: absolute;
		inset: 0;
	}
	.info a:focus-visible {
		outline: none;
	}
	.days > li:has(a:focus-visible) {
		outline: 2px solid var(--accent);
		outline-offset: 2px;
	}
	.days > li:not(.closed):hover h3 {
		color: var(--accent-ink);
	}
	.sum {
		margin: 0;
		font-size: 0.93rem;
		color: var(--ink-2);
		max-width: 68ch;
	}
	.meta {
		display: flex;
		flex-wrap: wrap;
		gap: 0.3rem 1rem;
		margin: 0.5rem 0 0;
		font: 500 0.76rem/1.3 var(--mono);
		color: var(--ink-3);
	}
	.concepts {
		list-style: none;
		display: flex;
		flex-wrap: wrap;
		gap: 0.3rem;
		padding: 0;
		margin: 0.55rem 0 0;
	}
	.concepts li {
		font: 500 0.72rem/1 var(--mono);
		padding: 0.28rem 0.45rem;
		border-radius: 4px;
		background: var(--code-bg);
		color: var(--ink-2);
	}
	.closed h3,
	.closed .sum {
		color: var(--ink-3);
	}
	.state {
		padding-top: 0.35rem;
		color: var(--ink-3);
	}
	.next .state {
		color: var(--accent);
	}
	@media (max-width: 600px) {
		.days > li {
			grid-template-columns: 2.6rem minmax(0, 1fr);
			gap: 0.8rem;
			padding-right: 0.4rem;
		}
		.days::before {
			left: 1.3rem;
		}
		.n {
			width: 2.6rem;
			height: 2.6rem;
			font-size: 0.95rem;
		}
		.state {
			grid-column: 2;
			padding-top: 0;
		}
		.state :global(> .icon) {
			display: none;
		}
	}
</style>
