# factory-runner/ — the Mac-side helper of the software factory

Pairs this Mac with the board, runs jobs, chats → [engineering/factory](../docs/engineering/factory.md#a-runner-pairs-with-a-single-use-code-and-proves-itself-with-a-device-token), [engineering/factory](../docs/engineering/factory.md#jobs-queue-on-the-server-the-runner-claims-one-at-a-time-silence-means-lost), [engineering/factory](../docs/engineering/factory.md#a-chat-is-a-claimed-job-the-runner-bridges-to-a-wardcase-session). **Separate Go module**; cgo only for the menu bar. It speaks Connect JSON to `RunnerService`, never importing `api/`.

## Structure

```text
cmd/factory-runner/   main.go, config.go, entry.go, jobs.go, jobproxy.go
                      menubar_*.go|m|h (menu bar; stub without cgo)
internal/runner/
  client.go, jobs_client.go   the server calls
  daemon.go, control.go       heartbeat loop; pause flag, status
  claimstate.go, watchdog.go  why claims hold (`status`); stall watchdog
  diskpreflight.go, diskcare.go  free-space preflight and hourly disk sweep
  enginecheck.go              preflight of Colima and the OpenShell gateway
  filepressure*.go            preflight before each claim (the environment breaker is `envfault.go` in wardkeep)
  moved.go                    aliases for `../wardkeep/runner`: `JobRunner` and its job loop, publish, gates, chat bridge, validator, `Git` clone + host checks, sessions, `JobAPI`; this package sets its host fields (`Activity`, `Preflight`, `SweepVMs`, `DiskFree`, `MCP`, `Credentials`, `Proxy`)
  chat_http.go                the chat socket over HTTP (`ChatAPI`)
  vm.go                       the job VM, proxy and harnesses (../wardcase/vm)
  config.go                   config; cli_link.go PATH link (`container` ≥ `vm.ContainerVersion` or jobs are off; `brew pin container`)
  token.go, launchagent.go, update.go  keychain; plist; update
```

## Trust

The server is untrusted; each job needs UUID ids, a well-formed repo, an `agent/*` branch, no value starting with `-`, a harness this Mac runs.

- A job whose pushed branch exists restores it; only new commits are host-checked.
- The agent owns the clone; host git there runs with `-c core.hooksPath=/dev/null` and a clean config.
- `Sandbox-fix:` branches publish only as flake-only PRs ([exception](../docs/engineering/workflow.md#unattended-agents-act-only-on-human-approved-work)).
- Each attempt is host-checked: real commits, no secret. A pass is pushed and opened as a PR → [engineering/factory](../docs/engineering/factory.md#a-github-app-mints-each-jobs-push-token-the-mac-holds-no-github-credential).
- The device token lives only in the keychain.

A Claude job's attempts run through `wardcase/session` on the job's clone: `on-limit fallback` (or `routines`, for routine jobs only) is `OverflowAuto` on `fallback-model`; `wait` or a Reply is `OverflowOff` and the limited job requeues. The OpenRouter key stays on the host; tests fake `SessionAPI`. `mode` is `off`, `claude` or `opencode`: OpenCode runs every job on OpenRouter with `fallback-model` in the same sandbox, is not blocked by the board's Claude usage limit, and is the only mode with chats; the harness is read per claim. `routine-model` with `routine-url` (https, or http on loopback, e.g. Ollama) runs routine jobs on OpenCode against that server at `/provider-local/`, whatever the mode.

`jobLoop` resumes the agent's session in one VM with each failure (gate, push, an immediate CI failure or conflict), parks once the pull request is open, and releases the VM and the slot; the board follows the pull request from there and requeues a job for one that lingers → [engineering/factory](../docs/engineering/factory.md#jobs-queue-on-the-server-the-runner-claims-one-at-a-time-silence-means-lost), [product/factory](../docs/product/factory.md#the-factory-polls-every-armed-pull-request-and-fixes-the-ones-that-linger). A run that lost its provider is repeated in place. An empty diff on a branch whose pull request already merged ends the job with that pull request instead of retrying.

After each push the runner runs `nix develop --command make ci` in the VM and posts the `local-ci` commit status on the head, `pending` first then success or failure (the description lists `make ci`'s `==> <name>` lines, its tail goes to the board log). It posts only for an agent branch it pushed. A factory pull request carrying that status from the App skips the hosted jobs it covers and `ci-pass` judges the runner's verdict instead; every other pull request runs the full hosted CI → [engineering/ci-and-deploy](../docs/engineering/ci-and-deploy.md#the-runners-local-ci-status-substitutes-for-the-hosted-jobs-it-covers). The agent never runs or posts it.

- An attempt that dies on the runner's own environment before the agent does any work (a dead Nix mount, `cannot lock /nix`, a job VM gone mid-job, also met by a gate) ends `limited` with a stable `Blocked:` line and an outcome led by `Runner environment fault:`, which the server words as such, never as a usage limit. - The task is requeued untouched and the server files one `Sandbox:` task per cause. Five faults in a row stop the task (Needs you); a human moving it to Ready, or any job succeeding, restarts the count, and a sandbox that errors on start is recreated twice before it counts.
- The breaker then holds claims (the `runner fault` reason in `status` and the menu) until `Preflight` passes, probed every 30s and before every claim.
- On OpenShell (the default; `config sandbox container` keeps the Apple VMs and their Nix volume until the host has switched) `Preflight` also runs `EnginePreflight`: `colima status`, then the gateway's health. A failure holds claims with `the Colima engine is not running` or `the OpenShell gateway is down` as the `status` reason, and resumes by itself; both run as host services (Colima, the gateway's LaunchAgent) the runner does not start.
- `Preflight` also holds claims while the data volume or Colima's Docker disk (`colima ssh df`) has under 15 GB free (`disk nearly full: <path> <free>`), resuming by itself; `status` and the menu show both disks' free space. On OpenShell a `DiskSweeper` runs at start and hourly: `CleanJobs`, `docker container prune` (stopped for 24h), removal of the runner's own images older than a week (wardcase versions and dangling ones, never the sandbox image or another tool's, such as OpenShell's supervisor, which no container uses between jobs), and a runner notification when a disk is still under the threshold. The old Nix sparsebundle is the owner's to delete.
- `Preflight` also holds claims while open files pass 70% of `kern.maxfiles` (`filepressure*.go`), since a VM holds a host descriptor per guest file lookup. At start the runner raises its soft open-file limit to 65536 (inherited by VMs and tools) and logs it with `kern.num_files`/`kern.maxfiles`. A device MCP server not signed in is one runner notification (`JobRunner.Alert`, once per distinct message), not a note on every job. A `SweepVMs` sweep at boot and before each claim removes the gateway's `wco-*` sandboxes (`wardcase-*` VMs and networks on the container backend) no running job owns, so a leaked one cannot block the next claim.

## Distribution → [engineering/factory](../docs/engineering/factory.md#the-runner-ships-as-a-signed-download-and-updates-itself-when-idle)

`build-factory-runner.yml` signs on `main`; `build-api.yml` stages release files into `/downloads/`; `-X main.UpdatePublicKey` is the trusted key.

`factory-runner status` and the menu show the claim state, or the one reason it holds. After 10 minutes of queued work beside a free slot the watchdog logs why and repairs it. `lifecycle_test.go` runs the real daemon against fakes; add a scenario for each new stall.

`on-limit fallback|routines` needs `fallback-model <id>` (`none` clears); so does `mode opencode`. Menu bar and `config …`/`pair` write one config file; `install` and first launch link `factory-runner` onto PATH. `make build` also builds the `wardcase` CLI at `WARDCASE_VERSION` into `cmd/factory-runner/embedded/` (`go:embed`); every start writes it to `~/.local/share/factory-runner/wardcase` and links `wardcase` onto PATH, so a self-update ships both and `wardcase --version` equals `WardcaseVersion`. Log `~/Library/Logs/factory-runner.log` → [engineering/factory](../docs/engineering/factory.md#the-runner-has-a-menu-bar-icon-stop-is-a-persisted-pause-flag).

## Building

Targets, one per line:

- `make build | dist | test | image`
- `make test/cov/diff` (CI's diff gate), `test/mutation/diff`
- `make lint | lint/darwin | lint/fix`: CI lints on macOS, so run `lint/darwin` too

Tests need no keychain, network or VM.
