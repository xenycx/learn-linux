<script lang="ts">
	import { enhance } from '$app/forms';
	import { invalidateAll } from '$app/navigation';
	import { onMount, tick } from 'svelte';
	import Ascii from '$lib/components/Ascii.svelte';
	import Icon from '$lib/components/Icon.svelte';
	import JobList from '../../JobList.svelte';
	import Status from '../../Status.svelte';
	let { data, form } = $props();
	const c = $derived(data.course);
	const working = ['queued', 'generating', 'verifying', 'translating'];
	const busy = $derived(data.bank?.status === 'queued' || data.bank?.status === 'writing' || data.jobs.some((j) => j.status === 'queued' || j.status === 'running') || data.days.some((d) => working.includes(d.status)) || c.status === 'planning');
	onMount(() => {
		const i = setInterval(() => busy && invalidateAll(), 3000);
		return () => clearInterval(i);
	});
	let editing = $state<number | null>(null);
	const keep = () => async ({ update }: { update: (o?: { reset?: boolean }) => Promise<void> }) => update({ reset: false });
	const running = $derived(data.jobs.find((j) => j.status === 'running'));
	const queued = $derived(data.jobs.filter((j) => j.status === 'queued').length);
	const published = $derived(data.days.filter((d) => d.status === 'published').length);
	const review = $derived(data.days.filter((d) => d.status === 'needs_review' || d.status === 'failed').length);
	const bankBusy = $derived(data.bank?.status === 'queued' || data.bank?.status === 'writing');
	const flagged = $derived(data.days.filter((d) => d.flagged).length);
	const inFlight = $derived(data.days.filter((d) => working.includes(d.status)).length);
	const lang: Record<string, string> = { en: 'English', ka: 'Georgian' };
	const release: Record<string, string> = { all: 'all days at once', on_complete: 'after previous day', daily: 'one per day' };
	const title = $derived(c.title.en ?? c.title.ka ?? '');

	// Keep the live log scrolled to the newest line.
	let logEl = $state<HTMLPreElement>();
	$effect(() => {
		void running?.log.length;
		tick().then(() => logEl && (logEl.scrollTop = logEl.scrollHeight));
	});
</script>

<svelte:head><title>Admin · {title}</title></svelte:head>

<a href="/admin" class="crumb"><Icon name="arrow-left" size={14} /> Courses</a>

