import { error, redirect, type RequestEvent } from '@sveltejs/kit';
export function requireAdmin(event: Pick<RequestEvent, 'locals' | 'url'>) {
	const u = event.locals.user;
	if (!u) redirect(303, `/ka/login?next=${encodeURIComponent(event.url.pathname)}`);
	if (u.role !== 'admin') error(403, 'Admins only');
	return u;
}
