<script lang="ts">
	import { page } from '$app/state';
	import { t } from '$lib/i18n';
	let { data } = $props();
	const T = $derived(t(data.lang));
	const next = $derived(page.url.searchParams.get('next') ?? `/${data.lang}`);
	const q = $derived(`?next=${encodeURIComponent(next)}`);
</script>

<svelte:head><title>{T.signIn} · {T.siteName}</title></svelte:head>
<div class="container box">
	<h1>{T.signIn}</h1>
	<p class="muted">{T.signInWhy}</p>
	<div class="buttons">
		{#if !data.providers.github && !data.providers.google && !data.providers.dev}<p class="muted">{T.noProviders}</p>{/if}
		{#if data.providers.github}<a class="btn" href="/auth/github{q}" data-sveltekit-reload>{T.signInWith('GitHub')}</a>{/if}
		{#if data.providers.google}<a class="btn ghost" href="/auth/google{q}" data-sveltekit-reload>{T.signInWith('Google')}</a>{/if}
		{#if data.providers.dev}
			<form method="POST" action="/auth/dev{q}"><button class="accent">{T.devLogin}</button></form>
		{/if}
	</div>
</div>

<style>
	.box {
		max-width: 520px;
		padding-top: 4rem;
	}
	.buttons {
		display: grid;
		gap: 0.6rem;
		margin-top: 1.5rem;
	}
	.buttons .btn,
	.buttons button {
		justify-content: center;
		width: 100%;
	}
	form {
		margin: 0;
	}
</style>
