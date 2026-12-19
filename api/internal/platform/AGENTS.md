# internal/platform/ — cross-app services

Services every app relies on: auth, accounts, family, factory, notifications, observability, MCP gating, home. A change here reaches every app → [platform docs](../../../docs/platform/vision.md).

- Platform migrations run before any app's, fatally.
- **Never import `apps/`.** Declare a port; `cmd/api` adapters implement it (see `home`, `observability`).
- Handlers follow `Deps` + `Register`.
- Auth caches resolved users for `AUTH_CACHE_TTL`: anything that changes role or app access must invalidate the cache → [auth](../../../docs/platform/engineering/auth.md).
- `family` is the one sharing model; leaving cannot un-merge family-scoped data → [family](../../../docs/platform/product/family.md).
- Shared tables live in the `global` schema (`repositories`).
