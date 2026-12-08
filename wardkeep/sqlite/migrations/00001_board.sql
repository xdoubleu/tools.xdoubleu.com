CREATE TABLE repos (
    id TEXT PRIMARY KEY,
    owner TEXT NOT NULL,
    name TEXT NOT NULL,
    default_branch TEXT NOT NULL DEFAULT 'main',
    time_limit_minutes INTEGER NOT NULL DEFAULT 60
    CHECK (time_limit_minutes BETWEEN 1 AND 1440),
    auto_pickup INTEGER NOT NULL DEFAULT 0,
    require_review INTEGER NOT NULL DEFAULT 0,
    sentry_project TEXT NOT NULL DEFAULT '',
    red_pr_label TEXT NOT NULL DEFAULT '',
    red_pr_branch_prefix TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);

-- GitHub owner and repo names are case-insensitive.
CREATE UNIQUE INDEX idx_repos_owner_name
ON repos (owner COLLATE NOCASE, name COLLATE NOCASE);

-- Timestamps are unix microseconds; labels and task_numbers are JSON arrays.
CREATE TABLE tasks (
    id TEXT PRIMARY KEY,
    number INTEGER NOT NULL UNIQUE,
    repo_id TEXT NOT NULL REFERENCES repos (id),
    title TEXT NOT NULL,
    body TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'backlog' CHECK (
        status IN (
            'backlog', 'waiting', 'ready', 'in_progress', 'in_review',
            'needs_you', 'testing', 'done'
        )
    ),
    priority TEXT NOT NULL DEFAULT 'p2' CHECK (priority IN ('p0', 'p1', 'p2')),
    labels TEXT NOT NULL DEFAULT '[]',
    created_by TEXT NOT NULL,
    body_edited_by TEXT NOT NULL,
    body_edited_channel TEXT NOT NULL,
    ready_title TEXT,
    ready_body TEXT,
    pickup_blocked TEXT NOT NULL DEFAULT '',
    merge_sha TEXT NOT NULL DEFAULT '',
    reporter_id TEXT,
    reporter_notified_at INTEGER,
    runner_id TEXT,
    runner_branch TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);
CREATE INDEX idx_tasks_status_updated ON tasks (status, updated_at DESC);
CREATE INDEX idx_tasks_repo ON tasks (repo_id);

CREATE TABLE task_comments (
    id TEXT PRIMARY KEY,
    task_id TEXT NOT NULL REFERENCES tasks (id) ON DELETE CASCADE,
    author TEXT NOT NULL,
    body TEXT NOT NULL,
    created_at INTEGER NOT NULL
);
CREATE INDEX idx_task_comments_task ON task_comments (task_id, created_at);

CREATE TABLE task_wait (
    task_id TEXT PRIMARY KEY REFERENCES tasks (id) ON DELETE CASCADE,
    kind TEXT NOT NULL CHECK (kind IN ('tasks', 'deploy', 'owner', 'pull_request')),
    task_numbers TEXT NOT NULL DEFAULT '[]',
    text TEXT NOT NULL,
    review_at INTEGER,
    set_by TEXT NOT NULL,
    set_at INTEGER NOT NULL,
    pr_url TEXT NOT NULL DEFAULT '',
    branch TEXT NOT NULL DEFAULT '',
    head_sha TEXT NOT NULL DEFAULT '',
    resume_count INTEGER NOT NULL DEFAULT 0,
    parked_at INTEGER
);

CREATE TABLE task_signals (
    task_id TEXT NOT NULL REFERENCES tasks (id) ON DELETE CASCADE,
    source TEXT NOT NULL,
    external_id TEXT NOT NULL,
    url TEXT NOT NULL DEFAULT '',
    state TEXT NOT NULL DEFAULT 'open' CHECK (state IN ('open', 'closed')),
    closed_at INTEGER,
    closed_reason TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL,
    PRIMARY KEY (task_id, source, external_id)
);

-- One row, always id 1.
CREATE TABLE board_settings (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    pickup_paused INTEGER NOT NULL DEFAULT 0,
    image_digest TEXT NOT NULL DEFAULT '',
    path_rules_backfilled INTEGER NOT NULL DEFAULT 0
);
INSERT INTO board_settings (id) VALUES (1);
