-- The runner's own repo allowlist is gone: the board's repos are the only config.
ALTER TABLE runners DROP COLUMN repos;
