# Agents

What an agent may do, as whom, and through which tools.

## Intent

- An agent is a user of its own, with the agent role, so person-only actions stay closed to it without each check remembering a flag.
- Access works as for people: granted per app, at read or write level, and revoked the same way. A new agent has no access.
- A standing agent acts for one person, its principal: in per-user apps it reads and writes that person's data within its own grants. On the board it keeps its own identity, so work is attributed to the agent.
- An admin connects an agent client through the normal sign-in: on the consent page they choose to sign the client in as themselves or as an agent account. Headless clients use a rotating secret, with a 24-hour overlap so rotation needs no downtime.
- Each factory job gets its own short-lived agent account, scoped to its task, revoked when the job ends.

## Constraints

- An agent can never change roles or grants, manage agents, use admin or observability tools, or read anyone but its principal.
- Every app's agent tools start read-only. Write tools are opt-in per app, need a real agent-authoring reason, call the same service the site uses, and never widen what the app can do.
- A job that can't get its account fails rather than running without one.

## Not

- An agent acting on the person's session with a flag: the flag can't be trusted once the token is the same.
- A role check per tool: one forgotten tool leaks; the default is closed.
- A static token per agent: it never expires and can't be revoked without a deploy.
- A separate permission system for agents: two access systems to keep in sync.
