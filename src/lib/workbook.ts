// Workbook shapes shared by the server (AI output validation) and the
// browser (rendering). Exercises' setup/check/solution are bash.
import { z } from 'zod';

export const ConceptId = z
	.string()
	.regex(/^[a-z0-9]+(\.[a-z0-9_+-]+)+$/, 'concept ids look like cmd.ls, awk.nr or bash.for-loop');

export const CoursePlan = z.object({
	title: z.string(),
	summary: z.string(),
	days: z
		.array(
			z.object({
				day: z.number().int().positive(),
				title: z.string(),
				objectives: z.array(z.string()).min(1),
				concepts_introduced: z.array(z.object({ id: ConceptId, name: z.string(), description: z.string() })).min(1),
				concepts_reinforced: z.array(ConceptId).default([]),
				lab: z.enum(['terminal', 'concept']).default('terminal'),
				estimated_minutes: z.number().int().positive().default(30)
			})
		)
		.min(1)
});
export type CoursePlan = z.infer<typeof CoursePlan>;

export const Exercise = z.object({
	type: z.literal('exercise'),
	id: z.string().regex(/^[a-z0-9-]+$/),
	task: z.string(),
	setup: z.string(),
	check: z.string(),
	solution: z.string(),
	hints: z.array(z.string()).min(1).max(3),
	concepts: z.array(ConceptId).min(1)
});
export type Exercise = z.infer<typeof Exercise>;

export const Section = z.discriminatedUnion('type', [
	z.object({ type: z.literal('explain'), markdown: z.string() }),
	z.object({
		type: z.literal('example'),
		command: z.string(),
		explanation: z.string(),
		setup: z.string().optional(),
		expect_error: z.boolean().optional(),
		output: z.string().optional()
	}),
	z.object({
		type: z.literal('flags'),
		command: z.string(),
		rows: z.array(z.object({ flag: z.string(), meaning: z.string(), mnemonic: z.string() }))
	}),
	z.object({ type: z.literal('try'), prompt: z.string() }),
	Exercise,
	z.object({
		type: z.literal('quiz'),
		question: z.string(),
		options: z.array(z.string()).min(2),
		answer: z.number().int().nonnegative(),
		explanation: z.string()
	})
]);
export type Section = z.infer<typeof Section>;

export const Workbook = z.object({
	day: z.number().int().positive(),
	title: z.string(),
	summary: z.string(),
	estimated_minutes: z.number().int().positive(),
	concepts_introduced: z.array(ConceptId),
	concepts_reinforced: z.array(ConceptId),
	sections: z.array(Section).min(3),
	challenge: z
		.preprocess((o) => (o && typeof o === 'object' ? { ...o, type: 'exercise' } : o), Exercise)
		.optional()
});
export type Workbook = z.infer<typeof Workbook>;

export const exercisesOf = (wb: Workbook): Exercise[] => [
	...(wb.sections.filter((s) => s.type === 'exercise') as Exercise[]),
	...(wb.challenge ? [wb.challenge] : [])
];

/** Every prose string of a workbook, keyed by its path (for translation). */
export function proseOf(wb: Workbook): Record<string, string> {
	const out: Record<string, string> = { title: wb.title, summary: wb.summary };
	const ex = (e: Exercise, p: string) => {
		out[`${p}.task`] = e.task;
		e.hints.forEach((h, i) => (out[`${p}.hints.${i}`] = h));
	};
	wb.sections.forEach((s, i) => {
		const p = `sections.${i}`;
		if (s.type === 'explain') out[`${p}.markdown`] = s.markdown;
		else if (s.type === 'example') out[`${p}.explanation`] = s.explanation;
		else if (s.type === 'try') out[`${p}.prompt`] = s.prompt;
		else if (s.type === 'flags')
			s.rows.forEach((r, j) => {
				out[`${p}.rows.${j}.meaning`] = r.meaning;
				out[`${p}.rows.${j}.mnemonic`] = r.mnemonic;
			});
		else if (s.type === 'exercise') ex(s, p);
		else if (s.type === 'quiz') {
			out[`${p}.question`] = s.question;
			out[`${p}.explanation`] = s.explanation;
			s.options.forEach((o, j) => (out[`${p}.options.${j}`] = o));
		}
	});
	if (wb.challenge) ex(wb.challenge, 'challenge');
	return out;
}

/** A copy of the workbook with prose replaced by the given translations. */
export function withProse(wb: Workbook, tr: Record<string, string>): Workbook {
	const copy = structuredClone(wb) as unknown as Record<string, unknown>;
	for (const [path, value] of Object.entries(tr)) {
		if (typeof value !== 'string' || !value.trim()) continue;
		const keys = path.split('.');
		let o: unknown = copy;
		for (const k of keys.slice(0, -1)) o = (o as Record<string, unknown>)?.[k];
		const last = keys.at(-1)!;
		if (o && typeof o === 'object' && typeof (o as Record<string, unknown>)[last] === 'string')
			(o as Record<string, unknown>)[last] = value;
	}
	return copy as unknown as Workbook;
}
