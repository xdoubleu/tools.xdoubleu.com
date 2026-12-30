-- name: InsertLocalVerdict :exec
INSERT INTO factory.ci_agreements (repo_owner, repo_name, sha, local_passed)
VALUES ($1, $2, $3, $4)
ON CONFLICT (repo_owner, repo_name, sha) DO UPDATE SET local_passed = $4;

-- name: InsertCIVerdict :exec
INSERT INTO factory.ci_agreements (repo_owner, repo_name, sha, ci_passed)
VALUES ($1, $2, $3, $4)
ON CONFLICT (repo_owner, repo_name, sha) DO UPDATE SET ci_passed = $4;

-- name: CompareVerdicts :one
UPDATE factory.ci_agreements SET compared_at = now()
WHERE repo_owner = $1 AND repo_name = $2 AND sha = $3
AND local_passed IS NOT NULL AND ci_passed IS NOT NULL
AND compared_at IS NULL
RETURNING local_passed, ci_passed;
