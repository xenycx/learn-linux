// The generation pipeline: plan a course, write a day with course memory,
// verify + repair, translate, record concepts. Also course suggestions and
// personal review workbooks. Called from the job worker.
import { and, asc, eq, inArray, lt, desc } from 'drizzle-orm';
import { db, schema } from '../db';
import { chatJSON, type Msg } from './llm';
import * as P from './prompts';
import { verifyWorkbook, VERIFY_VERSION } from './verify';
import { isFlagged, RECHECK_NOTE } from './recheck';
import { CoursePlan, Workbook, PlacementBank, bankProseOf, exercisesOf, proseOf, withBankProse, withProse } from '$lib/workbook';
import { orderPath } from '$lib/path';
import type { DayPlan, Lang } from '../db/schema';
import type { z } from 'zod';

type Ctx = { jobId: number; log: (s: string) => Promise<void> | void };
const MAX_REPAIRS = 3;

function parse<T>(s: z.ZodType<T>, raw: unknown, label: string): T {
	const r = s.safeParse(raw);
	if (!r.success) throw new SchemaError(`${label}: ${r.error.issues.slice(0, 6).map((i) => `${i.path.join('.')} ${i.message}`).join('; ')}`);
	return r.data;
}
class SchemaError extends Error {}

/** Removes em/en dashes from prose the AI wrote (code is untouched: only prose fields are rewritten). */
const undash = (t: string) => t.replace(/\s*[\u2014\u2013]\s*/g, (m, off: number, all: string) => (/[\d]/.test(all[off - 1] ?? '') && /[\d]/.test(all[off + m.length] ?? '') ? '-' : ', '));
export function plain(wb: Workbook): Workbook {
	const prose = proseOf(wb);
	for (const k of Object.keys(prose)) prose[k] = undash(prose[k]);
	return withProse(wb, prose);
}

async function upsertConcepts(list: { id: string; name: string; description: string }[]) {
	for (const c of list) await db.insert(schema.concepts).values(c).onConflictDoNothing();
}

/** Concept ids the learner of this course already knows from prerequisite courses. */
async function prereqConcepts(prereqIds: number[]): Promise<string[]> {
	if (!prereqIds.length) return [];
	const rows = await db
		.selectDistinct({ id: schema.dayConcepts.conceptId })
		.from(schema.dayConcepts)
		.innerJoin(schema.courseDays, eq(schema.courseDays.id, schema.dayConcepts.dayId))
		.where(and(inArray(schema.courseDays.courseId, prereqIds), eq(schema.dayConcepts.kind, 'introduced')));
	return rows.map((r) => r.id);
}

export async function planCourse(courseId: number, ctx: Ctx) {
	const course = await db.query.courses.findFirst({ where: eq(schema.courses.id, courseId) });
	if (!course) throw new Error('course not found');
	await db.update(schema.courses).set({ status: 'planning' }).where(eq(schema.courses.id, courseId));
	const known = await prereqConcepts(course.prereqCourseIds);
	const catalog = (await db.select({ id: schema.concepts.id }).from(schema.concepts).limit(800)).map((c) => c.id);
	const title = course.title.en ?? course.title.ka ?? '';
	await ctx.log(`Planning "${title}" (${course.brief.days} days, ${known.length} known concepts)…`);
	const msgs: Msg[] = [
		{ role: 'system', content: P.plannerSystem() },
		{ role: 'user', content: P.plannerUser({ title, ...course.brief, known, catalog }) }
	];
	let plan: CoursePlan | undefined;
	for (let i = 0; i < 3 && !plan; i++) {
		const raw = await chatJSON(msgs, { label: 'plan', jobId: ctx.jobId });
		try {
			plan = parse(CoursePlan, raw, 'plan');
		} catch (e) {
			if (!(e instanceof SchemaError)) throw e;
			await ctx.log(`  schema problem, asking again: ${e.message}`);
			msgs.push({ role: 'assistant', content: JSON.stringify(raw) }, { role: 'user', content: `Invalid format: ${e.message}. Return the complete corrected JSON.` });
		}
	}
	if (!plan) throw new Error('the model did not return a valid plan');
	plan.days.forEach((d, i) => (d.day = i + 1));
	await db.transaction(async (tx) => {
		await tx.delete(schema.courseDays).where(eq(schema.courseDays.courseId, courseId));
		await tx.insert(schema.courseDays).values(plan!.days.map((d) => ({ courseId, day: d.day, plan: d as DayPlan, status: 'planned' as const })));
		await tx
			.update(schema.courses)
			.set({ status: 'planned', summary: { ...course.summary, en: plan!.summary } })
			.where(eq(schema.courses.id, courseId));
	});
	for (const d of plan.days) await ctx.log(`  Day ${d.day}: ${d.title} [+${d.concepts_introduced.map((c) => c.id).join(', ')}]`);
	return { days: plan.days.length };
}

