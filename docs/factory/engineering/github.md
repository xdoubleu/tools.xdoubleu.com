# GitHub access

How jobs push and open PRs without the agent holding a credential.

## Intent

- A dedicated factory GitHub App mints a token per job, limited to the job's repo and the few permissions a PR needs, living under an hour. The runner asks for it only for its own running job, after its own checks pass. The sandbox never sees it.
- The server checks what the runner reports: a PR link is kept only if it belongs to the job's repo.
- PR state is polled with a read-only token; the App's PR webhook moves tasks sooner, with the poll as backstop.
- The board shows when a merged task is live, by comparing the running release with the merge commit.

## Constraints

- The App never bypasses branch rules, so CI still gates every merge.

## Not

- A personal access token on the Mac: long-lived, broad and readable by a hostile agent.
- A deploy key: can push but can't open a PR.
