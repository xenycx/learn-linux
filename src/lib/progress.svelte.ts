// Learner progress in the browser. Signed-in learners save to the server;
// guests keep everything in localStorage, merged into their account the
// first time they sign in.
import { browser } from '$app/environment';

const KEY = 'll-guest-progress-v1';
type DayEntry = { status: 'started' | 'completed'; at: number; courseId: number };
type Attempt = { passed: boolean; attempts: number; hints: number; concepts?: string[] };
export type PassScore = { quiz: number; of: number; task: boolean | null };
type Pass = { at: number; score: PassScore };
type Data = { days: Record<string, DayEntry>; attempts: Record<string, Attempt>; passes: Record<string, Pass> };

const empty = (): Data => ({ days: {}, attempts: {}, passes: {} });
function load(): Data {
	if (!browser) return empty();
	try {
		return { ...empty(), ...JSON.parse(localStorage.getItem(KEY) ?? '{}') };
	} catch {
		return empty();
	}
}

class Guest {
	data = $state<Data>(load());
	private save() {
		if (browser) localStorage.setItem(KEY, JSON.stringify(this.data));
	}
	day(dayId: number) {
		return this.data.days[dayId];
	}
	setDay(dayId: number, courseId: number, status: 'started' | 'completed') {
		const cur = this.data.days[dayId];
		if (cur?.status === 'completed') return;
		this.data.days[dayId] = { status, at: Date.now(), courseId };
		this.save();
	}
	attempt(key: string) {
		return this.data.attempts[key];
	}
	record(key: string, passed: boolean, hints: number, concepts: string[]) {
		const a = this.data.attempts[key] ?? { passed: false, attempts: 0, hints: 0, concepts };
		this.data.attempts[key] = { passed: a.passed || passed, attempts: a.attempts + 1, hints: Math.max(a.hints, hints), concepts };
		this.save();
	}
	completedByCourse() {
		const out: Record<number, number> = {};
		for (const d of Object.values(this.data.days)) if (d.status === 'completed') out[d.courseId] = (out[d.courseId] ?? 0) + 1;
		return out;
	}
	/** Courses passed in the placement test (as a guest). */
	passed(courseId: number) {
		return !!this.data.passes[courseId];
	}
	passedIds() {
		return Object.keys(this.data.passes).map(Number);
	}
	/** A new placement result replaces the last one. */
	setPasses(list: { courseId: number; score: PassScore }[]) {
		this.data.passes = Object.fromEntries(list.map((p) => [p.courseId, { at: Date.now(), score: p.score }]));
		this.save();
	}
	hasData() {
		return Object.keys(this.data.days).length + Object.keys(this.data.attempts).length + Object.keys(this.data.passes).length > 0;
	}
	clear() {
		this.data = empty();
		if (browser) localStorage.removeItem(KEY);
	}
}
export const guest = new Guest();

async function post(url: string, body: unknown) {
	const r = await fetch(url, { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify(body) });
	if (!r.ok) throw new Error(`${url}: ${r.status}`);
	return r.json().catch(() => ({}));
}

/** Records an exercise check (pass or fail). */
export async function saveAttempt(signedIn: boolean, key: string, passed: boolean, hints: number, concepts: string[]) {
	if (signedIn) await post('/api/attempt', { key, passed, hints, concepts });
	else guest.record(key, passed, hints, concepts);
}

export async function saveDay(signedIn: boolean, dayId: number, courseId: number, status: 'started' | 'completed') {
	if (signedIn) await post('/api/progress', { dayId, status });
	else guest.setDay(dayId, courseId, status);
}

/** After sign-in: push guest progress to the account once. */
export async function mergeGuestIfAny(signedIn: boolean) {
	if (!signedIn || !guest.hasData()) return false;
	await post('/api/merge', { days: guest.data.days, attempts: guest.data.attempts, passes: guest.data.passes });
	guest.clear();
	return true;
}

/** Saves a placement test result: the courses passed (replaces the last result). */
export async function savePlacement(signedIn: boolean, passed: { courseId: number; score: PassScore }[]) {
	if (signedIn) await post('/api/placement', { passed });
	else guest.setPasses(passed);
}
