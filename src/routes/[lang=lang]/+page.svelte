<script lang="ts">
	import { onMount } from 'svelte';
	import { t, pick } from '$lib/i18n';
	import { guest } from '$lib/progress.svelte';
	let { data } = $props();
	const T = $derived(t(data.lang));
	let guestDone = $state<Record<number, number>>({});
	onMount(() => {
		if (!data.user) guestDone = guest.completedByCourse();
	});
	const levelKey = (l: string) => (/adv/i.test(l) ? 'advanced' : /inter/i.test(l) ? 'intermediate' : 'beginner');
</script>

<svelte:head><title>{T.siteName}</title></svelte:head>

<section class="hero container">
	<p class="kicker">rocky9 ~ $ <span>learn --daily</span></p>
	<h1>{T.tagline}</h1>
	<p class="lead">{T.heroLead}</p>
</section>

<section class="container">
	<h2 class="section-title">{T.courses}</h2>
	{#if !data.courses.length}
		<p class="muted">{T.noCourses}</p>
	{:else}
		<ul class="grid">
			{#each data.courses as c (c.id)}
				{@const done = c.done ?? guestDone[c.id] ?? 0}
				<li>
					<a class="card" href="/{data.lang}/c/{c.slug}">
						<div class="num"><span>{c.total}</span><small>{T.day}</small></div>
						<div class="body">
							<span class="pill">{T.level[levelKey(c.level)]}</span>
							<h3>{pick(c.title, data.lang)}</h3>
							<p class="muted">{pick(c.summary, data.lang)}</p>
							<div class="meter" aria-label={T.progress}>
								<div style="width:{c.total ? (done / c.total) * 100 : 0}%"></div>
							</div>
							<p class="meta">
								{done}/{c.total} · {c.ready < c.total ? `${c.ready}/${c.total} ${T.comingSoon.toLowerCase()}` : T.days(c.total)}
							</p>
						</div>
					</a>
				</li>
			{/each}
		</ul>
	{/if}
</section>

<style>
	.hero {
		padding: 3.5rem 1.25rem 2rem;
		max-width: 820px;
		margin-left: max(1.25rem, calc((100vw - 1120px) / 2));
	}
	.kicker {
		font: 500 0.85rem/1 var(--mono);
		color: var(--ink-3);
		margin: 0 0 1rem;
	}
	.kicker span {
		color: var(--accent);
	}
	.lead {
		font-size: 1.08rem;
		color: var(--ink-2);
		max-width: 62ch;
	}
	.section-title {
		font: 600 0.8rem/1 var(--mono);
		text-transform: uppercase;
		letter-spacing: 0.1em;
		color: var(--ink-3);
		margin: 1.5rem 0 1rem;
	}
	.grid {
		list-style: none;
		padding: 0;
		margin: 0;
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(320px, 1fr));
		gap: 1rem;
	}
	.card {
		display: grid;
		grid-template-columns: 84px 1fr;
		background: var(--card);
		border: 1px solid var(--rule);
		border-radius: var(--radius);
		text-decoration: none;
		color: inherit;
		overflow: hidden;
		height: 100%;
		transition: border-color 0.15s, transform 0.15s;
	}
	.card:hover {
		border-color: var(--ink-3);
		transform: translateY(-2px);
	}
	.num {
		background: var(--ink);
		color: var(--paper);
		display: grid;
		place-content: center;
		text-align: center;
		font-family: var(--mono);
	}
	.num span {
		font-size: 2rem;
		font-weight: 700;
		line-height: 1;
	}
	.num small {
		color: var(--accent);
		font-size: 0.7rem;
		text-transform: uppercase;
		letter-spacing: 0.1em;
	}
	.body {
		padding: 1rem 1.1rem;
		display: flex;
		flex-direction: column;
		gap: 0.4rem;
	}
	.body h3 {
		margin: 0.2rem 0 0;
	}
	.body p {
		margin: 0;
		font-size: 0.92rem;
	}
	.meter {
		height: 5px;
		background: var(--paper-2);
		border-radius: 99px;
		margin-top: auto;
		overflow: hidden;
	}
	.meter div {
		height: 100%;
		background: var(--accent);
	}
	.meta {
		font: 500 0.75rem/1 var(--mono);
		color: var(--ink-3);
	}
</style>
