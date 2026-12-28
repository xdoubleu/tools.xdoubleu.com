# Factory: product

A board where the owner and agents plan work, and a runner that does approved work unattended on the owner's Mac.

## Intent

- The owner captures intent on the board; agents refine, build, repair and monitor; the owner approves and reviews.
- Unattended work is safe by construction: the agent is assumed hostile, every approval is a person's (or an agent the person trusts), and no credential reaches the agent.
- Routines keep the repos healthy (red PRs, alerts, security, UX friction) without the owner polling for problems.
- It works for any of the owner's repos, not just this one.
- It can do any kind of work unattended; interactive coding sessions happen elsewhere.
- Its routines read GitHub and Sentry through the platform's connections.

## Constraints

- The board is the only place approval happens. GitHub issues are not used.
- Ideas go to the todos `Ideas` project in one sentence, unrefined. Refining grills an idea into a spec on a Backlog card; a feature that changes a unit's intent gets its docs PR first. Only the owner moves a card to Ready, for now; agents may not.
- A repo's require-review setting governs every PR the runner opens, sandbox fixes included: when on, nothing is armed to auto-merge and the owner is asked to review.

## Not

- A local app or an ADE: agent IDEs are a saturated market, and the owner prefers the board's simple UI.

## Direction

- A WIP limit across In progress, In review and Testing, and a separate verifier that signs off a job's work before review.

## Tried and rejected

So nothing here is tried again without a new reason.

**Alerts**

- The alert system posting every alert to Slack itself: no message to thread under. Only urgent ones do, for the owner.
- A queue per alert: runs of one routine would share a branch.

**Approval**

- Approval by author check alone: the routine files the task itself.

**Board**

- A Waiting column: tasks left their real stage and came back at odd points.
- Linear: its free plan caps active issues.
- Plane: too heavy for the shared VPS.
- The board inside todos: jobs, PRs and approval rules would crowd a personal list.

**Chat**

- Chat or interactive sessions from the factory: the owner won't use them.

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
