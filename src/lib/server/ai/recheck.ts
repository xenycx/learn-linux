// Re-checks published days against the current verifier rules (VM only, no AI).
// A day that passes keeps its status; its example outputs are refreshed.
// A day that fails stays published (learners are mid-course), but gets a
// `recheck` flag in `verification` and a note, so the autopilot rewrites it.
// The rewrite replaces the live version only once it passes (see writeDay).
import { and, asc, eq, inArray, lt, sql as dsql } from 'drizzle-orm';
import { db, schema } from '../db';
import { Workbook } from '$lib/workbook';
import { verifyWorkbook, VERIFY_VERSION } from './verify';
import type { Failure } from './prompts';

type Ctx = { jobId: number; log: (s: string) => Promise<void> | void };

/** The note prefix, so a later pass or rewrite knows the note came from a re-check. */
export const RECHECK_NOTE = 'Re-check:';

/** A day the re-check flagged: still live, waiting for a rewrite. */
export const isFlagged = (v: unknown) => !!(v && typeof v === 'object' && (v as { recheck?: boolean }).recheck);

export function recheckNote(failures: Pick<Failure, 'id' | 'phase' | 'problem'>[]) {
	const list = failures
		.slice(0, 8)
		.map((f) => `${f.id} (${f.phase}): ${f.problem.length > 140 ? `${f.problem.slice(0, 140)}…` : f.problem}`)
		.join('; ');
	return (
		`${RECHECK_NOTE} this day was written under older rules and now fails the lab check: ${list}. ` +
		'Rewrite it under the new rules. Each exercise uses its own folder /home/user/<day-folder>/<exercise-id>/. ' +
		'Examples use /home/user/<day-folder>/examples/. Never delete ~/answers. ' +
		'Every path named in a task must exist after setup. Setups run together in page order, so a setup must only add its own files.'
	);
}

/** Example outputs per section index, to see whether a run changed them. */
const outputs = (wb: Workbook) => wb.sections.map((s) => (s.type === 'example' ? (s.output ?? '') : null));

export async function recheckDays(opts: { courseId?: number; force?: boolean }, ctx: Ctx) {
	const where = [eq(schema.courseDays.status, 'published'), dsql`${schema.courseDays.workbook} is not null`];
	if (opts.courseId) where.push(eq(schema.courseDays.courseId, opts.courseId));
	if (!opts.force) where.push(lt(schema.courseDays.verifiedWith, VERIFY_VERSION));
	const list = await db
		.select({ id: schema.courseDays.id })
		.from(schema.courseDays)
		.where(and(...where))
		.orderBy(asc(schema.courseDays.courseId), asc(schema.courseDays.day));
	await ctx.log(`Re-checking ${list.length} published day${list.length === 1 ? '' : 's'} (rules v${VERIFY_VERSION})`);
	let passed = 0;
	let flagged = 0;
	for (const { id } of list) {
		const [job] = await db.select({ status: schema.jobs.status }).from(schema.jobs).where(eq(schema.jobs.id, ctx.jobId));
		if (job?.status === 'cancelled') return { passed, flagged, cancelled: true };
		// Read the day fresh: it may have changed while earlier days ran.
		const day = await db.query.courseDays.findFirst({ where: eq(schema.courseDays.id, id) });
		if (!day || day.status !== 'published' || !day.workbook) continue;
		const course = await db.query.courses.findFirst({ where: eq(schema.courses.id, day.courseId) });
		if (!course) continue;
		const lang = day.workbook[course.primaryLang] ? course.primaryLang : Object.keys(day.workbook)[0];
		if (!lang) continue;
		const label = `${course.title.en ?? course.title.ka ?? `#${course.id}`} day ${day.day}`;
		const parsed = Workbook.safeParse(day.workbook[lang]);
		let failures: Failure[];
		let wb: Workbook | undefined;
		if (!parsed.success) {
			failures = [{ id: 'workbook', phase: 'format', problem: 'the workbook does not match the format', stdout: '', stderr: '' }];
		} else {
			wb = parsed.data;
			await ctx.log(`${label}: checking`);
			failures = (await verifyWorkbook(wb, (s) => void ctx.log(s))).failures;
		}

		if (!failures.length && wb) {
			// Passed: keep it live, refresh example outputs if the real run changed them.
			const before = outputs(Workbook.parse(day.workbook[lang]));
			const after = outputs(wb);
			const changed = after.some((o, i) => o !== before[i]);
			let workbook = day.workbook;
			if (changed) {
				workbook = { ...day.workbook, [lang]: wb };
				for (const [l, raw] of Object.entries(day.workbook)) {
					if (l === lang || !raw) continue;
					const other = structuredClone(raw) as Workbook;
					other.sections?.forEach((s, i) => {
						if (s.type === 'example' && after[i] !== null) s.output = after[i]!;
					});
					workbook[l] = other;
				}
			}
			const wasFlagged = isFlagged(day.verification);
			await db
				.update(schema.courseDays)
				.set({
					workbook,
					verification: { ok: true, failures: [] },
					verifiedWith: VERIFY_VERSION,
					note: wasFlagged && day.note?.startsWith(RECHECK_NOTE) ? null : day.note
				})
				.where(eq(schema.courseDays.id, day.id));
			await ctx.log(`${label}: ok${changed ? ' (example outputs updated)' : ''}`);
			passed++;
		} else {
			// Failed: stays published for learners, flagged for a rewrite with a note.
			// autoRetries starts over, so the autopilot retries it once even if it
			// was retried in the past for something else.
			await db
				.update(schema.courseDays)
				.set({
					verification: { ok: false, failures, recheck: true },
					verifiedWith: VERIFY_VERSION,
					note: recheckNote(failures),
					autoRetries: 0
				})
				.where(eq(schema.courseDays.id, day.id));
			await ctx.log(`${label}: FAILS (${failures.length}), flagged for a rewrite`);
			flagged++;
		}
	}
	await ctx.log(`Done: ${passed} ok, ${flagged} flagged`);
	return { passed, flagged };
}

/** Published days still checked with older rules (for the admin pages). */
export async function staleDays(courseIds?: number[]) {
	const where = [eq(schema.courseDays.status, 'published'), lt(schema.courseDays.verifiedWith, VERIFY_VERSION)];
	if (courseIds) where.push(inArray(schema.courseDays.courseId, courseIds.length ? courseIds : [-1]));
	const [r] = await db.select({ n: dsql<number>`count(*)::int` }).from(schema.courseDays).where(and(...where));
	return r.n;
}
