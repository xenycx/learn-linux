// Serves the lab VM files (/vm/unkernel.wasm, /vm/rocky9.erofs) from the
// vm/ folder, outside the build. The 144 MB image used to sit in static/,
// so every build copied and compressed it. Supports HTTP Range (unkernel
// reads the image lazily) and a precompressed brotli kernel.
import { createReadStream, existsSync, statSync } from 'node:fs';
import { Readable } from 'node:stream';
import { join } from 'node:path';
import { env } from '$env/dynamic/private';

const TYPES: Record<string, string> = { 'unkernel.wasm': 'application/wasm', 'rocky9.erofs': 'application/octet-stream' };
export const vmDir = () => env.VM_DIR || 'vm';

export function serveVm(request: Request, name: string): Response {
	const type = TYPES[name];
	if (!type) return new Response('not found', { status: 404 });
	const file = join(vmDir(), name);
	if (!existsSync(file)) return new Response('lab file missing', { status: 404 });
	const st = statSync(file);
	const etag = `"${st.size.toString(16)}-${Math.floor(st.mtimeMs).toString(16)}"`;
	const base: Record<string, string> = {
		'content-type': type,
		'accept-ranges': 'bytes',
		etag,
		'cache-control': 'public, max-age=86400',
		'cross-origin-resource-policy': 'same-origin'
	};
	if (request.headers.get('if-none-match') === etag) return new Response(null, { status: 304, headers: base });

	const range = request.headers.get('range');
	if (range) {
		const m = /^bytes=(\d*)-(\d*)$/.exec(range.trim());
		if (!m) return new Response(null, { status: 416, headers: { ...base, 'content-range': `bytes */${st.size}` } });
		let start = m[1] ? Number(m[1]) : st.size - Number(m[2]);
		let end = m[1] ? (m[2] ? Number(m[2]) : st.size - 1) : st.size - 1;
		end = Math.min(end, st.size - 1);
		start = Math.max(0, start);
		if (start > end) return new Response(null, { status: 416, headers: { ...base, 'content-range': `bytes */${st.size}` } });
		const body = Readable.toWeb(createReadStream(file, { start, end })) as ReadableStream;
		return new Response(body, {
			status: 206,
			headers: { ...base, 'content-range': `bytes ${start}-${end}/${st.size}`, 'content-length': String(end - start + 1) }
		});
	}

	// Whole file: the kernel goes out brotli-compressed when the browser accepts it.
	const br = file + '.br';
	if (name.endsWith('.wasm') && existsSync(br) && /\bbr\b/.test(request.headers.get('accept-encoding') ?? '')) {
		const s2 = statSync(br);
		return new Response(Readable.toWeb(createReadStream(br)) as ReadableStream, {
			headers: { ...base, 'content-encoding': 'br', vary: 'accept-encoding', 'content-length': String(s2.size) }
		});
	}
	return new Response(Readable.toWeb(createReadStream(file)) as ReadableStream, { headers: { ...base, 'content-length': String(st.size) } });
}
