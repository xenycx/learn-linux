<script lang="ts">
	import { enhance } from '$app/forms';
	import { invalidateAll } from '$app/navigation';
	import { onMount } from 'svelte';
	import { t, pick } from '$lib/i18n';
	import { guest } from '$lib/progress.svelte';
	import Ascii from '$lib/components/Ascii.svelte';
	let { data, form } = $props();
	const T = $derived(t(data.lang));
	let guestCount = $state(0);
	let guestPassed = $state<number[]>([]);
	onMount(() => {
		guestCount = Object.values(guest.data.days).filter((d) => d.status === 'completed').length;
		guestPassed = guest.passedIds();
		const pending = data.signedIn && data.reviews.some((r) => r.status === 'queued' || r.status === 'generating');
		if (pending) {
			const i = setInterval(() => invalidateAll(), 8000);
			return () => clearInterval(i);
		}
	});
</script>

<svelte:head><title>{T.profile} · {T.siteName}</title></svelte:head>

{#snippet placement(taken: boolean)}
	{#if data.placement}
		<section class="pt">
			<div>
				<h2>{T.placementTitle}</h2>
				<p class="muted">{taken ? T.placementMeTaken : T.placementMeLead}</p>
			</div>
			<a class="btn {taken ? 'ghost' : 'accent'}" href="/{data.lang}/placement">{taken ? T.placementRetake : T.placementStart}</a>
		</section>
	{/if}
{/snippet}
<div class="container page">
	<h1>{T.profile}</h1>
	{#if !data.signedIn}
		<p>{T.guestNote}</p>
		<p class="mono">{T.completed}: <b>{guestCount}</b></p>
		{#if guestPassed.length}
			<ul class="courses">
				{#each data.titles.filter((c) => guestPassed.includes(c.id)) as c (c.id)}
					<li><a href="/{data.lang}/c/{c.slug}">{pick(c.title, data.lang)}</a><span class="pill ok">✓ {T.passedByTest}</span></li>
				{/each}
			</ul>
		{/if}
		{@render placement(guestPassed.length > 0)}
		<p class="muted">{T.signInWhy}</p>
		<a class="btn" href="/{data.lang}/login?next=/{data.lang}/me">{T.signIn}</a>
	{:else}
		{#if !data.courses.length}<p class="muted">{T.noProgress}</p>{/if}
		<ul class="courses">
			{#each data.courses as c (c.courseId)}
				<li>
					<a href="/{data.lang}/c/{c.slug}">{pick(c.title, data.lang)}</a>
					<span class="prog">
						{#if data.passed.includes(c.courseId) && c.done < c.total}<span class="pill ok">✓ {T.passedByTest}</span>{/if}
						<Ascii value={c.done} max={c.total} width={14} label={T.courseProgress(c.done, c.total)} />
					</span>
				</li>
			{/each}
		</ul>
		{@render placement(data.passed.length > 0)}

		<div class="cols">
			<section>
				<h2>{T.knownConcepts} <small class="mono muted">{data.known.length}</small></h2>
				<div class="chips">
					{#each data.known as c (c.id)}<span class="chip" title={c.id} style="--s:{Math.min(1, c.strength / 3)}">{c.name}</span>{/each}
				</div>
			</section>
			<section>
				<h2>{T.weakConcepts}</h2>
				<div class="chips">
					{#each data.weak as c (c.id)}<span class="chip weak" title={c.id}>{c.name}</span>{/each}
				</div>
				<h3 class="rv">{T.reviewWorkbook}</h3>
				<form method="POST" action="?/review" use:enhance={() => async ({ update }) => update()}>
					<button class="accent" disabled={!data.canReview || (!data.weak.length && !data.known.length)}>{T.makeReview}</button>
				</form>
				{#if form?.queued}<p class="muted">{T.reviewQueued}</p>{/if}
				<ul class="reviews">
					{#each data.reviews as r (r.id)}
						<li>
							{#if r.status === 'ready'}<a href="/{data.lang}/review/{r.id}">#{r.id}</a>{:else}<span>#{r.id}</span>{/if}
							<span class="pill {r.status === 'ready' ? 'ok' : r.status === 'failed' ? 'bad' : 'warn'}">{r.status}</span>
							<span class="mono muted">{r.concepts.join(', ')}</span>
						</li>
					{/each}
				</ul>
			</section>
		</div>
	{/if}
</div>

<style>
	.page {
		max-width: 960px;
		padding-top: 2.2rem;
	}
	.courses {
		list-style: none;
		padding: 0;
		display: grid;
		gap: 0.6rem;
	}
	.courses li {
		display: grid;
		grid-template-columns: 1fr auto;
		gap: 1rem;
		align-items: center;
		padding: 0.8rem 1rem;
		background: var(--card);
		border: 1px solid var(--rule);
		border-radius: var(--radius);
	}
	.courses a {
		font-weight: 700;
		color: var(--ink);
		text-decoration: none;
	}
	.courses a:hover {
		color: var(--accent-ink);
	}
	.prog {
		display: inline-flex;
		align-items: center;
		gap: 0.7rem;
		flex-wrap: wrap;
	}
	.pt {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 1rem;
		flex-wrap: wrap;
		margin-top: 1.4rem;
		padding: 1rem 1.2rem;
		border: 1px dashed var(--rule-2);
		border-radius: var(--radius);
	}
	.pt h2 {
		margin: 0 0 0.2rem;
		font-size: 1.05rem;
	}
	.pt p {
		margin: 0;
	}
	.mono {
		font-family: var(--mono);
		font-size: 0.8rem;
	}
	.cols {
		display: grid;
		grid-template-columns: 1fr 1fr;
		gap: 2rem;
		margin-top: 2rem;
	}
	.chips {
		display: flex;
		flex-wrap: wrap;
		gap: 0.35rem;
	}
	.chip {
		font: 500 0.78rem/1 var(--mono);
		padding: 0.35rem 0.55rem;
		border-radius: 4px;
		background: color-mix(in srgb, var(--ok-soft) calc(var(--s, 0.5) * 100%), var(--paper-2));
		color: color-mix(in srgb, var(--ok) calc(var(--s, 0.5) * 100%), var(--ink-2));
		border: 1px solid var(--rule);
	}
	.chip.weak {
		background: var(--bad-soft);
		color: var(--bad);
	}
	.rv {
		margin-top: 1.5rem;
	}
	.reviews {
		list-style: none;
		padding: 0;
		display: grid;
		gap: 0.4rem;
		margin-top: 0.8rem;
	}
	.reviews li {
		display: flex;
		gap: 0.6rem;
		align-items: center;
	}
	@media (max-width: 760px) {
		.cols {
			grid-template-columns: 1fr;
		}
		.courses li {
			grid-template-columns: 1fr;
			gap: 0.4rem;
		}
	}
</style>
