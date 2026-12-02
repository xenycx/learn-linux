import { pathCourses, placementAvailable } from '$lib/server/progress';

export const load = async ({ locals }) => {
	const courses = await pathCourses(locals.user?.id ?? null);
	return {
		placement: await placementAvailable(),
		courses: courses.map((c) => ({
			id: c.id,
			slug: c.slug,
			title: c.title,
			summary: c.summary,
			level: c.brief.level,
			prereqCourseIds: c.prereqCourseIds,
			total: c.total,
			ready: c.ready,
			done: c.done,
			passed: c.passed
		}))
	};
};
