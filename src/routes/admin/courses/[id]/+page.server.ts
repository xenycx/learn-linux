import { error, fail, redirect } from '@sveltejs/kit';
import { and, asc, eq, gt, sql as dsql } from 'drizzle-orm';
import { db, schema } from '$lib/server/db';
import { enqueue } from '$lib/server/jobs';
import { recentJobs } from '$lib/server/admin';
import type { DayPlan } from '$lib/server/db/schema';
import type { PlacementBank } from '$lib/workbook';
import { VERIFY_VERSION } from '$lib/server/ai/verify';
import { isFlagged } from '$lib/server/ai/recheck';

type Fail = { id: string; phase: string; problem: string };
const failLines = (list: Fail[] | undefined, prefix = '') => (list ?? []).map((f) => `${prefix}${f.id} [${f.phase}] ${f.problem}`);

const getCourse = async (id: number) => {
	const c = await db.query.courses.findFirst({ where: eq(schema.courses.id, id) });
	if (!c) error(404);
	return c;
};

export const load = async ({ params }) => {
	const course = await getCourse(Number(params.id));
	const days = await db.select().from(schema.courseDays).where(eq(schema.courseDays.courseId, course.id)).orderBy(asc(schema.courseDays.day));
	const all = await db.select({ id: schema.courses.id, title: schema.courses.title }).from(schema.courses);
	return {
		course,
		courses: all.filter((c) => c.id !== course.id),
		days: days.map((d) => ({
			id: d.id,
			day: d.day,
			plan: d.plan,
			status: d.status,
			note: d.note,
			version: d.version,
			langs: Object.keys(d.workbook ?? {}),
			// A live day that failed the re-check, and the failures of its rewrite if that failed too.
			flagged: d.status === 'published' && isFlagged(d.verification),
			stale: d.status === 'published' && !!d.workbook && d.verifiedWith < VERIFY_VERSION,
			failures: [
				...failLines((d.verification as { failures?: Fail[] } | null)?.failures),
				...failLines((d.verification as { rewrite?: Fail[] } | null)?.rewrite, 'rewrite: ')
			]
		})),
		jobs: await recentJobs({ courseId: course.id, dayIds: days.map((d) => d.id) }, 10),
		bank: await bankView(course.id, course.primaryLang)
	};
};

async function bankView(courseId: number, lang: string) {
	const b = await db.query.placementBanks.findFirst({ where: eq(schema.placementBanks.courseId, courseId) });
	if (!b) return null;
	const items = b.items as Record<string, PlacementBank>;
	const main = items[lang] ?? Object.values(items)[0];
	return {
		status: b.status,
		version: b.version,
		error: b.error,
		updatedAt: b.updatedAt.toISOString(),
		langs: Object.keys(items),
		quizzes: main?.quizzes.map((q) => ({ id: q.id, question: q.question, answer: q.options[q.answer] })) ?? [],
		tasks: main?.tasks.map((t) => ({ id: t.id, task: t.task })) ?? []
	};
}

const num = (f: FormData, k: string) => Number(f.get(k));
const str = (f: FormData, k: string) => String(f.get(k) ?? '').trim();

