-- name: ChosenChannels :many
SELECT
	topic,
	channel_id
FROM connections.channels;

-- name: ChooseChannel :exec
INSERT INTO connections.channels (topic, channel_id, chosen_by)
VALUES ($1, $2, $3)
ON CONFLICT (topic) DO UPDATE SET
	channel_id = excluded.channel_id,
	chosen_by = excluded.chosen_by,
	chosen_at = now();
