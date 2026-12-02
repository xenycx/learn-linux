import { error, fail } from '@sveltejs/kit';
import { and, desc, eq, sql as dsql } from 'drizzle-orm';
import { db, schema } from '$lib/server/db';
import { Workbook, proseOf, withProse, exercisesOf } from '$lib/workbook';
import { verifyWorkbook } from '$lib/server/ai/verify';
import { plain } from '$lib/server/ai/generate';

const BUSY = ['queued', 'generating', 'verifying', 'translating'];

async function getDay(id: number) {
	const d = await db.query.courseDays.findFirst({ where: eq(schema.courseDays.id, id) });
	if (!d) error(404);
	return d;
}

/** A job is working on this day right now (or will soon). */
async function isBusy(day: { id: number; courseId: number; status: string }) {
	if (BUSY.includes(day.status)) return true;
	const [r] = await db
		.select({ n: dsql<number>`count(*)::int` })
		.from(schema.jobs)
		.where(
			and(
				dsql`${schema.jobs.status} in ('queued','running')`,
				dsql`((${schema.jobs.payload}->>'dayId')::int = ${day.id} or ((${schema.jobs.payload}->>'courseId')::int = ${day.courseId} and ${schema.jobs.type} = 'generate_course'))`
			)
		);
	return (r?.n ?? 0) > 0;
}

export const load = async ({ params }) => {
	const d = await getDay(Number(params.id));
	const course = await db.query.courses.findFirst({ where: eq(schema.courses.id, d.courseId) });
	if (!course) error(404);
	const versions = await db
		.select({ id: schema.dayVersions.id, version: schema.dayVersions.version, source: schema.dayVersions.source, createdAt: schema.dayVersions.createdAt })
		.from(schema.dayVersions)
		.where(eq(schema.dayVersions.dayId, d.id))
		.orderBy(desc(schema.dayVersions.id))
		.limit(30);
	return {
		day: d,
		course: { id: course.id, slug: course.slug, primaryLang: course.primaryLang, title: course.title },
		versions,
		busy: await isBusy(d)
	};
};

function parseWb(raw: unknown, label: string) {
	const r = Workbook.safeParse(raw);
	if (!r.success) return { error: `${label}: ${r.error.issues.slice(0, 4).map((i) => `${i.path.join('.')} ${i.message}`).join('; ')}` };
	return { wb: r.data };
}

let vmBusy = false; // one admin VM check at a time (the server has little memory)

export const actions = {
	/** Save both languages. Structure and scripts come from the primary language. */
	save: async ({ request, params }) => {
		const d = await getDay(Number(params.id));
		if (await isBusy(d)) return fail(409, { message: 'The AI is working on this day. Try again when it is done.' });
		const course = await db.query.courses.findFirst({ where: eq(schema.courses.id, d.courseId) });
		const body = JSON.parse(String((await request.formData()).get('payload') ?? '{}')) as Record<string, unknown>;
		const primary = course?.primaryLang ?? 'en';
		const a = parseWb(body[primary], primary);
		if (a.error || !a.wb) return fail(400, { message: a.error });
		a.wb.day = d.day;
		const out: Record<string, Workbook> = { [primary]: plain(a.wb) };
		for (const [lang, raw] of Object.entries(body)) {
			if (lang === primary || !raw) continue;
			const b = parseWb(raw, lang);
			if (b.error || !b.wb) return fail(400, { message: b.error });
			// Same sections, scripts and answers as the primary; only the words differ.
			out[lang] = plain(withProse(out[primary], proseOf(b.wb)));
		}
		const ids = exercisesOf(out[primary]).map((e) => e.id);
		if (new Set(ids).size !== ids.length) return fail(400, { message: 'Two exercises have the same id.' });
		if (d.workbook && Object.keys(d.workbook).length)
			await db.insert(schema.dayVersions).values({ dayId: d.id, version: d.version, workbook: d.workbook, source: 'manual' });
		await db
			.update(schema.courseDays)
			.set({ workbook: out, summary: out[primary].summary, version: d.version + 1, updatedAt: new Date() })
			.where(eq(schema.courseDays.id, d.id));
		return { saved: true, version: d.version + 1 };
	},

	/** Run one exercise (or every exercise and example) in a fresh lab VM. Nothing is saved. */
	check: async ({ request }) => {
		const f = await request.formData();
		const a = parseWb(JSON.parse(String(f.get('payload') ?? 'null')), 'workbook');
		if (a.error || !a.wb) return fail(400, { message: a.error });
		const only = String(f.get('exercise') ?? '');
		const wb = a.wb;
		if (only) {
			wb.sections = wb.sections.filter((s) => s.type === 'exercise' && s.id === only);
			if (wb.challenge && wb.challenge.id === only) wb.sections = [wb.challenge];
			wb.challenge = undefined;
			if (!wb.sections.length) return fail(400, { message: `No exercise ${only}` });
		}
		if (vmBusy) return fail(429, { message: 'Another check is running. Try again in a moment.' });
		vmBusy = true;
		const log: string[] = [];
		try {
			const r = await verifyWorkbook(wb, (s) => log.push(s.trim()));
			// Real outputs of the examples, so the editor can show them.
			const outputs = only ? [] : wb.sections.map((s) => (s.type === 'example' ? (s.output ?? '') : null));
			return { checked: true, only, ok: r.ok, failures: r.failures, log, outputs };
		} finally {
			vmBusy = false;
		}
	},

	restore: async ({ request, params }) => {
		const d = await getDay(Number(params.id));
		if (await isBusy(d)) return fail(409, { message: 'The AI is working on this day. Try again when it is done.' });
		const vid = Number((await request.formData()).get('versionId'));
		const v = await db.query.dayVersions.findFirst({ where: and(eq(schema.dayVersions.id, vid), eq(schema.dayVersions.dayId, d.id)) });
		if (!v) return fail(404, { message: 'Version not found' });
		if (d.workbook) await db.insert(schema.dayVersions).values({ dayId: d.id, version: d.version, workbook: d.workbook, source: 'restore' });
		await db.update(schema.courseDays).set({ workbook: v.workbook, version: d.version + 1, updatedAt: new Date() }).where(eq(schema.courseDays.id, d.id));
		return { restored: v.version };
	}
};
