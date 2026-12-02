// Unit tests for the autopilot decision logic. Run: npm test (node --test tests/)
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { decide, normalizeSettings, needsBank, DEFAULTS, COST, MAX_SUGGESTS_PER_DAY, MAX_BANK_ATTEMPTS, MAX_RECHECK_FAILS_PER_DAY, pendingDays } from '../src/lib/server/autopilot-core.ts';

const on = { ...DEFAULTS, enabled: true };
const snap = (o = {}) => ({ settings: on, force: false, spent24h: 0, busyJobs: 0, suggests24h: 0, courses: [], ideas: [], ...o });
const course = (o = {}) => ({ id: 1, titles: ['Shell basics'], status: 'approved', published: false, planAttempts: 0, autoPublished: false, days: [], bank: 'ready', bankAttempts: 0, ...o });
const day = (id, status, o = {}) => ({ id, day: id, status, autoRetries: 0, ...o });
const idea = (id, o = {}) => ({ id, title: `Idea ${id}`, goal: 'g', level: 'beginner', days: 7, prereqs: [], ...o });
const kinds = (a) => a.map((x) => x.kind);

test('off: does nothing, unless forced', () => {
	assert.deepEqual(kinds(decide(snap({ settings: DEFAULTS }))), ['wait']);
	assert.equal(decide(snap({ settings: DEFAULTS, force: true }))[0].kind, 'suggest');
});

test('busy queue: waits, but still publishes', () => {
	const a = decide(snap({ busyJobs: 2, courses: [course({ days: [day(1, 'published'), day(2, 'generating')] })] }));
	assert.deepEqual(kinds(a), ['publish', 'wait']);
	assert.match(a[1].reason, /busy/);
});

test('publishes once only, and only with autoPublish', () => {
	const c = course({ days: [day(1, 'published')] });
	assert.deepEqual(kinds(decide(snap({ busyJobs: 1, courses: [{ ...c, autoPublished: true }] }))), ['wait']);
	assert.deepEqual(kinds(decide(snap({ busyJobs: 1, settings: { ...on, autoPublish: false }, courses: [c] }))), ['wait']);
	assert.deepEqual(kinds(decide(snap({ busyJobs: 1, courses: [course({ days: [day(1, 'needs_review')] })] }))), ['wait']);
});

test('draft course gets planned; gives up after 2 attempts', () => {
	assert.equal(decide(snap({ courses: [course({ status: 'draft' })] }))[0].kind, 'plan');
	const a = decide(snap({ courses: [course({ status: 'draft', planAttempts: 2 })], ideas: [idea(1), idea(2), idea(3), idea(4)] }));
	assert.deepEqual(kinds(a), ['create']);
});

test('planned course gets approved and written, in day order', () => {
	const [a] = decide(snap({ courses: [course({ status: 'planned', days: [day(3, 'planned'), day(1, 'planned'), day(2, 'planned')] })] }));
	assert.equal(a.kind, 'generate');
	assert.equal(a.approve, true);
	assert.deepEqual(a.dayIds, [1, 2, 3]);
	assert.deepEqual(a.retryDayIds, []);
});

test('failed and needs_review days are retried once, then skipped', () => {
	const c = course({ published: true, autoPublished: true, days: [day(1, 'published'), day(2, 'needs_review'), day(3, 'failed'), day(4, 'planned')] });
	const [a] = decide(snap({ courses: [c] }));
	assert.deepEqual(a.dayIds, [2, 3, 4]);
	assert.deepEqual(a.retryDayIds, [2, 3]);
	assert.equal(a.approve, false);
	const retried = course({ published: true, autoPublished: true, days: [day(1, 'published'), day(2, 'needs_review', { autoRetries: 1 }), day(3, 'failed', { autoRetries: 1 })] });
	const b = decide(snap({ courses: [retried], ideas: [idea(1), idea(2), idea(3), idea(4)] }));
	assert.deepEqual(kinds(b), ['create'], 'the course is finished, so a new one starts');
});

test('oldest unfinished course goes first', () => {
	const a = decide(snap({ courses: [course({ id: 1, days: [day(1, 'published')], published: true }), course({ id: 2, status: 'draft' }), course({ id: 3, status: 'draft' })] }));
	assert.equal(a[0].kind, 'plan');
	assert.equal(a[0].courseId, 2);
});

test('budget: waits when spent, and limits the days per job', () => {
	const c = course({ status: 'planned', days: [1, 2, 3, 4, 5, 6].map((i) => day(i, 'planned')) });
	const s = { ...on, dailyBudgetUsd: 1 };
	assert.match(decide(snap({ settings: s, spent24h: 0.98, courses: [c] }))[0].reason, /Budget reached/);
	const [a] = decide(snap({ settings: s, spent24h: 1 - COST.day - 0.001, courses: [c] }));
	assert.equal(a.dayIds.length, 1);
	const [b] = decide(snap({ settings: s, spent24h: 0.85, courses: [c] }));
	assert.equal(b.dayIds.length, 3);
	assert.match(decide(snap({ settings: { ...on, dailyBudgetUsd: 0.05 }, spent24h: 0.09 }))[0].reason, /Budget reached/);
	assert.match(decide(snap({ settings: s, spent24h: 0.99, ideas: [idea(1), idea(2), idea(3)] }))[0].reason, /Budget reached/);
});

