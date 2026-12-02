<script lang="ts">
	import { enhance } from '$app/forms';
	import { invalidateAll } from '$app/navigation';
	import { onMount } from 'svelte';
	import JobList from '../../JobList.svelte';
	let { data, form } = $props();
	const c = $derived(data.course);
	const busy = $derived(data.jobs.some((j) => j.status === 'queued' || j.status === 'running') || data.days.some((d) => ['queued', 'generating', 'verifying', 'translating'].includes(d.status)) || c.status === 'planning');
	onMount(() => {
		const i = setInterval(() => busy && invalidateAll(), 3000);
		return () => clearInterval(i);
	});
	let editing = $state<number | null>(null);
	const cls = (s: string) => (s === 'published' ? 'ok' : s === 'needs_review' || s === 'failed' ? 'bad' : s === 'planned' ? '' : 'warn');
	const keep = () => async ({ update }: { update: (o?: { reset?: boolean }) => Promise<void> }) => update({ reset: false });
	const running = $derived(data.jobs.find((j) => j.status === 'running'));
</script>

<svelte:head><title>Admin · {c.title.en ?? c.title.ka}</title></svelte:head>

<a href="/admin" class="muted">← Courses</a>
<div class="head">
	<div>
		<h1>{c.title.en ?? c.title.ka}</h1>
		{#if c.title.ka && c.title.en}<p class="muted">{c.title.ka}</p>{/if}
		<p class="mono muted">/{c.slug} · status: <b>{c.status}</b> · {c.brief.level} · {c.brief.days} days planned · written in {c.primaryLang}</p>
	</div>
	<div class="acts">
		<a class="btn ghost" href="/{c.primaryLang}/c/{c.slug}" target="_blank">Preview ↗</a>
		<form method="POST" action="?/publish" use:enhance={keep}>
			<input type="hidden" name="on" value={c.published ? '0' : '1'} />
			<button class={c.published ? 'ghost' : 'accent'}>{c.published ? 'Unpublish' : 'Publish course'}</button>
		</form>
	</div>
</div>

{#if running}
	<div class="live panel">
		<b>Working:</b> job #{running.id} {running.type}
		<pre class="joblog">{running.log.slice(-14).join('\n')}</pre>
	</div>
{/if}

<section class="plan">
	<div class="ph">
		<h2>Plan <small class="muted mono">{data.days.length} days</small></h2>
		<div class="acts">
			<form method="POST" action="?/replan" use:enhance={keep}><button class="ghost small" disabled={busy} onclick={(e) => data.days.some((d) => d.langs.length) && !confirm('Re-planning replaces every day, including written workbooks. Continue?') && e.preventDefault()}>↻ Re-plan</button></form>
			<form method="POST" action="?/addDay" use:enhance={keep}><button class="ghost small">+ Day</button></form>
			<form method="POST" action="?/generateNext" use:enhance={keep}><button class="ghost small" disabled={busy}>Write next day</button></form>
			<form method="POST" action="?/approve" use:enhance={keep}><button class="accent small" disabled={busy || !data.days.length}>Approve & write all</button></form>
			{#if busy}<form method="POST" action="?/cancelJobs" use:enhance={keep}><button class="ghost small">Stop</button></form>{/if}
		</div>
	</div>
	{#if form?.message}<p class="err">{form.message}</p>{/if}
	{#if c.status === 'planning'}<p class="muted">The AI is planning the course…</p>{/if}

	<ol class="days">
		{#each data.days as d (d.id)}
			<li>
				<div class="dh">
					<span class="n">{String(d.day).padStart(2, '0')}</span>
					<div class="t">
						<b>{d.plan.title}</b>
						<span class="pill {cls(d.status)}">{d.status}</span>
						{#if d.plan.lab === 'concept'}<span class="pill">concept</span>{/if}
						{#if d.langs.length}<span class="mono muted">{d.langs.join('+')} v{d.version}</span>{/if}
						<p class="mono concepts">+ {d.plan.concepts_introduced.map((x) => x.id).join(', ')}{d.plan.concepts_reinforced.length ? ` · ↺ ${d.plan.concepts_reinforced.join(', ')}` : ''}</p>
						{#each d.failures as f, i (i)}<p class="err small">✗ {f}</p>{/each}
					</div>
					<div class="dacts">
						{#if d.langs.length}<a class="btn ghost small" href="/{d.langs[0]}/c/{c.slug}/day/{d.day}" target="_blank">Open</a><a class="btn ghost small" href="/admin/days/{d.id}">JSON</a>{/if}
						<button class="ghost small" onclick={() => (editing = editing === d.id ? null : d.id)}>Edit</button>
						<form method="POST" action="?/move" use:enhance={keep}><input type="hidden" name="id" value={d.id} /><input type="hidden" name="dir" value="-1" /><button class="ghost small" title="Up">↑</button></form>
						<form method="POST" action="?/move" use:enhance={keep}><input type="hidden" name="id" value={d.id} /><input type="hidden" name="dir" value="1" /><button class="ghost small" title="Down">↓</button></form>
					</div>
				</div>
				{#if editing === d.id}
					<form method="POST" action="?/saveDay" use:enhance={keep} class="edit">
						<input type="hidden" name="id" value={d.id} />
						<label>Title <input name="title" value={d.plan.title} /></label>
						<label>Objectives (one per line) <textarea name="objectives" rows="3">{d.plan.objectives.join('\n')}</textarea></label>
						<div class="two">
							<label>New concepts (ids) <input name="introduced" value={d.plan.concepts_introduced.map((x) => x.id).join(', ')} /></label>
							<label>Reinforced (ids) <input name="reinforced" value={d.plan.concepts_reinforced.join(', ')} /></label>
						</div>
						<div class="two">
							<label>Lab <select name="lab" value={d.plan.lab}><option value="terminal">terminal</option><option value="concept">concept (no lab)</option></select></label>
							<label>Note for the AI (next write) <input name="note" value={d.note ?? ''} placeholder="More examples with pipes…" /></label>
						</div>
						<div class="row">
							<button class="small">Save plan</button>
							<button class="ghost small" formaction="?/regenerate" disabled={busy}>Save note & rewrite this day</button>
							{#if d.langs.length}<button class="ghost small" formaction="?/translate">Re-translate</button>{/if}
							{#if d.status === 'needs_review'}<button class="ghost small" formaction="?/setStatus" name="status" value="published">Publish anyway</button>{/if}
							{#if d.status === 'published'}<button class="ghost small" formaction="?/setStatus" name="status" value="needs_review">Hide</button>{/if}
							<button class="ghost small danger" formaction="?/deleteDay" onclick={(e) => !confirm('Delete this day?') && e.preventDefault()}>Delete day</button>
						</div>
					</form>
				{/if}
			</li>
		{/each}
	</ol>
</section>

<section class="panel settings">
	<h2>Settings</h2>
	<form method="POST" action="?/settings" use:enhance={keep} class="sform">
		<div class="two">
			<label>Title (English) <input name="title_en" value={c.title.en ?? ''} /></label>
			<label>Title (Georgian) <input name="title_ka" value={c.title.ka ?? ''} /></label>
			<label>Summary (English) <textarea name="summary_en" rows="2">{c.summary.en ?? ''}</textarea></label>
			<label>Summary (Georgian) <textarea name="summary_ka" rows="2">{c.summary.ka ?? ''}</textarea></label>
		</div>
		<label>Goal <textarea name="goal" rows="2">{c.brief.goal}</textarea></label>
		<label>Notes for the AI <textarea name="notes" rows="2">{c.brief.notes}</textarea></label>
		<div class="four">
			<label>Level <input name="level" value={c.brief.level} /></label>
			<label>Days (for re-plan) <input name="days" type="number" value={c.brief.days} /></label>
			<label>Release <select name="release" value={c.settings.release}><option value="all">all at once</option><option value="on_complete">after previous</option><option value="daily">one per day</option></select></label>
			<label>Catalog position <input name="position" type="number" value={c.position} /></label>
		</div>
		<label class="check"><input type="checkbox" name="translate" checked={c.settings.translate} /> Translate each day to the other language</label>
		<label>Prerequisite courses
			<select name="prereqs" multiple size="3">
				{#each data.courses as o (o.id)}<option value={o.id} selected={c.prereqCourseIds.includes(o.id)}>{o.title.en ?? o.title.ka}</option>{/each}
			</select>
		</label>
		<div class="row">
			<button>Save settings</button>
			<button class="ghost danger" formaction="?/delete" onclick={(e) => !confirm('Delete the whole course?') && e.preventDefault()}>Delete course</button>
		</div>
	</form>
</section>

<h2 class="jh">Jobs</h2>
<JobList jobs={data.jobs} />

<style>
	.head {
		display: flex;
		justify-content: space-between;
		gap: 1rem;
		align-items: flex-start;
		margin-top: 0.6rem;
	}
	.acts,
	.row,
	.dacts {
		display: flex;
		gap: 0.4rem;
		flex-wrap: wrap;
		align-items: center;
	}
	.acts form,
	.dacts form {
		margin: 0;
	}
	.mono {
		font-family: var(--mono);
		font-size: 0.78rem;
	}
	.live {
		margin: 1rem 0;
		border-color: var(--accent);
	}
	.ph {
		display: flex;
		justify-content: space-between;
		align-items: center;
		margin-top: 1.5rem;
	}
	.days {
		list-style: none;
		padding: 0;
		margin: 0;
	}
	.days li {
		border-bottom: 1px solid var(--rule);
		padding: 0.7rem 0;
	}
	.dh {
		display: grid;
		grid-template-columns: 44px 1fr auto;
		gap: 0.8rem;
	}
	.n {
		font: 700 1.1rem var(--mono);
		color: var(--accent);
	}
	.t .pill {
		margin-left: 0.3rem;
	}
	.concepts {
		margin: 0.25rem 0 0;
		color: var(--ink-3);
	}
	.edit {
		display: grid;
		gap: 0.6rem;
		margin: 0.8rem 0 0.4rem 52px;
		padding: 1rem;
		background: var(--paper-2);
		border-radius: 8px;
	}
	.two {
		display: grid;
		grid-template-columns: 1fr 1fr;
		gap: 0.6rem;
	}
	.four {
		display: grid;
		grid-template-columns: repeat(4, 1fr);
		gap: 0.6rem;
	}
	.err {
		color: var(--bad);
	}
	.small {
		font-size: 0.8rem;
		margin: 0.15rem 0;
	}
	.danger {
		color: var(--bad) !important;
	}
	.settings {
		margin-top: 2.5rem;
	}
	.sform {
		display: grid;
		gap: 0.7rem;
	}
	.check {
		display: flex;
		gap: 0.5rem;
		align-items: center;
		font-weight: 500;
	}
	.check input {
		width: auto;
	}
	.jh {
		margin-top: 2.5rem;
	}
</style>
