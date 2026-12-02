import { desc, eq, inArray, sql as dsql } from 'drizzle-orm';
import { db, schema } from './db';

export async function recentJobs(filter?: { courseId?: number; dayIds?: number[] }, limit = 15) {
	let where;
	if (filter?.courseId !== undefined) {
		const ids = filter.dayIds ?? [];
		where = dsql`(${schema.jobs.payload}->>'courseId')::int = ${filter.courseId}${ids.length ? dsql` or (${schema.jobs.payload}->>'dayId')::int in ${ids}` : dsql``}`;
	}
	const rows = await db.select().from(schema.jobs).where(where).orderBy(desc(schema.jobs.id)).limit(limit);
	const cost = rows.length
		? await db
				.select({ jobId: schema.aiCalls.jobId, cost: dsql<number>`sum(${schema.aiCalls.costUsd})::float`, out: dsql<number>`sum(${schema.aiCalls.tokensOut})::int` })
				.from(schema.aiCalls)
				.where(inArray(schema.aiCalls.jobId, rows.map((r) => r.id)))
				.groupBy(schema.aiCalls.jobId)
		: [];
	return rows.map((j) => ({ ...j, cost: cost.find((c) => c.jobId === j.id)?.cost ?? 0, tokensOut: cost.find((c) => c.jobId === j.id)?.out ?? 0 }));
}

export async function totalCost() {
	const [r] = await db
		.select({ total: dsql<number>`coalesce(sum(${schema.aiCalls.costUsd}),0)::float`, calls: dsql<number>`count(*)::int`, month: dsql<number>`coalesce(sum(${schema.aiCalls.costUsd}) filter (where ${schema.aiCalls.createdAt} > now() - interval '30 days'),0)::float` })
		.from(schema.aiCalls);
	return r;
}

export function slugify(s: string) {
	return (
		s
			.toLowerCase()
			.normalize('NFKD')
			.replace(/[^\w\s-]/g, '')
			.trim()
			.replace(/[\s_-]+/g, '-')
			.slice(0, 48) || `course-${Date.now().toString(36)}`
	);
}

export async function uniqueSlug(base: string) {
	let slug = slugify(base);
	for (let i = 2; await db.query.courses.findFirst({ where: eq(schema.courses.slug, slug) }); i++) slug = `${slugify(base)}-${i}`;
	return slug;
}
