# Device config

How a device and a repo tell wardcase what to use.

## Intent

- The device config names model providers, which harness uses which, MCP servers and plugin marketplaces. A provider's secret lives in the keychain under its name.
- MCP servers are signed in once on the host through the standard OAuth flow; the sandbox only sees a proxy route.
- A repo keeps only `.agents/`: its gates and board config, and an optional file narrowing the device's MCP servers and plugins to names the device has. wardcase renders each harness's native config per session; none is committed.

## Constraints

- A repo file can never define a server, URL or credential, so repo content (which an agent's PR can change) never adds an egress route.
- Headless and factory runs get only servers marked for jobs.

## Not

- A committed config per harness: duplicates wardcase's rendering and drifts.
- Signing in inside the sandbox, or static keys per server.
