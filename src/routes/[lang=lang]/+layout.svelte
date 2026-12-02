<script lang="ts">
	import { page } from '$app/state';
	import { onMount } from 'svelte';
	import { invalidateAll } from '$app/navigation';
	import { t } from '$lib/i18n';
	import { mergeGuestIfAny } from '$lib/progress.svelte';
	import { browser } from '$app/environment';
	import { lab } from '$lib/vm/lab.svelte';
	let { data, children } = $props();
	// The lab is the learner's own machine: their login name, a greeting.
	// Set before child pages boot the lab (this runs first).
	const identity = () => {
		const T0 = t(data.lang);
		const first = (data.user?.name || data.user?.username || '').split(/\s+/)[0];
		const username = data.user?.username ?? 'guest';
		return { username, displayName: data.user?.name ?? 'Guest', greeting: [T0.labHello(first, username), T0.labHelloSub] };
	};
	if (browser) lab.setIdentity(identity());
	onMount(async () => {
		if (await mergeGuestIfAny(!!data.user).catch(() => false)) await invalidateAll();
	});
	const T = $derived(t(data.lang));
	const other = $derived(data.lang === 'ka' ? 'en' : 'ka');
	const switchHref = $derived(page.url.pathname.replace(/^\/(ka|en)/, `/${other}`) + page.url.search);
</script>

<header class="top">
	<div class="container bar">
		<a class="brand" href="/{data.lang}"><img class="mark" src="/brand/logo.svg" alt="" width="26" height="26" /><span class="prompt">$</span> {T.siteName}<span class="cursor"></span></a>
		<nav>
			<a href="/{data.lang}" aria-current={page.url.pathname === `/${data.lang}` ? 'page' : undefined}>{T.courses}</a>
			<a href="/{data.lang}/me" aria-current={page.url.pathname.startsWith(`/${data.lang}/me`) ? 'page' : undefined}>{T.profile}</a>
			{#if data.user?.role === 'admin'}<a href="/admin">{T.admin}</a>{/if}
			<a class="lang" href={switchHref} data-sveltekit-reload hreflang={other}>{other === 'ka' ? 'ქართ' : 'EN'}</a>
			{#if data.user}
				<form method="POST" action="/auth/logout"><button class="ghost small" title={data.user.email}>{T.signOut}</button></form>
			{:else}
				<a class="btn small" href="/{data.lang}/login?next={encodeURIComponent(page.url.pathname)}">{T.signIn}</a>
			{/if}
		</nav>
	</div>
</header>

<main>{@render children()}</main>

<footer class="container foot muted">{T.footer}</footer>

<style>
	.top {
		border-bottom: 1px solid var(--rule);
		background: color-mix(in srgb, var(--paper) 86%, transparent);
		position: sticky;
		top: 0;
		z-index: 20;
		backdrop-filter: blur(6px);
	}
	.bar {
		display: flex;
		align-items: center;
		justify-content: space-between;
		height: 56px;
		max-width: none;
	}
	.brand {
		font: 700 1.02rem/1 var(--mono);
		color: var(--ink);
		text-decoration: none;
		display: flex;
		align-items: center;
		gap: 0.45rem;
	}
	.mark {
		width: 26px;
		height: 26px;
		border-radius: 6px;
		margin-right: 0.15rem;
	}
	.prompt {
		color: var(--accent);
	}
	.cursor {
		width: 0.55em;
		height: 1.05em;
		background: var(--accent);
		display: inline-block;
		animation: blink 1.1s steps(1) infinite;
		box-shadow: var(--glow);
	}
	@keyframes blink {
		50% {
			opacity: 0;
		}
	}
	@media (prefers-reduced-motion: reduce) {
		.cursor {
			animation: none;
		}
	}
	nav {
		display: flex;
		align-items: center;
		gap: 1.1rem;
		font-size: 0.92rem;
	}
	nav a {
		color: var(--ink-2);
		text-decoration: none;
	}
	nav a:hover,
	nav a[aria-current='page'] {
		color: var(--ink);
	}
	nav a[aria-current='page'] {
		text-decoration: underline;
		text-decoration-color: var(--accent);
		text-underline-offset: 6px;
	}
	.lang {
		font: 600 0.78rem/1 var(--mono);
		border: 1px solid var(--rule);
		padding: 0.35rem 0.5rem;
		border-radius: 6px;
	}
	nav form {
		margin: 0;
	}
	:global(.small) {
		padding: 0.45rem 0.7rem !important;
		font-size: 0.82rem !important;
	}
	main {
		min-height: calc(100vh - 140px);
	}
	.foot {
		font-size: 0.8rem;
		padding: 2rem 1.25rem 2.5rem;
		border-top: 1px solid var(--rule);
		margin-top: 3rem;
	}
	@media (max-width: 640px) {
		nav a:not(.lang):not(.btn) {
			display: none;
		}
		.brand {
			font-size: 0.9rem;
			white-space: nowrap;
		}
		.cursor {
			display: none;
		}
	}
</style>
