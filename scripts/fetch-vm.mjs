// Puts the lab VM assets into static/vm/ (served at /vm/): unkernel.wasm
// from the npm package and the Rocky 9 image, from out/ when it was built
// locally, else downloaded from vm.lock.json's url (a GitHub release asset)
// and checked against its sha256.
import { createHash } from 'node:crypto';
import { copyFileSync, existsSync, mkdirSync, readFileSync, statSync, createWriteStream, renameSync } from 'node:fs';
import { createRequire } from 'node:module';
import { pipeline } from 'node:stream/promises';
import { Readable } from 'node:stream';

const lock = JSON.parse(readFileSync('vm.lock.json', 'utf8'));
mkdirSync('static/vm', { recursive: true });
const require = createRequire(import.meta.url);
const wasm = require.resolve('unkernel/unkernel.wasm');
copyFileSync(wasm, 'static/vm/unkernel.wasm');

const dest = `static/vm/${lock.image}`;
const sha = (f) => createHash('sha256').update(readFileSync(f)).digest('hex');
if (existsSync(dest) && (!lock.sha256 || sha(dest) === lock.sha256)) {
	console.log(`vm: ${dest} ok`);
} else if (existsSync(`out/${lock.image}`)) {
	copyFileSync(`out/${lock.image}`, dest);
	console.log(`vm: copied out/${lock.image}`);
} else if (lock.url) {
	console.log(`vm: downloading ${lock.url}`);
	// A private repository's asset: the API asset URL plus a read token.
	const token = process.env.VM_IMAGE_TOKEN;
	const headers = token ? { authorization: `Bearer ${token}`, accept: 'application/octet-stream' } : {};
	const res = await fetch(lock.url, { headers, redirect: 'follow' });
	if (!res.ok) throw new Error(`vm download: HTTP ${res.status}`);
	await pipeline(Readable.fromWeb(res.body), createWriteStream(dest + '.part'));
	if (lock.sha256 && sha(dest + '.part') !== lock.sha256) throw new Error('vm download: sha256 mismatch');
	renameSync(dest + '.part', dest);
	console.log(`vm: ${dest} ${(statSync(dest).size / 1e6).toFixed(0)} MB`);
} else {
	console.warn('vm: no image (build it with rootfs/rocky9/build.sh or set vm.lock.json url)');
}
