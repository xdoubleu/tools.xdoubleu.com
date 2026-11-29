# ADR-0068: wardcase configures model providers and per-harness settings, each provider served at `/provider-<name>/`

- Status: Accepted
- Issues: T-907, T-980
- Affects: `wardcase/internal/ward/config.go`, `wardcase/internal/ward/providers.go`, `wardcase/internal/ward/run.go`, `wardcase/vm/egress_proxy.go`

Amends [ADR-0055](adr-0055-wardcase-harness-sandbox.md).

## Context

Each harness was wired to one fixed provider (a per-harness switch in `run.go`, a fixed proxy route each), and only OpenCode had a setting, `opencode.model`. A new provider or a harness on another one meant code.

## Decision

- `[[provider]]` (`name`, `kind` = `openai-compatible` | `anthropic`, `url`, optional `key_header`) and `[harness.<name>]` (`provider`, `model`). A provider's keychain secret has its name.
- Built-in providers `anthropic`, `openrouter`, `openai`, `gemini` and the default harness wiring (claude→anthropic, opencode→openrouter, codex→openai, gemini→gemini) reproduce the old behavior; a configured provider of the same name replaces a built-in. `opencode.model` stands for `harness.opencode.model`.
- Load validates: unknown provider, a kind the harness can't use (claude: anthropic; the others: openai-compatible), a malformed OpenCode model, and an empty one when the user's own `order` lists OpenCode (the default order must still load before a model is set).
- The proxy serves each provider the run uses at `/provider-<name>/`, adding the key as a bearer or in `key_header`; an anthropic-kind route passes the VM's subscription token through. The fixed routes stay until the adapters move over.
- `run.go` reads the secret of the harness's provider.

## Alternatives considered

- A per-harness secret name: couples the key to the harness, so two harnesses can't share a provider.
- Dropping the fixed routes now: breaks the adapters in the same change.

## Consequences

- `wardcase secret set` accepts any configured provider name.
- A custom provider's URL also overrides the matching fixed route while both exist.

## Revisit when

The adapters use `/provider-<name>/` and the fixed routes are removed.
