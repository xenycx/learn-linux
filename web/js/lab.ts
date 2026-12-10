// One Rocky Linux 9 lab VM per page. The learner's changes persist in
// IndexedDB (unkernel's data disk). Exercises use exec(): setup as root,
// check as user. Port of src/lib/vm/lab.svelte.ts without Svelte.
import { linuxUsername, oracleEnv, oracleScript, personalizeScript, type OracleCreds } from './personalize';

export type LabIdentity = { username: string; displayName: string; greeting: string[] };
export type LabState = 'idle' | 'checking' | 'booting' | 'ready' | 'unsupported' | 'error';
type ExecResult = { stdout: string; stderr: string; exitCode: number | null };
export type Pty = {
	output: ReadableStream<Uint8Array>;
	write(d: string | Uint8Array): Promise<void>;
	resize(c: number, r: number): void;
	ended: Promise<unknown>;
};
/** A program on pipes (no terminal, so no echo). */
export type Proc = {
	stdin: WritableStream<Uint8Array | string>;
	stdout: ReadableStream<Uint8Array>;
	stderr: ReadableStream<Uint8Array>;
	kill(signal?: string): void;
	close(): Promise<void>;
	ended: Promise<unknown>;
};
type Kernel = {
	exec(f: string, a: string[], o?: Record<string, unknown>): Promise<ExecResult>;
	spawn(f?: string, a?: string[], o?: Record<string, unknown>): Promise<Pty>;
	exited: Promise<unknown>;
};

const DISK = 'learnlinux';

class Lab extends EventTarget {
	state: LabState = 'idle';
	message = '';
	vm: Kernel | null = null;
	pty: Pty | null = null;
	private sinks = new Set<(b: Uint8Array) => void>();
	private scrollback: Uint8Array[] = [];
	private scrollbackBytes = 0;
	private booting: Promise<void> | null = null;
	private size = { cols: 80, rows: 24 };
	private line = '';
	identity: LabIdentity = { username: 'guest', displayName: 'Guest', greeting: [] };
	/** Oracle subject: sqlplus disk, the network to the database, the learner's account. */
	private oracle: { text: string[] } | null = null;
	oracleCreds: OracleCreds | null = null;
	private env: Record<string, string> = {};

	setIdentity(id: LabIdentity) {
		this.identity = { ...id, username: linuxUsername(id.username) };
	}
	/** Call before boot() on Oracle pages. text: [hello, guest, down] lines for the terminal. */
	setOracle(text: string[]) {
		this.oracle = { text };
	}

	/** The learner's Oracle account (null for guests or when the database is down). */
	private async oracleAccount(): Promise<{ creds: OracleCreds | null; note: string }> {
		const [hello, guest, down] = this.oracle!.text;
		try {
			const r = await fetch('/api/oracle/account', { credentials: 'same-origin' });
			if (r.ok) return { creds: (await r.json()) as OracleCreds, note: hello };
			return { creds: null, note: r.status === 401 ? guest : down };
		} catch {
			return { creds: null, note: down };
		}
	}
	private set(state: LabState, message = this.message) {
		this.state = state;
		this.message = message;
		this.dispatchEvent(new Event('state'));
	}

	boot(): Promise<void> {
		this.booting ??= this.doBoot().catch((e) => {
			this.booting = null;
			console.error(e);
			this.set('error', String((e as Error)?.message ?? e));
		});
		return this.booting;
	}

	private async doBoot() {
		this.set('checking', '');
		const uk = await import('unkernel/web');
		const support = await uk.checkSupport();
		if (!support.ok) {
			this.set('unsupported', support.problems.join('; '));
			return;
		}
		this.set('booting', '');
		const ora = this.oracle ? this.oracleAccount() : null;
		// Oracle pages: sqlplus on a read-only disk (read lazily, only the parts
		// sqlplus touches) and a network that reaches only the database.
		const extra = this.oracle
			? {
					net: { kind: 'net', backend: { kind: 'wisp', servers: `${location.protocol === 'https:' ? 'wss' : 'ws'}://${location.host}/lab/net` } }
				}
			: {};
		const disks: unknown[] = [{ kind: 'data', template: 'bundled', name: DISK }];
		if (this.oracle) disks.push({ kind: 'http', url: '/vm/oracle.erofs', readOnly: true, prefetch: false });
		const vm = (await uk.createKernel({
			kernel: '/vm/unkernel.wasm',
			distro: '/vm/rocky9.erofs',
			memoryMiB: 1024,
			memoryFallbackMiB: [768, 512],
			disks,
			...extra,
			onProgress: (p: { loaded?: number; total?: number }) => {
				if (p?.loaded && p?.total) this.set('booting', `${(p.loaded / 1e6).toFixed(1)} / ${(p.total / 1e6).toFixed(1)} MB`);
			}
		} as never)) as unknown as Kernel;
		this.vm = vm;
		await vm
			.exec('bash', ['-c', personalizeScript(this.identity.username, this.identity.displayName)], { user: 'root' })
			.catch((e: unknown) => console.warn('personalize failed', e));
		let note = '';
		if (ora) {
			const a = await ora;
			this.oracleCreds = a.creds;
			this.env = oracleEnv(a.creds);
			note = a.note;
			await vm
				.exec('bash', ['-c', oracleScript(a.creds)], { user: 'root' })
				.catch((e: unknown) => console.warn('oracle setup failed', e));
		}
		this.banner(note);
		await this.openShell();
		this.set('ready', '');
		vm.exited.then(() => {
			this.vm = null;
			this.pty = null;
			this.booting = null;
			this.set('idle', '');
		});
	}

