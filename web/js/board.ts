// Admin path board: drag courses to reorder a subject's path, drag them to
// another column to move subject, and drag subject rows on /admin/subjects.
// Mouse and touch use pointer events; the keyboard uses Space and arrows.

import { ask } from './ui';

const $$ = <E extends Element = HTMLElement>(s: string, root: ParentNode = document) => [...root.querySelectorAll<E>(s)];

async function post(url: string, body: unknown): Promise<{ ok: boolean; error?: string; course?: number; need?: number }> {
	const r = await fetch(url, { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify(body) });
	const t = await r.text();
	try {
		return JSON.parse(t);
	} catch {
		return { ok: r.ok, error: r.ok ? undefined : t.trim() || 'Save failed.' };
	}
}

// ---------- toast with undo ----------
const toastBox = document.querySelector<HTMLElement>('[data-toast]');
let toastT = 0;
function toast(text: string, undo?: () => void, err = false) {
	if (!toastBox) return;
	toastBox.querySelector('[data-toast-text]')!.textContent = text;
	const b = toastBox.querySelector<HTMLButtonElement>('[data-undo]')!;
	b.hidden = !undo;
	b.onclick = () => {
		toastBox.hidden = true;
		undo?.();
	};
	toastBox.classList.toggle('err', err);
	toastBox.hidden = false;
	clearTimeout(toastT);
	toastT = window.setTimeout(() => (toastBox.hidden = true), 6000);
}

const say = (t: string) => {
	const s = document.querySelector('[data-board-say]');
	if (s) s.textContent = t;
};

// ---------- course board ----------
const board = document.querySelector<HTMLElement>('[data-board]');

type Snap = Map<HTMLElement, HTMLElement[]>; // list -> cards

function snap(): Snap {
	const m: Snap = new Map();
	for (const l of $$('[data-list]', board!)) m.set(l, $$('.bcard', l));
	return m;
}
function restore(s: Snap) {
	for (const [l, cards] of s) l.replaceChildren(...cards);
	refresh();
}

const colOf = (el: Element) => el.closest<HTMLElement>('.bcol')!;
const idsOf = (list: HTMLElement) => $$('.bcard', list).map((c) => Number(c.dataset.id));

// numbers, counts, empty notes and prerequisite warnings
function refresh(): { card: HTMLElement; need: number } | null {
	let first: { card: HTMLElement; need: number } | null = null;
	for (const col of $$('.bcol', board!)) {
		const list = col.querySelector<HTMLElement>('[data-list]')!;
		const cards = $$('.bcard', list);
		cards.forEach((c, i) => (c.querySelector('[data-n]')!.textContent = String(i + 1)));
		col.querySelector('[data-bcol-n]')!.textContent = String(cards.length);
		col.querySelector<HTMLElement>('[data-empty]')!.hidden = cards.length > 0;
		const at = new Map(cards.map((c, i) => [Number(c.dataset.id), i]));
		for (const [i, c] of cards.entries()) {
			let bad = 0;
			for (const n of (c.dataset.needs || '').split(',').filter(Boolean).map(Number)) {
				const j = at.get(n);
				if (j !== undefined && j > i) bad = bad || n;
			}
			for (const chip of $$('.need', c)) chip.classList.toggle('bad', Number(chip.dataset.need) === bad);
			c.classList.toggle('bad', !!bad);
			const w = c.querySelector<HTMLElement>('[data-warn]')!;
			w.hidden = !bad;
			if (bad && !first) first = { card: c, need: bad };
		}
	}
	return first;
}

