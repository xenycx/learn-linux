// Profile, badges, certificate, feed and people pages: heatmap keys,
// share, copy, follow, block, kudos, pin and report.
import { toast } from './celebrate';

const lang = document.documentElement.lang || 'ka';
const $$ = <E extends Element = HTMLElement>(s: string, root: ParentNode = document) => [...root.querySelectorAll<E>(s)];

async function api(url: string, body: Record<string, unknown>) {
	const r = await fetch(url, { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify({ lang, ...body }) });
	if (!r.ok) {
		const msg = (await r.text()).trim();
		if (msg && msg.length < 200) toast(`<span>${msg.replace(/</g, '&lt;')}</span>`, { kind: 'err' });
		throw new Error(String(r.status));
	}
	return r.json().catch(() => ({}));
}

const abs = (u: string) => (u.startsWith('/') ? location.origin + u : u);

// ---------- heatmap: arrow keys walk the days ----------
for (const sc of $$('.heat-scroll')) sc.scrollLeft = sc.scrollWidth;
for (const svg of $$<SVGSVGElement>('svg.heatmap')) {
	const cells = $$<SVGRectElement>('rect', svg);
	const out = document.getElementById('heat-read');
	const at = new Map(cells.map((c) => [`${c.dataset.x},${c.dataset.y}`, c]));
	let cur = cells[cells.length - 1];
	const focus = (c?: SVGRectElement) => {
		if (!c) return;
		cur?.classList.remove('cur');
		cur = c;
		c.classList.add('cur');
		if (out) out.textContent = c.dataset.label ?? '';
	};
	svg.addEventListener('focus', () => focus(cur));
	svg.addEventListener('blur', () => cur?.classList.remove('cur'));
	svg.addEventListener('keydown', (e) => {
		const x = Number(cur.dataset.x), y = Number(cur.dataset.y);
		const d: Record<string, [number, number]> = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] };
		if (e.key === 'Home') focus(cells[0]);
		else if (e.key === 'End') focus(cells[cells.length - 1]);
		else if (d[e.key]) focus(at.get(`${x + d[e.key][0]},${y + d[e.key][1]}`));
		else return;
		e.preventDefault();
	});
	svg.addEventListener('mouseover', (e) => {
		const c = (e.target as Element).closest<SVGRectElement>('rect');
		if (c && out) out.textContent = c.dataset.label ?? '';
	});
}

// ---------- copy and share ----------
async function copy(text: string, done?: string) {
	try {
		await navigator.clipboard.writeText(text);
		if (done) toast(`<span>${done}</span>`, { ms: 2200 });
	} catch {
		prompt('', text);
	}
}
for (const b of $$<HTMLButtonElement>('[data-copy]')) b.addEventListener('click', () => copy(abs(b.dataset.copy!), b.dataset.tCopied));

for (const b of $$<HTMLButtonElement>('[data-share]')) {
	b.addEventListener('click', async () => {
		const url = abs(b.dataset.share!);
		const title = b.dataset.shareTitle ?? document.title;
		if (navigator.share && matchMedia('(pointer: coarse)').matches) {
			try {
				await navigator.share({ title, url });
				return;
			} catch {}
		}
		openSheet(url, title, b.dataset.shareImg ? abs(b.dataset.shareImg) : '');
	});
}

function openSheet(url: string, title: string, img: string) {
	let d = document.getElementById('share-sheet') as HTMLDialogElement | null;
	if (!d) {
		d = document.createElement('dialog');
		d.id = 'share-sheet';
		d.className = 'share-sheet';
		document.body.append(d);
	}
	const u = encodeURIComponent(url), t = encodeURIComponent(title);
	const ka = lang === 'ka';
	d.innerHTML = `
		<form method="dialog" class="ss-head"><b>${ka ? 'გაზიარება' : 'Share'}</b><button class="tx" aria-label="×">×</button></form>
		${img ? `<img class="ss-img" src="${img}" alt="" width="600" height="315" loading="lazy">` : ''}
		<div class="ss-row"><input readonly value="${url.replace(/"/g, '&quot;')}" aria-label="URL"><button type="button" class="btn small" data-ss-copy>${ka ? 'ბმულის კოპირება' : 'Copy link'}</button></div>
		<div class="ss-links">
			<a class="btn small plain" target="_blank" rel="noopener" href="https://www.linkedin.com/sharing/share-offsite/?url=${u}">LinkedIn</a>
			<a class="btn small plain" target="_blank" rel="noopener" href="https://www.facebook.com/sharer/sharer.php?u=${u}">Facebook</a>
			<a class="btn small plain" target="_blank" rel="noopener" href="https://x.com/intent/post?url=${u}&text=${t}">X</a>
			<a class="btn small plain" target="_blank" rel="noopener" href="https://t.me/share/url?url=${u}&text=${t}">Telegram</a>
			${img ? `<a class="btn small plain" href="${img}" download>${ka ? 'სურათი' : 'Image'}</a>` : ''}
		</div>`;
	d.querySelector('[data-ss-copy]')!.addEventListener('click', () => copy(url, ka ? 'დაკოპირდა' : 'Copied'));
	d.showModal();
}

// ---------- follow and block ----------
for (const b of $$<HTMLButtonElement>('[data-follow]')) {
	b.addEventListener('click', async () => {
		const on = b.dataset.on === '1';
		b.disabled = true;
		try {
			const r = await api('/api/follow', { id: b.dataset.follow, action: on ? 'unfollow' : 'follow' });
			b.dataset.on = r.following ? '1' : '';
			b.textContent = r.following ? b.dataset.tUnfollow! : b.dataset.tFollow!;
			b.classList.toggle('go', !r.following);
			const n = document.getElementById('followers-n');
			if (n && typeof r.followers === 'number') n.textContent = String(r.followers);
		} catch {} finally {
			b.disabled = false;
		}
	});
}
for (const b of $$<HTMLButtonElement>('[data-block]')) {
	b.addEventListener('click', async () => {
		const on = b.dataset.on === '1';
		try {
			await api('/api/follow', { id: b.dataset.block, action: on ? 'unblock' : 'block' });
			location.reload();
		} catch {}
	});
}

// ---------- kudos ----------
for (const b of $$<HTMLButtonElement>('[data-kudos]')) {
	b.addEventListener('click', async () => {
		if (b.classList.contains('on')) return;
		b.disabled = true;
		try {
			const r = await api('/api/kudos', { id: Number(b.dataset.kudos) });
			b.classList.add('on');
			b.setAttribute('aria-pressed', 'true');
			const n = b.querySelector('.num');
			if (n && typeof r.kudos === 'number') n.textContent = String(r.kudos);
		} catch {
			b.disabled = false;
		}
	});
}

// ---------- pin ----------
for (const b of $$<HTMLButtonElement>('[data-pin]')) {
	b.addEventListener('click', async () => {
		const pin = b.dataset.on !== '1';
		try {
			await api('/api/pin', { id: b.dataset.pin, pin });
			location.reload();
		} catch {}
	});
}

// ---------- report ----------
for (const b of $$<HTMLButtonElement>('[data-report]')) {
	b.addEventListener('click', async () => {
		const reason = prompt(b.dataset.ask ?? '');
		if (!reason?.trim()) return;
		try {
			await api('/api/report', { kind: b.dataset.report, id: b.dataset.id, reason: reason.trim().slice(0, 300) });
			toast(`<span>${b.dataset.thanks ?? ''}</span>`);
		} catch {}
	});
}
