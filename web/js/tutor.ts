// The AI helper: select lesson text (Learn step or course page), press Ask,
// and a side panel explains it. Not on Practice or Quiz: the button hides and
// the panel closes while those steps are open (day.ts toggles `hidden` on
// section.step, which this file watches).

type Budget = { on: boolean; blocked: boolean; limit: number[]; used: number[]; left: number; over: boolean; free_at?: string };
type Turn = { q: string; a: string };

const root = document.getElementById('tutor');
if (root) init(root);

function init(root: HTMLElement) {
	const $ = <E extends HTMLElement = HTMLElement>(id: string) => document.getElementById(id) as E | null;
	const T: Record<string, string> = JSON.parse($('tutor-t')?.textContent ?? '{}');
	const kind = root.dataset.kind as 'day' | 'course';
	const id = Number(root.dataset.id);
	const lang = root.dataset.lang ?? 'ka';
	const signed = root.hasAttribute('data-signed');
	const fab = $<HTMLButtonElement>('tutor-fab')!;
	const openBtn = $<HTMLButtonElement>('tutor-open')!;
	const panel = $('tutor-panel')!;
	const closeBtn = $<HTMLButtonElement>('tutor-close')!;
	const form = $<HTMLFormElement>('tutor-form');
	const input = $<HTMLTextAreaElement>('tutor-q');
	const log = $('tutor-log');
	const quote = $('tutor-quote');
	const quoteT = $('tutor-quote-t');
	const newBtn = $<HTMLButtonElement>('tutor-new');
	const meter = $('tutor-meter');
	const meterI = $('tutor-meter-i');
	const leftEl = $('tutor-left');
	const send = $<HTMLButtonElement>('tutor-send');
	const reduced = matchMedia('(prefers-reduced-motion: reduce)').matches;

	// Where selections count.
	const learn = document.querySelector<HTMLElement>('section.step[data-step="learn"]');
	const areas = kind === 'day' ? [learn, document.querySelector<HTMLElement>('.day-head')] : [...document.querySelectorAll<HTMLElement>('.course-top, .course-body')];
	const inArea = (n: Node | null) => !!n && areas.some((a) => a && a.contains(n));
	const active = () => kind === 'course' || (!!learn && !learn.hidden);

	// The visible button sits in the page header (keyboard path).
	const slot = document.querySelector(kind === 'day' ? '.day-head .day-meta' : '.course-top .facts');
	if (slot) slot.append(openBtn);
	else openBtn.classList.add('floating');

	let selText = '';
	let topic = ''; // the selection the conversation is about
	let history: Turn[] = [];
	let busy = false;
	let off = false; // the admin turned the helper off

	// ---------- selection and the floating Ask ----------
	const current = () => {
		const s = getSelection();
		if (!s || s.isCollapsed || s.rangeCount === 0) return null;
		const text = s.toString().replace(/\s+/g, ' ').trim();
		if (text.length < 3) return null;
		const r = s.getRangeAt(0);
		if (!inArea(r.commonAncestorContainer)) return null;
		return { text: text.slice(0, 600), range: r };
	};
	const hideFab = () => {
		fab.hidden = true;
	};
	const placeFab = () => {
		const c = active() && !off ? current() : null;
		if (!c) return hideFab();
		selText = c.text;
		const rects = c.range.getClientRects();
		const last = rects[rects.length - 1] ?? c.range.getBoundingClientRect();
		fab.hidden = false;
		const w = fab.offsetWidth || 80;
		const x = Math.min(Math.max(8, last.right - w / 2), innerWidth - w - 8);
		let y = last.bottom + 8;
		if (y + 40 > innerHeight) y = Math.max(8, last.top - 44);
		fab.style.left = `${x}px`;
		fab.style.top = `${y}px`;
	};
	let t: number | undefined;
	document.addEventListener('selectionchange', () => {
		clearTimeout(t);
		t = window.setTimeout(placeFab, 180);
	});
	addEventListener('scroll', () => !fab.hidden && placeFab(), { passive: true, capture: true });
	addEventListener('resize', () => !fab.hidden && placeFab());
	// Keep the selection when the button is pressed.
	fab.addEventListener('pointerdown', (e) => e.preventDefault());
	fab.addEventListener('click', () => {
		hideFab();
		open(selText);
	});
	openBtn.addEventListener('pointerdown', () => {
		selText = current()?.text ?? '';
	});
	openBtn.addEventListener('click', () => {
		if (!panel.hidden) return close();
		open(current()?.text ?? selText);
	});

	// ---------- the panel ----------
	function open(sel: string) {
		if (!active() || off) return;
		if (sel && sel !== topic) reset();
		if (sel) {
			topic = sel;
			if (quote && quoteT) {
				quoteT.textContent = sel;
				quote.hidden = false;
			}
		}
		panel.hidden = false;
		document.body.classList.add('tutor-on');
		openBtn.setAttribute('aria-expanded', 'true');
		if (!reduced) {
			panel.classList.remove('in');
			void panel.offsetWidth;
			panel.classList.add('in');
		}
		(input ?? panel.querySelector<HTMLElement>('a.btn') ?? closeBtn).focus({ preventScroll: true });
		if (signed) refreshBudget();
	}
	function close() {
		if (panel.hidden) return;
		const inside = panel.contains(document.activeElement);
		panel.hidden = true;
		document.body.classList.remove('tutor-on');
		openBtn.setAttribute('aria-expanded', 'false');
		if (inside && active()) openBtn.focus({ preventScroll: true });
	}
	function reset() {
		history = [];
		topic = '';
		if (log) log.querySelectorAll('.tp-msg').forEach((m) => m.remove());
		if (quote) quote.hidden = true;
		if (newBtn) newBtn.hidden = true;
		const hint = log?.querySelector<HTMLElement>('.tp-hint');
		if (hint) hint.hidden = false;
	}
	closeBtn.addEventListener('click', close);
	newBtn?.addEventListener('click', () => {
		reset();
		input?.focus();
	});
	panel.addEventListener('keydown', (e) => {
		if (e.key === 'Escape') {
			e.stopPropagation();
			close();
		}
	});

	// Practice and Quiz: no helper.
	const sync = () => {
		const on = active();
		openBtn.hidden = !on || off;
		if (!on) {
			hideFab();
			close();
		}
	};
	if (learn) new MutationObserver(sync).observe(learn, { attributes: true, attributeFilter: ['hidden'] });
	const body = document.getElementById('day-body');
	if (body) new MutationObserver(sync).observe(body, { attributes: true, attributeFilter: ['hidden'] });
	sync();

	// ---------- asking ----------
	const fmtTime = (iso?: string) => {
		if (!iso) return '';
		const d = new Date(iso);
		const sameDay = d.toDateString() === new Date().toDateString();
		const loc = lang === 'ka' ? 'ka-GE' : 'en-GB';
		return new Intl.DateTimeFormat(loc, sameDay ? { hour: '2-digit', minute: '2-digit' } : { weekday: 'short', hour: '2-digit', minute: '2-digit' }).format(d);
	};
	const showBudget = (b?: Budget) => {
		if (!b || !meter || !meterI || !leftEl) return;
		if (!b.on) {
			off = true;
			close();
			hideFab();
			openBtn.hidden = true;
			return;
		}
		meter.hidden = false;
		meterI.style.setProperty('--p', String(b.left));
		meter.classList.toggle('low', b.left <= 20);
		leftEl.textContent = (T.left ?? '{n}%').replace('{n}', String(b.left));
	};
	let budgetAt = 0;
	async function refreshBudget() {
		if (Date.now() - budgetAt < 30_000) return;
		budgetAt = Date.now();
		try {
			const r = await fetch('/api/tutor', { headers: { accept: 'application/json' } });
			if (r.ok) showBudget((await r.json()).budget);
		} catch {
			/* the meter is optional */
		}
	}
	const bubble = (cls: string, html?: string, text?: string) => {
		const el = document.createElement('div');
		el.className = `tp-msg ${cls}`;
		if (html !== undefined) el.innerHTML = html;
		else el.textContent = text ?? '';
		log?.append(el);
		log?.querySelector<HTMLElement>('.tp-hint')?.setAttribute('hidden', '');
		el.scrollIntoView({ block: 'nearest', behavior: reduced ? 'auto' : 'smooth' });
		return el;
	};

	async function ask() {
		if (busy || !input) return;
		const q = input.value.trim();
		if (!q && !topic) {
			input.focus();
			return;
		}
		busy = true;
		send?.setAttribute('aria-busy', 'true');
		if (send) send.disabled = true;
		const shown = q || T.defaultQ || '';
		const you = bubble('you', undefined, shown);
		you.setAttribute('aria-label', T.you ?? '');
		input.value = '';
		const wait = bubble('ai wait', undefined, T.thinking);
		try {
			const r = await fetch('/api/tutor', {
				method: 'POST',
				headers: { 'content-type': 'application/json' },
				body: JSON.stringify({ [kind === 'day' ? 'day_id' : 'course_id']: id, lang, selection: topic, question: q, history }),
			});
			const j = await r.json().catch(() => ({}));
			if (r.ok && j.html) {
				wait.classList.remove('wait');
				wait.classList.add('prose');
				wait.innerHTML = j.html;
				// Show the answer from its first line (the log scrolls, not the page).
				if (log) log.scrollBy({ top: wait.getBoundingClientRect().top - log.getBoundingClientRect().top - 8, behavior: reduced ? 'auto' : 'smooth' });
				history.push({ q: shown, a: j.answer });
				history = history.slice(-3);
				if (newBtn) newBtn.hidden = false;
			} else {
				wait.classList.replace('wait', 'err');
				let msg: string = j.message || T.error;
				if (j.error === 'tutorLimit') msg = msg.replace('{t}', fmtTime(j.free_at));
				wait.textContent = msg;
				if (!q) you.remove();
				else input.value = q;
			}
			if (j.budget) {
				budgetAt = Date.now();
				showBudget(j.budget);
			}
		} catch {
			wait.classList.replace('wait', 'err');
			wait.textContent = T.error;
			input.value = q;
		} finally {
			busy = false;
			send?.removeAttribute('aria-busy');
			if (send) send.disabled = false;
			input.focus({ preventScroll: true });
		}
	}
	form?.addEventListener('submit', (e) => {
		e.preventDefault();
		ask();
	});
	input?.addEventListener('keydown', (e) => {
		if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) {
			e.preventDefault();
			ask();
		}
	});
	if (signed) refreshBudget();
}
