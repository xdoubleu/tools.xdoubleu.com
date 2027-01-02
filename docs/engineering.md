# tools.xdoubleu.com: engineering

How the platform is built, and the technical decisions behind it.

## Intent

- Reuse open source before rebuilding, and help those projects add what is missing.
- Prefer what is widely used and well maintained; something younger only for what that lacks, and only where it can be replaced.
- Every new feature or component starts with researching the internet for what already exists.
- An app built because the alternatives carry too much is weighed against them again when it gains a feature, and moves to one once they converge.

## Constraints

- A component is useful without this platform, has one small contract (a CLI, a Go API, a protocol or a file format), holds no app domain and never imports the monorepo. The monorepo consumes it as an outsider would.
- Each extracted component gets its own repo under `xdoubleu`, Apache-2.0; the platform stays GPL-3.0.
- Extract a large component once its contract is stable; a small helper only once it has a second consumer.
- Skills are generic: none is specific to this repo. They read repo specifics from config and live in the owner's marketplace.
- Mac-native tools are written in Swift; Go never wraps Mac-native APIs.
- Every app is its own service in its own container, so a change to one app builds, deploys and breaks only that app. An app owns its data and the rules about it; sign-in is Pocket ID's, and access and routing are agentgateway's, in front of it. agentgateway is the only public entry point for apps: it terminates TLS, signs people in and applies rights; the deploy controller's internal proxy sits behind it and only picks the healthy container per app.
- Every service runs on its own Docker network and joins only the pair networks it needs to reach another; no app can reach monitoring or SSH, and Prometheus and Alertmanager require credentials on their HTTP endpoints.
- Server-only services have no pages: they expose metrics, logs and a status command, with one internal Grafana as the shared view and Prometheus as the metrics store.
- Everything server-side runs on one shared VPS. Memory is the limit, so every container has a cap.
- Something becomes an app once it needs several people, background jobs or an outside system; otherwise it is a small tool in Open WebUI.
- Coding sessions run on another machine than production and never hold production credentials. They run in a NixOS Linux VM on the owner's Mac, provisioned by `nix-config` (host setup deploys the VM; a VM-specific Nix config sets up its services), with Claude Code, OpenCode, Open Terminal, Tether and per-session containers inside the VM. Open WebUI stays on the server; VS Code runs on the Mac and attaches over SSH. Each project keeps its own `flake.nix` as its toolchain source. Each session has its own git worktree, ports and test database, and coding agents use a scoped GitHub App limited to one repo and a coding branch prefix; main stays protected. Wardcase is retired once the VM replaces its remaining job sandbox role.
- Private access goes over Cloudflare's VPN in one Zero Trust team with two identities: the Cloudflare account and Pocket ID. The Cloudflare account can reach internal-app hostnames, SSH, and the coding VM over WARP; internal apps and admin tools still accept only Pocket ID sign-in at the gateway, and SSH accepts only the owner's Cloudflare account (never Pocket ID: that runs on the same server, so whoever takes it over must not get to the shell with it). Pocket ID group `cloudflare_one` reaches internal apps only, so the partner never gets SSH or the coding VM. Pocket ID/VPS downtime does not lock out SSH or the coding VM. What is behind the VPN has no public address: internal app/SSH private hostnames route through tunnel `server`, and the coding VM's `opencode.xdoubleu.internal` routes through tunnel `coding-vm`; connector hosts must resolve private hostnames to non-loopback private IPs (the VM uses `10.88.0.1` via dnsmasq) because loopback answers return NXDOMAIN. Being on the VPN opens nothing by itself: each thing behind it has a rule for who reaches it. A deploy has a key of its own that reaches only that shell. The hosting provider's console is the way back in when the server is broken.
- Everyday apps are public, behind the sign-in: Pocket ID, links for people without an account, devices and other services need a public address anyway, and a VPN on every device would be one more thing that locks everyone out.
- Cloudflare's settings are set once, by hand, and written down in `infra/cloudflare/README.md`. They hardly ever change, and a key that could change them from GitHub could also let anyone onto the VPN.
- Public app/product code lives in a fresh public repo (`xdoubleu/platform`) with clean history; infrastructure, deploy workflows and operational docs live in a private repo, and production secrets live in Infisical, not in the public repo. Public app images are in the provider's public registry and private service images in its private registry, deployed by digest; no registry runs on the host.
- Every app, own or off the shelf, is deployed the same way, by the host deploy controller. Files an app keeps go to private object storage, never to the server's disk. Each R2 bucket has a fixed name in its deploy config, the shared account endpoint and its own key; private files are never served through the CDN.
- Each CI check is defined once: one script lists the checks and when they apply, and it runs the same way locally and on CI runners. Workflows and agent configuration call it rather than repeat it. A pre-commit hook runs the changed-area lint before commit; hosted CI runs the full checks with shared setup, caches and bounded timeouts.
- Logic is tested in unit tests; integration tests cover only end-to-end flows, keeping paths that can only be tested end to end. Deterministic scripts report the test pyramid and duplicate unit/integration coverage so cleanup is measurable.
- Every credential has an owner, expiry/rotation path and, when irreversible, an offline copy. Alertmanager sends to Alerts with its own static ingest key, and an independent dead-man heartbeat outside the server and Pocket ID emails the owner when alerts stop.
- Code rules live in existing tools (linters, with custom rules where needed), not in scripts of our own.
- Tooling and skills fetched by CI are pinned or vendored in the repo, never cloned from GitHub at run time.
- Local static analysis covers the security classes CodeQL finds before GitHub: Semgrep `p/golang` and `p/security-audit`, plus the selected ESLint security and unsanitized-sink rules on app code. CodeQL stays in CI as the deeper backstop until GitHub is left.
- Renovate opens dependency updates across every ecosystem in the repo; `govulncheck` and `osv-scanner` report vulnerabilities. Renovate stays self-hostable if GitHub is left.
- No backwards compatibility between this repo's own parts: change both sides at once and delete the old field or path.
- An app's pages talk only to that app's API, and know nothing of what is behind it. The exceptions are file uploads to the URL the API hands out and the Kobo helper on the user's machine.

