<script lang="ts">
	import { enhance } from '$app/forms';
	import { invalidateAll } from '$app/navigation';
	import { onMount } from 'svelte';
	import Ascii from '$lib/components/Ascii.svelte';
	import Icon from '$lib/components/Icon.svelte';
	import JobList from './JobList.svelte';
	import Status from './Status.svelte';
	import Autopilot from './Autopilot.svelte';
	let { data, form } = $props();
	let draft = $state({ title: '', goal: '', level: 'beginner', days: 7, notes: '', ideaId: '' as string | number });
	let creating = $state(false);
	let suggesting = $state(false);
	const busy = $derived(data.jobs.some((j) => j.status === 'queued' || j.status === 'running'));
	const recheckRunning = $derived(data.jobs.some((j) => j.type === 'recheck_days' && (j.status === 'queued' || j.status === 'running')));
	const flagged = $derived(data.courses.reduce((n, c) => n + c.stats.flagged, 0));
	const stale = $derived(data.courses.reduce((n, c) => n + c.stats.stale, 0));
	const suggestRunning = $derived(data.jobs.some((j) => j.type === 'suggest_courses' && (j.status === 'queued' || j.status === 'running')));
	onMount(() => {
		const i = setInterval(() => busy && invalidateAll(), 3000);
		return () => clearInterval(i);
	});
	const use = (i: (typeof data.ideas)[number]) => {
		draft = { title: i.title, goal: i.goal, level: i.level, days: i.days, notes: i.rationale, ideaId: i.id };
		document.getElementById('new')?.scrollIntoView({ behavior: 'smooth', block: 'start' });
		setTimeout(() => document.getElementById('f-title')?.focus({ preventScroll: true }), 350);
	};
	const pick = (m: Record<string, string | undefined>) => m.en ?? m.ka ?? '';
	const levels = $derived([...new Set(['beginner', 'intermediate', 'advanced', draft.level].filter(Boolean))]);
	const release: Record<string, string> = { all: 'all days at once', on_complete: 'after previous day', daily: 'one per day' };
	const money = (n: number) => '$' + n.toFixed(n >= 10 ? 2 : 3);
</script>

<svelte:head><title>Admin · Courses</title></svelte:head>

<div class="head">
	<div>
		<h1>Courses <span class="count">{data.courses.length}</span></h1>
		<p class="sub">The AI drafts a plan and writes each day. You review, then publish.</p>
	</div>
	<dl class="spend" aria-label="AI spend">
		<div><dt>Last 30 days</dt><dd>{money(data.cost.month)}</dd></div>
		<div><dt>All time</dt><dd>{money(data.cost.total)}</dd></div>
		<div><dt>AI calls</dt><dd>{data.cost.calls.toLocaleString('en')}</dd></div>
	</dl>
</div>

<Autopilot status={data.autopilot} />