	private emit(b: Uint8Array) {
		this.scrollback.push(b);
		this.scrollbackBytes += b.length;
		while (this.scrollbackBytes > 200_000 && this.scrollback.length > 1) this.scrollbackBytes -= this.scrollback.shift()!.length;
		for (const s of this.sinks) s(b);
	}

	/** Starts a login shell; resolves once it prints its first output (the prompt). */
	private async openShell() {
		if (!this.vm) return;
		const pty = await this.vm.spawn('bash', ['-l'], { cols: this.size.cols, rows: this.size.rows, cwd: '/home/user', env: this.env });
		this.pty = pty;
		const reader = pty.output.getReader();
		let spoke: () => void = () => {};
		const first = new Promise<void>((res) => (spoke = res));
		(async () => {
			for (;;) {
				const { value, done } = await reader.read();
				if (done) break;
				if (value) {
					this.emit(value);
					spoke();
				}
			}
			spoke();
		})();
		pty.ended.then(() => {
			if (this.vm && this.pty === pty) {
				this.emit(new TextEncoder().encode('\r\n[shell exited. Starting a new one.]\r\n'));
				void this.openShell();
			}
		});
		// Keep the boot screen until the prompt is there, at most 20 s.
		await Promise.race([first, new Promise((r) => setTimeout(r, 20000))]);
	}

	private banner(note = '') {
		const amber = (t: string) => `\x1b[38;5;214m${t}\x1b[0m`;
		const dim = (t: string) => `\x1b[2m${t}\x1b[0m`;
		const lines = this.identity.greeting.map((l, i) => (i === 0 ? amber(l) : dim(l)));
		if (note) lines.push(amber(note));
		if (lines.length) this.emit(new TextEncoder().encode(lines.join('\r\n') + '\r\n\r\n'));
	}

	attach(sink: (b: Uint8Array) => void) {
		for (const chunk of this.scrollback) sink(chunk);
		this.sinks.add(sink);
		return () => this.sinks.delete(sink);
	}

	/** Keys from the terminal. Also tracks the typed line, so the page knows
	 *  which commands the learner ran (for the crew). */
	input(data: string) {
		void this.pty?.write(data);
		this.track(data);
	}
	private track(data: string) {
		if (data.startsWith('\x1b')) return; // arrows and other keys
		for (const ch of data) {
			if (ch === '\r' || ch === '\n') {
				const l = this.line.trim();
				this.line = '';
				if (l) this.dispatchEvent(new CustomEvent('command', { detail: l }));
			} else if (ch === '\x7f' || ch === '\b') this.line = this.line.slice(0, -1);
			else if (ch === '\x03' || ch === '\x15') this.line = '';
			else if (ch >= ' ') this.line += ch;
		}
	}
	resize(cols: number, rows: number) {
		this.size = { cols, rows };
		this.pty?.resize(cols, rows);
	}
	/** Type a command into the visible shell; enter=true also runs it. */
	type(cmd: string, enter = true) {
		const c = cmd.replace(/\n+$/, '');
		this.input(enter ? c + '\r' : c);
	}

	private setups: Promise<unknown> = Promise.resolve();
	/** Runs a setup script as root, once (a marker file remembers it). See
	 *  the old lab.svelte.ts for the full story; the behaviour is the same. */
	setupOnce(key: string, script: string, o: { force?: boolean; clear?: string } = {}): Promise<ExecResult | null> {
		const m = (k: string) => `/home/user/.ll-prepared-${k.replace(/[^a-zA-Z0-9_.-]+/g, '-')}`;
		const job = this.setups.then(async () => {
			// Oracle: new (empty) schemas have a new epoch, so every setup runs again.
			await this.boot();
			const marker = m(this.oracleCreds ? `${key}-o${this.oracleCreds.epoch}` : key);
			if (!o.force && (await this.exec(`test -e ${marker}`, 'user')).exitCode === 0) return null;
			if (o.clear) await this.exec(`rm -f ${m(o.clear)}*`, 'user');
			const r = await this.exec(script, 'root');
			if (r.exitCode === 0) await this.exec(`touch ${marker}`, 'user');
			return r;
		});
		this.setups = job.catch(() => {});
		return job;
	}

	/** A program of its own on pipes (as user, with the lab's env), outside
	 *  the shell. The SQL window keeps its sqlplus session in one of these. */
	async spawnProc(script: string): Promise<Proc> {
		await this.boot();
		if (!this.vm) throw new Error(this.message || 'lab not running');
		const p = await this.vm.spawn('bash', ['-c', script], { pty: false, cwd: '/home/user', env: this.env });
		return p as unknown as Proc;
	}

	async exec(script: string, user: 'root' | 'user' = 'user'): Promise<ExecResult> {
		await this.boot();
		if (!this.vm) throw new Error(this.message || 'lab not running');
		return this.vm
			.exec('bash', ['-c', script], { user, env: this.env, signal: AbortSignal.timeout(60_000) })
			.catch((e: unknown) => ({ stdout: '', stderr: String((e as Error)?.message ?? e), exitCode: -1 }));
	}

	async reset() {
		const uk = await import('unkernel/web');
		try {
			await this.vm?.exec('poweroff', [], { user: 'root' });
		} catch {
			/* the VM is going down */
		}
		await new Promise((r) => setTimeout(r, 800));
		// Oracle: empty both of the learner's schemas too.
		if (this.oracleCreds) await fetch('/api/oracle/reset', { method: 'POST', credentials: 'same-origin' }).catch(() => {});
		await uk.resetDataDisk({ name: DISK });
		location.reload();
	}
}

export const lab = new Lab();
