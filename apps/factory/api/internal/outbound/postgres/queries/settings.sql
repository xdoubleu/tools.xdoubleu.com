-- name: PickupPaused :one
SELECT COALESCE((SELECT pickup_paused FROM factory.board_settings -- single-row
), false)::bool;

-- name: ImageDigest :one
SELECT COALESCE((SELECT image_digest FROM factory.board_settings -- single-row
), '')::text;

-- name: SetImageDigest :exec
INSERT INTO factory.board_settings (id, image_digest) VALUES (true, $1)
ON CONFLICT (id) DO UPDATE SET image_digest = excluded.image_digest;

-- name: SetPickupPaused :exec
INSERT INTO factory.board_settings (id, pickup_paused) VALUES (true, $1)
ON CONFLICT (id) DO UPDATE SET pickup_paused = excluded.pickup_paused;

-- name: PathRulesBackfilled :one
SELECT COALESCE((SELECT path_rules_backfilled
	FROM factory.board_settings -- single-row
), false)::bool;

-- name: SetPathRulesBackfilled :exec
INSERT INTO factory.board_settings (id, path_rules_backfilled) VALUES
    (true, true)
ON CONFLICT (id) DO UPDATE SET path_rules_backfilled = true;
