// Sessions (random token in a cookie, its sha256 in the DB) and OAuth
// sign-in with GitHub and Google via Arctic. Emails in ADMIN_EMAILS get the
// admin role. DEV_LOGIN=1 enables a password-less local login for development.
import { createHash, randomBytes, randomUUID } from 'node:crypto';
import type { Cookies } from '@sveltejs/kit';
import { eq } from 'drizzle-orm';
import { GitHub, Google } from 'arctic';
import { env } from '$env/dynamic/private';
import { db, schema } from './db';
import { linuxUsername } from '$lib/vm/personalize';

export const SESSION_COOKIE = 'll_session';
const DAY = 24 * 3600 * 1000;
const hash = (t: string) => createHash('sha256').update(t).digest('hex');

export type SessionUser = typeof schema.users.$inferSelect;

export async function createSession(cookies: Cookies, userId: string) {
	const token = randomBytes(32).toString('base64url');
	const expiresAt = new Date(Date.now() + 30 * DAY);
	await db.insert(schema.sessions).values({ id: hash(token), userId, expiresAt });
	cookies.set(SESSION_COOKIE, token, { path: '/', httpOnly: true, sameSite: 'lax', secure: (env.ORIGIN ?? '').startsWith('https'), expires: expiresAt });
}

export async function userFromCookie(cookies: Cookies): Promise<SessionUser | null> {
	const token = cookies.get(SESSION_COOKIE);
	if (!token) return null;
	const row = await db
		.select({ user: schema.users, expiresAt: schema.sessions.expiresAt })
		.from(schema.sessions)
		.innerJoin(schema.users, eq(schema.users.id, schema.sessions.userId))
		.where(eq(schema.sessions.id, hash(token)))
		.then((r) => r[0]);
	if (!row || row.expiresAt.getTime() < Date.now()) return null;
	return row.user;
}

export async function destroySession(cookies: Cookies) {
	const token = cookies.get(SESSION_COOKIE);
	if (token) await db.delete(schema.sessions).where(eq(schema.sessions.id, hash(token)));
	cookies.delete(SESSION_COOKIE, { path: '/' });
}

const isAdminEmail = (email: string) =>
	(env.ADMIN_EMAILS ?? '')
		.split(',')
		.map((s) => s.trim().toLowerCase())
		.filter(Boolean)
		.includes(email.toLowerCase());

/** Finds or creates the user for an OAuth identity (linking by verified email). */
export async function upsertOAuthUser(provider: string, providerUserId: string, profile: { email: string; name: string; avatar?: string | null; login?: string | null }) {
	const link = await db.query.oauthAccounts.findFirst({
		where: (a, { and, eq }) => and(eq(a.provider, provider), eq(a.providerUserId, providerUserId))
	});
	let userId = link?.userId;
	if (!userId) {
		const existing = await db.query.users.findFirst({ where: eq(schema.users.email, profile.email.toLowerCase()) });
		userId = existing?.id;
		if (!userId) {
			userId = randomUUID();
			await db.insert(schema.users).values({
				id: userId,
				email: profile.email.toLowerCase(),
				name: profile.name,
				avatar: profile.avatar ?? null,
				username: linuxUsername(profile.login, profile.email, profile.name),
				role: isAdminEmail(profile.email) ? 'admin' : 'learner'
			});
		}
		await db.insert(schema.oauthAccounts).values({ provider, providerUserId, userId }).onConflictDoNothing();
	}
	if (isAdminEmail(profile.email)) await db.update(schema.users).set({ role: 'admin' }).where(eq(schema.users.id, userId));
	// Keep the lab user name in step with the provider login.
	if (profile.login) await db.update(schema.users).set({ username: linuxUsername(profile.login, profile.email) }).where(eq(schema.users.id, userId));
	return userId;
}

const origin = () => (env.ORIGIN ?? 'http://localhost:5173').replace(/\/$/, '');
export const providers = {
	github: () => (env.GITHUB_CLIENT_ID ? new GitHub(env.GITHUB_CLIENT_ID, env.GITHUB_CLIENT_SECRET ?? '', `${origin()}/auth/github/callback`) : null),
	google: () =>
		env.GOOGLE_CLIENT_ID ? new Google(env.GOOGLE_CLIENT_ID, env.GOOGLE_CLIENT_SECRET ?? '', `${origin()}/auth/google/callback`) : null
};
export const enabledProviders = () => ({ github: !!env.GITHUB_CLIENT_ID, google: !!env.GOOGLE_CLIENT_ID, dev: env.DEV_LOGIN === '1' });
