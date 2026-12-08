# ADR-0081: Job sandboxes move to OpenShell on a free Docker engine

- Status: Accepted (direction; migration not started)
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
  1. pdfium's WebAssembly runtime (wazero) runs under the sandbox policy. Today it fails with `permission denied`, but passes in plain Docker on the same engine.
  2. The full `make ci` and the web build pass inside a sandbox.
  3. Claude Code and OpenCode run headless with their keys as placeholders.
  4. MCP through the host works.
  5. Parallel jobs work.

## Gate 1 status (T-1227)

Not yet diagnosed: it needs the Colima host with the OpenShell gateway, which the offline job sandbox lacks (no docker, no `openshell`, no module cache). Plain Docker passing and the sandbox failing points at the policy, not the engine. Next, on that host:
- run the test under `strace -f -e trace=file,openat` and find the first `EACCES` (Landlock denies with `EACCES` on a path; seccomp usually returns `EPERM` or kills);
- if it is a path (wazero's WASI mounts, `TMPDIR`, the Go build cache), add it to the policy's Landlock `read_write` list, keeping network rules unchanged;
- if it is a syscall that only a looser seccomp profile allows, record that here and switch to microsandbox per "Revisit when".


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
- The runner Mac needs Colima and the OpenShell gateway running as services. Both are stopped until the migration is done.
- Keychain secrets move to OpenShell providers, and the proxy routes become policy files. Each repo's policy has to name the real binary paths, for example `git-remote-http` rather than the `git-remote-https` symlink.

## Revisit when

- Gate 1 can't be met without loosening the sandbox: switch to microsandbox.
- OpenShell stalls, or drops the docker driver.
