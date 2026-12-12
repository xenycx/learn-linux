// xterm on the lab's shell. Shared by the day page and the placement test.
import '@xterm/xterm/css/xterm.css';
import { lab } from './lab';

// The bought theme (shop) comes from the server as a full palette on
// <body data-term-pal>; the cursor style on <body data-cursor>.
type Pal = { bg: string; fg: string; cursor: string; ansi: string[] };
const WORKSHOP: Pal = {
	bg: '#0a0a0d',
	fg: '#ecebf2',
	cursor: '#ffb547',
	ansi: ['#17171d', '#ff6b6b', '#5ee08a', '#ffb547', '#5aa8ff', '#ff6fae', '#3dd6c6', '#ecebf2', '#7d7c8e', '#ff8f8f', '#8af0ad', '#ffcd80', '#8cc3ff', '#ff9cc8', '#7de8de', '#ffffff']
};
const NAMES = ['black', 'red', 'green', 'yellow', 'blue', 'magenta', 'cyan', 'white'] as const;

function palette(): Pal {
	try {
		const p = JSON.parse(document.body.dataset.termPal ?? '') as Pal;
		if (p.ansi?.length === 16) return p;
	} catch {}
	return WORKSHOP;
}

function cursor(): { cursorStyle: 'block' | 'bar' | 'underline'; cursorBlink: boolean } {
	const c = document.body.dataset.cursor ?? '';
	const style = c.endsWith('bar') ? 'bar' : c.endsWith('underline') ? 'underline' : 'block';
	return { cursorStyle: style, cursorBlink: !c.startsWith('steady') };
}

export async function mountTerminal(host: HTMLElement) {
	const p = palette();
	const ansi: Record<string, string> = {};
	NAMES.forEach((n, i) => {
		ansi[n] = p.ansi[i];
		ansi['bright' + n[0].toUpperCase() + n.slice(1)] = p.ansi[i + 8];
	});
	host.style.background = p.bg;
	const [{ Terminal }, { FitAddon }] = await Promise.all([
		import('@xterm/xterm'),
		import('@xterm/addon-fit'),
		// xterm measures glyph widths once, so the fonts must be there first.
		document.fonts.load("13.5px 'JetBrains Mono'").catch(() => {}),
		document.fonts.load("13.5px 'Lab Mono Georgian'", 'ა').catch(() => {})
	]);
	const term = new Terminal({
		fontFamily: "'JetBrains Mono', 'Lab Mono Georgian', ui-monospace, monospace",
		fontSize: 13.5,
		lineHeight: 1.25,
		...cursor(),
		scrollback: 4000,
		theme: {
			background: p.bg,
			foreground: p.fg,
			cursor: p.cursor,
			cursorAccent: p.bg,
			selectionBackground: p.cursor + '55',
			...ansi
		}
	});
	const fitter = new FitAddon();
	term.loadAddon(fitter);
	term.open(host);
	const fit = () => {
		try {
			fitter.fit();
			lab.resize(term.cols, term.rows);
		} catch {
			/* hidden */
		}
	};
	new ResizeObserver(fit).observe(host);
	fit();
	const dec = new TextDecoder();
	lab.attach((b) => term.write(dec.decode(b, { stream: true })));
	term.onData((d) => lab.input(d));
	return { fit, focus: () => term.focus() };
}
