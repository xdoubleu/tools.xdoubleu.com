# ADR-0068: wardcase configures model providers and per-harness settings, each provider served at `/provider-<name>/`

- Status: Accepted
- Issues: T-907, T-980, T-981
- Affects: `wardcase/internal/ward/config.go`, `wardcase/internal/ward/providers.go`, `wardcase/internal/ward/run.go`, `wardcase/vm/egress_proxy.go`

Amends [ADR-0055](adr-0055-wardcase-harness-sandbox.md).

## Context

Each harness was wired to one fixed provider (a per-harness switch in `run.go`, a fixed proxy route each), and only OpenCode had a setting, `opencode.model`. A new provider or a harness on another one meant code.

## Decision

- `[[provider]]` (`name`, `kind` = `openai-compatible` | `anthropic`, `url`, optional `key_header`) and `[harness.<name>]` (`provider`, `model`). A provider's keychain secret has its name.
- Built-in providers `anthropic`, `openrouter`, `openai`, `gemini` and the default harness wiring (claude→anthropic, opencode→openrouter, codex→openai, gemini→gemini) reproduce the old behavior; a configured provider of the same name replaces a built-in. `opencode.model` stands for `harness.opencode.model`.
- Load validates: unknown provider, a kind the harness can't use (claude: anthropic; the others: openai-compatible), a malformed OpenCode model, an empty one is not a load error: `HarnessProblems` lists it and only a job on that harness fails, so the MCP servers and marketplaces still load for the others.
- The proxy serves each provider the run uses at `/provider-<name>/`, adding the key as a bearer or in `key_header`; an anthropic-kind route passes the VM's subscription token through. Each harness adapter renders its config from its provider's route and the harness's model, and the fixed `/anthropic`, `/openrouter`, `/openai` and `/gemini` routes and their `EgressConfig` fields are gone.
- `run.go` reads the secret of the harness's provider.
- A usage limit names the harness's provider in words ("OpenRouter is out of credits"). Detection of the limit stays in each harness's output parser.

## Alternatives considered

- A per-harness secret name: couples the key to the harness, so two harnesses can't share a provider.

## Consequences

- `wardcase secret set` accepts any configured provider name.

## Revisit when

A provider needs more than a base URL and a key.

## Amendment 2026-12-13

Only Claude Code and OpenCode remain: the built-in providers are `anthropic` and `openrouter`, `[harness.<name>]` and `order` refuse any other name at load ("unknown harness (claude or opencode)"), and the Codex, Gemini and Hermes adapters, their image layers and the Hermes section above are gone. `[[provider]]` stays for OpenCode. Overflow between `order`'s harnesses is a headless-run feature only; a chat does not switch.
