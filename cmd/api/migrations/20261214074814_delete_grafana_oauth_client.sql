-- Grafana is gone; its tokens and grants cascade with the client. Not restored
-- on Down: 00045 seeds it, and Grafana no longer exists.

-- +goose Up
-- +goose StatementBegin
DELETE FROM auth.oauth2_clients
WHERE id = 'grafana';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
SELECT 1;
-- +goose StatementEnd
