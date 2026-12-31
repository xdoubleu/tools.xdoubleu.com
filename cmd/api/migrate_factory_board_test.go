package main

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	factory "tools.xdoubleu.com/apps/factory/api"
	todos "tools.xdoubleu.com/apps/todos/api"
	"tools.xdoubleu.com/kit/api/logging"
	"tools.xdoubleu.com/platform/api/config"
)

const (
	factoryProjectID = "f0000000-0000-4000-8000-000000000001"
	factoryHookID    = "f0000000-0000-4000-8000-000000000201"
	factoryOwner     = "system:factory"
)

type factoryBoardMove struct {
	oldName, newName string
	old, own         *pgxpool.Pool
}

func newFactoryBoardMove(t *testing.T) *factoryBoardMove {
	t.Helper()
	_, oldName := serviceDBNames(t)
	role, newName := serviceDBNames(t)
	_, err := testApp.db.Exec(t.Context(), "CREATE DATABASE "+oldName)
	require.NoError(t, err)
	ensureServiceDB(t, role, newName)
	m := &factoryBoardMove{
		oldName: oldName,
		newName: newName,
		old:     serviceDBPool(t, "", oldName),
		own:     serviceDBPool(t, role, newName),
	}
	//nolint:exhaustruct // only its migrations are used
	require.NoError(t, factory.New(t.Context(), nil, logging.NewNopLogger(),
		config.Config{}, m.old).ApplyMigrations(t.Context(), m.old))
	//nolint:exhaustruct // only its migrations are used
	require.NoError(t, todos.New(t.Context(), nil, logging.NewNopLogger(),
		config.Config{}, m.own).ApplyMigrations(t.Context(), m.own))
	return m
}

