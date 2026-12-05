# ADR-0045: A GitHub App mints each job's push token; the Mac holds no GitHub credential

- Status: Accepted (the plan of #2775, decision 13 of #2701)
- Issues: #2775, #2701
- Affects: `api/internal/platform/githubapp/`, `RunnerService.GetPushToken`,
  `CompleteJobRequest.pr_url`, `factory-runner`

## Context

The agent in the sandbox is assumed hostile, so every GitHub write stays on the
host, after the host's own checks ([adr-0043](adr-0043-factory-runner-sandbox.md)).
A personal access token would be long-lived, broad and kept on the Mac, and a
deploy key can push but can't open a pull request.

## Decision

- **A dedicated "factory" GitHub App**, installed on the repos the factory works
  on. Its id and PEM key are deploy secrets (`FACTORY_GITHUB_APP_ID`,
  `FACTORY_GITHUB_APP_PRIVATE_KEY`, in the three places
  [convention-deploy-secrets](convention-deploy-secrets.md) asks for). Unset or
  unparsable, nothing can push and a job ends in Needs you with its work on the
  Mac, as before.
- **A token per job, narrowed.** The server signs a short App JWT, finds the
  installation of the job's repo and asks for an installation token limited to
  that repo, with `contents`, `pull_requests` and `workflows` write, `checks` and `actions` read
  and nothing else: no issues or administration. Workflow changes need no human. `actions` read
  lets the runner hand a failed job's log tail to the agent; until the App has it, the token is
  minted without it. It lives under an hour.
- **The runner asks for it, only for its own running job.** `GetPushToken` needs
  the device token, a job in `running` and that the runner claimed it (a job
  records its runner; so does `CompleteJob`). The runner calls it after its own
  checks pass, and the sandbox never sees it. GitHub's own error text never
  reaches the runner; a failure there is `Unavailable`, to retry.
- **The server checks what the runner reports.** A pull request link is kept only
  if it is `https://github.com/<owner>/<repo>/pull/<n>` of the job's own repo, for
  a failed job too so no open PR is orphaned. A succeeded job with one moves its
  task to In review; every other job goes to Needs you.
- **Status is polled, with a read-only token.** Every five minutes a job reads
  each open pull request of a job (`pull_requests`, `checks` and `contents` read, minted per
  repo and reused until shortly before it expires) and keeps its state, a CI
  rollup and the standing review on the job. No public webhook endpoint is needed.
  A merge moves a task that is still In review to Testing and a close without a merge
  to Needs you; a task a person has moved on, or one a newer job is on, is left.
  The same poll also reads each repo's recently merged PRs and moves the In-review
  task named by a `Task: <title> (<id>)` body line, or by `T-<number>` in the PR's
  title, branch or body, to Testing, whoever opened the PR, unless the task has
  jobs of its own. An open PR moves such a Ready, In progress or Needs you task to
  In review; a close without merging only comments.
- **Webhook:** the App also delivers `pull_request` events to
  `POST /factory/github-webhook`, so a merge moves its task at once; the poll is
  the backstop for a missed delivery. It needs the App subscribed to the
  `Pull request` event, its webhook URL set to `https://tools.xdoubleu.com/api/factory/github-webhook`,
  and the same secret in `FACTORY_GITHUB_WEBHOOK_SECRET`. The `X-Hub-Signature-256`
  HMAC is the only authentication; unset, the endpoint answers 503.
- **Deploy state:** a task moved to Testing keeps its PR's merge commit. The board
  shows "Deployed" once GitHub's compare API says the running `RELEASE` is that
  commit or a descendant, "Deploying…" before, and nothing on a dev build, an
  error, or a task untouched for a week. Answers are cached 30 s; a live one stays.
- **The App arms auto-merge, never merges directly.** The runner arms squash
  auto-merge on each PR it opens, like every other PR. `main`'s ruleset must not
  list the App as a bypass actor, so `ci-pass` still gates the merge.

## Alternatives considered

- **A personal access token on the Mac** — long-lived, broad, and readable by a hostile agent.
- **A deploy key** — can push but can't open a pull request.
- **The agent holding a GitHub credential** — the sandbox is assumed hostile, so writes stay on the host.

## Consequences

- Revoking the App's installation stops all pushing at once.
- The installation id is remembered per repo and forgotten on any failure to
  mint a token, so a reinstall needs no restart.
- The runner pushes the host-owned review copy, never the agent's clone, with the
  token in git's environment (never argv), never forces, and opens the PR (or finds
  the branch's open one). Any failure there leaves the work on the Mac and the task
  in Needs you, with the reason ahead of the agent's own text. The push ignores
  the Mac's own git config (a developer's `insteadOf` would push over SSH as them),
  a transient token or PR failure is retried, and mentions and closing keywords in
  the agent's text are defused in the PR body.

## Revisit when

A job needs more than one repo, or GitHub offers a narrower permission for
opening a PR than `pull_requests` write.
