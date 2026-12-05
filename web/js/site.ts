// Shared by every page: guest progress merge after sign-in, the time zone,
// the old local crew list, and the bell.
import { mergeCrewOnce, mergeGuestIfAny, post } from './progress';
import { celebrate, toast } from './celebrate';
import { wireCoinPop, wireConfirms, wireSidebars } from './ui';

const signedIn = !!document.querySelector('.bar .who');
const lang = document.documentElement.lang || 'ka';

void mergeGuestIfAny(signedIn)
	.then((merged) => {
		if (merged) location.reload();
	})
	.catch(() => {});
void mergeCrewOnce(signedIn).catch(() => {});

// Time zone: a cookie for sign-up, and once per browser for the account.
try {
	const tz = Intl.DateTimeFormat().resolvedOptions().timeZone;
	if (tz) {
		document.cookie = `ll_tz=${encodeURIComponent(tz)}; path=/; max-age=31536000; samesite=lax`;
		if (signedIn && localStorage.getItem('ll-tz-sent') !== tz) {
			void post('/api/tz', { tz }).then(() => localStorage.setItem('ll-tz-sent', tz)).catch(() => {});
		}
	}
} catch {}

// Bell: load notes when the popover opens, then mark them read.
const pop = document.getElementById('bell-pop');
type Note = { id: number; text: string; href: string; ava: string; read: boolean; when: string };
pop?.addEventListener('toggle', async (e) => {
	if ((e as ToggleEvent).newState !== 'open') return;
	const list = pop.querySelector('[data-bell-list]')!;
	try {
		const r = await fetch(`/api/notifications?lang=${lang}`);
		const d: { notes: Note[]; none: string } = await r.json();
		list.innerHTML = '';
		if (!d.notes?.length) {
			const li = document.createElement('li');
			li.className = 'dim small';
			li.textContent = d.none;
			list.append(li);
		}
		for (const n of d.notes ?? []) {
			const li = document.createElement('li');
			if (!n.read) li.className = 'unread';
			const a = document.createElement('a');
			a.href = n.href;
			a.innerHTML = n.ava;
			const s = document.createElement('span');
			s.textContent = n.text;
			const t = document.createElement('small');
			t.className = 'dim';
			t.textContent = n.when;
			a.append(s, t);
			li.append(a);
			list.append(li);
		}
		if (d.notes?.some((n) => !n.read)) {
			await fetch('/api/notifications/read', { method: 'POST', headers: { 'content-type': 'application/json' }, body: '{}' });
			document.querySelector('[data-bell-n]')?.remove();
		}
	} catch {}
});

// A result handed over from another page (for example after a redirect).
try {
	const pending = sessionStorage.getItem('ll-celebrate');
	if (pending) {
		sessionStorage.removeItem('ll-celebrate');
		celebrate(JSON.parse(pending));
	}
} catch {}

wireConfirms();
wireSidebars();
wireCoinPop(lang);

// Popovers in the bar close each other: only one open at a time.
for (const p of document.querySelectorAll<HTMLElement>('.bar [popover]')) {
	p.addEventListener('toggle', (e) => {
		if ((e as ToggleEvent).newState !== 'open') return;
		for (const o of document.querySelectorAll<HTMLElement>('.bar [popover]')) if (o !== p && o.matches(':popover-open')) o.hidePopover();
	});
}

// A short message handed over from the page before a reload.
try {
	const flash = sessionStorage.getItem('ll-flash');
	if (flash) {
		sessionStorage.removeItem('ll-flash');
		const s = document.createElement('span');
		s.textContent = flash;
		toast(`<span class="tk coin-ico" aria-hidden="true"><svg class="icon" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12.5l4.5 4.5L19 7.5"/></svg></span>${s.outerHTML}`, { kind: 'coin', ms: 4200 });
	}
} catch {}