## Code layout

Each app is one folder holding its backend and frontend, and builds into its own container. The apps share one Go module and the boilerplate for those containers.

```
apps/<app>/{api,web}
common/api/{kit,clients,...}        shared Go: helpers plus platform and API clients
common/web/{ui,server}              shared React UI and React Router page server
common/mk/app.mk                    shared app Make targets
services/<service>                  standalone custom services
```

- Every app follows this layout, however small; an app with one subject only leaves out the subject folder. Reading one teaches reading all of them.
- An app never imports another app, on either side. An app may use `common/api` and `common/web`; `common/api` platform code may use `common/api/kit`.

Within `api/`, code is grouped by subject first, layer second. The layout shows which way each adapter faces (ports and adapters).

```
apps/<app>/api/
  inbound/{http,mcp,jobs,...}       what drives the app
  outbound/<system>/                clients several subjects share
  internal/<subject>/
    domain/
    services/                       declares the ports it needs
    outbound/<system>/              what only this subject drives, such as postgres
```

- A subject is one thing its users would name, such as a book series or Kobo sync. An app with one subject keeps `domain`, `services` and `outbound` directly under `internal/`.
- `domain` and `services` never import `inbound` or `outbound`.
- Each inbound adapter owns its input and output types and maps them to the domain.
- An inbound folder is named for who drives it or why, not for the protocol: `kobo` for the e-reader, `files` for what the browser loads by URL. `http` is the app's general API.
- Only wiring, migrations and tests spanning subjects sit at the app level.
- A fake of an outbound adapter sits beside it, as `<system>test`.
- A subject's domain never imports another subject's domain: domain logic that depends on each other is one subject. Services may use other subjects, never in a circle.
- Tests sit beside the code they test. Only tests spanning subjects stay at the app level.
- One struct (with its methods) per Go file; interfaces may sit beside the code that uses them.

