-- +goose Up
-- +goose StatementBegin
-- One Pocket ID account per person, linked by that person while signed in.
CREATE TABLE auth.pocket_id_links (
    user_id UUID PRIMARY KEY REFERENCES auth.users (id) ON DELETE CASCADE,
    subject TEXT NOT NULL UNIQUE,
    username TEXT NOT NULL,
    linked_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE auth.pocket_id_links;
-- +goose StatementEnd
