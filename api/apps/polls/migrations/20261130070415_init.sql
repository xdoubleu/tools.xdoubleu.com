-- +goose Up
-- +goose StatementBegin
CREATE SCHEMA IF NOT EXISTS polls;

CREATE TABLE IF NOT EXISTS polls.polls (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_user_id TEXT NOT NULL,
    title TEXT NOT NULL,
    share_token TEXT NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_polls_owner ON polls.polls (
    owner_user_id, created_at DESC
);

CREATE TABLE IF NOT EXISTS polls.options (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    poll_id UUID NOT NULL REFERENCES polls.polls (id) ON DELETE CASCADE,
    starts_at TIMESTAMPTZ NOT NULL,
    UNIQUE (poll_id, starts_at)
);

CREATE TABLE IF NOT EXISTS polls.votes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    poll_id UUID NOT NULL REFERENCES polls.polls (id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    -- SHA-256 of the vote secret; the secret itself is never stored.
    secret_hash TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_votes_poll ON polls.votes (poll_id, created_at);

CREATE TABLE IF NOT EXISTS polls.vote_answers (
    vote_id UUID NOT NULL REFERENCES polls.votes (id) ON DELETE CASCADE,
    option_id UUID NOT NULL REFERENCES polls.options (id) ON DELETE CASCADE,
    answer TEXT NOT NULL CHECK (answer IN ('yes', 'maybe', 'no')),
    PRIMARY KEY (vote_id, option_id)
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP SCHEMA IF EXISTS polls CASCADE;
-- +goose StatementEnd
