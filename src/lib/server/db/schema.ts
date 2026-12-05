import { pgTable, text, integer, timestamp, jsonb, boolean, primaryKey, serial, index, real, bigserial, bigint, date, uniqueIndex } from 'drizzle-orm/pg-core';
import { sql } from 'drizzle-orm';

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
	createdAt: timestamp('created_at', { withTimezone: true }).notNull().defaultNow(),
	// Profile and social (the Go server owns these; see docs/plan-profiles-social.md)
	handle: text('handle').unique(),
	bio: text('bio'),
	location: text('location'),
	goal: text('goal'),
	favCommand: text('fav_command'),
	tz: text('tz').notNull().default('Asia/Tbilisi'),
	tzSetAt: timestamp('tz_set_at', { withTimezone: true }),
	avatarKind: text('avatar_kind').notNull().default('oauth'),
	handleChangedAt: timestamp('handle_changed_at', { withTimezone: true }),
	socialBanned: boolean('social_banned').notNull().default(false),
	invitedBy: text('invited_by')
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
	badge: jsonb('badge').$type<Record<string, unknown>>(), // the AI-written course badge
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

// ---------- profiles and the social side (Go server only) ----------

const uref = () => text('user_id').notNull().references(() => users.id, { onDelete: 'cascade' });
const tsz = (n: string) => timestamp(n, { withTimezone: true });

export const userSettings = pgTable('user_settings', {
	userId: text('user_id')
		.primaryKey()
		.references(() => users.id, { onDelete: 'cascade' }),
	value: jsonb('value').$type<Record<string, unknown>>().notNull().default({}),
	updatedAt: tsz('updated_at').notNull().defaultNow()
});

// One row per thing a learner did. Streaks, badges, feeds and stats read it.
export const activity = pgTable(
	'activity',
	{
		id: bigserial('id', { mode: 'number' }).primaryKey(),
		userId: uref(),
		kind: text('kind').notNull(),
		at: tsz('at').notNull().defaultNow(),
		dayLocal: date('day_local').notNull(),
		courseId: integer('course_id'),
		dayId: integer('day_id'),
		ref: text('ref'),
		data: jsonb('data').$type<Record<string, unknown>>().notNull().default({}),
		public: boolean('public').notNull().default(false),
		kudos: integer('kudos').notNull().default(0)
	},
	(t) => [
		index('activity_user_at').on(t.userId, t.at.desc()),
		index('activity_user_day').on(t.userId, t.dayLocal),
		index('activity_kind_at').on(t.kind, t.at.desc()),
		index('activity_public_at').on(t.at.desc()).where(sql`public`)
	]
);

export const activityDays = pgTable(
	'activity_days',
	{
		userId: uref(),
		dayLocal: date('day_local').notNull(),
		exercises: integer('exercises').notNull().default(0),
		daysDone: integer('days_done').notNull().default(0),
		quizzes: integer('quizzes').notNull().default(0),
		points: integer('points').notNull().default(0)
	},
	(t) => [primaryKey({ columns: [t.userId, t.dayLocal] })]
);

export const streaks = pgTable('streaks', {
	userId: text('user_id')
		.primaryKey()
		.references(() => users.id, { onDelete: 'cascade' }),
	current: integer('current').notNull().default(0),
	longest: integer('longest').notNull().default(0),
	lastDay: date('last_day'),
	freezes: integer('freezes').notNull().default(0),
	freezesUsed: integer('freezes_used').notNull().default(0),
	goalKind: text('goal_kind').notNull().default('daily'),
	weeklyTarget: integer('weekly_target').notNull().default(3),
	weekCurrent: integer('week_current').notNull().default(0),
	weekLongest: integer('week_longest').notNull().default(0),
	lastWeek: date('last_week'),
	brokenLen: integer('broken_len').notNull().default(0), // length of the last broken streak, for repair
	brokenDay: date('broken_day'),
	repairedAt: tsz('repaired_at'),
	updatedAt: tsz('updated_at').notNull().defaultNow()
});

export const quizResults = pgTable(
	'quiz_results',
	{
		id: serial('id').primaryKey(),
		userId: uref(),
		dayId: integer('day_id').notNull(),
		score: integer('score').notNull(),
		total: integer('total').notNull(),
		answers: jsonb('answers').$type<number[]>().notNull().default([]),
		at: tsz('at').notNull().defaultNow()
	},
	(t) => [index('quiz_results_user').on(t.userId, t.dayId)]
);

export const crewMet = pgTable(
	'crew_met',
	{
		userId: uref(),
		crew: text('crew').notNull(),
		firstAt: tsz('first_at').notNull().defaultNow(),
		dayId: integer('day_id')
	},
	(t) => [primaryKey({ columns: [t.userId, t.crew] })]
);

