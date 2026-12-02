import { pathCourses, usableBanks } from '$lib/server/progress';
import type { Lang } from '$lib/i18n';
import type { PlacementBank } from '$lib/workbook';

const QUIZ_PER_BLOCK = 3;

function sample<T>(list: T[], n: number): T[] {
	const a = [...list];
	for (let i = a.length - 1; i > 0; i--) {
		const j = Math.floor(Math.random() * (i + 1));
		[a[i], a[j]] = [a[j], a[i]];
	}
	return a.slice(0, n);
}

// The placement test walks the published courses in path order. Each course
// with a bank gets a block: 3 random quiz items and 1 random hands-on task.
export const load = async ({ params, locals, depends }) => {
	depends('app:placement');
	const lang = params.lang as Lang;
	const courses = await pathCourses(locals.user?.id ?? null);
	const banks = await usableBanks();
	const blocks = courses.flatMap((c) => {
		const items = banks.get(c.id);
		const bank = (items?.[lang] ?? items?.[c.primaryLang] ?? (items && Object.values(items)[0])) as PlacementBank | undefined;
		if (!bank?.quizzes.length) return [];
		const task = sample(bank.tasks, 1)[0] ?? null;
		return [
			{
				courseId: c.id,
				quizzes: sample(bank.quizzes, QUIZ_PER_BLOCK).map((q) => ({ id: q.id, question: q.question, options: q.options, answer: q.answer, explanation: q.explanation })),
				task: task ? { id: task.id, task: task.task, setup: task.setup, check: task.check } : null
			}
		];
	});
	return {
		blocks,
		courses: courses.map((c) => ({
			id: c.id,
			slug: c.slug,
			title: c.title,
			level: c.brief.level,
			prereqCourseIds: c.prereqCourseIds,
			total: c.total,
			done: c.done,
			passed: c.passed
		}))
	};
};
