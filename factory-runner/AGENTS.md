# factory-runner/ — the Mac-side helper of the factory

Pairs this Mac with the board, runs jobs and chats → [runner](../docs/factory/engineering/runner.md), [jobs](../docs/factory/engineering/jobs.md). **Separate Go module**; cgo only for the menu bar. Speaks Connect JSON to `RunnerService`, never imports `api/`. `make help` lists targets.

## Map

- `cmd/factory-runner/` — entry, config, menu bar (stub without cgo).
- `internal/runner/` — server client, heartbeat daemon, claim state and watchdog, preflights (disk, engine, file pressure), keychain, update. The job loop itself lives in `../wardkeep/runner`; `moved.go` aliases it and sets its host fields.

## Red zones

- **The server is untrusted**: validate every job field; host git in the agent's clone runs hooks-off with a clean config; every attempt is host-checked before push → [github](../docs/factory/engineering/github.md).
- The device token lives only in the keychain.
- An environment fault is never reported as a usage limit or blamed on the task.

## Testing

- No keychain, network or VM; tests fake `SessionAPI`.
- `lifecycle_test.go` runs the real daemon against fakes: add a scenario for each new stall.
- CI lints on macOS: run `make lint/darwin` too.
