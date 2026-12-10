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
// the year fills in once, week by week, the first time the map is seen
if (!matchMedia('(prefers-reduced-motion: reduce)').matches && 'IntersectionObserver' in window) {
	const io = new IntersectionObserver((es) => {
		for (const e of es) {
			if (!e.isIntersecting) continue;
			io.unobserve(e.target);
			for (const r of $$<SVGRectElement>('rect', e.target)) {
				const x = Number(r.dataset.x), y = Number(r.dataset.y);
				r.animate([{ opacity: 0, transform: 'scale(.4)' }, { opacity: 1, transform: 'none' }], {
					duration: 420,
					delay: x * 14 + y * 18,
					easing: 'cubic-bezier(.16,1,.3,1)',
					fill: 'backwards'
				});
			}
		}
	}, { threshold: 0.3 });
	for (const svg of $$('svg.heatmap')) io.observe(svg);
}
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

// ---------- settings: dirty marks, live preview, crew picker, section rail ----------
const reducedMotion = matchMedia('(prefers-reduced-motion: reduce)').matches;
const snap = (f: HTMLFormElement) => new URLSearchParams(new FormData(f) as unknown as Record<string, string>).toString();
for (const f of $$<HTMLFormElement>('form[data-set]')) {
	const start = snap(f);
	const mark = () => f.toggleAttribute('data-dirty', snap(f) !== start);
	f.addEventListener('input', mark);
	f.addEventListener('change', mark);
	f.addEventListener('submit', () => f.removeAttribute('data-dirty'));
}

