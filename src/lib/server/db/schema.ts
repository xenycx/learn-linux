import { pgTable, text, integer, timestamp, jsonb, boolean, primaryKey, serial, index, real } from 'drizzle-orm/pg-core';

export type Lang = 'en' | 'ka';
export type I18n = Partial<Record<Lang, string>>;

export const users = pgTable('users', {
	id: text('id').primaryKey(),
	email: text('email').notNull().unique(),
	name: text('name').notNull().default(''),
	username: text('username'), // GitHub login or email name; the lab's Linux user name
	avatar: text('avatar'),
	role: text('role').$type<'admin' | 'learner'>().notNull().default('learner'),
	lang: text('lang').$type<Lang>().notNull().default('ka'),
	createdAt: timestamp('created_at', { withTimezone: true }).notNull().defaultNow()
});

export const oauthAccounts = pgTable(
	'oauth_accounts',
	{
		provider: text('provider').notNull(),
		providerUserId: text('provider_user_id').notNull(),
		userId: text('user_id').notNull().references(() => users.id, { onDelete: 'cascade' })
	},
	(t) => [primaryKey({ columns: [t.provider, t.providerUserId] })]
);

export const sessions = pgTable('sessions', {
	id: text('id').primaryKey(), // sha256 of the cookie token
	userId: text('user_id').notNull().references(() => users.id, { onDelete: 'cascade' }),
	expiresAt: timestamp('expires_at', { withTimezone: true }).notNull()
});

export type CourseSettings = {
	release: 'all' | 'on_complete' | 'daily';
	translate: boolean;
};
export type CourseBrief = { goal: string; level: string; days: number; notes: string };

export const courses = pgTable('courses', {
	id: serial('id').primaryKey(),
	slug: text('slug').notNull().unique(),
	title: jsonb('title').$type<I18n>().notNull(),
	summary: jsonb('summary').$type<I18n>().notNull().default({}),
	brief: jsonb('brief').$type<CourseBrief>().notNull(),
	primaryLang: text('primary_lang').$type<Lang>().notNull().default('en'),
	prereqCourseIds: jsonb('prereq_course_ids').$type<number[]>().notNull().default([]),
	settings: jsonb('settings').$type<CourseSettings>().notNull().default({ release: 'all', translate: true }),
	// draft -> planning -> planned (admin reviews) -> approved -> (days generate) ; published = visible to learners
	status: text('status').$type<'draft' | 'planning' | 'planned' | 'approved'>().notNull().default('draft'),
	published: boolean('published').notNull().default(false),
	position: integer('position').notNull().default(0),
	ideaId: integer('idea_id'), // the course idea it was made from, if any
	createdAt: timestamp('created_at', { withTimezone: true }).notNull().defaultNow()
});

export type DayPlan = {
	day: number;
	title: string;
	objectives: string[];
	concepts_introduced: { id: string; name: string; description: string }[];
	concepts_reinforced: string[];
	lab: 'terminal' | 'concept';
	estimated_minutes: number;
};

export const courseDays = pgTable(
	'course_days',
	{
		id: serial('id').primaryKey(),
		courseId: integer('course_id').notNull().references(() => courses.id, { onDelete: 'cascade' }),
		day: integer('day').notNull(),
		plan: jsonb('plan').$type<DayPlan>().notNull(),
		status: text('status')
			.$type<'planned' | 'queued' | 'generating' | 'verifying' | 'translating' | 'needs_review' | 'published' | 'failed'>()
			.notNull()
			.default('planned'),
		// workbook per language: { en: Workbook, ka: Workbook }
		workbook: jsonb('workbook').$type<Record<string, unknown>>(),
		summary: text('summary'),
		note: text('note'), // admin's note for regeneration
		autoRetries: integer('auto_retries').notNull().default(0), // retries started by the autopilot
		verification: jsonb('verification').$type<unknown>(),
		verifiedWith: integer('verified_with').notNull().default(0), // VERIFY_VERSION of the last lab check
		version: integer('version').notNull().default(0),
		updatedAt: timestamp('updated_at', { withTimezone: true }).notNull().defaultNow()
	},
	(t) => [index('course_days_course').on(t.courseId, t.day)]
);

