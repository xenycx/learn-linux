-- AI helper: "Clear used" on /admin/tutor. Only calls after used_from count against a learner's limits.
ALTER TABLE "ai_limits" ADD COLUMN IF NOT EXISTS "used_from" timestamp with time zone;
