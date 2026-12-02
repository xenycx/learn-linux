<script lang="ts">
	import { onMount } from 'svelte';
	import { t, pick } from '$lib/i18n';
	import { guest } from '$lib/progress.svelte';
	import Ascii from '$lib/components/Ascii.svelte';
	import Icon from '$lib/components/Icon.svelte';
	import { nextCourse } from '$lib/path';
	let { data } = $props();
	const T = $derived(t(data.lang));
	let guestDone = $state<Record<number, number>>({});
	let guestPassed = $state<number[]>([]);
	onMount(() => {
		if (!data.user) {
			guestDone = guest.completedByCourse();
			guestPassed = guest.passedIds();
		}
	});
	const levelKey = (l: string) => (/adv/i.test(l) ? 'advanced' : /inter/i.test(l) ? 'intermediate' : 'beginner');
	// Courses form one path (server sends them in path order).
	const doneDays = (c: (typeof data.courses)[number]) => c.done ?? guestDone[c.id] ?? 0;
	const allDays = (c: (typeof data.courses)[number]) => c.total > 0 && doneDays(c) >= c.total;
	// Passed in the placement test: counts as done on the path.
	const passed = (c: (typeof data.courses)[number]) => c.passed ?? guestPassed.includes(c.id);
	const finished = (id: number) => {
		const c = data.courses.find((x) => x.id === id);
		return !!c && (allDays(c) || passed(c));
	};
	const next = $derived(nextCourse(data.courses, finished));
	const first = $derived(next ?? data.courses[0]);
	const titleOf = (id: number) => pick(data.courses.find((x) => x.id === id)?.title, data.lang);
	const who = $derived(data.user?.username ?? 'guest');
</script>

<svelte:head><title>{T.siteName}</title></svelte:head>

