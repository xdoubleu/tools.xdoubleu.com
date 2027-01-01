# Factory: product

A board where the owner and agents plan work, and a separate controller that does approved work unattended on the owner's Mac.

## Intent

- The board is a project in Todos, reached at `todos.xdoubleu.com` behind Pocket ID and open only to its admins. Cards are normal Todos tasks with their own sections, comments, labels and links; there are no legacy task numbers.
- The owner captures intent on the board; agents refine, build, repair and monitor; the owner approves and reviews.
- Ideas go to the Todos `Ideas` project in one sentence, unrefined. Refining grills an idea into a spec on a Backlog card; a feature that changes a unit's intent gets its docs PR first. Only the owner moves a card to Ready, for now; agents may not.
- Unattended work is safe by construction: the agent is assumed hostile, every approval is a person's (or an agent the person trusts), and no credential reaches the agent.
- It works for any of the owner's repos, not just this one, and can do any kind of work unattended; interactive coding sessions happen elsewhere, through OpenCode, Claude Code or Open WebUI with Open Terminal.
- Its GitHub and Sentry tokens come through Connections; alert rules and issue signals belong to Alerts.

## Constraints

- The board is the only place approval happens. GitHub issues are not used.
- A repo's require-review setting governs every PR the controller opens, sandbox fixes included: when on, nothing is armed to auto-merge and the owner is asked to review.
- The legacy factory app, routines and runner are paused and being retired. The board lives in Todos; a separate controller and routines return later.
- The controller is its own component, not a routine or automation. It pulls approved cards from the board and runs each job in an isolated Open Terminal sandbox from the wardcase image on the owner's Mac; code never runs on the VPS.
- Open WebUI is an interactive chat front door, not the factory's controller or approval gate.

## Not

- A local app or an ADE: agent IDEs are a saturated market, and the owner prefers the board's simple UI.
- Chat or interactive sessions from the factory: interactive work stays in OpenCode, Claude Code or Open WebUI with Open Terminal.

## Direction

- The controller returns after the board and alerts are settled; routines return later.
- Routines deferred until then: prod-pentest, red-pr-repair, retros and PostHog UX discovery. Board hygiene is dropped.
- A WIP limit across In progress, In review and Testing, and a separate verifier that signs off a job's work before review.

## Tried and rejected

So nothing here is tried again without a new reason.

**Alerts**

- The alert system posting every alert to a chat channel itself: no message to thread under. Urgent ones go to the owner's devices as web push; the rest land on the board.
- A queue per alert: runs of one routine would share a branch.

**Approval**

- Approval by author check alone: the routine files the task itself.

**Board**

- A Waiting column: tasks left their real stage and came back at odd points.
- Linear: its free plan caps active issues.
- Plane: too heavy for the shared VPS.
- A board of its own apart from Todos: a second task store; the board is a normal Todos project.

**Chat**

- Chat or interactive sessions from the factory: the owner won't use them.
- Open WebUI as the factory controller: chat-driven, with no board queue, stop or per-job identity.

**Pull requests**

- Webhooks for check events: a public endpoint the poll avoids.
- The factory merging dependency PRs itself: it overrode the rules that hold one for the owner.
- Storing a user token to add repos to the App: a long-lived credential for a one-click step.

**Review**

- A per-author exception: authors can be spoofed and a routine files its own tasks.

**Routines**

- A routine or automation as the controller: routines are workstreams, and an automation can't show or stop a job on the board.
- Cron on the Mac: the board couldn't see or stop it.
- Routine definitions in the repo: a merged PR could enable a routine or widen its grants.
- Repair filing a task instead of pushing: a red dependency PR would wait on the owner.
