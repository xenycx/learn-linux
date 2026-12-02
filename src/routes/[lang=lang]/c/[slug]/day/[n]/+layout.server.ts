import { error } from '@sveltejs/kit';
import { courseBySlug, daysOf, userProgress, workbookFor, attemptsFor, setDayStatus, passesOf } from '$lib/server/progress';
import type { Lang } from '$lib/i18n';

export const load = async ({ params, locals }) => {
	const course = await courseBySlug(params.slug);
	const isAdmin = locals.user?.role === 'admin';
	if (!course || (!course.published && !isAdmin)) error(404);
	const days = await daysOf(course.id);
	const idx = days.findIndex((d) => d.day === Number(params.n));
	const day = days[idx];
	if (!day) error(404);
	const lang = params.lang as Lang;
	const wb = workbookFor(day, lang);
	if (!wb || (day.status !== 'published' && !isAdmin)) error(404, 'This day is not ready yet');
	const prog = locals.user ? await userProgress(locals.user.id, days.map((d) => d.id)) : null;
	if (locals.user && !prog?.get(day.id)) await setDayStatus(locals.user.id, day.id, 'started');
	return {
		course: { id: course.id, slug: course.slug, title: course.title, release: course.settings.release },
		days: days.map((d) => ({ id: d.id, day: d.day, status: d.status, completedAt: prog?.get(d.id)?.completedAt?.getTime() ?? null })),
		index: idx,
		day: { id: day.id, day: day.day, lab: day.plan.lab },
		wb,
		translated: !!(day.workbook as Record<string, unknown> | null)?.[lang],
		attempts: locals.user ? await attemptsFor(locals.user.id, `${day.id}:`) : {},
		// Passed in the placement test: every ready day is open.
		passed: locals.user ? (await passesOf(locals.user.id)).has(course.id) : null,
		isAdmin
	};
};