<section class="hero container">
	<div class="copy">
		<h1><span class="pr" aria-hidden="true">$</span> {T.tagline}</h1>
		<p class="lead">{T.heroLead}</p>
		{#if first}
			<a class="btn accent big" href="/{data.lang}/c/{first.slug}">{next && (doneDays(next) || data.courses.some(passed)) ? T.continue : T.start}: {pick(first.title, data.lang)} <Icon name="arrow-right" size={17} /></a>
		{/if}
		{#if data.placement}
			<a class="placement" href="/{data.lang}/placement"><span class="pr" aria-hidden="true">?</span> {T.placementCta} <Icon name="arrow-right" size={15} /></a>
		{/if}
	</div>
	<div class="tty" aria-hidden="true">
		<div class="tty-bar"><i></i><i></i><i></i><span>{who}@rocky9</span></div>
		<pre><span class="p">[{who}@rocky9 ~]$</span> cat /etc/rocky-release
Rocky Linux release 9
<span class="p">[{who}@rocky9 ~]$</span> ls courses/
{#each data.courses as c (c.id)}<span class="dir">{c.slug}/</span>  {/each}
<span class="p">[{who}@rocky9 ~]$</span> <span class="cur"></span></pre>
	</div>
</section>

<section class="container list">
	<h2 class="section-title">{T.courses} <span class="count">{data.courses.length}</span></h2>
	{#if !data.courses.length}
		<div class="empty">
			<Icon name="terminal" size={22} />
			<p>{T.noCourses}</p>
		</div>
	{:else}
		<ul class="courses">
			{#each data.courses as c, i (c.id)}
				{@const done = doneDays(c)}
				<li class:next={next?.id === c.id}>
					<a class="card" href="/{data.lang}/c/{c.slug}">
						<div class="num">
							<span>{String(c.total).padStart(2, '0')}</span>
							<small>{T.days(c.total).replace(/^\d+\s*/, '')}</small>
						</div>
						<div class="body">
							<div class="tags">
								<span class="step mono">{T.step(i + 1)}</span>
								{#if i === 0}<span class="pill ok">{T.startHere}</span>{/if}
								{#if next?.id === c.id && i !== 0}<span class="pill accent">{T.nextForYou}</span>{/if}
								{#if allDays(c)}<span class="pill ok">✓ {T.completed}</span>
								{:else if passed(c)}<span class="pill ok">✓ {T.passedByTest}</span>{/if}
								<span class="pill">{T.level[levelKey(c.level)]}</span>
								{#if c.ready < c.total}<span class="pill warn">{c.ready}/{c.total} · {T.comingSoon}</span>{/if}
							</div>
							<h3>{pick(c.title, data.lang)}</h3>
							<p class="sum">{pick(c.summary, data.lang)}</p>
							{#if c.prereqCourseIds.length}
								<p class="after mono">{T.afterCourses}: {c.prereqCourseIds.map(titleOf).join(', ')}</p>
							{/if}
							<div class="foot">
								<Ascii value={done} max={c.total} width={12} label={T.courseProgress(done, c.total)} />
								<span class="go">{done ? T.continue : T.start} <Icon name="arrow-right" size={16} /></span>
							</div>
						</div>
					</a>
				</li>
			{/each}
		</ul>
		{#if !data.user}<p class="muted note">{T.guestNote}</p>{/if}
	{/if}
</section>

<style>
	.placement {
		display: inline-flex;
		align-items: center;
		gap: 0.45rem;
		margin-top: 1.1rem;
		font: 600 0.9rem/1.3 var(--mono);
		color: var(--ink-2);
		text-decoration: none;
		border-bottom: 1px dashed var(--rule-2);
		padding-bottom: 0.15rem;
	}
	.placement:hover {
		color: var(--accent-ink);
		border-bottom-color: var(--accent);
	}
	.placement .pr {
		font-weight: 800;
	}
	.copy {
		display: flex;
		flex-direction: column;
		align-items: flex-start;
	}
	.step {
		font-size: 0.72rem;
		color: var(--accent);
		letter-spacing: 0.06em;
		text-transform: uppercase;
	}
	.after {
		font-size: 0.76rem;
		color: var(--ink-3);
		margin: 0.15rem 0 0;
	}
	li.next :global(.card) {
		border-color: var(--accent);
		box-shadow: var(--glow);
	}
	.pill.accent {
		background: var(--accent-soft);
		color: var(--accent-ink);
	}
	.hero {
		display: grid;
		grid-template-columns: minmax(0, 1.25fr) minmax(0, 1fr);
		gap: 3rem;
		align-items: center;
		padding-top: 4rem;
		padding-bottom: 3rem;
	}
	h1 {
		font-size: clamp(2rem, 4vw, 3.3rem);
		line-height: 1.1;
		letter-spacing: -0.035em;
		margin-bottom: 1rem;
	}
	.pr {
		color: var(--accent);
		text-shadow: 0 0 18px color-mix(in srgb, var(--accent) 60%, transparent);
	}
	.lead {
		font-size: 1.1rem;
		color: var(--ink-2);
		max-width: 56ch;
		margin: 0 0 1.6rem;
	}
	.tty {
		background: var(--term);
		border: 1px solid var(--rule-2);
		border-radius: 8px;
		overflow: hidden;
		box-shadow: 0 30px 60px -30px #000, 0 0 0 6px var(--paper-2);
		transform: rotate(0.6deg);
	}
	.tty-bar {
		display: flex;
		align-items: center;
		gap: 5px;
		padding: 0.5rem 0.7rem;
		background: #161513;
		border-bottom: 1px solid var(--rule);
		font: 500 0.72rem/1 var(--mono);
		color: var(--ink-3);
	}
	.tty-bar i {
		width: 9px;
		height: 9px;
		border-radius: 50%;
		background: #34302a;
	}
	.tty-bar span {
		margin-left: 0.5rem;
	}
	.tty pre {
		margin: 0;
		border: 0;
		border-radius: 0;
		padding: 1rem 1.1rem 1.2rem;
		font-size: 0.82rem;
		line-height: 1.7;
		white-space: pre-wrap;
		color: #d9d3c3;
	}
	.p {
		color: var(--ok);
	}
	.dir {
		color: #7fb2e5;
		font-weight: 600;
	}
	.cur {
		display: inline-block;
		width: 0.6em;
		height: 1.1em;
		vertical-align: -0.2em;
		background: var(--accent);
		box-shadow: var(--glow);
		animation: blink 1.1s steps(1) infinite;
	}
	@keyframes blink {
		50% {
			opacity: 0;
		}
	}
	@media (prefers-reduced-motion: reduce) {
		.cur {
			animation: none;
		}
	}
	.section-title {
		display: flex;
		align-items: center;
		gap: 0.6rem;
		font-size: 1.1rem;
		margin: 1rem 0 1rem;
		padding-bottom: 0.7rem;
		border-bottom: 1px solid var(--rule);
	}
	.count {
		font: 600 0.75rem/1 var(--mono);
		color: var(--ink-3);
		border: 1px solid var(--rule-2);
		padding: 0.2rem 0.4rem;
		border-radius: 4px;
	}
	.courses {
		list-style: none;
		padding: 0;
		margin: 0;
		display: grid;
		gap: 1rem;
	}
	.card {
		display: grid;
		grid-template-columns: 120px minmax(0, 1fr);
		background: var(--card);
		border: 1px solid var(--rule);
		border-radius: var(--radius);
		text-decoration: none;
		color: inherit;
		overflow: hidden;
		transition: border-color 0.2s, box-shadow 0.2s;
	}
	.card:hover {
		border-color: color-mix(in srgb, var(--accent) 55%, var(--rule));
		box-shadow: 0 16px 40px -24px #000, 0 0 0 1px color-mix(in srgb, var(--accent) 20%, transparent);
	}
	.num {
		background: var(--paper-2);
		border-right: 1px dashed var(--rule-2);
		display: grid;
		place-content: center;
		text-align: center;
		font-family: var(--mono);
		padding: 1rem 0;
	}
	.num span {
		font-size: 2.6rem;
		font-weight: 800;
		line-height: 1;
		color: var(--accent);
		text-shadow: 0 0 22px color-mix(in srgb, var(--accent) 40%, transparent);
	}
	.num small {
		color: var(--ink-3);
		font-size: 0.72rem;
		text-transform: uppercase;
		letter-spacing: 0.1em;
		margin-top: 0.3rem;
	}
	.body {
		padding: 1.1rem 1.3rem 1.1rem;
		display: flex;
		flex-direction: column;
		gap: 0.45rem;
	}
	.tags {
		display: flex;
		gap: 0.4rem;
		flex-wrap: wrap;
	}
	.body h3 {
		font-size: 1.35rem;
		margin: 0.15rem 0 0;
	}
	.sum {
		margin: 0;
		color: var(--ink-2);
		font-size: 0.95rem;
		max-width: 75ch;
		display: -webkit-box;
		-webkit-line-clamp: 3;
		line-clamp: 3;
		-webkit-box-orient: vertical;
		overflow: hidden;
	}
	.foot {
		display: flex;
		justify-content: space-between;
		align-items: center;
		gap: 1rem;
		flex-wrap: wrap;
		margin-top: 0.5rem;
	}
	.go {
		display: inline-flex;
		align-items: center;
		gap: 0.35rem;
		font-weight: 700;
		color: var(--accent-ink);
	}
	.card:hover .go :global(.icon) {
		transform: translateX(3px);
	}
	.go :global(.icon) {
		transition: transform 0.2s;
	}
	.empty {
		display: flex;
		align-items: center;
		gap: 0.8rem;
		padding: 1.4rem;
		border: 1px dashed var(--rule-2);
		border-radius: var(--radius);
		color: var(--ink-3);
	}
	.empty p {
		margin: 0;
	}
	.note {
		font-size: 0.85rem;
		margin-top: 1rem;
	}
	@media (max-width: 860px) {
		.hero {
			grid-template-columns: 1fr;
			gap: 2rem;
			padding-top: 2.5rem;
		}
		.tty {
			transform: none;
		}
	}
	@media (max-width: 560px) {
		.card {
			grid-template-columns: 1fr;
		}
		.num {
			display: flex;
			align-items: baseline;
			gap: 0.5rem;
			justify-content: flex-start;
			padding: 0.7rem 1.3rem;
			border-right: 0;
			border-bottom: 1px dashed var(--rule-2);
		}
		.num span {
			font-size: 1.6rem;
		}
	}
</style>
