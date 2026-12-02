<script lang="ts">
	import WorkbookView from '$lib/components/WorkbookView.svelte';
	let { data } = $props();
</script>

<WorkbookView wb={data.wb} part="learn" lang={data.lang} keyPrefix={String(data.day.id)} signedIn={!!data.user} />
