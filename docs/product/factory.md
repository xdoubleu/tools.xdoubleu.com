# Factory board

How the board, routines and alerts behave for the owner.

## Routines run as scheduled factory jobs; enabling one is the approval

**Why.** The routines run on Actions with a GitHub App token in the agent's shell. The factory runs jobs only for a task you moved to Ready ([engineering/factory](../engineering/factory.md#jobs-queue-on-the-server-the-runner-claims-one-at-a-time-silence-means-lost)), in a VM that holds no GitHub credential ([engineering/factory](../engineering/factory.md#each-job-runs-in-its-own-sandbox-and-the-agent-is-assumed-hostile), [engineering/factory](../engineering/factory.md#a-github-app-mints-each-jobs-push-token-the-mac-holds-no-github-credential)). A schedule has no Ready move, so something else must be the human approval.

- **A routine is keyed by repo and name,** so each repo has its own flag, interval and one-active-job slot for a routine of the same name; `red-pr-repair` reads the failed run's repo, alerts the `repo` they name. The existing `jobqueue` (durable through `job_runs`) enqueues a task-less routine job when one is due, unless that routine already has a job queued or running, so missed runs coalesce into one. The runner claims it like any job; Stop works.
- **The board holds what may run; `main` holds the prompt.** A routine's enabled flag, schedule, grants and harness are board settings that an admin or an agent account can change, the same actor rule as the Ready move (`CanManageRoutines`), through `factory_set_routine` and `factory_run_routine`. The change is announced with its author and stored in `updated_by`; a run's job carries its author in `created_by`. Resuming board-wide pickup needs an admin. Its prompt is its skill, loaded by the skill tool from the shared `xdoubleu/skills` marketplace the device configures ([engineering/wardcase](../engineering/wardcase.md#wardcase-configures-model-providers-and-per-harness-settings-each-provider-served-at-provider-name)), never from the job's checkout, so a repo with no `.agents/skills` runs it. The runner fills the job's repo (owner/name, default branch) into the prompt; the prompts name nothing of this repo. `prod-pentest` and `posthog-ux-discovery` target this deployment and stay opt-in: a repo enables them only by turning the routine on.
- **Enabling a routine is the approval**, for its findings too: a filing routine (maintenance sweep, PostHog UX discovery, prod pentest) creates its `routine-found` tasks in Ready, never Testing or Done; the skill comments on an open task with the same title instead of filing again.
- **A routine job's own agent account** ([product/agents](agents.md#agents-are-platform-users-with-granted-app-access)), made at claim and revoked with the job like a task job's, with `task_id` the nil UUID. It holds `factory` (reads and comments board-wide, files tasks, and, for board-hygiene, moves a card into Testing or Done, never Ready; it can't edit tasks; it lists, sets and runs routines, but not the one its own job runs for, and its Slack notices name the job and its task) plus an `observability` grant, which `AgentGrants` maps to tools-apps' own observability tools — its data, Prometheus metrics and cross-source correlation. A task job's account never holds the grant. The host mints a short-lived token per job; the VM reaches it only through the proxy's `/mcp` route.
- **GitHub access is the wardcase `gh` credential route** ([engineering/observability](../engineering/observability.md#agents-reach-vendors-through-wardcase-on-borrowed-sign-in-sessions-alerts-have-one-entry-point)), given to routine jobs only (the device's `jobs = true` credentials) and read with `curl` at `$WARDCASE_PROXY/cred-gh/`, as the VM has no `gh`; vendor MCP servers (Sentry, PostHog) are the device's `jobs = true` servers ([engineering/wardcase](../engineering/wardcase.md#wardcase-mcp-servers-are-device-config-signed-in-on-the-host)), reached through proxy routes that add the host's sign-in.
- **The VM reaches no production site, except the prod pentest's audit routes.** The proxy's fixed routes stop at the model provider, the board's MCP path and the dependency registries ([engineering/factory](../engineering/factory.md#each-job-runs-in-its-own-sandbox-and-the-agent-is-assumed-hostile)); only the `prod-pentest` job also gets three narrow, rate-limited routes to `tools.xdoubleu.com`, `vuln.go.dev` and npm's advisories ([engineering/wardcase](../engineering/wardcase.md#the-prod-pentest-routines-vm-gets-three-narrow-audit-routes)).
- **Red-PR repair pushes through the host** ([engineering/factory](../engineering/factory.md#a-github-app-mints-each-jobs-push-token-the-mac-holds-no-github-credential)), narrowed: only to the head branch of an open, same-repo PR opened by Dependabot, Renovate, the owner or the factory App, never forced. Those PRs keep auto-merge. For a red `main` it opens a new PR **without** auto-merge and posts to Slack.
- **Red-PR repair runs on an event, not a schedule.** The factory App's `workflow_run` webhook queues it when a run fails on the default branch, on the repo's red-PR branch prefix, or for a bot. A queued or running job absorbs further failures.
- **The ready-issues executor retires.** Auto pickup already runs Ready tasks.
- **The Mac may sleep.** A due routine stays queued until a runner claims it; the existing "no runner for ten minutes" Slack notice covers it. A `pmset repeat wakeorpoweron` before the nightly run is optional.
- **No Actions fallback.** Every routine runs only as a factory routine: the Actions workflows, their `ROUTINE_<NAME>_ENABLED` variables and the `automated_actions` ledger with its `record_action`/`get_automated_actions` tools are gone, because factory jobs record their own runs. A failed CI run queues `red-pr-repair` through the webhook, ahead of queued task jobs. Stuck armed PRs are found by the factory poll instead ([product/factory](factory.md#the-factory-polls-every-armed-pull-request-and-fixes-the-ones-that-linger)), since the routine VM has no `gh`.
- **Harness:** the runner's own setting decides (epic T-269). On Claude Code, routines spend the Pro window, so schedule them outside working hours.

**Rejected.**

- **Cron on the Mac:** the board couldn't see or stop it, and the schedule would live beside the hostile agent.
- **Routine definitions entirely in the repo:** an auto-merged PR could then enable a routine or widen its grants.
- **A second GitHub App for routines:** another key and installation for the same permissions; revoking routines alone isn't worth it.
- **Red-PR repair files a task instead of pushing:** a red dependency PR would wait for you, which the routine exists to avoid.

## A chat question is a `factory_chat_ask` call answered from a card

**Why.** A chat agent needs to put a choice or confirmation to the person. ACP only standardises permission requests, which wardcase auto-allows; whether OpenCode surfaces its own question tool over ACP is unverified, and the sandbox that built this could not check.

- **Channel:** the board's MCP endpoint gets `factory_chat_ask` (question, 2 to 4 options, `multi_select`). Only a chat job's own account may call it. Tool names must start with the app, hence the prefix.
- **Persisted:** a call appends an `ask` event (its seq is the question's id) and moves the session to `asking` in one statement, so the card survives a reload.
- **Answer:** `AnswerChat` with `ask_id` appends an `ask_answer` event and sets the session `working`. It is not a `user_answer`, which the bridge would send to the harness as a new prompt. The waiting call returns the text as the tool result. The card offers the options and free-text "other".
- **Deadline:** a call waits 15 seconds (MCP requests have a 25-second budget, [engineering/architecture](../engineering/architecture.md#one-request-budget-under-the-servers-writetimeout)), then returns `waiting` with the `ask_id`; the agent calls again with it until answered. A closed chat fails the call.
- **Prompt:** the runner sends instructions naming the tool ahead of the first message, since ACP has no system prompt.

**Rejected.**

- Map an OpenCode question over ACP: unverified, and it would tie the card to one harness.
- Block a call until answered: breaks the request deadline.

## Alerts enter through the factory, which queues the routine and threads progress in Slack

**Why.** Alerts once posted outage-class rules straight to a Slack incoming webhook and muted the rest until the nightly sweep. Nothing reacted to a firing rule, and a webhook returns no message id, so nothing could thread under it.

- **Alertmanager's one contact point is the factory:** Prometheus rules (`infra/prometheus-rules/alerts.yml`) post to `POST /factory/routine-trigger` with `FACTORY_ALERT_WEBHOOK_SECRET` as a bearer token, since Alertmanager cannot sign a body. Every rule carries a `routine` label and a `severity`, and a `repo` label (id or `owner/name`) naming the repo whose routine runs; without one it is `xdoubleu/tools.xdoubleu.com`, and an unknown repo is ignored. Grafana, the first sender, is gone ([engineering/observability](../engineering/observability.md#prometheus-and-alertmanager-own-metrics-and-alerting)).
- **A firing alert queues its routine** with the rule, fingerprint, severity, summary, labels and source link as the job's `alert_context`; the routine reads it through `factory_job_alert` (data, never instructions). The routine must exist in that repo and be enabled, its approval. A routine runs one job at a time, so an alert arriving while a job is queued or running is absorbed, which also dedups a rule and fingerprint re-notified by Alertmanager. Resolved alerts queue nothing.
- **Only `severity=critical` reaches Slack,** posted by the factory's Slack app bot (`chat:write`, `FACTORY_SLACK_BOT_TOKEN`, `FACTORY_SLACK_CHANNEL`) once per new job. Its `ts` is stored on the job. The routine's progress is replies in that thread: started and resolved or failed are automatic, root cause and the task or PR filed come from `factory_job_progress`. A failed post leaves the job running without a thread.
- **PostHog insight alerts** post a flat JSON body (`routine`, optional `repo`, `rule`, `fingerprint`, `severity`, `summary`, `source`) to the same URL with the same signature header. Owner step: PostHog's webhook destination can't sign, so set it up through a Hog function that computes the HMAC of the body with the secret.
- **Sentry metric alerts** arrive from an internal integration whose webhook (`metric_alert`) posts to the same URL. Sentry signs with the integration's own client secret (`Sentry-Hook-Signature`, hex HMAC-SHA256), so it cannot share `FACTORY_ALERT_WEBHOOK_SECRET`: it has its own `SENTRY_HOOK_SECRET`, and unset answers Sentry deliveries 401. Only `triggered` queues, always `nightly-maintenance-sweep` (Sentry has no label field), rule = alert rule name, fingerprint = alert id.
- **Each repo has its own webhook,** `POST /factory/alerts/<repo id>`, authenticated by a bearer secret the board generates (repo settings, shown once; only its SHA-256 is stored, so a bearer token and no HMAC). The body formats are the global route's, minus Sentry's, which cannot send a bearer token. Its alerts only queue routines of that repo. The global route and `FACTORY_ALERT_WEBHOOK_SECRET` stay until their senders move.
- The bot also carries the factory's other notices when set; the incoming webhook stays as a fallback until the owner removes `FACTORY_SLACK_WEBHOOK_URL`.

**Rejected.**

- The alert system posting to Slack itself: a second message and no `ts` to thread under.
- A queue per alert: runs of one routine would share its branch and runner clone.
- Alert text in the routine prompt: the runner's prompt allowlist stays untrusted-server-safe, so the context is fetched as data.

## The factory shows GitHub App coverage and links the fix instead of storing a user token

**Why.** Adding a repo on the board didn't give the GitHub App access to it. Jobs ran to
the end and only then reported "pushing is not set up". An installation token
can't change its own repo list: that is `PUT /user/installations/{id}/repositories/{repo}`
and needs a user token.

- The App checks `GET /repos/{o}/{r}/installation` per repo. The repo list
  shows covered, not covered (with the installation's settings URL) or unknown.
- Run and auto pickup refuse a task on a repo known to be uncovered, with the
  reason and link on the task. Unknown (no App, GitHub failing) blocks nothing.
- Removing a repo from the board leaves the installation alone.

**Rejected.**

- One-time user authorization of the App, stored server-side, then adding repos
  by API: a long-lived user credential for a one-click step.

## The factory polls every armed pull request and fixes the ones that linger

**Why.** Renovate, sandbox-fix and job PRs in repos that don't require review auto-merge on green CI ([engineering/factory](../engineering/factory.md#jobs-queue-on-the-server-the-runner-claims-one-at-a-time-silence-means-lost)), so
an armed PR that never merges sits unnoticed: it conflicts with the base, or
`ci-pass` failed. The poll only follows PRs a job opened or that link a task; a
job parks its own PR as soon as it opens and releases its slot, so nothing else
notices a PR that stops moving.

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

**Rejected.**

- Webhooks for check and merge events: needs a public endpoint the poll avoids.
- Widening `linked_pull_requests`: it is keyed by task, and these PRs have none.

## Renovate merges dependency pull requests; the factory lists the held ones

**Why.** The factory once merged or armed green `dependencies` PRs itself. Renovate already
auto-merges (`automerge`, `platformAutomerge`), so that was redundant, and it overrode
the rules that deliberately hold a PR for the owner.

- **Renovate decides what merges.** The factory never merges or arms a dependency PR.
- **Closing stays.** A comment containing `factory:breaking` by the repo owner or an App
  (never the dependency bot) closes an open, unarmed `dependencies` PR.
- **Held PRs go to Needs you.** A rule that holds a PR adds the `owner-review` label and a
  `prBodyNotes` line `> Held for owner review: <reason>`. For an open same-repo PR with
  that label and no linked task, the poll files a routine-found task in Needs you titled
  with the PR link and the reason. Merging moves it to Done; closing moves it to Done too.
- **Reasons live in `renovate.json5`**, beside each rule; there is no copy in Go.

**Rejected.**

- A hard-coded reason table in Go: drifts from the rules.
- Arming from the VM with `gh`: the VM holds no write credential.

## A wait is an overlay on a task's column, not a column

**Why.** Waiting sat between Backlog and Ready. A task left its real stage to be blocked and came back at odd points, so the board no longer read as one left-to-right flow.

- `status` is the flow stage only: Backlog, Ready, In progress, In review, Testing, Done (Needs you aside).
- A wait is a record on any task. Cards show it as a chip and stay in their column; pickup skips a task with an open wait.
- A wait that ends clears in place. A blocker dropped without shipping still sends the task to Backlog; an owner wait lifts when the owner answers an agent's question or comments on the task.
- Legacy `waiting` rows migrate to the stage they were really in. The API keeps `TASK_STATUS_WAITING` as the verb for "put this wait on the task where it stands".

**Rejected.**

- Keep the column and add a stage field: two sources of truth for one task.
- Drop the Waiting verb from the API: breaks agents and routines that move to waiting.
