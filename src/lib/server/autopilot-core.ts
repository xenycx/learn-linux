// The autopilot's brain: a pure function from a snapshot of the database to
// the next actions. No imports with side effects, so tests run it with plain
// `node --test` (Node strips the types).

export type Release = 'all' | 'on_complete' | 'daily';

export type AutopilotSettings = {
	enabled: boolean;
	dailyBudgetUsd: number;
	tickMinutes: number;
	maxCourses: number;
	minDays: number;
	maxDays: number;
	primaryLang: 'en' | 'ka';
	translate: boolean;
	release: Release;
	autoPublish: boolean;
};

export const DEFAULTS: AutopilotSettings = {
	enabled: false,
	dailyBudgetUsd: 1,
	tickMinutes: 10,
	maxCourses: 50,
	minDays: 5,
	maxDays: 12,
	primaryLang: 'en',
	translate: true,
	release: 'all',
	autoPublish: true
};

/** Rough cost of each step in USD, used to check the budget before an enqueue. */
export const COST = { plan: 0.02, day: 0.05, suggest: 0.02, bank: 0.03 };
export const MAX_PLAN_ATTEMPTS = 2;
export const MAX_DAY_RETRIES = 1;
export const MAX_SUGGESTS_PER_DAY = 8;
export const MIN_IDEAS = 3;
export const MAX_BANK_ATTEMPTS = 2;
/** Failed recheck_days jobs in 24 h before the autopilot stops starting new ones. */
export const MAX_RECHECK_FAILS_PER_DAY = 3;

const num = (v: unknown, d: number, lo: number, hi: number) => {
	const n = Number(v);
	return Number.isFinite(n) ? Math.min(hi, Math.max(lo, n)) : d;
};

/** Fills in defaults and clamps every field to a sane range. */
export function normalizeSettings(raw: unknown): AutopilotSettings {
	const r = (raw && typeof raw === 'object' ? raw : {}) as Record<string, unknown>;
	const minDays = Math.round(num(r.minDays, DEFAULTS.minDays, 1, 60));
	return {
		enabled: typeof r.enabled === 'boolean' ? r.enabled : DEFAULTS.enabled,
		dailyBudgetUsd: num(r.dailyBudgetUsd, DEFAULTS.dailyBudgetUsd, 0, 1000),
		tickMinutes: Math.round(num(r.tickMinutes, DEFAULTS.tickMinutes, 1, 24 * 60)),
		maxCourses: Math.round(num(r.maxCourses, DEFAULTS.maxCourses, 0, 10000)),
		minDays,
		maxDays: Math.round(num(r.maxDays, DEFAULTS.maxDays, minDays, 60)),
		primaryLang: r.primaryLang === 'ka' ? 'ka' : 'en',
		translate: typeof r.translate === 'boolean' ? r.translate : DEFAULTS.translate,
		release: r.release === 'on_complete' || r.release === 'daily' ? r.release : 'all',
		autoPublish: typeof r.autoPublish === 'boolean' ? r.autoPublish : DEFAULTS.autoPublish
	};
}

export type DayStatus = 'planned' | 'queued' | 'generating' | 'verifying' | 'translating' | 'needs_review' | 'published' | 'failed';
export type DaySnap = {
	id: number;
	day: number;
	status: DayStatus;
	autoRetries: number;
	stale?: boolean; // published, but last checked with an older VERIFY_VERSION
	flagged?: boolean; // published, but failed the re-check: still live, waiting for a rewrite
};
export type CourseSnap = {
	id: number;
	titles: string[]; // the title in every language it has
	status: 'draft' | 'planning' | 'planned' | 'approved';
	published: boolean;
	planAttempts: number; // plan_course jobs the autopilot started
	autoPublished: boolean; // the autopilot published it once already
	days: DaySnap[];
	bank: 'none' | 'queued' | 'writing' | 'ready' | 'failed'; // its placement test
	bankAttempts: number; // placement_bank jobs the autopilot started
};
export type IdeaSnap = { id: number; title: string; goal: string; level: string; days: number; prereqs: string[] };
export type Snapshot = {
	settings: AutopilotSettings;
	force: boolean; // "Run now": one tick even when the autopilot is off
	spent24h: number;
	busyJobs: number; // jobs queued or running
	suggests24h: number;
	recheckFails24h?: number; // recheck_days jobs that failed in 24 h
	courses: CourseSnap[]; // oldest first
	ideas: IdeaSnap[]; // unused ideas, oldest first
};

