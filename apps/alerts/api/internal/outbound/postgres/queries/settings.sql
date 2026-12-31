-- name: SlackSettings :one
SELECT slack_webhook_sealed
FROM alerts.settings
WHERE id = true;

-- name: SetSlackWebhook :exec
INSERT INTO alerts.settings (id, slack_webhook_sealed, updated_at)
VALUES (true, sqlc.arg('slack_webhook_sealed'), now())
ON CONFLICT (id) DO UPDATE SET
    slack_webhook_sealed = excluded.slack_webhook_sealed,
    updated_at = now();