/** Course memory for a day: concepts from prerequisite courses and earlier days, and recent summaries. */
async function memoryFor(courseId: number, dayNo: number, prereqIds: number[]) {
	const earlier = await db
		.select()
		.from(schema.courseDays)
		.where(and(eq(schema.courseDays.courseId, courseId), lt(schema.courseDays.day, dayNo)))
		.orderBy(asc(schema.courseDays.day));
	const known = new Map<string, string>();
	for (const id of await prereqConcepts(prereqIds)) known.set(id, 'prerequisite course');
	for (const d of earlier) {
		// What a day actually taught (recorded after generation), else what it planned to teach.
		const rows = await db.select().from(schema.dayConcepts).where(eq(schema.dayConcepts.dayId, d.id));
		const ids = rows.length ? rows.filter((r) => r.kind === 'introduced').map((r) => r.conceptId) : d.plan.concepts_introduced.map((c) => c.id);
		for (const id of ids) if (!known.has(id)) known.set(id, `day ${d.day}`);
	}
	const recent = earlier.slice(-3).map((d) => `Day ${d.day} (${d.plan.title}): ${d.summary ?? d.plan.objectives.join('; ')}`);
	return { known: [...known].map(([id, when]) => `${id} (${when})`), recent };
}

export async function writeDay(dayId: number, ctx: Ctx) {
	const day = await db.query.courseDays.findFirst({ where: eq(schema.courseDays.id, dayId) });
	if (!day) throw new Error('day not found');
	const course = await db.query.courses.findFirst({ where: eq(schema.courses.id, day.courseId) });
	if (!course) throw new Error('course not found');
	const allDays = await db.select().from(schema.courseDays).where(eq(schema.courseDays.courseId, course.id)).orderBy(asc(schema.courseDays.day));
	// A live day the re-check flagged: learners keep the old version (status stays
	// published) until the rewrite passes the lab check.
	const live = day.status === 'published' && !!day.workbook && isFlagged(day.verification);
	const setStatus = (status: typeof day.status) =>
		live ? Promise.resolve() : db.update(schema.courseDays).set({ status, updatedAt: new Date() }).where(eq(schema.courseDays.id, dayId));

	await setStatus('generating');
	const lang = course.primaryLang as P.LangCode;
	const { known, recent } = await memoryFor(course.id, day.day, course.prereqCourseIds);
	await ctx.log(`Writing Day ${day.day} "${day.plan.title}" in ${P.langName(lang)}. Memory: ${known.length} known concepts`);
	const msgs: Msg[] = [
		{ role: 'system', content: P.writerSystem(lang) },
		{
			role: 'user',
			content: P.writerUser({
				course: { title: course.title.en ?? course.title.ka ?? '', summary: course.summary.en ?? '', days: allDays.map((d) => d.plan) },
				day: day.plan,
				known,
				recent,
				note: day.note
			})
		}
	];

	let raw = await chatJSON(msgs, { label: `write d${day.day}`, jobId: ctx.jobId });
	let wb: Workbook | undefined;
	let result: Awaited<ReturnType<typeof verifyWorkbook>> | undefined;
	for (let attempt = 0; attempt <= MAX_REPAIRS; attempt++) {
		try {
			wb = parse(Workbook, raw, `day ${day.day}`);
		} catch (e) {
			if (!(e instanceof SchemaError)) throw e;
			await ctx.log(`  format problem, asking for a fix: ${e.message}`);
			msgs.push({ role: 'assistant', content: JSON.stringify(raw) }, { role: 'user', content: `Your JSON does not match the required format: ${e.message}. Return the complete corrected workbook JSON.` });
			raw = await chatJSON(msgs, { label: `fix format d${day.day}`, jobId: ctx.jobId });
			continue;
		}
		wb = plain(wb);
		wb.day = day.day;
		await setStatus('verifying');
		await ctx.log(`  verifying in the lab (attempt ${attempt + 1})…`);
		result = await verifyWorkbook(wb, (s) => void ctx.log(s));
		if (result.ok || attempt === MAX_REPAIRS) break;
		await ctx.log(`  ${result.failures.length} failing, asking the AI to repair`);
		await setStatus('generating');
		msgs.push({ role: 'assistant', content: JSON.stringify(raw) }, { role: 'user', content: P.repairUser(result.failures) });
		raw = await chatJSON(msgs, { label: `repair d${day.day}`, jobId: ctx.jobId });
	}
	if (!wb) {
		await setStatus('failed');
		throw new Error('no valid workbook after repairs');
	}

	// Memory: record what this day introduced / reinforced (unknown ids get a catalog entry).
	const planned = new Map(day.plan.concepts_introduced.map((c) => [c.id, c]));
	await upsertConcepts(
		[...new Set([...wb.concepts_introduced, ...wb.concepts_reinforced])].map((id) => planned.get(id) ?? { id, name: id.split('.').slice(1).join(' '), description: '' })
	);
	await db.delete(schema.dayConcepts).where(eq(schema.dayConcepts.dayId, dayId));
	const rows = [
		...wb.concepts_introduced.map((conceptId) => ({ dayId, conceptId, kind: 'introduced' as const })),
		...wb.concepts_reinforced.filter((c) => !wb!.concepts_introduced.includes(c)).map((conceptId) => ({ dayId, conceptId, kind: 'reinforced' as const }))
	];
	if (rows.length) await db.insert(schema.dayConcepts).values(rows).onConflictDoNothing();

	const verified = !!result?.ok;
	if (live && !verified) {
		// Keep the old version live and flagged; the admin decides what to do next.
		await db
			.update(schema.courseDays)
			.set({ verification: { ...(day.verification as object), rewrite: result?.failures ?? [] }, updatedAt: new Date() })
			.where(eq(schema.courseDays.id, dayId));
		await ctx.log(`Day ${day.day}: rewrite still failing, the old version stays live`);
		return { verified };
	}
	// Keep the version this rewrite replaces (manual edits included).
	if (day.workbook && Object.keys(day.workbook).length)
		await db.insert(schema.dayVersions).values({ dayId, version: day.version, workbook: day.workbook, source: 'ai' });
	await db
		.update(schema.courseDays)
		.set({
			workbook: { [lang]: wb },
			summary: wb.summary,
			verification: result ?? null,
			verifiedWith: VERIFY_VERSION,
			version: day.version + 1,
			status: live ? 'published' : verified ? (course.settings.translate ? 'translating' : 'published') : 'needs_review',
			...(live && day.note?.startsWith(RECHECK_NOTE) ? { note: null } : {}),
			updatedAt: new Date()
		})
		.where(eq(schema.courseDays.id, dayId));
	await ctx.log(verified ? `Day ${day.day}: verified ✓` : `Day ${day.day}: still failing after ${MAX_REPAIRS} repairs → needs review`);
	if (verified && course.settings.translate) await translateDay(dayId, ctx);
	return { verified };
}