<div class="head">
	<div class="ht">
		<h1>{title}</h1>
		{#if c.title.ka && c.title.en}<p class="alt" lang="ka">{c.title.ka}</p>{/if}
		<div class="facts">
			<Status status={c.status} />
			<span class="vis" class:on={c.published}>{#if c.published}<Icon name="check" size={14} /> Live on site{:else}Hidden from learners{/if}</span>
			<span class="mono dim">/{c.slug}</span>
			<span class="mono dim">{c.brief.level} · {c.brief.days} days asked · {lang[c.primaryLang] ?? c.primaryLang}{c.settings.translate ? ' + translation' : ''} · {release[c.settings.release] ?? c.settings.release}</span>
		</div>
	</div>
	<div class="tools">
		<a class="btn ghost" href="/{c.primaryLang}/c/{c.slug}" target="_blank" rel="noopener">Preview <Icon name="external" size={14} /></a>
		<form method="POST" action="?/publish" use:enhance={keep}>
			<input type="hidden" name="on" value={c.published ? '0' : '1'} />
			<button class={c.published ? 'ghost' : 'accent'}>{c.published ? 'Unpublish' : 'Publish course'}</button>
		</form>
	</div>
</div>

{#if running}
	<section class="tty live" aria-label="Running job">
		<div class="tty-bar">
			<Status status="running" />
			<span class="grow">job #{running.id} · {running.type}</span>
			<span>{queued ? `${queued} queued · ` : ''}refreshes every 3s</span>
		</div>
		<pre bind:this={logEl} aria-live="polite">{running.log.slice(-40).join('\n')}{'\n'}<span class="p">$</span> <span class="cur"></span></pre>
	</section>
{:else if busy}
	<div class="waiting">
		<Status status="queued" label={c.status === 'planning' ? 'planning' : 'queued'} />
		<span>{c.status === 'planning' ? 'The AI is planning the course. Days appear here when it is done.' : 'Work is queued. It starts when the worker is free.'}</span>
	</div>
{/if}

<section aria-labelledby="plan-h">
	<div class="sec">
		<h2 id="plan-h">Plan <span class="count">{data.days.length} days</span></h2>
		<div class="tools">
			<form method="POST" action="?/addDay" use:enhance={keep}><button class="ghost small"><Icon name="plus" size={14} />Day</button></form>
			<form method="POST" action="?/replan" use:enhance={keep}>
				<button class="ghost small" disabled={busy} onclick={(e) => data.days.some((d) => d.langs.length) && !confirm('Re-planning replaces every day, including written workbooks. Continue?') && e.preventDefault()}><Icon name="retry" size={14} />Re-plan</button>
			</form>
			<form method="POST" action="?/recheck" use:enhance={keep}><button class="ghost small" disabled={busy || !published} title="Runs every published day in the lab again. No AI cost."><Icon name="check" size={13} />Re-check days</button></form>
			<form method="POST" action="?/generateNext" use:enhance={keep}><button class="ghost small" disabled={busy}><Icon name="play" size={12} />Write next day</button></form>
			<form method="POST" action="?/approve" use:enhance={keep}><button class="accent small" disabled={busy || !data.days.length}><Icon name="spark" size={14} />Approve & write all</button></form>
			{#if busy}<form method="POST" action="?/cancelJobs" use:enhance={keep}><button class="ghost small danger"><Icon name="stop" size={14} />Stop</button></form>{/if}
		</div>
	</div>

	{#if data.days.length}
		<div class="summary">
			<Ascii value={published} max={data.days.length} width={16} label="{published} of {data.days.length} days published" />
			<span class="mono dim">published</span>
			{#if inFlight}<Status status="generating" label="{inFlight} in progress" />{/if}
			{#if review}<Status status="needs_review" label="{review} to review" />{/if}
			{#if flagged}<Status status="needs_review" label="{flagged} re-check failed" />{/if}
		</div>
	{/if}
	{#if form?.message}<p class="err" role="alert">{form.message}</p>{/if}

	{#if data.days.length}
		<ol class="days">
			{#each data.days as d (d.id)}
				<li class:open={editing === d.id}>
					<div class="dh">
						<span class="n">{String(d.day).padStart(2, '0')}</span>
						<div class="t">
							<div class="tl">
								<b>{d.plan.title}</b>
								<Status status={d.status} />
								{#if d.flagged}<Status status="needs_review" label="re-check failed" />{:else if d.stale}<Status status="queued" label="old rules" />{/if}
								{#if d.plan.lab === 'concept'}<span class="tag">concept, no lab</span>{/if}
								{#if d.langs.length}<span class="tag">{d.langs.join(' + ')} · v{d.version}</span>{/if}
							</div>
							{#if d.plan.concepts_introduced.length || d.plan.concepts_reinforced.length}
								<p class="concepts mono">
									{#if d.plan.concepts_introduced.length}<span><i>new</i> {d.plan.concepts_introduced.map((x) => x.id).join(', ')}</span>{/if}
									{#if d.plan.concepts_reinforced.length}<span><i>again</i> {d.plan.concepts_reinforced.join(', ')}</span>{/if}
								</p>
							{/if}
							{#if d.note}<p class="dnote"><Icon name="pencil" size={12} /> {d.note}</p>{/if}
							{#if d.failures.length}
								<ul class="fails">
									{#each d.failures as f, i (i)}<li class="mono"><Icon name="x" size={12} /> {f}</li>{/each}
								</ul>
							{/if}
						</div>
						<div class="dacts">
							{#if d.langs.length}
								<a class="btn ghost small" href="/{d.langs[0]}/c/{c.slug}/day/{d.day}" target="_blank" rel="noopener">Open <Icon name="external" size={13} /></a>
								<a class="btn ghost small" href="/admin/days/{d.id}"><Icon name="code" size={14} />JSON</a>
							{/if}
							<button class="small" class:ghost={editing !== d.id} aria-expanded={editing === d.id} onclick={() => (editing = editing === d.id ? null : d.id)}><Icon name="pencil" size={13} />Edit</button>
							<span class="move">
								<form method="POST" action="?/move" use:enhance={keep}><input type="hidden" name="id" value={d.id} /><input type="hidden" name="dir" value="-1" /><button class="ghost small icon-btn" title="Move up" aria-label="Move day {d.day} up" disabled={d.day === data.days[0].day}><Icon name="chevron-up" size={14} /></button></form>
								<form method="POST" action="?/move" use:enhance={keep}><input type="hidden" name="id" value={d.id} /><input type="hidden" name="dir" value="1" /><button class="ghost small icon-btn" title="Move down" aria-label="Move day {d.day} down" disabled={d.day === data.days.at(-1)?.day}><Icon name="chevron-down" size={14} /></button></form>
							</span>
						</div>
					</div>
					{#if editing === d.id}
						<form method="POST" action="?/saveDay" use:enhance={keep} class="edit">
							<input type="hidden" name="id" value={d.id} />
							<label class="field">Title <input name="title" value={d.plan.title} /></label>
							<label class="field">Objectives <textarea name="objectives" rows="3">{d.plan.objectives.join('\n')}</textarea><span class="hint">One per line.</span></label>
							<div class="two">
								<label class="field">New concepts <input class="code" name="introduced" value={d.plan.concepts_introduced.map((x) => x.id).join(', ')} /><span class="hint">Concept ids, comma separated.</span></label>
								<label class="field">Reinforced concepts <input class="code" name="reinforced" value={d.plan.concepts_reinforced.join(', ')} /><span class="hint">Ids from earlier days to practice again.</span></label>
							</div>
							<div class="two">
								<label class="field">Lab <select name="lab" value={d.plan.lab}><option value="terminal">terminal</option><option value="concept">concept (no lab)</option></select></label>
								<label class="field">Note for the AI <input name="note" value={d.note ?? ''} placeholder="More examples with pipes" /><span class="hint">Used the next time this day is written.</span></label>
							</div>
							<div class="erow">
								<button class="small">Save plan</button>
								<button class="ghost small" formaction="?/regenerate" disabled={busy}><Icon name="spark" size={13} />Save note & rewrite this day</button>
								{#if d.langs.length}<button class="ghost small" formaction="?/translate">Re-translate</button>{/if}
								{#if d.status === 'needs_review'}<button class="ghost small" formaction="?/setStatus" name="status" value="published"><Icon name="check" size={13} />Publish anyway</button>{/if}
								{#if d.status === 'published'}<button class="ghost small" formaction="?/setStatus" name="status" value="needs_review">Hide</button>{/if}
								<button class="ghost small danger end" formaction="?/deleteDay" onclick={(e) => !confirm('Delete this day?') && e.preventDefault()}><Icon name="trash" size={13} />Delete day</button>
							</div>
						</form>
					{/if}
				</li>
			{/each}
		</ol>
	{:else if c.status !== 'planning'}
		<div class="empty">
			<Icon name="book" size={20} />
			<b>No days in the plan.</b>
			<p>Press Re-plan to let the AI draft one from the goal below, or add days by hand with + Day.</p>
		</div>
	{/if}
</section>

<section aria-labelledby="pt-h">
	<div class="sec">
		<h2 id="pt-h">Placement test {#if data.bank?.version}<span class="count">v{data.bank.version}</span>{/if}</h2>
		<div class="tools">
			<form method="POST" action="?/placement" use:enhance={keep}>
				<button class="{data.bank?.version ? 'ghost' : 'accent'} small" disabled={bankBusy || !published}><Icon name="spark" size={14} />{data.bank?.version ? 'Rewrite placement test' : 'Write placement test'}</button>
			</form>
		</div>
	</div>
	<div class="panel bank">
		<div class="summary">
			{#if !data.bank}
				<Status status="planned" label="none" />
				<span class="dim">No placement test yet. {published ? 'The autopilot writes one, or press the button.' : 'Publish a day first.'}</span>
			{:else}
				<Status status={data.bank.status === 'ready' ? 'published' : data.bank.status === 'writing' ? 'generating' : data.bank.status} label={data.bank.status} />
				{#if data.bank.version}
					<span class="mono dim">{data.bank.quizzes.length} questions · {data.bank.tasks.length} task{data.bank.tasks.length === 1 ? '' : 's'} · {data.bank.langs.join(' + ')}</span>
				{/if}
				<span class="mono dim">updated {data.bank.updatedAt.slice(0, 16).replace('T', ' ')}</span>
			{/if}
		</div>
		{#if data.bank?.error}<p class="err">{data.bank.error}</p>{/if}
		{#if data.bank?.version}
			<details>
				<summary>Show the items</summary>
				<ol class="items">
					{#each data.bank.quizzes as q (q.id)}<li><b>{q.question}</b> <span class="mono ok">{q.answer}</span></li>{/each}
					{#each data.bank.tasks as t (t.id)}<li class="task"><span class="tag">task</span> {t.task}</li>{/each}
				</ol>
			</details>
		{/if}
	</div>
</section>

<section aria-labelledby="set-h">
	<div class="sec"><h2 id="set-h">Settings</h2></div>
	<form method="POST" action="?/settings" use:enhance={keep} class="panel sform">
		<div class="two">
			<label class="field">Title, English <input name="title_en" value={c.title.en ?? ''} /></label>
			<label class="field">Title, Georgian <input name="title_ka" lang="ka" value={c.title.ka ?? ''} /></label>
			<label class="field">Summary, English <textarea name="summary_en" rows="2">{c.summary.en ?? ''}</textarea></label>
			<label class="field">Summary, Georgian <textarea name="summary_ka" lang="ka" rows="2">{c.summary.ka ?? ''}</textarea></label>
		</div>
		<div class="two">
			<label class="field">Goal <textarea name="goal" rows="2">{c.brief.goal}</textarea></label>
			<label class="field">Notes for the AI <textarea name="notes" rows="2">{c.brief.notes}</textarea></label>
		</div>
		<div class="four">
			<label class="field">Level <input name="level" value={c.brief.level} /></label>
			<label class="field">Days <input name="days" type="number" value={c.brief.days} /><span class="hint">Used by Re-plan.</span></label>
			<label class="field">Release <select name="release" value={c.settings.release}><option value="all">all at once</option><option value="on_complete">after previous</option><option value="daily">one per day</option></select></label>
			<label class="field">Catalog position <input name="position" type="number" value={c.position} /><span class="hint">Lower comes first.</span></label>
		</div>
		<div class="two">
			<fieldset class="field">
				<legend>Options</legend>
				<div class="chips"><label class="chip"><input type="checkbox" name="translate" checked={c.settings.translate} /><span class="box" aria-hidden="true"></span>Translate each day to the other language</label></div>
			</fieldset>
			<fieldset class="field">
				<legend>Prerequisite courses</legend>
				{#if data.courses.length}
					<div class="chips">
						{#each data.courses as o (o.id)}
							<label class="chip"><input type="checkbox" name="prereqs" value={o.id} checked={c.prereqCourseIds.includes(o.id)} /><span class="box" aria-hidden="true"></span>{o.title.en ?? o.title.ka}</label>
						{/each}
					</div>
				{:else}
					<span class="hint">No other courses yet.</span>
				{/if}
			</fieldset>
		</div>
		<div class="sfoot">
			<button class="accent">Save settings</button>
			<button class="ghost danger" formaction="?/delete" onclick={(e) => !confirm('Delete the whole course?') && e.preventDefault()}><Icon name="trash" size={14} />Delete course</button>
		</div>
	</form>
</section>

<div class="sec"><h2>Jobs <span class="count">{data.jobs.length}</span></h2></div>
<JobList jobs={data.jobs} />

<style>
	.head {
		display: flex;
		justify-content: space-between;
		gap: 1rem 2rem;
		align-items: flex-start;
		flex-wrap: wrap;
		margin-top: 0.9rem;
	}
	.ht {
		min-width: 0;
		flex: 1 1 28rem;
	}
	h1 {
		font-size: 1.9rem;
		margin: 0 0 0.2rem;
	}
	.alt {
		margin: 0 0 0.3rem;
		color: var(--ink-2);
	}
	.facts {
		display: flex;
		align-items: center;
		gap: 0.5rem 0.9rem;
		flex-wrap: wrap;
		margin-top: 0.55rem;
	}
	.dim {
		color: var(--ink-3);
	}
	.vis {
		display: inline-flex;
		align-items: center;
		gap: 0.25rem;
		font: 600 0.76rem/1 var(--mono);
		color: var(--ink-3);
	}
	.vis.on {
		color: var(--ok);
	}

	/* Live job */
	.live {
		margin-top: 1.5rem;
		border-color: color-mix(in srgb, var(--accent) 45%, var(--rule-2));
		box-shadow: 0 18px 40px -28px #000;
	}
	.live pre {
		max-height: 300px;
		overflow: auto;
	}
	.p {
		color: var(--ok);
	}
	.cur {
		display: inline-block;
		width: 0.55em;
		height: 1.05em;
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
	.waiting {
		display: flex;
		align-items: center;
		gap: 0.7rem;
		margin-top: 1.5rem;
		padding: 0.75rem 1rem;
		border: 1px dashed var(--rule-2);
		border-radius: var(--radius);
		font-size: 0.88rem;
		color: var(--ink-2);
	}

	/* Plan */
	.summary {
		display: flex;
		align-items: center;
		gap: 0.6rem;
		flex-wrap: wrap;
		margin-bottom: 0.9rem;
	}
	.days {
		list-style: none;
		padding: 0;
		margin: 0;
		border: 1px solid var(--rule);
		border-radius: var(--radius);
		background: var(--card);
	}
	.days > li {
		padding: 0.85rem 1rem;
	}
	.days > li + li {
		border-top: 1px solid var(--rule);
	}
	.days > li.open {
		background: var(--raise);
	}
	.dh {
		display: grid;
		grid-template-columns: 2.4rem minmax(0, 1fr) auto;
		gap: 0.9rem;
		align-items: start;
	}
	.n {
		font: 800 1.15rem/1.4 var(--mono);
		color: var(--accent);
	}
	.tl {
		display: flex;
		align-items: center;
		gap: 0.45rem 0.6rem;
		flex-wrap: wrap;
	}
	.tl b {
		font-size: 0.98rem;
		line-height: 1.4;
	}
	.tag {
		font: 500 0.72rem/1 var(--mono);
		color: var(--ink-3);
		border: 1px solid var(--rule);
		padding: 0.28rem 0.4rem;
		border-radius: 4px;
	}
	.concepts {
		display: flex;
		flex-wrap: wrap;
		gap: 0.15rem 1rem;
		margin: 0.4rem 0 0;
		color: var(--ink-2);
		font-size: 0.74rem;
		line-height: 1.5;
	}
	.concepts i {
		font-style: normal;
		color: var(--ink-3);
		margin-right: 0.2rem;
	}
	.concepts i::after {
		content: ':';
	}
	.dnote {
		display: flex;
		align-items: center;
		gap: 0.35rem;
		margin: 0.35rem 0 0;
		font-size: 0.82rem;
		color: var(--accent-ink);
	}
	.fails {
		list-style: none;
		margin: 0.5rem 0 0;
		padding: 0.5rem 0.7rem;
		background: var(--bad-soft);
		border: 1px solid color-mix(in srgb, var(--bad) 25%, transparent);
		border-radius: var(--radius);
		display: grid;
		gap: 0.25rem;
	}
	.fails li {
		color: var(--bad);
		font-size: 0.74rem;
		line-height: 1.45;
	}
	.dacts {
		display: flex;
		gap: 0.35rem;
		align-items: center;
		flex-wrap: wrap;
		justify-content: flex-end;
	}
	.move {
		display: inline-flex;
		gap: 0.2rem;
		margin-left: 0.2rem;
	}
	.edit {
		display: grid;
		gap: 0.85rem;
		margin: 0.9rem 0 0.2rem 3.3rem;
		padding: 1rem 1.1rem;
		background: var(--paper-2);
		border: 1px solid var(--rule-2);
		border-radius: var(--radius);
	}
	.code {
		font-family: var(--mono);
		font-size: 0.82rem;
	}
	.erow {
		display: flex;
		gap: 0.4rem;
		flex-wrap: wrap;
		align-items: center;
		padding-top: 0.8rem;
		border-top: 1px solid var(--rule);
	}
	.end {
		margin-left: auto;
	}

	/* Placement test */
	.bank {
		display: grid;
		gap: 0.6rem;
	}
	.bank .summary {
		margin: 0;
	}
	.bank summary {
		cursor: pointer;
		font-size: 0.85rem;
		color: var(--ink-2);
	}
	.items {
		margin: 0.6rem 0 0;
		padding-left: 1.4rem;
		display: grid;
		gap: 0.45rem;
		font-size: 0.88rem;
	}
	.items .ok {
		color: var(--ok);
		font-size: 0.78rem;
		margin-left: 0.4rem;
	}
	.items .task {
		white-space: pre-wrap;
	}

	/* Settings */
	.sform {
		display: grid;
		gap: 1rem;
	}
	.two {
		display: grid;
		grid-template-columns: 1fr 1fr;
		gap: 0.85rem;
	}
	.four {
		display: grid;
		grid-template-columns: repeat(4, 1fr);
		gap: 0.85rem;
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
	.sfoot {
		display: flex;
		justify-content: space-between;
		gap: 0.6rem;
		flex-wrap: wrap;
		padding-top: 1rem;
		border-top: 1px solid var(--rule);
	}

	@media (max-width: 860px) {
		.dh {
			grid-template-columns: 2rem minmax(0, 1fr);
		}
		.dacts {
			grid-column: 2;
			justify-content: flex-start;
		}
		.edit {
			margin-left: 0;
		}
		.four {
			grid-template-columns: 1fr 1fr;
		}
	}
	@media (max-width: 620px) {
		.two {
			grid-template-columns: 1fr;
		}
		.end {
			margin-left: 0;
		}
		.dacts {
			grid-column: 1 / -1;
		}
	}
</style>
