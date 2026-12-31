# Platform: engineering

How Platform is built, and the technical decisions behind it.

## Constraints

- Identity is always on. Pocket ID owns people, sign-in, app permissions and agent clients. Apps store Pocket ID's ID of a person with their data; there are no user records beside it.
- An app is one group in Pocket ID for people, and one read and one write permission for clients acting for a person or as an agent. A missing group or permission means no access.
- Groups are narrow: managing what an app's users share, or setting the factory to work, is a group beside the app's own. Administering the platform opens no app.
- Pocket ID is the gatekeeper, and an app does nothing about it. One gateway, agentgateway, stands in front of every app: it signs people in, checks their groups and tells the app who it is. An app has no sign-in, session, token or key code, and answers only the gateway and the apps that may ask it for data. Each app has its own key for that, so one that is broken into can't pose as the gateway to another.
- Forgetting something leaves it closed: an address or MCP tool is for the app's admins until the app's access list opens it to its users or to everyone. In an app without admins it is then open to nobody. The gateway applies that list, not the app. Whose data someone may see stays a rule in the app.
- That list also names the app's users group and, if it has one, its admins group; nothing else repeats their names.
- An app also lists there what it needs: Family, or a connection such as Steam. Whoever has the app can then open that part too, without a group or assignment of its own, and Connections shows only what the visitor's apps need. An app gets only what it lists.
- Pocket ID's settings, groups and clients are applied from this repo on merge, with the groups taken from that same place, so they come back if it is ever set up again. Three clients are made by hand because only an admin can grant a client access to Pocket ID's own API: `opentofu` for the apply, and `connections-api` and `gateway-api` for Connections and the gateway ([runbook](../../infra/pocket-id/README.md)). Every client has an icon. Who is in a group is managed in Pocket ID only. A group or client that already exists is adopted, and none is ever deleted this way.
- The platform's own pages, such as Connections, are behind the same gateway as the apps.
- The gateway's settings are in this repo. Apps rely on nothing of it but who the visitor is and their groups, so another gateway can replace it. Its version is fixed, and an update first passes tests with a real Pocket ID.
- A session is Pocket ID's: signing out of Pocket ID signs out of every app. Only the gateway handles its cookie.
- An agent that acts without a person signed in is a Pocket ID client of its own; the platform records which person it acts for.
- A token alone is not proof of access: the gateway asks Pocket ID who is behind it and which groups they have now, and remembers the answer for seconds. If Pocket ID is down, everything behind sign-in closes within seconds; what is public stays open. One exception: a right taken from a program itself, rather than from the person or their consent, counts once its token expires, within the hour.
- A device that can't sign in, such as a Kobo or a calendar, uses a key from Pocket ID that works for that one use only. Its owner makes it in the app, without an admin, and can withdraw it. Pocket ID checks it, asked by the gateway; the app keeps no key and never checks one.
- [Connections](../connections/engineering.md) keeps every connection to another service and sends the apps' messages. An app has no connect flow, no token table, and no key for Slack or mail.
- An app's background jobs run in its own program, so they stop and start with that app only.
- Every app answers a health check through the gateway without a sign-in, and an alert watches it from outside.
- Urgent alerts go from the monitoring straight to Slack, past every app of our own.
- Risky actions, such as adding a runner, ask for the passkey again through Pocket ID.
- Family is a convenience built on top of identity, not part of it: identity works without it.
- One app is one group, however many navigation entries it has.
- Every app has its own hostname and its own Pocket ID client, open only to its group. An existing app moves once, when it is reworked, because moving loses the installed icon, the session and unsent offline changes. Its old address sends people on.
- One MCP address serves everything on the server, at the root of a hostname of its own: the gateway sends each request to the right app's own MCP server and shows only the tools of the apps someone may use. A new service is added there, never to each client. What a client may reach there comes from Pocket ID, not from a list of tools per client.
- MCP clients identify themselves with a metadata document, and only approved ones get in.
- Other repos of the owner join by registering with the board and monitoring, never by importing platform code. Each keeps its own sign-in.

## Not

- A gateway of our own: this is what open source gateways are for.

## Direction

- Co-locate each app (layout in [engineering](../engineering.md#code-layout)).
- Agents authenticate with the Workload Authorization Grant once the draft settles and Pocket ID accepts it. Until then the gateway checks the factory's job tokens.

## Tried and rejected

So nothing here is tried again without a new reason.

**Architecture**

- Kubernetes: the cluster's own footprint eats the box, for one operator.
- Module federation or a package per app: runtime and versioning cost for one consumer.
- Traefik with oauth2-proxy as the gateway: used far more, but it takes a copy per app and still needs another gateway for MCP.
- Pomerium as the gateway: an MCP address per app instead of one for all.
- All apps in one server: a change to one app then ships and can break all of them.
- River for the job queue: checked, and it did not fit.
- Raising the write timeout: every handler would hang longer on a stalled dependency, and the cut would still be silent.

**Auth**

- An authorization server of our own: a large, security-critical part to maintain for what Pocket ID does.
- Grants of our own beside identity-provider groups: two permission systems to keep in sync.
- Family as an identity-provider group: only an admin manages groups, and a key that lets the platform change them could hand out admin rights.
- A separate policy engine such as OPA: a second language and its own files, while the gateway's own rules with a closed default cover the need.
- Pocket ID for connections to other services: it only tells apps who someone is, and keeps no tokens of other services.
- Nango for those connections: another service to run and secure, for three connections.
- Copying groups over SCIM: a removed group would count only minutes later.
- The unmaintained upstream fosite or Hydra's in-tree copy: silent advisories and untrackable releases.
- Making the service role an admin: one injected prompt could escalate.

**CI**

- Whole-file thresholds or a hosted coverage service: misleading, and outages blocked every merge.
- Hand-computed cache keys shared across jobs: they silently never hit.

**Data**

- Apps reading each other's tables: a schema change in one breaks another unseen.
- One shared schema: loses per-app ownership of migrations.

**Deploy**

- Pushing to `main` directly.

**Observability**

- A hand-rolled time-series store or Grafana dashboards: rarely opened, costly to keep.
- Self-hosted analytics: another service at personal scale.
- New tools-apps wrappers for vendor data: each action needs our own tool and costs context.

**Offline**

- Background Sync: not in iOS Safari.
- Caching API responses in the worker: POST bodies can't be cache keys.
- An idempotency-key table: a cleanup job, and offline rows still couldn't reference each other.
- Conflict UI: more than one family's data needs.

**Web UI**

- Documented but unchecked rules: the code drifted from them.
