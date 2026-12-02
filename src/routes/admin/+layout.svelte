<script lang="ts">
	let { children } = $props();
</script>

<header class="adm">
	<div class="in">
		<a class="brand" href="/admin"><span>$</span> sudo admin</a>
		<nav><a href="/admin">Courses</a><a href="/admin#jobs">Jobs</a><a href="/ka">Site ↗</a></nav>
	</div>
</header>
<main class="in">{@render children()}</main>

<style>
	.adm {
		background: var(--ink);
		color: var(--paper);
	}
	.in {
		max-width: 1180px;
		margin: 0 auto;
		padding: 0 1.25rem;
	}
	.adm .in {
		display: flex;
		justify-content: space-between;
		align-items: center;
		height: 52px;
	}
	.brand {
		font: 700 0.95rem var(--mono);
		color: var(--paper);
		text-decoration: none;
	}
	.brand span {
		color: var(--accent);
	}
	nav {
		display: flex;
		gap: 1.2rem;
		font-size: 0.88rem;
	}
	nav a {
		color: #cfc9bb;
		text-decoration: none;
	}
	main {
		padding-top: 1.8rem;
		padding-bottom: 4rem;
	}
	:global(.admin-table) {
		width: 100%;
		border-collapse: collapse;
		font-size: 0.9rem;
	}
	:global(.admin-table th) {
		text-align: left;
		font: 700 0.7rem/1 var(--mono);
		text-transform: uppercase;
		letter-spacing: 0.08em;
		color: var(--ink-3);
		padding: 0.5rem;
		border-bottom: 2px solid var(--ink);
	}
	:global(.admin-table td) {
		padding: 0.55rem 0.5rem;
		border-bottom: 1px solid var(--rule);
		vertical-align: top;
	}
	:global(.panel) {
		background: var(--card);
		border: 1px solid var(--rule);
		border-radius: var(--radius);
		padding: 1.1rem 1.2rem;
	}
	:global(.joblog) {
		max-height: 340px;
		overflow: auto;
		font-size: 0.78rem;
		white-space: pre-wrap;
	}
</style>
