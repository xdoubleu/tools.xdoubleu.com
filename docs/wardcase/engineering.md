# wardcase: engineering

How wardcase is built, and the technical decisions behind it.

## Tried and rejected

So nothing here is tried again without a new reason.

**Isolation**

- wardcase's own VM and proxy: the maintenance load this replaced.
- microsandbox: host-only filtering and pre-1.0 (the fallback).
- OpenShell's VM driver: a much slower cold start.

**MCP**

- A host-side run-code tool: another host component, when the proxy routes already reach the sandbox.
- A new runtime for scripts: the image's Node runs TypeScript.
