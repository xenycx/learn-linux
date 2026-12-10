CREATE TABLE IF NOT EXISTS "tutor_questions" (
	"id" serial PRIMARY KEY NOT NULL,
	"user_id" text NOT NULL REFERENCES "users"("id") ON DELETE cascade,
	"course_id" integer,
	"day_id" integer,
	"lang" text DEFAULT 'ka' NOT NULL,
	"selection" text DEFAULT '' NOT NULL,
	"question" text DEFAULT '' NOT NULL,
	"tokens" integer DEFAULT 0 NOT NULL,
	"cost_usd" real DEFAULT 0 NOT NULL,
	"created_at" timestamp with time zone DEFAULT now() NOT NULL
);
--> statement-breakpoint
CREATE INDEX IF NOT EXISTS "tutor_questions_created_idx" ON "tutor_questions" ("created_at");