// seedFactoryBoard is the legacy board: a task in every status, waits that
// change a waiting task's section, comments, labels, signals, linked pull
// requests and jobs.
//
//nolint:funlen // the legacy fixture is one seed
func (m *factoryBoardMove) seed(t *testing.T) {
	t.Helper()
	var repoID string
	require.NoError(t, m.old.QueryRow(t.Context(),
		"SELECT id::text FROM factory.repos"+
			" WHERE owner = 'xdoubleu' AND name = 'tools.xdoubleu.com'").
		Scan(&repoID))
	exec1(t, m.old, strings.ReplaceAll(`
		INSERT INTO factory.tasks (
			id, title, body, status, priority, labels, created_by,
			body_edited_by, body_edited_channel, repo_id, number,
			created_at, updated_at, pickup_blocked, merge_sha,
			reporter_id, reporter_notified_at
		) VALUES
		('11111111-1111-4111-8111-111111111111', 'Legacy review',
		 '## Root cause' || E'\n' || 'Something broke.',
		 'in_review', 'p0', ARRAY['bug', 'Platform', 'bug', ' spaced '],
		 'human:alice', 'agent:claude', 'mcp',
		 REPO_ID, 101,
		 '2026-12-01T10:00:00Z', '2026-12-01T12:00:00Z',
		 'needs-human', 'deadbeef', 'user-1', '2026-12-01T13:00:00Z'),
		('22222222-2222-4222-8222-222222222222', 'Legacy done', 'Finished',
		 'done', 'p2', '{}', 'human:alice', 'human:alice', 'browser',
		 REPO_ID, 102,
		 '2026-12-02T09:00:00Z', '2026-12-02T12:00:00Z',
		 '', '', NULL, NULL),
		('33333333-3333-4333-8333-333333333333', 'Waiting on owner', '',
		 'waiting', 'p1', ARRAY['enhancement'], 'human:bob',
		 'human:bob', 'browser',
		 REPO_ID, 103,
		 '2026-12-03T09:00:00Z', '2026-12-03T10:00:00Z',
		 '', '', NULL, NULL),
		('44444444-4444-4444-8444-444444444444', 'Waiting with no wait', '',
		 'waiting', 'p2', '{}', 'human:bob', 'human:bob', 'browser',
		 REPO_ID, 104,
		 '2026-12-04T09:00:00Z', '2026-12-04T10:00:00Z',
		 '', '', NULL, NULL),
		('55555555-5555-4555-8555-555555555555', 'Waiting on T-101', '',
		 'waiting', 'p2', '{}', 'human:bob', 'human:bob', 'browser',
		 REPO_ID, 105,
		 '2026-12-05T09:00:00Z', '2026-12-05T10:00:00Z',
		 '', '', NULL, NULL),
		('66666666-6666-4666-8666-666666666666', 'Waiting on deploy', '',
		 'waiting', 'p2', '{}', 'human:bob', 'human:bob', 'browser',
		 REPO_ID, 106,
		 '2026-12-06T09:00:00Z', '2026-12-06T10:00:00Z',
		 '', '', NULL, NULL),
		('77777777-7777-4777-8777-777777777777', 'Backlog card', '',
		 'backlog', 'p2', '{}', 'human:alice', 'human:alice', 'browser',
		 REPO_ID, 107,
		 '2026-12-07T09:00:00Z', '2026-12-07T10:00:00Z',
		 '', '', NULL, NULL),
		('88888888-8888-4888-8888-888888888888', 'Ready card', '',
		 'ready', 'p1', '{}', 'human:alice', 'human:alice', 'browser',
		 REPO_ID, 108,
		 '2026-12-08T09:00:00Z', '2026-12-08T10:00:00Z',
		 '', '', NULL, NULL),
		('99999999-9999-4999-8999-999999999999', 'In progress card', '',
		 'in_progress', 'p2', '{}', 'human:alice', 'human:alice', 'browser',
		 REPO_ID, 109,
		 '2026-12-09T09:00:00Z', '2026-12-09T10:00:00Z',
		 '', '', NULL, NULL),
		('aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa', 'Needs you card', '',
		 'needs_you', 'p1', '{}', 'human:alice', 'human:alice', 'browser',
		 REPO_ID, 110,
		 '2026-12-10T09:00:00Z', '2026-12-10T10:00:00Z',
		 '', '', NULL, NULL),
		('bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb', 'Testing card', '',
		 'testing', 'p2', '{}', 'human:alice', 'human:alice', 'browser',
		 REPO_ID, 111,
		 '2026-12-11T09:00:00Z', '2026-12-11T10:00:00Z',
		 '', '', NULL, NULL);

		INSERT INTO factory.task_wait (
			task_id, kind, task_numbers, text, review_at, set_by, set_at,
			pr_url, branch, head_sha, resume_count, parked_at
		) VALUES
		('11111111-1111-4111-8111-111111111111', 'pull_request',
		 ARRAY[99, 100]::bigint[], 'Waiting for review',
		 '2026-12-02T00:00:00Z', 'human:alice', '2026-12-01T11:00:00Z',
		 'https://github.com/xdoubleu/tools.xdoubleu.com/pull/2001',
		 'feat/legacy', 'abc123', 2, '2026-12-01T12:00:00Z'),
		('33333333-3333-4333-8333-333333333333', 'owner', '{}'::bigint[],
		 'Owner check', NULL, 'human:bob', '2026-12-03T10:00:00Z',
		 '', '', '', 0, NULL),
		('55555555-5555-4555-8555-555555555555', 'tasks',
		 ARRAY[101]::bigint[], 'waiting on T-101', NULL,
		 'system:waiting', '2026-12-05T10:00:00Z',
		 '', '', '', 0, NULL),
		('66666666-6666-4666-8666-666666666666', 'deploy', '{}'::bigint[],
		 'waiting on deploy', NULL, 'human:alice', '2026-12-06T10:00:00Z',
		 '', '', '', 0, NULL);

		INSERT INTO factory.task_comments (id, task_id, author, body, created_at)
		VALUES
		('c1111111-1111-4111-8111-111111111111',
		 '11111111-1111-4111-8111-111111111111', 'human:alice',
		 'Looks good to me.', '2026-12-01T10:30:00Z'),
		('c2222222-2222-4222-8222-222222222222',
		 '11111111-1111-4111-8111-111111111111', 'agent:claude',
		 'Pushed a fix.', '2026-12-01T11:00:00Z'),
		('c3333333-3333-4333-8333-333333333333',
		 '22222222-2222-4222-8222-222222222222', 'human:alice',
		 'Done.', '2026-12-02T12:00:00Z');

		INSERT INTO factory.task_signals (
			id, task_id, source, external_id, url, state, closed_at,
			closed_reason, created_at, updated_at
		) VALUES
		('d1111111-1111-4111-8111-111111111111',
		 '11111111-1111-4111-8111-111111111111', 'sentry', 'TOOLS-42',
		 'https://sentry.io/issues/42', 'closed', '2026-12-03T10:00:00Z',
		 'fixed', '2026-12-01T10:00:00Z', '2026-12-03T10:00:00Z'),
		('d2222222-2222-4222-8222-222222222222',
		 '11111111-1111-4111-8111-111111111111', 'dependabot',
		 'GHSA-1234', 'https://github.com/advisories/GHSA-1234', 'open',
		 NULL, '', '2026-12-01T10:05:00Z', '2026-12-01T10:05:00Z');

		INSERT INTO factory.linked_pull_requests (
			url, task_id, state, ci, review, checked_at, mergeable,
			unmergeable_since
		) VALUES
		('https://github.com/xdoubleu/tools.xdoubleu.com/pull/2001',
		 '11111111-1111-4111-8111-111111111111', 'merged', 'passing',
		 'approved', '2026-12-02T12:00:00Z', 'mergeable', NULL),
		('https://github.com/xdoubleu/tools.xdoubleu.com/pull/1999',
		 '11111111-1111-4111-8111-111111111111', 'open', 'failing',
		 'changes_requested', '2026-12-01T12:00:00Z', 'conflicting',
		 '2026-12-01T12:00:00Z');

		INSERT INTO factory.jobs (
			id, task_id, repo_id, harness, prompt, status, branch, pr_url,
			pr_state, pr_ci, pr_review, outcome, created_by, created_at,
			started_at, finished_at, model, finished_harness, finished_model,
			limited, routine, alert_key
		) VALUES
		('e1111111-1111-4111-8111-111111111111',
		 '11111111-1111-4111-8111-111111111111',
		 REPO_ID, 'claude_code',
		 'Fix it', 'succeeded', 'feat/legacy',
		 'https://github.com/xdoubleu/tools.xdoubleu.com/pull/2001',
		 'merged', 'passing', 'approved', 'done', 'human:alice',
		 '2026-12-01T10:10:00Z', '2026-12-01T10:15:00Z',
		 '2026-12-01T11:30:00Z', 'claude-sonnet', 'claude_code',
		 'claude-sonnet', false, '', 'rule:fingerprint'),
		('e2222222-2222-4222-8222-222222222222',
		 '22222222-2222-4222-8222-222222222222',
		 REPO_ID, 'opencode',
		 'Finish it', 'failed', 'feat/done', '', '', '', '', 'gave up',
		 'agent:claude', '2026-12-02T09:10:00Z',
		 '2026-12-02T09:15:00Z', '2026-12-02T11:30:00Z', 'model-x',
		 '', '', true, '', '');
	`, "REPO_ID", "'"+repoID+"'"))
}

