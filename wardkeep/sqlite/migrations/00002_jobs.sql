-- repos holds a runner's allowlist as a JSON array; NULL is "never reported".
CREATE TABLE runners (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    token_hash TEXT UNIQUE,
    pairing_hash TEXT UNIQUE,
    pairing_expires_at INTEGER,
    created_by TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    paired_at INTEGER,
    last_seen INTEGER,
    version TEXT NOT NULL DEFAULT '',
    revoked_at INTEGER,
    repos TEXT,
    max_jobs INTEGER NOT NULL DEFAULT 1
);

-- One active (paired or still pairing) runner at a time.
CREATE UNIQUE INDEX idx_runners_one_active ON runners ((1)) WHERE revoked_at IS NULL;

-- task_id is NULL for a routine's job, repo_id for a repo-less chat's.
CREATE TABLE jobs (
    id TEXT PRIMARY KEY,
    task_id TEXT REFERENCES tasks (id) ON DELETE CASCADE,
    repo_id TEXT REFERENCES repos (id),
    harness TEXT NOT NULL DEFAULT '' CHECK (harness IN ('', 'claude_code', 'opencode')),
    model TEXT NOT NULL DEFAULT '',
    prompt TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'queued' CHECK (
        status IN ('queued', 'running', 'succeeded', 'failed', 'cancelled', 'lost')
    ),
    kind TEXT NOT NULL DEFAULT 'task' CHECK (kind IN ('task', 'chat')),
    routine TEXT NOT NULL DEFAULT '',
    branch TEXT NOT NULL,
    session_id TEXT NOT NULL DEFAULT '',
    outcome TEXT NOT NULL DEFAULT '',
    created_by TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    started_at INTEGER,
    last_check_in INTEGER,
    finished_at INTEGER,
    pr_url TEXT NOT NULL DEFAULT '',
    pr_state TEXT NOT NULL DEFAULT '' CHECK (pr_state IN ('', 'open', 'merged', 'closed')),
    pr_ci TEXT NOT NULL DEFAULT '' CHECK (pr_ci IN ('', 'pending', 'passing', 'failing')),
    pr_review TEXT NOT NULL DEFAULT '' CHECK (
        pr_review IN ('', 'approved', 'changes_requested')
    ),
    pr_checked_at INTEGER,
    first_pr_ci TEXT CHECK (first_pr_ci IN ('passing', 'failing')),
    runner_id TEXT REFERENCES runners (id) ON DELETE SET NULL,
    parent_job_id TEXT REFERENCES jobs (id) ON DELETE SET NULL,
    limited INTEGER NOT NULL DEFAULT 0,
    limit_resets_at INTEGER,
    finished_harness TEXT NOT NULL DEFAULT '',
    finished_model TEXT NOT NULL DEFAULT '',
    alert_key TEXT NOT NULL DEFAULT '',
    alert_context TEXT NOT NULL DEFAULT '',
    slack_channel TEXT NOT NULL DEFAULT '',
    slack_thread_ts TEXT NOT NULL DEFAULT '',
    agent_seconds REAL,
    gates_seconds REAL,
    publish_seconds REAL,
    ci_seconds REAL,
    merge_seconds REAL,
    total_seconds REAL,
    gate_retries INTEGER,
    push_retries INTEGER,
    ci_retries INTEGER
);
CREATE INDEX idx_jobs_queue ON jobs (created_at) WHERE status = 'queued';
CREATE INDEX idx_jobs_task ON jobs (task_id, created_at DESC);
CREATE INDEX idx_jobs_routine ON jobs (routine, created_at DESC) WHERE routine <> '';
CREATE UNIQUE INDEX idx_jobs_one_active_per_task
ON jobs (task_id) WHERE status IN ('queued', 'running');
CREATE UNIQUE INDEX idx_jobs_one_active_per_routine
ON jobs (routine) WHERE routine <> '' AND status IN ('queued', 'running');

CREATE TABLE job_events (
    job_id TEXT NOT NULL REFERENCES jobs (id) ON DELETE CASCADE,
    seq INTEGER NOT NULL,
    kind TEXT NOT NULL,
    payload TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    PRIMARY KEY (job_id, seq)
);
CREATE INDEX idx_job_events_created ON job_events (created_at);

CREATE TABLE linked_pull_requests (
    url TEXT NOT NULL,
    task_id TEXT NOT NULL REFERENCES tasks (id) ON DELETE CASCADE,
    state TEXT NOT NULL,
    ci TEXT NOT NULL DEFAULT '',
    review TEXT NOT NULL DEFAULT '',
    mergeable TEXT NOT NULL DEFAULT '',
    unmergeable_since INTEGER,
    checked_at INTEGER NOT NULL,
    PRIMARY KEY (url, task_id)
);
CREATE INDEX idx_linked_pull_requests_task ON linked_pull_requests (task_id);

CREATE TABLE lingering_pull_requests (
    url TEXT PRIMARY KEY,
    repo_id TEXT NOT NULL REFERENCES repos (id) ON DELETE CASCADE,
    number INTEGER NOT NULL,
    branch TEXT NOT NULL,
    head_sha TEXT NOT NULL,
    lingering INTEGER NOT NULL,
    reason TEXT NOT NULL DEFAULT '' CHECK (reason IN ('', 'conflicting', 'ci_failed')),
    failed_head_sha TEXT NOT NULL DEFAULT '',
    tried_head_sha TEXT NOT NULL DEFAULT '',
    checked_at INTEGER NOT NULL
);
CREATE INDEX idx_lingering_pull_requests_repo ON lingering_pull_requests (repo_id);

CREATE TABLE routines (
    name TEXT PRIMARY KEY,
    repo_id TEXT NOT NULL REFERENCES repos (id),
    enabled INTEGER NOT NULL DEFAULT 0,
    interval_minutes INTEGER NOT NULL DEFAULT 0 CHECK (interval_minutes >= 0),
    created_at INTEGER NOT NULL,
    updated_by TEXT NOT NULL DEFAULT ''
);

CREATE TABLE ci_agreements (
    repo_owner TEXT NOT NULL,
    repo_name TEXT NOT NULL,
    sha TEXT NOT NULL,
    local_passed INTEGER,
    ci_passed INTEGER,
    compared_at INTEGER,
    created_at INTEGER NOT NULL,
    PRIMARY KEY (repo_owner, repo_name, sha)
);
