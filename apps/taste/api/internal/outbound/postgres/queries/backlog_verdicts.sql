-- name: MarkBacklogVerdictRemoved :exec
UPDATE taste.backlog_verdicts SET removed_at = $4
WHERE subject = $1 AND app = $2 AND item_id = $3;

-- name: SaveBacklogVerdict :exec
INSERT INTO taste.backlog_verdicts
    (subject, scope, domain, app, item_id, title, verdict, reason,
     confidence, profile_hash, dismissed, scored_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
ON CONFLICT (subject, app, item_id) DO UPDATE
SET scope = excluded.scope, domain = excluded.domain,
    title = excluded.title, removed_at = NULL,
    verdict = CASE
        WHEN taste.backlog_verdicts.dismissed
         AND excluded.verdict = 'consider_dropping' THEN 'keep'
        ELSE excluded.verdict END,
    reason = excluded.reason,
    confidence = excluded.confidence,
    profile_hash = excluded.profile_hash,
    scored_at = excluded.scored_at;

-- name: DismissBacklogVerdict :execrows
UPDATE taste.backlog_verdicts
SET dismissed = TRUE, verdict = 'keep'
WHERE subject = $1 AND app = $2 AND item_id = $3;