export const actions = {
	settings: async ({ request, params }) => {
		const f = await request.formData();
		const c = await getCourse(Number(params.id));
		await db
			.update(schema.courses)
			.set({
				title: { ...c.title, en: str(f, 'title_en') || c.title.en, ka: str(f, 'title_ka') || c.title.ka },
				summary: { ...c.summary, en: str(f, 'summary_en') || c.summary.en, ka: str(f, 'summary_ka') || c.summary.ka },
				brief: { ...c.brief, goal: str(f, 'goal') || c.brief.goal, notes: str(f, 'notes'), level: str(f, 'level') || c.brief.level, days: num(f, 'days') || c.brief.days },
				settings: { release: (str(f, 'release') || c.settings.release) as 'all', translate: f.get('translate') === 'on' },
				prereqCourseIds: f.getAll('prereqs').map(Number).filter(Boolean),
				position: num(f, 'position') || 0
			})
			.where(eq(schema.courses.id, c.id));
	},
	publish: async ({ request, params }) => {
		const on = (await request.formData()).get('on') === '1';
		await db.update(schema.courses).set({ published: on }).where(eq(schema.courses.id, Number(params.id)));
	},
	replan: async ({ params, locals }) => {
		await enqueue('plan_course', { courseId: Number(params.id) }, locals.user!.id);
	},
	saveDay: async ({ request }) => {
		const f = await request.formData();
		const day = await db.query.courseDays.findFirst({ where: eq(schema.courseDays.id, num(f, 'id')) });
		if (!day) return fail(404);
		const intro = str(f, 'introduced').split(/[,\s]+/).filter(Boolean);
		const prev = new Map(day.plan.concepts_introduced.map((c) => [c.id, c]));
		const plan: DayPlan = {
			...day.plan,
			title: str(f, 'title') || day.plan.title,
			objectives: str(f, 'objectives').split('\n').map((s) => s.trim()).filter(Boolean),
			lab: str(f, 'lab') === 'concept' ? 'concept' : 'terminal',
			concepts_introduced: intro.map((id) => prev.get(id) ?? { id, name: id.split('.').slice(1).join(' '), description: '' }),
			concepts_reinforced: str(f, 'reinforced').split(/[,\s]+/).filter(Boolean)
		};
		await db.update(schema.courseDays).set({ plan, note: str(f, 'note') || null }).where(eq(schema.courseDays.id, day.id));
	},
	addDay: async ({ params }) => {
		const id = Number(params.id);
		const [{ max }] = await db.select({ max: dsql<number>`coalesce(max(day),0)::int` }).from(schema.courseDays).where(eq(schema.courseDays.courseId, id));
		await db.insert(schema.courseDays).values({
			courseId: id,
			day: max + 1,
			plan: { day: max + 1, title: 'New day', objectives: ['…'], concepts_introduced: [], concepts_reinforced: [], lab: 'terminal', estimated_minutes: 30 }
		});
	},
	deleteDay: async ({ request, params }) => {
		const f = await request.formData();
		const day = await db.query.courseDays.findFirst({ where: eq(schema.courseDays.id, num(f, 'id')) });
		if (!day) return;
		await db.transaction(async (tx) => {
			await tx.delete(schema.courseDays).where(eq(schema.courseDays.id, day.id));
			await tx
				.update(schema.courseDays)
				.set({ day: dsql`${schema.courseDays.day} - 1` })
				.where(and(eq(schema.courseDays.courseId, Number(params.id)), gt(schema.courseDays.day, day.day)));
		});
	},
	move: async ({ request, params }) => {
		const f = await request.formData();
		const id = num(f, 'id');
		const dir = num(f, 'dir');
		const days = await db.select().from(schema.courseDays).where(eq(schema.courseDays.courseId, Number(params.id))).orderBy(asc(schema.courseDays.day));
		const i = days.findIndex((d) => d.id === id);
		const j = i + dir;
		if (i < 0 || j < 0 || j >= days.length) return;
		await db.transaction(async (tx) => {
			await tx.update(schema.courseDays).set({ day: -1 }).where(eq(schema.courseDays.id, days[i].id));
			await tx.update(schema.courseDays).set({ day: days[i].day }).where(eq(schema.courseDays.id, days[j].id));
			await tx.update(schema.courseDays).set({ day: days[j].day }).where(eq(schema.courseDays.id, days[i].id));
		});
	},
	approve: async ({ params, locals }) => {
		const id = Number(params.id);
		await db.update(schema.courses).set({ status: 'approved' }).where(eq(schema.courses.id, id));
		await db.update(schema.courseDays).set({ status: 'queued' }).where(and(eq(schema.courseDays.courseId, id), dsql`status in ('planned','failed')`));
		await enqueue('generate_course', { courseId: id }, locals.user!.id);
	},
	generateNext: async ({ params, locals }) => {
		const id = Number(params.id);
		const next = await db.query.courseDays.findFirst({
			where: and(eq(schema.courseDays.courseId, id), dsql`status in ('planned','failed','queued')`),
			orderBy: asc(schema.courseDays.day)
		});
		if (!next) return fail(400, { message: 'Every day is already written' });
		await db.update(schema.courses).set({ status: 'approved' }).where(eq(schema.courses.id, id));
		await db.update(schema.courseDays).set({ status: 'queued' }).where(eq(schema.courseDays.id, next.id));
		await enqueue('write_day', { dayId: next.id }, locals.user!.id);
	},
	regenerate: async ({ request, locals }) => {
		const f = await request.formData();
		const id = num(f, 'id');
		const day = await db.query.courseDays.findFirst({ where: eq(schema.courseDays.id, id) });
		// A live day flagged by the re-check stays visible until its rewrite passes.
		const live = day?.status === 'published' && isFlagged(day.verification);
		await db
			.update(schema.courseDays)
			.set({ ...(live ? {} : { status: 'queued' as const }), note: str(f, 'note') || null })
			.where(eq(schema.courseDays.id, id));
		await enqueue('write_day', { dayId: id }, locals.user!.id);
	},
	translate: async ({ request, locals }) => {
		const id = num(await request.formData(), 'id');
		await enqueue('translate_day', { dayId: id }, locals.user!.id);
	},
	setStatus: async ({ request }) => {
		const f = await request.formData();
		const s = str(f, 'status');
		if (!['published', 'needs_review', 'planned'].includes(s)) return fail(400);
		await db.update(schema.courseDays).set({ status: s as 'published' }).where(eq(schema.courseDays.id, num(f, 'id')));
	},
	placement: async ({ params, locals }) => {
		const id = Number(params.id);
		const ready = await db.query.courseDays.findFirst({ where: and(eq(schema.courseDays.courseId, id), eq(schema.courseDays.status, 'published')) });
		if (!ready) return fail(400, { message: 'Publish at least one day first' });
		await db
			.insert(schema.placementBanks)
			.values({ courseId: id, status: 'queued' })
			.onConflictDoUpdate({ target: schema.placementBanks.courseId, set: { status: 'queued', error: null, updatedAt: new Date() } });
		await enqueue('placement_bank', { courseId: id }, locals.user!.id);
	},
	/** Re-check every published day of this course in the lab (VM only, no AI). */
	recheck: async ({ params, locals }) => {
		await enqueue('recheck_days', { courseId: Number(params.id), force: true }, locals.user!.id);
	},
	cancelJobs: async ({ params }) => {
		const id = Number(params.id);
		await db
			.update(schema.jobs)
			.set({ status: 'cancelled' })
			.where(and(dsql`status in ('queued','running')`, dsql`(${schema.jobs.payload}->>'courseId')::int = ${id}`));
		await db
			.update(schema.placementBanks)
			.set({ status: 'failed', error: 'stopped by the admin' })
			.where(and(eq(schema.placementBanks.courseId, id), eq(schema.placementBanks.status, 'queued')));
	},
	delete: async ({ params }) => {
		await db.delete(schema.courses).where(eq(schema.courses.id, Number(params.id)));
		redirect(303, '/admin');
	}
};
