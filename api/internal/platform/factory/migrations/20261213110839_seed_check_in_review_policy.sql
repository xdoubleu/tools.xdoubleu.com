-- +goose Up
-- +goose StatementBegin
-- Seed: check-in's PRs wait for the owner's review; other repos keep auto-merge.
UPDATE factory.repos SET require_review = true
WHERE lower(name) = 'check-in';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
UPDATE factory.repos SET require_review = false
WHERE lower(name) = 'check-in';
-- +goose StatementEnd
