-- A chat session is a person talking to a harness on one runner; its chat job
-- (jobs.kind = 'chat') holds the runner's slot. repo_id is NULL until a repo is
-- attached. Events are numbered per session; purging them keeps the row.
CREATE TABLE chat_sessions (
    id TEXT PRIMARY KEY,
    repo_id TEXT REFERENCES repos (id),
    task_id TEXT REFERENCES tasks (id) ON DELETE SET NULL,
    harness TEXT NOT NULL CHECK (harness IN ('claude_code', 'opencode')),
    runner_id TEXT NOT NULL REFERENCES runners (id) ON DELETE CASCADE,
    job_id TEXT REFERENCES jobs (id) ON DELETE SET NULL,
    state TEXT NOT NULL DEFAULT 'idle' CHECK (
        state IN ('idle', 'working', 'asking', 'paused', 'limited', 'stopped')
    ),
    branch TEXT NOT NULL,
    report TEXT NOT NULL DEFAULT '',
    last_seq INTEGER NOT NULL DEFAULT 0,
    created_by TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL,
    stopped_at INTEGER,
    claimed_at INTEGER,
    last_message TEXT NOT NULL DEFAULT '',
    events_purged_at INTEGER,
    limit_next_harness TEXT NOT NULL DEFAULT '',
    limit_resets_at INTEGER,
    handoff_task_id TEXT REFERENCES tasks (id) ON DELETE SET NULL
);
CREATE INDEX idx_chat_sessions_recent ON chat_sessions (created_at DESC);
CREATE INDEX idx_chat_sessions_job ON chat_sessions (job_id);

CREATE TABLE chat_events (
    session_id TEXT NOT NULL REFERENCES chat_sessions (id) ON DELETE CASCADE,
    seq INTEGER NOT NULL,
    kind TEXT NOT NULL,
    payload TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    PRIMARY KEY (session_id, seq)
);
