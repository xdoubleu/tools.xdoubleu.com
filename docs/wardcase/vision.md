# wardcase vision

A sandbox front door for any agent harness, used the same way by a person at a terminal and by factory jobs.

## Intent

- Run Claude Code or OpenCode in an isolated sandbox with one command, in its own worktree, with credentials kept on the host.
- One device setup (providers, MCP servers, plugins) serves every harness and every session.
- Stands alone: it never depends on the factory or this platform.

## Constraints

- The owner's interactive sessions may opt out of the sandbox; unattended work never does.

## Not

- An IDE or ADE: tools like Orca and Zed can point their agent command at wardcase instead.

## Tried and rejected

So nothing here is tried again without a new reason.

**Isolation**

- wardcase's own VM and proxy: the maintenance load this replaced.
- microsandbox: host-only filtering and pre-1.0 (the fallback).
- OpenShell's VM driver: a much slower cold start.

**MCP**

- A host-side run-code tool: another host component, when the proxy routes already reach the sandbox.
- A new runtime for scripts: the image's Node runs TypeScript.

**Device config**

- A committed config per harness: duplicates wardcase's rendering and drifts.
- Signing in inside the sandbox, or static keys per server.

**Sessions**

- Forwarding permissions to the caller: nobody can answer in an unattended chat.

## Direction

- Its own repo, once the factory runner has moved into it.
- A repo declares its environment (a flake dev shell, or a Containerfile) and wardcase builds and caches it from a binary cache, so no general release is tied to one repo's image. A golden image is opt-in, built by the repo's own CI.