test('new course: beginner first, prerequisites mapped, days clamped', () => {
	const courses = [course({ id: 7, titles: ['Shell Basics', 'შელის საფუძვლები'], published: true, days: [day(1, 'published')] })];
	const ideas = [
		idea(1, { level: 'advanced', title: 'Awk deep dive', prereqs: ['shell basics'] }),
		idea(2, { level: 'intermediate', title: 'Text tools', prereqs: ['Shell basics!'], days: 30 }),
		idea(3, { level: 'beginner', title: 'Needs missing', prereqs: ['Nope course'] }),
		idea(4, { level: 'beginner', title: 'Files', days: 2 })
	];
	const [a] = decide(snap({ courses, ideas }));
	assert.equal(a.kind, 'create');
	assert.equal(a.ideaId, 4, 'ready + beginner first');
	assert.equal(a.days, DEFAULTS.minDays);
	const [b] = decide(snap({ courses, ideas: ideas.filter((i) => i.id !== 4 && i.id !== 3) }));
	assert.equal(b.ideaId, 2);
	assert.deepEqual(b.prereqIds, [7]);
	assert.equal(b.days, DEFAULTS.maxDays);
});

test('ideas that duplicate a course title are dismissed', () => {
	const courses = [course({ titles: ['Shell basics'], days: [day(1, 'published')], published: true, autoPublished: true })];
	const a = decide(snap({ courses, ideas: [idea(1, { title: 'shell  BASICS' }), idea(2), idea(3), idea(4), idea(5)] }));
	assert.deepEqual(kinds(a), ['dismiss_idea', 'create']);
	assert.equal(a[1].ideaId, 2);
});

test('suggests when fewer than 3 ideas, capped per day', () => {
	assert.deepEqual(kinds(decide(snap())), ['suggest']);
	assert.deepEqual(kinds(decide(snap({ ideas: [idea(1)] }))), ['create', 'suggest']);
	assert.deepEqual(kinds(decide(snap({ ideas: [idea(1), idea(2), idea(3), idea(4)] }))), ['create']);
	assert.deepEqual(kinds(decide(snap({ suggests24h: MAX_SUGGESTS_PER_DAY }))), ['wait']);
});

test('max courses stops creation', () => {
	const courses = [course({ id: 1, days: [day(1, 'published')], published: true, autoPublished: true })];
	const a = decide(snap({ settings: { ...on, maxCourses: 1 }, courses, ideas: [idea(1)] }));
	assert.deepEqual(kinds(a), ['wait']);
	assert.match(a[0].reason, /Reached 1 courses/);
});

test('normalizeSettings fills defaults and clamps', () => {
	assert.deepEqual(normalizeSettings(undefined), DEFAULTS);
	const s = normalizeSettings({ enabled: true, dailyBudgetUsd: -3, tickMinutes: 0, minDays: 9, maxDays: 4, release: 'weird', primaryLang: 'ka' });
	assert.equal(s.enabled, true);
	assert.equal(s.dailyBudgetUsd, 0);
	assert.equal(s.tickMinutes, 1);
	assert.equal(s.maxDays, 9);
	assert.equal(s.release, 'all');
	assert.equal(s.primaryLang, 'ka');
});

test('path: an empty catalog starts with a beginner course that needs nothing', () => {
	const ideas = [
		idea(1, { level: 'intermediate', title: 'Awk' }),
		idea(2, { level: 'beginner', title: 'Scripting', prereqs: ['Shell basics'] }),
		idea(3, { level: 'beginner', title: 'First steps in the shell' })
	];
	const [a] = decide(snap({ ideas }));
	assert.equal(a.kind, 'create');
	assert.equal(a.ideaId, 3);
});

test('path: never creates a course before its prerequisite courses exist', () => {
	const ideas = [idea(1, { title: 'Bash scripting', prereqs: ['Shell basics'] }), idea(2, { title: 'Awk', level: 'intermediate', prereqs: ['Text tools'] })];
	const a = decide(snap({ ideas }));
	assert.ok(!a.some((x) => x.kind === 'create'), 'nothing is startable');
	assert.ok(a.some((x) => x.kind === 'suggest'), 'asks for startable ideas');
	const courses = [course({ id: 5, titles: ['Shell basics'], days: [day(1, 'published')], published: true, autoPublished: true })];
	const [b] = decide(snap({ courses, ideas }));
	assert.equal(b.ideaId, 1);
	assert.deepEqual(b.prereqIds, [5]);
});

// Placement test banks: low priority, after the course work of the tick.
const live = (o = {}) => course({ published: true, autoPublished: true, days: [day(1, 'published'), day(2, 'published')], bank: 'none', ...o });
const stocked = [idea(1), idea(2), idea(3), idea(4), idea(5)];

