<script lang="ts">
	import { onMount } from 'svelte';
	import Markdown from './Markdown.svelte';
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
		onpass
	}: {
		ex: Exercise;
		attemptKey: string;
		lang: Lang;
		signedIn: boolean;
		initial?: { passed: boolean; hints: number } | null;
		challenge?: boolean;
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

<section class="ex" class:passed class:challenge>
	<header>
		<span class="tag">{challenge ? T.challenge : T.exercise}</span>
		<code class="id">{ex.id}</code>
		{#if passed}<span class="pill ok">✓ {T.passed.replace(' ✓', '').replace('!', '')}</span>{/if}
	</header>
	<Markdown src={ex.task} />
	<div class="row">
		<button class="ghost" onclick={markPrepared} disabled={!!busy || lab.state === 'unsupported'}>
			{busy === 'prepare' ? T.preparing : T.prepare}
		</button>
		<button class="accent" onclick={check} disabled={!!busy || lab.state === 'unsupported'}>
			{busy === 'check' ? T.checking : T.check}
		</button>
		{#if hints < ex.hints.length}
			<button class="ghost" onclick={() => hints++}>{hints ? T.nextHint : T.hint} ({hints}/{ex.hints.length})</button>
		{/if}
	</div>
	{#if message}
		<pre class="msg" class:bad={failed} class:good={!failed}>{message}</pre>
	{/if}
	{#each ex.hints.slice(0, hints) as h, i (i)}
		<div class="hint"><b>{T.hint} {i + 1}.</b> <Markdown src={h} /></div>
	{/each}
</section>

<style>
	.ex {
		border: 1px solid var(--rule);
		border-left: 4px solid var(--accent);
		background: var(--card);
		border-radius: var(--radius);
		padding: 1rem 1.2rem;
		margin: 1.2rem 0;
	}
	.ex.challenge {
		border-left-color: var(--ink);
		background: linear-gradient(180deg, var(--card), var(--paper-2));
	}
	.ex.passed {
		border-left-color: var(--ok);
	}
	header {
		display: flex;
		align-items: center;
		gap: 0.6rem;
	}
	.tag {
		font: 700 0.72rem/1 var(--mono);
		text-transform: uppercase;
		letter-spacing: 0.1em;
		color: var(--accent-ink);
	}
	.challenge .tag {
		color: var(--ink);
	}
	.id {
		font-size: 0.75rem;
		color: var(--ink-3);
		background: none !important;
	}
	.row {
		display: flex;
		gap: 0.5rem;
		flex-wrap: wrap;
		margin-top: 0.6rem;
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
</style>