export async function translateDay(dayId: number, ctx: Ctx) {
	const day = await db.query.courseDays.findFirst({ where: eq(schema.courseDays.id, dayId) });
	const course = day && (await db.query.courses.findFirst({ where: eq(schema.courses.id, day.courseId) }));
	if (!day || !course || !day.workbook) throw new Error('nothing to translate');
	const from = course.primaryLang as P.LangCode;
	const to: P.LangCode = from === 'en' ? 'ka' : 'en';
	const src = parse(Workbook, day.workbook[from], 'source workbook');
	// A day learners can already see stays visible while it is translated again.
	if (day.status !== 'published') await db.update(schema.courseDays).set({ status: 'translating' }).where(eq(schema.courseDays.id, dayId));
	await ctx.log(`  translating Day ${day.day} to ${P.langName(to)}…`);
	const glossary = await db.select().from(schema.glossary);
	const prose = proseOf(src);
	const out = await chatJSON<Record<string, string>>(
		[
			{ role: 'system', content: P.translateSystem(from, to, glossary) },
			{ role: 'user', content: JSON.stringify(prose) }
		],
		{ label: `translate d${day.day}`, jobId: ctx.jobId }
	);
	const missing = Object.keys(prose).filter((k) => typeof out[k] !== 'string');
	if (missing.length) await ctx.log(`  ${missing.length} strings left untranslated`);
	const translated = plain(withProse(src, out));
	await db
		.update(schema.courseDays)
		.set({ workbook: { ...day.workbook, [to]: translated }, status: 'published', updatedAt: new Date() })
		.where(eq(schema.courseDays.id, dayId));
	// Course title/summary in the other language, once.
	if (!course.title[to as Lang] || !course.summary[to as Lang]) {
		const t = await chatJSON<Record<string, string>>(
			[
				{ role: 'system', content: P.translateSystem(from, to, glossary) },
				{ role: 'user', content: JSON.stringify({ title: course.title[from as Lang] ?? '', summary: course.summary[from as Lang] ?? '' }) }
			],
			{ label: 'translate course', jobId: ctx.jobId, maxTokens: 4000 }
		);
		await db
			.update(schema.courses)
			.set({ title: { ...course.title, [to]: t.title }, summary: { ...course.summary, [to]: t.summary } })
			.where(eq(schema.courses.id, course.id));
	}
	await ctx.log(`  Day ${day.day}: translated ✓`);
}

