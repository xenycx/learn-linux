CREATE TABLE IF NOT EXISTS "oracle_accounts" (
  "user_id" text PRIMARY KEY NOT NULL REFERENCES "users"("id") ON DELETE cascade,
  "username" text NOT NULL UNIQUE,
  "password" text NOT NULL,
  "epoch" bigint NOT NULL,
  "created_at" timestamp with time zone DEFAULT now() NOT NULL,
  "last_at" timestamp with time zone DEFAULT now() NOT NULL
);
--> statement-breakpoint
INSERT INTO "subjects" ("id","title","tagline","summary","accent","glyph","practice","pack","status","position","settings")
VALUES ('oracle',
  '{"en":"Oracle SQL","ka":"Oracle SQL"}',
  '{"en":"A real Oracle database and sqlplus in your browser.","ka":"ნამდვილი Oracle ბაზა და sqlplus შენს ბრაუზერში."}',
  '{"en":"Write SQL and PL/SQL in sqlplus against a real Oracle database. Build tables, queries, procedures and DB links between two databases.","ka":"წერე SQL და PL/SQL sqlplus-ში ნამდვილ Oracle ბაზაზე. ააწყე ცხრილები, მოთხოვნები, პროცედურები და DB link-ები ორ ბაზას შორის."}',
  '#ff6fae', 'ora', 'oracle', 'oracle', 'building', 30, '{"autopilot":true}')
ON CONFLICT ("id") DO NOTHING;
