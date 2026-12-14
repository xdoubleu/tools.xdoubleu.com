# ADR-0055: wardcase, the job VM as a front door for any agent harness

- Status: Accepted (experimental)
- Issues: T-735; related T-345, T-477, T-241, T-273
- Affects: `wardcase/` (new module), `factory-runner/internal/runner/vm.go`, `.github/workflows/`
- Builds on: [adr-0043](adr-0043-factory-runner-sandbox.md)

## Context

ADEs (Orca, Conductor) now drive Claude Code, OpenCode and others in parallel, and Orca's Bots run them unattended. None isolates the harness: Orca's bots run as the user with full access by default. A market check (2026-11-21) found sandboxes, config sync and cross-harness evals each exist separately (Docker Sandboxes, brood-box, agent-vm, rulesync, Harbor); credentials tied to an approval and evals from one's own merged work do not.

The factory already has the parts: the Apple `container` VM, the egress proxy and the harness adapters, inside `factory-runner`. The owner tried Orca and prefers the board's simpler UI for following agent work, so the board stays; the open question is whether an ADE later takes over that UI.

## Decision

- **A new module, `wardcase/`** (name checked free on npm, Homebrew, PyPI, crates.io, Docker Hub and GitHub). Package `vm` holds the VM, proxy and adapters, moved out of `factory-runner`, which keeps its names through aliases: one copy. CI builds and lints it with factory-runner's jobs.
- **`wardcase [claude|opencode] [args…]`** runs the harness on the user's terminal (`container exec --tty`) in a fresh VM; `--print` runs it headless on a prompt, the base for later evals. Any ADE uses it by pointing its agent command at it.
- **Workspace:** each run gets its own `git worktree` under ~/.local/state/wardcase on a new `wardcase/<id>` branch cut from the caller's HEAD, so concurrent sessions never share files (`--in-place` runs in the start directory for ADEs that already make a worktree per agent; outside a repository the directory is mounted as is). The worktree is mounted at `/work`, plus the shared git directory at its own path. `npm ci` is skipped, as Linux builds would land in the user's checkout. Sessions persist per worktree, and `--resume` (or starting inside a worktree) reuses it; overflow continues in the same one. On exit wardcase prints what is left (uncommitted changes, commits on no remote, the branch's pull request via `gh` if present) and removes the worktree only when nothing is left and any pull request merged.
- **Reach:** the proxy carries the model APIs and the read-only registries, nothing else: no board, PostHog or push route, and the harnesses' MCP config is off (`WARDCASE_MCP=off`); MCP servers are added by adr-0059. Claude Code's `setup-token` sits in the VM and can reach only Anthropic through the proxy, adr-0043's conservative route; OpenRouter's key stays on the host. Secrets are wardcase's own keychain items.
- **Device config** in ~/.config/wardcase/config.toml: `order`, `overflow`, `opencode.model`. Harness versions are the image's.
- **Overflow:** a usage limit is the only trigger. `ask` prompts on a terminal, `auto` goes on, `off` stops; headless runs treat `ask` as `off`. The next harness gets a handoff file in its session directory: the git state and Claude's conversation (the user's messages and its replies, no tool output, from its last compact summary on). Interactive Claude's limit is read from its transcript after it exits.

## Alternatives considered

- **Extend factory-runner** — the factory would keep owning isolation that an ADE also needs.
- **An existing ADE (Orca)** — its bots run harnesses with full access by default, and the owner prefers the board's UI.

## Consequences

- The factory runs unchanged; T-273 should reuse this overflow for runner jobs.
- Another harness needs an image layer, a proxy route and an adapter with `Interactive`, `Command` and `LimitFrom`. Codex has all three: the image pins `@openai/codex`, the proxy's `/provider-openai/` route adds the key from the `openai` keychain item (the VM holds a placeholder), and `codex` is opt-in in the config's `order`. Hermes is skipped: its CLI and whether it takes a proxied base URL couldn't be confirmed offline, so add it once someone checks.
- OpenCode's limit is OpenRouter's out-of-credits and rate-limit error events (no reset time), and an OpenCode handoff carries git state only. The Codex and OpenCode limit lines are modelled on the CLIs' documented shapes, not captured from a real limit hit.
- Revisit when an ADE's UI replaces the board for the owner, or when wardcase gets its own repo (T-345).

## Update (T-738): one base image per release, tools from the flake

- **Generic tool.** A repo cannot bring a Containerfile or name an image, and the device config has no `image` setting. wardcase runs `ghcr.io/xdoubleu/wardcase:<its own version>` (`wardcase/Containerfile`: harnesses, git, jq, Nix; published by pushing a `wardcase-v<version>` tag) and pulls it when the container CLI lacks it. Factory jobs run in the same image, with the repo's flake for tools.
- **No skills in the image.** Skills come from a host cache mounted read-only, configured per device (T-773).
- **A repo's tools come from its `flake.nix`.** With one in the checkout, the session runs inside `nix develop`; without, the base tools only. `~/.local/state/wardcase/nix` is mounted read-write at `/nix` and shared by sessions. The image's Nix is kept at `/opt/nix-seed` and copied into an empty store by the first session. A session collects garbage (`nix store gc`) when the store passes 3 GiB.
- **Egress for Nix** is two more fixed, read-only (GET/HEAD) routes, like the registries: `/nixcache/` to `cache.nixos.org` (binaries, verified by Nix against the cache's signing key) and `/nixsrc/` to `codeload.github.com`. Flake inputs: rather than a host-side prefetch (which needs Nix on the Mac), the session passes `--override-input` for each direct GitHub input of `flake.lock`, naming the tarball of its locked revision on `/nixsrc/`. Safe because the route is public, read-only, and fixed to one host; the revision comes from the lock, and a tarball is source that Nix builds in the VM, which has no capabilities and no other reach. Overriding drops the lock's `narHash` check, so integrity rests on TLS to GitHub and the pinned revision. Inputs that are not direct GitHub inputs (nested, `follows`, other hosts) are not fetched.

## Update (T-1298): `wardcase exec` runs the host harness behind the loopback proxy

- **Trade-off, accepted by the owner:** no sandbox. `wardcase exec claude|opencode` starts the host's own CLI in the current directory (no VM, no worktree), for the owner's interactive sessions only; unattended work stays in the VM. Claude Code stays on personal use ([adr-0060](adr-0060-wardcase-interactive-sessions-over-acp.md)).
- **Same device setup, same proxy.** The egress proxy listens on `127.0.0.1` (`ListenLoopback`; `Listen` still refuses loopback for a VM's gateway). MCP sign-ins, `[[credential]]` routes and OpenCode's provider key are added there from the Keychain, so none reaches disk or the harness's environment. Host `gh` keeps its own login; its route serves tools pointed at `$WARDCASE_PROXY/cred-gh/`.
- **Native config, rendered per launch** into a temp directory removed on exit: Claude Code gets `--mcp-config` and `--settings` (marketplaces as `directory` sources on the host cache, `enabledPlugins`); OpenCode gets `OPENCODE_CONFIG` (provider, MCP, `skills.paths`). Both merge over the user's own config.
- **Weaker than the VM:** any local user can reach the loopback proxy while the session runs, and the harness has the user's full filesystem and network.
