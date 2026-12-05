// xterm on the lab's shell. Shared by the day page and the placement test.
import '@xterm/xterm/css/xterm.css';
import { lab } from './lab';

// Bought themes (shop): the base colours change, the ANSI set stays readable.
const THEMES: Record<string, { foreground: string; cursor: string; selection: string; white: string; bold: string }> = {
	phosphor: { foreground: '#8af0ad', cursor: '#5ee08a', selection: '#5ee08a44', white: '#b8f5cc', bold: '#d4ffe0' },
	amber: { foreground: '#ffcd80', cursor: '#ffb547', selection: '#ffb54755', white: '#ffe0ad', bold: '#fff0d4' },
	ice: { foreground: '#cfe6ff', cursor: '#8cc3ff', selection: '#5aa8ff44', white: '#e3f0ff', bold: '#ffffff' }
};

export async function mountTerminal(host: HTMLElement) {
	const th = THEMES[document.body.dataset.term ?? ''];
	const [{ Terminal }, { FitAddon }] = await Promise.all([import('@xterm/xterm'), import('@xterm/addon-fit')]);
	const term = new Terminal({
		fontFamily: "'JetBrains Mono', ui-monospace, monospace",
		fontSize: 13.5,
		lineHeight: 1.25,
		cursorBlink: true,
		scrollback: 4000,
		theme: {
			background: '#0a0a0d',
			foreground: th?.foreground ?? '#ecebf2',
			cursor: th?.cursor ?? '#ffb547',
			cursorAccent: '#0a0a0d',
			selectionBackground: th?.selection ?? '#ffb54755',
			black: '#17171d',
			red: '#ff6b6b',
			green: '#5ee08a',
			yellow: '#ffb547',
			blue: '#5aa8ff',
			magenta: '#ff6fae',
			cyan: '#3dd6c6',
			white: th?.white ?? '#ecebf2',
			brightBlack: '#7d7c8e',
			brightRed: '#ff8f8f',
			brightGreen: '#8af0ad',
			brightYellow: '#ffcd80',
			brightBlue: '#8cc3ff',
			brightMagenta: '#ff9cc8',
			brightCyan: '#7de8de',
			brightWhite: th?.bold ?? '#ffffff'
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
