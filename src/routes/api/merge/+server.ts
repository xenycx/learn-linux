import { error, json } from '@sveltejs/kit';
import { mergeGuest, type GuestData } from '$lib/server/progress';
export const POST = async ({ request, locals }) => {
	if (!locals.user) error(401);
	const body = (await request.json()) as GuestData;
	await mergeGuest(locals.user.id, body);
	return json({ ok: true });
};