func (m *factoryBoardMove) run(t *testing.T) (string, error) {
	t.Helper()
	bin := t.TempDir()
	writeTool(t, bin, "ssh", "while [ \"$1\" != bash ]; do shift; done\nexec \"$@\"")
	conn, err := pgx.ParseConfig(testApp.config.DBDsn)
	require.NoError(t, err)

	cmd := exec.CommandContext(t.Context(),
		"../../scripts/migrate_factory_board.sh", "host")
	cmd.Env = append(os.Environ(),
		"PGHOST="+conn.Host, "PGPORT="+strconv.Itoa(int(conn.Port)),
		"PGPASSWORD="+conn.Password, "OLD_DB="+m.oldName, "NEW_DB="+m.newName,
		"PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
	)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (m *factoryBoardMove) mustRun(t *testing.T) string {
	t.Helper()
	out, err := m.run(t)
	require.NoError(t, err, out)
	return out
}

//nolint:funlen // one end-to-end migration assertion
func TestMigrateFactoryBoard(t *testing.T) {
	m := newFactoryBoardMove(t)
	m.seed(t)
	before := map[string]string{}
	for _, table := range []string{
		"tasks", "task_comments", "task_signals", "task_wait",
		"linked_pull_requests", "jobs", "repos",
	} {
		before[table] = column(t, m.old,
			"SELECT count(*)::text FROM factory."+table)[0]
	}

	out := m.mustRun(t)
	assert.Contains(t, out, "factory board migrated")

	for table, count := range before {
		assert.Equal(t, count, column(t, m.old,
			"SELECT count(*)::text FROM factory."+table)[0], table)
	}

	// Every card is there, with Todos numbers generated by Todos rather than
	// the old T-numbers.
	var taskCount int
	require.NoError(t, m.own.QueryRow(t.Context(),
		"SELECT count(*) FROM todos.tasks WHERE owner_user_id = $1",
		factoryOwner).Scan(&taskCount))
	assert.Equal(t, 11, taskCount)
	var numbers []int64
	rows, err := m.own.Query(t.Context(),
		"SELECT number FROM todos.tasks WHERE owner_user_id = $1 ORDER BY number",
		factoryOwner)
	require.NoError(t, err)
	numbers, err = pgx.CollectRows(rows, pgx.RowTo[int64])
	require.NoError(t, err)
	assert.Equal(t, []int64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11}, numbers)

	type taskRow struct {
		title       string
		description string
		section     string
		priority    int
		externalID  string
		webhookID   string
		projectID   string
		createdAt   time.Time
		updatedAt   time.Time
		completedAt *time.Time
	}
	tasks := map[string]taskRow{}
	rows, err = m.own.Query(t.Context(), `
		SELECT t.id::text, t.title, t.description, s.name, t.priority,
			t.external_id, t.webhook_id::text, t.project_id::text,
			t.created_at, t.updated_at, t.completed_at
		FROM todos.tasks AS t
		JOIN todos.sections AS s ON s.id = t.section_id
		WHERE t.owner_user_id = $1`, factoryOwner)
	require.NoError(t, err)
	for rows.Next() {
		var id string
		var row taskRow
		require.NoError(t, rows.Scan(&id, &row.title, &row.description,
			&row.section, &row.priority, &row.externalID, &row.webhookID,
			&row.projectID, &row.createdAt, &row.updatedAt, &row.completedAt))
		tasks[id] = row
	}
	require.NoError(t, rows.Err())

	for id, section := range map[string]string{
		"11111111-1111-4111-8111-111111111111": "In review",
		"22222222-2222-4222-8222-222222222222": "Done",
		"33333333-3333-4333-8333-333333333333": "Needs you",
		"44444444-4444-4444-8444-444444444444": "Backlog",
		"55555555-5555-4555-8555-555555555555": "In progress",
		"66666666-6666-4666-8666-666666666666": "Ready",
		"77777777-7777-4777-8777-777777777777": "Backlog",
		"88888888-8888-4888-8888-888888888888": "Ready",
		"99999999-9999-4999-8999-999999999999": "In progress",
		"aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa": "Needs you",
		"bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb": "Testing",
	} {
		row, ok := tasks[id]
		require.True(t, ok, id)
		assert.Equal(t, section, row.section, id)
		assert.Equal(t, id, row.externalID, id)
		assert.Equal(t, factoryHookID, row.webhookID, id)
		assert.Equal(t, factoryProjectID, row.projectID, id)
	}

	one := tasks["11111111-1111-4111-8111-111111111111"]
	assert.Equal(t, "Legacy review", one.title)
	assert.Equal(t, 4, one.priority)
	assert.Nil(t, one.completedAt)
	assert.Equal(t, time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC), one.createdAt.UTC())
	assert.Equal(t, time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC), one.updatedAt.UTC())
	for _, want := range []string{
		"## Root cause", "Something broke.",
		"Legacy factory card T-101 (externalId 11111111-1111-4111-8111-111111111111)",
		"Old status: in_review -> Todos section: In review",
		"Old priority: p0 -> Todos priority: 4",
		"Created by: human:alice",
		"Repo: xdoubleu/tools.xdoubleu.com",
		"Pickup blocked: needs-human",
		"Merge sha: deadbeef",
		"Reporter: user-1",
		"wait.kind: pull_request",
		"wait.task numbers: [99, 100]",
		"wait.PR url: https://github.com/xdoubleu/tools.xdoubleu.com/pull/2001",
		"wait.branch: feat/legacy",
		"wait.resume count: 2",
		"Legacy signals (2):",
		"source=sentry externalId=TOOLS-42",
		"https://sentry.io/issues/42",
		"closedReason=fixed",
		"source=dependabot externalId=GHSA-1234",
		"Legacy linked pull requests (2):",
		"https://github.com/xdoubleu/tools.xdoubleu.com/pull/2001",
		"https://github.com/xdoubleu/tools.xdoubleu.com/pull/1999",
		"unmergeableSince=2026-12-01T12:00:00Z",
		"Legacy jobs (1):",
		"id=e1111111-1111-4111-8111-111111111111",
		"status=succeeded",
		"prState=merged",
		"outcome=done",
		"alertKey=rule:fingerprint",
	} {
		assert.Contains(t, one.description, want)
	}

	done := tasks["22222222-2222-4222-8222-222222222222"]
	assert.Equal(t, 2, done.priority)
	require.NotNil(t, done.completedAt)
	assert.Equal(t, time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC), done.completedAt.UTC())
	assert.Contains(t, done.description, "Old status: done -> Todos section: Done")
	assert.Contains(t, done.description, "Legacy jobs (1):")
	assert.Contains(t, done.description, "limited=true")

	// Labels belong to the system-owned board, deduplicated case-insensitively.
	var labelNames []string
	rows, err = m.own.Query(t.Context(), `
		SELECT l.name
		FROM todos.task_labels AS tl
		JOIN todos.labels AS l ON l.id = tl.label_id
		WHERE tl.task_id = '11111111-1111-4111-8111-111111111111'
		ORDER BY l.name`)
	require.NoError(t, err)
	labelNames, err = pgx.CollectRows(rows, pgx.RowTo[string])
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"Platform", "bug", "spaced"}, labelNames)
	var foreignLabels int
	require.NoError(t, m.own.QueryRow(t.Context(),
		"SELECT count(*) FROM todos.labels WHERE owner_user_id <> $1",
		factoryOwner).Scan(&foreignLabels))
	assert.Zero(t, foreignLabels)

	// Comments keep their old IDs, authors, bodies and timestamps.
	type commentRow struct {
		author    string
		body      string
		createdAt time.Time
	}
	comments := map[string]commentRow{}
	rows, err = m.own.Query(t.Context(),
		"SELECT id::text, author, body, created_at FROM todos.comments")
	require.NoError(t, err)
	for rows.Next() {
		var id string
		var row commentRow
		require.NoError(t, rows.Scan(&id, &row.author, &row.body, &row.createdAt))
		comments[id] = row
	}
	require.NoError(t, rows.Err())
	require.Len(t, comments, 3)
	first := comments["c1111111-1111-4111-8111-111111111111"]
	assert.Equal(t, "human:alice", first.author)
	assert.Equal(t, "Looks good to me.", first.body)
	assert.Equal(t, time.Date(2026, 12, 1, 10, 30, 0, 0, time.UTC), first.createdAt.UTC())
	second := comments["c2222222-2222-4222-8222-222222222222"]
	assert.Equal(t, "agent:claude", second.author)
	assert.Equal(t, "Pushed a fix.", second.body)

	// The marker makes a second run a no-op, even after the old schema is gone.
	marker := column(t, m.own,
		"SELECT count(*)::text FROM todos.legacy_migrations WHERE name = 'factory_board_v1'")
	assert.Equal(t, []string{"1"}, marker)
	out = m.mustRun(t)
	assert.Contains(t, out, "migrated before")
	assert.Equal(t, []string{"11"}, column(t, m.own,
		"SELECT count(*)::text FROM todos.tasks"))
	exec1(t, m.old, "DROP SCHEMA factory CASCADE")
	out = m.mustRun(t)
	assert.Contains(t, out, "migrated before")
	assert.Equal(t, []string{"11"}, column(t, m.own,
		"SELECT count(*)::text FROM todos.tasks"))
}

