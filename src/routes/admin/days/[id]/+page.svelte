<script lang="ts">
	import Icon from '$lib/components/Icon.svelte';
	import Status from '../../Status.svelte';
	let { data } = $props();
	const d = $derived(data.day);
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

<style>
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
