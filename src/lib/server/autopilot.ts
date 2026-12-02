// The autopilot: creates, plans, writes and publishes courses on its own, on
// a schedule, within a daily AI budget. Each tick reads a snapshot of the
// database, asks the pure decide() for the next actions and runs them. The
// heavy work (planning, writing, verifying) stays in the job queue.
//
// Safe to restart: all state lives in Postgres. Only one tick runs at a time
// (a transaction-level advisory lock), even with several app instances.
import { and, asc, desc, eq, gt, inArray, sql as dsql } from 'drizzle-orm';
import { env } from '$env/dynamic/private';
import { db, schema, sql } from './db';
import { enqueue } from './jobs';
import { uniqueSlug } from './admin';
import { VERIFY_VERSION } from './ai/verify';
import { decide, isUnfinished, normalizeSettings, type Action, type AutopilotSettings, type CourseSnap, type Snapshot } from './autopilot-core';

export { DEFAULTS, type AutopilotSettings } from './autopilot-core';

const SETTINGS_KEY = 'autopilot';
const STATE_KEY = 'autopilot_state';
const LOCK_ID = 7_243_001;
const CHECK_EVERY_MS = 60_000;
const BY = 'autopilot';

type State = { lastTickAt?: string; lastResult?: string };

const forcedOn = () => env.AUTOPILOT === '1';

async function getKey<T>(key: string): Promise<T | undefined> {
	const row = await db.query.settings.findFirst({ where: eq(schema.settings.key, key) });
	return row?.value as T | undefined;
}
async function setKey(key: string, value: unknown) {
	await db
		.insert(schema.settings)
		.values({ key, value })
		.onConflictDoUpdate({ target: schema.settings.key, set: { value, updatedAt: new Date() } });
}

/** The saved settings with defaults filled in (without the AUTOPILOT env override). */
export async function getSettings(): Promise<AutopilotSettings> {
	return normalizeSettings(await getKey(SETTINGS_KEY));
}

export async function saveSettings(patch: Partial<AutopilotSettings>) {
	const next = normalizeSettings({ ...(await getSettings()), ...patch });
	await setKey(SETTINGS_KEY, next);
	return next;
}

async function effectiveSettings() {
	const s = await getSettings();
	return forcedOn() ? { ...s, enabled: true } : s;
}

export async function spentLast24h() {
	const [r] = await db
		.select({ v: dsql<number>`coalesce(sum(${schema.aiCalls.costUsd}),0)::float` })
		.from(schema.aiCalls)
		.where(gt(schema.aiCalls.createdAt, dsql`now() - interval '24 hours'`));
	return r.v;
}

/** Writes an activity line. A "wait" line equal to the newest line only bumps its count and time. */
async function log(kind: string, message: string, courseId?: number) {
	if (kind === 'wait') {
		const [last] = await db.select().from(schema.autopilotLog).orderBy(desc(schema.autopilotLog.id)).limit(1);
		if (last && last.kind === 'wait' && last.message === message) {
			await db
				.update(schema.autopilotLog)
				.set({ count: last.count + 1, at: new Date() })
				.where(eq(schema.autopilotLog.id, last.id));
			return;
		}
	}
	await db.insert(schema.autopilotLog).values({ kind, message, courseId });
}

async function snapshot(force: boolean): Promise<Snapshot> {
	const courses = await db.select().from(schema.courses).orderBy(asc(schema.courses.createdAt), asc(schema.courses.id));
	const days = await db
		.select({
			id: schema.courseDays.id,
			courseId: schema.courseDays.courseId,
			day: schema.courseDays.day,
			status: schema.courseDays.status,
			autoRetries: schema.courseDays.autoRetries,
			stale: dsql<boolean>`${schema.courseDays.workbook} is not null and ${schema.courseDays.verifiedWith} < ${VERIFY_VERSION}`,
			flagged: dsql<boolean>`coalesce((${schema.courseDays.verification}->>'recheck')::boolean, false)`
		})
		.from(schema.courseDays);
	const counts = await db
		.select({ courseId: schema.autopilotLog.courseId, kind: schema.autopilotLog.kind, n: dsql<number>`count(*)::int` })
		.from(schema.autopilotLog)
		.where(inArray(schema.autopilotLog.kind, ['plan', 'publish', 'placement']))
		.groupBy(schema.autopilotLog.courseId, schema.autopilotLog.kind);
	const count = (courseId: number, kind: string) => counts.find((c) => c.courseId === courseId && c.kind === kind)?.n ?? 0;
	const [{ busy }] = await db.select({ busy: dsql<number>`count(*)::int` }).from(schema.jobs).where(inArray(schema.jobs.status, ['queued', 'running']));
	const [{ suggests }] = await db
		.select({ suggests: dsql<number>`count(*)::int` })
		.from(schema.jobs)
		.where(and(eq(schema.jobs.type, 'suggest_courses'), gt(schema.jobs.createdAt, dsql`now() - interval '24 hours'`)));
	const [{ recheckFails }] = await db
		.select({ recheckFails: dsql<number>`count(*)::int` })
		.from(schema.jobs)
		.where(and(eq(schema.jobs.type, 'recheck_days'), eq(schema.jobs.status, 'failed'), gt(schema.jobs.createdAt, dsql`now() - interval '24 hours'`)));
	const ideas = await db.select().from(schema.courseIdeas).where(eq(schema.courseIdeas.used, false)).orderBy(asc(schema.courseIdeas.id));
	const banks = await db.select({ courseId: schema.placementBanks.courseId, status: schema.placementBanks.status }).from(schema.placementBanks);
	return {
		settings: await effectiveSettings(),
		force,
		spent24h: await spentLast24h(),
		busyJobs: busy,
		suggests24h: suggests,
		recheckFails24h: recheckFails,
		courses: courses.map(
			(c): CourseSnap => ({
				id: c.id,
				titles: [c.title.en, c.title.ka].filter((t): t is string => !!t),
				status: c.status,
				published: c.published,
				planAttempts: count(c.id, 'plan'),
				autoPublished: count(c.id, 'publish') > 0,
				days: days.filter((d) => d.courseId === c.id),
				bank: banks.find((b) => b.courseId === c.id)?.status ?? 'none',
				bankAttempts: count(c.id, 'placement')
			})
		),
		ideas: ideas.map((i) => ({ id: i.id, title: i.title, goal: i.goal, level: i.level, days: i.days, prereqs: i.prereqs ?? [] }))
	};
}

