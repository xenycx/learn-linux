// Learner progress in the browser. Signed-in learners save to the server;
// guests keep everything in localStorage (same key and shape as before),
// merged into their account the first time they sign in.
import type { Result } from './celebrate';
const KEY = 'll-guest-progress-v1';
type DayEntry = { status: 'started' | 'completed'; at: number; courseId: number };
type Attempt = { passed: boolean; attempts: number; hints: number; concepts?: string[]; at?: number };
type Data = { days: Record<string, DayEntry>; attempts: Record<string, Attempt>; passes: Record<string, unknown> };

const empty = (): Data => ({ days: {}, attempts: {}, passes: {} });
function load(): Data {
	try {
		return { ...empty(), ...JSON.parse(localStorage.getItem(KEY) ?? '{}') };
	} catch {
		return empty();
	}
}

export const guest = {
	data: load(),
	save() {
		localStorage.setItem(KEY, JSON.stringify(this.data));
	},
	day(id: number) {
		return this.data.days[id];
	},
	setDay(dayId: number, courseId: number, status: 'started' | 'completed') {
		if (this.data.days[dayId]?.status === 'completed') return;
		this.data.days[dayId] = { status, at: Date.now(), courseId };
		this.save();
	},
	attempt(key: string) {
		return this.data.attempts[key];
	},
	record(key: string, passed: boolean, hints: number, concepts: string[]) {
		const a = this.data.attempts[key] ?? { passed: false, attempts: 0, hints: 0, concepts };
		this.data.attempts[key] = { passed: a.passed || passed, attempts: a.attempts + 1, hints: Math.max(a.hints, hints), concepts, at: a.passed ? a.at : Date.now() };
		this.save();
	},
	passed(courseId: number) {
		return !!this.data.passes[courseId];
	},
	passedIds() {
		return Object.keys(this.data.passes).map(Number);
	},
	setPasses(list: { courseId: number; score: unknown }[]) {
		this.data.passes = Object.fromEntries(list.map((p) => [p.courseId, { at: Date.now(), score: p.score }]));
		this.save();
	},
	completedByCourse() {
		const out: Record<number, number> = {};
		for (const d of Object.values(this.data.days)) if (d.status === 'completed') out[d.courseId] = (out[d.courseId] ?? 0) + 1;
		return out;
	},
	hasData() {
		return Object.keys(this.data.days).length + Object.keys(this.data.attempts).length + Object.keys(this.data.passes).length > 0;
	},
	clear() {
		this.data = empty();
		localStorage.removeItem(KEY);
	}
};

const lang = () => document.documentElement.lang || 'ka';

export async function post(url: string, body: Record<string, unknown>): Promise<Result | null> {
	const r = await fetch(url, { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify({ lang: lang(), ...body }) });
	if (!r.ok) throw new Error(`${url}: ${r.status}`);
	return r.headers.get('content-type')?.includes('json') ? r.json().catch(() => null) : null;
}

export async function saveAttempt(signedIn: boolean, key: string, passed: boolean, hints: number, concepts: string[]) {
	if (signedIn) return post('/api/attempt', { key, passed, hints, concepts });
	guest.record(key, passed, hints, concepts);
	return null;
}

export async function saveDay(signedIn: boolean, dayId: number, courseId: number, status: 'started' | 'completed') {
	if (signedIn) return post('/api/progress', { dayId, status });
	guest.setDay(dayId, courseId, status);
	return null;
}

export async function saveQuiz(signedIn: boolean, body: { dayId: number; review: number; score: number; total: number; answers: number[] }) {
	if (!signedIn) return null;
	return post('/api/quiz', body);
}

/** A crew member met: the server keeps the list for signed-in learners. */
export async function saveCrew(signedIn: boolean, name: string, dayId: number) {
	if (!signedIn) return null;
	return post('/api/crew', { names: [name], dayId });
}

export async function savePlacement(signedIn: boolean, passed: { courseId: number; score: unknown }[]) {
	if (signedIn) await post('/api/placement', { passed });
	else guest.setPasses(passed);
}

/** After sign-in: push guest progress to the account once. */
export async function mergeGuestIfAny(signedIn: boolean) {
	if (!signedIn || !guest.hasData()) return false;
	await post('/api/merge', { days: guest.data.days, attempts: guest.data.attempts, passes: guest.data.passes });
	guest.clear();
	return true;
}

/** Once per browser after sign-in: send the old local crew list. */
export async function mergeCrewOnce(signedIn: boolean) {
	if (!signedIn || localStorage.getItem('ll-crew-sent') === '1') return;
	const all = met.all();
	const names = Object.keys(all);
	if (names.length) await post('/api/crew', { names, at: all });
	localStorage.setItem('ll-crew-sent', '1');
}

/** Commands the learner has met (typed or passed), across days. */
const CREW = 'll-crew-v1';
export const met = {
	all(): Record<string, number> {
		try {
			return JSON.parse(localStorage.getItem(CREW) ?? '{}');
		} catch {
			return {};
		}
	},
	has(name: string) {
		return name in this.all();
	},
	/** Adds names the server already knows (met on another device). */
	seed(names: string[] | undefined) {
		if (!names?.length) return;
		const m = this.all();
		let changed = false;
		for (const n of names) if (!(n in m)) ((m[n] = Date.now()), (changed = true));
		if (changed) localStorage.setItem(CREW, JSON.stringify(m));
	},
	/** Returns true the first time. */
	add(name: string) {
		const m = this.all();
		if (name in m) return false;
		m[name] = Date.now();
		localStorage.setItem(CREW, JSON.stringify(m));
		return true;
	}
};
