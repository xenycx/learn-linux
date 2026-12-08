CREATE TABLE "cast_families" (
	"subject_id" text NOT NULL REFERENCES "subjects"("id") ON DELETE cascade,
	"key" text NOT NULL,
	"title" jsonb DEFAULT '{}'::jsonb NOT NULL,
	"colour" text NOT NULL,
	"position" integer DEFAULT 0 NOT NULL,
	CONSTRAINT "cast_families_pk" PRIMARY KEY ("subject_id", "key")
);
--> statement-breakpoint
CREATE TABLE "cast_members" (
	"subject_id" text NOT NULL REFERENCES "subjects"("id") ON DELETE cascade,
	"name" text NOT NULL,
	"family" text NOT NULL,
	"line" jsonb DEFAULT '{}'::jsonb NOT NULL,
	"year" integer DEFAULT 0 NOT NULL,
	"hidden" boolean DEFAULT false NOT NULL,
	"position" integer DEFAULT 0 NOT NULL,
	"created_at" timestamp with time zone DEFAULT now() NOT NULL,
	CONSTRAINT "cast_members_pk" PRIMARY KEY ("subject_id", "name")
);
