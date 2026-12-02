import { error } from '@sveltejs/kit';
import { courseBySlug, daysOf, userProgress } from '$lib/server/progress';
export const load = async ({ params, locals }) => {
	if (!locals.user) error(401, 'Sign in to get a certificate');
	const course = await courseBySlug(params.slug);
	if (!course?.published) error(404);
	const days = await daysOf(course.id);
	const prog = await userProgress(locals.user.id, days.map((d) => d.id));
	const done = days.filter((d) => prog.get(d.id)?.status === 'completed');
	if (!days.length || done.length < days.length) error(403, 'Finish every day of the course first');
	const last = Math.max(...done.map((d) => prog.get(d.id)!.completedAt?.getTime() ?? Date.now()));
	return { title: course.title, name: locals.user.name || locals.user.email, date: new Date(last).toISOString().slice(0, 10), days: days.length };
};