// Show the fix buttons on a card that sits above a course it needs.
function offerFix(card: HTMLElement, need: number, before: Snap) {
	const w = card.querySelector<HTMLElement>('[data-warn]')!;
	const needTitle = board!.querySelector<HTMLElement>(`.bcard[data-id="${need}"]`)?.dataset.title ?? 'a course';
	w.replaceChildren();
	const p = document.createElement('span');
	p.textContent = `Needs "${needTitle}" first, so learners would still see it below that course.`;
	const row = document.createElement('div');
	row.className = 'row-actions';
	const back = Object.assign(document.createElement('button'), { type: 'button', className: 'btn small', textContent: 'Put it back' });
	const drop = Object.assign(document.createElement('button'), { type: 'button', className: 'btn small danger', textContent: 'Remove this need' });
	back.onclick = () => restore(before);
	drop.onclick = async () => {
		const ok = await ask({ title: 'Remove this need?', body: `"${card.dataset.title}" will no longer need "${needTitle}". The AI uses needs as memory, so later days may repeat less of it.`, yes: 'Remove', danger: true });
		if (!ok) return;
		const r = await post('/admin/api/path/unneed', { id: Number(card.dataset.id), need });
		if (!r.ok) return toast(r.error || 'Could not remove it.', undefined, true);
		card.dataset.needs = (card.dataset.needs || '').split(',').filter((x) => x && Number(x) !== need).join(',');
		card.querySelector(`.need[data-need="${need}"]`)?.remove();
		await save(colOf(card), before);
	};
	row.append(back, drop);
	w.append(p, row);
}

// Save one column. before is what Undo goes back to.
async function save(col: HTMLElement, before: Snap, msg = 'Order saved.', undoFirst?: () => Promise<void>) {
	const bad = refresh();
	if (bad) {
		offerFix(bad.card, bad.need, before);
		say('Not saved: a course is above a course it needs.');
		return;
	}
	const list = col.querySelector<HTMLElement>('[data-list]')!;
	const r = await post('/admin/api/path/order', { subject: col.dataset.subject, ids: idsOf(list) });
	if (!r.ok) {
		restore(before);
		toast(r.error || 'Not saved.', undefined, true);
		return;
	}
	say(msg);
	toast(msg, async () => {
		await undoFirst?.();
		restore(before);
		for (const l of before.keys()) {
			const c = colOf(l);
			if (idsOf(l).length) await post('/admin/api/path/order', { subject: c.dataset.subject, ids: idsOf(l) });
		}
		say('Undone.');
	});
}

// Finish a drop: same column saves the order; another column moves subject.
async function finish(card: HTMLElement, from: HTMLElement, before: Snap) {
	const to = colOf(card);
	if (to === from) {
		const was = before.get(from.querySelector<HTMLElement>('[data-list]')!)!;
		const now = $$('.bcard', from.querySelector<HTMLElement>('[data-list]')!);
		if (was.every((c, i) => c === now[i])) return refresh();
		return save(to, before);
	}
	const ok = await ask({
		title: `Move to ${to.dataset.title}?`,
		body: `"${card.dataset.title}" moves to ${to.dataset.title}. Its days stay as they are. New days and suggestions follow the ${to.dataset.title} rules.`,
		yes: 'Move'
	});
	if (!ok) return restore(before);
	const r = await post('/admin/api/path/move', { id: Number(card.dataset.id), to: to.dataset.subject });
	if (!r.ok) {
		restore(before);
		return toast(r.error || 'Could not move it.', undefined, true);
	}
	// Needs inside the old subject no longer apply on this board.
	const needs = card.dataset.needs || '';
	card.dataset.needs = '';
	await save(to, before, `Moved to ${to.dataset.title}.`, async () => {
		await post('/admin/api/path/move', { id: Number(card.dataset.id), to: from.dataset.subject });
		card.dataset.needs = needs;
	});
	const fromList = from.querySelector<HTMLElement>('[data-list]')!;
	if (idsOf(fromList).length) await post('/admin/api/path/order', { subject: from.dataset.subject, ids: idsOf(fromList) });
}

