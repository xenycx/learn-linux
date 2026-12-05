// Toasts for what the server says happened: streak kept, badges, a
// certificate, the day summary. One queue, one host (.toasts in base.html).
export type Award = { id: string; tier: number; name: string; text: string; color: string; svg: string };
export type Result = {
	ok?: boolean;
	points?: number;
	kept?: boolean;
	milestone?: number;
	repaired?: boolean;
	streak?: { Current: number; DoneToday: boolean; Freezes: number };
	awards?: Award[];
	cert?: string;
	coins?: number;
	summary?: { exercises: number; passed: number; firstTry: number; hints: number; week: number };
	t?: Record<string, string>;
};

import { coinsNow, setCoins } from './ui';

const reduced = matchMedia('(prefers-reduced-motion: reduce)').matches;
const lang = document.documentElement.lang || 'ka';
const queue: HTMLElement[] = [];
let showing = 0;

function host() {
	return document.querySelector<HTMLElement>('[data-toasts]');
}

function esc(s: string) {
	return s.replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' })[c]!);
}

function pump() {
	const h = host();
	if (!h) return;
	while (showing < 3 && queue.length) {
		const el = queue.shift()!;
		showing++;
		h.append(el);
		if (!reduced) el.animate([{ transform: 'translateY(12px)', opacity: 0 }, { transform: 'none', opacity: 1 }], { duration: 220, easing: 'cubic-bezier(.2,.8,.2,1)' });
		const ms = Number(el.dataset.ms || 4200);
		const close = () => {
			if (!el.isConnected) return;
			el.remove();
			showing--;
			pump();
		};
		el.querySelector('[data-x]')?.addEventListener('click', close);
		setTimeout(close, ms);
	}
}

export function toast(html: string, opts: { kind?: string; ms?: number; color?: string } = {}) {
	const el = document.createElement('div');
	el.className = 'ctoast ' + (opts.kind ?? '');
	if (opts.color) el.style.setProperty('--rim', opts.color);
	el.dataset.ms = String(opts.ms ?? 4200);
	el.innerHTML = `${html}<button type="button" class="tx" data-x aria-label="×">×</button>`;
	queue.push(el);
	pump();
}

/** Show everything a /api result carries, and update the streak chip. */
export function celebrate(r: Result | null | undefined) {
	if (!r) return;
	const t = r.t ?? {};
	if (r.streak) {
		const chip = document.querySelector<HTMLElement>('.streak-chip');
		if (chip) {
			const n = chip.querySelector('.num');
			if (n) n.textContent = String(r.streak.Current);
			chip.classList.toggle('lit', r.streak.DoneToday);
			chip.classList.remove('risk');
			if (r.kept && !reduced) chip.animate([{ transform: 'scale(1)' }, { transform: 'scale(1.18)' }, { transform: 'scale(1)' }], { duration: 420 });
		}
	}
	if (r.coins) {
		setCoins(coinsNow() + r.coins, r.coins);
		if (r.coins >= 10 && t.coins) toast(`<span class="tk coin-ico" aria-hidden="true"><svg class="icon" width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM9 9.5l3 2.5-3 2.5M13 15h3"/></svg></span><span>${esc(t.coins)}</span>`, { kind: 'coin', ms: 3600 });
	}
	if (r.kept && t.streakKept) toast(`<span class="streak-mark">&gt;&gt;</span> <span>${esc(t.milestone ?? t.streakKept)}</span>`, { kind: 'streak', ms: t.milestone ? 6000 : 3200 });
	if (r.repaired && t.repaired) toast(`<span class="streak-mark">^Q</span> <span>${esc(t.repaired)}</span>`, { kind: 'streak' });
	const aw = r.awards ?? [];
	if (aw.length > 2 && t.manyBadges) {
		toast(`<span class="tk">${aw.slice(0, 3).map((a) => a.svg).join('')}</span><span><b>${esc(t.manyBadges)}</b> <a href="/${lang}/badges?show=earned">${esc(t.seeBadges ?? '')}</a></span>`, { kind: 'badge', ms: 7000 });
	} else {
		for (const a of aw)
			toast(`<span class="tk">${a.svg}</span><span><small>${esc(t.newBadge ?? '')}</small><b>${esc(a.name)}</b><small class="dim">${esc(a.text)}</small></span>`, { kind: 'badge', color: a.color, ms: 6500 });
	}
	if (r.cert && t.certReady) toast(`<span class="tk cert-ico">✓</span><span><b>${esc(t.certReady)}</b> <a href="/${lang}/cert/${esc(r.cert)}">${esc(r.cert)}</a></span>`, { kind: 'cert', ms: 10000 });
}
