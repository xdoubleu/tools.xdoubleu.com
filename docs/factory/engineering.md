# Factory: engineering

How the factory and its controller are built, and the technical decisions behind it. The board lives in Todos; the legacy factory app, routines and runner are paused and being retired.

## Constraints

- The board is a Todos project; the legacy factory app is not part of the platform and is retired with the old runner.
- The controller is the factory's gateway to a machine: a separate component, not part of wardcase and not a routine or automation. It picks up work from the board and runs it in Open Terminal. It is paused until it returns.
- The controller is two processes: a Swift menu-bar app owns everything Mac-native, and the Go controller does the work. Go never wraps AppKit.
- The controller pulls work and accepts no inbound connection.
- Open Terminal is the execution environment: each job runs in an isolated sandbox from the wardcase image on the Mac. Wardcase is used as that sandbox image only, not as the controller or the interactive harness; the controller runs no job code itself.
- Open WebUI is the interactive chat front door: it can connect to an Open Terminal sandbox on the Mac, never to the factory loop or its approvals.
- A job acts through a short-lived token the factory signs, shaped like a Workload Authorization Grant assertion so that Pocket ID can take over checking it: it names the job, holds only that job's permissions, ends with the job and never enters the sandbox.
- Agents act on the board on behalf of the signed-in user for now; agent identity returns with routines.
- Routines are deferred (prod-pentest, red-pr-repair, retros and PostHog UX discovery); board hygiene is dropped.

## Direction

- Harness-neutral jobs: Claude Code and OpenCode on OpenRouter in the Open Terminal sandbox, the provider key kept on the host behind the proxy.
- The controller and routines return after the platform migration settles.

## Tried and rejected

So nothing here is tried again without a new reason.

**Core**

- An off-the-shelf factory: the popular ones are too convoluted for what is wanted here.
- The controller inside wardcase: the factory's job logic would end up in a tool that stands alone.
- A routine or automation as the controller: no board-visible job lifecycle, stop or approval; routines are workstreams.
- Its own repo now: a cross-repo release for every board change while one host consumes it.

**GitHub access**

- A personal access token on the Mac: long-lived, broad and readable by a hostile agent.
- A deploy key: can push but can't open a PR.

**Jobs**

- Pushing jobs to the Mac: the controller accepts no inbound connection.
- A server-side timer for lost jobs: a read-time sweep needs none.
- Running job code directly on the Mac host: it runs in the Open Terminal sandbox instead.
- Executing jobs in Open WebUI on the VPS: Open WebUI is interactive; code runs on the Mac in Open Terminal.

**Controller**

- A shared secret in the environment: no revoke or rotate from the phone.
- A Pocket ID client per job: the factory would need admin rights there.
- The controller as an OAuth client: it would carry a user identity and tools it must not have.
- Go bindings or cgo for Mac-native parts: hoops for what Swift does directly.
- Server-pushed updates: the server could install arbitrary code on the Mac.
- GitHub Actions as the job machine: too unstable; jobs run on a machine the owner picks.

**Job sandbox**

- A shared VM (Docker Desktop) or a process-level sandbox: weaker isolation.
- A general per-job egress allowlist: repo-defined egress is how a hostile agent gets out.