{#if data.courses.length}
	<div class="recheck">
		<p>
			<Icon name="check" size={14} />
			{#if recheckRunning}Re-checking days in the lab…
			{:else if stale}{stale} published day{stale === 1 ? '' : 's'} checked with older lab rules.
			{:else}Every published day passes the current lab rules{flagged ? `, except ${flagged} waiting for a rewrite` : ''}.{/if}
		</p>
		<form method="POST" action="?/recheck" use:enhance>
			<button class="ghost small" disabled={recheckRunning} title="Runs every published day in the lab again. No AI cost.">Re-check all days</button>
		</form>
	</div>
	<ul class="clist">
		{#each data.courses as c (c.id)}
			{@const other = c.primaryLang === 'en' ? 'ka' : 'en'}
			<li class:live={c.published}>
				<span class="cid mono">#{String(c.id).padStart(2, '0')}</span>
				<div class="ct">
					<a class="cname" href="/admin/courses/{c.id}">{pick(c.title)}</a>
					<span class="meta mono">{c.brief.level} · {c.primaryLang}{c.settings.translate ? ` > ${other}` : ''} · {release[c.settings.release] ?? c.settings.release}</span>
				</div>
				<div class="cstate">
					<Status status={c.status} />
					{#if c.stats.busy}<Status status="generating" label="{c.stats.busy} working" />{/if}
					{#if c.stats.review}<Status status="needs_review" label="{c.stats.review} to review" />{/if}
					{#if c.stats.flagged}<Status status="needs_review" label="{c.stats.flagged} re-check failed" />{/if}
				</div>
				<div class="cprog">
					<Ascii value={c.stats.published} max={c.stats.total} width={10} label="{c.stats.published} of {c.stats.total} days published" />
				</div>
				<span class="vis" class:on={c.published}>{#if c.published}<Icon name="check" size={14} /> Live{:else}Hidden{/if}</span>
				<Icon name="arrow-right" size={16} />
			</li>
		{/each}
	</ul>
{:else}
	<div class="empty">
		<Icon name="terminal" size={20} />
		<b>$ ls courses/ <span class="muted">(empty)</span></b>
		<p>Describe a course in the form below, or ask the AI to suggest a few.</p>
	</div>
{/if}

<div class="grid">
	<section class="panel compose" id="new" aria-labelledby="new-h">
		<div class="ph">
			<h2 id="new-h"><Icon name="plus" size={18} /> New course</h2>
			{#if draft.ideaId !== ''}
				<button class="ghost small" type="button" onclick={() => (draft = { title: '', goal: '', level: 'beginner', days: 7, notes: '', ideaId: '' })}><Icon name="x" size={14} /> Clear idea</button>
			{/if}
		</div>
		<form
			method="POST"
			action="?/create"
			class="form"
			use:enhance={() => {
				creating = true;
				return async ({ update }) => {
					await update();
					creating = false;
				};
			}}
		>
			<input type="hidden" name="ideaId" value={draft.ideaId} />
			<label class="field">
				Title
				<input id="f-title" name="title" bind:value={draft.title} required minlength="3" maxlength="120" placeholder="awk: from zero to one-liners" />
				<span class="hint">Learners see this. You can rename it later.</span>
			</label>
			<label class="field">
				Goal
				<textarea name="goal" rows="2" bind:value={draft.goal} required minlength="5" maxlength="600" placeholder="Read and filter log files with awk without looking things up"></textarea>
				<span class="hint">What the learner can do at the end, in one or two sentences.</span>
			</label>

			<fieldset class="field">
				<legend>Level</legend>
				<div class="chips">
					{#each levels as l (l)}
						<label class="chip"><input type="radio" name="level" value={l} bind:group={draft.level} /><span class="box radio" aria-hidden="true"></span>{l}</label>
					{/each}
				</div>
			</fieldset>

			<div class="row3">
				<label class="field">
					Days
					<input name="days" type="number" min="1" max="60" bind:value={draft.days} />
					<span class="hint">1 to 60. You can add or drop days later.</span>
				</label>
				<label class="field">
					Written in
					<select name="primaryLang"><option value="en">English</option><option value="ka">Georgian</option></select>
					<span class="hint">The AI writes in this language first.</span>
				</label>
				<label class="field">
					Release
					<select name="release"><option value="all">All days at once</option><option value="on_complete">After finishing previous</option><option value="daily">One per day</option></select>
					<span class="hint">When learners can open the next day.</span>
				</label>
			</div>

			<fieldset class="field">
				<legend>Options</legend>
				<div class="chips">
					<label class="chip"><input type="checkbox" name="translate" checked /><span class="box" aria-hidden="true"></span>Translate to the other language</label>
				</div>
			</fieldset>

			<fieldset class="field">
				<legend>Prerequisite courses</legend>
				{#if data.courses.length}
					<div class="chips">
						{#each data.courses as c (c.id)}
							<label class="chip"><input type="checkbox" name="prereqs" value={c.id} /><span class="box" aria-hidden="true"></span>{pick(c.title)}</label>
						{/each}
					</div>
				{:else}
					<span class="hint">No other courses yet.</span>
				{/if}
				<span class="hint">Concepts from these courses count as already known.</span>
			</fieldset>

			<label class="field">
				Notes for the AI
				<textarea name="notes" rows="3" bind:value={draft.notes} placeholder="Focus on log analysis. Use realistic web server logs."></textarea>
				<span class="hint">Optional. Tone, focus, examples to use or avoid.</span>
			</label>

			{#if form?.error}<p class="err" role="alert">{form.error}</p>{/if}
			<div class="submit">
				<button class="accent" disabled={creating}><Icon name="spark" size={16} />{creating ? 'Creating...' : 'Create & generate plan'}</button>
				<span class="hint">Starts one AI job that plans the days. Nothing is written until you approve the plan.</span>
			</div>
		</form>
	</section>

	<section class="panel ideas-p" aria-labelledby="ideas-h">
		<div class="ph">
			<h2 id="ideas-h"><Icon name="bulb" size={18} /> Course ideas {#if data.ideas.length}<span class="count">{data.ideas.length}</span>{/if}</h2>
			<form
				method="POST"
				action="?/suggest"
				use:enhance={() => {
					suggesting = true;
					return async ({ update }) => {
						await update();
						suggesting = false;
					};
				}}
			>
				<button class="ghost small" disabled={suggesting || suggestRunning}><Icon name="spark" size={14} />{suggestRunning ? 'Thinking...' : 'Suggest courses'}</button>
			</form>
		</div>
		{#if form?.suggested || suggestRunning}
			<p class="note"><Status status="generating" label="thinking" /> Ideas show up here in about a minute.</p>
		{/if}
		{#if data.ideas.length}
			<ul class="ideas">
				{#each data.ideas as i (i.id)}
					<li class:picked={draft.ideaId === i.id}>
						<div class="it">
							<b>{i.title}</b>
							<span class="mono dim">{i.level} · {i.days} days</span>
						</div>
						<p>{i.goal}</p>
						<div class="acts">
							<button class="small" type="button" onclick={() => use(i)}><Icon name="arrow-left" size={14} />{draft.ideaId === i.id ? 'In the form' : 'Use'}</button>
							<form method="POST" action="?/dismissIdea" use:enhance>
								<input type="hidden" name="id" value={i.id} />
								<button class="ghost small">Dismiss</button>
							</form>
						</div>
					</li>
				{/each}
			</ul>
		{:else if !(form?.suggested || suggestRunning)}
			<div class="empty">
				<Icon name="bulb" size={20} />
				<b>No ideas yet.</b>
				<p>Press Suggest courses. The AI looks at the current catalog and proposes what to teach next. Pick one to fill the form.</p>
			</div>
		{/if}
	</section>
</div>

<div class="sec" id="jobs">
	<h2>Recent jobs <span class="count">{data.jobs.length}</span></h2>
	{#if busy}<Status status="running" label="auto refresh" />{/if}
</div>
<JobList jobs={data.jobs} />

<style>
	.head {
		display: flex;
		justify-content: space-between;
		align-items: flex-end;
		gap: 1.2rem 2rem;
		flex-wrap: wrap;
		margin-bottom: 1.4rem;
	}
	h1 {
		display: flex;
		align-items: center;
		gap: 0.7rem;
		font-size: 1.9rem;
		margin: 0 0 0.3rem;
	}
	h1 .count {
		font-size: 0.8rem;
	}
	.sub {
		margin: 0;
		color: var(--ink-3);
		font-size: 0.92rem;
	}
	.spend {
		display: flex;
		margin: 0;
		border: 1px solid var(--rule);
		border-radius: var(--radius);
		background: var(--card);
	}
	.spend div {
		padding: 0.55rem 0.95rem;
	}
	.spend div + div {
		border-left: 1px solid var(--rule);
	}
	.spend dt {
		font: 500 0.7rem/1.2 var(--mono);
		color: var(--ink-3);
	}
	.spend dd {
		margin: 0.2rem 0 0;
		font: 700 1.02rem/1.1 var(--mono);
		font-variant-numeric: tabular-nums;
	}
	.spend div:first-child dd {
		color: var(--accent-ink);
	}

	/* Course rows */
	.recheck {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 1rem;
		margin: 0 0 0.6rem;
		font: 0.8rem/1.4 var(--mono);
		color: var(--ink-2);
	}
	.recheck p {
		display: flex;
		align-items: center;
		gap: 0.45rem;
		margin: 0;
	}
	.clist {
		list-style: none;
		margin: 0;
		padding: 0;
		border: 1px solid var(--rule);
		border-radius: var(--radius);
		background: var(--card);
		overflow: hidden;
	}
	.clist li {
		position: relative;
		display: grid;
		grid-template-columns: 3rem minmax(0, 1fr) auto 11.5rem 4.5rem 1rem;
		align-items: center;
		gap: 0.6rem 1rem;
		padding: 0.85rem 1rem;
		color: var(--ink-3);
		transition: background 0.15s;
	}
	.clist li + li {
		border-top: 1px solid var(--rule);
	}
	.clist li:hover {
		background: var(--raise);
	}
	.clist li:hover > :global(.icon) {
		color: var(--accent);
		transform: translateX(2px);
	}
	.clist li > :global(.icon) {
		transition: transform 0.15s, color 0.15s;
	}
	.cid {
		color: var(--accent);
		font-weight: 700;
		font-size: 0.9rem;
	}
	.ct {
		display: grid;
		gap: 0.2rem;
		min-width: 0;
	}
	.cname {
		font: 700 1rem/1.3 var(--display);
		color: var(--ink);
		text-decoration: none;
	}
	.cname::after {
		content: '';
		position: absolute;
		inset: 0;
	}
	.cname:focus-visible {
		outline: none;
	}
	.clist li:has(.cname:focus-visible) {
		outline: 2px solid var(--accent);
		outline-offset: -2px;
	}
	.meta {
		font-size: 0.74rem;
	}
	.cstate {
		display: flex;
		gap: 0.35rem;
		flex-wrap: wrap;
		justify-content: flex-end;
	}
	.vis {
		display: inline-flex;
		align-items: center;
		gap: 0.25rem;
		font: 600 0.76rem/1 var(--mono);
	}
	.vis.on {
		color: var(--ok);
	}

	/* Composer + ideas */
	.grid {
		display: grid;
		grid-template-columns: minmax(0, 1.35fr) minmax(0, 1fr);
		gap: 1.25rem;
		margin-top: 2.75rem;
		align-items: start;
	}
	.ph {
		display: flex;
		justify-content: space-between;
		align-items: center;
		flex-wrap: wrap;
		gap: 0.6rem 0.8rem;
		margin-bottom: 1rem;
	}
	.ph button {
		white-space: nowrap;
	}
	.ph h2 {
		white-space: nowrap;
		display: flex;
		align-items: center;
		gap: 0.5rem;
		margin: 0;
	}
	.ph h2 :global(.icon) {
		color: var(--accent);
	}
	.compose {
		scroll-margin-top: 70px;
	}
	.form {
		display: grid;
		gap: 1.05rem;
	}
	fieldset {
		border: 0;
		margin: 0;
		padding: 0;
		min-width: 0;
	}
	legend {
		padding: 0;
		margin-bottom: 0.35rem;
	}
	.row3 {
		display: grid;
		grid-template-columns: 0.7fr 1fr 1.2fr;
		gap: 0.8rem;
	}
	.submit {
		display: flex;
		align-items: center;
		gap: 0.6rem 1rem;
		flex-wrap: wrap;
		padding-top: 1rem;
		border-top: 1px solid var(--rule);
	}
	.submit .hint {
		flex: 1 1 16rem;
	}

	.note {
		display: flex;
		align-items: center;
		gap: 0.6rem;
		margin: 0 0 1rem;
		font-size: 0.85rem;
		color: var(--ink-2);
	}
	.ideas {
		list-style: none;
		margin: 0;
		padding: 0;
		display: grid;
		gap: 0.6rem;
	}
	.ideas li {
		padding: 0.8rem 0.9rem;
		border: 1px solid var(--rule);
		border-radius: var(--radius);
		background: var(--paper-2);
		transition: border-color 0.15s;
	}
	.ideas li:hover {
		border-color: var(--rule-2);
	}
	.ideas li.picked {
		border-color: color-mix(in srgb, var(--accent) 55%, transparent);
	}
	.it {
		display: flex;
		justify-content: space-between;
		align-items: baseline;
		gap: 0.6rem;
		flex-wrap: wrap;
	}
	.it b {
		font-size: 0.95rem;
	}
	.dim {
		color: var(--ink-3);
		font-size: 0.72rem;
	}
	.ideas p {
		margin: 0.3rem 0 0.65rem;
		font-size: 0.86rem;
		color: var(--ink-2);
		line-height: 1.5;
	}
	.acts {
		display: flex;
		gap: 0.4rem;
	}

	@media (max-width: 980px) {
		.grid {
			grid-template-columns: 1fr;
		}
		.clist li {
			grid-template-columns: 2.6rem minmax(0, 1fr) auto 1rem;
		}
		.cstate {
			grid-column: 2;
			justify-content: flex-start;
		}
		.cprog {
			grid-column: 3 / 5;
			grid-row: 2;
		}
		.vis {
			grid-column: 3;
			grid-row: 1;
		}
		.clist li > :global(.icon) {
			grid-column: 4;
			grid-row: 1;
		}
	}
	@media (max-width: 620px) {
		.row3 {
			grid-template-columns: 1fr;
		}
		.spend {
			width: 100%;
		}
		.spend div {
			flex: 1;
		}
		.clist li {
			grid-template-columns: minmax(0, 1fr) auto;
		}
		.cid {
			display: none;
		}
		.ct {
			grid-column: 1;
			grid-row: 1;
		}
		.cstate {
			grid-column: 1 / -1;
			grid-row: 2;
		}
		.cprog {
			grid-column: 1 / -1;
			grid-row: 3;
		}
		.vis {
			grid-column: 2;
			grid-row: 1;
		}
		.clist li > :global(.icon) {
			display: none;
		}
	}
</style>
