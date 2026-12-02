import { and, eq, inArray, sql as dsql } from 'drizzle-orm';
import { db, schema } from '$lib/server/db';
import { publishedCourses } from '$lib/server/progress';
import { orderPath } from '$lib/path';

export const load = async ({ locals }) => {
	const courses = orderPath((await publishedCourses()).map((c) => ({ ...c, level: c.brief.level })));
	const ids = courses.map((c) => c.id);
	const counts = ids.length
		? await db
				.select({
					courseId: schema.courseDays.courseId,
					total: dsql<number>`count(*)::int`,
					ready: dsql<number>`count(*) filter (where ${schema.courseDays.status} = 'published')::int`
				})
				.from(schema.courseDays)
				.where(inArray(schema.courseDays.courseId, ids))
				.groupBy(schema.courseDays.courseId)
		: [];
	const done = locals.user && ids.length
		? await db
				.select({ courseId: schema.courseDays.courseId, n: dsql<number>`count(*)::int` })
				.from(schema.progress)
				.innerJoin(schema.courseDays, eq(schema.courseDays.id, schema.progress.dayId))
				.where(and(eq(schema.progress.userId, locals.user.id), eq(schema.progress.status, 'completed'), inArray(schema.courseDays.courseId, ids)))
				.groupBy(schema.courseDays.courseId)
		: [];
	return {
		courses: courses.map((c) => ({
			id: c.id,
			slug: c.slug,
			title: c.title,
			summary: c.summary,
			level: c.brief.level,
			prereqCourseIds: c.prereqCourseIds.filter((p) => ids.includes(p)),
			total: counts.find((x) => x.courseId === c.id)?.total ?? 0,
			ready: counts.find((x) => x.courseId === c.id)?.ready ?? 0,
			done: done.find((x) => x.courseId === c.id)?.n ?? null
		}))
	};
};
