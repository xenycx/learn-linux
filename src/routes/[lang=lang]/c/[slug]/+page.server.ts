import { error } from '@sveltejs/kit';
import { courseBySlug, daysOf, userProgress, workbookFor } from '$lib/server/progress';
import type { Lang } from '$lib/i18n';
import { exercisesOf } from '$lib/workbook';

export const load = async ({ params, locals }) => {
	const course = await courseBySlug(params.slug);
	if (!course || (!course.published && locals.user?.role !== 'admin')) error(404);
	const lang = params.lang as Lang;
	const days = await daysOf(course.id);
	const prog = locals.user ? await userProgress(locals.user.id, days.map((d) => d.id)) : null;
	return {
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
