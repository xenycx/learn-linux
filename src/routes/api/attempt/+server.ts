import { error, json } from '@sveltejs/kit';
import { z } from 'zod';
import { recordAttempt } from '$lib/server/progress';
const Body = z.object({ key: z.string().regex(/^[\w:-]{1,120}$/), passed: z.boolean(), hints: z.number().int().min(0).max(5), concepts: z.array(z.string().max(80)).max(20) });
export const POST = async ({ request, locals }) => {
	if (!locals.user) error(401);
	const b = Body.parse(await request.json());
	await recordAttempt(locals.user.id, b.key, b.passed, b.hints, b.concepts);
	return json({ ok: true });
};
