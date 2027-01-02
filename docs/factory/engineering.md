# Factory: engineering

How the factory and its controller are built, and the technical decisions behind it. Functional behavior is in [product](product.md).

## Constraints

- The controller is a server-side service, not part of wardcase and not a routine or automation. It polls the board and steers jobs in Open Terminal inside the coding VM on the owner's Mac.
- The controller makes outbound calls only: to the board and to the Open Terminal API. It has no public route and accepts no inbound connection. It reaches Open Terminal through the same tunnel as Open WebUI, with its own key and workspace, never through Open WebUI itself.
- Open Terminal is the execution environment: each job runs in a fresh container inside the NixOS coding VM on the owner's Mac, with the VM as the isolation boundary. The controller runs no job code itself, on the server or on the Mac host; wardcase is retired once the VM replaces its remaining job sandbox role.
- Open WebUI is the interactive chat front door: it can connect to an Open Terminal sandbox in the coding VM on the Mac, never to the factory loop or its approvals.
- A job acts through a short-lived token the factory signs, shaped like a Workload Authorization Grant assertion so that Pocket ID can take over checking it: it names the job, holds only that job's permissions, ends with the job and never enters the sandbox.
- Agents act on the board on behalf of the signed-in user for now; agent identity returns with routines.

## Direction

- Harness-neutral jobs: Claude Code and OpenCode on OpenRouter in the Open Terminal sandbox, the provider key kept on the host behind the proxy. OpenCode with cheap models is the initial runner; jobs use scoped job tokens and risky actions require fresh passkey confirmation.
- Code mode: a typed MCP client per session lets agents script bulk tool work, with the same experience in any harness.
- The controller and routines return after the platform migration settles ([product](product.md#direction)).

## Tried and rejected

So nothing here is tried again without a new reason.

**Core**

- An off-the-shelf factory: the popular ones are too convoluted for what is wanted here.
- The controller inside wardcase: the factory's job logic would end up in a tool that stands alone.
- Its own repo now: a cross-repo release for every board change while one host consumes it.

**GitHub access**

- A personal access token on the Mac: long-lived, broad and readable by a hostile agent.
- A deploy key: can push but can't open a PR.

**Jobs**

- Running job code on the VPS or the Mac host: it runs in the Open Terminal sandbox instead.
- A server-side timer for lost jobs: a read-time sweep needs none.

**Controller**

- A shared secret in the environment: no revoke or rotate from the phone.
- A Pocket ID client per job: the factory would need admin rights there.
- The controller as an OAuth client: it would carry a user identity and tools it must not have.
- A Mac-native controller: Open Terminal owns the Mac side; the controller is Go on the server.
- An unscoped host shell in Open Terminal: a compromised controller could run arbitrary code on the Mac; jobs get fresh containers inside the coding VM.
- GitHub Actions as the job machine: too unstable; jobs run on a machine the owner picks.

**Job sandbox**

- A process-level sandbox or an unscoped shared shell: weaker isolation than the dedicated coding VM.
- A shared Open Terminal workspace between interactive chats and jobs: jobs get their own sandbox and workspace.
- A general per-job egress allowlist: repo-defined egress is how a hostile agent gets out.
