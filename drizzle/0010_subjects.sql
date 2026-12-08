CREATE TABLE "subjects" (
	"id" text PRIMARY KEY NOT NULL,
	"title" jsonb NOT NULL,
	"tagline" jsonb DEFAULT '{}'::jsonb NOT NULL,
	"summary" jsonb DEFAULT '{}'::jsonb NOT NULL,
	"accent" text DEFAULT '#ffb547' NOT NULL,
	"glyph" text DEFAULT '>_' NOT NULL,
	"practice" text DEFAULT 'vm' NOT NULL,
	"pack" text DEFAULT 'generic' NOT NULL,
	"scope" text DEFAULT '' NOT NULL,
	"foundation" text DEFAULT '' NOT NULL,
	"status" text DEFAULT 'draft' NOT NULL,
	"position" integer DEFAULT 0 NOT NULL,
	"settings" jsonb DEFAULT '{}'::jsonb NOT NULL,
	"created_at" timestamp with time zone DEFAULT now() NOT NULL
);
--> statement-breakpoint
INSERT INTO "subjects" ("id", "title", "tagline", "accent", "glyph", "practice", "pack", "status", "position", "settings")
VALUES ('linux', '{"en": "Linux", "ka": "Linux"}', '{"en": "A real Rocky Linux 9 in your browser.", "ka": "ნამდვილი Rocky Linux 9 შენს ბრაუზერში."}',
	'#ffb547', '>_', 'vm', 'linux', 'live', 0, '{"autopilot": true}');
--> statement-breakpoint
ALTER TABLE "courses" ADD COLUMN "subject_id" text DEFAULT 'linux' NOT NULL REFERENCES "subjects"("id");--> statement-breakpoint
ALTER TABLE "course_ideas" ADD COLUMN "subject_id" text DEFAULT 'linux' NOT NULL REFERENCES "subjects"("id");--> statement-breakpoint
ALTER TABLE "concepts" ADD COLUMN "subject_id" text DEFAULT 'linux' NOT NULL;--> statement-breakpoint
ALTER TABLE "review_workbooks" ADD COLUMN "subject_id" text DEFAULT 'linux' NOT NULL;--> statement-breakpoint
ALTER TABLE "autopilot_log" ADD COLUMN "subject_id" text;--> statement-breakpoint
ALTER TABLE "certificates" ADD COLUMN "subject_id" text DEFAULT 'linux' NOT NULL;--> statement-breakpoint
ALTER TABLE "glossary" ADD COLUMN "subject_id" text DEFAULT '*' NOT NULL;--> statement-breakpoint
CREATE TABLE "user_subjects" (
	"user_id" text NOT NULL REFERENCES "users"("id") ON DELETE cascade,
	"subject_id" text NOT NULL REFERENCES "subjects"("id"),
	"started_at" timestamp with time zone DEFAULT now() NOT NULL,
	"last_at" timestamp with time zone DEFAULT now() NOT NULL,
	CONSTRAINT "user_subjects_pk" PRIMARY KEY ("user_id", "subject_id")
);
--> statement-breakpoint
CREATE INDEX "courses_subject" ON "courses" USING btree ("subject_id", "published");--> statement-breakpoint
CREATE INDEX "course_ideas_subject" ON "course_ideas" USING btree ("subject_id", "used");
