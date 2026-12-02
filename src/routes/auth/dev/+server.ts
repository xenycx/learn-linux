import { error, redirect } from '@sveltejs/kit';
import { env } from '$env/dynamic/private';
import { upsertOAuthUser, createSession } from '$lib/server/auth';
import { safeNext } from '$lib/server/oauth';

// Local development only (DEV_LOGIN=1): signs in as the first ADMIN_EMAILS address.
export const POST = async ({ cookies, url }) => {
	if (env.DEV_LOGIN !== '1') error(404);
	const email = (env.ADMIN_EMAILS ?? 'admin@local').split(',')[0].trim();
	const id = await upsertOAuthUser('dev', email, { email, name: 'Dev Admin', login: 'devadmin' });
	await createSession(cookies, id);
	redirect(303, safeNext(url.searchParams.get('next')));
};
