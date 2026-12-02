CREATE TABLE "day_versions" (
	"id" serial PRIMARY KEY NOT NULL,
	"day_id" integer NOT NULL,
	"version" integer NOT NULL,
	"workbook" jsonb NOT NULL,
	"source" text NOT NULL,
	"created_at" timestamp with time zone DEFAULT now() NOT NULL
);
--> statement-breakpoint
ALTER TABLE "day_versions" ADD CONSTRAINT "day_versions_day_id_course_days_id_fk" FOREIGN KEY ("day_id") REFERENCES "public"."course_days"("id") ON DELETE cascade ON UPDATE no action;--> statement-breakpoint
CREATE INDEX "day_versions_day" ON "day_versions" USING btree ("day_id","version");