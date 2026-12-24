-- +goose Up
-- +goose StatementBegin
-- A job a Grafana or PostHog alert queued keeps the alert and, for a critical
-- one, the Slack thread its progress is posted to. alert_key is rule plus
-- fingerprint. No backfill: no existing job came from an alert.
ALTER TABLE factory.jobs
ADD COLUMN IF NOT EXISTS alert_key TEXT NOT NULL DEFAULT '',
ADD COLUMN IF NOT EXISTS alert_context TEXT NOT NULL DEFAULT '',
ADD COLUMN IF NOT EXISTS slack_channel TEXT NOT NULL DEFAULT '',
ADD COLUMN IF NOT EXISTS slack_thread_ts TEXT NOT NULL DEFAULT '';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE factory.jobs
DROP COLUMN IF EXISTS alert_key,
DROP COLUMN IF EXISTS alert_context,
DROP COLUMN IF EXISTS slack_channel,
DROP COLUMN IF EXISTS slack_thread_ts;
-- +goose StatementEnd