/** A regeneration note for a day that failed the lab check, from its verifier report. */
function retryNote(verification: unknown) {
	const failures = ((verification as { failures?: { id: string; phase: string; problem: string }[] } | null)?.failures ?? []).slice(0, 6);
	const list = failures.map((f) => `${f.id} (${f.phase}): ${f.problem}`).join('; ');
	return `Autopilot retry. The last version failed the lab check${list ? `: ${list}` : ''}. Keep exercises simple. Each check must fail right after setup and pass after the solution.`;
}

async function run(a: Action, settings: AutopilotSettings): Promise<string> {
	switch (a.kind) {
		case 'wait':
			await log('wait', a.reason);
			return a.reason;
		case 'publish': {
			await db.update(schema.courses).set({ published: true }).where(eq(schema.courses.id, a.courseId));
			const m = `Published "${a.title}" (it has a ready day)`;
			await log('publish', m, a.courseId);
			return m;
		}
		case 'plan': {
			await enqueue('plan_course', { courseId: a.courseId, autopilot: true }, BY);
			const m = `Planning "${a.title}" (attempt ${a.attempt})`;
			await log('plan', m, a.courseId);
			return m;
		}
		case 'generate': {
			if (a.approve) await db.update(schema.courses).set({ status: 'approved' }).where(eq(schema.courses.id, a.courseId));
			if (a.retryDayIds.length) {
				const retry = await db.select().from(schema.courseDays).where(inArray(schema.courseDays.id, a.retryDayIds));
				for (const d of retry)
					await db
						.update(schema.courseDays)
						.set({ autoRetries: d.autoRetries + 1, note: d.status === 'needs_review' ? retryNote(d.verification) : d.note })
						.where(eq(schema.courseDays.id, d.id));
			}
			// Live days flagged by the re-check stay published while they are rewritten.
			await db
				.update(schema.courseDays)
				.set({ status: 'queued' })
				.where(and(inArray(schema.courseDays.id, a.dayIds), dsql`${schema.courseDays.status} <> 'published'`));
			await enqueue('generate_course', { courseId: a.courseId, dayIds: a.dayIds, autopilot: true }, BY);
			const parts = [a.approve ? 'Approved and writing' : 'Writing', `${a.dayIds.length} day${a.dayIds.length === 1 ? '' : 's'} of "${a.title}"`];
			if (a.retryDayIds.length) parts.push(`(${a.retryDayIds.length} retried)`);
			const m = parts.join(' ');
			await log(a.retryDayIds.length ? 'retry' : 'generate', m, a.courseId);
			return m;
		}
		case 'create': {
			const [course] = await db
				.insert(schema.courses)
				.values({
					slug: await uniqueSlug(a.title),
					title: { [settings.primaryLang]: a.title },
					brief: { goal: a.goal, level: a.level, days: a.days, notes: '' },
					primaryLang: settings.primaryLang,
					prereqCourseIds: a.prereqIds,
					settings: { release: settings.release, translate: settings.translate }
				})
				.returning();
			await db.update(schema.courseIdeas).set({ used: true }).where(eq(schema.courseIdeas.id, a.ideaId));
			const m = `Created course "${a.title}" (${a.level}, ${a.days} days${a.prereqIds.length ? `, ${a.prereqIds.length} prerequisite${a.prereqIds.length === 1 ? '' : 's'}` : ''})`;
			await log('create', m, course.id);
			await run({ kind: 'plan', courseId: course.id, title: a.title, attempt: 1 }, settings);
			return m;
		}
		case 'dismiss_idea': {
			await db.update(schema.courseIdeas).set({ used: true }).where(eq(schema.courseIdeas.id, a.ideaId));
			const m = `Skipped idea "${a.title}": ${a.reason}`;
			await log('dismiss', m);
			return m;
		}
		case 'placement_bank': {
			await db
				.insert(schema.placementBanks)
				.values({ courseId: a.courseId, status: 'queued' })
				.onConflictDoUpdate({ target: schema.placementBanks.courseId, set: { status: 'queued', updatedAt: new Date() } });
			await enqueue('placement_bank', { courseId: a.courseId, autopilot: true }, BY);
			const m = `Writing the placement test for "${a.title}" (attempt ${a.attempt})`;
			await log('placement', m, a.courseId);
			return m;
		}
		case 'recheck': {
			await enqueue('recheck_days', { autopilot: true }, BY);
			const m = `Re-checking ${a.days} published day${a.days === 1 ? '' : 's'} with the new lab rules`;
			await log('recheck', m);
			return m;
		}
		case 'suggest': {
			await enqueue('suggest_courses', { autopilot: true }, BY);
			const m = 'Asking the AI for new course ideas';
			await log('suggest', m);
			return m;
		}
	}
}

