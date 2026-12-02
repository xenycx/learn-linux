<script lang="ts">
	import { onMount } from 'svelte';
	import Terminal from '$lib/vm/Terminal.svelte';
	import WorkbookView from '$lib/components/WorkbookView.svelte';
	import { lab } from '$lib/vm/lab.svelte';
	import { t } from '$lib/i18n';
	let { data } = $props();
	const T = $derived(t(data.lang));
	onMount(() => void lab.boot());
</script>

<svelte:head><title>{data.wb.title} · {T.reviewWorkbook}</title></svelte:head>
<div class="split">
	<article class="book">
		<a class="muted" href="/{data.lang}/me">← {T.profile}</a>
		<p class="dayno">{T.reviewWorkbook}</p>
		<h1>{data.wb.title}</h1>
		<p>{data.wb.summary}</p>
		<WorkbookView wb={data.wb} lang={data.lang} keyPrefix="review-{data.id}" signedIn={true} attempts={data.attempts} />
	</article>
	<aside class="lab"><Terminal lang={data.lang} /></aside>
</div>

<style>
	.split {
		display: grid;
		grid-template-columns: 1fr 1fr;
		min-height: calc(100vh - 56px);
	}
	.book {
		padding: 1.6rem 2rem 4rem;
		max-width: 760px;
		justify-self: end;
	}
	.dayno {
		font: 700 0.85rem/1 var(--mono);
		color: var(--accent);
		text-transform: uppercase;
		margin-top: 1.4rem;
	}
	.lab {
		position: sticky;
		top: 56px;
		height: calc(100vh - 56px);
		padding: 0.8rem;
		background: var(--paper-2);
	}
	@media (max-width: 960px) {
		.split {
			grid-template-columns: 1fr;
		}
		.lab {
			height: 45vh;
			bottom: 0;
			top: auto;
		}
	}
</style>
