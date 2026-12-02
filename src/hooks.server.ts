import type { Handle, ServerInit } from '@sveltejs/kit';
import { building } from '$app/environment';
import { userFromCookie } from '$lib/server/auth';
import { startWorker } from '$lib/server/jobs';
import { startAutopilot } from '$lib/server/autopilot';
import { serveVm } from '$lib/server/vmfiles';

export const init: ServerInit = async () => {
	if (!building) {
		await startWorker();
		startAutopilot();
	}
};

export const handle: Handle = async ({ event, resolve }) => {
	// Lab VM files: served from vm/, outside the build (see vmfiles.ts).
	if (event.url.pathname.startsWith('/vm/')) return serveVm(event.request, event.url.pathname.slice(4));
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
	return res;
};
