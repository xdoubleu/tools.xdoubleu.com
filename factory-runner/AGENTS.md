# factory-runner/ — the Mac-side helper of the factory

Pairs this Mac with the board, runs jobs. **Separate Go module**; cgo only for the menu bar. Speaks Connect JSON to `RunnerService`, never imports the server's packages. `make help` lists targets.

## Map

- `cmd/factory-runner/` — entry, config, menu bar (stub without cgo).
- `internal/runner/` — server client, heartbeat daemon, claim state and watchdog, preflights (disk, engine, file pressure), keychain, update.
- `internal/jobloop/` — the job loop; `runner/moved.go` aliases it and sets its host fields. `jobapitest` is the transport contract.

## Red zones

- **The server is untrusted**: validate every job field; host git in the agent's clone runs hooks-off with a clean config; every attempt is host-checked before push.
- The device token lives only in the keychain.
- An environment fault is never reported as a usage limit or blamed on the task.

## Testing

- No keychain, network or VM; tests fake `SessionAPI`.
- `lifecycle_test.go` runs the real daemon against fakes: add a scenario for each new stall.
- CI lints on macOS: run `make lint/darwin` too.
