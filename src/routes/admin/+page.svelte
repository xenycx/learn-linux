<script lang="ts">
	import { enhance } from '$app/forms';
	import { invalidateAll } from '$app/navigation';
	import { onMount } from 'svelte';
	import JobList from './JobList.svelte';
	let { data, form } = $props();
	let draft = $state({ title: '', goal: '', level: 'beginner', days: 7, notes: '', ideaId: '' as string | number });
	const busy = $derived(data.jobs.some((j) => j.status === 'queued' || j.status === 'running'));
	onMount(() => {
		const i = setInterval(() => busy && invalidateAll(), 3000);
		return () => clearInterval(i);
	});
	const use = (i: (typeof data.ideas)[number]) => {
		draft = { title: i.title, goal: i.goal, level: i.level, days: i.days, notes: i.rationale, ideaId: i.id };
		document.getElementById('new')?.scrollIntoView({ behavior: 'smooth' });
	};
	const pick = (m: Record<string, string | undefined>) => m.en ?? m.ka ?? '';
</script>

<svelte:head><title>Admin · Courses</title></svelte:head>

<div class="top">
	<h1>Courses</h1>
	<p class="mono muted">AI spend: ${data.cost.total.toFixed(3)} total · ${data.cost.month.toFixed(3)} last 30 days · {data.cost.calls} calls</p>
</div>

<table class="admin-table">
	<thead><tr><th>#</th><th>Course</th><th>Status</th><th>Days</th><th>Visible</th></tr></thead>
	<tbody>
		{#each data.courses as c (c.id)}
			<tr>
				<td class="mono">{c.id}</td>
				<td><a href="/admin/courses/{c.id}"><b>{pick(c.title)}</b></a><br /><small class="muted">{c.brief.level} · {c.primaryLang}{c.settings.translate ? ' → ' + (c.primaryLang === 'en' ? 'ka' : 'en') : ''} · release: {c.settings.release}</small></td>
				<td><span class="pill">{c.status}</span>{#if c.stats.busy}<span class="pill warn">working…</span>{/if}{#if c.stats.review}<span class="pill bad">{c.stats.review} need review</span>{/if}</td>
				<td class="mono">{c.stats.published}/{c.stats.total}</td>
				<td>{c.published ? '✓ published' : '—'}</td>
			</tr>
		{:else}
			<tr><td colspan="5" class="muted">No courses yet — create one below or ask the AI for ideas.</td></tr>
		{/each}
	</tbody>
</table>

<div class="grid">
	<section class="panel" id="new">
		<h2>New course</h2>
		<form method="POST" action="?/create" use:enhance class="form">
			<input type="hidden" name="ideaId" value={draft.ideaId} />
			<label>Title <input name="title" bind:value={draft.title} required placeholder="awk: from zero to one-liners" /></label>
			<label>Goal <textarea name="goal" rows="2" bind:value={draft.goal} required placeholder="What the learner can do after the course"></textarea></label>
			<div class="row3">
				<label>Level
					<select name="level" bind:value={draft.level}><option>beginner</option><option>intermediate</option><option>advanced</option></select>
				</label>
				<label>Days <input name="days" type="number" min="1" max="60" bind:value={draft.days} /></label>
				<label>Written in
					<select name="primaryLang"><option value="en">English</option><option value="ka">Georgian</option></select>
				</label>
			</div>
			<div class="row3">
				<label>Release
					<select name="release"><option value="all">All days at once</option><option value="on_complete">After finishing previous</option><option value="daily">One per day</option></select>
				</label>
				<label class="check"><input type="checkbox" name="translate" checked /> Translate to the other language</label>
			</div>
			<label>Prerequisite courses (their concepts count as known)
				<select name="prereqs" multiple size="3">
					{#each data.courses as c (c.id)}<option value={c.id}>{pick(c.title)}</option>{/each}
				</select>
			</label>
			<label>Notes for the AI <textarea name="notes" rows="3" bind:value={draft.notes} placeholder="Focus on log analysis; use realistic web server logs…"></textarea></label>
			{#if form?.error}<p class="err">{form.error}</p>{/if}
			<button class="accent">Create & generate plan</button>
		</form>
	</section>

	<section class="panel">
		<div class="hd">
			<h2>Course ideas</h2>
			<form method="POST" action="?/suggest" use:enhance><button class="ghost small">✦ Suggest courses</button></form>
		</div>
		{#if form?.suggested}<p class="muted">The AI is thinking — ideas appear here in a minute.</p>{/if}
		<ul class="ideas">
			{#each data.ideas as i (i.id)}
				<li>
					<b>{i.title}</b> <span class="pill">{i.level} · {i.days}d</span>
					<p class="muted">{i.goal}</p>
					<div class="acts">
						<button class="ghost small" onclick={() => use(i)}>Use</button>
						<form method="POST" action="?/dismissIdea" use:enhance><input type="hidden" name="id" value={i.id} /><button class="ghost small">Dismiss</button></form>
					</div>
				</li>
			{:else}
				<li class="muted">No ideas yet.</li>
			{/each}
		</ul>
	</section>
</div>

<h2 id="jobs" class="jobs-h">Recent jobs</h2>
<JobList jobs={data.jobs} />

<style>
	.top {
		display: flex;
		justify-content: space-between;
		align-items: baseline;
		flex-wrap: wrap;
	}
	.mono {
		font-family: var(--mono);
		font-size: 0.8rem;
	}
	.grid {
		display: grid;
		grid-template-columns: 1.2fr 1fr;
		gap: 1.2rem;
		margin-top: 2rem;
	}
	.form {
		display: grid;
		gap: 0.8rem;
	}
	.row3 {
		display: grid;
		grid-template-columns: repeat(3, 1fr);
		gap: 0.7rem;
	}
	.check {
		display: flex;
		align-items: center;
		gap: 0.5rem;
		font-weight: 500;
	}
	.check input {
		width: auto;
	}
	.err {
		color: var(--bad);
	}
	.hd {
		display: flex;
		justify-content: space-between;
		align-items: center;
	}
	.hd form {
		margin: 0;
	}
	.ideas {
		list-style: none;
		padding: 0;
		display: grid;
		gap: 0.9rem;
	}
	.ideas p {
		margin: 0.2rem 0;
		font-size: 0.88rem;
	}
	.acts {
		display: flex;
		gap: 0.4rem;
	}
	.acts form {
		margin: 0;
	}
	.jobs-h {
		margin-top: 2.5rem;
	}
	.pill {
		margin-left: 0.3rem;
	}
	@media (max-width: 900px) {
		.grid {
			grid-template-columns: 1fr;
		}
	}
</style>
