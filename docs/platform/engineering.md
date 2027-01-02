# Platform: engineering

How Platform is built, and the technical decisions behind it. Product behavior is in [product](product.md) and each unit's product doc; this file holds the shared architecture, access and data constraints.

## Constraints

- Identity is always on. Pocket ID owns people, sign-in, app permissions and agent clients. Apps store Pocket ID's ID of a person with their data; there are no user records beside it.
- An app is one group in Pocket ID for people, and one read and one write permission for clients acting for a person or as an agent. A missing group or permission means no access.
- Groups are narrow: managing what an app's users share, or setting the factory to work, is a group beside the app's own; Connections administration and board administration are separate groups. Administering the platform opens no app.
- Pocket ID is the gatekeeper, and an app does nothing about it. One gateway, agentgateway, stands in front of every app: it terminates TLS, signs people in, checks their groups and tells the app who it is. It is the only public entry point; the deploy controller's internal proxy sits behind it and only picks the healthy container per app. An app has no sign-in, session, token or key code, and answers only the gateway and the apps that may ask it for data. Each app has its own key for that, so one that is broken into can't pose as the gateway to another. App-to-app keys are static `<APP>_*_KEY` values derived from `APPS_KEY`, not Pocket ID client credentials.
- Every service runs on its own Docker network and joins only the pair networks it needs to reach another. Every app runs in its own container. No app can reach monitoring or SSH.
- Internal apps are behind the same gateway and Pocket ID access list as public apps, but on private hostnames reachable only over the VPN with Pocket ID sign-in; none has a public hostname. Internal apps share private hostname routes and a Zero Trust policy allowing the Pocket ID group and the Cloudflare account (app access still requires Pocket ID); SSH and the coding VM accept only the Cloudflare account over the VPN, never Pocket ID.
- Monitoring has a network of its own, apart from app networks, and no app joins it; Prometheus and Alertmanager require credentials on their HTTP endpoints, exporters use read-only roles, and secret files are root-only. Grafana is an internal app on the monitoring network, with datasources and dashboards provisioned from this repo. The Pocket ID admin proxy runs on its own network with an internal key.
- Server-only services, such as Alerts, the deploy controller and the factory controller, have no pages; they expose metrics, logs and a status command, viewed through Prometheus and Grafana and alerted through Alerts.
- Forgetting something leaves it closed: an address or MCP tool is for the app's admins until the app's access list opens it to its users or to everyone. In an app without admins it is then open to nobody. The gateway applies that list, not the app. Whose data someone may see stays a rule in the app.
- That list also names the app's users group and, if it has one, its admins group; nothing else repeats their names.
- An app also lists there what it needs: Family, or a connection such as Steam. Whoever has the app can then open that part too, without a group or assignment of its own, and Connections shows only what the visitor's apps need. An app gets only what it lists. Taste reads and writes other apps with per-pair keys; using Taste is the permission for that read and write.
- Pocket ID's settings, groups and clients are applied from this repo on merge, with the groups taken from that same place, so they come back if it is ever set up again. The apply reaches Pocket ID internally rather than through its public address, every client's icon comes from the repo, and it never has to run to bring Pocket ID, the gateway or an app up. Who is in a group is managed in Pocket ID only. A group or client that already exists is adopted; removing one from the repo deletes it from Pocket ID on the next apply. Three privileged clients are made by a one-time bootstrap script instead: `opentofu`, `connections-api` and `gateway-api`, because the provider can't grant their built-in API access; their client IDs are fixed in code and config, and only their secrets live in Infisical.
- The gateway's settings are in this repo. Apps rely on nothing of it but who the visitor is and their groups, so another gateway can replace it. Its version is fixed, and an update first passes tests with a real Pocket ID.
- A session is Pocket ID's: signing out of Pocket ID signs out of every app. Only the gateway handles its cookie. Removing access also ends Open WebUI sessions (backchannel logout or short sessions), filters web push and Alerts recipients by current groups, and applies the same group rules to device and calendar keys.
- An agent that acts without a person signed in is a Pocket ID client of its own with a short-lived scoped job token; the platform records which person it acts for. Risky actions require fresh Pocket ID passkey confirmation.
- A token alone is not proof of access: the gateway asks Pocket ID who is behind it and which groups they have now, and remembers the answer for seconds. If Pocket ID is down, everything behind sign-in closes within seconds; what is public stays open. One exception: a right taken from a program itself, rather than from the person or their consent, counts once its token expires, within the hour.
- A device that can't sign in, such as a Kobo or a calendar, uses a key from Pocket ID that works for that one use only. Its owner makes it in the app, without an admin, and can withdraw it. Pocket ID checks it, asked by the gateway; the app keeps no key and never checks one.
- [Connections](../connections/engineering.md) keeps every connection to another service and sends the apps' mail. An app has no connect flow, no token table, and no key for mail or vendor accounts. Web push lives in the platform's shared push service, not in Connections; apps reach it through the same notification path. Learning paths writes reminders to Todos directly; there is no Todoist connection.
- Shared email secrets (`RESEND_API_KEY`, `EMAIL_FROM`, `EMAIL_INBOUND_*`) are unprefixed; app-specific secrets carry the app's prefix, such as `TASTE_OPENROUTER_API_KEY`. Every credential has an owner, expiry/rotation path and an offline copy when irreversible; R2 uses one shared account endpoint with per-bucket keys.
- Cost reporting stores a monthly figure per source and reads vendors with read-only credentials. Estimates are marked as estimates, and a missing or manual source is named rather than counted as zero.
- An app's background jobs run in its own program with River embedded in its own database; work tied to a business write enqueues in the same transaction. A shared central queue database is not used for app jobs.
- Alertmanager sends to Alerts with its own static ingest key (`ALERTS_INGEST_SECRET`), not a person's token; an independent Cloudflare Worker heartbeat emails the owner when Alertmanager or the alert path stops.
- Public apps answer `/healthz` through the gateway without a sign-in, so monitoring tests the whole way in; private apps keep their health check behind the VPN.
- Urgent alerts reach the owner through the Alerts app and web push to subscribed devices; everything else lands as a task on the Todos board.
- The factory board is a project in Todos, reached at `todos.xdoubleu.com` behind Pocket ID and limited to its admins; cards use Todos' own sections, comments and labels and have no legacy task numbers.
- Family is a convenience built on top of identity, not part of it: identity works without it.
- One app is one group, however many navigation entries it has.
- Every app has its own hostname and its own Pocket ID client, open only to its group. Open WebUI is a public PKCE client with no secret; apps behind the gateway are confidential because the gateway needs a secret. An existing app moves once, when it is reworked, because moving loses the installed icon and the session. Old addresses keep no permanent redirects; historic poll links may break.
- One MCP address serves everything on the server, at the root of a hostname of its own: the gateway sends each request to the right app's own MCP server and shows only the tools of the apps someone may use. A new service is added there, never to each client. What a client may reach there comes from Pocket ID, not from a list of tools per client.
- An MCP tool exposes every argument a user can give the app's HTTP API for the same action; it is never a narrower copy of the user-facing contract.
- MCP clients identify themselves with a metadata document, and only approved ones get in.
- Other repos of the owner join by registering with the board and monitoring, never by importing platform code. Each keeps its own sign-in.

