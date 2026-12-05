ALTER TABLE "course_ideas" ADD COLUMN "rejected" boolean DEFAULT false NOT NULL;--> statement-breakpoint
ALTER TABLE "course_ideas" ADD COLUMN "reject_reason" text;--> statement-breakpoint
ALTER TABLE "courses" ADD COLUMN "idea_id" integer;