func TestMigrateFactoryBoard_FailsClearlyWithoutLegacySchema(t *testing.T) {
	m := newFactoryBoardMove(t)
	exec1(t, m.old, "DROP SCHEMA factory CASCADE")

	out, err := m.run(t)

	require.Error(t, err, out)
	assert.Contains(t, out, "legacy factory schema")
	assert.Contains(t, out, "Nothing was copied")
	assert.Equal(t, []string{"0"}, column(t, m.own,
		"SELECT count(*)::text FROM todos.tasks"))
	assert.Equal(t, []string{"0"}, column(t, m.own,
		"SELECT count(*)::text FROM pg_namespace WHERE nspname = 'factory'"))
}

func TestMigrateFactoryBoard_KeepsExistingBoardTasks(t *testing.T) {
	m := newFactoryBoardMove(t)
	m.seed(t)
	// The alerts bridge may already have created cards on the new board.
	exec1(t, m.own, `
		INSERT INTO todos.labels (id, owner_user_id, name) VALUES (
			'f2222222-2222-4222-8222-222222222222', 'system:factory', 'Bug'
		);
		INSERT INTO todos.tasks (
			id, owner_user_id, project_id, title, description, section_id,
			webhook_id, external_id
		) VALUES (
			'f1111111-1111-4111-8111-111111111111', 'system:factory',
			'f0000000-0000-4000-8000-000000000001', 'Alert task',
			'Alert body', 'f0000000-0000-4000-8000-000000000101',
			'f0000000-0000-4000-8000-000000000201', 'alert-1'
		);
		INSERT INTO todos.task_labels (task_id, label_id) VALUES (
			'f1111111-1111-4111-8111-111111111111',
			'f2222222-2222-4222-8222-222222222222'
		);
		INSERT INTO todos.comments (id, owner_user_id, task_id, author, body)
		VALUES (
			'f3333333-3333-4333-8333-333333333333', 'system:factory',
			'f1111111-1111-4111-8111-111111111111', 'Alerts', 'Alert comment'
		)`)

	out := m.mustRun(t)
	assert.Contains(t, out, "factory board migrated")

	assert.Equal(t, []string{"12"}, column(t, m.own,
		"SELECT count(*)::text FROM todos.tasks WHERE owner_user_id = 'system:factory'"))
	assert.Equal(t, []string{"4"}, column(t, m.own,
		"SELECT count(*)::text FROM todos.comments WHERE owner_user_id = 'system:factory'"))
	// The existing "Bug" label is reused for the legacy "bug" label instead of
	// creating a case-insensitive duplicate.
	assert.Equal(t, []string{"4"}, column(t, m.own,
		"SELECT count(*)::text FROM todos.labels WHERE owner_user_id = 'system:factory'"))
	assert.Equal(t, []string{"5"}, column(t, m.own, `
		SELECT count(*)::text FROM todos.task_labels AS tl
		JOIN todos.tasks AS t ON t.id = tl.task_id
		WHERE t.owner_user_id = 'system:factory'`))

	// The existing alerts card, comment and label link are untouched.
	assert.Equal(t, []string{
		"f1111111-1111-4111-8111-111111111111|Alert task|Alert body|" +
			"Backlog|alert-1|f0000000-0000-4000-8000-000000000201",
	}, column(t, m.own, `
		SELECT concat_ws('|', t.id::text, t.title, t.description, s.name,
			t.external_id, t.webhook_id::text)
		FROM todos.tasks AS t
		JOIN todos.sections AS s ON s.id = t.section_id
		WHERE t.id = 'f1111111-1111-4111-8111-111111111111'`))
	assert.Equal(t, []string{"f3333333-3333-4333-8333-333333333333"},
		column(t, m.own, `
			SELECT id::text FROM todos.comments
			WHERE task_id = 'f1111111-1111-4111-8111-111111111111'`))
	assert.Equal(t, []string{"f2222222-2222-4222-8222-222222222222"},
		column(t, m.own, `
			SELECT label_id::text FROM todos.task_labels
			WHERE task_id = '11111111-1111-4111-8111-111111111111'
				AND label_id = 'f2222222-2222-4222-8222-222222222222'`))

	// Legacy cards still get new Todos numbers after the existing card's.
	numbers := column(t, m.own, `
		SELECT string_agg(number::text, ',' ORDER BY number)
		FROM todos.tasks WHERE owner_user_id = 'system:factory'`)
	assert.Equal(t, []string{"1,2,3,4,5,6,7,8,9,10,11,12"}, numbers)
	assert.Equal(t, []string{"1"}, column(t, m.own, `
		SELECT number::text FROM todos.tasks
		WHERE id = 'f1111111-1111-4111-8111-111111111111'`))
	assert.Equal(t, []string{"2"}, column(t, m.own, `
		SELECT number::text FROM todos.tasks
		WHERE id = '11111111-1111-4111-8111-111111111111'`))

	// Rerunning after the migration is still a no-op.
	out = m.mustRun(t)
	assert.Contains(t, out, "migrated before")
	assert.Equal(t, []string{"12"}, column(t, m.own,
		"SELECT count(*)::text FROM todos.tasks WHERE owner_user_id = 'system:factory'"))
}

func TestMigrateFactoryBoard_RollsBackOnFailure(t *testing.T) {
	m := newFactoryBoardMove(t)
	m.seed(t)
	// Reusing a legacy card UUID makes the transform refuse after the dump has
	// run.
	exec1(t, m.own, `
		INSERT INTO todos.tasks (
			id, owner_user_id, project_id, title, section_id
		) VALUES (
			'11111111-1111-4111-8111-111111111111', 'system:factory',
			'f0000000-0000-4000-8000-000000000001', 'Already there',
			'f0000000-0000-4000-8000-000000000101'
		)`)

	out, err := m.run(t)

	require.Error(t, err, out)
	assert.Contains(t, out, "legacy factory card UUID already exists")
	assert.NotContains(t, out, "Something broke.")
	assert.Equal(t, []string{"1"}, column(t, m.own,
		"SELECT count(*)::text FROM todos.tasks"))
	assert.Equal(t, []string{"0"}, column(t, m.own,
		"SELECT count(*)::text FROM pg_namespace WHERE nspname = 'factory'"))
	assert.Equal(t, []string{"0"}, column(t, m.own,
		"SELECT count(*)::text FROM pg_tables"+
			" WHERE schemaname = 'todos' AND tablename = 'legacy_migrations'"))
}
