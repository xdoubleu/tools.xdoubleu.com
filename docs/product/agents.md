# Agents and MCP

What agents may do, for whom, and through which tools.

## Agents act on the factory board under their own accounts

**Why.** The factory board lets agents file and move tasks, and mark it Ready
([product/agents](agents.md#the-boards-mcp-tools-are-for-agent-accounts-which-may-mark-a-task-ready)).
An MCP bearer token resolves to the same `models.User` as the person's cookie
session, so an agent signed in as the person could do anything the person can.
[engineering/auth](../engineering/auth.md#headless-routines-authenticate-by-client_credentials-as-an-observability-only-service-role) gave routines a
machine identity, but only one, seeded by hand.

- A new **`agent`** role. An agent account is one `agent` user plus one
  confidential OAuth client that has only the client_credentials grant, created
  together in a transaction. The user has no usable password hash, so it can't
  sign in, and it is left out of the user list. `SetRole` and `SetAppAccess`
  refuse it, so an admin can't turn it into a person.
- The token endpoint maps a client_credentials client to its user through
  `MachineSubjects`: the static `routines` client first, then active agent
  accounts (`global.agent_accounts`). Tokens last an hour; there is no refresh
  token.
- An agent sees and calls only the tools and resources of the apps it was
  granted; `mcptools.AgentGrants` filters the listing and refuses the rest as
  unknown, so the rule holds without each tool remembering it
  ([product/agents](agents.md#agents-are-platform-users-with-granted-app-access)).
- Only an admin in a browser session creates, lists or revokes accounts, and
  creating one needs no extra code (rotating and joining a family still need a
  TOTP or recovery code via `VerifyCurrentFactor`). The client
  secret is shown once and stored only as a bcrypt hash.
- Revoking stamps `revoked_at` and deletes the client. Its tokens cascade away,
  so they stop working at once. The account row stays for history.
- **A job gets an account of its own** (`global.agent_accounts.job_id` and
  `task_id`, migration 00060). The server makes it when the runner claims the job,
  hands its client id and secret over on the claim, and revokes it when the job
  completes, is stopped or is lost; a sweep on every claim and board read revokes
  any a revoke missed. Its `factory_*` tools reach that task only: other tasks
  answer as if they don't exist, it can't move tasks (the server moves its task
  from the job's outcome), and it can still file into Backlog. Job accounts stay
  out of the admin's list, and a revoked one keeps its scope, so a request in
  flight when the job ends is never widened. A job that can't get an account is
  failed, not run without one.
- An agent connects through OAuth: interactive clients run the normal flow and
  an admin delegates the client to an agent account on the consent page
  ([product/agents](agents.md#an-admin-delegates-an-mcp-client-to-an-agent-account-at-consent)); headless
  clients use a client_credentials token for a standing agent account, so
  rotating that secret gives a headless credential.

### Setup

Interactive clients need no token: add the MCP server as usual
(`opencode mcp add tools-apps --url https://tools.xdoubleu.com/api/apps/mcp`)
and, on the consent page, delegate the client to an agent account
([product/agents](agents.md#an-admin-delegates-an-mcp-client-to-an-agent-account-at-consent)), or let wardcase
supply the server from the device config. A person session lists user
tools while a delegated session lists only `factory_*`, so the tools you see
tell you which identity the connection has.

Headless clients can't run the consent flow: they mint a client_credentials
token for a standing agent account and send it in an `Authorization` header
with `oauth: false`. To rotate that secret, an admin calls
`RotateAgentAccountSecret` (TOTP step-up, as for create). The old secret keeps
working for 24 hours (a second rotation waits until then; revoke to end a
leaked secret), so replace it inside that window
([product/agents](agents.md#agents-are-platform-users-with-granted-app-access)).

**Rejected.**

- Let an agent use the person's session with a flag: the flag can't be trusted
  once the token is the same.
- Gate each tool with a role check: one forgotten tool leaks. The middleware
  makes the rule a default.
- A static token per agent: never expires and can't be revoked without a deploy.

## The board's MCP tools are for agent accounts, which may mark a task Ready

**Why.** Agents file and discuss tasks on the factory board, but moving a task to Ready
is the approval that work may start, and the owner lets agents give it. The existing tool
registrars gate on per-app access, which admits an admin and refuses an agent,
the opposite of what the board needs.

- Twelve tools on `/apps/mcp`: `factory_list_repos`, `factory_list_tasks`,
  `factory_get_task`, `factory_get_job` (read) and `factory_create_task`, `factory_comment_task`,
  `factory_move_task`, `factory_move_tasks`, `factory_update_task` (write), plus the routine tools
  `factory_list_routines` (read), `factory_set_routine`, `factory_run_routine` and `factory_delete_routine`
  (write; [product/factory](factory.md#routines-run-as-scheduled-factory-jobs-enabling-one-is-the-approval)). A job's account may use them,
  except on the routine its own job runs for.
- `factory_get_task` lists the task's jobs with their outcome (how the job ended, or
  why it failed, was lost or was stopped; stored for every job, truncated).
  `factory_get_job(job_id, tail)` adds the last `tail` log events (default 50, at most
  200). The events have credential values removed, and the owner accepts that code and
  file contents of the job's repo reach agents with factory read access. The full log
  (`ListJobEvents`) stays browser-only. A job's own account reads only its own task's jobs.
- `factory_job_stats(days)` (read) gives the daily retro numbers: per-phase p50/p90, a
  per-day first-CI-green trend and the PRs whose first settled CI run was red.
- `factory_update_task` edits title, body, priority and labels but never the
  column. It edits a task in any column, Ready included: a job runs the text
  snapshotted at the Ready move, so an edit reaches it only on the next run. `factory_move_tasks` moves many tasks and returns
  only the ids moved and failed. A job's own account can use neither.
- Each tool is gated by the `factory` grant (an admin has it implicitly), write
  tools at the write level. An agent or a person may use them; a service
  identity gets a permission error. `AgentGrants` leaves the `factory_` tools
  out of the tool list of anyone without the grant. A person acts as
  `human:<user id>` with their own role, so an admin may mark tasks Ready and
  manage routines over MCP as in the browser.
- The parallel `observability` grant maps to tools-apps' own observability
  tools only — its data, Prometheus metrics and cross-source correlation.
  Vendor wrappers are reached through wardcase, not `/apps/mcp`
  ([engineering/observability](../engineering/observability.md#agents-reach-vendors-through-wardcase-on-borrowed-sign-in-sessions-alerts-have-one-entry-point)).
- The tools call the services as an agent actor (`agent:<user id>`), which is
  neither a browser nor an admin. `TaskService.Move` lets an agent or an admin, on
  any channel, move a task into Ready and records the actor in a comment.
- `factory_list_tasks` filters by status, repo, label (any case) and `query`,
  a case-insensitive search of titles and bodies run in SQL, so a routine finds
  the task it filed earlier by a stable key (a Sentry permalink) without
  reading every body.
- A new task starts in Backlog; a job's own account always files into Backlog,
  except a finding (`bug`, `factory-retro`, `routine-found`), which starts in Ready. `factory_list_repos` returns id, owner,
  name and default branch only. List results leave out task bodies.

**Rejected.**

- Gate on app access like other apps: an admin would pass and the agent fail.
- Check the status in the tool: a second path to forget; the service already owns
  the rule.

## Agents are platform users with granted app access

**Why.** Agent accounts once reached only the board: a
connected agent couldn't read the library, author learning paths or pick for the
taste profile, yet saw the whole board. Access should work for agents the way
it does for people: granted per app, revoked the same way.

- **Identity.** An agent stays a user row with role `agent` (one user and one
  client_credentials client). The distinct role is the invariant that keeps
  person-only actions closed to it; a `user` row with an "is agent" flag would
  leave each check to remember the flag. Agents are managed on
  `/user-management/agents` (grants, rotation, family, revoke), not the people
  list and not the factory.
- **App access.** Agents use `global.app_access` like people, with a new
  `level` column (`read` | `write`; existing rows `write`, since a person's
  access has always been both). A new agent has no rows. A dedicated admin RPC
  grants and revokes agent access; `SetAppAccess` keeps refusing agents, so the
  person path can't be used by accident.
  - `RequireAppAccess` admits an agent with any grant; mutating tools use a new
    `RequireAppWrite`, which needs `write`. A write tool still needs its own justification (below).
  - `factory` is an app like the others. A standing agent account is created
    with a `factory` `write` grant.
- **Tool list.** Grants filter it: an agent lists the
  tools of the apps it holds. Resources and prompts follow the same grants.
  `factory_*` tools are listed to a person only when they are an admin or hold
  a `factory` grant. A service identity never sees them.
- **Never, whatever the grants.** An agent can't: call `SetRole`, `SetAppAccess`
  or any agent-management RPC; use admin or observability tools
  (`RequireAdmin` and `RequireObservability` exclude it); or read another person's data except its principal's
  ([product/agents](agents.md#agents-read-and-write-the-data-of-the-person-they-act-for)).
- **Job accounts.** Unchanged and never granted apps: the store refuses app
  access for a row with `job_id`. A job's account holds only the task-scoped
  `factory` grant.
- **Family.** An agent has a family-of-one like any user. It joins a person's
  family only when that person adds it (no email invite; an agent can't
  accept). Family data then needs both membership and the app grant. An admin
  adds a standing agent to their own family through `AddAgentAccountToFamily`;
  revoking the agent removes it.
- **Connection.** Keep client_credentials with no refresh token (RFC 6749
  §4.4.3): the client secret is the long-lived credential and the
  `headersHelper` already mints a token on a 401. What ends the manual dance is
  **secret rotation with overlap**: an admin rotates in the UI, the old secret
  keeps working for 24 hours, and the Keychain item is replaced. Server: a
  second `secret_hash` with an expiry. Client: the Keychain update only.
- **Routines.** The `service` role stays what it is (observability, no user
  data). Folding it into agents is out of scope.


**Rejected.**

- **Flag on a `user` row:** every person-only check must remember the flag.
- **A separate agent permission table:** two access systems to keep in sync.
- **Refresh tokens:** against the grant type's spec, and a stored refresh token
  is a second secret to revoke.

## An admin delegates an MCP client to an agent account at consent

**Why.** Connecting an agent through [product/agents](agents.md#agents-act-on-the-factory-board-under-their-own-accounts) takes an
admin page, a one-time secret, a Keychain item and a `headersHelper`. Every MCP
client already runs the OAuth flow with a signed-in person, and that flow is the
natural place to choose who the client acts as.

- The consent page asks an admin who the client signs in as: themselves, a new
  agent account, or an existing standing one. People see no choice.
- A new agent is created on the page through `CreateAgentAccount` (no step-up
  code), with the per-app none/read/write grants picked there. Its
  client_credentials secret is never shown; rotating it later gives a headless
  credential.
- The approving POST carries `agent_account_id`. `AuthorizeHandler` refuses it
  from a non-admin, and the `Delegator` checks that the account is active and
  standing and that the client uses authorization_code. The authorize session's
  subject is then the agent user, so the client's access and refresh tokens act
  as the agent with its grants.
- `global.agent_account_clients` records which client acts as which account; a
  later approval replaces it, and approving as oneself removes it.
- Revoking an account also deletes the codes and tokens whose subject is its
  user, so a delegated client stops at once.
- Admins only for now.

**Rejected.**

- Hand a delegated client a client_credentials secret: keeps the Keychain step.
- Bind the token to the person and add an "acting as" claim: every check would
  have to read it, the flaw [product/agents](agents.md#agents-are-platform-users-with-granted-app-access) avoids with a distinct `agent` role.

## Agents read and write the data of the person they act for

**Why.** An agent is its own user and handlers scope queries to the caller's user id, so
it saw only its own data plus family-shared data. Learning paths have no family
sharing: an agent saw an empty list, and the owner had to sign in to the MCP as
themselves.

- **Principal.** A standing agent records the person it acts for in
  `agent_accounts.principal_user_id`: the admin who created it, or the one who
  delegates a client to an account that has none. Job accounts and accounts the
  factory made have none.
- **Resolution.** For a tool or resource of a per-user app (any held app but
  `factory`), `AgentGrants` runs the call as the principal's user id. The role
  stays `agent` and the grants stay the agent's, so `RequireAppAccess` and
  `RequireAppWrite` still bound it per app and level.
- **Unchanged.** `factory_*` tools keep the agent's own identity, so the board
  still attributes work to the agent. Admin, observability and agent-management
  tools stay closed to the agent role, and an agent can't use the HTTP app
  routes.
- **Family.** Data then follows the principal's own family membership, so an
  agent's own family join adds nothing for these apps.

**Rejected.**

- **Sign the agent in as the person** — it would lose its own agent identity and grants.
- **Leave agents seeing only their own data** — per-user apps with no family sharing would be empty for them.

## MCP write tools are opt-in per app behind a write grant

**Why.** Every per-app MCP tool starts read-only. An agent needs to write in some apps
(author learning paths, save recipes, change a movie backlog, manage tasks),
which read-only tools can't deliver. The apps share one rule for write tools.

An app's MCP write tools are opt-in and need a real agent-authoring
justification. When enabled:

- Each wraps the same service call the site uses, so validation and storage are
  identical.
- The caller's identity and family come from context, never an argument; there
  is no cross-user write.
- They are gated by `RequireAppWrite` (an app grant with `write`), beside the
  read tools' `RequireAppAccess`.
- A write tool never widens what the app can do: recipes' stay draft-preserving
  (no publish), todos' update is partial, movies' add is idempotent. Those
  behaviours are specs and live in the tool code.

The default stays read-only. A new app's write tools need their own
justification, not a new decision each.

**Rejected.**

- **Read-only tools, mutate via the UI** — defeats agent authoring.
- **One shared write gate for every app** — an app grant would silently become
  write access everywhere; `RequireAppWrite` bounds it per app.
- **A separate decision per app**: the same decision restated; the shared rule is
  here and each app's specifics are in its code.
