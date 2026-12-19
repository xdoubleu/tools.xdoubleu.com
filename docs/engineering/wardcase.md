# wardcase

The job VM and harness front door.

## Wardcase, the job VM as a front door for any agent harness

**Why.** ADEs (Orca, Conductor) now drive Claude Code, OpenCode and others in parallel, and Orca's Bots run them unattended. None isolates the harness: Orca's bots run as the user with full access by default. A market check (2026-11-21) found sandboxes, config sync and cross-harness evals each exist separately (Docker Sandboxes, brood-box, agent-vm, rulesync, Harbor); credentials tied to an approval and evals from one's own merged work do not.

The factory already has the parts: the Apple `container` VM, the egress proxy and the harness adapters, inside `factory-runner`. The owner tried Orca and prefers the board's simpler UI for following agent work, so the board stays; the open question is whether an ADE later takes over that UI.

- **A new module, `wardcase/`** (name checked free on npm, Homebrew, PyPI, crates.io, Docker Hub and GitHub). Package `vm` holds the VM, proxy and adapters, moved out of `factory-runner`, which keeps its names through aliases: one copy. CI builds and lints it with factory-runner's jobs.
- **`wardcase [claude|opencode] [args…]`** runs the harness on the user's terminal (`container exec --tty`) in a fresh VM; `--print` runs it headless on a prompt, the base for later evals. Any ADE uses it by pointing its agent command at it.
- **Workspace:** each run gets its own `git worktree` under ~/.local/state/wardcase on a new `wardcase/<id>` branch cut from the caller's HEAD, so concurrent sessions never share files (`--in-place` runs in the start directory for ADEs that already make a worktree per agent; outside a repository the directory is mounted as is). The worktree is mounted at `/work`, plus the shared git directory at its own path. `npm ci` is skipped, as Linux builds would land in the user's checkout. Sessions persist per worktree, and `--resume` (or starting inside a worktree) reuses it; overflow continues in the same one. On exit wardcase prints what is left (uncommitted changes, commits on no remote, the branch's pull request via `gh` if present) and removes the worktree only when nothing is left and any pull request merged.
- **Reach:** the proxy carries the model APIs and the read-only registries, nothing else: no board, PostHog or push route, and the harnesses' MCP config is off (`WARDCASE_MCP=off`); MCP servers are added by [engineering/wardcase](wardcase.md#wardcase-mcp-servers-are-device-config-signed-in-on-the-host). Claude Code's `setup-token` sits in the VM and can reach only Anthropic through the proxy, [engineering/factory](factory.md#each-job-runs-in-its-own-sandbox-and-the-agent-is-assumed-hostile)'s conservative route; OpenRouter's key stays on the host. Secrets are wardcase's own keychain items.
- **Device config** in ~/.config/wardcase/config.toml: `order`, `overflow`, `opencode.model`. Harness versions are the image's.
- **Overflow:** a usage limit is the only trigger. `ask` prompts on a terminal, `auto` goes on, `off` stops; headless runs treat `ask` as `off`. The next harness gets a handoff file in its session directory: the git state and Claude's conversation (the user's messages and its replies, no tool output, from its last compact summary on). Interactive Claude's limit is read from its transcript after it exits.

### Update (T-738): one base image per release, tools from the flake

- **Generic tool.** A repo cannot bring a Containerfile or name an image, and the device config has no `image` setting. wardcase runs `ghcr.io/xdoubleu/wardcase:<its own version>` (`wardcase/Containerfile`: harnesses, git, jq, Nix; published by pushing a `wardcase-v<version>` tag) and pulls it when the container CLI lacks it. Factory jobs run in the same image, with the repo's flake for tools.
- **No skills in the image.** Skills come from a host cache mounted read-only, configured per device (T-773).
- **A repo's tools come from its `flake.nix`.** With one in the checkout, the session runs inside `nix develop`; without, the base tools only. Sessions run the release's `-tools` image, whose own `/nix` has the repo's dev shell prebuilt; a host-mounted shared store was dropped because macOS's case-insensitive filesystem cannot hold some store paths (`linux-headers`).
- **Egress for Nix** is two more fixed, read-only (GET/HEAD) routes, like the registries: `/nixcache/` to `cache.nixos.org` (binaries, verified by Nix against the cache's signing key) and `/nixsrc/` to `codeload.github.com`. Flake inputs: rather than a host-side prefetch (which needs Nix on the Mac), the session passes `--override-input` for each direct GitHub input of `flake.lock`, naming the tarball of its locked revision on `/nixsrc/`. Safe because the route is public, read-only, and fixed to one host; the revision comes from the lock, and a tarball is source that Nix builds in the VM, which has no capabilities and no other reach. Overriding drops the lock's `narHash` check, so integrity rests on TLS to GitHub and the pinned revision. Inputs that are not direct GitHub inputs (nested, `follows`, other hosts) are not fetched.

### Update (T-1298): `wardcase exec` runs the host harness behind the loopback proxy

- **Trade-off, accepted by the owner:** no sandbox. `wardcase exec claude|opencode` starts the host's own CLI in the current directory (no VM, no worktree), for the owner's interactive sessions only; unattended work stays in the VM. Claude Code stays on personal use ([engineering/wardcase](wardcase.md#wardcase-serves-interactive-sessions-over-acp-and-allows-every-permission)).
- **Same device setup, same proxy.** The egress proxy listens on `127.0.0.1` (`ListenLoopback`; `Listen` still refuses loopback for a VM's gateway). MCP sign-ins, `[[credential]]` routes and OpenCode's provider key are added there from the Keychain, so none reaches disk or the harness's environment. Host `gh` keeps its own login; its route serves tools pointed at `$WARDCASE_PROXY/cred-gh/`.
- **Native config, rendered per launch** into a temp directory removed on exit: Claude Code gets `--mcp-config` and `--settings` (marketplaces as `directory` sources on the host cache, `enabledPlugins`); OpenCode gets `OPENCODE_CONFIG` (provider, MCP, `skills.paths`). Both merge over the user's own config.
- **Weaker than the VM:** any local user can reach the loopback proxy while the session runs, and the harness has the user's full filesystem and network.

**Rejected.**

- **Extend factory-runner** — the factory would keep owning isolation that an ADE also needs.
- **An existing ADE (Orca)** — its bots run harnesses with full access by default, and the owner prefers the board's UI.

## Wardcase configures model providers and per-harness settings, each provider served at `/provider-<name>/`

**Why.** Each harness was wired to one fixed provider (a per-harness switch in `run.go`, a fixed proxy route each), and only OpenCode had a setting, `opencode.model`. A new provider or a harness on another one meant code.

- `[[provider]]` (`name`, `kind` = `openai-compatible` | `anthropic`, `url`, optional `key_header`) and `[harness.<name>]` (`provider`, `model`). A provider's keychain secret has its name.
- Built-in providers `anthropic`, `openrouter`, `openai`, `gemini` and the default harness wiring (claude→anthropic, opencode→openrouter, codex→openai, gemini→gemini) reproduce the old behavior; a configured provider of the same name replaces a built-in. `opencode.model` stands for `harness.opencode.model`.
- Load validates: unknown provider, a kind the harness can't use (claude: anthropic; the others: openai-compatible), a malformed OpenCode model, an empty one is not a load error: `HarnessProblems` lists it and only a job on that harness fails, so the MCP servers and marketplaces still load for the others.
- The proxy serves each provider the run uses at `/provider-<name>/`, adding the key as a bearer or in `key_header`; an anthropic-kind route passes the VM's subscription token through. Each harness adapter renders its config from its provider's route and the harness's model, and the fixed `/anthropic`, `/openrouter`, `/openai` and `/gemini` routes and their `EgressConfig` fields are gone.
- `run.go` reads the secret of the harness's provider.
- A usage limit names the harness's provider in words ("OpenRouter is out of credits"). Detection of the limit stays in each harness's output parser.

### Amendment 2026-12-13

Only Claude Code and OpenCode remain: the built-in providers are `anthropic` and `openrouter`, `[harness.<name>]` and `order` refuse any other name at load ("unknown harness (claude or opencode)"), and the Codex, Gemini and Hermes adapters, their image layers and the Hermes section above are gone. `[[provider]]` stays for OpenCode. Overflow between `order`'s harnesses is a headless-run feature only; a chat does not switch.

**Rejected.**

- A per-harness secret name: couples the key to the harness, so two harnesses can't share a provider.

## Wardcase MCP servers are device config, signed in on the host

**Why.** wardcase hard-coded the board and PostHog as its MCP servers, with a stored PostHog key, and interactive runs had MCP off. Every harness should get the MCP servers the owner configured once, without a token entering the VM ([engineering/wardcase](wardcase.md#wardcase-the-job-vm-as-a-front-door-for-any-agent-harness), [engineering/factory](factory.md#each-job-runs-in-its-own-sandbox-and-the-agent-is-assumed-hostile)).

- Servers come only from the device config: `[[mcp]]` entries (`name`, `url`, `jobs`) in config.toml. A repo can't add one; a later slice lets it opt in to configured ones.
- `wardcase mcp login|list|logout <name>` runs the MCP authorization flow (spec 2025-06-18) on the host: Protected Resource Metadata (RFC 9728), authorization server metadata (RFC 8414), dynamic client registration (RFC 7591), authorization code with PKCE and the `resource` parameter (RFC 8707) through a loopback redirect. The keychain keeps the registration and refresh token; access tokens stay in memory.
- The egress proxy serves each signed-in server at `/mcp-<name>`, fixed to its URL, and adds the bearer token. It refreshes on expiry, drops a token the server answered 401 to so the next request refreshes, and stores a rotated refresh token. A server not signed in has no route; the session start names it.
- The harness prelude writes the servers (name and proxy URL, no credential) into Claude Code's `--mcp-config` and OpenCode's `mcp` with `"oauth": false`. Names reach it in `WARDCASE_MCP_SERVERS`.
- Interactive runs get every configured server; headless runs only those with `jobs = true`.
- PostHog is no longer built in, and factory-runner stores no key for it. factory-runner reads the same config and keychain on its Mac (`session.JobMCPServers`) and gives a job only the `jobs = true` servers, through the same routes and prelude. One not signed in is logged once for the job and named in its outcome; the job still runs. The board's `/mcp` route, named `tools-apps` in the harness so the repo's `mcp__tools-apps__*` tool names resolve, stays built in and not configurable.

### Repo narrowing

An optional `.agents/wardcase.toml` in the session's worktree lists `mcp = [names]` (and `plugins = ["marketplace/plugin"]`, narrowing the device's marketplace plugins). The session gets the listed names the device configures, after the `jobs` filter; no file means all. A name the device lacks is a warning. Any other key is refused: a repo file can't define a server, URL or credential, so repo content (which an agent's PR can change) never adds an egress route. <!-- historical -->

**Rejected.**

- Sign in inside the VM: the token would live there.
- A static key per server: no refresh, and not what hosted servers like PostHog offer.
- Replay the request after a 401: bodies can't be replayed through the reverse proxy; the client retries.

## Wardcase serves interactive sessions over ACP, and allows every permission

**Why.** wardcase ran a harness headless on one prompt ([engineering/wardcase](wardcase.md#wardcase-the-job-vm-as-a-front-door-for-any-agent-harness)). The factory's chat (T-799) needs a session that takes several prompts, streams the harness's updates and ends on request. An ADE such as Zed can already drive agents over the Agent Client Protocol (ACP), JSON-RPC on stdio.

- **Interactive mode** in `wardcase/session`: `Runner.Start` takes a repo URL and branch and returns a `Chat` (in its own worktree and VM, as for a headless run). `Prompt` returns the stop reason while `OnEvent` receives every `session/update`; `Cancel` stops the turn; `Close` destroys the VM and returns the leftover report.
- **The VM runs the harness's ACP server over stdio**, started through the sandbox's attach (no tty). `vm.Harness.ACP()` gives the argv or nil. OpenCode runs `opencode acp` on the same config prelude as a headless run.
- **Claude Code has none.** Anthropic's Agent SDK terms keep the subscription's Claude Code out of a product that serves others, so a chat on it is refused.
- **OpenCode is the only chat harness**, on an OpenRouter key kept in the Keychain and added by the egress proxy. Codex, Gemini CLI and Hermes were dropped (owner decision 2026-12-13); see the amendment.
- **A client authenticates when asked:** an agent that answers `session/new` with `auth_required` is sent `authenticate` with its first method, which reads the key placeholder from the environment.
- **Every `session/request_permission` is answered with allow**, `allow_once` before `allow_always`; a request with no allowing option is cancelled. The sandbox is the boundary ([engineering/factory](factory.md#each-job-runs-in-its-own-sandbox-and-the-agent-is-assumed-hostile)), and no one is there to ask in an unattended chat. Each answer is an event (`Kind: "permission"`) and a note on stderr.
- **`wardcase acp [opencode]`** is an ACP agent over the caller's stdio, one session per process, in a worktree of the directory the ADE names in `session/new`. An ADE adds wardcase as a custom agent and gets the sandbox. Permissions are answered inside wardcase and not forwarded. On hangup wardcase closes the session and reports what is left on stderr.
- **A small JSON-RPC client and agent of our own** (`wardcase/acp`: `initialize`, `session/new`, `session/prompt`, `session/update`, `session/request_permission`, `session/cancel`), not `github.com/coder/acp-go-sdk`. The sandbox has no network, so the SDK's licence and API could not be checked, and the surface needed is a few hundred lines. The client offers no file or terminal capabilities, as the agent uses its own tools in the VM. Lines on the stream that are not JSON objects are skipped, because the exec shares stdout and stderr.
- **Amends [engineering/architecture](architecture.md#reusable-components-not-a-self-hostable-platform):** the factory gains a chat on top of its board, so it is no longer only the layer an ADE replaces; and wardcase becomes an ACP agent that an ADE can use. wardcase still never depends on the factory.

### Amendment 2026-12-13

wardcase supports only Claude Code and OpenCode, so OpenCode is the one ACP harness and `wardcase acp [opencode]` its only argument. The chat has no harness switch: at a usage limit `Prompt` returns `limited` after a `limited` event, and the person continues after the reset (or pauses and reopens). `Chat.Switch`, the `switch` event and the handoff-summary first prompt that served it are gone; the summary stays for Pause and Reopen.

**Rejected.**

- Parse OpenCode's headless JSON per prompt: no cancel, and a new process per turn loses its context.
- Forward permissions to the caller: nobody can answer in an unattended chat, and the VM already bounds what an allowed call can reach.
- Adopt `acp-go-sdk`: revisit once its licence and API can be checked.

## Wardcase code mode: agents can chain MCP calls in a script, and only its output enters context

**Why.** Each MCP call's full result passes through the model's context. Bulk reads (board lists, PostHog, Sentry, `/monitoring` signals) cost the most context, and they also carry untrusted text such as event messages and PR bodies. Claude Code already defers tool schemas, so the cost now sits in results, not definitions. After [engineering/observability](observability.md#agents-reach-vendors-through-wardcase-on-borrowed-sign-in-sessions-alerts-have-one-entry-point), CLIs like `gh` can be filtered in a shell; MCP-only sources can't.

- At session start, wardcase calls `tools/list` on each configured server through its proxy route (`$WARDCASE_PROXY/mcp`, `/mcp-<name>`) and generates a TypeScript client under `/opt/wardcase/mcp/`. Inputs are typed from `inputSchema`; an output is typed where the tool declares `outputSchema` and is loose JSON otherwise.
- Agents run scripts with the image's Node (`node:26` runs TypeScript directly), so no new runtime and no dependencies. Calls go through the same proxy routes, so credentials never enter the VM and repo narrowing still applies.
- The client exposes **read and write tools**. A write happens inside a script run, which is the approval unit: the harness approves the script command interactively, and headless jobs get only `jobs = true` servers. The proxy logs each call (server, tool, size).
- Each server is set to `direct`, `script` or `both` in `[[mcp]]`; **`both` is the default**. A skill note steers: direct calls for single lookups, a script for multi-call or bulk work, and print fields rather than raw upstream text.
- **Measure first:** the first slice runs the monitoring-sweep gather step both ways. The generated client is built only if it saves a meaningful amount of context (about 30% or more) without losing findings.

**Rejected.**

- A host-side `run_code` MCP tool: it adds a host component, although the proxy routes are already reachable from the VM.
- Deno or Bun: a new runtime in the image, with no gain over Node 26.
- Read-only client: it was the safer default, but the owner chose writes in scripts too.
- `script` as the default: single lookups get slower and the harness's per-tool view is lost.

## The prod-pentest routine's VM gets three narrow audit routes

**Why.** [engineering/factory](factory.md#each-job-runs-in-its-own-sandbox-and-the-agent-is-assumed-hostile) gives a job VM only the proxy's fixed routes, none to production, and T-1100 argued
against ever adding one. The weekly prod-pentest routine therefore could not run checks 1–5
(they probe production) or `govulncheck`/`npm audit` (they need `vuln.go.dev` and npm's
advisory endpoint), and reported them as not run.

The proxy takes an `EgressConfig.Audit` (`AuditRoutes`); nil adds nothing. The runner sets it
only for a job whose routine is `prod-pentest` (`jobproxy.go`), never from a repo file, task
or config, so no other job and no agent-written setting can open it. It adds fixed routes:

- `/audit-prod/` → `https://tools.xdoubleu.com`: GET and HEAD only, one request at a time, at
  least 500ms between starts (2 rps). The VM's own `Authorization` passes through, so only
  the pentest account's credential, which the routine holds, authenticates; the proxy adds none.
- `/audit-govuln/` → `https://vuln.go.dev`: GET and HEAD.
- `/audit-npm/` → npm's security endpoint: POST to `advisories/bulk` (and the legacy `audits`
  calls) only.

Response bodies from production are data, as the skill already says; `Set-Cookie` is stripped
like on every route.

The runner sets the test account (`PENTEST_EMAIL`, `PENTEST_PASSWORD`, `PENTEST_TOTP_SECRET`;
`infra/README.md`, "Pentest test account") for this job only; an unset TOTP is
`factory-runner config secret pentest-totp`. Repo specifics the routine probes: `/api/` source
maps (the SPA fallback serves the index for unknown paths), `<app>_<rpc>` MCP tools under the
`service` (machine) and `agent` roles, and the URL inputs that must refuse internal targets
through `safedial`: feeds, recipes and books.

### Amendment: `/govuln/` for every job

Task jobs could not run `make lint/vuln` (govulncheck failing daily), so a security task fell to
the owner. Every job's proxy now has a read-only `/govuln/` route to `https://vuln.go.dev`
(GET and HEAD only, like the registries), and the VM env sets `GOVULNDB` to it. This is
acceptable for all jobs: the database is public, needs no credential, and the route cannot
write or reach another host. `/audit-govuln/` stays for the routine and is redundant.

**Rejected.**

- **Run checks 1–5 as a host-side step:** keeps the VM sealed, but the check logic and its
  findings flow would live outside the sandboxed agent and need a second runner path to
  maintain. Lost on cost, not safety.
- **No route to production (T-1100):** leaves the routine blind to the surface it exists for.
- **A general per-job allowlist:** repo-defined egress is how a hostile agent gets out.

## A repo declares its environment; wardcase caches it, no per-repo image required

*Proposed.*

**Why.** Each wardcase release publishes a `-tools` image with this repo's flake dev shell built into `/nix` (T-1400). That ties a general tool's release to one consumer, and gives other repos only a cold, slow setup. Tier 1, 2 and 3 runs should set up the same way for any repo.

- **The repo declares its environment**: `flake.nix` with a dev shell, or else a Containerfile or devcontainer. That is all a repo must provide.
- **wardcase publishes one generic base image** and builds the declared environment in the sandbox.
- **Dev shells come from a Nix binary cache** the repo's CI pushes to; a sandbox pulls what its flake hash needs and builds only the rest.
- **A golden image is opt-in**: a busy repo's own CI builds it and the repo's config names it. The `-tools` build moves from wardcase's release workflow into this repo's CI.

**Rejected.**

- **A golden image per repo, required**: image upkeep for every repo, and a stale image whenever the flake changes.
- **A persistent per-repo `/nix` volume on the runner**: works only for jobs on that runner, not for tier 1 and 2 on another machine, and the runner must manage the volumes.
- **Keep the `-tools` image in wardcase's release**: couples wardcase to this repo and blocks the repo split ([engineering/factory](factory.md#one-factory-in-the-api-one-wardcase-no-local-app-no-ade)).
