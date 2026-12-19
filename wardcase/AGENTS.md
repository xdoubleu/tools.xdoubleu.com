# wardcase/ — any agent harness in a sandbox

Runs Claude Code or OpenCode in a sandbox (OpenShell or an Apple `container` VM), each run in its own worktree → [wardcase docs](../docs/wardcase/vision.md). **Separate Go module**, imported by factory-runner. Experimental. `make help` lists targets.

## Map

- `cmd/wardcase/` — CLI (run, acp, exec, secret, config, mcp).
- `session/` — public API: a headless run or a Chat.
- `internal/ward/` — device config, keychain, run loop, worktrees, clone cache, MCP, credentials, marketplaces, render.
- `vm/` — sandboxes, egress proxy, harness adapters.
- `acp/` — ACP client and agent over stdio.

## Red zones

- **`vm` is shared with factory-runner**: a change there changes every factory job. `make factory/finish` also gates factory-runner (a struct gaining fields breaks its `exhaustruct`).
- **Secrets never reach the sandbox**: tokens stay in the host proxy or gateway providers; the sandbox holds placeholders → [isolation](../docs/wardcase/engineering/isolation.md).
- Keep the sandbox's reach to the proxy's fixed routes → [sandbox](../docs/factory/engineering/sandbox.md).
- The image is generic and versioned with the binary; neither a repo nor the config picks another.

## Testing

- CI runs linux and macOS: keep setup shell POSIX/BSD-portable; wrap `t.TempDir()` in `filepath.EvalSymlinks` before comparing with git paths.
- Stub `PATH` or the lookup in tests touching host tools (`TestHostToolLookupsStubTheInstallDirs` enforces it).
- `make check/darwin` compiles for darwin; real VM tests: `WARDCASE_IMAGE=<image> go test -tags container -run TestRealVM ./vm`; OpenShell: `-tags openshell`.