## Not

- A gateway of our own: this is what open source gateways are for.
- A public hostname for Grafana or another internal app.
- A dashboard or pages per server-only service: metrics, logs and status commands with one Grafana.

## Direction

- Deploy splits into a fresh public repo for app/product code and public app images, and a private repo for infrastructure, deploy workflows and operational docs; production secrets move to Infisical and images to provider-native public/private registries before Kamal is replaced by the host controller described in [deploy](deploy.md).
- Agents authenticate with the Workload Authorization Grant once the draft settles and Pocket ID accepts it; until the controller returns, agents act on the board on behalf of the signed-in user.
- Backend latency regressions alert from Sentry; the removed Prometheus transaction p95 gauge does not return.

## Tried and rejected

So nothing here is tried again without a new reason.

**Architecture**

- Kubernetes: the cluster's own footprint eats the box, for one operator.
- Module federation or a package per app: runtime and versioning cost for one consumer.
- Traefik with oauth2-proxy as the gateway: used far more, but it takes a copy per app and still needs another gateway for MCP.
- Pomerium as the gateway: an MCP address per app instead of one for all.
- All apps in one server: a change to one app then ships and can break all of them.
- A shared central job queue database: adds a cross-app dependency and credential and loses transactional enqueue; River runs embedded per app.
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

- A hand-rolled time-series store: Prometheus and Grafana cover it.
- Prometheus or Alertmanager without credentials: one missed network attachment exposes query and silence control; both authenticate their HTTP endpoints too.
- Self-hosted analytics: another service at personal scale.
- New tools-apps wrappers for vendor data: each action needs our own tool and costs context.

**Offline**

- Background Sync: not in iOS Safari.
- Caching API responses in the worker: POST bodies can't be cache keys.
- An idempotency-key table: a cleanup job, and offline rows still couldn't reference each other.
- Conflict UI: more than one family's data needs.

**Web UI**

- Documented but unchecked rules: the code drifted from them.
