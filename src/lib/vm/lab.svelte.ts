// One Rocky Linux 9 lab VM per browser tab, kept alive across page
// navigation. The learner's changes persist in IndexedDB (unkernel's data
// disk, which holds the distro's writable layer). Exercises use exec():
// setup as root, check as user.
import { browser } from '$app/environment';
import { linuxUsername, personalizeScript } from './personalize';

export type LabIdentity = { username: string; displayName: string; greeting: string[] };

type ExecResult = { stdout: string; stderr: string; exitCode: number | null };
type Pty = {
	output: ReadableStream<Uint8Array>;
	write(d: string | Uint8Array): Promise<void>;
	resize(c: number, r: number): void;
	ended: Promise<unknown>;
};
type Kernel = {
	exec(f: string, a: string[], o?: Record<string, unknown>): Promise<ExecResult>;
	spawn(f?: string, a?: string[], o?: Record<string, unknown>): Promise<Pty>;
	exited: Promise<unknown>;
};

const DISK = 'learnlinux';

class Lab {
	state = $state<'idle' | 'checking' | 'booting' | 'ready' | 'unsupported' | 'error'>('idle');
	message = $state('');
	vm: Kernel | null = null;
	pty: Pty | null = null;
	private sinks = new Set<(b: Uint8Array) => void>();
	private scrollback: Uint8Array[] = [];
	private scrollbackBytes = 0;
	private booting: Promise<void> | null = null;
	private size = { cols: 80, rows: 24 };
	identity = $state<LabIdentity>({ username: 'guest', displayName: 'Guest', greeting: [] });
	/** Who the lab belongs to. Set before boot; applied on every boot. */
	setIdentity(id: LabIdentity) {
		this.identity = { ...id, username: linuxUsername(id.username) };
	}
	get username() {
		return this.identity.username;
	}

	boot(): Promise<void> {
		if (!browser) return Promise.resolve();
		this.booting ??= this.doBoot().catch((e) => {
			this.state = 'error';
			this.message = String((e as Error)?.message ?? e);
			this.booting = null;
			console.error(e);
		});
		return this.booting;
	}

	private async doBoot() {
		this.state = 'checking';
		const uk = await import('unkernel/web');
		const support = await uk.checkSupport();
		if (!support.ok) {
			this.state = 'unsupported';
			this.message = support.problems.join('; ');
			return;
		}
		this.state = 'booting';
		const vm = (await uk.createKernel({
			kernel: '/vm/unkernel.wasm',
			distro: '/vm/rocky9.erofs',
			memoryMiB: 1024,
			memoryFallbackMiB: [768, 512],
			disks: [{ kind: 'data', template: 'bundled', name: DISK }],
			onProgress: (p: { stage?: string; loaded?: number; total?: number }) => {
				if (p?.loaded && p?.total) this.message = `${(p.loaded / 1e6).toFixed(1)} / ${(p.total / 1e6).toFixed(1)} MB`;
			}
		} as never)) as unknown as Kernel;
		this.vm = vm;
		// The learner's own name on the machine (whoami, prompt, ls -l).
		await vm
			.exec('bash', ['-c', personalizeScript(this.identity.username, this.identity.displayName)], { user: 'root' })
			.catch((e: unknown) => console.warn('personalize failed', e));
		this.banner();
		await this.openShell();
		this.state = 'ready';
		vm.exited.then(() => {
			this.state = 'idle';
			this.vm = null;
			this.pty = null;
			this.booting = null;
		});
	}

	private async openShell() {
		if (!this.vm) return;
		const pty = await this.vm.spawn('bash', ['-l'], { cols: this.size.cols, rows: this.size.rows, cwd: '/home/user' });
		this.pty = pty;
		const reader = pty.output.getReader();
		(async () => {
			for (;;) {
				const { value, done } = await reader.read();
				if (done) break;
				if (!value) continue;
				this.scrollback.push(value);
				this.scrollbackBytes += value.length;
				while (this.scrollbackBytes > 200_000 && this.scrollback.length > 1) this.scrollbackBytes -= this.scrollback.shift()!.length;
				for (const s of this.sinks) s(value);
			}
		})();
		// A shell the learner exits is replaced by a fresh one.
		pty.ended.then(() => {
			if (this.vm && this.pty === pty) {
				for (const s of this.sinks) s(new TextEncoder().encode('\r\n[shell exited. Starting a new one.]\r\n'));
				void this.openShell();
			}
		});
	}

	/** A short greeting at the top of the terminal (not sent to the shell). */
	private banner() {
		const amber = (t: string) => `\x1b[38;5;214m${t}\x1b[0m`;
		const dim = (t: string) => `\x1b[2m${t}\x1b[0m`;
		const lines = this.identity.greeting.map((l, i) => (i === 0 ? amber(l) : dim(l)));
		if (!lines.length) return;
		const out = new TextEncoder().encode(lines.join('\r\n') + '\r\n\r\n');
		this.scrollback.push(out);
		this.scrollbackBytes += out.length;
		for (const s of this.sinks) s(out);
	}

	/** Attach a terminal view; it gets the scrollback first. Returns a detach function. */
	attach(sink: (b: Uint8Array) => void) {
		for (const chunk of this.scrollback) sink(chunk);
		this.sinks.add(sink);
		return () => this.sinks.delete(sink);
	}
	input(data: string) {
		void this.pty?.write(data);
	}
	resize(cols: number, rows: number) {
		this.size = { cols, rows };
		this.pty?.resize(cols, rows);
	}
	/** Type a command into the visible shell (for "Run in terminal"). */
	type(cmd: string) {
		this.input(cmd.replace(/\n+$/, '') + '\r');
	}

	private setups: Promise<unknown> = Promise.resolve();
	/**
	 * Runs a setup script as root, once. A marker file in the home remembers
	 * it, so it survives reloads (and goes away with a lab reset). Setups run
	 * one after another, in the order they were asked for, so two never touch
	 * the same folder at once. `force` runs it again (Reset). `clear` is a
	 * marker prefix to drop first, because this setup may have replaced
	 * files that those setups made. Returns null when it was already done.
	 */
	setupOnce(key: string, script: string, o: { force?: boolean; clear?: string } = {}): Promise<ExecResult | null> {
		const m = (k: string) => `/home/user/.ll-prepared-${k.replace(/[^a-zA-Z0-9_.-]+/g, '-')}`;
		const marker = m(key);
		const job = this.setups.then(async () => {
			if (!o.force && (await this.exec(`test -e ${marker}`, 'user')).exitCode === 0) return null;
			if (o.clear) await this.exec(`rm -f ${m(o.clear)}*`, 'user');
			const r = await this.exec(script, 'root');
			if (r.exitCode === 0) await this.exec(`touch ${marker}`, 'user');
			return r;
		});
		this.setups = job.catch(() => {});
		return job;
	}

	async exec(script: string, user: 'root' | 'user' = 'user'): Promise<ExecResult> {
		await this.boot();
		if (!this.vm) throw new Error(this.message || 'lab not running');
		return this.vm
			.exec('bash', ['-c', script], { user, signal: AbortSignal.timeout(60_000) })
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
		await uk.resetDataDisk({ name: DISK });
		location.reload();
	}
}

export const lab = new Lab();
