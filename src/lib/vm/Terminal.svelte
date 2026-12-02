<script lang="ts">
	import { onMount } from 'svelte';
	import '@xterm/xterm/css/xterm.css';
	import { lab } from './lab.svelte';
	import Icon from '$lib/components/Icon.svelte';
	import { t, type Lang } from '$lib/i18n';

	let { lang }: { lang: Lang } = $props();
	const T = $derived(t(lang));
	let el: HTMLDivElement;

	onMount(() => {
		let disposed = false;
		let cleanup = () => {};
		(async () => {
			const [{ Terminal }, { FitAddon }] = await Promise.all([import('@xterm/xterm'), import('@xterm/addon-fit')]);
			if (disposed) return;
			const term = new Terminal({
				fontFamily: '"JetBrains Mono Variable", ui-monospace, monospace',
				fontSize: 14,
				lineHeight: 1.2,
				cursorBlink: true,
				theme: {
					background: '#0a0a09',
					foreground: '#e8e3d4',
					cursor: '#f5a524',
					selectionBackground: '#5a4419',
					black: '#1b1d22', red: '#e06c5c', green: '#9ccc65', yellow: '#f0b44c',
					blue: '#6fa8dc', magenta: '#c792ea', cyan: '#5fc4c4', white: '#d8d4c8'
				}
			});
			const fit = new FitAddon();
			term.loadAddon(fit);
			term.open(el);
			const doFit = () => {
				try {
					fit.fit();
					lab.resize(term.cols, term.rows);
				} catch {
					/* hidden */
				}
			};
			doFit();
			const ro = new ResizeObserver(doFit);
			ro.observe(el);
			const detach = lab.attach((b) => term.write(b));
			const sub = term.onData((d) => lab.input(d));
			void lab.boot().then(doFit);
			cleanup = () => {
				ro.disconnect();
				detach();
				sub.dispose();
				term.dispose();
			};
		})();
		return () => {
			disposed = true;
			cleanup();
		};
	});
</script>

<div class="term-wrap">
	<div class="term-bar">
		<span class="dots" aria-hidden="true"><i></i><i></i><i></i></span>
		<span class="title">{lab.username}@rocky9 · {T.terminal}</span>
		<span class="status" data-state={lab.state}>
			{#if lab.state === 'ready'}<i class="led"></i>{T.labReady}
			{:else if lab.state === 'booting' || lab.state === 'checking'}<i class="led"></i>{lab.message ? T.labDownloading(lab.message) : T.labBooting}
			{:else if lab.state === 'error'}<i class="led"></i>{T.labError}
			{/if}
		</span>
		<button class="reset" onclick={() => confirm(T.resetConfirm) && lab.reset()} title={T.resetLab} aria-label={T.resetLab}><Icon name="retry" size={14} /></button>
	</div>
	{#if lab.state === 'unsupported'}
		<div class="notice">{T.labUnsupported}<small>{lab.message}</small></div>
	{:else if lab.state === 'error'}
		<div class="notice">{T.labError}: <small>{lab.message}</small></div>
	{/if}
	<div class="term" bind:this={el}></div>
</div>

<style>
	.term-wrap {
		display: flex;
		flex-direction: column;
		height: 100%;
		background: #0a0a09;
		border: 1px solid var(--rule-2);
		border-radius: 8px;
		overflow: hidden;
		box-shadow: 0 18px 50px -24px #000;
	}
	.term-bar {
		display: flex;
		align-items: center;
		gap: 0.75rem;
		padding: 0.45rem 0.6rem 0.45rem 0.75rem;
		background: #161513;
		color: #a39a86;
		font: 500 0.76rem/1 var(--mono);
		border-bottom: 1px solid var(--rule);
	}
	.dots i {
		display: inline-block;
		width: 9px;
		height: 9px;
		border-radius: 50%;
		background: #34302a;
		margin-right: 4px;
	}
	.title {
		flex: 1;
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}
	.status {
		display: inline-flex;
		align-items: center;
		gap: 0.4rem;
		white-space: nowrap;
	}
	.led {
		width: 7px;
		height: 7px;
		border-radius: 50%;
		background: currentColor;
		box-shadow: 0 0 8px currentColor;
	}
	.status[data-state='ready'] {
		color: var(--ok);
	}
	.status[data-state='booting'],
	.status[data-state='checking'] {
		color: var(--accent);
	}
	.status[data-state='booting'] .led,
	.status[data-state='checking'] .led {
		animation: pulse 1.2s ease-in-out infinite;
	}
	@keyframes pulse {
		50% {
			opacity: 0.3;
		}
	}
	@media (prefers-reduced-motion: reduce) {
		.led {
			animation: none !important;
		}
	}
	.status[data-state='error'] {
		color: var(--bad);
	}
	.reset {
		background: none;
		border: 1px solid #ffffff1a;
		color: inherit;
		border-radius: 4px;
		padding: 0.25rem 0.35rem;
		cursor: pointer;
	}
	.reset:hover {
		color: #e8e3d4;
		border-color: #ffffff40;
		background: none;
	}
	.term {
		flex: 1;
		min-height: 0;
		padding: 0.5rem 0 0 0.6rem;
	}
	.notice {
		padding: 1rem;
		color: var(--accent);
		font-size: 0.9rem;
		display: grid;
		gap: 0.3rem;
	}
	.notice small {
		color: #a39a86;
	}
</style>
