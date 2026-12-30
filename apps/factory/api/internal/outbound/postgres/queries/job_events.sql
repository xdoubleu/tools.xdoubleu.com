-- name: JobEventsAfter :many
SELECT
job_id,
seq,
kind,
payload,
created_at
FROM factory.job_events
WHERE job_id = $1 AND seq > $2
ORDER BY seq LIMIT $3;

-- name: LastJobEvents :many
SELECT
job_id,
seq,
kind,
payload,
created_at
FROM (
	SELECT
job_id,
seq,
kind,
payload,
created_at
	FROM factory.job_events
	WHERE job_id = $1
	ORDER BY seq DESC LIMIT $2
) AS tail
ORDER BY seq;

-- name: DeleteJobEventsBefore :execrows
DELETE FROM factory.job_events
WHERE created_at < $1;
