import { fail } from '@sveltejs/kit';
import { db, schema } from '$lib/server/db';
import { enqueue } from '$lib/server/jobs';
import { canRequestReview, courseProgress, knownConcepts, reviewsOf, weakConcepts } from '$lib/server/learner';
import { passesOf, placementAvailable, publishedCourses } from '$lib/server/progress';
import type { Lang } from '$lib/i18n';

export const load = async ({ locals }) => {
	const placement = await placementAvailable();
	// Titles of published courses, so guests can see the courses they passed.
	const titles = (await publishedCourses()).map((c) => ({ id: c.id, slug: c.slug, title: c.title }));
	if (!locals.user) return { signedIn: false as const, placement, titles };
	const id = locals.user.id;
	const passes = await passesOf(id);
	return {
		signedIn: true as const,
		placement,
		titles,
		passed: [...passes.keys()],
		courses: (await courseProgress(id)).filter((c) => c.done > 0 || passes.has(c.courseId)),
		known: await knownConcepts(id),
		weak: await weakConcepts(id),
		reviews: await reviewsOf(id),
		canReview: await canRequestReview(id)
	};
};

export const actions = {
	review: async ({ locals, params }) => {
		if (!locals.user) return fail(401);
		if (!(await canRequestReview(locals.user.id))) return fail(429, { message: 'limit' });
		const weak = await weakConcepts(locals.user.id);
		const known = weak.length ? weak : (await knownConcepts(locals.user.id)).slice(-4);
		if (!known.length) return fail(400, { message: 'nothing' });
		const [rv] = await db.insert(schema.reviewWorkbooks).values({ userId: locals.user.id, lang: params.lang as Lang, concepts: known.map((c) => c.id) }).returning();
		await enqueue('write_review', { reviewId: rv.id }, locals.user.id);
		return { queued: true };
	}
};