if (board) {
	refresh();

	// ----- pointer drag (mouse, pen, touch) -----
	let drag: { card: HTMLElement; from: HTMLElement; before: Snap; dx: number; dy: number; started: boolean; x: number; y: number; ghost?: HTMLElement } | null = null;

	const placeAt = (x: number, y: number) => {
		const d = drag!;
		const under = document.elementFromPoint(x, y);
		const col = under?.closest<HTMLElement>('.bcol');
		$$('.bcol', board).forEach((c) => c.classList.toggle('drop-here', c === col && c !== d.from));
		if (!col) return;
		const list = col.querySelector<HTMLElement>('[data-list]')!;
		const others = $$('.bcard', list).filter((c) => c !== d.card);
		const next = others.find((c) => {
			const r = c.getBoundingClientRect();
			return y < r.top + r.height / 2;
		});
		if (next) list.insertBefore(d.card, next);
		else list.append(d.card);
	};

	board.addEventListener('pointerdown', (e) => {
		const card = (e.target as Element).closest<HTMLElement>('.bcard');
		if (!card || e.button !== 0 || (e.target as Element).closest('a, button')) return;
		// on touch screens only the grip drags, so the page can still scroll
		if (e.pointerType === 'touch' && !(e.target as Element).closest('.bc-grip')) return;
		const r = card.getBoundingClientRect();
		drag = { card, from: colOf(card), before: snap(), dx: e.clientX - r.left, dy: e.clientY - r.top, started: false, x: e.clientX, y: e.clientY };
	});
	window.addEventListener('pointermove', (e) => {
		if (!drag) return;
		if (!drag.started) {
			if (Math.hypot(e.clientX - drag.x, e.clientY - drag.y) < 6) return;
			drag.started = true;
			const g = drag.card.cloneNode(true) as HTMLElement;
			const r = drag.card.getBoundingClientRect();
			g.classList.add('lifted');
			Object.assign(g.style, { position: 'fixed', width: r.width + 'px', pointerEvents: 'none', zIndex: '60', margin: '0' });
			g.style.setProperty('--sa', getComputedStyle(drag.card).getPropertyValue('--sa'));
			document.body.append(g);
			drag.ghost = g;
			drag.card.classList.add('dragging');
			document.body.style.userSelect = 'none';
		}
		e.preventDefault();
		drag.ghost!.style.left = e.clientX - drag.dx + 'px';
		drag.ghost!.style.top = e.clientY - drag.dy + 'px';
		placeAt(e.clientX, e.clientY);
		// scroll near the edges
		if (e.clientY < 70) window.scrollBy(0, -12);
		else if (e.clientY > innerHeight - 70) window.scrollBy(0, 12);
	});
	const end = () => {
		if (!drag) return;
		const d = drag;
		drag = null;
		document.body.style.userSelect = '';
		$$('.bcol', board).forEach((c) => c.classList.remove('drop-here'));
		if (!d.started) return;
		d.ghost?.remove();
		d.card.classList.remove('dragging');
		void finish(d.card, d.from, d.before);
	};
	window.addEventListener('pointerup', end);
	window.addEventListener('pointercancel', () => {
		if (drag?.started) restore(drag.before);
		drag?.ghost?.remove();
		drag?.card.classList.remove('dragging');
		drag = null;
	});
	// no native drag image; pointer events do the work
	board.addEventListener('dragstart', (e) => e.preventDefault());
	// touch: keep the page from scrolling while a card is held
	board.addEventListener('touchmove', (e) => drag?.started && e.preventDefault(), { passive: false });

	// ----- keyboard -----
	let held: { card: HTMLElement; from: HTMLElement; before: Snap } | null = null;
	board.addEventListener('keydown', (e) => {
		const card = (e.target as Element).closest<HTMLElement>('.bcard');
		if (!card || (e.target as Element).closest('a, button')) return;
		const list = card.parentElement as HTMLElement;
		if (e.key === ' ' || e.key === 'Enter') {
			e.preventDefault();
			if (!held) {
				held = { card, from: colOf(card), before: snap() };
				card.classList.add('lifted');
				say(`Picked up ${card.dataset.title}. Use arrows, then Space to drop.`);
			} else {
				const h = held;
				held = null;
				card.classList.remove('lifted');
				void finish(h.card, h.from, h.before);
			}
			return;
		}
		if (e.key === 'Escape' && held) {
			restore(held.before);
			held.card.classList.remove('lifted');
			held.card.focus();
			held = null;
			say('Cancelled.');
			return;
		}
		if (!held) return;
		const cols = $$('.bcol', board);
		const ci = cols.indexOf(colOf(card));
		if (e.key === 'ArrowUp' && card.previousElementSibling) list.insertBefore(card, card.previousElementSibling);
		else if (e.key === 'ArrowDown' && card.nextElementSibling) list.insertBefore(card.nextElementSibling, card);
		else if ((e.key === 'ArrowLeft' && ci > 0) || (e.key === 'ArrowRight' && ci < cols.length - 1)) {
			cols[ci + (e.key === 'ArrowLeft' ? -1 : 1)].querySelector('[data-list]')!.append(card);
		} else return;
		e.preventDefault();
		card.focus();
		refresh();
		const pos = $$('.bcard', card.parentElement!).indexOf(card) + 1;
		say(`${colOf(card).dataset.title}, position ${pos}.`);
	});
}

