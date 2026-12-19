# Factory core and runner

The board's core module, the Mac runner and its job sandbox.

## Wardkeep is the factory core, a module the api imports

**Why.** [engineering/architecture](architecture.md#reusable-components-not-a-self-hostable-platform) makes the factory a standalone local app, usable without tools.xdoubleu.com. Its board rules lived inside the api, tangled with Postgres, auth and transport.

- **One product, two layers.** Wardkeep is the product: a board, jobs and a runner. Its engine is the Go module `tools.xdoubleu.com/wardkeep` (models, columns, the Ready guard, task ids, jobs and chats), behind `Store` ports and an `Actor` (human browser, agent or job). The product imports the engine; the engine never imports the product. depguard `factory-core` enforces it: `wardkeep/` imports only itself and wardcase.
- **The api is one host.** `api/internal/platform/factory` keeps the Postgres store, auth, GitHub, Slack, transport and wiring, and imports `wardkeep` through `replace tools.xdoubleu.com/wardkeep => ../wardkeep`. One copy of the board rules, used by the api from the start.
- **Three setups** share that engine: the hosted api (tools.xdoubleu.com), a local app with its own store, and a local app synced to a server for remote control.
- **The runner hands work to wardcase.** The engine decides what runs and where; wardcase runs the harness in its VM. wardcase never imports Wardkeep.
- **Errors cross the port as `wardkeep/storage` sentinels**; the api's `kit/database` errors are those values.
- The module is Apache-2.0 per [engineering/architecture](architecture.md#reusable-components-not-a-self-hostable-platform) once it moves to its own repo.

**Rejected.**

- **Its own repo now** — a cross-repo version bump for every board change while only the api consumes it.
- **Leave it in the api's `internal/`** — nothing outside the api can import it, so a local app cannot reuse the rules.
- **A `wardroom/` module for the product** — the name is Wardkeep; the product and engine are layers, not modules, until a second host exists.

## One factory in the api, one wardcase; no local app, no ADE

*Proposed: it reverses the wardkeep split above once it lands.*

**Why.** Four pieces chase the same goal: `wardkeep/` (board rules split out for a local app), the api's factory (the hosted board), `factory-runner/` (pairs a Mac with the board and runs jobs) and `wardcase/` (runs a harness in a sandbox). The local app and its relay were removed, so `wardkeep/` has one consumer. Agent IDEs and ADEs are a saturated market; building another is not the goal.

- **The factory is the api's.** `wardkeep/` folds back into `api/internal/platform/factory`; the module, its `replace`, the `factory-core` depguard rule and its CI path go.
- **wardcase is a sandbox and harness runner**, the same for every tier: tier 1 and 2 (a person runs `wardcase <harness>` locally, interactive or headless) and tier 3 (factory jobs). It is not an IDE or ADE: the ADE-facing `wardcase acp` command goes; the factory chat keeps its session API.
- **factory-runner becomes part of wardcase** (`wardcase runner`): one binary and version for local use and factory jobs. The macOS menu bar stays as its packaging.
- **Agent tooling leaves this repo** once the three steps above land: wardcase moves to its own repo; this repo keeps the platform, its apps and the factory.

**Rejected.**

- **Keep wardkeep as an engine** for a future second host: the wardkeep split's trigger never came, and the boundary costs a module, CI wiring and cross-module go.mod drift (T-1339).
- **Keep factory-runner separate**: two binaries and versions around one VM, and wardcase shipped inside the runner (T-1320) only to keep them in step.
- **Split repos first**: wardkeep would cross the boundary and need a release for every board change.

## A runner pairs with a single-use code and proves itself with a device token

**Why.** The runner is a daemon on the owner's Mac that will run agent jobs. It talks to
the factory over an outbound connection, so the server must be able to tell it
from anyone else, and the runner must not trust what the server sends
([#2701](https://github.com/xdoubleu/tools.xdoubleu.com/issues/2701) decision
16). It is not a user: no cookie, no OAuth token, no MCP session.

- **Two services.** `RunnerAdminService` (list, create, revoke) is for an admin in
  a browser session. `RunnerService` (`Pair`, `Heartbeat`) is the runner's own and
  is mounted with no cookie gate; each call authenticates itself. The runner can't
  reach `TaskService`: a device token is no session, so the task API sees no admin.
- **Pairing code.** Creating a runner needs a TOTP or recovery code
  (`VerifyCurrentFactor`) and returns a single-use code: ten characters of
  Crockford base32 (50 bits), valid ten minutes, shown once. Only its SHA-256 is
  stored. `Pair` trades it for a device token in one UPDATE, so a code works once.
- **Device token.** 32 random bytes with a `frt_` prefix, returned once, stored as
  a SHA-256 hash (the token is random, so no slow hash is needed). The runner sends
  it as a bearer token. Revoking sets `revoked_at`, and a revoked token stops
  authenticating on the next call.
- **One runner at a time.** A partial unique index allows one row with no
  `revoked_at`. A second create is a conflict until the first is revoked; a runner
  that never paired and whose code ran out is revoked automatically.
- **Heartbeat.** An outbound long-poll: the server records `last_seen`, holds the
  request for 20 seconds, records again and answers, and the runner calls again.
  The route is a long route (25-second budget, [engineering/architecture](architecture.md#one-request-budget-under-the-servers-writetimeout)). A runner is online if
  heard from in the last 45 seconds; the board polls every 15.

**Rejected.**

- A long-lived shared secret in the environment: no way to revoke or rotate it
  from the phone, and nothing ties it to a person's step-up.
- The runner as an OAuth client like an agent: it would carry a user identity and
  tools it must not have.
- A WebSocket: an inbound upgrade through the proxy for no gain over a poll.

## The runner ships as a signed download and updates itself when idle

**Why.** The runner is a macOS daemon that runs agent jobs, so a bad binary is code
execution on the owner's Mac. It needs an install path and a way to stay current,
the way `kobo-gateway` has ([engineering/kobo-gateway](kobo-gateway.md#kobo-gateway-is-its-own-go-module)),
without the server being able to push arbitrary code.

- **One signed binary, served by the api.** CI builds `factory-runner-darwin-arm64`
  on macOS, signs it on `main` with ed25519 (`kobo-sign`, pointed at the runner's
  own key: secret `FACTORY_RUNNER_SIGNING_KEY`), and stages it into the web build's `downloads/`.
  The public key is compiled in (`FACTORY_RUNNER_UPDATE_PUBKEY`); with none, the
  runner never self-updates.
- **A drag-to-Applications dmg for first install.** `make dist` also packages
  `FactoryRunner.app` into `factory-runner.dmg`; opening the app runs `install`
  (copy the binary, write and load the LaunchAgent) and opens the board's Runner
  page to pair. The app bundle is ad-hoc signed for Gatekeeper; the ed25519
  signature above guards the self-update binary, not the dmg.
- **A release file, not an api setting.** `factory-runner-release.txt` holds the
  commit the served binary was built from. The runner and the board both read it,
  so no proto, config or image variable carries the version. It is always this
  commit: no build cache, because a pure-Go build takes seconds.
- **Jobs run in wardcase's base image.** The runner is built with the newest
  `wardcase-v*` version (`-X main.WardcaseVersion`) and, at start and after each
  self-update, `container image pull`s `ghcr.io/xdoubleu/wardcase:<version>`
  ([engineering/wardcase](wardcase.md#wardcase-the-job-vm-as-a-front-door-for-any-agent-harness)) when it is absent. No job
  image is built from this repo and no manifest is staged into `downloads/`; the
  toolchain comes from the checkout's flake.
- **The wardcase CLI ships inside the runner.** It is built at the same `WardcaseVersion` and embedded in the runner binary, so the signed self-update replaces both; each start installs it and links `wardcase` onto PATH. A `dev` wardcase fails before pulling, naming the shipped CLI, rather than resolving to the latest tag: that needs a registry lookup and could run a CLI against a different image than it was built for.
- **Release order: wardcase image, then the runner.** Push a `wardcase-v*` tag
  (`build-wardcase-image.yml` publishes the image) and make the ghcr package public,
  then build the runner. The runner build on `main` fails when no tag exists or the
  image can't be pulled anonymously, so a release never ships `dev`.
- **A VM that won't start pauses the runner.** A missing image or failed VM start is
  the runner's fault, not the job's: the job is handed back like a usage limit (task
  requeued, no Needs you, no "Sandbox:" task), claims pause for ten minutes and the
  status shows "runner fault".
- **Update only when idle.** Hourly, if no job runs, the runner reads the release
  file; if it differs it downloads the binary and signature beside the heartbeat
  loop (so a slow download never makes it look offline), verifies, checks it is
  Mach-O, re-checks that it is still idle, atomically renames it over itself and
  exits so launchd restarts it. A failure leaves the old binary running. Every
  check logs its outcome (newer release installed, none, failed, or no key in
  the build) to the LaunchAgent log and the menu bar → [engineering/factory](factory.md#the-runner-has-a-menu-bar-icon-stop-is-a-persisted-pause-flag).
- **`install` copies the app** (a bare binary gets a minimal bundle) to
  `/Applications/FactoryRunner.app`, the only install, and runs the LaunchAgent from
  the binary inside, so a download can be deleted and the update has one file to
  replace. On start a copy under `~/Library/Application Support/factory-runner/`
  (config and data stay there) is moved to `/Applications`, the LaunchAgent
  repointed and reloaded, and the old copy removed once it runs from the new one.
  If `/Applications` isn't writable the runner warns and keeps the old path.
- **Old base images are pruned** at start (so after each self-update): every other
  `ghcr.io/xdoubleu/wardcase:*` tag goes, except the current one and any a container
  uses, since several jobs run at once. Failures are logged, never fatal. It has to be a bundle for macOS to show the runner's
  notifications, so install and self-update re-seal it with an ad-hoc signature.
- **Awake only while a job runs.** `Activity` holds `caffeinate -is -w <pid>` while
  any job runs. A closed lid stays awake only on AC power with an external display.

**Rejected.**

- **Server-pushed updates** — the server could install arbitrary code on the Mac; a signed self-update keeps the key with the owner.
- **A manual reinstall per release** — the runner would fall behind, and a bad binary would need a rollback path.

## The runner has a menu bar icon; Stop is a persisted pause flag

**Why.** The runner was a headless LaunchAgent: no way to see its state or stop it
without a terminal or the board. Self-update looked broken, but it worked: it
ran hourly and installed releases. It just logged nothing on success or "no
newer release", and the LaunchAgent had no log path, so stderr went nowhere.

- **Menu bar icon, as in kobo-gateway**: hand-written Objective-C behind cgo,
  main thread only, a stub for `!darwin || !cgo`; `make build` forces
  `CGO_ENABLED=1`. The status lines refresh whenever the menu opens.
- **Stop is a pause flag file** (`paused` in the install directory), not an
  unloaded LaunchAgent. The process keeps running, so the icon stays and Start
  needs no terminal; the flag survives launchd restarts and reboots. While
  paused the loop claims no jobs, the heartbeat goes silent (the board shows the
  runner offline after its usual timeout) and update checks are skipped.
- **A running job is never killed by Stop.** The heartbeat continues until the
  job ends; the menu reads "Stopping after the current job".
- **Quit unloads the LaunchAgent** (`launchctl bootout`), so launchd doesn't
  start the runner again until the next login.
- **Settings live in the menu**: Mode (Off/Claude), Repos (Add…, Remove per repo),
  Pair… (code and server, shown while unpaired) and jobs at once write the config
  that the loops read each pass, so no restart. An unpaired runner still shows the
  menu and waits for Pair…. The status line says why nothing is claimed: "Not
  paired", "Stopped" or "Not claiming: mode is off". The `config` CLI writes the same file
  (see the next point).
- **The CLI stays a first-class surface**: `install` and the app's first launch
  link `factory-runner` onto PATH (first writable of `/usr/local/bin`,
  `/opt/homebrew/bin`, `~/.local/bin`), pointing into the installed bundle; an
  existing regular file is never overwritten, and a failed link only warns. Menu
  and CLI share one binary and the config file, so `pair`, `config mode|repos|…` work
  with no menu or terminal UI, and each surface sees the other's edits.
- **Update checks are visible**: each logs its outcome and the menu shows the
  latest; "Check for updates" requests one now (still only when idle).
- **Notifications, shared with kobo-gateway** (`selfupdate/notification`): a manual
  update check toasts "Checking…" and its outcome, a refused or deferred check says
  why, and an installed update always toasts; the hourly check is silent. Both apps
  share `appbundle` and `notification` through `../selfupdate`; outside a bundle,
  posting is a no-op.
- **Both menu bars match**: status lines, then actions, "Start at Login" and Quit;
  neither opens a URL. kobo-gateway gained "Check for updates" (it compares the
  published `kobo-gateway-release.txt` with its own release before downloading).
- **Start at Login is the LaunchAgent plist**: on writes it, off removes it. The
  running process and loaded agent are untouched, so the runner keeps going
  until Quit or logout.
- **"Check for updates" acts at once**: it wakes the loop out of the held
  heartbeat, and the menu says when it was refused (stopped) or is waiting
  (a job is running).
- **A circle-and-play glyph**, distinct from kobo-gateway's e-reader.
- **The LaunchAgent logs** to `~/Library/Logs/factory-runner.log`. An already
  installed agent gets the path on the next `install`.

**Rejected.**

- **Stay headless** — no way to see the runner's state or stop it without a terminal.
- **Stop by unloading the LaunchAgent** — Start would then need a terminal; a pause flag keeps the process and the icon.

## Jobs queue on the server, the runner claims one at a time, silence means lost

**Why.** Pressing Run on a task has to reach the owner's Mac without the Mac accepting any
inbound connection, survive the Mac being offline, and never let an agent approve
its own work ([engineering/factory](factory.md#a-runner-pairs-with-a-single-use-code-and-proves-itself-with-a-device-token)).

- **A `jobs` table is the queue.** A human admin's Run adds a row and moves the task to In progress; unblock jobs (a conflict or red-PR fix, a usage-limit continuation) are claimed before task and routine jobs, then the oldest queued row first, one unfinished job per task, and a runner holds at most its `max_jobs`. Stop cancels a job; the runner learns it must stop from its next check-in.
- **The runner pulls.** A claim is a long-held request ([engineering/architecture](architecture.md#one-request-budget-under-the-servers-writetimeout)) and a periodic check-in keeps a job alive, so the Mac accepts no inbound connection.
- **The prompt is frozen at Run** from the task and the Run text (the repo's own AGENTS.md carries the rest); agent comments never enter it. A task whose title or body holds unrendered text (an HTML comment, an invisible character) can't be run or moved to Ready, since an agent could have written text the owner never saw.
- **Five minutes of silence is lost**, and the task moves to Needs you. No server timer runs: the sweep runs on a claim and when the board is read.
- **A job runs until its PR merges.** The runner keeps the VM and resumes the same agent session with what failed (a gate, a push or PR problem, a red `ci-pass`), so one running job blocks the queue meanwhile. A conflict only in the committed generated stubs it merges and regenerates itself and pushes, so a mechanical conflict does not cost a resumed job. It stops to Needs you with a reason on a `Blocked:` line, a repeated failure, a closed PR, a stop, shutdown, an attempt cap or a time cap.
- **A usage limit** ends the job as limited; the server queues a continuing job and holds claims for that harness until the reset.
- **Harness and model are the Mac's choice**, not the board's; the job records them.
- **Auto pickup** (per repo, off by default) lets a claiming runner take the oldest highest-priority Ready task. The job is built from the title and body snapshotted at the Ready move, never later edits; a board-wide pause overrides it.
- **Waiting-on and sandbox blocks** put a `tasks` wait on the task, in its column, on the named or sandbox task. A system wait resumes the job's session when the tasks merge; one on a sandbox task resumes on the next published job image instead.
- **Reply** queues a child job that resumes the parent's session.
- **Logs are polled, not pushed**, with secrets removed, capped per job and expiring.
- **Slack** notices go out in the background and never fail the work they report. They fire only when the owner must act or production is down: a job or routine that failed, a runner fault, a task left in Needs you, a lost job, no runner online or a stalled queue, an agent account created, and Grafana's outage-class alerts. A PR opened (it waits for review or auto-merges), a usage limit (it resumes itself), a routine run, save, run or stop, a runner pairing, and an already-fixed task stay on the board; everything else on /monitoring is muted in Grafana and read in the nightly sweep.

**Rejected.**

- **Push a job to the Mac** — the Mac accepts no inbound connection, so it must pull.
- **A server-side timer for lost jobs** — a read-time sweep needs no timer; a timer is a revisit.
- **Parallel jobs per runner** — one at a time keeps a task's branch and session single.

## A GitHub App mints each job's push token; the Mac holds no GitHub credential

**Why.** The agent in the sandbox is assumed hostile, so every GitHub write stays on the
host, after the host's own checks ([engineering/factory](factory.md#each-job-runs-in-its-own-sandbox-and-the-agent-is-assumed-hostile)).
A personal access token would be long-lived, broad and kept on the Mac, and a
deploy key can push but can't open a pull request.

- **A dedicated "factory" GitHub App**, installed on the repos the factory works
  on. Its id and PEM key are deploy secrets (`FACTORY_GITHUB_APP_ID`,
  `FACTORY_GITHUB_APP_PRIVATE_KEY`, in the three places
  [engineering/ci-and-deploy](ci-and-deploy.md#a-deploy-secret-is-declared-in-three-places-that-must-agree) asks for). Unset or
  unparsable, nothing can push and a job ends in Needs you with its work on the
  Mac, as before.
- **A token per job, narrowed.** The server signs a short App JWT, finds the
  installation of the job's repo and asks for an installation token limited to
  that repo, with `contents`, `pull_requests` and `workflows` write, `checks` and `actions` read
  and nothing else: no issues or administration. Workflow changes need no human. `actions` read
  lets the runner hand a failed job's log tail to the agent; until the App has it, the token is
  minted without it. It lives under an hour.
- **The runner asks for it, only for its own running job.** `GetPushToken` needs
  the device token, a job in `running` and that the runner claimed it (a job
  records its runner; so does `CompleteJob`). The runner calls it after its own
  checks pass, and the sandbox never sees it. GitHub's own error text never
  reaches the runner; a failure there is `Unavailable`, to retry.
- **The server checks what the runner reports.** A pull request link is kept only
  if it is `https://github.com/<owner>/<repo>/pull/<n>` of the job's own repo, for
  a failed job too so no open PR is orphaned. A succeeded job with one moves its
  task to In review; every other job goes to Needs you.
- **Status is polled, with a read-only token.** Every five minutes a job reads
  each open pull request of a job (`pull_requests`, `checks` and `contents` read, minted per
  repo and reused until shortly before it expires) and keeps its state, a CI
  rollup and the standing review on the job. No public webhook endpoint is needed.
  A merge moves a task that is still In review to Testing and a close without a merge
  to Needs you; a task a person has moved on, or one a newer job is on, is left.
  The same poll also reads each repo's recently merged PRs and moves the In-review
  task named by a `Task: <title> (<id>)` body line, or by `T-<number>` in the PR's
  title, branch or body, to Testing, whoever opened the PR, unless the task has
  jobs of its own. An open PR moves such a Ready, In progress or Needs you task to
  In review; a close without merging only comments.
- **Webhook:** the App also delivers `pull_request` events to
  `POST /factory/github-webhook`, so a merge moves its task at once; the poll is
  the backstop for a missed delivery. It needs the App subscribed to the
  `Pull request` event, its webhook URL set to `https://tools.xdoubleu.com/api/factory/github-webhook`,
  and the same secret in `FACTORY_GITHUB_WEBHOOK_SECRET`. The `X-Hub-Signature-256`
  HMAC is the only authentication; unset, the endpoint answers 503.
- **Deploy state:** a task moved to Testing keeps its PR's merge commit. The board
  shows "Deployed" once GitHub's compare API says the running `RELEASE` is that
  commit or a descendant, "Deploying…" before, and nothing on a dev build, an
  error, or a task untouched for a week. Answers are cached 30 s; a live one stays.
- **The App arms auto-merge, never merges directly.** The runner arms squash
  auto-merge on each PR it opens unless the repo requires review. `main`'s ruleset must not
  list the App as a bypass actor, so `ci-pass` still gates the merge.

**Rejected.**

- **A personal access token on the Mac** — long-lived, broad, and readable by a hostile agent.
- **A deploy key** — can push but can't open a pull request.
- **The agent holding a GitHub credential** — the sandbox is assumed hostile, so writes stay on the host.

## Each job runs in its own sandbox and the agent is assumed hostile

**Why.** The runner executes an agent that must be assumed hostile. Each job needs a fresh Linux sandbox that holds only the job's clone and session directory, reaches nothing but the model provider, the job's MCP path and fixed dependency routes, and keeps credentials out of reach.

- **The host clones and pushes.** The sandbox gets no route to `github.com`. A GitHub App mints the push token on the host.
- **Egress goes only through fixed routes.** Model providers sit at `/provider-<name>/`, the board at `/mcp` with a job-scoped token, and dependencies at `/goproxy/`, `/npm/` and `/rubygems/` (GET/HEAD, no credentials; lockfiles and `GOSUMDB` still verify). Any other path or non-canonical encoding is refused, and the request's host never picks the destination.
- **Toolchain from the checkout's `flake.nix`** dev shell, on wardcase's base image. No image is built from this repo, so a sandbox fix changes only `flake.nix`/`flake.lock`.
- **No Docker daemon inside.** `make lint/infra` needs Docker, so CI runs it, not the job.
- **CI tests a fake `Sandbox`.** GitHub's macOS runners can't run VMs. `scripts/factory_sandbox_probe.sh` stays manual.

### Accepted limits

- The agent can override commit authors through environment variables, so an author is only a label, not proof. The App opens the pull request.
- An agent that can read a credential can send it to that credential's own provider. Placeholders swapped at the gateway narrow this where the provider supports it.

**Rejected.**

- **Docker Desktop**: a shared VM, and not free for commercial use.
- **Claude Code's `/sandbox` or `srt`**: process-level, covers only the Bash tool, and still in beta.
- **An in-VM firewall alone**: the agent inside could reconfigure it.

## Job sandboxes run on OpenShell over a free Docker engine

**Why.** About a fifth of commits in the last two months went to wardcase or factory-runner, mostly to the VM, proxy and credential routes. Maintained sandboxes now do the same job. Constraints set by the owner are:
- no Docker Desktop;
- only software that is free for commercial use.

- **OpenShell (NVIDIA, Apache-2.0, in the CNCF Sandbox tier) replaces wardcase's VM, egress proxy and credential routes.**
  - It uses the `docker` compute driver.
  - The engine is **Colima** (MIT) plus the Homebrew `docker` CLI (Apache-2.0).
- **OpenShell takes over what wardcase does today:**
  - network policy, per host and per binary, with read-only REST enforcement;
  - Landlock filesystem rules;
  - placeholder credentials, which only the gateway swaps for the real secret.
- **wardcase keeps the harness layer:**
  - adapters, overflow, worktrees, config, MCP on the host;
  - it drives OpenShell through its Go SDK behind `vm.SessionSandbox`.
- **Colima setup:** the gateway's docker driver defaults to host networking on 127.0.0.1, which on Colima is the VM, not the Mac. The gateway therefore needs this config:
  - `OPENSHELL_COMPUTE_DRIVER=docker`;
  - `DOCKER_HOST` set to Colima's socket;
  - `supervisor_network_mode = "bridge"`;
  - `grpc_endpoint = "https://host.docker.internal:17670"`.
- `vm.OpenShellSandbox` is the runner default. Sandboxes use their own disk with no host mounts, since each virtiofs path costs a host descriptor.

### Job credentials through providers

The sandbox holds a placeholder for each secret; the gateway swaps in the real one on the wire.

- **Anthropic:** `Open` moves `CLAUDE_CODE_OAUTH_TOKEN` out of the job's environment into a per-job provider of the built-in `claude-code` profile, whose endpoint the gateway inspects. The prelude then calls `api.anthropic.com` itself (`WARDCASE_API_DIRECT`), not the proxy's `/provider-anthropic`.
- **Board MCP:** when the job's proxy has a board (`EgressProxy.Board`), `Open` imports a custom profile per board host (`wardcase-board-<host>`, an `mcp` endpoint with `allow_all_known_mcp_methods`, narrowed to `OpenShellSandbox.BoardTools` when set) and creates a provider holding the job's access token. Claude Code's MCP config points at the board's own URL with `Authorization: Bearer ${WARDCASE_BOARD_TOKEN}`; the variable holds the placeholder. A board that will not mint a token leaves the job on the proxy's `/mcp` route.
- **Per-job tokens: the runner creates the provider, not the gateway's token grant.** A grant (OAuth client credentials with refresh) would put each agent account's client secret in the gateway and bind our first-party OAuth server to its profile format, while the runner already holds the secret and mints tokens with `MCPTokenSource`. So a provider is created per sandbox and deleted at `Close`, and a goroutine updates its credential (`UpdateProvider`) when the source returns a new token. `RotateProviderCredential` only runs a refresh strategy configured on the gateway, so it does not apply.
- **Stays on the proxy:** the git route, the Go/npm/Nix caches and the device's MCP servers (OAuth tokens from the Mac's keychain, e.g. Sentry's host sign-in). They hold no secret in the sandbox, and the one loopback rule to `host.docker.internal` already reaches them.
- **Not done:** public MCP servers through providers, and `allowed_ips` to `host.docker.internal` as a replacement for the proxy's device-MCP route; the proxy route works, so neither is needed yet.
- **Unverified against a live gateway:** the `claude-code` profile name and its `CLAUDE_CODE_OAUTH_TOKEN` variable, and the `bearer` auth style of the board profile. Tests run against the fake gateway; gate 3 and 4 stand until `go test -tags openshell ./vm` runs them for real.

**Rejected.**

- **Keep wardcase's own VM and proxy:** this is the maintenance load the decision removes.
- **microsandbox** (Apache-2.0, one libkrun microVM per sandbox):
  - Strengths: it is the fallback if gate 1 can't pass. It passed every spike check, including the WASM test, and it needs only one `brew install`.
  - Why it lost:
    - it filters by host only, with no per-method or per-binary rules;
    - HTTPS needs `--tls-intercept`;
    - it is pre-1.0 and maintained by a two-person startup.
- **Docker Sandboxes (`sbx`):** proprietary and needs Docker Desktop.
- **Rancher Desktop as the engine:**
  - It would work: it is Apache-2.0, also built on Lima, and needs the same gateway config.
  - It lost because it is a GUI app that bundles Kubernetes, while the runner needs a headless engine that a launchd job can start.
- **OpenShell's `vm` driver:** a cold start took 15 s in the spike, against about 2 s with the docker driver.

## A chat is a claimed job the runner bridges to a wardcase session

**Why.** A chat session is pinned to one runner and its chat job is created running, so it holds a slot ([engineering/wardcase](wardcase.md#wardcase-serves-interactive-sessions-over-acp-and-allows-every-permission) gives the session itself). The runner needed to learn of it, run it, and report what the VM left.

- **Claim:** `ClaimJob` first hands the runner an unclaimed chat pinned to it (`chat_sessions.claimed_at`), before the job cap applies, since its job already counts. The `ClaimedJob` carries `chat_id`, the repo, the branch and the job's own board account, and no prompt. A chat is claimed once; a restarted runner does not resume it, and the server ends it on missed check-ins.
- **Run:** the runner validates the chat like a job and needs an OpenCode Mac (Claude Code has no ACP). It opens a wardcase session whose chat request carries the board account and the device's `jobs = true` MCP servers; they are routes of the egress proxy, so the VM holds no token.
- **Bridge:** it dials `/factory/chats/{id}/runner` with the device token and `?after=<last seq>`, runs each message as a turn, and sends harness events then `idle`. It redials on failure from the last seq and drops repeated ones.
- **End:** a `stopped` frame, a stop from `CheckIn`, a refused dial or ten minutes without a socket ends it: cancel the turn, close the session, then `EndChat` with the leftover report. The server stops a chat still running and appends the report to the person's; the job is finished by the stop, so there is no `CompleteJob`.

**Rejected.**

- A separate claim RPC for chats: a second long poll beside `ClaimJob` for no gain, since the runner already waits there.
- Resuming a chat after a restart: the VM and its turn are gone, and the transcript could not be replayed into the harness.
