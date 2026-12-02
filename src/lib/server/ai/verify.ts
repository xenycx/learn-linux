// Runs a workbook's exercises and examples in fresh lab VMs (Node unkernel).
// Exercise: setup(root) -> check(user) must FAIL -> solution(user) -> check must PASS.
// Example: setup(root) -> command(user); the real output is stored on the section.
// Paths: every ~/... path in a task must exist after setup or after the solution.
// Together: as in the learner's lab, all setups run first (page order), then
// each solution; every check must still pass (no setup may undo another's files).
import { existsSync } from 'node:fs';
import { env } from '$env/dynamic/private';
import { exercisesOf, type Workbook } from '$lib/workbook';
import type { Failure } from './prompts';
import { personalizeScript } from '$lib/vm/personalize';

/**
 * Version of the verifier rules. Bump it when the checks get stricter: the
 * autopilot then re-checks every published day (job recheck_days) and sends
 * the ones that fail to the AI for a rewrite.
 * 1: task paths must exist; all setups run together in page order.
 */
export const VERIFY_VERSION = 1;

type Res = { exitCode: number | null; stdout: string; stderr: string };
type VM = { exec: (f: string, a: string[], o: Record<string, unknown>) => Promise<Res> };

export function imagePath(): string {
	const candidates = [env.VM_IMAGE_PATH, `${env.VM_DIR || 'vm'}/rocky9.erofs`, 'out/rocky9.erofs'];
	const found = candidates.find((p) => p && existsSync(p));
	if (!found) throw new Error('lab image not found (set VM_IMAGE_PATH or run scripts/fetch-vm.mjs)');
	return found;
}

async function boot(): Promise<VM> {
	const { createKernel } = await import('unkernel');
	const vm = (await createKernel({ distro: imagePath(), memoryMiB: Number(env.VM_MEMORY_MIB ?? 640) })) as unknown as VM;
	// Same as a learner's lab: uid 1000 is named after the learner, not "user".
	// A check that hard-codes the name "user" fails here, as it would for them.
	await run(vm, personalizeScript('tester', 'Test Learner'), 'root');
	return vm;
}
const run = (vm: VM, script: string, user: string): Promise<Res> =>
	vm
		.exec('bash', ['-c', script], { user, signal: AbortSignal.timeout(90_000) })
		.catch((e: unknown) => ({ exitCode: -1, stdout: '', stderr: String((e as Error)?.message ?? e) }));
const stop = (vm: VM) => vm.exec('poweroff', [], { user: 'root' }).catch(() => {});

/** Home paths named in a task's code spans (`~/day1/logs`, `/home/user/x.txt`). */
export function taskPaths(task: string): string[] {
	const out = new Set<string>();
	for (const [, code] of task.matchAll(/`([^`\n]+)`/g)) {
		const p = code.trim().replace(/[.,:;]+$/, '').replace(/\/+$/, '');
		if (/^(~|\/home\/user)\/[\w.\/-]+$/.test(p) && !p.includes('..')) out.add(p.replace(/^~/, '/home/user'));
	}
	return [...out];
}
/** The paths that do not exist in the VM right now. */
async function missing(vm: VM, paths: string[]): Promise<string[]> {
	if (!paths.length) return [];
	const r = await run(vm, paths.map((p) => `[ -e '${p}' ] || echo '${p}'`).join('\n'), 'root');
	return r.stdout.split('\n').filter(Boolean);
}

export async function verifyWorkbook(wb: Workbook, log: (s: string) => void = () => {}) {
	const failures: Failure[] = [];
	for (const ex of exercisesOf(wb)) {
		const vm = await boot();
		try {
			const s = await run(vm, ex.setup, 'root');
			if (s.exitCode !== 0) {
				failures.push({ id: ex.id, phase: 'setup', problem: `setup exited ${s.exitCode}`, ...s });
				continue;
			}
			const paths = taskPaths(ex.task);
			let absent = await missing(vm, paths);
			const before = await run(vm, ex.check, 'user');
			if (before.exitCode === 0) {
				failures.push({ id: ex.id, phase: 'check-before', problem: 'check PASSES before the learner did anything; it must fail right after setup', ...before });
				continue;
			}
			const sol = await run(vm, ex.solution, 'user');
			const after = await run(vm, ex.check, 'user');
			if (absent.length) absent = await missing(vm, absent);
			if (absent.length) {
				failures.push({
					id: ex.id,
					phase: 'paths',
					problem: `the task names ${absent.map((p) => p.replace('/home/user', '~')).join(', ')} but setup does not create it (and the solution does not either). Task text and setup must use the same paths`,
					stdout: '',
					stderr: ''
				});
				continue;
			}
			if (after.exitCode !== 0) {
				failures.push({
					id: ex.id,
					phase: 'check-after',
					problem: `check FAILS after the reference solution (solution exit ${sol.exitCode})`,
					stdout: `solution output: ${sol.stdout}${sol.stderr}\ncheck output: ${after.stdout}`,
					stderr: after.stderr
				});
				continue;
			}
			log(`  ✓ exercise ${ex.id}`);
		} finally {
			await stop(vm);
		}
	}
	// The learner's lab runs every setup once, in page order, before any work.
	const all = exercisesOf(wb);
	if (all.length > 1 && !failures.length) {
		const vm = await boot();
		try {
			for (const ex of all) await run(vm, ex.setup, 'root');
			for (const ex of all) {
				await run(vm, ex.solution, 'user');
				const r = await run(vm, ex.check, 'user');
				if (r.exitCode !== 0)
					failures.push({
						id: ex.id,
						phase: 'together',
						problem:
							'check FAILS when all setups run first in page order and then the solutions (this is how the learner gets them). A later setup deletes or changes this exercise\'s files. Setups must only add their own files: never rm -rf a folder or ~/answers that another exercise uses',
						...r
					});
			}
			if (!failures.length) log(`  ✓ ${all.length} exercises work together`);
		} finally {
			await stop(vm);
		}
	}
	const examples = wb.sections.filter((s) => s.type === 'example');
	if (examples.length) {
		const vm = await boot();
		try {
			for (const [i, ex] of examples.entries()) {
				if (ex.type !== 'example') continue;
				if (ex.setup) await run(vm, ex.setup, 'root');
				const r = await run(vm, ex.command, 'user');
				ex.output = (r.stdout + r.stderr).slice(0, 2500);
				if (ex.expect_error) {
					if (r.exitCode === 0) failures.push({ id: `example-${i + 1}`, phase: 'example', problem: `example is marked expect_error but succeeded: ${ex.command}`, ...r });
				} else if (r.exitCode !== 0 && /command not found|No such file or directory/.test(r.stderr)) {
					failures.push({ id: `example-${i + 1}`, phase: 'example', problem: `example command failed (exit ${r.exitCode}): ${ex.command}`, ...r });
				}
			}
			log(`  ✓ ${examples.length} examples captured`);
		} finally {
			await stop(vm);
		}
	}
	for (const f of failures) log(`  ✗ ${f.id} [${f.phase}] ${f.problem}`);
	return { ok: failures.length === 0, failures };
}
