# Factory: product

A board where the owner and agents plan work, and a controller on the server that steers approved work in Open Terminal in the coding VM on the owner's Mac.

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
- The legacy factory app and runner are retired. The board lives in Todos; a controller on the server and routines return later.
- The controller is its own server component, not a routine or automation and not inside Open WebUI. It polls the board and steers per-job sandboxes in Open Terminal in the coding VM on the owner's Mac through the same tunnel Open WebUI uses, with its own key and workspace; code never runs on the VPS or the Mac host.
- Open WebUI is an interactive chat front door, not the factory's controller or approval gate; the controller never goes through its sessions.

## Not

- A local app or an ADE: agent IDEs are a saturated market, and the owner prefers the board's simple UI.
- Chat or interactive sessions from the factory: interactive work stays in OpenCode, Claude Code or Open WebUI with Open Terminal.

## Direction

- The controller returns after the board and alerts are settled; OpenCode with cheap models is the runner and routines return later.
- Routines return one at a time after a dry run: prod-pentest, red-pr-repair, retros and PostHog UX discovery; board hygiene stays dropped. Routines only look and make cards, the owner sets board rules and only the owner moves cards to Ready. They work across multiple projects through the factory setup, each project with its own board, and check-in's automated maintenance routines return with that rework.
- Review comments on pull requests arrive as events at the factory, map to the task and job, and are processed as review feedback: the agent responds on the PR and updates the card.
- Code mode: typed, scriptable MCP tool access out of the box for any harness.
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
- Controller through Open WebUI: jobs would mix into chat sessions and depend on a chat loop.

**Controller**

- Controller on the Mac: the old runner needed local access; Open Terminal is the machine API, so the controller is a server service.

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
