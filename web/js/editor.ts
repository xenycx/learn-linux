import { ask } from './ui';
import { icon } from './icons';
// Lesson editor: both languages side by side. `a` is the main language and
// holds the scripts; `b` is the translation with the same structure.
// Text fields write straight into the state; structure changes re-draw.

type Row = { flag: string; meaning: string; mnemonic: string };
type Sec = {
	type: 'explain' | 'example' | 'flags' | 'try' | 'quiz' | 'exercise';
	markdown?: string;
	command?: string;
	explanation?: string;
	setup?: string;
	expect_error?: boolean;
	output?: string;
	rows?: Row[];
	prompt?: string;
	id?: string;
	task?: string;
	check?: string;
	solution?: string;
	hints?: string[];
	concepts?: string[];
	question?: string;
	options?: string[];
	answer?: number;
};
type WB = {
	day: number;
	title: string;
	summary: string;
	estimated_minutes: number;
	concepts_introduced: string[];
	concepts_reinforced: string[];
	sections: Sec[];
	challenge?: Sec;
};
type Cfg = { primary: 'en' | 'ka'; other: 'en' | 'ka'; busy: boolean; a: WB; b: WB | null; preview: string; base: string };
type Failure = { id: string; phase: string; problem: string; stdout?: string; stderr?: string };
type Check = { ok: boolean; failures: Failure[]; log: string[]; outputs: (string | null)[] };

const root = document.getElementById('editor');
const cfgEl = document.getElementById('editor-data');

