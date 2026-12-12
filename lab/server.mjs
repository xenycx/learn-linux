// Lab helper for the Go app: runs lab VMs (unkernel, a Node package) and the
// exercise verifier. Port of src/lib/server/ai/labvm.ts and verify.ts.
//
// It listens on 127.0.0.1 only (LAB_PORT, default 3199):
//   GET  /healthz            {ok, verifyVersion, busy}
//   GET  /busy               {busy}
//   POST /verify {workbook}  NDJSON stream: {log}, {progress}, then {result}
//   POST /run {script, user, ms?}  {exitCode, stdout, stderr}
//
// Three rules keep the 2 GiB box alive:
// - One user of the lab at a time: verify and run share one lock.
// - Every VM runs in its own worker thread. Inline kernels leaked about 110 MB
//   per boot (never freed), so a re-check of a course ran out of memory.
// - Boot once, personalize, snapshot. Each fresh VM is restored from that
//   snapshot: about 0.3 s instead of a full boot.
import { existsSync } from 'node:fs';
import { createServer } from 'node:http';
import { oracleEnv, oracleScript, personalizeScript } from './personalize.mjs';

const env = process.env;

/**
 * Version of the verifier rules. Bump it when the checks get stricter: the
 * autopilot then re-checks every published day (job recheck_days) and sends
 * the ones that fail to the AI for a rewrite. Keep it equal to
 * lab.VerifyVersion in internal/lab/lab.go.
 * 1: task paths must exist; all setups run together in page order.
 */
export const VERIFY_VERSION = 1;

// ---------------------------------------------------------------- lab VMs

export function imagePath() {
	const candidates = [env.VM_IMAGE_PATH, `${env.VM_DIR || 'vm'}/rocky9.erofs`, 'out/rocky9.erofs'];
	const found = candidates.find((p) => p && existsSync(p));
	if (!found) throw new Error('lab image not found (set VM_IMAGE_PATH or run scripts/fetch-vm.mjs)');
	return found;
}

/** The Oracle subject's sqlplus disk (scripts/fetch-vm.mjs puts it in vm/). */
export function oracleDiskPath() {
	const candidates = [env.VM_ORACLE_PATH, `${env.VM_DIR || 'vm'}/oracle.erofs`, 'out/oracle.erofs'];
	const found = candidates.find((p) => p && existsSync(p));
	if (!found) throw new Error('oracle disk not found (run scripts/fetch-vm.mjs)');
	return found;
}

// vm.labEnv: extra environment for every command (the Oracle account).
export const run = (vm, script, user, ms = 90_000) =>
	vm
		.exec('bash', ['-c', script], { user, env: vm.labEnv, signal: AbortSignal.timeout(ms) })
		.catch((e) => ({ exitCode: -1, stdout: '', stderr: String(e?.message ?? e) }));

const stopVm = async (vm) => {
	await vm.stop().catch(() => {});
	await Promise.race([vm.exited.catch(() => {}), new Promise((r) => setTimeout(r, 5000))]);
};

// Saved machines per kind: "linux", and "oracle" (sqlplus disk and the
// network to the database through the app's proxy at `net`).
const snapshots = new Map();

function spec(kind, net) {
	if (kind !== 'oracle') return {};
	return {
		disks: [{ kind: 'file', path: oracleDiskPath(), readOnly: true }],
		net: { kind: 'net', backend: { kind: 'wisp', servers: net } }
	};
}

/** A booted, personalized machine, saved. Kept between checks: the image only changes with a deploy. */
async function base(kind, net) {
	const key = `${kind} ${net ?? ''}`;
	if (snapshots.has(key)) return snapshots.get(key);
	const { createKernel } = await import('unkernel');
	const vm = await createKernel({ distro: imagePath(), memoryMiB: Number(env.VM_MEMORY_MIB ?? 640), worker: true, ...spec(kind, net) });
	try {
		// Same as a learner's lab: uid 1000 is named after the learner, not "user".
		// A check that hard-codes the name "user" fails here, as it would for them.
		const p = await run(vm, personalizeScript('tester', 'Test Learner'), 'root');
		if (p.exitCode !== 0) throw new Error(`personalize failed: ${p.stderr || p.stdout}`);
		if (kind === 'oracle') {
			const o = await run(vm, oracleScript(null), 'root');
			if (o.exitCode !== 0) throw new Error(`oracle setup failed: ${o.stderr || o.stdout}`);
		}
		const snap = await vm.snapshot({ stop: true });
		snapshots.set(key, snap);
		return snap;
	} finally {
		await stopVm(vm);
	}
}

