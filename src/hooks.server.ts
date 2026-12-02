import type { Handle, ServerInit } from '@sveltejs/kit';
import { building } from '$app/environment';
import { userFromCookie } from '$lib/server/auth';
import { startWorker } from '$lib/server/jobs';
import { startAutopilot } from '$lib/server/autopilot';

export const init: ServerInit = async () => {
	if (!building) {
		await startWorker();
		startAutopilot();
	}
};

export const handle: Handle = async ({ event, resolve }) => {
	event.locals.user = await userFromCookie(event.cookies);
	const res = await resolve(event, {
		transformPageChunk: ({ html }) => html.replace('%lang%', event.params.lang === 'en' ? 'en' : 'ka')
	});
	const p = event.url.pathname;
	// Cross-origin isolation lets the lab VM use shared memory; credentialless
	// keeps third-party images (avatars) loading.
	if (!p.startsWith('/auth') && !p.startsWith('/api')) {
		res.headers.set('Cross-Origin-Opener-Policy', 'same-origin');
		res.headers.set('Cross-Origin-Embedder-Policy', 'credentialless');
	}
	if (p.startsWith('/vm/')) {
		res.headers.set('Cross-Origin-Resource-Policy', 'same-origin');
		if (p.endsWith('.wasm')) res.headers.set('Content-Type', 'application/wasm');
	}
	return res;
};
