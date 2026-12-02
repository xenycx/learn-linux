import { error, json } from '@sveltejs/kit';
import { z } from 'zod';
import { setDayStatus } from '$lib/server/progress';
const Body = z.object({ dayId: z.number().int().positive(), status: z.enum(['started', 'completed']) });
export const POST = async ({ request, locals }) => {
	if (!locals.user) error(401);
	const b = Body.parse(await request.json());
	await setDayStatus(locals.user.id, b.dayId, b.status);
	return json({ ok: true });
};