let ticking = false;

/**
 * One tick. Scheduled ticks run only when due; "Run now" (force) runs even when
 * the autopilot is off. Returns what it did, or why it did nothing.
 */
export async function runTick({ force = false }: { force?: boolean } = {}): Promise<string[]> {
	if (ticking) return ['A tick is already running'];
	ticking = true;
	try {
		return await sql.begin(async (tx) => {
			const [{ ok }] = await tx<{ ok: boolean }[]>`select pg_try_advisory_xact_lock(${LOCK_ID}) as ok`;
			if (!ok) return ['A tick is already running'];
			const settings = await effectiveSettings();
			const state = (await getKey<State>(STATE_KEY)) ?? {};
			if (!force) {
				if (!settings.enabled) return ['Autopilot is off'];
				const last = state.lastTickAt ? Date.parse(state.lastTickAt) : 0;
				if (Date.now() - last < settings.tickMinutes * 60_000 - 5_000) return ['Not due yet'];
			}
			await setKey(STATE_KEY, { ...state, lastTickAt: new Date().toISOString() });
			const actions = decide(await snapshot(force));
			const done: string[] = [];
			for (const a of actions) {
				try {
					done.push(await run(a, settings));
				} catch (e) {
					const m = `Error on ${a.kind}: ${(e as Error)?.message ?? e}`;
					console.error('autopilot:', e);
					await log('error', m.slice(0, 1000));
					done.push(m);
				}
			}
			await setKey(STATE_KEY, { ...state, lastTickAt: new Date().toISOString(), lastResult: done.join(' | ').slice(0, 500) });
			return done;
		});
	} catch (e) {
		console.error('autopilot tick:', e);
		return [`Tick failed: ${(e as Error)?.message ?? e}`];
	} finally {
		ticking = false;
	}
}

let timer: ReturnType<typeof setInterval> | undefined;

/** Checks once a minute whether a tick is due. Started from hooks.server.ts init. */
export function startAutopilot() {
	if (timer) return;
	timer = setInterval(() => void runTick(), CHECK_EVERY_MS);
}

export async function autopilotStatus() {
	const saved = await getSettings();
	const enabled = forcedOn() || saved.enabled;
	const state = (await getKey<State>(STATE_KEY)) ?? {};
	const last = state.lastTickAt ? Date.parse(state.lastTickAt) : undefined;
	const [c] = await db
		.select({
			courses: dsql<number>`count(*)::int`,
			published: dsql<number>`count(*) filter (where ${schema.courses.published})::int`
		})
		.from(schema.courses);
	const [{ ideas }] = await db.select({ ideas: dsql<number>`count(*)::int` }).from(schema.courseIdeas).where(eq(schema.courseIdeas.used, false));
	const [{ busy }] = await db.select({ busy: dsql<number>`count(*)::int` }).from(schema.jobs).where(inArray(schema.jobs.status, ['queued', 'running']));
	const [{ days }] = await db.select({ days: dsql<number>`count(*)::int` }).from(schema.courseDays).where(eq(schema.courseDays.status, 'published'));
	const snap = await snapshot(false);
	const log = await db.select().from(schema.autopilotLog).orderBy(desc(schema.autopilotLog.id)).limit(25);
	return {
		enabled,
		forcedByEnv: forcedOn(),
		settings: saved,
		spent24h: snap.spent24h,
		lastTickAt: state.lastTickAt ?? null,
		lastResult: state.lastResult ?? null,
		nextTickAt: enabled ? new Date(Math.max(Date.now(), (last ?? 0) + saved.tickMinutes * 60_000)).toISOString() : null,
		counts: { courses: c.courses, published: c.published, active: snap.courses.filter(isUnfinished).length, ideas, busyJobs: busy, publishedDays: days },
		log: log.map((l) => ({ id: l.id, at: l.at.toISOString(), kind: l.kind, message: l.message, count: l.count, courseId: l.courseId }))
	};
}

export type AutopilotStatus = Awaited<ReturnType<typeof autopilotStatus>>;