if (root && cfgEl) {
	const cfg = JSON.parse(cfgEl.textContent!) as Cfg;
	const NAME = { en: 'English', ka: 'Georgian' };
	const TYPES: Sec['type'][] = ['explain', 'example', 'flags', 'try', 'exercise', 'quiz'];
	const LABEL: Record<Sec['type'], string> = { explain: 'Text', example: 'Example', flags: 'Flags table', try: 'Try it', exercise: 'Exercise', quiz: 'Quiz' };
	const clone = <T>(v: T): T => JSON.parse(JSON.stringify(v));

	let a: WB = clone(cfg.a);
	let b: WB | null = cfg.b ? clone(cfg.b) : null;
	let saved = JSON.stringify([a, b]);
	let adding: number | null = null;
	let checking: string | null = null;
	const results: Record<string, { ok: boolean; lines: string[] }> = {};
	let message: { kind: 'ok' | 'bad'; text: string } | null = null;

	const dirty = () => JSON.stringify([a, b]) !== saved;
	const both = (fn: (wb: WB) => void) => {
		fn(a);
		if (b) fn(b);
	};
	const esc = (s: unknown) => String(s ?? '').replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' })[c]!);

	// A path like "sections.3.markdown" into a or b.
	const get = (o: unknown, path: string) => path.split('.').reduce<any>((x, k) => (x == null ? x : x[k]), o);
	const set = (o: unknown, path: string, v: unknown) => {
		const ks = path.split('.');
		const last = ks.pop()!;
		const t = ks.reduce<any>((x, k) => x?.[k], o);
		if (t) t[last] = v;
	};

	const field = (side: 'a' | 'b', path: string, rows = 2, cls = '') => {
		const wb = side === 'a' ? a : b;
		const v = get(wb, path) ?? '';
		return rows <= 1
			? `<input class="${cls}" data-s="${side}" data-p="${path}" value="${esc(v)}">`
			: `<textarea class="${cls}" data-s="${side}" data-p="${path}" rows="${rows}" spellcheck="${cls.includes('mono') ? 'false' : 'true'}">${esc(v)}</textarea>`;
	};
	const duo = (label: string, path: string, rows = 2) =>
		`<div class="duo${b ? '' : ' single'}"><label><span>${label} <em>${cfg.primary}</em></span>${field('a', path, rows)}</label>${
			b && (path.includes('.') ? get(b, path.slice(0, path.lastIndexOf('.'))) : b) != null ? `<label><span>${label} <em>${cfg.other}</em></span>${field('b', path, rows)}</label>` : ''
		}</div>`;
	const code = (label: string, path: string, rows = 3, hint = '') =>
		`<label class="code"><span>${label}${hint ? ` <small>${hint}</small>` : ''}</span>${field('a', path, rows, 'mono')}</label>`;
	const btn = (act: string, text: string, extra = '', cls = '') => `<button type="button" class="btn small ${cls}" data-act="${act}" ${extra}>${text}</button>`;

	function exercise(p: string, e: Sec) {
		const r = results[e.id!];
		return `<div class="shared">
			<label class="inline"><span>Id</span><input class="mono" data-s="a" data-p="${p}.id" data-both value="${esc(e.id)}"></label>
			<label class="inline grow"><span>Concepts</span><input class="mono" data-concepts="${p}" value="${esc((e.concepts ?? []).join(', '))}"></label>
		</div>
		${duo('Task', `${p}.task`, 4)}
		<div class="hints">${(e.hints ?? [])
			.map(
				(_, j) => `<div class="hint-row">${duo(`Hint ${j + 1}`, `${p}.hints.${j}`, 2)}${(e.hints!.length > 1 ? btn(`hint-del:${p}:${j}`, '&times;', 'aria-label="Remove hint"') : '')}</div>`
			)
			.join('')}${(e.hints?.length ?? 0) < 3 ? btn(`hint-add:${p}`, '+ Hint') : ''}</div>
		<div class="scripts">
			${code('Setup', `${p}.setup`, 4, 'bash as root, before the task')}
			${code('Check', `${p}.check`, 4, 'bash as the learner. exit 0 = solved. Must fail right after setup.')}
			${code('Solution', `${p}.solution`, 2, 'bash as the learner. The check must pass after it.')}
		</div>
		<div class="checkrow">${btn(`check:${e.id}`, checking === e.id ? 'Running in a VM...' : '&#9656; Check in VM', checking ? 'disabled' : '')}
		${r ? `<span class="res ${r.ok ? 'ok' : 'bad'}">${r.ok ? 'works' : 'broken'}</span>` : ''}</div>
		${r ? `<pre class="joblog">${esc(r.lines.join('\n'))}</pre>` : ''}`;
	}

	function section(s: Sec, i: number) {
		const p = `sections.${i}`;
		let body = '';
		switch (s.type) {
			case 'explain':
				body = duo('Text (Markdown)', `${p}.markdown`, 8);
				break;
			case 'try':
				body = duo('Prompt', `${p}.prompt`, 2);
				break;
			case 'example':
				body = `<div class="scripts two">${code('Command', `${p}.command`, 2, 'runs as the learner')}${code('Setup (optional)', `${p}.setup`, 2, 'bash as root, before the command')}</div>
				<label class="check-inline"><input type="checkbox" data-check="${p}.expect_error" ${s.expect_error ? 'checked' : ''}> Shows an error on purpose</label>
				${duo('Explanation', `${p}.explanation`, 3)}
				${s.output ? `<pre class="joblog out" title="Real output from the lab">${esc(s.output)}</pre>` : ''}`;
				break;
			case 'flags':
				body = `${code('Command', `${p}.command`, 1)}
				<table class="rows"><thead><tr><th>Flag</th><th>Meaning</th><th>Comes from</th><th></th></tr></thead><tbody>
				${(s.rows ?? [])
					.map(
						(_, j) => `<tr><td>${field('a', `${p}.rows.${j}.flag`, 1, 'mono')}</td>
					<td>${field('a', `${p}.rows.${j}.meaning`, 1)}${b ? field('b', `${p}.rows.${j}.meaning`, 1, 'tr') : ''}</td>
					<td>${field('a', `${p}.rows.${j}.mnemonic`, 1)}${b ? field('b', `${p}.rows.${j}.mnemonic`, 1, 'tr') : ''}</td>
					<td>${s.rows!.length > 1 ? btn(`row-del:${p}:${j}`, '&times;', 'aria-label="Remove row"') : ''}</td></tr>`
					)
					.join('')}</tbody></table>${btn(`row-add:${p}`, '+ Row')}`;
				break;
			case 'quiz':
				body = `${duo('Question', `${p}.question`, 2)}<div class="opts">
				${(s.options ?? [])
					.map(
						(_, j) => `<div class="qopt${s.answer === j ? ' right' : ''}">
					<label class="radio" title="Correct answer"><input type="radio" name="ans-${i}" data-answer="${p}:${j}" ${s.answer === j ? 'checked' : ''}><span class="mono">${String.fromCharCode(65 + j)}</span></label>
					<div class="duo${b ? '' : ' single'}">${field('a', `${p}.options.${j}`, 1)}${b ? field('b', `${p}.options.${j}`, 1) : ''}</div>
					${s.options!.length > 2 ? btn(`opt-del:${p}:${j}`, '&times;', 'aria-label="Remove option"') : ''}</div>`
					)
					.join('')}
				${(s.options?.length ?? 0) < 6 ? btn(`opt-add:${p}`, '+ Option') : ''}</div>
				${duo('Why (shown after answering)', `${p}.explanation`, 2)}`;
				break;
			case 'exercise':
				body = exercise(p, s);
				break;
		}
		return `<section class="ecard" data-type="${s.type}">
			<header><span class="mono num">${String(i + 1).padStart(2, '0')}</span><span class="mono type">${LABEL[s.type]}</span><span class="grow"></span>
			${btn(`move:${i}:-1`, icon('arrow-up', 14), `aria-label="Move up" ${i === 0 ? 'disabled' : ''}`)}
			${btn(`move:${i}:1`, icon('arrow-down', 14), `aria-label="Move down" ${i === a.sections.length - 1 ? 'disabled' : ''}`)}
			${btn(`del:${i}`, 'Delete', '', 'danger')}</header>${body}</section>`;
	}

	const adder = (at: number) =>
		`<div class="adder">${
			adding === at ? TYPES.map((t) => btn(`insert:${at}:${t}`, LABEL[t])).join('') + btn('add-cancel', 'Cancel') : btn(`add:${at}`, `${icon('plus', 14)} Add section`, '', 'plain')
		}</div>`;

	function draw() {
		const focus = document.activeElement as HTMLElement | null;
		const key = focus?.dataset?.p ? `${focus.dataset.s}|${focus.dataset.p}` : null;
		const all = results['*'];
		root!.innerHTML = `
		${cfg.busy ? `<div class="banner bad">The AI is working on this day right now. You can look, but saving is off until it is done.</div>` : ''}
		<div class="cols-head${b ? '' : ' single'}"><span>${NAME[cfg.primary]} <em>main, has the scripts</em></span>
		${b ? `<span>${NAME[cfg.other]} <em>translation</em></span>` : `<span class="dim">No ${NAME[cfg.other]} version yet. Use Translate on the course page.</span>`}</div>
		<section class="ecard head">${duo('Title', 'title', 1)}${duo('Summary', 'summary', 2)}
			<label class="inline"><span>Minutes</span><input type="number" min="5" max="180" data-s="a" data-p="estimated_minutes" data-num data-both value="${a.estimated_minutes}"></label></section>
		${a.sections.map((s, i) => adder(i) + section(s, i)).join('')}
		${adder(a.sections.length)}
		<section class="ecard" data-type="exercise"><header><span class="mono type">Challenge</span><span class="grow"></span>${a.challenge ? btn('challenge-del', 'Remove', '', 'danger') : ''}</header>
		${a.challenge ? exercise('challenge', a.challenge) : `<p class="dim">No end of day challenge. ${btn('challenge-add', '+ Add one')}</p>`}</section>
		${all ? `<section class="ecard"><header><span class="mono type">Check all</span><span class="res ${all.ok ? 'ok' : 'bad'}">${all.ok ? 'everything works' : 'something is broken'}</span></header><pre class="joblog">${esc(all.lines.join('\n'))}</pre></section>` : ''}
		<div class="savebar${dirty() ? ' dirty' : ''}">
			<span class="mono state">${message ? `<span class="${message.kind}">${esc(message.text)}</span>` : dirty() ? 'Unsaved changes' : 'No changes'}</span>
			<a class="btn small" href="${cfg.preview}" target="_blank" rel="noopener">Preview</a>
			${btn('check:', checking === '*' ? 'Checking all...' : `${icon('play', 13)} Check all in VM`, checking ? 'disabled' : '')}
			${btn('discard', 'Discard', dirty() ? '' : 'disabled')}
			${btn('save', 'Save new version', !dirty() || cfg.busy ? 'disabled' : '', 'go')}
		</div>`;
		if (key) (root!.querySelector(`[data-s="${key.split('|')[0]}"][data-p="${key.split('|')[1]}"]`) as HTMLElement | null)?.focus();
	}

	function savebar() {
		const bar = root!.querySelector('.savebar');
		if (!bar) return;
		bar.classList.toggle('dirty', dirty());
		const st = bar.querySelector('.state')!;
		if (!message) st.textContent = dirty() ? 'Unsaved changes' : 'No changes';
		(bar.querySelector('[data-act="discard"]') as HTMLButtonElement).disabled = !dirty();
		(bar.querySelector('[data-act="save"]') as HTMLButtonElement).disabled = !dirty() || cfg.busy;
	}

	root.addEventListener('input', (e) => {
		const t = e.target as HTMLInputElement;
		message = null;
		if (t.dataset.p) {
			const v = 'num' in t.dataset ? Number(t.value) : t.value;
			set(t.dataset.s === 'b' ? b : a, t.dataset.p, v);
			if ('both' in t.dataset && b) set(b, t.dataset.p, v);
		}
		savebar();
	});
	root.addEventListener('change', (e) => {
		const t = e.target as HTMLInputElement;
		if (t.dataset.concepts) {
			const v = t.value.split(/[,\s]+/).filter(Boolean);
			both((wb) => set(wb, `${t.dataset.concepts}.concepts`, [...v]));
		} else if (t.dataset.check) {
			both((wb) => set(wb, t.dataset.check!, t.checked));
		} else if (t.dataset.answer) {
			const [p, j] = t.dataset.answer.split(':');
			both((wb) => set(wb, `${p}.answer`, Number(j)));
			draw();
			return;
		}
		savebar();
	});

	const firstConcept = () => a.concepts_introduced[0] ?? a.concepts_reinforced[0] ?? 'concept.practice';
	function blank(type: Sec['type']): Sec {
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
				const ids = new Set([...a.sections.filter((s) => s.type === 'exercise').map((s) => s.id), a.challenge?.id]);
				while (ids.has(`ex-${n}`)) n++;
				const dir = `/home/user/day${a.day}-ex${n}`;
				return {
					type,
					id: `ex-${n}`,
					task: '',
					setup: `rm -rf ${dir}\nmkdir -p ${dir} /home/user/answers\nchown -R user:user ${dir} /home/user/answers`,
					check: 'echo "Not yet."; exit 1',
					solution: 'true',
					hints: [''],
					concepts: [firstConcept()]
				};
			}
		}
	}

	async function call(path: string, body: unknown) {
		const r = await fetch(cfg.base + path, { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify(body) });
		const data = await r.json().catch(() => ({ message: `HTTP ${r.status}` }));
		return { ok: r.ok, data };
	}

	async function check(id: string) {
		checking = id || '*';
		draw();
		const r = await call('/check', { workbook: a, exercise: id });
		checking = null;
		if (!r.ok) {
			message = { kind: 'bad', text: r.data.message ?? 'Check failed' };
			draw();
			return;
		}
		const d = r.data as Check;
		const out = (d.failures ?? []).map((f) => `${f.id} output:\n${(f.stdout || '').slice(0, 400)}${f.stderr ? '\n' + f.stderr.slice(0, 300) : ''}`.trim());
		const lines = [...(d.log ?? []), ...out];
		if (id) results[id] = { ok: d.ok, lines };
		else {
			results['*'] = { ok: d.ok, lines };
			(d.outputs ?? []).forEach((o, i) => {
				if (o === null) return;
				both((wb) => {
					const s = wb.sections[i];
					if (s?.type === 'example') s.output = o;
				});
			});
		}
		draw();
	}

	root.addEventListener('click', async (e) => {
		const el = (e.target as HTMLElement).closest('[data-act]') as HTMLElement | null;
		if (!el) return;
		const [act, x, y] = el.dataset.act!.split(':');
		const n = Number(x);
		message = null;
		switch (act) {
			case 'add':
				adding = n;
				break;
			case 'add-cancel':
				adding = null;
				break;
			case 'insert': {
				const s = blank(y as Sec['type']);
				both((wb) => wb.sections.splice(n, 0, clone(s)));
				adding = null;
				break;
			}
			case 'del':
				if (a.sections.length <= 3) {
					message = { kind: 'bad', text: 'A day needs at least 3 sections.' };
					break;
				}
				if (await ask({ title: 'Delete this section?', body: 'It goes from both languages.', yes: 'Delete', danger: true })) both((wb) => wb.sections.splice(n, 1));
				break;
			case 'move': {
				const j = n + Number(y);
				if (j < 0 || j >= a.sections.length) break;
				both((wb) => {
					const [s] = wb.sections.splice(n, 1);
					wb.sections.splice(j, 0, s);
				});
				break;
			}
			case 'hint-add':
				both((wb) => (get(wb, x) as Sec).hints!.push(''));
				break;
			case 'hint-del':
				both((wb) => (get(wb, x) as Sec).hints!.splice(Number(y), 1));
				break;
			case 'row-add':
				both((wb) => (get(wb, x) as Sec).rows!.push({ flag: '', meaning: '', mnemonic: '' }));
				break;
			case 'row-del':
				both((wb) => (get(wb, x) as Sec).rows!.splice(Number(y), 1));
				break;
			case 'opt-add':
				both((wb) => (get(wb, x) as Sec).options!.push(''));
				break;
			case 'opt-del':
				both((wb) => {
					const s = get(wb, x) as Sec;
					s.options!.splice(Number(y), 1);
					if ((s.answer ?? 0) >= s.options!.length) s.answer = 0;
				});
				break;
			case 'challenge-add': {
				const ex = blank('exercise');
				ex.id = 'challenge';
				both((wb) => (wb.challenge = clone(ex)));
				break;
			}
			case 'challenge-del':
				if (await ask({ title: 'Remove the challenge?', body: 'It goes from both languages.', yes: 'Remove', danger: true })) both((wb) => delete wb.challenge);
				break;
			case 'check':
				await check(x);
				return;
			case 'discard':
				if (!(await ask({ title: 'Throw away your changes?', body: 'The last saved version comes back.', yes: 'Throw away', danger: true }))) return;
				[a, b] = JSON.parse(saved);
				break;
			case 'save': {
				el.textContent = 'Saving...';
				(el as HTMLButtonElement).disabled = true;
				const r = await call('/save', { [cfg.primary]: a, ...(b ? { [cfg.other]: b } : {}) });
				if (r.ok) {
					saved = JSON.stringify([a, b]);
					location.href = `${cfg.base}?ok=${encodeURIComponent(`Saved as version ${r.data.version}`)}`;
					return;
				}
				message = { kind: 'bad', text: r.data.message ?? 'Save failed' };
				break;
			}
		}
		draw();
	});

	addEventListener('beforeunload', (e) => {
		if (dirty()) e.preventDefault();
	});
	draw();
}

// Tabs: Edit, History, JSON.
const tabs = document.querySelectorAll<HTMLButtonElement>('[role="tab"][data-tab]');
const show = (name: string) => {
	tabs.forEach((t) => t.setAttribute('aria-selected', String(t.dataset.tab === name)));
	document.querySelectorAll<HTMLElement>('[data-panel]').forEach((p) => (p.hidden = p.dataset.panel !== name));
};
tabs.forEach((t) =>
	t.addEventListener('click', () => {
		show(t.dataset.tab!);
		history.replaceState(null, '', `?tab=${t.dataset.tab}`);
	})
);
show(new URLSearchParams(location.search).get('tab') || 'edit');

document.querySelectorAll<HTMLButtonElement>('[data-copy]').forEach((b) =>
	b.addEventListener('click', async () => {
		await navigator.clipboard.writeText(document.getElementById(b.dataset.copy!)!.textContent!);
		const html = b.innerHTML;
		b.innerHTML = `${icon('check', 14)} Copied`;
		setTimeout(() => (b.innerHTML = html), 1500);
	})
);
