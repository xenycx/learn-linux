<script lang="ts">
	// Progress drawn the terminal way: [####----] 3/8
	let { value, max, width = 8, label, count = true }: { value: number; max: number; width?: number; label?: string; count?: boolean } = $props();
	const on = $derived(max ? Math.round((Math.min(value, max) / max) * width) : 0);
</script>

<span class="ascii" class:ok={max > 0 && value >= max} role="img" aria-label={label ?? `${value} / ${max}`}
	><span aria-hidden="true">[<span class="on">{'#'.repeat(on)}</span>{'-'.repeat(width - on)}]{#if count}&nbsp;{value}/{max}{/if}</span></span
>