export type Action =
	| { kind: 'publish'; courseId: number; title: string }
	| { kind: 'plan'; courseId: number; title: string; attempt: number }
	| { kind: 'generate'; courseId: number; title: string; approve: boolean; dayIds: number[]; retryDayIds: number[] }
	| { kind: 'create'; ideaId: number; title: string; goal: string; level: string; days: number; prereqIds: number[] }
	| { kind: 'dismiss_idea'; ideaId: number; title: string; reason: string }
	| { kind: 'suggest' }
	| { kind: 'placement_bank'; courseId: number; title: string; attempt: number }
	| { kind: 'recheck'; days: number }
	| { kind: 'wait'; reason: string };

export const normTitle = (s: string) =>
	s
		.toLowerCase()
		.normalize('NFKD')
		.replace(/[^\p{L}\p{N}]+/gu, ' ')
		.trim();

const LEVEL_RANK: Record<string, number> = { beginner: 0, intermediate: 1, advanced: 2 };
const levelRank = (l: string) => LEVEL_RANK[l.toLowerCase()] ?? 1;
const money = (n: number) => `$${n.toFixed(2)}`;

/** A day the AI should write again: it failed, needs review, or a live day failed the re-check. */
export const isRetry = (d: DaySnap) => d.status === 'failed' || d.status === 'needs_review' || (d.status === 'published' && !!d.flagged);

/** Days the autopilot should (re)write next, in order. Empty when the course is done. */
export function pendingDays(c: CourseSnap): DaySnap[] {
	return [...c.days].sort((a, b) => a.day - b.day).filter((d) => d.status === 'planned' || d.status === 'queued' || (isRetry(d) && d.autoRetries < MAX_DAY_RETRIES));
}

/** A course still needs work from the autopilot (and it has not given up on it). */
export function isUnfinished(c: CourseSnap): boolean {
	if (c.status === 'draft' || c.status === 'planning' || c.days.length === 0) return c.planAttempts < MAX_PLAN_ATTEMPTS;
	return pendingDays(c).length > 0;
}

/** A published, finished course that has no placement test yet (and the autopilot has not given up on it). */
export function needsBank(c: CourseSnap): boolean {
	if (!c.published || isUnfinished(c) || !c.days.some((d) => d.status === 'published')) return false;
	if (c.bank === 'ready' || c.bank === 'queued' || c.bank === 'writing') return false;
	return c.bankAttempts < MAX_BANK_ATTEMPTS;
}

