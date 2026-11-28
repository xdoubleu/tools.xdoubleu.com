-- +goose Up
-- +goose StatementBegin
-- The local-ci and ci-pass verdicts per commit, to see whether local CI can
-- replace Actions. compared_at is set once both are known, so a re-run does
-- not count twice.
CREATE TABLE IF NOT EXISTS factory.ci_agreements (
    repo_owner TEXT NOT NULL,
    repo_name TEXT NOT NULL,
    sha TEXT NOT NULL,
    local_passed BOOLEAN,
    ci_passed BOOLEAN,
    compared_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (repo_owner, repo_name, sha)
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS factory.ci_agreements;
-- +goose StatementEnd
