// A small Postgres-backed job queue with one in-process worker. One job at a
// time: verification boots lab VMs, which need memory. Jobs claim rows with
// FOR UPDATE SKIP LOCKED, so several app instances would also be safe.
import { and, asc, eq, gt, sql as dsql } from 'drizzle-orm';
import { db, schema, sql } from './db';
import * as gen from './ai/generate';
import { recheckDays } from './ai/recheck';

export type JobType = 'plan_course' | 'write_day' | 'translate_day' | 'generate_course' | 'suggest_courses' | 'write_review' | 'placement_bank' | 'recheck_days';

export async function enqueue(type: JobType, payload: Record<string, unknown>, createdBy?: string) {
	const [job] = await db.insert(schema.jobs).values({ type, payload, createdBy }).returning();
	kick();
	return job;
}

async function appendLog(id: number, line: string) {
	const stamped = `${new Date().toISOString().slice(11, 19)} ${line}`;
	try {
		await sql`update jobs set log = log || ${JSON.stringify([stamped])}::jsonb where id = ${id}`;
	} catch (e) {
		console.error('job log:', e);
	}
}

async function runJob(job: typeof schema.jobs.$inferSelect) {
	const ctx = { jobId: job.id, log: (s: string) => appendLog(job.id, s) };
	const p = job.payload as Record<string, number>;
	switch (job.type as JobType) {
		case 'plan_course':
			return gen.planCourse(p.courseId, ctx);
		case 'write_day':
			return gen.writeDay(p.dayId, ctx);
		case 'translate_day':
			return gen.translateDay(p.dayId, ctx);
		case 'suggest_courses':
			return gen.suggestCourses(ctx);
		case 'write_review':
			return gen.writeReview(p.reviewId, ctx);
		case 'placement_bank':
			return gen.writePlacementBank(p.courseId, ctx);
		case 'recheck_days':
			// VM only, no AI. Day by day, and it stops when the job is cancelled.
			return recheckDays({ courseId: p.courseId || undefined, force: !!job.payload.force }, ctx);
		case 'generate_course': {
			// Days in order, each building on the memory of the ones before it.
			const fromDay = p.fromDay ?? 1;
			const days = await db
				.select()
				.from(schema.courseDays)
				.where(and(eq(schema.courseDays.courseId, p.courseId), gt(schema.courseDays.day, fromDay - 1)))
				.orderBy(asc(schema.courseDays.day));
			// The autopilot passes the exact days to (re)write, including needs_review days it retries.
			const only = Array.isArray(job.payload.dayIds) ? new Set(job.payload.dayIds as number[]) : undefined;
			let done = 0;
			for (const d of days) {
				if (only ? !only.has(d.id) : !p.regenerate && (d.status === 'published' || d.status === 'needs_review')) continue;
				const [cur] = await db.select({ status: schema.jobs.status }).from(schema.jobs).where(eq(schema.jobs.id, job.id));
				if (cur?.status === 'cancelled') return { done, cancelled: true };
				await gen.writeDay(d.id, ctx);
				done++;
			}
			return { done };
		}
		default:
			throw new Error(`unknown job type ${job.type}`);
	}
}

let running = false;
let timer: ReturnType<typeof setInterval> | undefined;

async function claim() {
	const rows = await sql<{ id: number }[]>`
		update jobs set status = 'running', started_at = now()
		where id = (select id from jobs where status = 'queued' order by id for update skip locked limit 1)
		returning id`;
	if (!rows.length) return undefined;
	return db.query.jobs.findFirst({ where: eq(schema.jobs.id, rows[0].id) });
}

export async function kick() {
	if (running) return;
	try {
		await drain();
	} catch (e) {
		console.error('job worker:', e);
		running = false;
	}
}

async function drain() {
	running = true;
	try {
		for (let job = await claim(); job; job = await claim()) {
			try {
				const result = await runJob(job);
				await db
					.update(schema.jobs)
					.set({ status: dsql`case when status = 'cancelled' then 'cancelled' else 'done' end`, result: result ?? null, finishedAt: new Date() })
					.where(eq(schema.jobs.id, job.id));
			} catch (e) {
				const msg = (e as Error)?.stack ?? String(e);
				console.error(`job ${job.id} (${job.type}) failed:`, msg);
				await appendLog(job.id, `ERROR: ${(e as Error)?.message ?? e}`);
				await db.update(schema.jobs).set({ status: 'failed', error: msg.slice(0, 4000), finishedAt: new Date() }).where(eq(schema.jobs.id, job.id));
				// A day left mid-way goes back to a state the admin can act on.
				const p = job.payload as Record<string, number>;
				if (p.dayId) await db.update(schema.courseDays).set({ status: 'failed' }).where(and(eq(schema.courseDays.id, p.dayId), dsql`status in ('generating','verifying','translating','queued')`));
				if (job.type === 'generate_course')
					await db.update(schema.courseDays).set({ status: 'failed' }).where(and(eq(schema.courseDays.courseId, p.courseId), dsql`status in ('generating','verifying','translating')`));
				if (job.type === 'placement_bank')
					await db
						.update(schema.placementBanks)
						.set({ status: 'failed', error: ((e as Error)?.message ?? String(e)).slice(0, 500), updatedAt: new Date() })
						.where(and(eq(schema.placementBanks.courseId, p.courseId), dsql`status in ('queued','writing')`));
				if (job.type === 'plan_course') await db.update(schema.courses).set({ status: 'draft' }).where(eq(schema.courses.id, p.courseId));
			}
		}
	} finally {
		running = false;
	}
}

/** Starts the worker: jobs left "running" by a previous process are re-queued. */
export async function startWorker() {
	if (timer) return;
	await sql`update jobs set status = 'queued' where status = 'running'`;
	await sql`update course_days set status = 'failed' where status in ('generating','verifying','translating')`;
	await sql`update placement_banks set status = 'queued' where status = 'writing'`;
	timer = setInterval(() => void kick(), 5000);
	void kick();
}
