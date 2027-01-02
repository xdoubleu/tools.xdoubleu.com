# Platform: product

The shared base every app stands on: identity, navigation, sharing, agents and operations.

## Intent

- One sign-in for everything, passkeys only.
- Pocket ID's "My apps" is where everyone starts and finds the apps they may open. The platform has no start page of its own.
- Access is granted per app. A program such as Claude or Open WebUI acts for the person, within what they allow it on the consent screen; an agent that works unattended has an identity of its own.
- Withdrawn access takes effect immediately, for people and programs.
- A link that a device uses, such as a Kobo or a calendar, belongs to one person and stops working when that person loses access.
- Family is managed in one small app of its own: everyone manages their own by inviting and accepting, without an admin. Apps only read it.
- Accounts at other services, and the mail that apps send, are managed in one small app, [Connections](../connections/product.md). Notifications reach the owner's devices through the shared web push service.
- Usage is recorded to see how pages are used and whether they need a redesign, not to count visits. Someone without an account is never recorded: they agreed to nothing.
- The owner gets a monthly mail with what the setup costs: one estimated total and a breakdown across tokens, the server and the other paid services, with estimates marked and missing sources named. Splitting costs per person comes later.
- An urgent alert reaches the owner through the Alerts app and web push on their devices, independently of the app it describes; an independent dead-man check emails the owner when the alert path stops. Everything else waits for the agents as a task on the board, a project in Todos.
- The owner sees how the server and server-only services behave in one internal Grafana: Prometheus metrics and dashboards, reached only over the VPN behind Pocket ID.
- Code quality and agent-fix success are visible over time: per-app quality trends and counts of issues flagged, fixed and reworked in Grafana.
- It runs on one small server for one operator. Offline reads on a phone cover visited pages, opened Books and Feeds stream items, and the offline shell supports queued offline writes that sync when back online.

## Tried and rejected

So nothing here is tried again without a new reason.

**Agents**

- An agent acting on the person's session with a flag: the flag can't be trusted once the token is the same.
- A role check per tool: one forgotten tool leaks; the default is closed.
- A static token per agent: it never expires and can't be revoked without a deploy.
- A separate permission system for agents: two access systems to keep in sync.

**Family**

- Per-app sharing or a separate contacts list: each app had to reimplement it.
- Several families per user.
- Data that belongs to a family: on leaving it had to be split, or someone lost what they made.

**Navigation**

- A tab bar per app: two bars compete on a phone and each app invents its own.
- Public share links to stats pages: capability URLs on a personal site that leaked more than a view needs.

**Notifications and analytics**

- One combined digest: two audiences couldn't filter or mute separately.
- A consent gate or opt-out: a deliberate choice for a family platform.
- Anonymous analytics: loses per-person, cross-device correlation.
- Slack for app notifications: dropped; the owner's alerts go to devices as web push and the rest land on the Todos board.

**Observability**

- A dashboard or status page per server-only service: another surface per service; one internal Grafana covers metrics and dashboards.
- A public observability address: monitoring data stays private to the VPN and Pocket ID.
