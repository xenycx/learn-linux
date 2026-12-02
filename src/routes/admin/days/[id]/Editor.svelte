<script lang="ts">
	import { deserialize } from '$app/forms';
	import { invalidateAll } from '$app/navigation';
	import Icon from '$lib/components/Icon.svelte';
	import { untrack } from 'svelte';
	import type { Workbook, Section, Exercise } from '$lib/workbook';

	type Lang = 'en' | 'ka';
	let {
		workbooks,
		primary,
		busy,
		previewHref
	}: { workbooks: Record<string, Workbook>; primary: Lang; busy: boolean; previewHref: string } = $props();

	const other = $derived<Lang>(primary === 'en' ? 'ka' : 'en');
	const NAME: Record<Lang, string> = { en: 'English', ka: 'Georgian' };

	// a = primary language (holds the scripts), b = translation (same structure).
	// A working copy, taken once (the page re-creates the editor after a save).
	const start = untrack(() => {
		const o: Lang = primary === 'en' ? 'ka' : 'en';
		const clone = (w: Workbook | undefined) => (w ? (JSON.parse(JSON.stringify(w)) as Workbook) : null);
		return { a: clone(workbooks[primary])!, b: clone(workbooks[o]) };
	});
	let a = $state<Workbook>(start.a);
	let b = $state<Workbook | null>(start.b);
	let saved = $state(JSON.stringify([start.a, start.b]));
	const dirty = $derived(JSON.stringify([a, b]) !== saved);

	let message = $state<{ kind: 'ok' | 'bad'; text: string } | null>(null);
	let saving = $state(false);
	let checking = $state<string | null>(null); // exercise id, or '*' for all
	let results = $state<Record<string, { ok: boolean; lines: string[] }>>({});

	$effect(() => {
		const warn = (e: BeforeUnloadEvent) => {
			if (dirty) e.preventDefault();
		};
		addEventListener('beforeunload', warn);
		return () => removeEventListener('beforeunload', warn);
	});

	const both = (fn: (wb: Workbook) => void) => {
		fn(a);
		if (b) fn(b);
	};

	// ---- structure (applied to both languages) ----
	const firstConcept = () => a.concepts_introduced[0] ?? a.concepts_reinforced[0] ?? 'concept.practice';
	function blank(type: Section['type']): Section {
		switch (type) {
			case 'explain':
				return { type, markdown: '' };
			case 'example':
				return { type, command: '', explanation: '' };
			case 'flags':
				return { type, command: '', rows: [{ flag: '', meaning: '', mnemonic: '' }] };
			case 'try':
				return { type, prompt: '' };
			case 'quiz':
				return { type, question: '', options: ['', ''], answer: 0, explanation: '' };
			case 'exercise': {
				let n = 1;
				const ids = new Set([...a.sections.filter((s) => s.type === 'exercise').map((s) => (s as Exercise).id), a.challenge?.id]);
				while (ids.has(`ex-${n}`)) n++;
				return {
					type,
					id: `ex-${n}`,
					task: '',
					setup: `rm -rf /home/user/day${a.day}-ex${n}\nmkdir -p /home/user/day${a.day}-ex${n} /home/user/answers\nchown -R user:user /home/user/day${a.day}-ex${n} /home/user/answers`,
					check: 'echo "Not yet."; exit 1',
					solution: 'true',
					hints: [''],
					concepts: [firstConcept()]
				};
			}
		}
	}
	let adding = $state<number | null>(null);
	const insert = (at: number, type: Section['type']) => {
		const s = blank(type);
		both((wb) => wb.sections.splice(at, 0, structuredClone(s)));
		adding = null;
	};
	const remove = (i: number) => {
		if (a.sections.length <= 3) return (message = { kind: 'bad', text: 'A day needs at least 3 sections.' });
		if (confirm('Delete this section in both languages?')) both((wb) => wb.sections.splice(i, 1));
	};
	const move = (i: number, d: number) => {
		const j = i + d;
		if (j < 0 || j >= a.sections.length) return;
		both((wb) => {
			const [x] = wb.sections.splice(i, 1);
			wb.sections.splice(j, 0, x);
		});
	};
	const addChallenge = () => {
		const ex = blank('exercise') as Exercise;
		ex.id = 'challenge';
		both((wb) => (wb.challenge = structuredClone(ex)));
	};
	const removeChallenge = () => confirm('Remove the challenge in both languages?') && both((wb) => (wb.challenge = undefined));
	const listAdd = (get: (wb: Workbook) => unknown[], item: unknown) => both((wb) => get(wb).push(structuredClone(item)));
	const listRemove = (get: (wb: Workbook) => unknown[], j: number) => both((wb) => get(wb).splice(j, 1));
	const secA = (i: number) => a.sections[i];
	const secB = (i: number) => b?.sections[i];

	// ---- server calls ----
	async function post(action: string, fields: Record<string, string>) {
		const fd = new FormData();
		for (const [k, v] of Object.entries(fields)) fd.set(k, v);
		const res = await fetch(`?/${action}`, { method: 'POST', body: fd, headers: { 'x-sveltekit-action': 'true' } });
		return deserialize(await res.text());
	}

	async function save() {
		saving = true;
		message = null;
		const r = await post('save', { payload: JSON.stringify({ [primary]: a, ...(b ? { [other]: b } : {}) }) });
		saving = false;
		if (r.type === 'success') {
			saved = JSON.stringify([a, b]);
			message = { kind: 'ok', text: `Saved as version ${(r.data as { version: number }).version}.` };
			await invalidateAll();
		} else if (r.type === 'failure') message = { kind: 'bad', text: String((r.data as { message?: string })?.message ?? 'Save failed') };
		else message = { kind: 'bad', text: 'Save failed' };
	}

	function discard() {
		if (!confirm('Throw away your changes?')) return;
		[a, b] = JSON.parse(saved);
		message = null;
	}

	async function check(exercise: string) {
		checking = exercise || '*';
		const r = await post('check', { payload: JSON.stringify(a), exercise });
		checking = null;
		if (r.type === 'failure') {
			message = { kind: 'bad', text: String((r.data as { message?: string })?.message ?? 'Check failed') };
			return;
		}
		if (r.type !== 'success') return;
		const d = r.data as { ok: boolean; failures: { id: string; phase: string; problem: string; stdout: string; stderr: string }[]; log: string[]; outputs: (string | null)[] };
		// The log already has one line per failure; add what the scripts printed.
		const out = d.failures.map((f) => `${f.id} output:\n${(f.stdout || '').slice(0, 400)}${f.stderr ? '\n' + f.stderr.slice(0, 300) : ''}`.trim());
		const lines = [...d.log, ...out];
		if (exercise) results[exercise] = { ok: d.ok, lines };
		else {
			results['*'] = { ok: d.ok, lines };
			// Fresh real outputs for the examples.
			d.outputs.forEach((o, i) => {
				if (o === null) return;
				both((wb) => {
					const s = wb.sections[i];
					if (s?.type === 'example') s.output = o;
				});
			});
		}
	}

	const TYPES: Section['type'][] = ['explain', 'example', 'flags', 'try', 'exercise', 'quiz'];
	const LABEL: Record<Section['type'], string> = { explain: 'Text', example: 'Example', flags: 'Flags table', try: 'Try it', exercise: 'Exercise', quiz: 'Quiz' };
