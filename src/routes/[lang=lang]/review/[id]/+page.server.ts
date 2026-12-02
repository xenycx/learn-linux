import { error } from '@sveltejs/kit';
import { and, eq } from 'drizzle-orm';
import { db, schema } from '$lib/server/db';
import { attemptsFor } from '$lib/server/progress';
import type { Workbook } from '$lib/workbook';
export const load = async ({ params, locals }) => {
	if (!locals.user) error(401);
	const rv = await db.query.reviewWorkbooks.findFirst({ where: and(eq(schema.reviewWorkbooks.id, Number(params.id)), eq(schema.reviewWorkbooks.userId, locals.user.id)) });
	if (!rv?.workbook) error(404);
	return { id: rv.id, wb: rv.workbook as Workbook, attempts: await attemptsFor(locals.user.id, `review-${rv.id}:`) };
};
