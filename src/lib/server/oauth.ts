import { error, redirect, type RequestEvent } from '@sveltejs/kit';
import { generateState, generateCodeVerifier } from 'arctic';
import { providers, upsertOAuthUser, createSession } from './auth';

const safeNext = (n: string | null) => (n && n.startsWith('/') && !n.startsWith('//') ? n : '/');
const cookieOpts = { path: '/', httpOnly: true, sameSite: 'lax' as const, maxAge: 600, secure: process.env.ORIGIN?.startsWith('https') ?? false };

export function start(event: RequestEvent, name: 'github' | 'google'): never {
	const p = providers[name]();
	if (!p) error(404, `${name} sign-in is not configured`);
	const state = generateState();
	event.cookies.set('oauth_state', state, cookieOpts);
	event.cookies.set('oauth_next', safeNext(event.url.searchParams.get('next')), cookieOpts);
	let url: URL;
	if (name === 'google') {
		const verifier = generateCodeVerifier();
		event.cookies.set('oauth_verifier', verifier, cookieOpts);
		url = (p as import('arctic').Google).createAuthorizationURL(state, verifier, ['openid', 'email', 'profile']);
	} else {
		url = (p as import('arctic').GitHub).createAuthorizationURL(state, ['read:user', 'user:email']);
	}
	redirect(302, url.toString());
}

export async function callback(event: RequestEvent, name: 'github' | 'google'): Promise<never> {
	const p = providers[name]();
	const code = event.url.searchParams.get('code');
	const state = event.url.searchParams.get('state');
	if (!p || !code || !state || state !== event.cookies.get('oauth_state')) error(400, 'Invalid sign-in state');
	let profile: { id: string; email: string; name: string; avatar?: string | null; login?: string | null };
	if (name === 'github') {
		const tokens = await (p as import('arctic').GitHub).validateAuthorizationCode(code);
		const h = { authorization: `Bearer ${tokens.accessToken()}`, 'user-agent': 'learn-linux' };
		const u = await fetch('https://api.github.com/user', { headers: h }).then((r) => r.json());
		const emails: { email: string; primary: boolean; verified: boolean }[] = await fetch('https://api.github.com/user/emails', { headers: h }).then((r) => r.json());
		const email = emails.find((e) => e.primary && e.verified)?.email ?? emails.find((e) => e.verified)?.email;
		if (!email) error(400, 'Your GitHub account has no verified email');
		profile = { id: String(u.id), email, name: u.name ?? u.login, avatar: u.avatar_url, login: u.login };
	} else {
		const verifier = event.cookies.get('oauth_verifier') ?? '';
		const tokens = await (p as import('arctic').Google).validateAuthorizationCode(code, verifier);
		const u = await fetch('https://openidconnect.googleapis.com/v1/userinfo', { headers: { authorization: `Bearer ${tokens.accessToken()}` } }).then((r) => r.json());
		if (!u.email || !u.email_verified) error(400, 'Your Google account has no verified email');
		profile = { id: u.sub, email: u.email, name: u.name ?? u.email, avatar: u.picture };
	}
	const userId = await upsertOAuthUser(name, profile.id, profile);
	await createSession(event.cookies, userId);
	const next = safeNext(event.cookies.get('oauth_next') ?? null);
	for (const c of ['oauth_state', 'oauth_next', 'oauth_verifier']) event.cookies.delete(c, { path: '/' });
	redirect(302, next);
}
export { safeNext };
