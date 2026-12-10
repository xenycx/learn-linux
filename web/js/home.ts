// Home page: crew you met, the hero terminal, the name preview, live
// numbers, the quiz mock and the browser check.
import { linuxUsername } from './personalize';

const $$ = <E extends Element = HTMLElement>(s: string, root: ParentNode = document) => [...root.querySelectorAll<E>(s)];
const $ = <E extends Element = HTMLElement>(s: string, root: ParentNode = document) => root.querySelector<E>(s);
const reduce = matchMedia('(prefers-reduced-motion: reduce)').matches;
const lang = document.documentElement.lang || 'ka';
const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));

// ---------- faces of commands you have met light up ----------
try {
	const met = JSON.parse(localStorage.getItem('ll-crew-v1') ?? '{}');
	for (const el of $$('[data-crew]')) if (el.dataset.crew! in met) el.classList.remove('unmet');
} catch {}

// ---------- the learner's name in prompts ----------
const ht = $('[data-hterm]');
const baseUser = ht?.dataset.user || 'guest';
let user = baseUser;

/** Puts the current name in every prompt that shows it. */
function paintUser() {
	for (const el of $$('[data-u]')) {
		el.dataset.tpl ??= el.textContent ?? '';
		el.textContent = el.dataset.tpl.split(baseUser).join(user);
	}
}
const withUser = (s: string) => (user === baseUser ? s : s.split(baseUser).join(user));

// ---------- hero terminal ----------
if (ht) {
	const faces = $$<HTMLButtonElement>('.ht-face', ht);
	const cmdEl = $('[data-ht-cmd]', ht)!;
	const outEl = $('[data-ht-out]', ht);
	const cap = $('[data-ht-cap]', ht)!;
	const say = $('[data-ht-say]', ht)!;
	let run = 0;
	let auto = !reduce && faces.length > 1;
	let paused = false;
	let visible = true;
	let timer = 0;
	let idx = 0;

	/** Prints output, coloured like GNU ls: folders blue, scripts green. */
	const paintOut = (cmd: string, out: string) => {
		if (!outEl) return;
		if (!/^ls(\s|$)/.test(cmd)) return void (outEl.textContent = out);
		const kind = (w: string) => (w.endsWith('/') || !/[.]/.test(w) ? 'di' : /\.sh$/.test(w) ? 'ex' : '');
		const long = /\s-\w*l/.test(cmd);
		outEl.replaceChildren(
			...out.split('\n').flatMap((line, i) => {
				const parts: (string | Node)[] = i ? ['\n'] : [];
				if (long) {
					const m = line.match(/^(\S+)(.*\s)(\S+)$/);
					if (!m || line.startsWith('total')) return [...parts, line];
					const span = document.createElement('span');
					span.className = m[1].startsWith('d') ? 'di' : m[1].includes('x') ? 'ex' : '';
					span.textContent = m[3];
					return [...parts, m[1] + m[2], span];
				}
				for (const tok of line.split(/(\s+)/)) {
					const k = tok.trim() && kind(tok);
					if (!k) parts.push(tok);
					else {
						const span = document.createElement('span');
						span.className = k;
						span.textContent = tok;
						parts.push(span);
					}
				}
				return parts;
			}),
		);
	};

	const setCap = (b: HTMLButtonElement) => {
		cap.style.setProperty('--rib', b.style.getPropertyValue('--rib'));
		const face = b.querySelector('svg')?.cloneNode(true) as SVGElement | undefined;
		const slot = $('.ht-cap-face', cap)!;
		slot.replaceChildren(...(face ? [face] : []));
		$('b', cap)!.textContent = b.dataset.name ?? '';
		$('.ht-bio', cap)!.textContent = b.dataset.bio ?? '';
		cap.classList.remove('in');
		void cap.offsetWidth;
		cap.classList.add('in');
	};

	async function show(b: HTMLButtonElement, byUser: boolean) {
		const token = ++run;
		clearTimeout(timer);
		idx = faces.indexOf(b);
		for (const f of faces) f.setAttribute('aria-pressed', String(f === b));
		const cmd = b.dataset.cmd ?? '';
		const out = withUser(b.dataset.out ?? '');
		if (!reduce) {
			b.classList.remove('hop');
			void b.offsetWidth;
			b.classList.add('hop');
			ht!.dataset.state = 'typing';
			cmdEl.textContent = '';
			if (outEl) outEl.textContent = '';
			for (const ch of cmd) {
				await sleep(34 + Math.random() * 46);
				if (token !== run) return;
				cmdEl.textContent += ch;
			}
			await sleep(260);
			if (token !== run) return;
		}
		cmdEl.textContent = cmd;
		paintOut(cmd, out);
		ht!.dataset.state = 'done';
		setCap(b);
		if (byUser) say.textContent = `${cmd}. ${out ? out + '. ' : ''}${b.dataset.name}: ${b.dataset.bio}`;
		schedule();
	}

	function schedule() {
		clearTimeout(timer);
		if (!auto) return;
		timer = window.setTimeout(() => {
			if (!auto) return;
			if (paused || !visible || document.hidden) return schedule();
			show(faces[(idx + 1) % faces.length], false);
		}, 4200);
	}

	const stopAuto = () => {
		auto = false;
		clearTimeout(timer);
	};
	for (const b of faces) b.addEventListener('click', () => (stopAuto(), show(b, true)));
	// arrow keys walk the faces
	ht.addEventListener('keydown', (e) => {
		const i = faces.indexOf(e.target as HTMLButtonElement);
		if (i < 0) return;
		const step = e.key === 'ArrowRight' || e.key === 'ArrowDown' ? 1 : e.key === 'ArrowLeft' || e.key === 'ArrowUp' ? -1 : 0;
		if (e.key === 'Home' || e.key === 'End' || step) {
			e.preventDefault();
			const n = e.key === 'Home' ? 0 : e.key === 'End' ? faces.length - 1 : (i + step + faces.length) % faces.length;
			faces[n].focus();
		}
	});
	if (faces[0]) paintOut(faces[0].dataset.cmd ?? '', withUser(faces[0].dataset.out ?? ''));
	ht.addEventListener('pointerenter', () => (paused = true));
	ht.addEventListener('pointerleave', () => (paused = false));
	ht.addEventListener('focusin', () => (paused = true));
	ht.addEventListener('focusout', () => (paused = false));
	if ('IntersectionObserver' in window) new IntersectionObserver((es) => (visible = es[0].isIntersecting)).observe(ht);
	schedule();
}

