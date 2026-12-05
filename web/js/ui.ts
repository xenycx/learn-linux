// Small shared UI: the confirm dialog, collapsible sidebars and the coin chip.
const reduced = matchMedia('(prefers-reduced-motion: reduce)').matches;

function dialog(): HTMLDialogElement {
	let d = document.querySelector<HTMLDialogElement>('dialog[data-ask]');
	if (d) return d;
	// Pages without the base layout (admin) get one on first use.
	d = document.createElement('dialog');
	d.className = 'ask';
	d.dataset.ask = '';
	d.setAttribute('aria-labelledby', 'ask-h');
	d.innerHTML = `<form method="dialog"><h2 id="ask-h" data-ask-title></h2><div class="ask-body" data-ask-body></div>
		<div class="ask-acts"><button class="btn plain" value="no" data-ask-no>Cancel</button><button class="btn go" value="yes" data-ask-yes autofocus>OK</button></div></form>`;
	document.body.append(d);
	return d;
}

export type AskOpts = { title: string; body?: string | Node; yes?: string; no?: string; danger?: boolean };

/** A modal yes or no question. Resolves true on yes. */
export function ask(o: AskOpts): Promise<boolean> {
	const d = dialog();
	const yes = d.querySelector<HTMLButtonElement>('[data-ask-yes]')!;
	const no = d.querySelector<HTMLButtonElement>('[data-ask-no]')!;
	yes.dataset.def ??= yes.textContent ?? '';
	no.dataset.def ??= no.textContent ?? '';
	d.querySelector('[data-ask-title]')!.textContent = o.title;
	const body = d.querySelector<HTMLElement>('[data-ask-body]')!;
	body.replaceChildren();
	if (typeof o.body === 'string') {
		const p = document.createElement('p');
		p.textContent = o.body;
		body.append(p);
	} else if (o.body) body.append(o.body);
	body.hidden = !o.body;
	yes.textContent = o.yes ?? yes.dataset.def;
	no.textContent = o.no ?? no.dataset.def;
	yes.classList.toggle('danger', !!o.danger);
	d.returnValue = '';
	d.showModal();
	return new Promise((res) => d.addEventListener('close', () => res(d.returnValue === 'yes'), { once: true }));
}

/** Forms and buttons with data-confirm ask first. data-confirm-yes names the button. */
export function wireConfirms(root: ParentNode = document) {
	root.addEventListener(
		'submit',
		(e) => {
			const f = e.target as HTMLFormElement;
			const sub = (e as SubmitEvent).submitter as HTMLElement | null;
			const q = sub?.dataset.confirm ?? f.dataset.confirm;
			if (!q || f.dataset.asked === '1') return;
			e.preventDefault();
			void ask({ title: q, body: sub?.dataset.confirmBody ?? f.dataset.confirmBody, yes: sub?.dataset.confirmYes ?? f.dataset.confirmYes, danger: 'danger' in (sub?.dataset ?? {}) || 'danger' in f.dataset }).then((ok) => {
				if (!ok) return;
				f.dataset.asked = '1';
				f.requestSubmit(sub as HTMLButtonElement | null);
				delete f.dataset.asked;
			});
		},
		true
	);
}

/** Sidebars that fold to an icon rail. The state lives on <html data-side-NAME="min">. */
export function wireSidebars() {
	for (const btn of document.querySelectorAll<HTMLButtonElement>('[data-side-toggle]')) {
		const name = btn.dataset.sideToggle!;
		const key = `ll-side-${name}`;
		const attr = 'side' + name[0].toUpperCase() + name.slice(1);
		const sync = () => btn.setAttribute('aria-expanded', String(document.documentElement.dataset[attr] !== 'min'));
		sync();
		btn.addEventListener('click', () => {
			const min = document.documentElement.dataset[attr] !== 'min';
			if (min) document.documentElement.dataset[attr] = 'min';
			else delete document.documentElement.dataset[attr];
			try {
				localStorage.setItem(key, min ? '1' : '0');
			} catch {}
			sync();
		});
	}
}

