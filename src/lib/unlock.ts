// Whether a day is open for a learner, by the course's release setting:
// all (every published day), on_complete (after finishing the previous day),
// daily (also at most one new day per calendar day).
export type Release = 'all' | 'on_complete' | 'daily';
export type Unlock = 'open' | 'after_previous' | 'tomorrow' | 'not_ready';

export function unlockState(
	release: Release,
	days: { id: number; status: string }[],
	index: number,
	completedAt: (dayId: number) => number | null | undefined
): Unlock {
	const d = days[index];
	if (!d || d.status !== 'published') return 'not_ready';
	if (index === 0 || release === 'all') return 'open';
	const prev = completedAt(days[index - 1].id);
	if (!prev) return 'after_previous';
	if (release === 'daily' && new Date(prev).toDateString() === new Date().toDateString()) return 'tomorrow';
	return 'open';
}
