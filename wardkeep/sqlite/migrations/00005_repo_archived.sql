-- NULL means the repo is active. Nothing to backfill.
ALTER TABLE repos ADD COLUMN archived_at INTEGER;
