import { fail, redirect } from '@sveltejs/kit';
import { asc, desc, eq, sql as dsql } from 'drizzle-orm';
import { z } from 'zod';
import { db, schema } from '$lib/server/db';
import { enqueue } from '$lib/server/jobs';
import { recentJobs, totalCost, uniqueSlug } from '$lib/server/admin';
import { autopilotStatus, runTick, saveSettings } from '$lib/server/autopilot';
import { VERIFY_VERSION } from '$lib/server/ai/verify';

export const load = async () => {
	const courses = await db.select().from(schema.courses).orderBy(asc(schema.courses.position), desc(schema.courses.id));
	const stats = await db
		.select({
			courseId: schema.courseDays.courseId,
			total: dsql<number>`count(*)::int`,
			published: dsql<number>`count(*) filter (where status = 'published')::int`,
			review: dsql<number>`count(*) filter (where status in ('needs_review','failed'))::int`,
			busy: dsql<number>`count(*) filter (where status in ('queued','generating','verifying','translating'))::int`,
			flagged: dsql<number>`count(*) filter (where status = 'published' and coalesce((verification->>'recheck')::boolean, false))::int`,
			stale: dsql<number>`count(*) filter (where status = 'published' and workbook is not null and verified_with < ${VERIFY_VERSION})::int`
		})
		.from(schema.courseDays)
		.groupBy(schema.courseDays.courseId);
	return {
		courses: courses.map((c) => ({ ...c, stats: stats.find((s) => s.courseId === c.id) ?? { total: 0, published: 0, review: 0, busy: 0, flagged: 0, stale: 0 } })),
		ideas: await db.select().from(schema.courseIdeas).where(eq(schema.courseIdeas.used, false)).orderBy(desc(schema.courseIdeas.id)).limit(20),
		jobs: await recentJobs(undefined, 12),
		cost: await totalCost(),
		autopilot: await autopilotStatus()
	};
};

const AutopilotForm = z
	.object({
		dailyBudgetUsd: z.coerce.number().min(0).max(1000),
		tickMinutes: z.coerce.number().int().min(1).max(1440),
		maxCourses: z.coerce.number().int().min(0).max(10000),
		minDays: z.coerce.number().int().min(1).max(60),
		maxDays: z.coerce.number().int().min(1).max(60),
		primaryLang: z.enum(['en', 'ka']),
		release: z.enum(['all', 'on_complete', 'daily'])
	})
	.refine((v) => v.maxDays >= v.minDays, { message: 'max days must be at least min days', path: ['maxDays'] });

const NewCourse = z.object({
	title: z.string().min(3).max(120),
	goal: z.string().min(5).max(600),
	level: z.string().min(2).max(40),
	days: z.coerce.number().int().min(1).max(60),
	notes: z.string().max(2000).default(''),
	primaryLang: z.enum(['en', 'ka']).default('en'),
	release: z.enum(['all', 'on_complete', 'daily']).default('all'),
	translate: z.coerce.boolean().default(false),
	prereqs: z.array(z.coerce.number().int()).default([]),
	ideaId: z.coerce.number().int().optional()
});

export const actions = {
	create: async ({ request, locals }) => {
		const f = await request.formData();
		const parsed = NewCourse.safeParse({ ...Object.fromEntries(f), translate: f.get('translate') === 'on', prereqs: f.getAll('prereqs') });
		if (!parsed.success) return fail(400, { error: parsed.error.issues.map((i) => `${i.path}: ${i.message}`).join('; ') });
		const b = parsed.data;
		const [course] = await db
			.insert(schema.courses)
			.values({
				slug: await uniqueSlug(b.title),
				title: { [b.primaryLang]: b.title },
				brief: { goal: b.goal, level: b.level, days: b.days, notes: b.notes },
				primaryLang: b.primaryLang,
				prereqCourseIds: b.prereqs,
				settings: { release: b.release, translate: b.translate }
			})
			.returning();
		if (b.ideaId) await db.update(schema.courseIdeas).set({ used: true }).where(eq(schema.courseIdeas.id, b.ideaId));
		await enqueue('plan_course', { courseId: course.id }, locals.user!.id);
		redirect(303, `/admin/courses/${course.id}`);
	},
	/** Re-check every published day in the lab with the current rules (VM only, no AI). */
	recheck: async ({ locals }) => {
		await enqueue('recheck_days', { force: true }, locals.user!.id);
		return { rechecking: true };
	},
	suggest: async ({ locals }) => {
		await enqueue('suggest_courses', {}, locals.user!.id);
		return { suggested: true };
	},
	autopilotSave: async ({ request }) => {
		const f = await request.formData();
		const parsed = AutopilotForm.safeParse(Object.fromEntries(f));
		if (!parsed.success) return fail(400, { autopilotError: parsed.error.issues.map((i) => `${i.path.join('.')}: ${i.message}`).join('; ') });
		await saveSettings({ ...parsed.data, enabled: f.get('enabled') === 'on', translate: f.get('translate') === 'on', autoPublish: f.get('autoPublish') === 'on' });
		return { autopilotSaved: true };
	},
	autopilotToggle: async ({ request }) => {
		await saveSettings({ enabled: (await request.formData()).get('on') === '1' });
		return { autopilotSaved: true };
	},
	autopilotRunNow: async () => {
		return { autopilotRan: await runTick({ force: true }) };
	},
	dismissIdea: async ({ request }) => {
		const id = Number((await request.formData()).get('id'));
		await db.update(schema.courseIdeas).set({ used: true }).where(eq(schema.courseIdeas.id, id));
	}
};
