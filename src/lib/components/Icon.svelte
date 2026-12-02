<script lang="ts" module>
	// A small authored icon set: 24px grid, 2px round strokes, currentColor.
	const paths = {
		check: 'M5 12.5l4.5 4.5L19 7.5',
		lock: 'M7 11V8a5 5 0 0 1 10 0v3M5.5 11h13v9.5h-13z',
		'arrow-right': 'M5 12h14M13 6l6 6-6 6',
		'arrow-left': 'M19 12H5M11 6l-6 6 6 6',
		play: 'M8 5.5v13l10.5-6.5z',
		terminal: 'M4 5h16v14H4zM7.5 9.5l3 2.5-3 2.5M12.5 15h4',
		'chevron-up': 'M6 15l6-6 6 6',
		'chevron-down': 'M6 9l6 6 6-6',
		book: 'M4 5.5C6.5 4.5 9.5 4.5 12 6c2.5-1.5 5.5-1.5 8-.5V19c-2.5-1-5.5-1-8 .5-2.5-1.5-5.5-1.5-8-.5zM12 6v13.5',
		flask: 'M9.5 4h5M10.5 4v5.5L5.5 18a1.5 1.5 0 0 0 1.3 2.2h10.4a1.5 1.5 0 0 0 1.3-2.2l-5-8.5V4M8 14.5h8',
		quiz: 'M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM9.6 9.3a2.5 2.5 0 0 1 4.8.9c0 1.7-2.4 2.2-2.4 3.8M12 17h.01',
		retry: 'M4.5 12a7.5 7.5 0 1 0 2.2-5.3M4.5 4.5v4h4',
		x: 'M6.5 6.5l11 11M17.5 6.5l-11 11',
		spark: 'M12 3.5l2.2 6.3 6.3 2.2-6.3 2.2L12 20.5l-2.2-6.3L3.5 12l6.3-2.2z',
		bulb: 'M9 18h6M10 21h4M12 3a6 6 0 0 0-3.5 10.9c.6.5 1 1.2 1 2.1h5c0-.9.4-1.6 1-2.1A6 6 0 0 0 12 3z',
		plus: 'M12 5v14M5 12h14',
		external: 'M14 4h6v6M20 4l-9 9M18 14v5.5H4.5V6H10',
		pencil: 'M4 20h4L19 9l-4-4L4 16zM13.5 6.5l4 4',
		stop: 'M6.5 6.5h11v11h-11z',
		code: 'M8.5 7L3.5 12l5 5M15.5 7l5 5-5 5',
		trash: 'M4.5 7h15M9.5 7V4.5h5V7M6.5 7l1 13h9l1-13'
	} as const;
	export type IconName = keyof typeof paths;
</script>

<script lang="ts">
	let { name, size = 18, label }: { name: IconName; size?: number; label?: string } = $props();
</script>

<svg
	class="icon"
	width={size}
	height={size}
	viewBox="0 0 24 24"
	fill={name === 'play' ? 'currentColor' : 'none'}
	stroke="currentColor"
	stroke-width="2"
	stroke-linecap="round"
	stroke-linejoin="round"
	role={label ? 'img' : undefined}
	aria-label={label}
	aria-hidden={label ? undefined : 'true'}><path d={paths[name]} /></svg
>

<style>
	.icon {
		flex: none;
		display: inline-block;
		vertical-align: -0.2em;
	}
</style>