export const concepts = pgTable('concepts', {
	id: text('id').primaryKey(),
	name: text('name').notNull(),
	description: text('description').notNull().default('')
});

export const dayConcepts = pgTable(
	'day_concepts',
	{
		dayId: integer('day_id').notNull().references(() => courseDays.id, { onDelete: 'cascade' }),
		conceptId: text('concept_id').notNull().references(() => concepts.id),
		kind: text('kind').$type<'introduced' | 'reinforced'>().notNull()
	},
	(t) => [primaryKey({ columns: [t.dayId, t.conceptId] })]
);

export const jobs = pgTable(
	'jobs',
	{
		id: serial('id').primaryKey(),
		type: text('type').notNull(),
		payload: jsonb('payload').$type<Record<string, unknown>>().notNull().default({}),
		status: text('status').$type<'queued' | 'running' | 'done' | 'failed' | 'cancelled'>().notNull().default('queued'),
		log: jsonb('log').$type<string[]>().notNull().default([]),
		result: jsonb('result').$type<unknown>(),
		error: text('error'),
		createdBy: text('created_by'),
		createdAt: timestamp('created_at', { withTimezone: true }).notNull().defaultNow(),
		startedAt: timestamp('started_at', { withTimezone: true }),
		finishedAt: timestamp('finished_at', { withTimezone: true })
	},
	(t) => [index('jobs_status').on(t.status, t.id)]
);

export const aiCalls = pgTable('ai_calls', {
	id: serial('id').primaryKey(),
	jobId: integer('job_id'),
	label: text('label').notNull(),
	model: text('model').notNull(),
	tokensIn: integer('tokens_in').notNull().default(0),
	tokensCached: integer('tokens_cached').notNull().default(0),
	tokensOut: integer('tokens_out').notNull().default(0),
	costUsd: real('cost_usd').notNull().default(0),
	ms: integer('ms').notNull().default(0),
	createdAt: timestamp('created_at', { withTimezone: true }).notNull().defaultNow()
});

export const progress = pgTable(
	'progress',
	{
		userId: text('user_id').notNull().references(() => users.id, { onDelete: 'cascade' }),
		dayId: integer('day_id').notNull().references(() => courseDays.id, { onDelete: 'cascade' }),
		status: text('status').$type<'started' | 'completed'>().notNull(),
		completedAt: timestamp('completed_at', { withTimezone: true }),
		updatedAt: timestamp('updated_at', { withTimezone: true }).notNull().defaultNow()
	},
	(t) => [primaryKey({ columns: [t.userId, t.dayId] })]
);

export const exerciseAttempts = pgTable(
	'exercise_attempts',
	{
		userId: text('user_id').notNull().references(() => users.id, { onDelete: 'cascade' }),
		key: text('key').notNull(), // "<dayId>:<exerciseId>" or "review:<id>:<exerciseId>"
		passed: boolean('passed').notNull().default(false),
		attempts: integer('attempts').notNull().default(0),
		hintsUsed: integer('hints_used').notNull().default(0),
		lastAt: timestamp('last_at', { withTimezone: true }).notNull().defaultNow()
	},
	(t) => [primaryKey({ columns: [t.userId, t.key] })]
);

// How well a learner knows a concept: +1 per passed exercise, -0.5 per failed check, clamped 0..5.
export const userConcepts = pgTable(
	'user_concepts',
	{
		userId: text('user_id').notNull().references(() => users.id, { onDelete: 'cascade' }),
		conceptId: text('concept_id').notNull().references(() => concepts.id),
		strength: real('strength').notNull().default(0),
		updatedAt: timestamp('updated_at', { withTimezone: true }).notNull().defaultNow()
	},
	(t) => [primaryKey({ columns: [t.userId, t.conceptId] })]
);

// Personal review workbooks, generated for one learner from their weak concepts.
export const reviewWorkbooks = pgTable('review_workbooks', {
	id: serial('id').primaryKey(),
	userId: text('user_id').notNull().references(() => users.id, { onDelete: 'cascade' }),
	status: text('status').$type<'queued' | 'generating' | 'ready' | 'failed'>().notNull().default('queued'),
	lang: text('lang').$type<Lang>().notNull(),
	concepts: jsonb('concepts').$type<string[]>().notNull(),
	workbook: jsonb('workbook').$type<unknown>(),
	createdAt: timestamp('created_at', { withTimezone: true }).notNull().defaultNow()
});

