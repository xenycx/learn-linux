<script lang="ts">
	import { Marked } from 'marked';
	let { src }: { src: string } = $props();
	const esc = (s: string) => s.replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c]!);
	// AI-written text: raw HTML is shown as text, never rendered.
	const md = new Marked({ gfm: true, breaks: false, renderer: { html: (t) => esc(t.text) } });
	const html = $derived(md.parse(src ?? '', { async: false }) as string);
</script>

<div class="md">{@html html}</div>

<style>
	.md {
		overflow-wrap: anywhere;
	}
	.md :global(pre) {
		overflow-x: auto;
		max-width: 100%;
	}
	.md :global(table) {
		display: block;
		overflow-x: auto;
	}
	.md :global(p) {
		margin: 0.55rem 0;
	}
	.md :global(ul),
	.md :global(ol) {
		padding-left: 1.3rem;
		margin: 0.5rem 0;
	}
	.md :global(li) {
		margin: 0.2rem 0;
	}
	.md :global(table) {
		border-collapse: collapse;
		margin: 0.7rem 0;
		font-size: 0.92rem;
	}
	.md :global(th),
	.md :global(td) {
		border: 1px solid var(--rule);
		padding: 0.35rem 0.6rem;
		text-align: left;
	}
	.md :global(blockquote) {
		margin: 0.7rem 0;
		padding: 0.2rem 1rem;
		border-left: 3px solid var(--accent);
		background: var(--accent-soft);
		border-radius: 0 6px 6px 0;
	}
	.md :global(h2),
	.md :global(h3) {
		margin-top: 1.2rem;
	}
</style>
