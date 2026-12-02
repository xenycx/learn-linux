import { error, json } from '@sveltejs/kit';
import { z } from 'zod';
import { savePlacement, usableBanks } from '$lib/server/progress';

const Score = z.object({ quiz: z.number().int().min(0).max(20), of: z.number().int().min(0).max(20), task: z.boolean().nullable() });
const Body = z.object({ passed: z.array(z.object({ courseId: z.number().int().positive(), score: Score })).max(500) });

/** Saves a placement test result. Only courses that have a placement test can be passed. */
export const POST = async ({ request, locals }) => {
	if (!locals.user) error(401);
	const b = Body.safeParse(await request.json().catch(() => null));
	if (!b.success) error(400);
	const banks = await usableBanks();
	const passed = b.data.passed.filter((p) => banks.has(p.courseId));
	await savePlacement(locals.user.id, passed);
	return json({ ok: true, saved: passed.length });
};