test('placement: a published finished course without a bank gets one, after the rest', () => {
	const a = decide(snap({ courses: [live()], ideas: stocked }));
	assert.deepEqual(kinds(a), ['create', 'placement_bank']);
	assert.equal(a[1].courseId, 1);
	assert.equal(a[1].attempt, 1);
	assert.deepEqual(kinds(decide(snap({ courses: [live()], settings: { ...on, maxCourses: 1 } }))), ['wait', 'placement_bank'], 'still written when no more courses are created');
});

test('placement: only when the queue is free', () => {
	assert.deepEqual(kinds(decide(snap({ busyJobs: 1, courses: [live()], ideas: stocked }))), ['wait']);
});

test('placement: not for unpublished, unfinished, written or given-up courses', () => {
	assert.equal(needsBank(live()), true);
	assert.equal(needsBank(live({ published: false })), false);
	assert.equal(needsBank(live({ days: [day(1, 'published'), day(2, 'planned')] })), false);
	assert.equal(needsBank(live({ bank: 'ready' })), false);
	assert.equal(needsBank(live({ bank: 'writing' })), false);
	assert.equal(needsBank(live({ bank: 'failed', bankAttempts: 1 })), true);
	assert.equal(needsBank(live({ bank: 'failed', bankAttempts: MAX_BANK_ATTEMPTS })), false);
	// An unfinished course is continued first; its bank waits.
	const a = decide(snap({ courses: [live({ id: 1 }), course({ id: 2, status: 'draft' })] }));
	assert.deepEqual(kinds(a), ['plan']);
});

test('placement: one bank per tick, oldest course first', () => {
	const a = decide(snap({ courses: [live({ id: 1 }), live({ id: 2 })], ideas: stocked }));
	assert.deepEqual(a.filter((x) => x.kind === 'placement_bank').map((x) => x.courseId), [1]);
});

test('placement: within the budget', () => {
	const s = { ...on, dailyBudgetUsd: 1 };
	// The new course takes the budget first; the bank waits for a later tick.
	assert.deepEqual(kinds(decide(snap({ settings: s, spent24h: 1 - COST.bank, courses: [live()], ideas: stocked }))), ['create']);
	// Enough for the bank alone.
	assert.deepEqual(kinds(decide(snap({ settings: { ...s, maxCourses: 1 }, spent24h: 1 - COST.bank, courses: [live()] }))), ['wait', 'placement_bank']);
	// Not enough: waits on the budget.
	const b = decide(snap({ settings: { ...s, maxCourses: 1 }, spent24h: 1 - COST.bank + 0.01, courses: [live()] }));
	assert.deepEqual(kinds(b), ['wait']);
	// The create and suggest of the same tick come first.
	const c = decide(snap({ settings: s, spent24h: 1 - COST.plan - COST.suggest - 0.01, courses: [live()], ideas: [idea(1)] }));
	assert.deepEqual(kinds(c), ['create', 'suggest']);
});

test('re-check: stale published days get a recheck job first, with no budget needed', () => {
	const c = course({ published: true, autoPublished: true, days: [day(1, 'published', { stale: true }), day(2, 'published', { stale: true }), day(3, 'planned')] });
	const a = decide(snap({ spent24h: 5, courses: [c] }));
	assert.deepEqual(kinds(a), ['recheck']);
	assert.equal(a[0].days, 2);
});

test('re-check: never while the queue is busy, and stops after repeated job failures', () => {
	const c = course({ published: true, autoPublished: true, days: [day(1, 'published', { stale: true })] });
	assert.deepEqual(kinds(decide(snap({ busyJobs: 1, courses: [c] }))), ['wait']);
	assert.ok(!kinds(decide(snap({ recheckFails24h: MAX_RECHECK_FAILS_PER_DAY, courses: [c], ideas: [idea(1), idea(2), idea(3), idea(4)] }))).includes('recheck'));
	// Stale but not published (a draft day): not re-checked.
	assert.ok(!kinds(decide(snap({ courses: [course({ days: [day(1, 'needs_review', { stale: true, autoRetries: 1 })] })] }))).includes('recheck'));
});

test('re-check: a flagged live day is retried once, even after older retries were reset', () => {
	const flagged = day(2, 'published', { flagged: true, autoRetries: 0 });
	const c = course({ published: true, autoPublished: true, days: [day(1, 'published'), flagged, day(3, 'published')] });
	const [a] = decide(snap({ courses: [c] }));
	assert.equal(a.kind, 'generate');
	assert.deepEqual(a.dayIds, [2]);
	assert.deepEqual(a.retryDayIds, [2]);
	// After its one retry, the autopilot leaves it to the admin.
	const done = course({ ...c, days: [day(1, 'published'), { ...flagged, autoRetries: 1 }] });
	assert.equal(pendingDays(done).length, 0);
	assert.ok(!kinds(decide(snap({ courses: [done], ideas: [idea(1), idea(2), idea(3), idea(4)] }))).includes('generate'));
});

test('re-check: published days that are not flagged are never rewritten', () => {
	const c = course({ published: true, autoPublished: true, days: [day(1, 'published'), day(2, 'published', { autoRetries: 0 })] });
	assert.equal(pendingDays(c).length, 0);
});
