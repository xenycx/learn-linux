<script lang="ts">
	import { page } from '$app/state';
	import Icon from '$lib/components/Icon.svelte';
	let { data, children } = $props();
	const onCourses = $derived(page.url.pathname === '/admin' || page.url.pathname.startsWith('/admin/courses') || page.url.pathname.startsWith('/admin/days'));
</script>

<header class="adm">
	<div class="in bar">
		<a class="brand" href="/admin">
			<img class="mark" src="/brand/logo.svg" alt="" width="24" height="24" />
			<span class="prompt">$</span> sudo admin<span class="cursor" aria-hidden="true"></span>
		</a>
		<nav aria-label="Admin">
			<a href="/admin" aria-current={onCourses ? 'page' : undefined}>Courses</a>
			<a href="/admin#jobs">Jobs</a>
			<a class="site" href="/ka">Site <Icon name="external" size={14} /></a>
			<span class="who" title={data.admin.email}>{data.admin.name || data.admin.email}</span>
		</nav>
	</div>
</header>
<main class="in admin">{@render children()}</main>

<style>
	.adm {
		border-bottom: 1px solid var(--rule);
		background: color-mix(in srgb, var(--paper) 86%, transparent);
		backdrop-filter: blur(6px);
		position: sticky;
		top: 0;
		z-index: 20;
	}
	.in {
		max-width: 1180px;
		margin: 0 auto;
		padding: 0 1.25rem;
	}
	.bar {
		display: flex;
		justify-content: space-between;
		align-items: center;
		gap: 1rem;
		height: 54px;
	}
	.brand {
		display: flex;
		align-items: center;
		gap: 0.45rem;
		font: 700 0.95rem/1 var(--mono);
		color: var(--ink);
		text-decoration: none;
		white-space: nowrap;
	}
	.mark {
		border-radius: 5px;
		margin-right: 0.15rem;
	}
	.prompt {
		color: var(--accent);
	}
	.cursor {
		width: 0.55em;
		height: 1.05em;
		background: var(--accent);
		box-shadow: var(--glow);
		animation: blink 1.1s steps(1) infinite;
	}
	@keyframes blink {
		50% {
			opacity: 0;
		}
	}
	nav {
		display: flex;
		align-items: center;
		gap: 1.1rem;
		font-size: 0.9rem;
	}
	nav a {
		color: var(--ink-2);
		text-decoration: none;
		display: inline-flex;
		align-items: center;
		gap: 0.3rem;
	}
	nav a:hover {
		color: var(--ink);
	}
	nav a[aria-current='page'] {
		color: var(--ink);
		text-decoration: underline;
		text-decoration-color: var(--accent);
		text-underline-offset: 6px;
	}
	.who {
		font: 500 0.75rem/1 var(--mono);
		color: var(--ink-3);
		border: 1px solid var(--rule);
		padding: 0.35rem 0.5rem;
		border-radius: 4px;
		max-width: 16ch;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	main {
		padding-top: 1.75rem;
		padding-bottom: 5rem;
	}
	@media (max-width: 640px) {
		.who,
		.cursor {
			display: none;
		}
		nav {
			gap: 0.9rem;
		}
	}
	@media (prefers-reduced-motion: reduce) {
		.cursor {
			animation: none;
		}
	}

	/* Shared admin vocabulary */
	.admin :global(.small) {
		padding: 0.42rem 0.65rem;
		font-size: 0.8rem;
		gap: 0.35rem;
	}
	.admin :global(.icon-btn) {
		padding: 0.42rem;
	}
	.admin :global(.danger) {
		color: var(--bad);
	}
	.admin :global(button.danger:hover:not(:disabled)) {
		border-color: color-mix(in srgb, var(--bad) 55%, transparent);
		background: var(--bad-soft);
	}
	.admin :global(form) {
		margin: 0;
	}
	.admin :global(.mono) {
		font-family: var(--mono);
		font-size: 0.78rem;
	}
	.admin :global(.crumb) {
		display: inline-flex;
		align-items: center;
		gap: 0.35rem;
		font: 500 0.8rem/1 var(--mono);
		color: var(--ink-3);
		text-decoration: none;
	}
	.admin :global(.crumb:hover) {
		color: var(--ink);
	}
	/* Section heading: title, a count, actions on the right. */
	.admin :global(.sec) {
		display: flex;
		justify-content: space-between;
		align-items: center;
		gap: 0.8rem 1rem;
		flex-wrap: wrap;
		margin: 2.75rem 0 0.9rem;
		padding-bottom: 0.65rem;
		border-bottom: 1px solid var(--rule);
	}
	.admin :global(.sec h2) {
		display: flex;
		align-items: center;
		gap: 0.6rem;
		margin: 0;
		font-size: 1.05rem;
	}
	.admin :global(.count) {
		font: 600 0.72rem/1 var(--mono);
		color: var(--ink-3);
		border: 1px solid var(--rule-2);
		padding: 0.2rem 0.4rem;
		border-radius: 4px;
		letter-spacing: 0;
	}
	.admin :global(.tools) {
		display: flex;
		align-items: center;
		gap: 0.4rem;
		flex-wrap: wrap;
	}
	.admin :global(.panel) {
		background: var(--card);
		border: 1px solid var(--rule);
		border-radius: var(--radius);
		padding: 1.15rem 1.25rem;
	}
	.admin :global(.panel h2) {
		font-size: 1.05rem;
	}
	.admin :global(.err) {
		color: var(--bad);
		font-size: 0.88rem;
	}
	/* Empty state: says what is missing and what to do next. */
	.admin :global(.empty) {
		display: grid;
		grid-template-columns: auto 1fr;
		gap: 0.2rem 0.85rem;
		align-items: start;
		padding: 1.1rem 1.2rem;
		border: 1px dashed var(--rule-2);
		border-radius: var(--radius);
		color: var(--ink-2);
		font-size: 0.9rem;
	}
	.admin :global(.empty > .icon) {
		color: var(--accent);
		grid-row: span 2;
		margin-top: 0.15rem;
	}
	.admin :global(.empty b) {
		font: 700 0.85rem/1.4 var(--mono);
	}
	.admin :global(.empty p) {
		margin: 0;
		color: var(--ink-3);
	}
	/* Fields: label, control, then a short hint. */
	.admin :global(.field) {
		display: grid;
		gap: 0.35rem;
		align-content: start;
		font-size: 0.82rem;
		font-weight: 600;
		color: var(--ink-2);
	}
	.admin :global(.hint) {
		font-weight: 400;
		font-size: 0.76rem;
		color: var(--ink-3);
		line-height: 1.4;
	}
	.admin :global(input),
	.admin :global(select),
	.admin :global(textarea) {
		background: var(--paper-2);
		transition: border-color 0.15s, box-shadow 0.15s;
	}
	.admin :global(textarea) {
		font: 400 0.9rem/1.5 var(--sans);
		resize: vertical;
	}
	.admin :global(input:hover),
	.admin :global(select:hover),
	.admin :global(textarea:hover) {
		border-color: var(--ink-3);
	}
	.admin :global(input:focus),
	.admin :global(select:focus),
	.admin :global(textarea:focus) {
		outline: none;
		border-color: var(--accent);
		box-shadow: 0 0 0 3px color-mix(in srgb, var(--accent) 18%, transparent);
	}
	.admin :global(::placeholder) {
		color: #7d7665;
	}
	/* Toggle chips: real checkboxes or radios, styled. */
	.admin :global(.chips) {
		display: flex;
		flex-wrap: wrap;
		gap: 0.4rem;
	}
	.admin :global(.chip) {
		position: relative;
		display: inline-flex;
		align-items: center;
		gap: 0.4rem;
		padding: 0.42rem 0.65rem;
		border: 1px solid var(--rule-2);
		border-radius: var(--radius);
		background: var(--paper-2);
		color: var(--ink-2);
		font: 500 0.82rem/1.2 var(--sans);
		cursor: pointer;
		user-select: none;
		transition: border-color 0.15s, background 0.15s, color 0.15s;
	}
	.admin :global(.chip input) {
		position: absolute;
		opacity: 0;
		width: 1px;
		height: 1px;
		pointer-events: none;
	}
	.admin :global(.chip .box) {
		font: 700 0.75rem/1 var(--mono);
		color: var(--ink-3);
		white-space: pre;
	}
	.admin :global(.chip .box::before) {
		content: '[ ]';
	}
	.admin :global(.chip:has(input:checked) .box::before) {
		content: '[x]';
	}
	.admin :global(.chip .box.radio::before) {
		content: '( )';
	}
	.admin :global(.chip:has(input:checked) .box.radio::before) {
		content: '(*)';
	}
	.admin :global(.chip:hover) {
		border-color: var(--ink-3);
		color: var(--ink);
	}
	.admin :global(.chip:has(input:checked)) {
		border-color: color-mix(in srgb, var(--accent) 60%, transparent);
		background: var(--accent-soft);
		color: var(--ink);
	}
	.admin :global(.chip:has(input:checked) .box) {
		color: var(--accent);
	}
	.admin :global(.chip:has(input:focus-visible)) {
		outline: 2px solid var(--accent);
		outline-offset: 2px;
	}
	/* Tables */
	.admin :global(.table-wrap) {
		overflow-x: auto;
		border: 1px solid var(--rule);
		border-radius: var(--radius);
		background: var(--card);
	}
	.admin :global(.admin-table) {
		width: 100%;
		border-collapse: collapse;
		font-size: 0.88rem;
		font-variant-numeric: tabular-nums;
	}
	.admin :global(.admin-table th) {
		text-align: left;
		font: 600 0.72rem/1 var(--mono);
		color: var(--ink-3);
		padding: 0.7rem 0.8rem;
		background: var(--paper-2);
		border-bottom: 1px solid var(--rule);
		white-space: nowrap;
	}
	.admin :global(.admin-table td) {
		padding: 0.65rem 0.8rem;
		border-bottom: 1px solid var(--rule);
		vertical-align: top;
	}
	.admin :global(.admin-table tbody tr:last-child > td) {
		border-bottom: 0;
	}
	/* A terminal window for logs and JSON. */
	.admin :global(.tty) {
		background: var(--term);
		border: 1px solid var(--rule-2);
		border-radius: var(--radius);
		overflow: hidden;
	}
	.admin :global(.tty-bar) {
		display: flex;
		align-items: center;
		gap: 0.55rem;
		padding: 0.5rem 0.75rem;
		background: #161513;
		border-bottom: 1px solid var(--rule);
		font: 500 0.74rem/1.2 var(--mono);
		color: var(--ink-3);
	}
	.admin :global(.tty-bar .grow) {
		flex: 1;
		min-width: 0;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.admin :global(.tty pre),
	.admin :global(.joblog) {
		margin: 0;
		border: 0;
		border-radius: 0;
		background: var(--term);
		padding: 0.8rem 1rem;
		font-size: 0.76rem;
		line-height: 1.6;
		white-space: pre-wrap;
		word-break: break-word;
		color: #d9d3c3;
	}
	.admin :global(.joblog) {
		max-height: 340px;
		overflow: auto;
	}
</style>
