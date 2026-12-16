-- +goose Up
-- +goose StatementBegin
-- 'seen' marks a pick logged as done in its app. No backfill: existing rows
-- keep the values the old check allowed.
ALTER TABLE taste.recommendations
DROP CONSTRAINT IF EXISTS recommendations_feedback_check;
ALTER TABLE taste.recommendations
ADD CONSTRAINT recommendations_feedback_check
CHECK (feedback IN ('', 'hit', 'miss', 'not_interested', 'known', 'seen'));
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
UPDATE taste.recommendations SET feedback = 'known'
WHERE feedback = 'seen';
ALTER TABLE taste.recommendations
DROP CONSTRAINT IF EXISTS recommendations_feedback_check;
ALTER TABLE taste.recommendations
ADD CONSTRAINT recommendations_feedback_check
CHECK (feedback IN ('', 'hit', 'miss', 'not_interested', 'known'));
-- +goose StatementEnd
