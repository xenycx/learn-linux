// One Rocky Linux 9 lab VM per page. The learner's changes persist in
// IndexedDB (unkernel's data disk). Exercises use exec(): setup as root,
// check as user. Port of src/lib/vm/lab.svelte.ts without Svelte.
import { version as UK_VERSION } from 'unkernel/package.json';
import { dropSnap, loadSnap, saveSnap } from './labsnap';
import { linuxUsername, oracleEnv, oracleScript, personalizeScript, type OracleCreds } from './personalize';

export type LabIdentity = { username: string; displayName: string; greeting: string[]; otherTab?: string };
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
type TtySession = { id: string; cols: number; rows: number };
type Snapshot = { ttys?: TtySession[] };
type Kernel = {
	exec(f: string, a: string[], o?: Record<string, unknown>): Promise<ExecResult>;
	spawn(f?: string, a?: string[], o?: Record<string, unknown>): Promise<Pty>;
	attach(s: TtySession, o?: Record<string, unknown>): Promise<Pty>;
	snapshot(o?: Record<string, unknown>): Promise<Snapshot>;
	stop(): unknown;
	exited: Promise<unknown>;
};

const DISK = 'learnlinux';
const KERNEL = '/vm/unkernel.wasm';
/** A saved machine above this size is saved again without the guest's file cache. */
const SNAP_LEAN = 150e6;

/** The kernel (12 MB) from Cache Storage, kept per unkernel version, so a
 *  later page neither downloads it nor asks the server whether it changed.
 *  The first page fetches it once and keeps a copy. Compiled here once, so
 *  a refused restore and the boot after it share the module. */
async function kernelModule(): Promise<WebAssembly.Module | string> {
	const key = `${KERNEL}?v=${encodeURIComponent(UK_VERSION)}`;
	try {
		const c = await caches.open('learnlinux-vm');
		const hit = await c.match(key);
		if (hit) return await WebAssembly.compileStreaming(hit).catch(async () => (await c.delete(key), KERNEL));
		const r = await fetch(KERNEL);
		if (!r.ok || !r.body) return KERNEL;
		const [mine, kept] = r.body.tee();
		void c
			.put(key, new Response(kept, { headers: { 'Content-Type': 'application/wasm' } }))
			.then(async () => {
				for (const k of await c.keys()) if (!k.url.endsWith(key)) await c.delete(k);
			})
			.catch(() => {});
		return await WebAssembly.compileStreaming(new Response(mine, { headers: { 'Content-Type': 'application/wasm' } }));
	} catch {
		return KERNEL;
	}
}

/** The tab lock on the saved disk (unkernel leaves it to the page). Held
 *  until the page goes; a reload gets it back at once, another tab waits a
 *  moment and then runs on a copy. */