// ---------- subject rows on /admin/subjects ----------
const tbody = document.querySelector<HTMLElement>('[data-subject-rows]');
if (tbody) {
	let row: HTMLElement | null = null;
	let before: HTMLElement[] = [];
	tbody.addEventListener('pointerdown', (e) => {
		const grip = (e.target as Element).closest('.bc-grip');
		if (!grip) return;
		e.preventDefault();
		row = grip.closest('tr');
		before = $$('tr', tbody);
		row?.classList.add('dragging');
	});
	window.addEventListener('pointermove', (e) => {
		if (!row) return;
		e.preventDefault();
		const next = $$('tr', tbody).find((r) => r !== row && e.clientY < r.getBoundingClientRect().top + r.offsetHeight / 2);
		if (next) tbody.insertBefore(row, next);
		else tbody.append(row);
	});
	const saveRows = async () => {
		const ids = $$('tr', tbody).map((r) => r.dataset.id!);
		if (ids.join() === before.map((r) => r.dataset.id).join()) return;
		$$('tr', tbody).forEach((r, i) => (r.querySelector('[data-pos]')!.textContent = String(i)));
		const r = await post('/admin/api/subjects/order', { ids });
		const old = before;
		if (!r.ok) {
			tbody.replaceChildren(...old);
			return toast(r.error || 'Not saved.', undefined, true);
		}
		toast('Subject order saved.', async () => {
			tbody.replaceChildren(...old);
			old.forEach((r, i) => (r.querySelector('[data-pos]')!.textContent = String(i)));
			await post('/admin/api/subjects/order', { ids: old.map((r) => r.dataset.id) });
		});
	};
	window.addEventListener('pointerup', () => {
		if (!row) return;
		row.classList.remove('dragging');
		row = null;
		void saveRows();
	});
	// keyboard: focus the grip, then Alt+arrow keys
	tbody.addEventListener('keydown', (e) => {
		const grip = (e.target as Element).closest<HTMLElement>('.bc-grip');
		if (!grip || !(e.key === 'ArrowUp' || e.key === 'ArrowDown')) return;
		const tr = grip.closest('tr')!;
		before = $$('tr', tbody);
		if (e.key === 'ArrowUp' && tr.previousElementSibling) tbody.insertBefore(tr, tr.previousElementSibling);
		else if (e.key === 'ArrowDown' && tr.nextElementSibling) tbody.insertBefore(tr.nextElementSibling, tr);
		else return;
		e.preventDefault();
		grip.focus();
		void saveRows();
	});
}
