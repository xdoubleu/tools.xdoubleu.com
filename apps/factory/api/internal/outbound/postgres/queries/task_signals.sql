-- name: ObserveSignal :exec
INSERT INTO factory.task_signals (task_id, source, external_id, url)
VALUES ($1, $2, $3, $4)
ON CONFLICT (task_id, source, external_id) DO UPDATE SET
	url = excluded.url,
	updated_at = now()
WHERE excluded.url <> ''
	AND factory.task_signals.url IS DISTINCT FROM excluded.url;