export function decide(s: Snapshot): Action[] {
	const st = s.settings;
	if (!st.enabled && !s.force) return [{ kind: 'wait', reason: 'Autopilot is off' }];
	const out: Action[] = [];

	// Publishing is free, so it happens even when the queue is busy or the budget is spent.
	// Only once per course: if an admin unpublishes it later, it stays hidden.
	if (st.autoPublish)
		for (const c of s.courses)
			if (!c.published && !c.autoPublished && c.days.some((d) => d.status === 'published')) out.push({ kind: 'publish', courseId: c.id, title: c.titles[0] ?? `#${c.id}` });

	if (s.busyJobs > 0) return [...out, { kind: 'wait', reason: `Queue busy (${s.busyJobs} job${s.busyJobs === 1 ? '' : 's'}), waiting` }];

	// 0. Re-check published days written under older verifier rules. VM only, no
	// AI, so no budget. The free queue (checked above) means at most one at a time.
	const stale = s.courses.reduce((n, c) => n + c.days.filter((d) => d.status === 'published' && d.stale).length, 0);
	if (stale > 0 && (s.recheckFails24h ?? 0) < MAX_RECHECK_FAILS_PER_DAY) return [...out, { kind: 'recheck', days: stale }];

	let left = st.dailyBudgetUsd - s.spent24h;
	const budgetWait = (): Action => ({ kind: 'wait', reason: `Budget reached (${money(s.spent24h)} of ${money(st.dailyBudgetUsd)} in 24 h), waiting` });

	// 1. Continue the oldest unfinished course.
	for (const c of s.courses) {
		if (!isUnfinished(c)) continue;
		const title = c.titles[0] ?? `#${c.id}`;
		if (c.status === 'draft' || c.status === 'planning' || c.days.length === 0) {
			if (left < COST.plan) return [...out, budgetWait()];
			return [...out, { kind: 'plan', courseId: c.id, title, attempt: c.planAttempts + 1 }];
		}
		if (left < COST.day) return [...out, budgetWait()];
		// Only as many days as the budget allows, so one job can not overspend much.
		const chunk = pendingDays(c).slice(0, Math.max(1, Math.floor(left / COST.day)));
		return [
			...out,
			{
				kind: 'generate',
				courseId: c.id,
				title,
				approve: c.status !== 'approved',
				dayIds: chunk.map((d) => d.id),
				retryDayIds: chunk.filter(isRetry).map((d) => d.id)
			}
		];
	}

	// 2. No active course: start a new one from an idea.
	if (s.courses.length >= st.maxCourses) out.push({ kind: 'wait', reason: `Reached ${st.maxCourses} courses, not creating more` });
	else {
		const byTitle = new Map<string, number>();
		for (const c of s.courses) for (const t of c.titles) byTitle.set(normTitle(t), c.id);
		const fresh: IdeaSnap[] = [];
		for (const i of s.ideas) {
			if (byTitle.has(normTitle(i.title))) out.push({ kind: 'dismiss_idea', ideaId: i.id, title: i.title, reason: 'a course with this title exists' });
			else fresh.push(i);
		}
		const prereqIds = (i: IdeaSnap) => i.prereqs.map((t) => byTitle.get(normTitle(t)));
		const ready = (i: IdeaSnap) => prereqIds(i).every((id) => id !== undefined);
		// Build the catalog as a path: only ideas whose prerequisite courses all
		// exist can start. An empty catalog starts with a beginner course that
		// needs nothing. Then beginner before advanced, then oldest.
		const startable = (i: IdeaSnap) =>
			ready(i) && (s.courses.length > 0 || (i.prereqs.length === 0 && levelRank(i.level) === 0));
		const ranked = fresh.filter(startable).sort((a, b) => levelRank(a.level) - levelRank(b.level) || a.prereqs.length - b.prereqs.length || a.id - b.id);
		const pick = ranked[0];
		if (pick) {
			if (left < COST.plan) return [...out, budgetWait()];
			out.push({
				kind: 'create',
				ideaId: pick.id,
				title: pick.title,
				goal: pick.goal,
				level: pick.level,
				days: Math.min(st.maxDays, Math.max(st.minDays, Math.round(pick.days) || st.minDays)),
				prereqIds: [...new Set(prereqIds(pick).filter((id): id is number => id !== undefined))]
			});
			left -= COST.plan;
		}

		// 3. Keep a few ideas in stock.
		// Count only ideas that can start soon; blocked ones do not keep the path moving.
		if (ranked.length - (pick ? 1 : 0) < MIN_IDEAS) {
			if (s.suggests24h >= MAX_SUGGESTS_PER_DAY) {
				if (!pick) out.push({ kind: 'wait', reason: `No course ideas left and ${MAX_SUGGESTS_PER_DAY} suggestion runs in 24 h, waiting` });
			} else if (left >= COST.suggest) out.push({ kind: 'suggest' });
			else if (!pick) out.push(budgetWait());
		}
	}
	// 4. Low priority: a placement test for one published course that has none.
	// Free queue only (checked above), and only with budget left after the rest.
	if (out.some((a) => a.kind === 'suggest')) left -= COST.suggest;
	const bankFor = s.courses.find(needsBank);
	if (bankFor) {
		if (left >= COST.bank) out.push({ kind: 'placement_bank', courseId: bankFor.id, title: bankFor.titles[0] ?? `#${bankFor.id}`, attempt: bankFor.bankAttempts + 1 });
		else if (!out.some((a) => a.kind === 'create' || a.kind === 'suggest' || a.kind === 'wait')) out.push(budgetWait());
	}
	if (!out.some((a) => a.kind !== 'publish' && a.kind !== 'dismiss_idea')) out.push({ kind: 'wait', reason: 'Nothing to do' });
	return out;
}