const normTitle = (s: string) =>
	s
		.toLowerCase()
		.normalize('NFKD')
		.replace(/[^\p{L}\p{N}]+/gu, ' ')
		.trim();

export async function suggestCourses(ctx: Ctx) {
	const existing = await db
		.select({ id: schema.courses.id, title: schema.courses.title, brief: schema.courses.brief, prereqCourseIds: schema.courses.prereqCourseIds, position: schema.courses.position })
		.from(schema.courses);
	// What each course teaches (introduced concepts), so the AI builds on it.
	const taught = await db
		.select({ courseId: schema.courseDays.courseId, concept: schema.dayConcepts.conceptId })
		.from(schema.dayConcepts)
		.innerJoin(schema.courseDays, eq(schema.courseDays.id, schema.dayConcepts.dayId))
		.where(eq(schema.dayConcepts.kind, 'introduced'));
	const titleOf = (id: number) => existing.find((c) => c.id === id)?.title.en ?? existing.find((c) => c.id === id)?.title.ka ?? '?';
	const path = orderPath(existing.map((c) => ({ ...c, level: c.brief.level })));
	const pathText = path.length
		? path
				.map((c, i) => {
					const pre = c.prereqCourseIds.map(titleOf).join(', ') || 'nothing';
					const cs = [...new Set(taught.filter((t) => t.courseId === c.id).map((t) => t.concept))].slice(0, 25).join(', ');
					return `${i + 1}. ${titleOf(c.id)} [${c.brief.level}, ${c.brief.days} days] needs: ${pre}. Teaches: ${cs || c.brief.goal}`;
				})
				.join('\n')
		: 'EMPTY (no courses yet)';
	// Used ideas too (created or dismissed), so the AI does not offer them again.
	const ideas = await db.select({ title: schema.courseIdeas.title }).from(schema.courseIdeas).orderBy(desc(schema.courseIdeas.id)).limit(300);
	const res = await chatJSON<{ ideas: { title: string; goal: string; level: string; days: number; rationale: string; prereqs?: string[] }[] }>(
		[
			{ role: 'system', content: P.suggestSystem() },
			{
				role: 'user',
				content: `CURRENT PATH (learning order):
${pathText}

ALREADY SUGGESTED, waiting to be built (do not repeat; you may depend on them only if listed in CURRENT PATH): ${ideas.map((i) => i.title).join('; ') || 'none'}

Propose 6 new courses that continue this path, simplest first.`
			}
		],
		{ label: 'suggest courses', jobId: ctx.jobId, maxTokens: 8000 }
	);
	const seen = new Set([...existing.flatMap((c) => [c.title.en, c.title.ka]), ...ideas.map((i) => i.title)].filter((t): t is string => !!t).map(normTitle));
	const list = (res.ideas ?? [])
		.filter((i) => i.title && i.goal)
		.filter((i) => {
			const k = normTitle(i.title);
			if (seen.has(k)) return false;
			seen.add(k);
			return true;
		})
		.slice(0, 10);
	const levels = ['beginner', 'intermediate', 'advanced'];
	if (list.length)
		await db.insert(schema.courseIdeas).values(
			list.map((i) => ({
				title: i.title,
				goal: i.goal,
				level: levels.includes(String(i.level).toLowerCase()) ? String(i.level).toLowerCase() : 'beginner',
				days: Math.min(30, Math.max(3, Number(i.days) || 7)),
				rationale: i.rationale ?? '',
				prereqs: Array.isArray(i.prereqs) ? i.prereqs.filter((t) => typeof t === 'string' && t.trim()).slice(0, 5) : []
			}))
		);
	const dupes = (res.ideas ?? []).length - list.length;
	await ctx.log(`${list.length} course ideas added${dupes > 0 ? ` (${dupes} duplicates skipped)` : ''}`);
	return { count: list.length };
}

