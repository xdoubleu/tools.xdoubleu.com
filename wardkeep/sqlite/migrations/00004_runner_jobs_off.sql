-- Empty means the jobs run, or the runner never reported. Nothing to backfill.
ALTER TABLE runners ADD COLUMN jobs_off TEXT NOT NULL DEFAULT '';
