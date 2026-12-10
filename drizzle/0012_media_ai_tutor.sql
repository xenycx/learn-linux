CREATE TABLE "user_media" (
	"user_id" text NOT NULL REFERENCES "users"("id") ON DELETE cascade,
	"kind" text NOT NULL,
	"mime" text NOT NULL,
	"data" bytea NOT NULL,
	"updated_at" timestamp with time zone DEFAULT now() NOT NULL,
	PRIMARY KEY ("user_id", "kind")
);
--> statement-breakpoint
ALTER TABLE "users" ADD COLUMN "oauth_avatar" text;--> statement-breakpoint
ALTER TABLE "users" ADD COLUMN "banner_img" text DEFAULT '' NOT NULL;--> statement-breakpoint
UPDATE "users" SET "oauth_avatar" = "avatar";--> statement-breakpoint
CREATE TABLE "ai_providers" (
	"id" serial PRIMARY KEY NOT NULL,
	"name" text NOT NULL,
	"kind" text DEFAULT 'openai' NOT NULL,
	"base_url" text DEFAULT '' NOT NULL,
	"model" text NOT NULL,
	"api_key" text DEFAULT '' NOT NULL,
	"price_in" real DEFAULT 0 NOT NULL,
	"price_cached" real DEFAULT 0 NOT NULL,
	"price_out" real DEFAULT 0 NOT NULL,
	"created_at" timestamp with time zone DEFAULT now() NOT NULL
);
--> statement-breakpoint
ALTER TABLE "ai_calls" ADD COLUMN "user_id" text;--> statement-breakpoint
ALTER TABLE "ai_calls" ADD COLUMN "purpose" text DEFAULT '' NOT NULL;--> statement-breakpoint
ALTER TABLE "ai_calls" ADD COLUMN "provider" text DEFAULT '' NOT NULL;--> statement-breakpoint
CREATE INDEX "ai_calls_user_idx" ON "ai_calls" ("user_id", "created_at") WHERE "user_id" IS NOT NULL;--> statement-breakpoint
CREATE TABLE "ai_limits" (
	"user_id" text PRIMARY KEY NOT NULL REFERENCES "users"("id") ON DELETE cascade,
	"five_hour" integer,
	"daily" integer,
	"weekly" integer,
	"blocked" boolean DEFAULT false NOT NULL,
	"updated_at" timestamp with time zone DEFAULT now() NOT NULL
);
