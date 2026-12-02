<script lang="ts">
	// Autopilot panel: on/off, budget, schedule and limits, plus what it did lately.
	// Takes the status from the admin page load (data.autopilot).
	import { enhance } from '$app/forms';
	import type { AutopilotStatus } from '$lib/server/autopilot';

	let { status }: { status: AutopilotStatus } = $props();

	let now = $state(Date.now());
	$effect(() => {
		const t = setInterval(() => (now = Date.now()), 20_000);
		return () => clearInterval(t);
	});

	let saving = $state(false);
	let running = $state(false);
	let saved = $state(false);
	let error = $state('');
	let ran = $state<string[] | null>(null);

	const s = $derived(status.settings);
	const budget = $derived(s.dailyBudgetUsd);
	const pct = $derived(budget > 0 ? Math.min(100, (status.spent24h / budget) * 100) : 100);
	const over = $derived(status.spent24h >= budget);
	const money = (n: number) => `$${n.toFixed(2)}`;

	function ago(iso: string | null) {
		if (!iso) return 'never';
		const d = Math.round((now - Date.parse(iso)) / 60_000);
		if (d < 1) return 'just now';
		if (d < 60) return `${d} min ago`;
		if (d < 48 * 60) return `${Math.round(d / 60)} h ago`;
		return `${Math.round(d / 1440)} d ago`;
	}
	function until(iso: string | null) {
		if (!iso) return 'off';
		const d = Math.round((Date.parse(iso) - now) / 60_000);
		return d <= 0 ? 'within a minute' : `in ${d} min`;
	}
	const time = (iso: string) => new Date(iso).toLocaleString(undefined, { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' });
</script>

<section class="ap" aria-labelledby="ap-title">
	<header>
		<div class="title">
			<h2 id="ap-title">Autopilot</h2>
			<span class="state" class:on={status.enabled}><i aria-hidden="true"></i>{status.enabled ? 'On' : 'Off'}</span>
			{#if status.forcedByEnv}<span class="muted note">on by AUTOPILOT=1</span>{/if}
		</div>
		<div class="acts">
			{#if !status.forcedByEnv}
				<form method="POST" action="?/autopilotToggle" use:enhance>
					<input type="hidden" name="on" value={status.enabled ? '0' : '1'} />
					<button class={status.enabled ? 'ghost' : 'accent'}>{status.enabled ? 'Turn off' : 'Turn on'}</button>
				</form>
			{/if}
			<form
				method="POST"
				action="?/autopilotRunNow"
				use:enhance={() => {
					running = true;
					ran = null;
					return async ({ result, update }) => {
						running = false;
						if (result.type === 'success') ran = (result.data?.autopilotRan as string[]) ?? [];
						await update({ reset: false });
					};
				}}
			>
				<button class="ghost" disabled={running} title="Run one step now, even when the autopilot is off">{running ? 'Running...' : 'Run one step now'}</button>
			</form>
		</div>
	</header>

	<p class="muted lead">Creates, plans, writes and publishes courses on its own. One step every {s.tickMinutes} min, within the daily budget.</p>

	{#if ran}
		<ul class="ran" aria-live="polite">
			{#each ran as line, i (i)}<li>{line}</li>{/each}
		</ul>
	{/if}

	<div class="grid">
		<div class="stat budget" class:over>
			<span class="k">Spent in 24 h</span>
			<span class="v">{money(status.spent24h)} <small>of {money(budget)}</small></span>
			<span class="bar" role="meter" aria-valuemin="0" aria-valuemax={budget} aria-valuenow={status.spent24h} aria-label="Budget used"><span style:width="{pct}%"></span></span>
		</div>
		<div class="stat">
			<span class="k">Next step</span>
			<span class="v">{until(status.nextTickAt)}</span>
			<span class="sub">last {ago(status.lastTickAt)}</span>
		</div>
		<div class="stat">
			<span class="k">Courses</span>
			<span class="v">{status.counts.courses} <small>of {s.maxCourses}</small></span>
			<span class="sub">{status.counts.published} published, {status.counts.active} in progress</span>
		</div>
		<div class="stat">
			<span class="k">Queue</span>
			<span class="v">{status.counts.busyJobs} <small>job{status.counts.busyJobs === 1 ? '' : 's'}</small></span>
			<span class="sub">{status.counts.ideas} idea{status.counts.ideas === 1 ? '' : 's'} in stock, {status.counts.publishedDays} days live</span>
		</div>
	</div>

	<details class="cfg">
		<summary>Settings</summary>
		<form
			method="POST"
			action="?/autopilotSave"
			use:enhance={() => {
				saving = true;
				saved = false;
				error = '';
				return async ({ result, update }) => {
					saving = false;
					if (result.type === 'failure') error = String(result.data?.autopilotError ?? 'Could not save');
					else if (result.type === 'success') saved = true;
					await update({ reset: false });
				};
			}}
		>
			<div class="fields">
				<label>Daily budget (USD)<input name="dailyBudgetUsd" type="number" min="0" step="0.05" value={s.dailyBudgetUsd} required /></label>
				<label>Step every (min)<input name="tickMinutes" type="number" min="1" max="1440" value={s.tickMinutes} required /></label>
				<label>Max courses<input name="maxCourses" type="number" min="0" value={s.maxCourses} required /></label>
				<label>Days per course, min<input name="minDays" type="number" min="1" max="60" value={s.minDays} required /></label>
				<label>Days per course, max<input name="maxDays" type="number" min="1" max="60" value={s.maxDays} required /></label>
				<label
					>Write in
					<select name="primaryLang" value={s.primaryLang}>
						<option value="en">English</option>
						<option value="ka">Georgian</option>
					</select>
				</label>
				<label
					>Release
					<select name="release" value={s.release}>
						<option value="all">All days at once</option>
						<option value="on_complete">Next day after finishing one</option>
						<option value="daily">One day per calendar day</option>
					</select>
				</label>
			</div>
			<div class="checks">
				<label class="check"><input type="checkbox" name="enabled" checked={s.enabled} /> On</label>
				<label class="check"><input type="checkbox" name="translate" checked={s.translate} /> Translate (en and ka)</label>
				<label class="check"><input type="checkbox" name="autoPublish" checked={s.autoPublish} /> Publish a course when its first day is ready</label>
			</div>
			<div class="save">
				<button class="accent" disabled={saving}>{saving ? 'Saving...' : 'Save'}</button>
				{#if saved}<span class="ok">Saved</span>{/if}
				{#if error}<span class="err">{error}</span>{/if}
			</div>
			<p class="muted help">A 7 day course costs about $0.15 to $0.35. Failed days get one retry. Days that still fail stay hidden for review.</p>
		</form>
	</details>

	<h3>Activity</h3>
	{#if status.log.length}
		<ol class="log">
			{#each status.log as l (l.id)}
				<li class="k-{l.kind}">
					<time datetime={l.at}>{time(l.at)}</time>
					<span class="tag">{l.kind}</span>
					<span class="msg">
						{#if l.courseId}<a href="/admin/courses/{l.courseId}">{l.message}</a>{:else}{l.message}{/if}
						{#if l.count > 1}<span class="muted"> x{l.count}</span>{/if}
					</span>
				</li>
			{/each}
		</ol>
	{:else}
		<p class="muted">Nothing yet. Turn it on or run one step.</p>
	{/if}
</section>

<style>
	.ap {
		background: var(--card);
		border: 1px solid var(--rule);
		border-radius: var(--radius);
		padding: 1.1rem 1.2rem 1.2rem;
		display: grid;
		gap: 0.9rem;
	}
	header {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: 0.75rem;
	}
	.title {
		display: flex;
		align-items: center;
		gap: 0.7rem;
		flex-wrap: wrap;
	}
	h2 {
		margin: 0;
	}
	h3 {
		margin: 0.3rem 0 0;
		font-size: 0.8rem;
		text-transform: uppercase;
		letter-spacing: 0.08em;
		color: var(--ink-3);
	}
	.acts {
		display: flex;
		gap: 0.5rem;
		flex-wrap: wrap;
	}
	.acts form {
		margin: 0;
	}
	.state {
		display: inline-flex;
		align-items: center;
		gap: 0.4rem;
		font: 600 0.7rem/1 var(--mono);
		text-transform: uppercase;
		letter-spacing: 0.06em;
		padding: 0.3rem 0.5rem;
		border-radius: 4px;
		border: 1px solid var(--rule-2);
		color: var(--ink-3);
	}
	.state i {
		width: 6px;
		height: 6px;
		border-radius: 1px;
		border: 1px solid currentColor;
	}
	.state.on {
		color: var(--accent-ink);
		background: var(--accent-soft);
		border-color: color-mix(in srgb, var(--accent) 45%, transparent);
	}
	.state.on i {
		background: currentColor;
		box-shadow: var(--glow);
	}
	.note {
		font: 0.75rem var(--mono);
	}
	.lead {
		margin: 0;
		font-size: 0.9rem;
	}
	.ran {
		margin: 0;
		padding: 0.6rem 0.8rem 0.6rem 1.8rem;
		background: var(--term);
		border: 1px solid var(--rule);
		border-radius: var(--radius);
		font: 0.8rem/1.5 var(--mono);
		color: var(--ink-2);
	}
	.ran li::marker {
		content: '> ';
		color: var(--accent);
	}
	.grid {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(170px, 1fr));
		gap: 0.6rem;
	}
	.stat {
		display: grid;
		gap: 0.25rem;
		align-content: start;
		background: var(--paper-2);
		border: 1px solid var(--rule);
		border-radius: var(--radius);
		padding: 0.7rem 0.8rem;
	}
	.k {
		font: 600 0.68rem/1 var(--mono);
		text-transform: uppercase;
		letter-spacing: 0.08em;
		color: var(--ink-3);
	}
	.v {
		font: 700 1.25rem/1.2 var(--mono);
		color: var(--ink);
		font-variant-numeric: tabular-nums;
	}
	.v small {
		font-size: 0.75rem;
		font-weight: 500;
		color: var(--ink-3);
	}
	.sub {
		font-size: 0.78rem;
		color: var(--ink-3);
	}
	.bar {
		display: block;
		height: 6px;
		background: var(--raise);
		border-radius: 3px;
		overflow: hidden;
		margin-top: 0.2rem;
	}
	.bar span {
		display: block;
		height: 100%;
		background: var(--accent);
	}
	.budget.over .v {
		color: var(--bad);
	}
	.budget.over .bar span {
		background: var(--bad);
	}
	.cfg {
		border: 1px solid var(--rule);
		border-radius: var(--radius);
		padding: 0.2rem 0.8rem;
	}
	.cfg[open] {
		padding-bottom: 0.9rem;
	}
	summary {
		cursor: pointer;
		font: 600 0.8rem/2.4 var(--mono);
		text-transform: uppercase;
		letter-spacing: 0.08em;
		color: var(--ink-2);
	}
	summary:hover {
		color: var(--accent-ink);
	}
	.fields {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(150px, 1fr));
		gap: 0.7rem;
		margin-top: 0.4rem;
	}
	.checks {
		display: flex;
		flex-wrap: wrap;
		gap: 0.4rem 1.2rem;
		margin-top: 0.8rem;
	}
	.check {
		display: inline-flex;
		align-items: center;
		gap: 0.45rem;
		font-weight: 500;
		color: var(--ink);
		cursor: pointer;
	}
	.check input {
		width: auto;
		margin: 0;
	}
	.save {
		display: flex;
		align-items: center;
		gap: 0.8rem;
		margin-top: 0.9rem;
	}
	.ok {
		color: var(--ok);
		font: 600 0.8rem var(--mono);
	}
	.err {
		color: var(--bad);
		font-size: 0.85rem;
	}
	.help {
		margin: 0.7rem 0 0;
		font-size: 0.8rem;
	}
	.log {
		list-style: none;
		margin: 0;
		padding: 0;
		max-height: 22rem;
		overflow-y: auto;
		border-top: 1px solid var(--rule);
	}
	.log li {
		display: grid;
		grid-template-columns: 7.5rem 5.5rem 1fr;
		gap: 0.6rem;
		align-items: baseline;
		padding: 0.4rem 0;
		border-bottom: 1px solid var(--rule);
		font-size: 0.85rem;
	}
	time {
		font: 0.75rem var(--mono);
		color: var(--ink-3);
		font-variant-numeric: tabular-nums;
	}
	.tag {
		font: 600 0.66rem/1 var(--mono);
		text-transform: uppercase;
		letter-spacing: 0.06em;
		color: var(--ink-3);
	}
	.msg {
		color: var(--ink-2);
		overflow-wrap: anywhere;
	}
	.msg a {
		color: var(--ink);
	}
	.k-create .tag,
	.k-publish .tag {
		color: var(--ok);
	}
	.k-plan .tag,
	.k-generate .tag,
	.k-retry .tag,
	.k-suggest .tag {
		color: var(--accent-ink);
	}
	.k-error .tag,
	.k-error .msg {
		color: var(--bad);
	}
	@media (max-width: 560px) {
		.log li {
			grid-template-columns: 1fr auto;
		}
		.log .msg {
			grid-column: 1 / -1;
		}
	}
</style>