// ---------- make it yours ----------
const yours = $('[data-yours]');
if (yours) {
	const input = $<HTMLInputElement>('input', yours)!;
	const hello = $('[data-yours-hello]', yours)!;
	const ps = $('[data-yours-ps]', yours)!;
	const tpl = yours.dataset.hello ?? '';
	const paint = () => {
		const raw = input.value.replace(/[:\n]/g, ' ').trim();
		user = raw ? linuxUsername(raw) : baseUser;
		const shown = raw || 'Guest';
		hello.textContent = tpl.replace('%[1]v', shown).replace('%[2]v', user);
		ps.textContent = `[${user}@rocky9 ~]$`;
		paintUser();
		const out = $('[data-ht-out]');
		const on = $<HTMLButtonElement>('.ht-face[aria-pressed="true"]');
		if (out && on && ht?.dataset.state === 'done') out.textContent = withUser(on.dataset.out ?? '');
	};
	input.addEventListener('input', paint);
	if (input.value) paint();
}

// ---------- live numbers count up once ----------
const nums = $$('[data-count]');
const fmt = new Intl.NumberFormat(lang === 'ka' ? 'ka-GE' : 'en-US');
for (const n of nums) n.textContent = fmt.format(Number(n.dataset.count));
if (!reduce && 'IntersectionObserver' in window && nums.length) {
	for (const n of nums) n.textContent = fmt.format(0);
	const io = new IntersectionObserver(
		(es) => {
			if (!es.some((e) => e.isIntersecting)) return;
			io.disconnect();
			const t0 = performance.now();
			const tick = (t: number) => {
				const k = Math.min(1, (t - t0) / 1200);
				const ease = 1 - Math.pow(1 - k, 3);
				for (const n of nums) n.textContent = fmt.format(Math.round(Number(n.dataset.count) * ease));
				if (k < 1) requestAnimationFrame(tick);
			};
			requestAnimationFrame(tick);
		},
		{ threshold: 0.4 }
	);
	io.observe(nums[0].closest('section') ?? nums[0]);
}

// ---------- quiz mock ----------
const mq = $('[data-mquiz]');
if (mq) {
	const sayq = $('[data-mq-say]', mq)!;
	for (const o of $$<HTMLButtonElement>('.mq-o', mq)) {
		o.addEventListener('click', () => {
			const right = o.dataset.right === '1';
			for (const x of $$('.mq-o', mq)) x.classList.remove('wrong');
			o.classList.add(right ? 'right' : 'wrong');
			if (right) mq.classList.add('solved');
			sayq.className = 'mq-say ' + (right ? 'ok' : 'bad');
			sayq.textContent = (right ? sayq.dataset.rightText : sayq.dataset.wrongText) ?? '';
		});
	}
}

// ---------- can this browser run the lab? ----------
const jspi = $('[data-jspi]');
if (jspi) {
	const W = (globalThis as { WebAssembly?: Record<string, unknown> }).WebAssembly;
	const ok = typeof W?.Suspending === 'function' && typeof W?.promising === 'function';
	jspi.classList.add(ok ? 'ok' : 'old');
	$('[data-jspi-text]', jspi)!.textContent = (ok ? jspi.dataset.ok : jspi.dataset.old) ?? '';
	$('[data-jspi-need]', jspi)!.hidden = ok;
}
