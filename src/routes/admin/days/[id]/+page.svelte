<script lang="ts">
	import Icon from '$lib/components/Icon.svelte';
	import Status from '../../Status.svelte';
	import Editor from './Editor.svelte';
	import { enhance } from '$app/forms';
	import type { Workbook } from '$lib/workbook';
	let { data, form } = $props();
	let tab = $state<'edit' | 'history' | 'json'>('edit');
	const primary = $derived((data.course.primaryLang === 'ka' ? 'ka' : 'en') as 'en' | 'ka');

	const d = $derived(data.day);
	const hasWb = $derived(!!d.workbook && !!(d.workbook as Record<string, unknown>)[primary]);
	const f = $derived(form as { restored?: number; message?: string } | null);
	const langs = $derived(Object.keys(d.workbook ?? {}));
	let picked = $state('');
	const lang = $derived(langs.includes(picked) ? picked : (langs[0] ?? 'en'));
	const ver = $derived(d.verification as { ok?: boolean; failures?: unknown[] } | null);
	const fails = $derived(ver?.failures?.length ?? 0);
	const json = (v: unknown) => JSON.stringify(v, null, 2);
	let copied = $state('');
	const copy = async (key: string, v: unknown) => {
		await navigator.clipboard.writeText(json(v));
		copied = key;
		setTimeout(() => copied === key && (copied = ''), 1500);
	};
</script>

<svelte:head><title>Admin · Day {d.day}</title></svelte:head>

{#snippet block(key: string, file: string, value: unknown)}
	<section class="tty">
		<div class="tty-bar">
			<Icon name="code" size={14} />
			<span class="grow">{file}</span>
			<button class="ghost small" onclick={() => copy(key, value)}>{#if copied === key}<Icon name="check" size={13} />Copied{:else}Copy{/if}</button>
		</div>
		<pre>{value == null ? 'null' : json(value)}</pre>
	</section>
{/snippet}

<a class="crumb" href="/admin/courses/{d.courseId}"><Icon name="arrow-left" size={14} /> Course</a>
<h1><span class="n">Day {String(d.day).padStart(2, '0')}</span> {d.plan.title}</h1>
<div class="facts">
	<Status status={d.status} />
	{#if ver}
		<Status status={ver.ok ? 'done' : 'failed'} label={ver.ok ? 'verified' : `${fails} check${fails === 1 ? '' : 's'} failed`} />
	{:else}
		<span class="mono dim">not verified yet</span>
	{/if}
	<span class="mono dim">v{d.version}</span>
</div>

<div class="tabs" role="tablist">
	<button role="tab" aria-selected={tab === 'edit'} class="small" class:ghost={tab !== 'edit'} onclick={() => (tab = 'edit')}><Icon name="pencil" size={13} /> Edit</button>
	<button role="tab" aria-selected={tab === 'history'} class="small" class:ghost={tab !== 'history'} onclick={() => (tab = 'history')}>History <span class="mono dim">{data.versions.length}</span></button>
	<button role="tab" aria-selected={tab === 'json'} class="small" class:ghost={tab !== 'json'} onclick={() => (tab = 'json')}><Icon name="code" size={13} /> JSON</button>
</div>

{#if tab === 'edit'}
	{#if hasWb}
		{#key d.version}
			<Editor workbooks={d.workbook as Record<string, Workbook>} {primary} busy={data.busy} previewHref="/{primary}/c/{data.course.slug}/day/{d.day}" />
		{/key}
	{:else}
		<div class="empty">
			<Icon name="book" size={20} />
			<b>Not written yet.</b>
			<p>Use Write next day or Approve & write all on the course page.</p>
		</div>
	{/if}
{:else if tab === 'history'}
	{#if f?.restored !== undefined}<p class="ok-msg">Restored version {f.restored}.</p>{/if}
	{#if f?.message}<p class="bad-msg">{f.message}</p>{/if}
	{#if data.versions.length}
		<table class="admin-table">
			<thead><tr><th>Version</th><th>Replaced by</th><th>When (UTC)</th><th></th></tr></thead>
			<tbody>
				{#each data.versions as v (v.id)}
					<tr>
						<td class="mono">v{v.version}</td>
						<td>{v.source === 'manual' ? 'your edit' : v.source === 'ai' ? 'AI rewrite' : 'a restore'}</td>
						<td class="mono dim">{new Date(v.createdAt).toISOString().slice(0, 16).replace('T', ' ')}</td>
						<td>
							<form method="POST" action="?/restore" use:enhance>
								<input type="hidden" name="versionId" value={v.id} />
								<button class="ghost small" disabled={data.busy} onclick={(e) => !confirm(`Restore v${v.version}? The current version is kept in history.`) && e.preventDefault()}>Restore</button>
							</form>
						</td>
					</tr>
				{/each}
			</tbody>
		</table>
	{:else}
		<div class="empty"><b>No earlier versions yet.</b><p>Every save and every AI rewrite keeps the old version here.</p></div>
	{/if}
{:else}
<div class="sec"><h2>Verification</h2></div>
{@render block('ver', 'verification.json', d.verification)}

<div class="sec">
	<h2>Workbook</h2>
	{#if langs.length}
		<div class="seg" role="tablist" aria-label="Workbook language">
			{#each langs as l (l)}
				<button role="tab" aria-selected={lang === l} class="small" class:ghost={lang !== l} onclick={() => (picked = l)}>{l}</button>
			{/each}
		</div>
	{/if}
</div>
{#if langs.length}
	{@render block('wb', `workbook.${lang}.json`, d.workbook?.[lang])}
{:else}
	<div class="empty">
		<Icon name="book" size={20} />
		<b>Not written yet.</b>
		<p>Use Write next day or Approve & write all on the course page.</p>
	</div>
{/if}

<div class="sec"><h2>Plan</h2></div>
{@render block('plan', 'plan.json', d.plan)}
{/if}

<style>
	.tabs {
		display: flex;
		gap: 0.35rem;
		margin: 1.1rem 0 0.4rem;
	}
	.ok-msg {
		color: var(--ok);
	}
	.bad-msg {
		color: var(--bad);
	}
	h1 {
		font-size: 1.7rem;
		margin: 0.9rem 0 0.5rem;
	}
	.n {
		color: var(--accent);
		margin-right: 0.3rem;
	}
	.facts {
		display: flex;
		align-items: center;
		gap: 0.5rem 0.9rem;
		flex-wrap: wrap;
	}
	.dim {
		color: var(--ink-3);
	}
	.seg {
		display: inline-flex;
		gap: 0.3rem;
	}
	.seg button {
		font-family: var(--mono);
		text-transform: uppercase;
	}
	.tty pre {
		max-height: 600px;
		overflow: auto;
	}
</style>
