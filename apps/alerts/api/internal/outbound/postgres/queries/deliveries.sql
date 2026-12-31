-- name: InsertDelivery :one
INSERT INTO alerts.deliveries (
    received_at, source, rule, fingerprint, severity, summary, source_url,
    labels, destination, status, error, result
)
VALUES (
    sqlc.arg('received_at'),
    sqlc.arg('source'),
    sqlc.arg('rule'),
    sqlc.arg('fingerprint'),
    sqlc.arg('severity'),
    sqlc.arg('summary'),
    sqlc.arg('source_url'),
    sqlc.arg('labels')::jsonb,
    sqlc.arg('destination'),
    sqlc.arg('status'),
    sqlc.arg('error'),
    sqlc.arg('result')
)
RETURNING id::text, received_at;

-- name: ListDeliveries :many
SELECT
    id::text,
    received_at,
    source,
    rule,
    fingerprint,
    severity,
    summary,
    source_url,
    labels,
    destination,
    status,
    error,
    result
FROM alerts.deliveries
ORDER BY received_at DESC, id DESC
LIMIT sqlc.arg('limit');
