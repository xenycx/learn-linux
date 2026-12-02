<script lang="ts">
	import { t, pick } from '$lib/i18n';
	let { data } = $props();
	const T = $derived(t(data.lang));
</script>

<svelte:head><title>{T.certificate} · {pick(data.title, data.lang)}</title></svelte:head>
<div class="wrap">
	<div class="cert">
		<p class="k">rocky9 ~ $ cat certificate</p>
		<h1>{T.courseComplete}</h1>
		<p class="text">{T.certText(data.name, pick(data.title, data.lang), data.date)}</p>
		<p class="mono">{T.days(data.days)} · {T.siteName}</p>
	</div>
	<button class="ghost" onclick={() => print()}>⎙ Print</button>
</div>

<style>
	.wrap {
		display: grid;
		place-items: center;
		gap: 1rem;
		padding: 3rem 1rem;
	}
	.cert {
		width: min(760px, 100%);
		aspect-ratio: 1.414;
		background: var(--card);
		border: 2px solid var(--ink);
		outline: 8px solid var(--paper-2);
		padding: 3rem;
		display: flex;
		flex-direction: column;
		justify-content: center;
		text-align: center;
	}
	.k,
	.mono {
		font: 500 0.85rem/1 var(--mono);
		color: var(--accent-ink);
	}
	.text {
		font-size: 1.25rem;
		margin: 1.5rem 0;
	}
	@media print {
		:global(header),
		:global(footer),
		button {
			display: none !important;
		}
	}
</style>
