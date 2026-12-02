<script lang="ts">
	import '$lib/styles/app.css';
	let { children } = $props();
</script>

<svelte:head>
	<link rel="icon" href="/favicon.svg" type="image/svg+xml" />
	<link rel="icon" href="/favicon.ico" sizes="32x32" />
	<link rel="apple-touch-icon" href="/apple-touch-icon.png" />
	<meta name="theme-color" content="#11100e" />
	<meta property="og:image" content="/brand/logo-512.png" />
</svelte:head>

{@render children()}
