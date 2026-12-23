# wardcase: product

A sandbox front door for any agent harness, used the same way by a person at a terminal and by factory jobs.

## Intent

- Run Claude Code or OpenCode in an isolated sandbox with one command, in its own worktree, with credentials kept on the host.
- One device setup (providers, MCP servers, plugins) serves every harness and every session.
- Stands alone: it never depends on the factory or this platform.
- It only runs sessions. A board, job queues and their state, and monitoring belong to its clients, such as the factory.

## Constraints

- The owner's interactive sessions may opt out of the sandbox; unattended work never does.

## Not

- An IDE or ADE: tools like Orca and Zed can point their agent command at wardcase instead.

## Direction

- wardcase gives any harness the conveniences Claude Code has: interactive sessions, and remote control sessions that can be watched and steered from elsewhere.
- Factory jobs are remote control sessions. The factory is a client of wardcase, which still doesn't depend on it.
- Clients drive wardcase through an SDK.
- A repo declares its environment (a flake dev shell, or a Containerfile) and wardcase builds and caches it from a binary cache, so no general release is tied to one repo's image. A golden image is opt-in, built by the repo's own CI.

## Tried and rejected

So nothing here is tried again without a new reason.

**Device config**

- A committed config per harness: duplicates wardcase's rendering and drifts.
- Signing in inside the sandbox, or static keys per server.

**Sessions**

- Forwarding permissions to the caller: nobody can answer in an unattended chat.
