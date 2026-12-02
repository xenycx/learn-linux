<script lang="ts" module>
	// One status vocabulary for courses, days and jobs.
	const tones: Record<string, 'ok' | 'bad' | 'review' | 'busy' | 'wait' | 'idle'> = {
		published: 'ok',
		done: 'ok',
		approved: 'ok',
		failed: 'bad',
		needs_review: 'review',
		generating: 'busy',
		verifying: 'busy',
		translating: 'busy',
		running: 'busy',
		planning: 'busy',
		queued: 'wait'
	};
	export const toneOf = (s: string) => tones[s] ?? 'idle';
</script>

<script lang="ts">
	let { status, label }: { status: string; label?: string } = $props();
	const tone = $derived(toneOf(status));
</script>

<span class="st {tone}"><i aria-hidden="true"></i>{label ?? status.replace(/_/g, ' ')}</span>

<style>
	.st {
		display: inline-flex;
		align-items: center;
		gap: 0.4rem;
		font: 600 0.7rem/1 var(--mono);
		text-transform: uppercase;
		letter-spacing: 0.06em;
		padding: 0.3rem 0.5rem;
		border-radius: 4px;
		border: 1px solid var(--rule-2);
		color: var(--ink-2);
		background: var(--paper-2);
		white-space: nowrap;
	}
	i {
		width: 6px;
		height: 6px;
		border-radius: 1px;
		background: currentColor;
		flex: none;
	}
	.ok {
		color: var(--ok);
		background: var(--ok-soft);
		border-color: color-mix(in srgb, var(--ok) 30%, transparent);
	}
	.bad {
		color: var(--bad);
		background: var(--bad-soft);
		border-color: color-mix(in srgb, var(--bad) 35%, transparent);
	}
	.review {
		color: var(--accent-ink);
		background: var(--accent-soft);
		border-color: color-mix(in srgb, var(--accent) 45%, transparent);
	}
	.busy {
		color: var(--accent-ink);
		background: var(--accent-soft);
		border-color: color-mix(in srgb, var(--accent) 25%, transparent);
	}
	.busy i {
		box-shadow: var(--glow);
		animation: blink 1.1s steps(1) infinite;
	}
	.wait {
		border-style: dashed;
		color: var(--ink-2);
		background: transparent;
	}
	.idle {
		color: var(--ink-3);
	}
	.idle i {
		background: transparent;
		border: 1px solid currentColor;
	}
	@keyframes blink {
		50% {
			opacity: 0.15;
		}
	}
	@media (prefers-reduced-motion: reduce) {
		.busy i {
			animation: none;
		}
	}
</style>
