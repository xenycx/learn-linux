import { and, asc, eq, inArray, sql as dsql } from 'drizzle-orm';
import { db, schema } from './db';
import type { Lang } from '$lib/i18n';

export type DayRow = typeof schema.courseDays.$inferSelect;
export type CourseRow = typeof schema.courses.$inferSelect;

export async function publishedCourses() {
	return db.select().from(schema.courses).where(eq(schema.courses.published, true)).orderBy(asc(schema.courses.position), asc(schema.courses.id));
}

export async function courseBySlug(slug: string) {
	return db.query.courses.findFirst({ where: eq(schema.courses.slug, slug) });
}

export async function daysOf(courseId: number) {
	return db.select().from(schema.courseDays).where(eq(schema.courseDays.courseId, courseId)).orderBy(asc(schema.courseDays.day));
}

export async function userProgress(userId: string, dayIds: number[]) {
	if (!dayIds.length) return new Map<number, typeof schema.progress.$inferSelect>();
	const rows = await db.select().from(schema.progress).where(and(eq(schema.progress.userId, userId), inArray(schema.progress.dayId, dayIds)));
	return new Map(rows.map((r) => [r.dayId, r]));
}

export function workbookFor(day: DayRow, lang: Lang) {
	const wb = (day.workbook ?? {}) as Record<string, unknown>;
	return (wb[lang] ?? wb.en ?? wb.ka ?? null) as import('$lib/workbook').Workbook | null;
}

export async function recordAttempt(userId: string, key: string, passed: boolean, hintsUsed: number, concepts: string[]) {
	const prev = await db.query.exerciseAttempts.findFirst({
		where: and(eq(schema.exerciseAttempts.userId, userId), eq(schema.exerciseAttempts.key, key))
	});
	await db
		.insert(schema.exerciseAttempts)
		.values({ userId, key, passed, attempts: 1, hintsUsed, lastAt: new Date() })
		.onConflictDoUpdate({
			target: [schema.exerciseAttempts.userId, schema.exerciseAttempts.key],
			set: {
				passed: dsql`${schema.exerciseAttempts.passed} or ${passed}`,
				attempts: dsql`${schema.exerciseAttempts.attempts} + 1`,
				hintsUsed: dsql`greatest(${schema.exerciseAttempts.hintsUsed}, ${hintsUsed})`,
				lastAt: new Date()
			}
		});
	// Concept strength: first pass +1 (less with hints), each failed check -0.25; clamped 0..5.
	if (prev?.passed) return;
	const delta = passed ? Math.max(0.4, 1 - hintsUsed * 0.2) : -0.25;
	const known = concepts.length
		? (await db.select({ id: schema.concepts.id }).from(schema.concepts).where(inArray(schema.concepts.id, concepts))).map((c) => c.id)
		: [];
	for (const conceptId of known) {
		await db
			.insert(schema.userConcepts)
			.values({ userId, conceptId, strength: Math.max(0, delta) })
			.onConflictDoUpdate({
				target: [schema.userConcepts.userId, schema.userConcepts.conceptId],
				set: { strength: dsql`least(5, greatest(0, ${schema.userConcepts.strength} + ${delta}))`, updatedAt: new Date() }
			});
	}
}

export async function setDayStatus(userId: string, dayId: number, status: 'started' | 'completed') {
	await db
		.insert(schema.progress)
		.values({ userId, dayId, status, completedAt: status === 'completed' ? new Date() : null })
		.onConflictDoUpdate({
			target: [schema.progress.userId, schema.progress.dayId],
			set:
				status === 'completed'
					? { status, completedAt: dsql`coalesce(${schema.progress.completedAt}, now())`, updatedAt: new Date() }
					: { updatedAt: new Date() }
		});
}

export type GuestData = {
	days?: Record<string, { status: 'started' | 'completed'; at?: number }>;
	attempts?: Record<string, { passed: boolean; attempts: number; hints: number; concepts?: string[] }>;
};

/** Merges progress a guest kept in localStorage into their account. */
export async function mergeGuest(userId: string, data: GuestData) {
	const dayIds = Object.keys(data.days ?? {}).map(Number).filter(Number.isFinite);
	const valid = dayIds.length ? new Set((await db.select({ id: schema.courseDays.id }).from(schema.courseDays).where(inArray(schema.courseDays.id, dayIds))).map((r) => r.id)) : new Set<number>();
	for (const [id, v] of Object.entries(data.days ?? {})) if (valid.has(Number(id))) await setDayStatus(userId, Number(id), v.status);
	for (const [key, a] of Object.entries(data.attempts ?? {}).slice(0, 2000)) {
		if (!/^[\w:-]{1,120}$/.test(key)) continue;
		await recordAttempt(userId, key, !!a.passed, Number(a.hints) || 0, (a.concepts ?? []).slice(0, 20));
	}
}

export async function attemptsFor(userId: string, prefix: string) {
	const rows = await db
		.select()
		.from(schema.exerciseAttempts)
		.where(and(eq(schema.exerciseAttempts.userId, userId), dsql`${schema.exerciseAttempts.key} like ${prefix + '%'}`));
	return Object.fromEntries(rows.map((r) => [r.key, { passed: r.passed, attempts: r.attempts, hints: r.hintsUsed }]));
}