export const userBadges = pgTable(
	'user_badges',
	{
		userId: uref(),
		badgeId: text('badge_id').notNull(),
		tier: integer('tier').notNull().default(0),
		earnedAt: tsz('earned_at').notNull().defaultNow(),
		eventId: bigint('event_id', { mode: 'number' }),
		pinned: boolean('pinned').notNull().default(false),
		seen: boolean('seen').notNull().default(false)
	},
	(t) => [primaryKey({ columns: [t.userId, t.badgeId] }), index('user_badges_badge').on(t.badgeId, t.earnedAt.desc())]
);

export const badgeStats = pgTable(
	'badge_stats',
	{
		badgeId: text('badge_id').notNull(),
		tier: integer('tier').notNull(),
		holders: integer('holders').notNull().default(0),
		rarity: real('rarity').notNull().default(0)
	},
	(t) => [primaryKey({ columns: [t.badgeId, t.tier] })]
);

export const certificates = pgTable(
	'certificates',
	{
		id: text('id').primaryKey(),
		userId: uref(),
		kind: text('kind').notNull(),
		courseId: integer('course_id').notNull().default(0),
		pathId: text('path_id').notNull().default(''),
		titleSnapshot: jsonb('title_snapshot').$type<Record<string, string>>().notNull(),
		nameSnapshot: text('name_snapshot').notNull(),
		lang: text('lang').notNull().default('ka'),
		days: integer('days').notNull().default(0),
		exercises: integer('exercises').notNull().default(0),
		hoursEst: real('hours_est').notNull().default(0),
		score: jsonb('score').$type<Record<string, unknown>>().notNull().default({}),
		outline: jsonb('outline').$type<Record<string, string[]>>().notNull().default({}),
		issuedAt: tsz('issued_at').notNull().defaultNow(),
		status: text('status').notNull().default('issued'),
		renamed: boolean('renamed').notNull().default(false),
		revokedAt: tsz('revoked_at'),
		revokeReason: text('revoke_reason'),
		views: integer('views').notNull().default(0),
		sig: text('sig').notNull()
	},
	(t) => [index('certificates_user').on(t.userId), uniqueIndex('certificates_user_course').on(t.userId, t.kind, t.courseId, t.pathId)]
);

export const follows = pgTable(
	'follows',
	{
		followerId: text('follower_id').notNull().references(() => users.id, { onDelete: 'cascade' }),
		followeeId: text('followee_id').notNull().references(() => users.id, { onDelete: 'cascade' }),
		createdAt: tsz('created_at').notNull().defaultNow()
	},
	(t) => [primaryKey({ columns: [t.followerId, t.followeeId] }), index('follows_followee').on(t.followeeId)]
);

export const blocks = pgTable(
	'blocks',
	{
		blocker: text('blocker').notNull().references(() => users.id, { onDelete: 'cascade' }),
		blocked: text('blocked').notNull().references(() => users.id, { onDelete: 'cascade' }),
		createdAt: tsz('created_at').notNull().defaultNow()
	},
	(t) => [primaryKey({ columns: [t.blocker, t.blocked] })]
);

export const kudos = pgTable(
	'kudos',
	{
		fromUser: text('from_user').notNull().references(() => users.id, { onDelete: 'cascade' }),
		activityId: bigint('activity_id', { mode: 'number' })
			.notNull()
			.references(() => activity.id, { onDelete: 'cascade' }),
		createdAt: tsz('created_at').notNull().defaultNow()
	},
	(t) => [primaryKey({ columns: [t.fromUser, t.activityId] })]
);

export const notifications = pgTable(
	'notifications',
	{
		id: bigserial('id', { mode: 'number' }).primaryKey(),
		userId: uref(),
		kind: text('kind').notNull(),
		data: jsonb('data').$type<Record<string, unknown>>().notNull().default({}),
		readAt: tsz('read_at'),
		createdAt: tsz('created_at').notNull().defaultNow()
	},
	(t) => [index('notifications_user').on(t.userId, t.createdAt.desc())]
);

export const handleHistory = pgTable('handle_history', {
	handle: text('handle').primaryKey(),
	userId: uref(),
	until: tsz('until').notNull()
});

export const reports = pgTable('reports', {
	id: serial('id').primaryKey(),
	reporter: text('reporter').references(() => users.id, { onDelete: 'set null' }),
	targetKind: text('target_kind').notNull(),
	targetId: text('target_id').notNull(),
	reason: text('reason').notNull().default(''),
	status: text('status').notNull().default('open'),
	createdAt: tsz('created_at').notNull().defaultNow()
});

export const flags = pgTable(
	'flags',
	{
		id: serial('id').primaryKey(),
		userId: uref(),
		kind: text('kind').notNull(),
		courseId: integer('course_id'),
		dayId: integer('day_id'),
		data: jsonb('data').$type<Record<string, unknown>>().notNull().default({}),
		status: text('status').notNull().default('open'),
		createdAt: tsz('created_at').notNull().defaultNow()
	},
	(t) => [index('flags_user').on(t.userId)]
);
