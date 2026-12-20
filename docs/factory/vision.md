# Factory vision

A board where the owner and agents plan work, and a runner that does approved work unattended on the owner's Mac.

## Intent

- The owner captures intent on the board; agents refine, build, repair and monitor; the owner approves and reviews.
- Unattended work is safe by construction: the agent is assumed hostile, every approval is a person's (or an agent the person trusts), and no credential reaches the agent.
- Routines keep the repos healthy (red PRs, alerts, security, UX friction) without the owner polling for problems.
- It works for any of the owner's repos, not just this one.

## Constraints

- The runner is two processes: a Swift menu-bar app owns everything Mac-native, and the Go runner does the work. Go never wraps AppKit.

- The board is the only place approval happens. GitHub issues are not used.
- The runner pulls work; the Mac accepts no inbound connection.

## Not

- A local app or an ADE: agent IDEs are a saturated market, and the owner prefers the board's simple UI.

## Tried and rejected

So nothing here is tried again without a new reason.

**Core**

- Its own repo now: a cross-repo release for every board change while one host consumes it.

**GitHub access**

- A personal access token on the Mac: long-lived, broad and readable by a hostile agent.
- A deploy key: can push but can't open a PR.

**Jobs**

- Pushing jobs to the Mac: it accepts no inbound connection.
- A server-side timer for lost jobs: a read-time sweep needs none.

**Runner**

- A shared secret in the environment: no revoke or rotate from the phone.
- The runner as an OAuth client: it would carry a user identity and tools it must not have.
- Go bindings or cgo for Mac-native parts: hoops for what Swift does directly.
- Server-pushed updates: the server could install arbitrary code on the Mac.

**Job sandbox**

- A shared VM (Docker Desktop) or a process-level sandbox: weaker isolation.
- A general per-job egress allowlist: repo-defined egress is how a hostile agent gets out.

**Alerts**

- The alert system posting to Slack itself: no message to thread under.
- A queue per alert: runs of one routine would share a branch.

**Approval**

- Approval by author check alone: the routine files the task itself.

**Board**

- A Waiting column: tasks left their real stage and came back at odd points.

**Chat**

- Resuming a chat after a runner restart: the sandbox and its turn are gone.

**Pull requests**

- Webhooks for check events: a public endpoint the poll avoids.
- The factory merging dependency PRs itself: it overrode the rules that hold one for the owner.
- Storing a user token to add repos to the App: a long-lived credential for a one-click step.

**Review**

- A per-author exception: authors can be spoofed and a routine files its own tasks.

**Routines**

- Cron on the Mac: the board couldn't see or stop it.
- Routine definitions in the repo: a merged PR could enable a routine or widen its grants.
- Repair filing a task instead of pushing: a red dependency PR would wait on the owner.

## Direction

- Fold the board core (wardkeep) back into the api's factory: a second host never came, and the module boundary costs CI wiring and go.mod drift.
- Make the runner part of wardcase (`wardcase runner`): one binary and version for local use and factory jobs, with the menu bar as packaging.
- A WIP limit across In progress, In review and Testing, and a separate verifier that signs off a job's work before review.
