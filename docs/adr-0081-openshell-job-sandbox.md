# ADR-0081: Job sandboxes move to OpenShell on a free Docker engine

- Status: Accepted (`vm.OpenShellSandbox` is the runner default; `config sandbox container` keeps the old VMs until the host has switched, then they go). The Nix volume's remount, store preflight and `nix.seeded` marker are gone; the runner's preflight is Colima plus the gateway, and its sweep deletes leftover `wco-*` sandboxes. Sandboxes use their own disk with no host mounts, since each virtiofs path costs a host descriptor.
- Issues: T-1226; revisits T-1076
- Affects: `wardcase/vm/` (`Sandbox`, egress proxy, keychain secrets), `factory-runner/`
- Supersedes: [adr-0054](adr-0054-agent-job-sandbox-spike.md) (keep Apple `container`)

## Context

About a fifth of commits in the last two months went to wardcase or factory-runner, mostly to the VM, proxy and credential routes. Maintained sandboxes now exist that do the same job, which meets adr-0054's "revisit when maintenance is a large share". Constraints set by the owner are:
- no Docker Desktop;
- only software that is free for commercial use.

## Decision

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
- **Migration gates.** Nothing switches until all of these hold:
  1. pdfium's WebAssembly runtime (wazero) runs under the sandbox policy. **Met:** go-pdfium mounts the host `/` into WASI by default, which the sandbox refuses (`fd_prestat_get: permission denied`); the interpreter made no difference. pdfium loads from bytes, so both pools set an empty `FSConfig` and the test passes under the default policy.
  2. The full `make ci` and the web build pass inside a sandbox.
  3. Claude Code and OpenCode run headless with their keys as placeholders.
  4. MCP through the host works.
  5. Parallel jobs work.

## Job credentials through providers

The sandbox holds a placeholder for each secret; the gateway swaps in the real one on the wire.

- **Anthropic:** `Open` moves `CLAUDE_CODE_OAUTH_TOKEN` out of the job's environment into a per-job provider of the built-in `claude-code` profile, whose endpoint the gateway inspects. The prelude then calls `api.anthropic.com` itself (`WARDCASE_API_DIRECT`), not the proxy's `/provider-anthropic`.
- **Board MCP:** when the job's proxy has a board (`EgressProxy.Board`), `Open` imports a custom profile per board host (`wardcase-board-<host>`, an `mcp` endpoint with `allow_all_known_mcp_methods`, narrowed to `OpenShellSandbox.BoardTools` when set) and creates a provider holding the job's access token. Claude Code's MCP config points at the board's own URL with `Authorization: Bearer ${WARDCASE_BOARD_TOKEN}`; the variable holds the placeholder. A board that will not mint a token leaves the job on the proxy's `/mcp` route.
- **Per-job tokens: the runner creates the provider, not the gateway's token grant.** A grant (OAuth client credentials with refresh) would put each agent account's client secret in the gateway and bind our first-party OAuth server to its profile format, while the runner already holds the secret and mints tokens with `MCPTokenSource`. So a provider is created per sandbox and deleted at `Close`, and a goroutine updates its credential (`UpdateProvider`) when the source returns a new token. `RotateProviderCredential` only runs a refresh strategy configured on the gateway, so it does not apply.
- **Stays on the proxy:** the git route, the Go/npm/Nix caches and the device's MCP servers (OAuth tokens from the Mac's keychain, e.g. Sentry's host sign-in). They hold no secret in the sandbox, and the one loopback rule to `host.docker.internal` already reaches them.
- **Not done:** public MCP servers through providers, and `allowed_ips` to `host.docker.internal` as a replacement for the proxy's device-MCP route; the proxy route works, so neither is needed yet.
- **Unverified against a live gateway:** the `claude-code` profile name and its `CLAUDE_CODE_OAUTH_TOKEN` variable, and the `bearer` auth style of the board profile. Tests run against the fake gateway; gate 3 and 4 stand until `go test -tags openshell ./vm` runs them for real.

## Alternatives considered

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
- **OpenShell's `vm` driver:** a cold start took 15 s in adr-0054, against about 2 s with the docker driver.

## Consequences

- Containers share one Colima VM. That is weaker separation than one VM per job, and it rests on OpenShell's seccomp, Landlock and no-network policy.
- The runner Mac needs Colima and the OpenShell gateway running as services. The runner only checks them: a down one holds claims with that reason in `status`.
- Owner steps after a green run of 4 parallel jobs (`kern.num_files` well under 70% of `kern.maxfiles`): switch the runner, detach the Nix volume, delete `nix-store.sparsebundle` (60 GB).
- Keychain secrets move to OpenShell providers, and the proxy routes become policy files. Each repo's policy has to name the real binary paths, for example `git-remote-http` rather than the `git-remote-https` symlink.

## Revisit when

- Gate 1 can't be met without loosening the sandbox: switch to microsandbox.
- OpenShell stalls, or drops the docker driver.
