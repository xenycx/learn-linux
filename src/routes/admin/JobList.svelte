<script lang="ts">
	type Job = { id: number; type: string; status: string; log: string[]; error: string | null; cost: number; tokensOut: number; createdAt: Date; payload: Record<string, unknown> };
	let { jobs }: { jobs: Job[] } = $props();
	let open = $state<Record<number, boolean>>({});
	const cls = (s: string) => (s === 'done' ? 'ok' : s === 'failed' ? 'bad' : s === 'running' || s === 'queued' ? 'warn' : '');
</script>

<table class="admin-table">
	<thead><tr><th>#</th><th>Type</th><th>Status</th><th>AI cost</th><th>Last log line</th></tr></thead>
	<tbody>
		{#each jobs as j (j.id)}
			<tr>
				<td class="mono">{j.id}</td>
				<td class="mono">{j.type} <small class="muted">{JSON.stringify(j.payload)}</small></td>
				<td><span class="pill {cls(j.status)}">{j.status}</span></td>
				<td class="mono">${j.cost.toFixed(4)}<br /><small class="muted">{j.tokensOut} out</small></td>
				<td>
					<button class="ghost small" onclick={() => (open[j.id] = !open[j.id])}>{open[j.id] ? 'hide' : 'log'}</button>
					<span class="mono muted">{j.error ? j.error.split('\n')[0] : (j.log.at(-1) ?? '')}</span>
					{#if open[j.id]}<pre class="joblog">{j.log.join('\n')}{j.error ? '\n\n' + j.error : ''}</pre>{/if}
				</td>
			</tr>
		{:else}
			<tr><td colspan="5" class="muted">No jobs.</td></tr>
		{/each}
	</tbody>
</table>

<style>
	.mono {
		font-family: var(--mono);
		font-size: 0.78rem;
	}
</style>
