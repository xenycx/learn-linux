<script lang="ts">
	import { onMount } from 'svelte';
	import Markdown from './Markdown.svelte';
	import Icon from './Icon.svelte';
	import { lab } from '$lib/vm/lab.svelte';
	import { saveAttempt, guest } from '$lib/progress.svelte';
	import { t, type Lang } from '$lib/i18n';
	import type { Exercise } from '$lib/workbook';

	let {
		ex,
		attemptKey,
		lang,
		signedIn,
		initial,
		challenge = false,
		n,
		onpass
	}: {
		ex: Exercise;
		attemptKey: string;
		lang: Lang;
		signedIn: boolean;
		initial?: { passed: boolean; hints: number } | null;
		challenge?: boolean;
		n?: number;
		onpass?: () => void;
	} = $props();
	const T = $derived(t(lang));

	let passed = $state(false);
	let hints = $state(0);
	let busy = $state<'' | 'prepare' | 'check'>('');
	let prepared = $state(false);
	let message = $state('');
	let failed = $state(false);

	onMount(() => {
		const init = initial ?? (signedIn ? null : guest.attempt(attemptKey));
		if (init?.passed) {
			passed = true;
			onpass?.();
		}
		hints = init?.hints ?? 0;
	});

	async function prepare() {
		busy = 'prepare';
		message = '';
		const r = await lab.exec(ex.setup, 'root');
		busy = '';
		prepared = r.exitCode === 0;
		message = prepared ? T.prepared : `${r.stdout}${r.stderr}`.trim();
		failed = !prepared;
	}

	async function check() {
		busy = 'check';
		if (!prepared && !passed) {
			// Make sure the exercise's files exist (setup is idempotent... but
			// would wipe work); only run it if the learner never prepared.
			const probe = await lab.exec(`test -e /home/user/.ll-prepared-${ex.id}`, 'user');
			if (probe.exitCode !== 0) {
				await lab.exec(ex.setup, 'root');
				await lab.exec(`touch /home/user/.ll-prepared-${ex.id}`, 'user');
				prepared = true;
				busy = '';
				message = T.prepared;
				failed = false;
				return;
			}
		}
		const r = await lab.exec(ex.check, 'user');
		busy = '';
		const ok = r.exitCode === 0;
		message = ok ? T.passed : (r.stdout || r.stderr).trim().split('\n').slice(-3).join('\n') || T.notYet;
		failed = !ok;
		if (ok && !passed) {
			passed = true;
			onpass?.();
		}
		await saveAttempt(signedIn, attemptKey, ok, hints, ex.concepts).catch(() => {});
	}

	async function markPrepared() {
		await prepare();
		if (prepared) await lab.exec(`touch /home/user/.ll-prepared-${ex.id}`, 'user');
	}
</script>

<section class="ex" id="ex-{ex.id}" class:passed class:challenge aria-labelledby="ex-{ex.id}-h">
	<header>
		<span class="mark" aria-hidden="true">
			{#if passed}<Icon name="check" size={16} />{:else if challenge}<Icon name="spark" size={16} />{:else}{n ?? ''}{/if}
		</span>
		<h3 class="tag" id="ex-{ex.id}-h">{challenge ? T.challenge : n ? `${T.exercise} ${n}` : T.exercise}</h3>
		{#if passed}<span class="pill ok">{T.completed}</span>{/if}
		<code class="id">{ex.id}</code>
	</header>
	<div class="task"><Markdown src={ex.task} /></div>
	<div class="row">
		<button class="ghost" onclick={markPrepared} disabled={!!busy || lab.state === 'unsupported'}>
			{busy === 'prepare' ? T.preparing : T.prepare}
		</button>
		<button class="accent" onclick={check} disabled={!!busy || lab.state === 'unsupported'}>
			{#if !busy && passed}<Icon name="check" size={15} />{/if}
			{busy === 'check' ? T.checking : T.check}
		</button>
		{#if hints < ex.hints.length}
			<button class="ghost hint-btn" onclick={() => hints++}><Icon name="bulb" size={15} /> {hints ? T.nextHint : T.hint} ({hints}/{ex.hints.length})</button>
		{/if}
	</div>
	{#if message}
		<pre class="msg" class:bad={failed} class:good={!failed} role="status">{message}</pre>
	{/if}
	{#each ex.hints.slice(0, hints) as h, i (i)}
		<div class="hint"><b>{T.hint} {i + 1}.</b> <Markdown src={h} /></div>
	{/each}
</section>

<style>
	.ex {
		border: 1px solid var(--rule);
		background: var(--card);
		border-radius: var(--radius);
		padding: 1rem 1.2rem 1.1rem;
		margin: 1rem 0;
		scroll-margin-top: 130px;
		transition: border-color 0.2s;
	}
	.ex.challenge {
		border-color: color-mix(in srgb, var(--accent) 40%, var(--rule));
		background: linear-gradient(180deg, color-mix(in srgb, var(--accent-soft) 45%, var(--card)), var(--card) 70%);
	}
	.ex.passed {
		border-color: color-mix(in srgb, var(--ok) 45%, var(--rule));
	}
	header {
		display: flex;
		align-items: center;
		gap: 0.6rem;
	}
	.mark {
		width: 1.75rem;
		height: 1.75rem;
		border-radius: 4px;
		display: grid;
		place-items: center;
		flex: none;
		font: 700 0.8rem/1 var(--mono);
		background: var(--accent-soft);
		color: var(--accent-ink);
	}
	.challenge .mark {
		background: var(--accent);
		color: var(--on-accent);
	}
	.passed .mark {
		background: var(--ok-soft);
		color: var(--ok);
	}
	.tag {
		margin: 0;
		font: 700 0.95rem/1.2 var(--display);
		letter-spacing: -0.01em;
	}
	.id {
		margin-left: auto;
		font-size: 0.72rem;
		color: var(--ink-3);
		background: none !important;
	}
	.task {
		margin-top: 0.3rem;
	}
	.row {
		display: flex;
		gap: 0.5rem;
		flex-wrap: wrap;
		margin-top: 0.7rem;
	}
	.hint-btn {
		margin-left: auto;
	}
	.msg {
		white-space: pre-wrap;
		font-size: 0.82rem;
		margin-top: 0.7rem;
	}
	.msg.good {
		background: var(--ok-soft);
		color: var(--ok);
	}
	.msg.bad {
		background: var(--bad-soft);
		color: var(--bad);
	}
	.hint {
		margin-top: 0.6rem;
		padding: 0.5rem 0.8rem;
		background: var(--accent-soft);
		border-radius: 8px;
		font-size: 0.92rem;
	}
	.hint :global(.md p) {
		display: inline;
	}
	@media (max-width: 520px) {
		.id {
			display: none;
		}
		.hint-btn {
			margin-left: 0;
		}
	}
</style>