/** Set the coin chip, with a small "+n" that floats up when it grows. */
export function setCoins(n: number, gained = 0) {
	for (const el of document.querySelectorAll<HTMLElement>('[data-coins]')) el.textContent = String(n);
	const chip = document.querySelector<HTMLElement>('[data-coin-chip]');
	if (!chip || gained <= 0) return;
	chip.classList.remove('gain');
	void chip.offsetWidth;
	chip.classList.add('gain');
	if (reduced) return;
	const f = document.createElement('span');
	f.className = 'coin-float num';
	f.textContent = `+${gained}`;
	chip.append(f);
	f.animate(
		[
			{ transform: 'translate(-50%, 0)', opacity: 0 },
			{ transform: 'translate(-50%, -4px)', opacity: 1, offset: 0.2 },
			{ transform: 'translate(-50%, -22px)', opacity: 0 }
		],
		{ duration: 1200, easing: 'cubic-bezier(0.16, 1, 0.3, 1)' }
	).onfinish = () => f.remove();
}

export function coinsNow(): number {
	return Number(document.querySelector('[data-coin-chip] [data-coins]')?.textContent ?? 0) || 0;
}

/** The coin popover loads its last lines when it opens. */
export function wireCoinPop(lang: string) {
	const pop = document.getElementById('coin-pop');
	pop?.addEventListener('toggle', async (e) => {
		if ((e as ToggleEvent).newState !== 'open') return;
		const list = pop.querySelector('[data-coin-list]')!;
		try {
			const r = await fetch(`/api/coins?lang=${lang}`);
			const d: { balance: number; today: number; lines: { delta: number; label: string; when: string }[] | null; none: string } = await r.json();
			setCoins(d.balance);
			const today = pop.querySelector<HTMLElement>('[data-coin-today]');
			if (today) today.textContent = d.today > 0 ? `+${d.today} ${pop.dataset.today ?? ''}`.trim() : '';
			list.replaceChildren();
			if (!d.lines?.length) {
				const li = document.createElement('li');
				li.className = 'dim small';
				li.textContent = d.none;
				list.append(li);
			}
			for (const l of d.lines ?? []) {
				const li = document.createElement('li');
				const b = document.createElement('b');
				b.className = 'num ' + (l.delta > 0 ? 'up' : 'down');
				b.textContent = (l.delta > 0 ? '+' : '') + l.delta;
				const s = document.createElement('span');
				s.textContent = l.label;
				const t = document.createElement('small');
				t.className = 'dim';
				t.textContent = l.when;
				li.append(b, s, t);
				list.append(li);
			}
		} catch {}
	});
}

const CHEV = '<svg class="icon" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M6 9l6 6 6-6"/></svg>';

/** Panels with data-fold="key" get a fold button on their heading; the state is remembered. */
export function wireFolds() {
	for (const sec of document.querySelectorAll<HTMLElement>('[data-fold]')) {
		const h = sec.querySelector('h2');
		if (!h) continue;
		const key = `ll-fold-${sec.dataset.fold}`;
		const b = document.createElement('button');
		b.type = 'button';
		b.className = 'fold-btn';
		b.innerHTML = CHEV;
		const label = (h.textContent ?? '').trim().replace(/\s+\d+$/, '');
		const set = (folded: boolean) => {
			sec.classList.toggle('folded', folded);
			b.setAttribute('aria-expanded', String(!folded));
			b.setAttribute('aria-label', `${folded ? 'Show' : 'Hide'} ${label}`);
		};
		let folded = false;
		try {
			folded = localStorage.getItem(key) === '1';
		} catch {}
		set(folded);
		b.addEventListener('click', () => {
			folded = !sec.classList.contains('folded');
			set(folded);
			try {
				localStorage.setItem(key, folded ? '1' : '0');
			} catch {}
		});
		h.prepend(b);
	}
}