## Domain

- `domain` holds a subject's objects and the rules about them. A domain object is declared there, not beside the service or repository that first needed it.
- The domain imports no other layer; the other layers map to and from it.
- Something is domain if the app would still need it with its data coming from somewhere else. Settings for reaching an outside system are not.
- The web keeps no second copy: data from the API keeps its generated type, narrowed with `Pick` where less is needed. Business rules stay in Go.
- Types for what the server never sees (form drafts, UI state) live in `lib/<subject>/types.ts` in the app's `web/`, and component props beside their component. Tests take types from the code they test.

## Design

- A type, interface or file has one job. Size limits, checked by lint, keep it that way.
- Something over a limit is cut along the domain: by subject, and by who uses it, so that each consumer depends only on what it calls. Splitting it into parts and putting them back together does not count.

## API

- The API is plain HTTP: an address per thing, GET to read, POST, PUT and DELETE to change, and the matching status codes. The frontend can then rely on what browsers do by default.
- The Go routes are the contract. An OpenAPI description is generated from them, and the web's types from that; neither is written by hand.
- An address is for its app's admins until the app's access list opens it ([access](platform/engineering.md#constraints)).

## Data

- One Postgres serves everything. Each app has its own database in it, and its own user that can't connect to another one.
- An app reads and writes only its own data. What it needs from another app it declares as a port, and gets through that app's API. If the other app is down, the rest keeps working.
- Apps that need each other's tables are one app.
- SQL lives in `.sql` query files and generated sqlc code; there is no SQL in Go outside generated sqlc.
- The VPS provider's daily backups cover whole-host loss; a small R2 backup bucket keeps weekly compressed logical Postgres dumps with short retention. Irreversible keys have offline copies and restores are tested.

## Web

- Everything works without JavaScript; JavaScript only adds to it. What cannot, such as the book reader, is the exception. A service worker caches visited pages and assets; Books keeps opened EPUB and PDF books and Feeds pre-caches stream articles for offline reading. The offline shell supports offline writes, queued on the device and synced when back online.
- React Router in framework mode renders pages on the server: reads in loaders, writes as form posts to actions, state in the URL, native elements first.
- Pages hydrate React in the browser and enhance interactions with it; reads and native form posts still work when the script does not load.
- Each app serves its own pages; no page server is shared between apps. The pages hold no business rules and no data, and reach the app only through its API.
- An app's home page is at the root of its own address. Historic poll links may break; old addresses keep no permanent redirects.
- Every app has the same frame and works the same way. Its colour, icon, name, pages and main button are its own, and the main button stays visible on a phone.
- Times are saved in UTC and shown in the visitor's own zone, and the page says which zone that is. Without JavaScript they are shown in UTC. Display dates use dd/MM/YYYY.
- A service worker delivers web push notifications and the shared offline shell.

## Not

- RPC between the web and the API: every call is a POST, so links, forms, caching and access rules can't use the method.
- Contracts in proto files with HTTP addresses added to them: a second language and its generators, for a web of our own.
- A repo or module per app: release overhead with one consumer.
- A public hostname with a sign-in page in front for something private: one wrong rule away from exposed.

## Direction

- The public repo moves to a fresh `xdoubleu/platform` with clean history; infrastructure, deploy workflows and operational docs live in a private repo. The split is cut over before the deploy controller work.
- GitHub stays the source, CI and issue host, kept replaceable: a mirror is only set up when a move is planned, to a self-hosted Forgejo or GitLab, with the git host outside the host the controller deploys.
- CI may skip a check a local run already passed. How such a result is verified is open; until then CI reruns everything.
- Server push moves from WebSockets to server-sent events; clients only need the server-to-client half.
