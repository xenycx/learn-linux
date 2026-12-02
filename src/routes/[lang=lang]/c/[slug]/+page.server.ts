import { error } from '@sveltejs/kit';
import { courseBySlug, daysOf, userProgress, workbookFor } from '$lib/server/progress';
import type { Lang } from '$lib/i18n';
import { exercisesOf } from '$lib/workbook';
import { and, eq, inArray, sql as dsql } from 'drizzle-orm';
import { db, schema } from '$lib/server/db';
import { publishedCourses, passesOf } from '$lib/server/progress';
import { orderPath, unlockedBy } from '$lib/path';

/** Courses linked to this one on the path: what to take before, and after. */
async function related(courseId: number, prereqIds: number[], userId: string | null) {
	const all = (await publishedCourses()).map((c) => ({ ...c, level: c.brief.level }));
	const before = orderPath(all.filter((c) => prereqIds.includes(c.id)));
	const after = unlockedBy(all, courseId);
	const ids = [...before, ...after].map((c) => c.id);
	const totals = ids.length
		? await db
				.select({ courseId: schema.courseDays.courseId, n: dsql<number>`count(*)::int` })
				.from(schema.courseDays)
				.where(inArray(schema.courseDays.courseId, ids))
				.groupBy(schema.courseDays.courseId)
		: [];
	const done = userId && ids.length
		? await db
				.select({ courseId: schema.courseDays.courseId, n: dsql<number>`count(*)::int` })
				.from(schema.progress)
				.innerJoin(schema.courseDays, eq(schema.courseDays.id, schema.progress.dayId))
				.where(and(eq(schema.progress.userId, userId), eq(schema.progress.status, 'completed'), inArray(schema.courseDays.courseId, ids)))
				.groupBy(schema.courseDays.courseId)
		: [];
	const passes = userId ? await passesOf(userId) : new Map();
	const view = (c: (typeof all)[number]) => ({
		id: c.id,
		slug: c.slug,
		title: c.title,
		level: c.brief.level,
		total: totals.find((t) => t.courseId === c.id)?.n ?? 0,
		done: userId ? (done.find((d) => d.courseId === c.id)?.n ?? 0) : null,
		passed: userId ? passes.has(c.id) : null
	});
	return { before: before.map(view), after: after.map(view) };
}

export const load = async ({ params, locals }) => {
	const course = await courseBySlug(params.slug);
	if (!course || (!course.published && locals.user?.role !== 'admin')) error(404);
	const lang = params.lang as Lang;
	const days = await daysOf(course.id);
	const prog = locals.user ? await userProgress(locals.user.id, days.map((d) => d.id)) : null;
	const passed = locals.user ? (await passesOf(locals.user.id)).has(course.id) : null;
	return {
		passed,
		path: await related(course.id, course.prereqCourseIds, locals.user?.id ?? null),
		course: { id: course.id, slug: course.slug, title: course.title, summary: course.summary, level: course.brief.level, release: course.settings.release, published: course.published },
		days: days.map((d) => {
			const wb = d.status === 'published' ? workbookFor(d, lang) : null;
			return {
				id: d.id,
				day: d.day,
				status: d.status,
				lab: d.plan.lab,
				title: wb?.title ?? d.plan.title,
				summary: wb?.summary ?? null,
				minutes: wb?.estimated_minutes ?? d.plan.estimated_minutes,
				exercises: wb ? exercisesOf(wb).length : 0,
				quizzes: wb ? wb.sections.filter((s) => s.type === 'quiz').length : 0,
				concepts: d.plan.concepts_introduced.map((c) => c.name),
				completedAt: prog?.get(d.id)?.completedAt?.getTime() ?? null,
				started: !!prog?.get(d.id)
			};
		})
	};
};
