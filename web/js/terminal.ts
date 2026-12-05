// xterm on the lab's shell. Shared by the day page and the placement test.
import '@xterm/xterm/css/xterm.css';
import { lab } from './lab';

export async function mountTerminal(host: HTMLElement) {
	const [{ Terminal }, { FitAddon }] = await Promise.all([import('@xterm/xterm'), import('@xterm/addon-fit')]);
	const term = new Terminal({
		fontFamily: "'JetBrains Mono', ui-monospace, monospace",
		fontSize: 13.5,
		lineHeight: 1.25,
		cursorBlink: true,
		scrollback: 4000,
		theme: {
			background: '#0a0a0d',
			foreground: '#ecebf2',
			cursor: '#ffb547',
			cursorAccent: '#0a0a0d',
			selectionBackground: '#ffb54755',
			black: '#17171d',
			red: '#ff6b6b',
			green: '#5ee08a',
			yellow: '#ffb547',
			blue: '#5aa8ff',
			magenta: '#ff6fae',
			cyan: '#3dd6c6',
			white: '#ecebf2',
			brightBlack: '#7d7c8e',
			brightRed: '#ff8f8f',
			brightGreen: '#8af0ad',
			brightYellow: '#ffcd80',
			brightBlue: '#8cc3ff',
			brightMagenta: '#ff9cc8',
			brightCyan: '#7de8de',
			brightWhite: '#ffffff'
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
