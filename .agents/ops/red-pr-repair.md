# red-pr-repair: this repo

- Agent branch prefix: `agent/` (wardkeep `RedPRBranchPrefix`). Fork PRs are skipped unrun ([engineering/workflow](../../docs/engineering/workflow.md)).
- Routine comments are by `xdoubleu-routines`.
- Infrastructure flake example: `proxy.golang.org` errors → `[setup failed]` and the missing-schema cascade after it. Re-run with `rerun-failed-jobs.yml`.
- The factory App lacks the `workflows` permission: a fix touching `.github/workflows/*` becomes a PR comment.
- Runs the moment CI fails (factory App `workflow_run` webhook); the nightly monitoring-sweep files tasks for PRs that linger red.
