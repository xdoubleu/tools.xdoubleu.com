# Factory: engineering

How Factory is built, and the technical decisions behind it.

## Constraints

- The runner is two processes: a Swift menu-bar app owns everything Mac-native, and the Go runner does the work. Go never wraps AppKit.
- The runner pulls work; the Mac accepts no inbound connection.

## Direction

- Fold the board core (wardkeep) back into the api's factory: a second host never came, and the module boundary costs CI wiring and go.mod drift.
- Make the runner part of wardcase (`wardcase runner`): one binary and version for local use and factory jobs, behind the Swift menu-bar app.
- Harness-neutral jobs: Claude Code and OpenCode on OpenRouter, the provider key kept on the host behind the proxy.

## Tried and rejected

So nothing here is tried again without a new reason.

**Core**

- Its own repo now: a cross-repo release for every board change while one host consumes it.

**GitHub access**

- A personal access token on the Mac: long-lived, broad and readable by a hostile agent.
- A deploy key: can push but can't open a PR.

**Jobs**

- Pushing jobs to the Mac: it accepts no inbound connection.
- A server-side timer for lost jobs: a read-time sweep needs none.

**Runner**

- A shared secret in the environment: no revoke or rotate from the phone.
- The runner as an OAuth client: it would carry a user identity and tools it must not have.
- Go bindings or cgo for Mac-native parts: hoops for what Swift does directly.
- Server-pushed updates: the server could install arbitrary code on the Mac.
- GitHub Actions as the job machine: too unstable; jobs run on a machine the owner picks.

**Job sandbox**

- A shared VM (Docker Desktop) or a process-level sandbox: weaker isolation.
- A general per-job egress allowlist: repo-defined egress is how a hostile agent gets out.
