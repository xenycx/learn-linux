// Puts the lab VM files into vm/ (served at /vm/ by src/lib/server/vmfiles.ts,
// outside the build): unkernel.wasm from the npm package (plus a brotli copy)
// and the Rocky 9 image, from out/ when built locally, else downloaded from
// vm.lock.json's url and checked against its sha256. Skips work already done.
import { createHash } from 'node:crypto';
import { copyFileSync, existsSync, mkdirSync, readFileSync, statSync, createWriteStream, renameSync, rmSync, writeFileSync, createReadStream } from 'node:fs';
import { createRequire } from 'node:module';
import { pipeline } from 'node:stream/promises';
import { Readable } from 'node:stream';
import { brotliCompressSync, constants } from 'node:zlib';

const dir = process.env.VM_DIR || 'vm';
const lock = JSON.parse(readFileSync('vm.lock.json', 'utf8'));
mkdirSync(dir, { recursive: true });
// Older builds kept the files in static/vm, which made every build copy 150 MB.
if (existsSync('static/vm')) rmSync('static/vm', { recursive: true, force: true });

const sha = async (f) => {
	const h = createHash('sha256');
	await pipeline(createReadStream(f), h);
	return h.digest('hex');
};

// Kernel: copy and compress only when the package version changed.
const require = createRequire(import.meta.url);
const wasm = require.resolve('unkernel/unkernel.wasm');
const wasmOut = `${dir}/unkernel.wasm`;
const stamp = `${dir}/unkernel.version`;
const version = JSON.parse(readFileSync(require.resolve('unkernel/package.json'), 'utf8')).version;
if (!existsSync(wasmOut) || !existsSync(wasmOut + '.br') || (existsSync(stamp) ? readFileSync(stamp, 'utf8') : '') !== version) {
	copyFileSync(wasm, wasmOut);
	writeFileSync(wasmOut + '.br', brotliCompressSync(readFileSync(wasm), { params: { [constants.BROTLI_PARAM_QUALITY]: 9 } }));
	writeFileSync(stamp, version);
	console.log(`vm: kernel ${version} ready`);
} else console.log('vm: kernel unchanged');

// Image: verify by sha once, then remember it.
const dest = `${dir}/${lock.image}`;
const ok = `${dest}.sha256`;
if (existsSync(dest) && existsSync(ok) && readFileSync(ok, 'utf8') === lock.sha256) {
	console.log(`vm: ${dest} ok`);
} else if (existsSync(`out/${lock.image}`) && (!lock.sha256 || (await sha(`out/${lock.image}`)) === lock.sha256)) {
	copyFileSync(`out/${lock.image}`, dest);
	writeFileSync(ok, lock.sha256 || '');
	console.log(`vm: copied out/${lock.image}`);
} else if (lock.url) {
	console.log(`vm: downloading ${lock.url}`);
	const token = process.env.VM_IMAGE_TOKEN;
	const headers = token ? { authorization: `Bearer ${token}`, accept: 'application/octet-stream' } : {};
	const res = await fetch(lock.url, { headers, redirect: 'follow' });
	if (!res.ok) throw new Error(`vm download: HTTP ${res.status}`);
	await pipeline(Readable.fromWeb(res.body), createWriteStream(dest + '.part'));
	if (lock.sha256 && (await sha(dest + '.part')) !== lock.sha256) throw new Error('vm download: sha256 mismatch');
	renameSync(dest + '.part', dest);
	writeFileSync(ok, lock.sha256 || '');
	console.log(`vm: ${dest} ${(statSync(dest).size / 1e6).toFixed(0)} MB`);
} else {
	console.warn('vm: no image (build it with rootfs/rocky9/build.sh or set vm.lock.json url)');
}

// Extra disks (the Oracle subject's sqlplus): from out/ when built locally
// (rootfs/oracle/build.sh), else from their url when the lock has one. An
// extra disk is optional: without it only its subject's lab is missing.
for (const x of lock.extras ?? []) {
	const file = `${dir}/${x.image}`;
	const mark = `${file}.sha256`;
	if (existsSync(file) && existsSync(mark) && readFileSync(mark, 'utf8') === x.sha256) {
		console.log(`vm: ${file} ok`);
	} else if (existsSync(`out/${x.image}`) && (await sha(`out/${x.image}`)) === x.sha256) {
		copyFileSync(`out/${x.image}`, file);
		writeFileSync(mark, x.sha256);
		console.log(`vm: copied out/${x.image}`);
	} else if (existsSync(file) && (await sha(file)) === x.sha256) {
		// Uploaded straight into vm/ (no public url).
		writeFileSync(mark, x.sha256);
		console.log(`vm: ${file} ok`);
	} else if (x.url) {
		console.log(`vm: downloading ${x.url}`);
		const res = await fetch(x.url, { redirect: 'follow' });
		if (!res.ok) throw new Error(`vm download ${x.image}: HTTP ${res.status}`);
		await pipeline(Readable.fromWeb(res.body), createWriteStream(file + '.part'));
		if ((await sha(file + '.part')) !== x.sha256) throw new Error(`vm download ${x.image}: sha256 mismatch`);
		renameSync(file + '.part', file);
		writeFileSync(mark, x.sha256);
		console.log(`vm: ${file} ${(statSync(file).size / 1e6).toFixed(0)} MB`);
	} else {
		console.warn(`vm: no ${x.image} (build it with ${x.build ?? 'its build script'}); its subject's lab will not work`);
	}
}