async function restore(kind = 'linux', net) {
	const { createKernel } = await import('unkernel');
	for (let attempt = 0; ; attempt++) {
		try {
			return await createKernel({ distro: imagePath(), restore: await base(kind, net), worker: true, ...spec(kind, net) });
		} catch (e) {
			// A bad or stale snapshot: drop it and boot a new one, once.
			snapshots.delete(`${kind} ${net ?? ''}`);
			if (attempt) throw e;
		}
	}
}

let chain = Promise.resolve();
let busy = false;

/**
 * Use the lab. Waits for any other user first. `fresh()` gives a new clean
 * machine; every machine is stopped when `fn` ends.
 */
export function withLab(fn, log = () => {}, oracle = null) {
	const task = chain.then(async () => {
		busy = true;
		const open = new Set();
		const started = Date.now();
		let count = 0;
		const accounts = [...(oracle?.accounts ?? [])];
		const fresh = async () => {
			const vm = await restore(oracle ? 'oracle' : 'linux', oracle?.net);
			if (oracle) {
				// Each machine gets its own empty Oracle account.
				const acc = accounts.shift();
				if (!acc) throw new Error('no Oracle account left for this machine');
				const o = await run(vm, oracleScript(acc), 'root');
				if (o.exitCode !== 0) throw new Error(`oracle setup failed: ${o.stderr || o.stdout}`);
				vm.labEnv = oracleEnv(acc);
			}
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

// ---------------------------------------------------------------- verifier
// Exercise: setup(root) -> check(user) must FAIL -> solution(user) -> check must PASS.
// Example: setup(root) -> command(user); the real output is kept.
// Paths: every ~/... path in a task must exist after setup or after the solution.
// Together: as in the learner's lab, all setups run first (page order), then
// each solution; every check must still pass (no setup may undo another's files).

const exercisesOf = (wb) => [...(wb.sections ?? []).filter((s) => s.type === 'exercise'), ...(wb.challenge ? [wb.challenge] : [])];

/** Home paths named in a task's code spans (`~/day1/logs`, `/home/user/x.txt`). */
export function taskPaths(task) {
	const out = new Set();
	for (const [, code] of String(task ?? '').matchAll(/`([^`\n]+)`/g)) {
		const p = code.trim().replace(/[.,:;]+$/, '').replace(/\/+$/, '');
		if (/^(~|\/home\/user)\/[\w.\/-]+$/.test(p) && !p.includes('..')) out.add(p.replace(/^~/, '/home/user'));
	}
	return [...out];
}

/** The paths that do not exist in the VM right now. */
async function missing(vm, paths) {
	if (!paths.length) return [];
	const r = await run(vm, paths.map((p) => `[ -e '${p}' ] || echo '${p}'`).join('\n'), 'root');
	return r.stdout.split('\n').filter(Boolean);
}

/** ev: { log(line), progress(step, current, total, label) } */
export function verifyWorkbook(wb, ev, oracle = null) {
	return withLab((fresh) => verifyIn(fresh, wb, ev), ev.log, oracle);
}

async function verifyIn(fresh, wb, { log, progress }) {
	const failures = [];
	const all = exercisesOf(wb);
	for (const [n, ex] of all.entries()) {
		progress('exercise', n + 1, all.length, `Checking exercise ${n + 1} of ${all.length} in the lab`);
		const vm = await fresh();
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
			await stopVm(vm);
		}
	}
	// The learner's lab runs every setup once, in page order, before any work.
	if (all.length > 1 && !failures.length) {
		progress('together', 1, 1, 'Checking all exercises together in the lab');
		const vm = await fresh();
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
			await stopVm(vm);
		}
	}
	const sections = wb.sections ?? [];
	const examples = sections.filter((s) => s.type === 'example');
	// A try step's setup runs where the try sits, between the examples (the page runs it the same way).
	const tries = sections.flatMap((s, i) => (s.type === 'try' && s.setup ? [{ n: sections.slice(0, i).filter((x) => x.type === 'example').length, setup: s.setup }] : []));
	if (examples.length || tries.length) {
		progress('examples', 1, 1, `Running ${examples.length} example${examples.length === 1 ? '' : 's'} in the lab`);
		const vm = await fresh();
		const trySetup = async (n) => {
			for (const t of tries.filter((x) => x.n === n)) {
				const r = await run(vm, t.setup, 'root');
				if (r.exitCode !== 0) failures.push({ id: `try-${n}`, phase: 'example', problem: `a "try" setup failed (exit ${r.exitCode}): it must make what the try looks at`, ...r });
			}
		};
		try {
			for (const [i, ex] of examples.entries()) {
				await trySetup(i);
				if (ex.setup) await run(vm, ex.setup, 'root');
				const r = await run(vm, ex.command, 'user');
				// Oracle: the checker's throwaway user is not the learner's; show a neutral name.
				const who = vm.labEnv?.ORA_USER;
				const shown = who ? (r.stdout + r.stderr).replaceAll(who, 'YOUR_USER') : r.stdout + r.stderr;
				ex.output = shown.slice(0, 2500);
				if (ex.expect_error) {
					if (r.exitCode === 0) failures.push({ id: `example-${i + 1}`, phase: 'example', problem: `example is marked expect_error but succeeded: ${ex.command}`, ...r });
				} else if (r.exitCode !== 0 && /command not found|No such file or directory/.test(r.stderr)) {
					failures.push({ id: `example-${i + 1}`, phase: 'example', problem: `example command failed (exit ${r.exitCode}): ${ex.command}`, ...r });
				}
			}
			await trySetup(examples.length);
			log(`  ✓ ${examples.length} examples captured`);
		} finally {
			await stopVm(vm);
		}
	}
	for (const f of failures) log(`  ✗ ${f.id} [${f.phase}] ${f.problem}`);
	// The real outputs per section index (null for other sections).
	const outputs = sections.map((s) => (s.type === 'example' ? (s.output ?? '') : null));
	return { ok: failures.length === 0, failures: failures.map(clean), outputs };
}

/** A failure with only the fields the app stores. */
const clean = (f) => ({ id: f.id, phase: f.phase, problem: f.problem, stdout: String(f.stdout ?? ''), stderr: String(f.stderr ?? ''), ...(f.exitCode !== undefined ? { exitCode: f.exitCode } : {}) });

// ---------------------------------------------------------------- HTTP

async function body(req) {
	const chunks = [];
	for await (const c of req) chunks.push(c);
	const text = Buffer.concat(chunks).toString('utf8');
	return text ? JSON.parse(text) : {};
}

function send(res, status, obj) {
	res.writeHead(status, { 'content-type': 'application/json' });
	res.end(JSON.stringify(obj));
}

const server = createServer(async (req, res) => {
	try {
		const url = new URL(req.url ?? '/', 'http://lab');
		if (req.method === 'GET' && url.pathname === '/healthz') return send(res, 200, { ok: true, verifyVersion: VERIFY_VERSION, busy });
		if (req.method === 'GET' && url.pathname === '/busy') return send(res, 200, { busy });
		if (req.method === 'POST' && url.pathname === '/run') {
			const b = await body(req);
			if (typeof b.script !== 'string') return send(res, 400, { error: 'script is required' });
			const user = typeof b.user === 'string' && b.user ? b.user : 'user';
			const ms = Number(b.ms) > 0 ? Number(b.ms) : 90_000;
			const r = await withLab(async (fresh) => run(await fresh(), b.script, user, ms));
			return send(res, 200, { exitCode: r.exitCode ?? null, stdout: r.stdout ?? '', stderr: r.stderr ?? '' });
		}
		if (req.method === 'POST' && url.pathname === '/verify') {
			const b = await body(req);
			const wb = b.workbook;
			if (!wb || typeof wb !== 'object' || !Array.isArray(wb.sections)) return send(res, 400, { error: 'workbook is required' });
			res.writeHead(200, { 'content-type': 'application/x-ndjson' });
			const write = (o) => {
				if (!res.writableEnded) res.write(`${JSON.stringify(o)}\n`);
			};
			try {
				const oracle = b.oracle && Array.isArray(b.oracle.accounts) && typeof b.oracle.net === 'string' ? b.oracle : null;
				const result = await verifyWorkbook(
					wb,
					{
						log: (s) => write({ log: s }),
						progress: (step, current, total, label) => write({ progress: { step, current, total, label } })
					},
					oracle
				);
				write({ result });
			} catch (e) {
				write({ error: String(e?.message ?? e) });
			}
			return res.end();
		}
		send(res, 404, { error: 'not found' });
	} catch (e) {
		console.error('[lab]', e);
		if (!res.headersSent) send(res, 500, { error: String(e?.message ?? e) });
		else res.end();
	}
});

// The Go app keeps our stdin open. When it dies, stdin closes and we exit too.
if (env.LAB_STDIN_WATCH === '1') {
	process.stdin.on('end', () => process.exit(0));
	process.stdin.on('error', () => process.exit(0));
	process.stdin.resume();
}

const port = Number(env.LAB_PORT || 3199);
server.listen(port, '127.0.0.1', () => console.log(`[lab] listening on 127.0.0.1:${port}`));
