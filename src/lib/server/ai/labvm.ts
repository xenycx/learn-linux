// Lab VMs on the server (the checker). Three rules keep the 2 GiB box alive:
// - One user of the lab at a time: jobs and the admin "Check in VM" share one lock.
// - Every VM runs in its own worker thread. Inline kernels leaked about 110 MB
//   per boot (never freed), so a re-check of a course ran out of memory.
// - Boot once, personalize, snapshot. Each fresh VM is restored from that
//   snapshot: about 0.3 s instead of a full boot. Only the used pages of the
//   snapshot take real memory (about 50 MB).
import { existsSync } from 'node:fs';
import { env } from '$env/dynamic/private';
import { personalizeScript } from '$lib/vm/personalize';

export type Res = { exitCode: number | null; stdout: string; stderr: string };
export type VM = {
	exec: (f: string, a: string[], o: Record<string, unknown>) => Promise<Res>;
	stop: () => Promise<unknown>;
	exited: Promise<unknown>;
};
type Snapshot = object;

export function imagePath(): string {
	const candidates = [env.VM_IMAGE_PATH, `${env.VM_DIR || 'vm'}/rocky9.erofs`, 'out/rocky9.erofs'];
	const found = candidates.find((p) => p && existsSync(p));
	if (!found) throw new Error('lab image not found (set VM_IMAGE_PATH or run scripts/fetch-vm.mjs)');
	return found;
}

export const run = (vm: VM, script: string, user: string, ms = 90_000): Promise<Res> =>
	vm
		.exec('bash', ['-c', script], { user, signal: AbortSignal.timeout(ms) })
		.catch((e: unknown) => ({ exitCode: -1, stdout: '', stderr: String((e as Error)?.message ?? e) }));

const stopVm = async (vm: VM) => {
	await vm.stop().catch(() => {});
	await Promise.race([vm.exited.catch(() => {}), new Promise((r) => setTimeout(r, 5000))]);
};

let snapshot: Snapshot | null = null;

/** A booted, personalized machine, saved. Kept between checks: the image only changes with a deploy. */
async function base(): Promise<Snapshot> {
	if (snapshot) return snapshot;
	const { createKernel } = await import('unkernel');
	const vm = (await createKernel({
		distro: imagePath(),
		memoryMiB: Number(env.VM_MEMORY_MIB ?? 640),
		worker: true
	} as never)) as unknown as VM & { snapshot: (o: object) => Promise<Snapshot> };
	try {
		// Same as a learner's lab: uid 1000 is named after the learner, not "user".
		// A check that hard-codes the name "user" fails here, as it would for them.
		const p = await run(vm, personalizeScript('tester', 'Test Learner'), 'root');
		if (p.exitCode !== 0) throw new Error(`personalize failed: ${p.stderr || p.stdout}`);
		snapshot = await vm.snapshot({ stop: true });
		return snapshot;
	} finally {
		await stopVm(vm);
	}
}

async function restore(): Promise<VM> {
	const { createKernel } = await import('unkernel');
	for (let attempt = 0; ; attempt++) {
		try {
			return (await createKernel({ distro: imagePath(), restore: await base(), worker: true } as never)) as unknown as VM;
		} catch (e) {
			// A bad or stale snapshot: drop it and boot a new one, once.
			snapshot = null;
			if (attempt) throw e;
		}
	}
}

let chain: Promise<unknown> = Promise.resolve();
let busy = false;

/** True while a check is using the lab. */
export const labBusy = () => busy;

/**
 * Use the lab. Waits for any other user first. `fresh()` gives a new clean
 * machine; every machine is stopped when `fn` ends.
 */
export function withLab<T>(fn: (fresh: () => Promise<VM>) => Promise<T>, log: (s: string) => void = () => {}): Promise<T> {
	const task = chain.then(async () => {
		busy = true;
		const open = new Set<VM>();
		const started = Date.now();
		let count = 0;
		const fresh = async () => {
			const vm = await restore();
			open.add(vm);
			count++;
			vm.exited.finally(() => open.delete(vm));
			return vm;
		};
		try {
			return await fn(fresh);
		} finally {
			await Promise.all([...open].map(stopVm));
			busy = false;
			const m = process.memoryUsage();
			const line = `lab: ${count} machine${count === 1 ? '' : 's'} in ${((Date.now() - started) / 1000).toFixed(1)} s, server memory ${Math.round(m.rss / 1e6)} MB`;
			console.log(`[lab] ${line}`);
			log(`  ${line}`);
		}
	});
	chain = task.catch(() => {});
	return task;
}

/** Stop a machine early (when a step is done with it). */
export const stop = stopVm;