function ownDisk(): Promise<boolean> {
	if (!navigator.locks) return Promise.resolve(true);
	return new Promise((res) => {
		navigator.locks
			.request('learnlinux-lab-disk', { signal: AbortSignal.timeout(2000) }, () => {
				res(true);
				return new Promise(() => {});
			})
			.catch(() => res(false));
	});
}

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
		const t0 = performance.now();
		this.set('checking', '');
		const saved = loadSnap();
		const kernel = kernelModule();
		const uk = await import('unkernel/web');
		const support = await uk.checkSupport();
		if (!support.ok) {
			this.set('unsupported', support.problems.join('; '));
			return;
		}
		this.set('booting', '');
		const ora = this.oracle ? this.oracleAccount() : null;
		// One tab owns the saved disk. Another tab gets a copy in memory and
		// never saves (two machines on one disk would break its files).
		this.owner = await ownDisk();
		// Oracle pages: sqlplus on a read-only disk (read lazily, only the parts
		// sqlplus touches) and a network that reaches only the database.
		const extra = this.oracle
			? {
					net: { kind: 'net', backend: { kind: 'wisp', servers: `${location.protocol === 'https:' ? 'wss' : 'ws'}://${location.host}/lab/net` } }
				}
			: {};
		const disks: unknown[] = [{ kind: 'data', template: 'bundled', name: DISK, ...(this.owner ? {} : { mode: 'snapshot' }) }];
		if (this.oracle) disks.push({ kind: 'http', url: '/vm/oracle.erofs', readOnly: true, prefetch: false });
		// In a worker: the page stays smooth, and when the page goes away the
		// worker and its 1 GiB of memory go at once. Inline, the memory of
		// earlier pages waited for garbage collection, and after a few
		// reloads a new lab could not get its memory.
		const base = { kernel: await kernel, distro: '/vm/rocky9.erofs', disks, worker: true, ...extra };

		let note = '';
		if (ora) {
			const a = await ora;
			this.oracleCreds = a.creds;
			this.env = oracleEnv(a.creds);
			note = a.note;
		}

		// A refresh or the next page: resume the machine saved by the last page.
		const snap = this.owner ? await saved : null;
		if (!this.owner) {
			this.noSave = true;
			note = [note, this.identity.otherTab ?? ''].filter(Boolean).join('\r\n');
		}
		if (snap && snap.meta.key === this.snapKey()) {
			const vm = await this.restore(uk, base, snap.data).catch((e: unknown) => {
				console.info('lab: saved machine not usable, booting:', (e as Error)?.message ?? e);
				void dropSnap();
				return null;
			});
			if (vm) {
				console.info(`lab: resumed in ${Math.round(performance.now() - t0)} ms (${(snap.meta.bytes / 1e6).toFixed(0)} MB saved ${Math.round((Date.now() - snap.meta.at) / 1000)} s ago)`);
				return;
			}
		}

		const vm = (await uk.createKernel({
			...base,
			memoryMiB: 1024,
			memoryFallbackMiB: [768, 512],
			onProgress: (p: { loaded?: number; total?: number }) => {
				if (p?.loaded && p?.total) this.set('booting', `${(p.loaded / 1e6).toFixed(1)} / ${(p.total / 1e6).toFixed(1)} MB`);
			}
		} as never)) as unknown as Kernel;
		this.vm = vm;
		await vm
			.exec('bash', ['-c', personalizeScript(this.identity.username, this.identity.displayName)], { user: 'root' })
			.catch((e: unknown) => console.warn('personalize failed', e));
		if (ora) {
			await vm
				.exec('bash', ['-c', oracleScript(this.oracleCreds)], { user: 'root' })
				.catch((e: unknown) => console.warn('oracle setup failed', e));
		}
		this.banner(note);
		await this.openShell();
		this.started(vm);
		console.info(`lab: booted in ${Math.round(performance.now() - t0)} ms`);
		// Save the fresh machine at once, so the next page already resumes.
		this.changed = true;
		void this.save(true);
	}

	/** Resumes a saved machine; rejects when unkernel says it does not fit (another image, a disk written since). */
	private async restore(uk: typeof import('unkernel/web'), base: Record<string, unknown>, data: Blob): Promise<Kernel> {
		const s = uk.decodeSnapshot(new Uint8Array(await data.arrayBuffer()));
		const vm = (await uk.createKernel({ ...base, restore: s, transferRestore: true } as never)) as unknown as Kernel;
		this.vm = vm;
		try {
			const tty = (s as unknown as Snapshot).ttys?.[0];
			const pty = tty ? await vm.attach(tty, { cols: this.size.cols, rows: this.size.rows }).catch(() => null) : null;
			// No shell to take over (an older guest): a fresh one, the files are there.
			await this.openShell(pty ?? undefined);
		} catch (e) {
			// Never two machines on one disk: stop this one before the boot.
			this.vm = null;
			await Promise.resolve(vm.stop()).catch(() => {});
			throw e;
		}
		this.started(vm);
		return vm;
	}

	private started(vm: Kernel) {
		performance.mark('lab-ready');
		this.set('ready', '');
		vm.exited.then(() => {
			if (this.vm !== vm) return;
			this.vm = null;
			this.pty = null;
			this.booting = null;
			this.set('idle', '');
		});
		if (!this.hooked) {
			this.hooked = true;
			// A hidden tab may be closed or frozen next: save now.
			document.addEventListener('visibilitychange', () => document.visibilityState === 'hidden' && void this.save(true));
			addEventListener('pagehide', () => void this.save(true));
		}
	}

	// ---------- saving the machine ----------
	// After something happened (a command, a check, a setup) and the lab has
	// been quiet for a moment, the machine is saved. The saved copy stays
	// good until the guest writes its disk again; then the next quiet moment
	// saves a new one. A restore of a stale copy is refused by unkernel.
	private hooked = false;
	private changed = false;
	private busy = 0;
	private quietAt = 0;
	private timer: ReturnType<typeof setTimeout> | null = null;
	private saving: Promise<void> | null = null;
	private noSave = false;
	private owner = true;

	private snapKey() {
		const c = this.oracleCreds;
		return JSON.stringify([1, this.identity.username, this.identity.displayName, this.oracle ? (c ? [c.user, c.epoch] : 'o') : 0]);
	}
	/** Something changed in the guest: save at the next quiet moment. */
	private touch() {
		this.changed = true;
		this.quiet();
	}
	/** Activity (output, keys): push the save back a little. */
	private quiet() {
		this.quietAt = performance.now();
		if (this.changed) this.saveSoon(1500);
	}
	private saveSoon(ms: number) {
		if (this.timer) clearTimeout(this.timer);
		this.timer = setTimeout(() => {
			this.timer = null;
			void this.save(ms === 0);
		}, ms);
	}
	private async save(now: boolean) {
		if (!this.changed || this.noSave || this.saving || this.state !== 'ready' || !this.vm) return;
		if (this.busy > 0 || (!now && performance.now() - this.quietAt < 1400)) return this.saveSoon(1500);
		const vm = this.vm;
		this.changed = false;
		const t0 = performance.now();
		this.saving = (async () => {
			try {
				const uk = await import('unkernel/web');
				// Keep the guest's file cache, so the resumed machine does not
				// download the files it just used again. When the cache has
				// grown large, save without it.
				let bytes = uk.encodeSnapshot((await vm.snapshot({ dropCaches: false })) as never);
				if (bytes.byteLength > SNAP_LEAN) bytes = uk.encodeSnapshot((await vm.snapshot({ dropCaches: true })) as never);
				const t1 = performance.now();
				await saveSnap(this.snapKey(), bytes);
				console.info(`lab: saved (${(bytes.byteLength / 1e6).toFixed(0)} MB, snapshot ${Math.round(t1 - t0)} ms, store ${Math.round(performance.now() - t1)} ms)`);
			} catch (e) {
				// A disk kept in memory only (another tab has the lab), no quota:
				// stop trying here, and keep what another tab saved.
				console.info('lab: not saved:', (e as Error)?.message ?? e);
				this.noSave = true;
			} finally {
				this.saving = null;
			}
		})();
		await this.saving;
	}

	private emit(b: Uint8Array) {
		this.scrollback.push(b);
		this.scrollbackBytes += b.length;
		while (this.scrollbackBytes > 200_000 && this.scrollback.length > 1) this.scrollbackBytes -= this.scrollback.shift()!.length;
		for (const s of this.sinks) s(b);
	}

	/** Starts a login shell (or reads one taken over after a restore);
	 *  resolves once it prints its first output (the prompt). The shell is
	 *  detachable, so a saved machine brings it back as it was. */
	private async openShell(given?: Pty) {
		if (!this.vm) return;
		const pty =
			given ?? (await this.vm.spawn('bash', ['-l'], { cols: this.size.cols, rows: this.size.rows, cwd: '/home/user', env: this.env, detachable: true }));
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
					this.quiet();
					spoke();
				}
			}
			spoke();
		})();
		pty.ended.then(() => {
			if (this.vm && this.pty === pty) {
				this.emit(new TextEncoder().encode('\r\n[shell exited. Starting a new one.]\r\n'));
				this.openShell().catch(() => {}); // the machine is going down (reset)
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
		if (data.includes('\r')) this.touch();
		else this.quiet();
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
		const p = (await this.vm.spawn('bash', ['-c', script], { pty: false, cwd: '/home/user', env: this.env })) as unknown as Proc;
		this.touch();
		void p.ended.finally(() => this.touch());
		return p;
	}

	async exec(script: string, user: 'root' | 'user' = 'user'): Promise<ExecResult> {
		await this.boot();
		if (!this.vm) throw new Error(this.message || 'lab not running');
		this.busy++;
		try {
			return await this.vm
				.exec('bash', ['-c', script], { user, env: this.env, signal: AbortSignal.timeout(60_000) })
				.catch((e: unknown) => ({ stdout: '', stderr: String((e as Error)?.message ?? e), exitCode: -1 }));
		} finally {
			this.busy--;
			this.touch();
		}
	}

	async reset() {
		// A copy in memory (the lab is open in another tab): a reload makes a new copy.
		if (!this.owner) return location.reload();
		const uk = await import('unkernel/web');
		this.noSave = true;
		await this.saving;
		await dropSnap();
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
