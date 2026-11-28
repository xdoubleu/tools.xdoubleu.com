-- +goose Up
-- +goose StatementBegin
-- A limited chat hit its harness's usage limit and offers a switch. The next
-- harness and the reset time are kept so a reload still shows the offer; both are
-- cleared when the chat leaves the state.
ALTER TABLE factory.chat_sessions
DROP CONSTRAINT IF EXISTS chat_sessions_state_check;
ALTER TABLE factory.chat_sessions
ADD CONSTRAINT chat_sessions_state_check CHECK (
    state IN ('idle', 'working', 'asking', 'paused', 'limited', 'stopped')
);

ALTER TABLE factory.chat_sessions
ADD COLUMN IF NOT EXISTS limit_next_harness TEXT NOT NULL DEFAULT '';
ALTER TABLE factory.chat_sessions
ADD COLUMN IF NOT EXISTS limit_resets_at TIMESTAMPTZ;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
UPDATE factory.chat_sessions SET state = 'idle'
WHERE state = 'limited';
ALTER TABLE factory.chat_sessions DROP COLUMN IF EXISTS limit_resets_at;
ALTER TABLE factory.chat_sessions DROP COLUMN IF EXISTS limit_next_harness;
ALTER TABLE factory.chat_sessions
DROP CONSTRAINT IF EXISTS chat_sessions_state_check;
ALTER TABLE factory.chat_sessions
ADD CONSTRAINT chat_sessions_state_check CHECK (
    state IN ('idle', 'working', 'asking', 'paused', 'stopped')
);
-- +goose StatementEnd
