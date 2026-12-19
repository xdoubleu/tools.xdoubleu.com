# MCP

How sessions reach MCP servers, and keep large results out of context.

## Intent

- The egress proxy serves each signed-in server on its own route, adding and refreshing the token; the harness config names only the proxy URL.
- Code mode: a session gets a typed client for its MCP servers, so an agent can chain calls in a script and only the script's output enters context. Writes happen inside a script run, which is the approval unit.

## Constraints

- Code mode ships only if it saves a meaningful share of context (about 30%) without losing findings.

## Not

- A host-side run-code tool: another host component, when the proxy routes already reach the sandbox.
- A new runtime for scripts: the image's Node runs TypeScript.
