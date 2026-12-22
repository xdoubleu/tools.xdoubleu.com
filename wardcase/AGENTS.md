# wardcase/ — any agent harness in a sandbox

Runs Claude Code or OpenCode in a sandbox (OpenShell or an Apple `container` VM), each run in its own worktree. **Separate Go module**; the runner speaks Connect JSON to `RunnerService` and never imports `api/`. Experimental. `make help` lists targets.

## Map

- `cmd/wardcase/` — CLI (run, exec, secret, config, mcp).
- `internal/runnercli/` — `wardcase runner`: entry, config, menu bar (stub without cgo). A binary named `factory-runner` is the runner too, which is what the app installs.
- `internal/runner/` — board client, heartbeat daemon, claim state and watchdog, preflights (disk, engine, file pressure), keychain, update.
- `internal/jobloop/` — the job loop; `runner/moved.go` aliases it and sets its host fields. `jobapitest` is the transport contract.
- `session/` — public API: a headless run.
- `internal/ward/` — device config, keychain, run loop, worktrees, clone cache, MCP, credentials, marketplaces, render.
- `vm/` — sandboxes, egress proxy, harness adapters.

## Red zones

- **The runner treats the server as untrusted**: validate every job field; host git in the agent's clone runs hooks-off with a clean config; every attempt is host-checked before push.
- The device token lives only in the keychain.
- An environment fault is never reported as a usage limit or blamed on the task.
- **Secrets never reach the sandbox**: tokens stay in the host proxy or gateway providers; the sandbox holds placeholders.
- Keep the sandbox's reach to the proxy's fixed routes.
- The image is generic and versioned with the binary; neither a repo nor the config picks another.

## Testing

- Runner tests use no keychain, network or VM; they fake `SessionAPI`. `lifecycle_test.go` runs the real daemon against fakes: add a scenario for each new stall.
- CI lints on macOS: run `make lint/darwin` too.
- CI runs linux and macOS: keep setup shell POSIX/BSD-portable; wrap `t.TempDir()` in `filepath.EvalSymlinks` before comparing with git paths.
- Stub `PATH` or the lookup in tests touching host tools (`TestHostToolLookupsStubTheInstallDirs` enforces it).
- `make check/darwin` compiles for darwin; real VM tests: `WARDCASE_IMAGE=<image> go test -tags container -run TestRealVM ./vm`; OpenShell: `-tags openshell`.