const sized = (svg: string, n: number) => svg.replace(/width="\d+" height="\d+"/, `width="${n}" height="${n}"`);
const pv = document.querySelector<HTMLElement>('[data-pv]');
const pform = document.getElementById('profile') as HTMLFormElement | null;
if (pv && pform) {
	const form = pform;
	const val = (n: string) => (document.querySelector<HTMLInputElement>(`[data-pv-in="${n}"]`)?.value ?? '').trim();
	const show = (sel: string, text: string) => {
		for (const el of $$(sel, pv)) {
			el.textContent = text;
			el.hidden = !text;
		}
	};
	let lastFav: string | null = null;
	const update = () => {
		const handle = val('handle');
		for (const el of $$('[data-pv-handle]', pv)) el.textContent = handle;
		show('[data-pv-name]', val('name') || handle);
		show('[data-pv-loc]', val('loc'));
		show('[data-pv-bio]', val('bio'));

		const goal = form.querySelector<HTMLInputElement>('input[name="goal"]:checked');
		let goalText = '';
		if (goal?.value === 'own') goalText = (form.querySelector<HTMLInputElement>('[name="goal_own"]')?.value ?? '').trim();
		else if (goal?.value) goalText = goal.parentElement?.textContent?.trim() ?? '';
		const g = pv.querySelector<HTMLElement>('[data-pv-goal]');
		if (g) {
			g.lastElementChild!.textContent = goalText;
			g.hidden = !goalText;
		}

		const fav = form.querySelector<HTMLInputElement>('input[name="fav"]:checked');
		const name = fav?.value ?? '';
		const tile = fav?.closest<HTMLElement>('.cp-m');
		const color = tile?.style.getPropertyValue('--rib') || '';
		const faceSvg = tile?.querySelector('svg.face')?.outerHTML ?? '';
		const label = tile?.querySelector('code')?.textContent || name; // "commit" for git:commit
		pv.style.setProperty('--rib', color || 'var(--nav)');
		const ft = pv.querySelector<HTMLElement>('[data-pv-fav]');
		if (ft) {
			ft.hidden = !name;
			ft.style.setProperty('--rib', color || 'var(--nav)');
			const code = ft.querySelector('code');
			if (code) code.textContent = label;
		}
		if (name !== lastFav) {
			const first = lastFav === null;
			lastFav = name;
			const btn = form.querySelector<HTMLElement>('[data-fav-btn]');
			if (btn && !first) {
				btn.style.setProperty('--rib', color || 'var(--rule-2)');
				btn.querySelector('[data-fav-face]')!.innerHTML = faceSvg ? sized(faceSvg, 40) : '';
				const nm = btn.querySelector<HTMLElement>('[data-fav-name]')!;
				if (name) {
					nm.textContent = '';
					const c = document.createElement('code');
					c.textContent = label;
					nm.append(c);
				} else nm.textContent = form.querySelector('.cp-none span')?.textContent ?? '';
				if (faceSvg) {
					const ao = form.querySelector('[data-ao-face]');
					if (ao) ao.innerHTML = sized(faceSvg, 48);
					const pf = pv.querySelector('[data-pv-face]');
					if (pf) pf.innerHTML = sized(faceSvg, 64);
				}
			}
		}
		const kind = form.querySelector<HTMLInputElement>('input[name="avatar"]:checked')?.value;
		for (const a of $$('[data-pv-ava]', pv)) a.hidden = a.dataset.pvAva !== kind;

		// looks: accent colour, banner, interests
		const acc = document.querySelector<HTMLInputElement>('input[name="accent"]:checked')?.dataset.accentIn || '';
		const rib = acc || color || 'var(--nav)';
		pv.style.setProperty('--rib', rib);
		for (const b of $$('[data-rib-box]')) {
			b.style.setProperty('--rib', rib);
			b.style.setProperty('--acc', rib);
		}
		const bn = document.querySelector<HTMLInputElement>('input[name="banner"]:checked')?.value ?? '';
		const pb = pv.querySelector<HTMLElement>('[data-pv-banner]');
		if (pb) {
			pb.className = 'pv-banner lc-banner' + (bn ? ' bn-' + bn : '');
			pb.hidden = !bn && !pb.querySelector('[data-pv-bimg]');
		}
		const ints = pv.querySelector<HTMLElement>('[data-pv-ints]');
		if (ints) {
			const words = $$<HTMLInputElement>('input[name="interest"]:checked', form).map((i) => i.parentElement?.textContent?.trim() ?? '');
			const own = (form.querySelector<HTMLInputElement>('[data-ints-own]')?.value ?? '').split(',').map((w) => w.trim().replace(/^#+/, '')).filter(Boolean);
			const all = [...new Set([...words, ...own])].slice(0, 8);
			ints.replaceChildren(...all.map((w) => Object.assign(document.createElement('li'), { textContent: w })));
			ints.hidden = !all.length;
		}
	};
	let bumpT = 0;
	const bump = () => {
		if (reducedMotion) return;
		clearTimeout(bumpT);
		pv.classList.remove('bump');
		void pv.offsetWidth;
		pv.classList.add('bump');
		bumpT = window.setTimeout(() => pv.classList.remove('bump'), 500);
	};
	form.addEventListener('input', () => {
		update();
		bump();
	});
	form.addEventListener('change', update);
	const looks = document.getElementById('looks');
	looks?.addEventListener('change', () => {
		update();
		bump();
	});
	// at most 8 interests: grey out the rest
	const capInts = () => {
		const boxes = $$<HTMLInputElement>('input[name="interest"]', form);
		const own = (form.querySelector<HTMLInputElement>('[data-ints-own]')?.value ?? '').split(',').filter((w) => w.trim()).length;
		const full = boxes.filter((b) => b.checked).length + own >= 8;
		for (const b of boxes) b.disabled = full && !b.checked;
	};
	form.addEventListener('change', capInts);
	form.querySelector('[data-ints-own]')?.addEventListener('input', capInts);
	capInts();
	document.querySelector('[data-pv-in="handle"]')?.addEventListener('input', update);
	update();

	// close the crew picker after a pick, and give the new face a little hop
	const pop = document.getElementById('fav-pop');
	pop?.addEventListener('change', () => {
		pop.hidePopover?.();
		const btn = form.querySelector<HTMLElement>('[data-fav-btn]');
		btn?.focus();
		const face = btn?.querySelector<SVGElement>('[data-fav-face] svg');
		if (face && !reducedMotion)
			face.animate([{ transform: 'scale(.6)' }, { transform: 'scale(1.12)' }, { transform: 'none' }], { duration: 420, easing: 'cubic-bezier(.34,1.56,.64,1)' });
	});
}

// section rail: mark the section in view
const rail = document.querySelector<HTMLElement>('[data-set-nav]');
if (rail && 'IntersectionObserver' in window) {
	const links = new Map($$<HTMLAnchorElement>('a', rail).map((a) => [a.hash.slice(1), a]));
	const seen = new Map<string, boolean>();
	const pick = () => {
		const id = [...links.keys()].find((k) => seen.get(k));
		if (!id) return;
		for (const [k, a] of links) {
			if (k === id) {
				if (a.hasAttribute('aria-current')) continue;
				a.setAttribute('aria-current', 'true');
				if (rail.scrollWidth > rail.clientWidth) rail.scrollTo({ left: a.offsetLeft - rail.clientWidth / 2 + a.offsetWidth / 2, behavior: reducedMotion ? 'auto' : 'smooth' });
			} else a.removeAttribute('aria-current');
		}
	};
	const io = new IntersectionObserver(
		(es) => {
			for (const e of es) seen.set(e.target.id, e.isIntersecting);
			pick();
		},
		{ rootMargin: '-25% 0px -60% 0px' }
	);
	for (const id of links.keys()) {
		const el = document.getElementById(id);
		if (el) io.observe(el);
	}
}

// settings: picture and banner upload. Check type and size, preview, then a plain form post.
for (const f of $$<HTMLFormElement>('form[data-up]')) {
	const file = f.querySelector<HTMLInputElement>('[data-up-file]');
	const go = f.querySelector<HTMLButtonElement>('[data-up-go]');
	const prev = f.querySelector<HTMLElement>('[data-up-prev]');
	const name = f.querySelector<HTMLElement>('[data-up-name]');
	const err = f.querySelector<HTMLElement>('[data-up-err]');
	if (!file || !go || !prev || !name || !err) continue;
	const pickLabel = name.textContent ?? '';
	const msg = err.querySelector<HTMLElement>('span')!;
	const kinds = ['image/png', 'image/jpeg', 'image/webp', 'image/gif'];
	let url = '';
	file.addEventListener('change', () => {
		const x = file.files?.[0];
		if (url) URL.revokeObjectURL(url);
		url = '';
		err.hidden = true;
		go.disabled = true;
		name.textContent = pickLabel;
		if (!x) return;
		const bad = !kinds.includes(x.type) ? msg.dataset.type : x.size > Number(file.dataset.max) ? msg.dataset.big : '';
		if (bad) {
			msg.textContent = bad;
			err.hidden = false;
			file.value = '';
			return;
		}
		name.textContent = x.name.length > 28 ? x.name.slice(0, 25) + '...' : x.name;
		url = URL.createObjectURL(x);
		const img = Object.assign(document.createElement('img'), { src: url, alt: '' });
		if (f.dataset.up === 'banner') img.className = 'bn-photo';
		prev.replaceChildren(img);
		prev.classList.add('up-new');
		go.disabled = false;
	});
	f.addEventListener('submit', (e) => {
		const by = (e as SubmitEvent).submitter as HTMLButtonElement | null;
		if (by?.value === 'upload') by.classList.add('busy');
	});
}
