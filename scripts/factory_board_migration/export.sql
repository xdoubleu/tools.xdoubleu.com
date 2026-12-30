-- Read-only export of the legacy factory board.
-- Restore a dump into a scratch database and run this there; it begins a
-- read-only transaction and never writes instead.
--
-- psql -qAtX -v ON_ERROR_STOP=1 -f export.sql > factory-board-export.json
--
-- Cards include their comments, signals, wait, linked pull requests and a
-- summary of their jobs. Repos and lingering pull requests are exported too.

BEGIN TRANSACTION READ ONLY;

SET LOCAL TIME ZONE 'UTC';

SELECT jsonb_build_object(
    'schemaVersion', 1,
    'exportedAt', to_char(now() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
    'tasks', COALESCE((
        SELECT jsonb_agg(
            jsonb_build_object(
                'id', t.id::text,
                'number', t.number,
                'title', t.title,
                'body', t.body,
                'status', t.status,
                'priority', t.priority,
                'labels', to_jsonb(t.labels),
                'createdBy', t.created_by,
                'bodyEditedBy', t.body_edited_by,
                'bodyEditedChannel', t.body_edited_channel,
                'createdAt', t.created_at,
                'updatedAt', t.updated_at,
                'repo', CASE
                    WHEN r.id IS NULL THEN NULL
                    ELSE jsonb_build_object(
                        'id', r.id::text,
                        'owner', r.owner,
                        'name', r.name
                    )
                END,
                'pickupBlocked', t.pickup_blocked,
                'mergeSha', t.merge_sha,
                'reporterId', t.reporter_id,
                'reporterNotifiedAt', t.reporter_notified_at,
                'comments', COALESCE((
                    SELECT jsonb_agg(
                        jsonb_build_object(
                            'id', c.id::text,
                            'author', c.author,
                            'body', c.body,
                            'createdAt', c.created_at
                        )
                        ORDER BY c.created_at, c.id
                    )
                    FROM factory.task_comments AS c
                    WHERE c.task_id = t.id
                ), '[]'::jsonb),
                'signals', COALESCE((
                    SELECT jsonb_agg(
                        jsonb_build_object(
                            'id', s.id::text,
                            'source', s.source,
                            'externalId', s.external_id,
                            'url', s.url,
                            'state', s.state,
                            'closedAt', s.closed_at,
                            'closedReason', s.closed_reason,
                            'createdAt', s.created_at,
                            'updatedAt', s.updated_at
                        )
                        ORDER BY s.created_at, s.id
                    )
                    FROM factory.task_signals AS s
                    WHERE s.task_id = t.id
                ), '[]'::jsonb),
                'wait', (
                    SELECT jsonb_build_object(
                        'kind', w.kind,
                        'taskNumbers', to_jsonb(w.task_numbers),
                        'text', w.text,
                        'reviewAt', w.review_at,
                        'setBy', w.set_by,
                        'setAt', w.set_at,
                        'prUrl', w.pr_url,
                        'branch', w.branch,
                        'headSha', w.head_sha,
                        'resumeCount', w.resume_count,
                        'parkedAt', w.parked_at
                    )
                    FROM factory.task_wait AS w
                    WHERE w.task_id = t.id
                ),
                'linkedPullRequests', COALESCE((
                    SELECT jsonb_agg(
                        jsonb_build_object(
                            'url', l.url,
                            'state', l.state,
                            'ci', l.ci,
                            'review', l.review,
                            'checkedAt', l.checked_at,
                            'mergeable', l.mergeable,
                            'unmergeableSince', l.unmergeable_since
                        )
                        ORDER BY l.url
                    )
                    FROM factory.linked_pull_requests AS l
                    WHERE l.task_id = t.id
                ), '[]'::jsonb),
                'jobs', COALESCE((
                    SELECT jsonb_agg(
                        jsonb_build_object(
                            'id', j.id::text,
                            'status', j.status,
                            'branch', j.branch,
                            'prUrl', j.pr_url,
                            'prState', j.pr_state,
                            'prCi', j.pr_ci,
                            'prReview', j.pr_review,
                            'outcome', j.outcome,
                            'createdBy', j.created_by,
                            'createdAt', j.created_at,
                            'startedAt', j.started_at,
                            'finishedAt', j.finished_at,
                            'harness', j.harness,
                            'model', j.model,
                            'finishedHarness', j.finished_harness,
                            'finishedModel', j.finished_model,
                            'parentJobId', j.parent_job_id::text,
                            'limited', j.limited,
                            'routine', j.routine,
                            'alertKey', j.alert_key
                        )
                        ORDER BY j.created_at, j.id
                    )
                    FROM factory.jobs AS j
                    WHERE j.task_id = t.id
                ), '[]'::jsonb)
            )
            ORDER BY t.number, t.id
        )
        FROM factory.tasks AS t
        LEFT JOIN factory.repos AS r ON r.id = t.repo_id
    ), '[]'::jsonb),
    'repos', COALESCE((
        SELECT jsonb_agg(
            jsonb_build_object(
                'id', r.id::text,
                'owner', r.owner,
                'name', r.name,
                'createdAt', r.created_at,
                'updatedAt', r.updated_at,
                'archivedAt', r.archived_at,
                'requireReview', r.require_review,
                'sentryProjects', to_jsonb(r.sentry_projects)
            )
            ORDER BY r.owner, r.name
        )
        FROM factory.repos AS r
    ), '[]'::jsonb),
    'lingeringPullRequests', COALESCE((
        SELECT jsonb_agg(
            jsonb_build_object(
                'url', l.url,
                'repoId', l.repo_id::text,
                'number', l.number,
                'branch', l.branch,
                'headSha', l.head_sha,
                'lingering', l.lingering,
                'reason', l.reason,
                'failedHeadSha', l.failed_head_sha,
                'triedHeadSha', l.tried_head_sha,
                'checkedAt', l.checked_at
            )
            ORDER BY l.url
        )
        FROM factory.lingering_pull_requests AS l
    ), '[]'::jsonb)
)::text AS export;

COMMIT;
