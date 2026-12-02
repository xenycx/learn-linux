// Per-day learner state shared by the day layout and its steps
// (Learn → Practice → Quiz): which exercises passed, quiz answers, and the
// mobile terminal drawer. Lives for one day visit; the VM itself is the
// module singleton in $lib/vm/lab.svelte.
import { getContext, setContext } from 'svelte';
import { SvelteSet } from 'svelte/reactivity';
import { exercisesOf, type Workbook } from '$lib/workbook';
import { guest } from '$lib/progress.svelte';

export type StepId = 'learn' | 'practice' | 'quiz';
export type Quizq = Extract<Workbook['sections'][number], { type: 'quiz' }>;

export class DayState {
	readonly keyPrefix: string;
	readonly exerciseIds: string[];
	readonly quizzes: Quizq[];
	passed = new SvelteSet<string>();
	answers = $state<(number | null)[]>([]);
	quizIndex = $state(0);
	quizFinished = $state(false);

	constructor(wb: Workbook, keyPrefix: string, attempts: Record<string, { passed: boolean }>) {
		this.keyPrefix = keyPrefix;
		this.exerciseIds = exercisesOf(wb).map((e) => e.id);
		this.quizzes = wb.sections.filter((s): s is Quizq => s.type === 'quiz');
		this.answers = this.quizzes.map(() => null);
		for (const id of this.exerciseIds) if (attempts[`${keyPrefix}:${id}`]?.passed) this.passed.add(id);
	}

	/** Guests keep attempts in localStorage; call after mount. */
	seedGuest() {
		for (const id of this.exerciseIds) if (guest.attempt(`${this.keyPrefix}:${id}`)?.passed) this.passed.add(id);
	}

	get passedCount() {
		return this.exerciseIds.filter((id) => this.passed.has(id)).length;
	}
	get exerciseTotal() {
		return this.exerciseIds.length;
	}
	get answeredCount() {
		return this.answers.filter((a) => a !== null).length;
	}
	get score() {
		return this.answers.filter((a, i) => a === this.quizzes[i]?.answer).length;
	}
	answer(i: number, choice: number) {
		if (this.answers[i] === null) this.answers[i] = choice;
	}
	resetQuiz() {
		this.answers = this.quizzes.map(() => null);
		this.quizIndex = 0;
		this.quizFinished = false;
	}
}

/** The mobile terminal drawer; on desktop the terminal is always visible. */
export class LabDrawer {
	open = $state(false);
	show() {
		this.open = true;
	}
}

const DAY = Symbol('day');
const DRAWER = Symbol('lab-drawer');
export const setDay = (get: () => DayState) => setContext(DAY, get);
export const useDay = () => getContext<() => DayState>(DAY)();
export const setDrawer = (d: LabDrawer) => setContext(DRAWER, d);
export const useDrawer = () => getContext<LabDrawer | undefined>(DRAWER);

/** Text progress bar, e.g. [###---] */
export const asciiBar = (value: number, max: number, width = 6) => {
	const on = max ? Math.round((Math.min(value, max) / max) * width) : 0;
	return `[${'#'.repeat(on)}${'-'.repeat(width - on)}]`;
};
