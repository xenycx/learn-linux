import { and, desc, eq, gte, inArray, lt, sql as dsql } from 'drizzle-orm';
import { db, schema } from './db';

/** Concepts the learner struggles with: low strength after practice, or exercises failed several times. */
export async function weakConcepts(userId: string, limit = 6) {
	const low = await db
		.select({ id: schema.concepts.id, name: schema.concepts.name, strength: schema.userConcepts.strength })
		.from(schema.userConcepts)
		.innerJoin(schema.concepts, eq(schema.concepts.id, schema.userConcepts.conceptId))
		.where(and(eq(schema.userConcepts.userId, userId), lt(schema.userConcepts.strength, 0.8)))
		.orderBy(schema.userConcepts.strength)
		.limit(limit);
	return low;
}

export async function knownConcepts(userId: string) {
	return db
		.select({ id: schema.concepts.id, name: schema.concepts.name, strength: schema.userConcepts.strength })
		.from(schema.userConcepts)
		.innerJoin(schema.concepts, eq(schema.concepts.id, schema.userConcepts.conceptId))
		.where(and(eq(schema.userConcepts.userId, userId), gte(schema.userConcepts.strength, 0.8)))
		.orderBy(desc(schema.userConcepts.strength));
}

export async function reviewsOf(userId: string) {
	return db.select({ id: schema.reviewWorkbooks.id, status: schema.reviewWorkbooks.status, concepts: schema.reviewWorkbooks.concepts, createdAt: schema.reviewWorkbooks.createdAt })
		.from(schema.reviewWorkbooks).where(eq(schema.reviewWorkbooks.userId, userId)).orderBy(desc(schema.reviewWorkbooks.id)).limit(20);
}

export async function canRequestReview(userId: string) {
	const [r] = await db
		.select({ pending: dsql<number>`count(*) filter (where status in ('queued','generating'))::int`, today: dsql<number>`count(*) filter (where created_at > now() - interval '1 day')::int` })
		.from(schema.reviewWorkbooks)
		.where(eq(schema.reviewWorkbooks.userId, userId));
	return (r?.pending ?? 0) === 0 && (r?.today ?? 0) < 3;
}

export async function courseProgress(userId: string) {
	return db
		.select({ courseId: schema.courses.id, slug: schema.courses.slug, title: schema.courses.title, total: dsql<number>`count(distinct ${schema.courseDays.id})::int`, done: dsql<number>`count(distinct ${schema.progress.dayId}) filter (where ${schema.progress.status} = 'completed')::int` })
		.from(schema.courses)
		.innerJoin(schema.courseDays, eq(schema.courseDays.courseId, schema.courses.id))
		.leftJoin(schema.progress, and(eq(schema.progress.dayId, schema.courseDays.id), eq(schema.progress.userId, userId)))
		.where(eq(schema.courses.published, true))
		.groupBy(schema.courses.id);
}
export { inArray };
