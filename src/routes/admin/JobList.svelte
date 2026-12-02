<script lang="ts">
	import Icon from '$lib/components/Icon.svelte';
	import Status from './Status.svelte';
	type Job = { id: number; type: string; status: string; log: string[]; error: string | null; cost: number; tokensOut: number; createdAt: Date; payload: Record<string, unknown> };
	let { jobs }: { jobs: Job[] } = $props();
	let open = $state<Record<number, boolean>>({});
	const when = (d: Date) => new Date(d).toISOString().slice(5, 16).replace('T', ' ');
	const args = (p: Record<string, unknown>) =>
		Object.entries(p ?? {})
			.map(([k, v]) => `${k}=${typeof v === 'object' ? JSON.stringify(v) : v}`)
			.join(' ');
	const last = (j: Job) => (j.error ? j.error.split('\n')[0] : (j.log.at(-1) ?? ''));
</script>

{#if !jobs.length}
	<div class="empty">
		<Icon name="terminal" size={20} />
		<b>No jobs yet.</b>
		<p>Jobs appear here when the AI plans, writes or translates something.</p>
	</div>
{:else}
	<div class="table-wrap">
		<table class="admin-table jobs">
			<thead><tr><th>Job</th><th>Status</th><th>Created, UTC</th><th class="r">AI cost</th><th>Last log line</th></tr></thead>
			<tbody>
				{#each jobs as j (j.id)}
					<tr>
						<td>
							<span class="mono id">#{j.id}</span> <span class="mono type">{j.type}</span>
							{#if args(j.payload)}<div class="mono args">{args(j.payload)}</div>{/if}
						</td>
						<td><Status status={j.status} /></td>
						<td class="mono dim">{when(j.createdAt)}</td>
						<td class="mono r">${j.cost.toFixed(4)}<div class="dim">{j.tokensOut.toLocaleString('en')} tok out</div></td>
						<td><div class="logcell">
							<button class="ghost small" aria-expanded={!!open[j.id]} onclick={() => (open[j.id] = !open[j.id])}>
								<Icon name={open[j.id] ? 'chevron-up' : 'chevron-down'} size={14} />Log
							</button>
							<span class="mono line" class:bad={!!j.error} title={last(j)}>{last(j) || 'no output'}</span>
						</div></td>
					</tr>
					{#if open[j.id]}
						<tr class="logrow">
							<td colspan="5"><pre class="joblog">{j.log.join('\n') || '(empty log)'}{j.error ? '\n\n' + j.error : ''}</pre></td>
						</tr>
					{/if}
				{/each}
			</tbody>
		</table>
	</div>
{/if}

<style>
	.jobs {
		min-width: 760px;
	}
	.id {
		color: var(--ink-3);
	}
	.type {
		color: var(--ink);
		font-weight: 600;
	}
	.args {
		color: var(--ink-3);
		font-size: 0.72rem;
		margin-top: 0.2rem;
	}
	.dim {
		color: var(--ink-3);
		font-size: 0.72rem;
	}
	.r {
		text-align: right;
		white-space: nowrap;
	}
	td.mono.dim {
		white-space: nowrap;
	}
	.logcell {
		display: flex;
		align-items: center;
		gap: 0.6rem;
		max-width: 420px;
	}
	.line {
		color: var(--ink-3);
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
		min-width: 0;
	}
	.line.bad {
		color: var(--bad);
	}
	.logrow td {
		padding: 0;
		background: var(--term);
	}
</style>