// Course ideas the AI suggested; the admin turns one into a course.
export const courseIdeas = pgTable('course_ideas', {
	id: serial('id').primaryKey(),
	title: text('title').notNull(),
	goal: text('goal').notNull(),
	level: text('level').notNull(),
	days: integer('days').notNull(),
	rationale: text('rationale').notNull().default(''),
	prereqs: jsonb('prereqs').$type<string[]>().notNull().default([]), // titles of prerequisite courses
	used: boolean('used').notNull().default(false),
	rejected: boolean('rejected').notNull().default(false), // the admin said no; never suggest anything like it
	rejectReason: text('reject_reason'),
	createdAt: timestamp('created_at', { withTimezone: true }).notNull().defaultNow()
});

// Term glossary keeping en<->ka translations consistent.
export const glossary = pgTable('glossary', {
	en: text('en').primaryKey(),
	ka: text('ka').notNull()
});

// Key/value settings (the autopilot config and its scheduler state).
export const settings = pgTable('settings', {
	key: text('key').primaryKey(),
	value: jsonb('value').$type<unknown>().notNull(),
	updatedAt: timestamp('updated_at', { withTimezone: true }).notNull().defaultNow()
});

// What the autopilot did, for the admin. Repeated "waiting" lines bump count.
export const autopilotLog = pgTable(
	'autopilot_log',
	{
		id: serial('id').primaryKey(),
		at: timestamp('at', { withTimezone: true }).notNull().defaultNow(),
		kind: text('kind').notNull(),
		message: text('message').notNull(),
		courseId: integer('course_id'),
		count: integer('count').notNull().default(1)
	},
	(t) => [index('autopilot_log_at').on(t.at), index('autopilot_log_course').on(t.courseId, t.kind)]
);

// Earlier versions of a day's workbooks, saved before every manual edit and
// AI rewrite, so the admin can restore one.
export const dayVersions = pgTable(
	'day_versions',
	{
		id: serial('id').primaryKey(),
		dayId: integer('day_id').notNull().references(() => courseDays.id, { onDelete: 'cascade' }),
		version: integer('version').notNull(),
		workbook: jsonb('workbook').$type<Record<string, unknown>>().notNull(),
		source: text('source').$type<'manual' | 'ai' | 'restore'>().notNull(),
		createdAt: timestamp('created_at', { withTimezone: true }).notNull().defaultNow()
	},
	(t) => [index('day_versions_day').on(t.dayId, t.version)]
);

// A course's placement test items, written once by the AI from what the
// course teaches: quiz items and hands-on tasks, per language.
export const placementBanks = pgTable('placement_banks', {
	courseId: integer('course_id')
		.primaryKey()
		.references(() => courses.id, { onDelete: 'cascade' }),
	version: integer('version').notNull().default(0),
	status: text('status').$type<'queued' | 'writing' | 'ready' | 'failed'>().notNull().default('queued'),
	// { en: PlacementBank, ka: PlacementBank }
	items: jsonb('items').$type<Record<string, unknown>>().notNull().default({}),
	error: text('error'),
	createdAt: timestamp('created_at', { withTimezone: true }).notNull().defaultNow(),
	updatedAt: timestamp('updated_at', { withTimezone: true }).notNull().defaultNow()
});

// Courses a learner passed without taking them (the placement test). They
// count as done on the path, but give no day progress and no certificate.
export type PassScore = { quiz: number; of: number; task: boolean | null };
export const coursePasses = pgTable(
	'course_passes',
	{
		userId: text('user_id').notNull().references(() => users.id, { onDelete: 'cascade' }),
		courseId: integer('course_id').notNull().references(() => courses.id, { onDelete: 'cascade' }),
		via: text('via').$type<'placement'>().notNull().default('placement'),
		score: jsonb('score').$type<PassScore>(),
		createdAt: timestamp('created_at', { withTimezone: true }).notNull().defaultNow()
	},
	(t) => [primaryKey({ columns: [t.userId, t.courseId] })]
);
