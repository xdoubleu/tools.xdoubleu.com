# ADR-0069: The factory polls every armed pull request and fixes the ones that linger

- Status: Accepted
- Issues: T-989 (feature), T-1012 (slice 1)
- Affects: `api/internal/platform/factory`, `wardkeep/githubapp`

## Context

Every PR auto-merges on green CI ([adr-0044](adr-0044-factory-jobs-queue.md)), so
an armed PR that never merges sits unnoticed: it conflicts with the base, or
`ci-pass` failed. The poll only follows PRs a job opened or that link a task; a
job parks its own PR as soon as it opens and releases its slot, so nothing else
notices a PR that stops moving.

## Decision

- **The poll reads every open same-repo PR with auto-merge armed**, task-linked or
  not, through the GitHub App; forks are never read. The same listing feeds the
  task-linked sync, so a repo is listed once per poll.
- **A PR lingers** when `mergeable` is conflicting, or the required check
  `ci-pass` failed at its current head, or `ci-pass` passed but another failing
  check (a CodeQL alert under the code-scanning ruleset) keeps it from merging
  (`mergeable_state` blocked). Pending CI, a head behind the base and a red check
  that does not block the merge do not count.
- **`factory.lingering_pull_requests` holds one row per armed PR**: head sha,
  lingering and why, and the head at which a fix job already failed. A read
  replaces the repo's rows, so a merged, closed or disarmed PR is forgotten; a
  repo that could not be listed, or had a PR that could not be read, is left as
  it was.
- **Every job PR is armed, and none is partial.** A job's pull request gets
  auto-merge whenever the repo does not require review, whatever the attempt's exit
  code or skipped gates, so the poll sees it. A timed-out job pushes its branch
  without a pull request and the task's next job continues from it; a draft never
  exists to sit unpolled.
- **A fix job per lingering PR**, once per head. On a PR linked to a task (or on a
  task's own `agent/t…` branch) a task job merges the base or repairs the red
  check—even when the task came from an interactive session and has no job yet—and
  the host pushes a fast-forward. Any other PR whose author is Dependabot, Renovate,
  the repo's owner or the factory App gets `red-pr-repair`, scoped to it: alert key
  is PR plus head. Other authors are left alone, so the push rule never widens
  beyond those four.
- **Give-up.** A task's PR still lingering at the head a fix job already ran at moves
  the task to Needs you. Any other PR still lingering at the head a repair was
  queued at (`tried_head_sha`), once that job has ended, is marked failed at that head
  and gets one `routine-found` task.
- **A green PR that did not merge is merged by the factory.** An armed PR whose
  `ci-pass` passed and that neither conflicts nor is behind gets a squash merge
  at its head on each poll, since auto-merge can miss one armed after its checks
  went green. A task parked on such a PR that reaches Needs you carries GitHub's
  refusal message instead of "last check did not fail".
- **The board card says who is on a task.** `ListTasks` returns each task's running
  job (age, runner) or its queue position, computed by `models.TaskJobs` from the
  runners' claim order (`models.ClaimsBefore`, mirroring the jobs store's `Claim`).
  An In progress task without a job gets no state, since a person's own session has
  none; a red PR with no job says nobody is on it. The page alert is left to a
  lingering PR nobody handles.
- **Auto pickup waits on a lingering PR.** `pickUp` queues no new Ready task for a
  repo with a lingering PR that has no failed fix at its head; unblock jobs, chats
  and `factory-sandbox` or `routine-found` tasks, which repair what lingers, are
  not gated. A PR given up on is ignored until its head changes.
- **The gate is shown.** `ListTasks` and the runner `Heartbeat` carry the count of PRs
  holding pickup and each PR with its handler: a fix job (queued or running), the
  task's own job running, the repair routine off, or none yet. The board banner lists
  them and the menu bar names the first three: "Paused: 2 lingering PRs (#7 task job
  running, #8 repair routine off)". A PR given up on holds nothing, so it is not listed.

## Alternatives considered

- Webhooks for check and merge events: needs a public endpoint the poll avoids.
- Widening `linked_pull_requests`: it is keyed by task, and these PRs have none.

## Consequences

- Each armed PR costs a status read per poll, on top of the task-linked reads.
- A PR is detected up to one poll interval (five minutes) after it gets stuck.

## Revisit when

Armed PRs outgrow one poll batch, or a webhook replaces the poll.