export async function writeReview(reviewId: number, ctx: Ctx) {
	const rv = await db.query.reviewWorkbooks.findFirst({ where: eq(schema.reviewWorkbooks.id, reviewId) });
	if (!rv) throw new Error('review not found');
	await db.update(schema.reviewWorkbooks).set({ status: 'generating' }).where(eq(schema.reviewWorkbooks.id, reviewId));
	const weak = await db.select().from(schema.concepts).where(inArray(schema.concepts.id, rv.concepts));
	const knownRows = await db
		.select({ id: schema.userConcepts.conceptId })
		.from(schema.userConcepts)
		.where(eq(schema.userConcepts.userId, rv.userId))
		.orderBy(desc(schema.userConcepts.strength))
		.limit(150);
	const msgs: Msg[] = [
		{ role: 'system', content: P.reviewSystem(rv.lang as P.LangCode) },
		{ role: 'user', content: P.reviewUser(weak, knownRows.map((r) => r.id)) }
	];
	await ctx.log(`Review workbook for ${weak.map((w) => w.id).join(', ')}`);
	let raw = await chatJSON(msgs, { label: 'review', jobId: ctx.jobId });
	let wb: Workbook | undefined;
	for (let attempt = 0; attempt <= MAX_REPAIRS; attempt++) {
		try {
			wb = plain(parse(Workbook, raw, 'review'));
		} catch (e) {
			if (!(e instanceof SchemaError)) throw e;
			msgs.push({ role: 'assistant', content: JSON.stringify(raw) }, { role: 'user', content: `Invalid format: ${e.message}. Return the complete corrected JSON.` });
			raw = await chatJSON(msgs, { label: 'review fix', jobId: ctx.jobId });
			continue;
		}
		const r = await verifyWorkbook(wb, (s) => void ctx.log(s));
		if (r.ok) break;
		if (attempt === MAX_REPAIRS) {
			await db.update(schema.reviewWorkbooks).set({ status: 'failed' }).where(eq(schema.reviewWorkbooks.id, reviewId));
			throw new Error('review workbook did not verify');
		}
		msgs.push({ role: 'assistant', content: JSON.stringify(raw) }, { role: 'user', content: P.repairUser(r.failures) });
		raw = await chatJSON(msgs, { label: 'review repair', jobId: ctx.jobId });
	}
	await db.update(schema.reviewWorkbooks).set({ status: 'ready', workbook: wb }).where(eq(schema.reviewWorkbooks.id, reviewId));
	await ctx.log('review ready ✓');
}

