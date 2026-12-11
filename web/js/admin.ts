// Admin: live job card (polls every 2 s while something runs), and
// buttons that show their own pending state after a click.

import { wireConfirms, wireFolds, wireSidebars } from './ui';
import './board';

wireConfirms();
wireSidebars();
wireFolds();

type Progress = { step: string; current: number; total: number; label: string; at: number };
type Live = {
	job: { id: number; type: string; courseId?: number; dayId?: number; progress: Progress | null; log: string[]; since: number } | null;
	queued: number;
	done: number[];
};

const box = document.getElementById('live') as HTMLElement | null;
const names: Record<string, string> = {
	plan_course: 'Planning a course',
	write_day: 'Writing a day',
	translate_day: 'Translating a day',
	generate_course: 'Writing a course',
	suggest_courses: 'Asking the AI for ideas',
	write_review: 'Writing a review workbook',
	placement_bank: 'Writing a placement test',
	recheck_days: 'Re-checking days in the lab',
	draft_cast: 'Drafting a subject cast'
};

const bar = (a: number, b: number, w = 20) => {
	const n = b > 0 ? Math.min(w, Math.floor((a * w) / b)) : 0;
	return '[' + '#'.repeat(n) + '-'.repeat(w - n) + ']';
};
const clock = (ms: number) => {
	const s = Math.max(0, Math.floor(ms / 1000));
	return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`;
};
const esc = (s: string) => s.replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' })[c]!);

let seen = new Set<number>();
let wasRunning = false;
let last: Live | null = null;

function draw() {
	if (!box) return;
	const j = last?.job;
	if (!j) {
		box.hidden = true;
		return;
	}
	const p = j.progress;
	box.hidden = false;
	box.innerHTML = `<div class="live-top"><span class="dot"></span><b>${esc(p?.label || names[j.type] || j.type)}</b>
		<a class="mono" href="/admin/jobs/${j.id}">#${j.id} ${esc(j.type)}</a>
		<span class="mono dim">${clock(Date.now() - j.since)}</span>
		${last!.queued ? `<span class="mono dim">${last!.queued} waiting</span>` : ''}</div>
		${p && p.total ? `<div class="mono live-bar">${bar(p.current, p.total)} ${p.current}/${p.total}</div>` : ''}
		<pre class="mono live-log">${j.log.map(esc).join('\n')}</pre>`;
}

async function poll() {
	try {
		const r = await fetch('/admin/api/live', { cache: 'no-store' });
		if (r.ok) {
			last = (await r.json()) as Live;
			const fresh = last.done.filter((id) => !seen.has(id));
			last.done.forEach((id) => seen.add(id));
			draw();
			// A job ended while this page was open: reload once to show the result.
			if (wasRunning && fresh.length && !document.querySelector('form :focus, details[open] form')) location.reload();
			wasRunning = !!last.job || last.queued > 0;
		}
	} catch {
		/* offline: try again later */
	}
	setTimeout(poll, last?.job || last?.queued ? 2000 : 8000);
}

if (box) {
	void fetch('/admin/api/live', { cache: 'no-store' })
		.then((r) => r.json())
		.then((l: Live) => {
			l.done.forEach((id) => seen.add(id));
			last = l;
			wasRunning = !!l.job || l.queued > 0;
			draw();
		})
		.finally(() => setTimeout(poll, 2000));
	setInterval(draw, 1000);
}

// Pending state: the clicked button says what is happening and stays disabled.
document.addEventListener('submit', (e) => {
	const f = e.target as HTMLFormElement;
	const b = (e.submitter as HTMLButtonElement | null) ?? f.querySelector('button');
	if (!b || e.defaultPrevented) return;
	if (b.dataset.pending) b.textContent = b.dataset.pending;
	setTimeout(() => (b.disabled = true));
});

// ---- Popup menus (popover) and dialogs ----

// Place an open menu under the button that opened it, flipped to fit.
document.addEventListener(
	'toggle',
	(e) => {
		const m = e.target as HTMLElement;
		if (!m.classList?.contains('menu') || (e as ToggleEvent).newState !== 'open') return;
		const b = document.querySelector<HTMLElement>(`[popovertarget="${m.id}"]`);
		if (!b) return;
		const r = b.getBoundingClientRect();
		const w = m.offsetWidth;
		const h = m.offsetHeight;
		let left = r.right - w;
		if (left < 8) left = Math.min(r.left, innerWidth - w - 8);
		let top = r.bottom + 6;
		if (top + h > innerHeight - 8 && r.top - h - 6 > 8) top = r.top - h - 6;
		m.style.left = `${Math.max(8, left)}px`;
		m.style.top = `${top}px`;
		(m.querySelector('a, button:not(:disabled)') as HTMLElement | null)?.focus();
	},
	true
);
// Menus are fixed to the viewport: close them on scroll.
addEventListener('scroll', () => document.querySelectorAll<HTMLElement>('.menu:popover-open').forEach((m) => m.hidePopover()), { passive: true });

document.addEventListener('click', (e) => {
	const t = e.target as HTMLElement;
	const open = t.closest<HTMLElement>('[data-open]');
	if (open) {
		document.querySelectorAll<HTMLElement>('.menu:popover-open').forEach((m) => m.hidePopover());
		const d = document.getElementById(open.dataset.open!) as HTMLDialogElement | null;
		d?.showModal();
		(d?.querySelector('textarea, input:not([type=hidden]), select') as HTMLElement | null)?.focus();
		return;
	}
	// A suggestion fills the one-prompt box of the new course dialog.
	const idea = t.closest<HTMLElement>('[data-idea]');
	if (idea) {
		const f = document.getElementById('np-form') as HTMLFormElement | null;
		if (f) {
			const ta = f.querySelector<HTMLTextAreaElement>('textarea[name=prompt]')!;
			ta.value = idea.dataset.ideaText ?? '';
			(f.querySelector('input[name=ideaId]') as HTMLInputElement).value = idea.dataset.idea ?? '';
			const sel = f.querySelector<HTMLSelectElement>('select[name=subjectId]');
			if (sel) sel.value = idea.dataset.ideaSubject ?? '';
			document.querySelectorAll('[data-idea]').forEach((x) => x.classList.toggle('on', x === idea));
			ta.focus();
		}
		return;
	}
	if (t.closest('[data-close]')) {
		(t.closest('dialog') as HTMLDialogElement | null)?.close();
		return;
	}
	// A click on the dark area around a dialog closes it.
	if (t instanceof HTMLDialogElement && t.open) {
		const r = t.getBoundingClientRect();
		if (e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom) t.close();
	}
});

// ?idea=N opens the new course dialog with that idea filled in.
const auto = document.querySelector<HTMLDialogElement>('dialog[data-autoopen]');
if (auto) {
	auto.showModal();
	const u = new URL(location.href);
	u.searchParams.delete('idea');
	u.searchParams.delete('new');
	history.replaceState(null, '', u.pathname + u.search);
}

// New course form: prereqs from another subject than the chosen one get a tag.
for (const sel of document.querySelectorAll<HTMLSelectElement>('select[data-subj-select]')) {
	const sync = () =>
		sel.form?.querySelectorAll<HTMLElement>('.stag[data-subj]').forEach((t) => (t.hidden = t.dataset.subj === sel.value));
	sel.addEventListener('change', sync);
}

// Subject form: the glyph preview follows the glyph and accent fields.
const preview = document.querySelector<HTMLElement>('[data-glyph-preview]');
if (preview) {
	const form = preview.closest('form')!;
	const glyph = form.querySelector<HTMLInputElement>('input[name=glyph]')!;
	const sync = () => {
		preview.textContent = glyph.value || '?';
		const c = form.querySelector<HTMLInputElement>('input[name=accent]:checked');
		if (c) preview.style.setProperty('--sa', c.value);
	};
	form.addEventListener('input', sync);
	form.addEventListener('change', sync);
}