</script>

<!-- A text field in both languages, side by side. -->
{#snippet duo(label: string, objA: Record<string, unknown>, objB: Record<string, unknown> | null | undefined, key: string, rows = 2)}
	<div class="duo" class:single={!b}>
		<label>
			<span>{label} <em>{primary}</em></span>
			<textarea bind:value={objA[key] as string} {rows}></textarea>
		</label>
		{#if b && objB}
			<label>
				<span>{label} <em>{other}</em></span>
				<textarea bind:value={objB[key] as string} {rows}></textarea>
			</label>
		{/if}
	</div>
{/snippet}

{#snippet code(label: string, obj: Record<string, unknown>, key: string, rows = 3, hint = '')}
	<label class="code">
		<span>{label}{#if hint}<small>{hint}</small>{/if}</span>
		<textarea class="mono" bind:value={obj[key] as string} {rows} spellcheck="false"></textarea>
	</label>
{/snippet}

{#snippet exercise(ea: Exercise, eb: Exercise | undefined, list: (wb: Workbook) => Exercise)}
	<div class="shared">
		<label class="inline">
			<span>Id</span>
			<input class="mono" bind:value={ea.id} />
		</label>
		<label class="inline grow">
			<span>Concepts</span>
			<input
				class="mono"
				value={ea.concepts.join(', ')}
				onchange={(e) => {
					const v = (e.currentTarget as HTMLInputElement).value.split(/[,\s]+/).filter(Boolean);
					both((wb) => (list(wb).concepts = [...v]));
				}}
			/>
		</label>
	</div>
	{@render duo('Task', ea, eb, 'task', 4)}
	<div class="hints">
		{#each ea.hints as _, j (j)}
			<div class="hint-row">
				<div class="duo" class:single={!b}>
					<label><span>Hint {j + 1} <em>{primary}</em></span><textarea bind:value={ea.hints[j]} rows="2"></textarea></label>
					{#if b && eb}<label><span>Hint {j + 1} <em>{other}</em></span><textarea bind:value={eb.hints[j]} rows="2"></textarea></label>{/if}
				</div>
				{#if ea.hints.length > 1}<button class="ghost small icon" title="Remove hint" onclick={() => listRemove((wb) => list(wb).hints, j)}><Icon name="x" size={13} /></button>{/if}
			</div>
		{/each}
		{#if ea.hints.length < 3}<button class="ghost small" onclick={() => listAdd((wb) => list(wb).hints, '')}><Icon name="plus" size={13} /> Hint</button>{/if}
	</div>
	<div class="scripts">
		{@render code('Setup', ea, 'setup', 4, 'bash as root, before the task')}
		{@render code('Check', ea, 'check', 4, 'bash as the learner. exit 0 = solved. Must fail right after setup.')}
		{@render code('Solution', ea, 'solution', 2, 'bash as the learner. The check must pass after it.')}
	</div>
	<div class="checkrow">
		<button class="ghost small" disabled={!!checking} onclick={() => check(ea.id)}>
			<Icon name="play" size={12} />{checking === ea.id ? 'Running in a VM…' : 'Check in VM'}
		</button>
		{#if results[ea.id]}
			<span class="res" class:ok={results[ea.id].ok}>{results[ea.id].ok ? '✓ works' : '✗ broken'}</span>
		{/if}
	</div>
	{#if results[ea.id]}<pre class="log">{results[ea.id].lines.join('\n')}</pre>{/if}
{/snippet}

<div class="editor">
	{#if busy}
		<div class="banner bad"><Icon name="lock" size={15} /> The AI is working on this day right now. You can look, but saving is off until it is done.</div>
	{/if}

	<div class="cols-head" class:single={!b}>
		<span>{NAME[primary]} <em>main, has the scripts</em></span>
		{#if b}<span>{NAME[other]} <em>translation</em></span>{:else}<span class="muted">No {NAME[other]} version yet. Use Re-translate on the course page.</span>{/if}
	</div>

	<section class="card head">
		{@render duo('Title', a, b, 'title', 1)}
		{@render duo('Summary', a, b, 'summary', 2)}
		<label class="inline">
			<span>Minutes</span>
			<input type="number" min="5" max="180" bind:value={a.estimated_minutes} onchange={() => b && (b.estimated_minutes = a.estimated_minutes)} />
		</label>
	</section>

	{#each a.sections as s, i (i)}
		{@const sb = secB(i)}
		<div class="adder">
			{#if adding === i}
				{#each TYPES as t (t)}<button class="ghost small" onclick={() => insert(i, t)}>{LABEL[t]}</button>{/each}
				<button class="ghost small" onclick={() => (adding = null)}>Cancel</button>
			{:else}
				<button class="ghost small add" onclick={() => (adding = i)}><Icon name="plus" size={12} /> Add section</button>
			{/if}
		</div>
		<section class="card" data-type={s.type}>
			<header>
				<span class="num mono">{String(i + 1).padStart(2, '0')}</span>
				<span class="type mono">{LABEL[s.type]}</span>
				<span class="grow"></span>
				<button class="ghost small icon" title="Move up" disabled={i === 0} onclick={() => move(i, -1)}><Icon name="chevron-up" size={14} /></button>
				<button class="ghost small icon" title="Move down" disabled={i === a.sections.length - 1} onclick={() => move(i, 1)}><Icon name="chevron-down" size={14} /></button>
				<button class="ghost small icon danger" title="Delete" onclick={() => remove(i)}><Icon name="trash" size={14} /></button>
			</header>

			{#if s.type === 'explain'}
				{@render duo('Text (Markdown)', s, sb, 'markdown', 8)}
			{:else if s.type === 'try'}
				{@render duo('Prompt', s, sb, 'prompt', 2)}
			{:else if s.type === 'example'}
				<div class="scripts two">
					{@render code('Command', s, 'command', 2, 'runs as the learner')}
					{@render code('Setup (optional)', s, 'setup', 2, 'bash as root, before the command')}
				</div>
				<label class="check-inline"><input type="checkbox" bind:checked={s.expect_error} /> Shows an error on purpose</label>
				{@render duo('Explanation', s, sb, 'explanation', 3)}
				{#if s.output}<pre class="log out" title="Real output from the lab">{s.output}</pre>{/if}
			{:else if s.type === 'flags'}
				{@render code('Command', s, 'command', 1)}
				<table class="rows">
					<thead><tr><th>Flag</th><th>Meaning</th><th>Comes from</th><th></th></tr></thead>
					<tbody>
						{#each s.rows as r, j (j)}
							{@const rb = sb?.type === 'flags' ? sb.rows[j] : undefined}
							<tr>
								<td><input class="mono" bind:value={r.flag} /></td>
								<td><input bind:value={r.meaning} />{#if rb}<input class="tr" bind:value={rb.meaning} />{/if}</td>
								<td><input bind:value={r.mnemonic} />{#if rb}<input class="tr" bind:value={rb.mnemonic} />{/if}</td>
								<td>
									{#if s.rows.length > 1}<button class="ghost small icon" title="Remove row" onclick={() => listRemove((wb) => (wb.sections[i] as Extract<Section, { type: 'flags' }>).rows, j)}><Icon name="x" size={13} /></button>{/if}
								</td>
							</tr>
						{/each}
					</tbody>
				</table>
				<button class="ghost small" onclick={() => listAdd((wb) => (wb.sections[i] as Extract<Section, { type: 'flags' }>).rows, { flag: '', meaning: '', mnemonic: '' })}><Icon name="plus" size={13} /> Row</button>
			{:else if s.type === 'quiz'}
				{@render duo('Question', s, sb, 'question', 2)}
				<div class="opts">
					{#each s.options as _, j (j)}
						<div class="opt" class:right={s.answer === j}>
							<label class="radio" title="Correct answer">
								<input type="radio" name="ans-{i}" checked={s.answer === j} onchange={() => both((wb) => ((wb.sections[i] as Extract<Section, { type: 'quiz' }>).answer = j))} />
								<span class="mono">{String.fromCharCode(65 + j)}</span>
							</label>
							<div class="duo" class:single={!b}>
								<input bind:value={s.options[j]} placeholder="Option in {primary}" />
								{#if sb?.type === 'quiz'}<input bind:value={sb.options[j]} placeholder="Option in {other}" />{/if}
							</div>
							{#if s.options.length > 2}<button class="ghost small icon" title="Remove option" onclick={() => listRemove((wb) => (wb.sections[i] as Extract<Section, { type: 'quiz' }>).options, j)}><Icon name="x" size={13} /></button>{/if}
						</div>
					{/each}
					{#if s.options.length < 6}<button class="ghost small" onclick={() => listAdd((wb) => (wb.sections[i] as Extract<Section, { type: 'quiz' }>).options, '')}><Icon name="plus" size={13} /> Option</button>{/if}
				</div>
				{@render duo('Why (shown after answering)', s, sb, 'explanation', 2)}
			{:else if s.type === 'exercise'}
				{@render exercise(s, sb?.type === 'exercise' ? sb : undefined, (wb) => wb.sections[i] as Exercise)}
			{/if}
		</section>
	{/each}

	<div class="adder">
		{#if adding === a.sections.length}
			{#each TYPES as t (t)}<button class="ghost small" onclick={() => insert(a.sections.length, t)}>{LABEL[t]}</button>{/each}
			<button class="ghost small" onclick={() => (adding = null)}>Cancel</button>
		{:else}
			<button class="ghost small add" onclick={() => (adding = a.sections.length)}><Icon name="plus" size={12} /> Add section</button>
		{/if}
	</div>

	<section class="card" data-type="exercise">
		<header>
			<span class="type mono">Challenge</span>
			<span class="grow"></span>
			{#if a.challenge}
				<button class="ghost small icon danger" title="Remove challenge" onclick={removeChallenge}><Icon name="trash" size={14} /></button>
			{/if}
		</header>
		{#if a.challenge}
			{@render exercise(a.challenge, b?.challenge, (wb) => wb.challenge!)}
		{:else}
			<p class="muted">No end of day challenge. <button class="ghost small" onclick={addChallenge}><Icon name="plus" size={13} /> Add one</button></p>
		{/if}
	</section>

	{#if results['*']}
		<section class="card">
			<header><span class="type mono">Check all</span><span class="res" class:ok={results['*'].ok}>{results['*'].ok ? '✓ everything works' : '✗ something is broken'}</span></header>
			<pre class="log">{results['*'].lines.join('\n')}</pre>
		</section>
	{/if}
</div>

<div class="savebar" class:dirty>
	<span class="state mono">
		{#if message}<span class={message.kind}>{message.text}</span>{:else if dirty}Unsaved changes{:else}No changes{/if}
	</span>
	<a class="btn ghost small" href={previewHref} target="_blank">Preview <Icon name="external" size={13} /></a>
	<button class="ghost small" disabled={!!checking} onclick={() => check('')}><Icon name="play" size={12} />{checking === '*' ? 'Checking all…' : 'Check all in VM'}</button>
	<button class="ghost small" disabled={!dirty || saving} onclick={discard}>Discard</button>
	<button class="accent small" disabled={!dirty || saving || busy} onclick={save}>{saving ? 'Saving…' : 'Save new version'}</button>
</div>

<style>
	.editor {
		display: grid;
		gap: 0.2rem;
		padding-bottom: 5rem;
	}
	.banner {
		display: flex;
		gap: 0.5rem;
		align-items: center;
		padding: 0.7rem 0.9rem;
		border-radius: var(--radius);
		background: var(--bad-soft);
		color: var(--bad);
		margin-bottom: 0.8rem;
	}
	.cols-head {
		position: sticky;
		top: 0;
		z-index: 5;
		display: grid;
		grid-template-columns: 1fr 1fr;
		gap: 1rem;
		padding: 0.55rem 0.2rem;
		background: var(--paper);
		border-bottom: 1px solid var(--rule);
		font: 600 0.78rem/1 var(--mono);
		text-transform: uppercase;
		letter-spacing: 0.06em;
		color: var(--accent);
	}
	.cols-head em {
		color: var(--ink-3);
		font-style: normal;
		text-transform: none;
		letter-spacing: 0;
		margin-left: 0.4rem;
	}
	.card {
		background: var(--card);
		border: 1px solid var(--rule);
		border-radius: var(--radius);
		padding: 0.8rem 1rem 1rem;
		display: grid;
		gap: 0.7rem;
	}
	/* Section kind shown as a small square marker before the type label. */
	.type::before {
		content: '';
		display: inline-block;
		width: 0.5rem;
		height: 0.5rem;
		margin-right: 0.45rem;
		background: var(--rule-2);
		vertical-align: 0.05rem;
	}
	.card[data-type='exercise'] .type::before {
		background: var(--accent);
	}
	.card[data-type='quiz'] .type::before {
		background: var(--ok);
	}
	.card.head {
		margin: 0.8rem 0 0.4rem;
	}
	header {
		display: flex;
		align-items: center;
		gap: 0.45rem;
	}
	.num {
		color: var(--accent);
		font-weight: 700;
	}
	.type {
		font-size: 0.74rem;
		text-transform: uppercase;
		letter-spacing: 0.08em;
		color: var(--ink-2);
	}
	.grow {
		flex: 1;
	}
	.duo {
		display: grid;
		grid-template-columns: 1fr 1fr;
		gap: 0.8rem;
	}
	.duo.single {
		grid-template-columns: 1fr;
	}
	label {
		display: grid;
		gap: 0.25rem;
		font-size: 0.78rem;
		color: var(--ink-3);
	}
	label > span em {
		font: 600 0.68rem var(--mono);
		text-transform: uppercase;
		color: var(--accent);
		font-style: normal;
		margin-left: 0.3rem;
	}
	label small {
		margin-left: 0.5rem;
		color: var(--ink-3);
		font-weight: 400;
	}
	textarea,
	input:not([type='checkbox']):not([type='radio']) {
		width: 100%;
		background: var(--paper-2);
		border: 1px solid var(--rule);
		color: var(--ink);
		border-radius: 4px;
		padding: 0.45rem 0.55rem;
		font: inherit;
		font-size: 0.9rem;
		resize: vertical;
	}
	textarea:focus,
	input:focus {
		outline: none;
		border-color: var(--accent);
	}
	.mono {
		font-family: var(--mono);
		font-size: 0.82rem;
	}
	.code textarea {
		background: var(--term);
		color: #e8e3d4;
	}
	.scripts {
		display: grid;
		gap: 0.6rem;
	}
	.scripts.two {
		grid-template-columns: 1fr 1fr;
	}
	.shared {
		display: flex;
		gap: 0.8rem;
	}
	.inline {
		display: flex;
		align-items: center;
		gap: 0.5rem;
		max-width: 16rem;
	}
	.inline.grow {
		max-width: none;
		flex: 1;
	}
	.hints {
		display: grid;
		gap: 0.4rem;
	}
	.hint-row,
	.opt {
		display: grid;
		grid-template-columns: 1fr auto;
		gap: 0.4rem;
		align-items: end;
	}
	.opt {
		grid-template-columns: auto 1fr auto;
		align-items: center;
		padding: 0.25rem;
		border-radius: 4px;
	}
	.opt.right {
		background: var(--ok-soft);
	}
	.opts {
		display: grid;
		gap: 0.3rem;
	}
	.radio {
		display: flex;
		align-items: center;
		gap: 0.3rem;
		color: var(--ink-2);
	}
	.rows {
		width: 100%;
		border-collapse: collapse;
	}
	.rows th {
		text-align: left;
		font: 600 0.68rem var(--mono);
		text-transform: uppercase;
		color: var(--ink-3);
		padding: 0.2rem;
	}
	.rows td {
		padding: 0.2rem;
		vertical-align: top;
	}
	.rows td:first-child {
		width: 9rem;
	}
	.rows .tr {
		margin-top: 0.25rem;
		border-style: dashed;
	}
	.check-inline {
		display: flex;
		align-items: center;
		gap: 0.4rem;
		color: var(--ink-2);
	}
	.checkrow {
		display: flex;
		align-items: center;
		gap: 0.6rem;
	}
	.res {
		font: 600 0.8rem var(--mono);
		color: var(--bad);
	}
	.res.ok {
		color: var(--ok);
	}
	.log {
		background: var(--term);
		color: #cfc8b6;
		font-size: 0.76rem;
		max-height: 260px;
		overflow: auto;
		white-space: pre-wrap;
		margin: 0;
	}
	.log.out {
		color: #a39a86;
	}
	.adder {
		display: flex;
		flex-wrap: wrap;
		gap: 0.3rem;
		justify-content: center;
		padding: 0.35rem 0;
	}
	.adder .add {
		opacity: 0.45;
	}
	.adder .add:hover {
		opacity: 1;
	}
	.icon {
		padding: 0.3rem !important;
	}
	.danger:hover {
		color: var(--bad) !important;
	}
	.savebar {
		position: fixed;
		left: 0;
		right: 0;
		bottom: 0;
		z-index: 20;
		display: flex;
		gap: 0.5rem;
		align-items: center;
		justify-content: flex-end;
		padding: 0.65rem 1.25rem;
		background: color-mix(in srgb, var(--paper) 92%, transparent);
		backdrop-filter: blur(6px);
		border-top: 1px solid var(--rule);
	}
	.savebar.dirty {
		border-top-color: var(--accent);
	}
	.state {
		margin-right: auto;
		font-size: 0.8rem;
		color: var(--ink-3);
	}
	.state .ok {
		color: var(--ok);
	}
	.state .bad {
		color: var(--bad);
	}
	@media (max-width: 860px) {
		.duo,
		.cols-head,
		.scripts.two {
			grid-template-columns: 1fr;
		}
	}
</style>