// ---------------------------------------------------------------------------
// Placement test bank: quiz items and hands-on tasks for one course, written
// from what its days really teach. Tasks are checked in the lab like
// exercises (repaired up to 2 times, then dropped), then translated.

const BANK_REPAIRS = 2;
export const BANK_MIN_QUIZZES = 4;

function plainBank(b: PlacementBank): PlacementBank {
	const prose = bankProseOf(b);
	for (const k of Object.keys(prose)) prose[k] = undash(prose[k]);
	return withBankProse(b, prose);
}

/** Moves the right answer to a random place, so it is not always A or B. */
function shuffleAnswers(b: PlacementBank): PlacementBank {
	for (const q of b.quizzes) {
		const right = q.options[q.answer];
		const opts = [...q.options];
		for (let i = opts.length - 1; i > 0; i--) {
			const j = Math.floor(Math.random() * (i + 1));
			[opts[i], opts[j]] = [opts[j], opts[i]];
		}
		q.options = opts;
		q.answer = opts.indexOf(right);
	}
	return b;
}

/** Unique ids, valid answers, at most 8 quizzes and 3 tasks. */
function tidyBank(b: PlacementBank): PlacementBank {
	const seen = new Set<string>();
	const uniq = <T extends { id: string }>(x: T) => {
		let id = x.id;
		for (let i = 2; seen.has(id); i++) id = `${x.id}-${i}`;
		seen.add(id);
		return { ...x, id };
	};
	return {
		quizzes: b.quizzes.filter((q) => q.options.length >= 2 && q.answer < q.options.length).map(uniq).slice(0, 8),
		tasks: b.tasks.map(uniq).slice(0, 3)
	};
}

/** A bank's tasks as a workbook, so verifyWorkbook can run them. */
const tasksWorkbook = (b: PlacementBank) =>
	({ day: 1, title: 'placement', summary: '', estimated_minutes: 10, concepts_introduced: [], concepts_reinforced: [], sections: b.tasks.map((t) => ({ ...t, type: 'exercise' })) }) as unknown as Workbook;

