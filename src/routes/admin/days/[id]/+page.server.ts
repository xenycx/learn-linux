import { error } from '@sveltejs/kit';
import { eq } from 'drizzle-orm';
import { db, schema } from '$lib/server/db';
export const load = async ({ params }) => {
	const d = await db.query.courseDays.findFirst({ where: eq(schema.courseDays.id, Number(params.id)) });
	if (!d) error(404);
	return { day: d };
};
