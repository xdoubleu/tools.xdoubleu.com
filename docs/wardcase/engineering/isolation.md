# Isolation

How wardcase keeps a hostile agent contained.

## Intent

- Sandboxes run on OpenShell over a free Docker engine (Colima), which provides network policy per host and binary, filesystem rules and placeholder credentials the gateway swaps for real ones. wardcase keeps the harness layer: adapters, overflow, worktrees, config and MCP on the host.
- Everything else leaves through wardcase's egress proxy on fixed, read-only routes: model providers, dependency registries, the Nix cache and GitHub source tarballs for flake inputs, and the vulnerability database.
- The request never picks its destination; any other path is refused.

## Constraints

- Only software free for commercial use; no Docker Desktop.
- Sandboxes get their own disk with no host mounts.

## Not

- wardcase's own VM and proxy: the maintenance load this replaced.
- microsandbox: host-only filtering and pre-1.0 (the fallback).
- OpenShell's VM driver: a much slower cold start.
