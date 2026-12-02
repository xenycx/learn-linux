<script lang="ts" module>
	import type { IconName } from './Icon.svelte';
	export type Step = { id: string; label: string; icon: IconName; meta?: string; done?: boolean; href?: string; onclick?: () => void };
</script>

<script lang="ts">
	import Icon from './Icon.svelte';
	let { steps, current, label }: { steps: Step[]; current: string; label: string } = $props();
</script>

<nav class="stepper" aria-label={label}>
	<ol>
		{#each steps as s, i (s.id)}
			{@const cur = s.id === current}
			<li class:cur class:done={s.done && !cur}>
				{#if s.href}
					<a href={s.href} aria-current={cur ? 'step' : undefined}>
						{@render body(s, i)}
					</a>
				{:else}
					<button type="button" onclick={s.onclick} aria-current={cur ? 'step' : undefined}>
						{@render body(s, i)}
					</button>
				{/if}
			</li>
		{/each}
	</ol>
</nav>

{#snippet body(s: Step, i: number)}
	<span class="no" aria-hidden="true">{#if s.done && s.id !== current}<Icon name="check" size={13} />{:else}{i + 1}{/if}</span>
	<span class="txt">
		<span class="lbl">{s.label}</span>
		{#if s.meta}<span class="meta">{s.meta}</span>{/if}
	</span>
{/snippet}

<style>
	.stepper ol {
		list-style: none;
		margin: 0;
		padding: 0;
		display: flex;
		background: var(--paper-2);
		border: 1px solid var(--rule);
		border-radius: var(--radius);
		overflow: hidden;
	}
	li {
		flex: 1 1 0;
		min-width: 0;
	}
	li + li {
		border-left: 1px solid var(--rule);
	}
	a,
	button {
		all: unset;
		box-sizing: border-box;
		cursor: pointer;
		display: flex;
		align-items: center;
		gap: 0.6rem;
		width: 100%;
		height: 100%;
		padding: 0.55rem 0.75rem;
		color: var(--ink-3);
		transition: color 0.15s, background 0.15s, box-shadow 0.2s;
	}
	a:hover,
	button:hover {
		color: var(--ink);
		background: var(--card);
	}
	a:focus-visible,
	button:focus-visible {
		outline: 2px solid var(--accent);
		outline-offset: -2px;
	}
	.no {
		width: 1.5rem;
		height: 1.5rem;
		flex: none;
		display: grid;
		place-items: center;
		font: 700 0.75rem/1 var(--mono);
		border: 1px solid currentColor;
		border-radius: 4px;
	}
	.txt {
		display: grid;
		min-width: 0;
		line-height: 1.25;
	}
	.lbl {
		font: 700 0.9rem/1.25 var(--display);
		letter-spacing: -0.01em;
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}
	.meta {
		font: 500 0.72rem/1.3 var(--mono);
		color: var(--ink-3);
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}
	.done a,
	.done button {
		color: var(--ok);
	}
	.done .no {
		background: var(--ok);
		border-color: var(--ok);
		color: var(--on-accent);
	}
	.cur a,
	.cur button {
		color: var(--ink);
		background: var(--card);
		box-shadow: inset 0 -2px 0 var(--accent);
	}
	.cur .no {
		background: var(--accent);
		border-color: var(--accent);
		color: var(--on-accent);
		box-shadow: var(--glow);
	}
	.cur .meta {
		color: var(--accent-ink);
	}
	@media (max-width: 520px) {
		.meta {
			display: none;
		}
		a,
		button {
			padding: 0.55rem 0.3rem;
			gap: 0.35rem;
			justify-content: center;
		}
		.no {
			width: 1.25rem;
			height: 1.25rem;
			font-size: 0.68rem;
		}
		.lbl {
			font-size: 0.82rem;
		}
	}
</style>
