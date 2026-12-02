// The course catalog as a learning path. Courses link through their
// prerequisite courses; the path order is: prerequisites first (depth), then
// level, then the admin's position, then age. Shared by the AI (suggestions
// see the catalog in this order) and the learner pages (start here, next).

export type PathCourse = { id: number; prereqCourseIds: number[]; level: string; position?: number };

const LEVEL: Record<string, number> = { beginner: 0, intermediate: 1, advanced: 2 };
const levelRank = (l: string) => LEVEL[(l ?? '').toLowerCase()] ?? 1;

/** Depth in the prerequisite graph: 0 = needs nothing. Cycles and unknown ids are ignored. */
export function depths<T extends PathCourse>(courses: T[]): Map<number, number> {
	const byId = new Map(courses.map((c) => [c.id, c]));
	const memo = new Map<number, number>();
	const visit = (id: number, seen: Set<number>): number => {
		if (memo.has(id)) return memo.get(id)!;
		const c = byId.get(id);
		if (!c || seen.has(id)) return 0;
		seen.add(id);
		const pre = c.prereqCourseIds.filter((p) => byId.has(p) && p !== id);
		const d = pre.length ? 1 + Math.max(...pre.map((p) => visit(p, seen))) : 0;
		seen.delete(id);
		memo.set(id, d);
		return d;
	};
	for (const c of courses) visit(c.id, new Set());
	return memo;
}

export function orderPath<T extends PathCourse>(courses: T[]): T[] {
	const d = depths(courses);
	return [...courses].sort(
		(a, b) => d.get(a.id)! - d.get(b.id)! || levelRank(a.level) - levelRank(b.level) || (a.position ?? 0) - (b.position ?? 0) || a.id - b.id
	);
}

/** Courses that list `id` as a prerequisite (what this course unlocks). */
export function unlockedBy<T extends PathCourse>(courses: T[], id: number): T[] {
	return orderPath(courses.filter((c) => c.prereqCourseIds.includes(id)));
}

/**
 * The course to take next: in path order, the first one not finished whose
 * prerequisites are all finished. Falls back to the first unfinished one.
 */
export function nextCourse<T extends PathCourse>(courses: T[], done: (id: number) => boolean): T | undefined {
	const known = new Set(courses.map((c) => c.id));
	const ordered = orderPath(courses);
	return (
		ordered.find((c) => !done(c.id) && c.prereqCourseIds.filter((p) => known.has(p)).every(done)) ?? ordered.find((c) => !done(c.id))
	);
}
