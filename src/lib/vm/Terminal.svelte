<script lang="ts">
	import { onMount } from 'svelte';
	import '@xterm/xterm/css/xterm.css';
	import { lab } from './lab.svelte';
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
					background: '#14161a',
					foreground: '#e4e1d8',
					cursor: '#f0b44c',
					selectionBackground: '#3a3f4a',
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
		<span class="title">user@rocky9 — {T.terminal}</span>
		<span class="status" data-state={lab.state}>
			{#if lab.state === 'ready'}● {T.labReady}
			{:else if lab.state === 'booting' || lab.state === 'checking'}◌ {lab.message ? T.labDownloading(lab.message) : T.labBooting}
			{:else if lab.state === 'error'}✕ {T.labError}
			{/if}
		</span>
		<button class="reset" onclick={() => confirm(T.resetConfirm) && lab.reset()} title={T.resetLab}>↺</button>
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
		background: #14161a;
		border-radius: 10px;
		overflow: hidden;
		box-shadow: 0 1px 0 #ffffff10 inset, 0 12px 40px -18px #0008;
	}
	.term-bar {
		display: flex;
		align-items: center;
		gap: 0.75rem;
		padding: 0.5rem 0.75rem;
		background: #1d2026;
		color: #a7a294;
		font: 500 0.78rem/1 var(--mono);
		border-bottom: 1px solid #ffffff0d;
	}
	.dots i {
		display: inline-block;
		width: 9px;
		height: 9px;
		border-radius: 50%;
		background: #3a3d44;
		margin-right: 4px;
	}
	.title {
		flex: 1;
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}
	.status[data-state='ready'] {
		color: #9ccc65;
	}
	.status[data-state='booting'],
	.status[data-state='checking'] {
		color: #f0b44c;
	}
	.status[data-state='error'] {
		color: #e06c5c;
	}
	.reset {
		background: none;
		border: 1px solid #ffffff1a;
		color: inherit;
		border-radius: 6px;
		padding: 0.2rem 0.45rem;
		cursor: pointer;
	}
	.reset:hover {
		color: #e4e1d8;
		border-color: #ffffff40;
	}
	.term {
		flex: 1;
		min-height: 0;
		padding: 0.5rem 0 0 0.6rem;
	}
	.notice {
		padding: 1rem;
		color: #f0b44c;
		font-size: 0.9rem;
		display: grid;
		gap: 0.3rem;
	}
	.notice small {
		color: #a7a294;
	}
</style>