export async function writePlacementBank(courseId: number, ctx: Ctx) {
	const course = await db.query.courses.findFirst({ where: eq(schema.courses.id, courseId) });
	if (!course) throw new Error('course not found');
	const days = (await db.select().from(schema.courseDays).where(eq(schema.courseDays.courseId, courseId)).orderBy(asc(schema.courseDays.day))).filter(
		(d) => d.status === 'published' && d.workbook
	);
	if (!days.length) throw new Error('the course has no published days to test');
	const prev = await db.query.placementBanks.findFirst({ where: eq(schema.placementBanks.courseId, courseId) });
	const setBank = (v: Partial<typeof schema.placementBanks.$inferInsert>) =>
		db
			.insert(schema.placementBanks)
			.values({ courseId, ...v })
			.onConflictDoUpdate({ target: schema.placementBanks.courseId, set: { ...v, updatedAt: new Date() } });
	await setBank({ status: 'writing', error: null });

	const lang = course.primaryLang as P.LangCode;
	const title = course.title[lang as Lang] ?? course.title.en ?? course.title.ka ?? '';
	const known = await prereqConcepts(course.prereqCourseIds);
	// What each day really teaches: plan concepts plus the exercises' tasks.
	const dayText = days.map((d) => {
		const wb = ((d.workbook as Record<string, unknown>)[lang] ?? Object.values(d.workbook as Record<string, unknown>)[0]) as Workbook;
		const ex = exercisesOf(wb).map((e) => `  - exercise: ${e.task.replace(/\s+/g, ' ').slice(0, 260)}`);
		const qz = wb.sections.flatMap((s) => (s.type === 'quiz' ? [`  - quiz: ${s.question.replace(/\s+/g, ' ').slice(0, 160)}`] : []));
		return [
			`Day ${d.day}: ${wb.title}`,
			`  objectives: ${d.plan.objectives.join('; ')}`,
			`  new concepts: ${d.plan.concepts_introduced.map((c) => `${c.id} (${c.name}: ${c.description})`).join('; ')}`,
			...ex,
			...qz
		].join('\n');
	});
	await ctx.log(`Placement test for "${title}" (${days.length} days, in ${P.langName(lang)})`);
	const msgs: Msg[] = [
		{ role: 'system', content: P.placementSystem(lang) },
		{ role: 'user', content: P.placementUser({ title, summary: course.summary[lang as Lang] ?? course.summary.en ?? '', known, days: dayText }) }
	];
	let raw = await chatJSON(msgs, { label: 'placement', jobId: ctx.jobId });
	let bank: PlacementBank | undefined;
	let failing = new Set<string>();
	for (let attempt = 0, fixes = 0; attempt <= BANK_REPAIRS; ) {
		try {
			bank = tidyBank(parse(PlacementBank, raw, 'placement'));
		} catch (e) {
			if (!(e instanceof SchemaError) || fixes++ >= 2) throw e;
			await ctx.log(`  format problem, asking for a fix: ${e.message}`);
			msgs.push({ role: 'assistant', content: JSON.stringify(raw) }, { role: 'user', content: `Your JSON does not match the required format: ${e.message}. Return the complete corrected JSON.` });
			raw = await chatJSON(msgs, { label: 'placement fix', jobId: ctx.jobId });
			continue;
		}
		bank = plainBank(bank);
		if (!bank.tasks.length) break;
		await ctx.log(`  checking ${bank.tasks.length} task(s) in the lab (attempt ${attempt + 1})…`);
		const r = await verifyWorkbook(tasksWorkbook(bank), (s) => void ctx.log(s));
		failing = new Set(r.failures.map((f) => f.id));
		if (r.ok || attempt === BANK_REPAIRS) break;
		await ctx.log(`  ${r.failures.length} task(s) failing, asking the AI to repair`);
		msgs.push({ role: 'assistant', content: JSON.stringify(raw) }, { role: 'user', content: P.placementRepairUser(r.failures) });
		raw = await chatJSON(msgs, { label: 'placement repair', jobId: ctx.jobId });
		attempt++;
	}
	if (!bank) throw new Error('no valid placement test');
	if (failing.size) {
		await ctx.log(`  dropping ${failing.size} task(s) that still fail: ${[...failing].join(', ')}`);
		bank.tasks = bank.tasks.filter((t) => !failing.has(t.id));
	}
	bank = shuffleAnswers(bank);
	if (bank.quizzes.length < BANK_MIN_QUIZZES) {
		const msg = `only ${bank.quizzes.length} quiz items (need ${BANK_MIN_QUIZZES})`;
		await setBank({ status: 'failed', error: msg });
		throw new Error(msg);
	}

	const items: Record<string, PlacementBank> = { [lang]: bank };
	if (course.settings.translate) {
		const to: P.LangCode = lang === 'en' ? 'ka' : 'en';
		await ctx.log(`  translating to ${P.langName(to)}…`);
		const glossary = await db.select().from(schema.glossary);
		const prose = bankProseOf(bank);
		const out = await chatJSON<Record<string, string>>(
			[
				{ role: 'system', content: P.translateSystem(lang, to, glossary) },
				{ role: 'user', content: JSON.stringify(prose) }
			],
			{ label: 'translate placement', jobId: ctx.jobId }
		);
		const missing = Object.keys(prose).filter((k) => typeof out[k] !== 'string');
		if (missing.length) await ctx.log(`  ${missing.length} strings left untranslated`);
		items[to] = plainBank(withBankProse(bank, out));
	}
	await setBank({ status: 'ready', items, version: (prev?.version ?? 0) + 1, error: null });
	await ctx.log(`Placement test ready ✓ ${bank.quizzes.length} quiz items, ${bank.tasks.length} task(s)`);
	return { quizzes: bank.quizzes.length, tasks: bank.tasks.length };
}
