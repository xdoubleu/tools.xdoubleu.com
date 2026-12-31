# Factory: engineering

How the factory and its runner are built, and the technical decisions behind it. The board lives in Todos; the legacy factory app, routines and runner are paused and being retired.

## Constraints

- The board is a Todos project; the legacy factory app is not part of the platform and is retired with the old runner.
- The runner is the factory's gateway to a machine: it picks up work and has wardcase run it. It is not part of wardcase, and it is paused until it returns.
- The runner is two processes: a Swift menu-bar app owns everything Mac-native, and the Go runner does the work. Go never wraps AppKit.
- The runner pulls work and accepts no inbound connection.
- A job acts through a short-lived token the factory signs, shaped like a Workload Authorization Grant assertion so that Pocket ID can take over checking it: it names the job, holds only that job's permissions, ends with the job and never enters the sandbox.
- Agents act on the board on behalf of the signed-in user for now; agent identity returns with routines.
- Routines are deferred (prod-pentest, red-pr-repair, retros and PostHog UX discovery); board hygiene is dropped.

## Direction

- Harness-neutral jobs: Claude Code and OpenCode on OpenRouter, the provider key kept on the host behind the proxy.
- The runner and routines return after the platform migration settles.

## Tried and rejected

So nothing here is tried again without a new reason.

**Core**

- An off-the-shelf factory: the popular ones are too convoluted for what is wanted here.
- The runner inside wardcase: the factory's job logic would end up in a tool that stands alone.
- Its own repo now: a cross-repo release for every board change while one host consumes it.

**GitHub access**

- A personal access token on the Mac: long-lived, broad and readable by a hostile agent.
- A deploy key: can push but can't open a PR.

**Jobs**

- Pushing jobs to the Mac: the runner accepts no inbound connection.
- A server-side timer for lost jobs: a read-time sweep needs none.

**Runner**

- A shared secret in the environment: no revoke or rotate from the phone.
- A Pocket ID client per job: the factory would need admin rights there.
- The runner as an OAuth client: it would carry a user identity and tools it must not have.
- Go bindings or cgo for Mac-native parts: hoops for what Swift does directly.
- Server-pushed updates: the server could install arbitrary code on the Mac.
- GitHub Actions as the job machine: too unstable; jobs run on a machine the owner picks.

**Job sandbox**

- A shared VM (Docker Desktop) or a process-level sandbox: weaker isolation.
- A general per-job egress allowlist: repo-defined egress is how a hostile agent gets out.
