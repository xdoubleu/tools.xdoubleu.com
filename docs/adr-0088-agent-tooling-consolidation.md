# ADR-0088: One factory in the api, one wardcase; no local app, no ADE

- Status: Proposed
- Issues: T-1410
- Affects: `wardkeep/`, `api/internal/platform/factory/`, `wardcase/`, `factory-runner/`, `.golangci.yml`, `scripts/ci_changes.sh`, `.github/workflows/`
- Supersedes: [adr-0078](adr-0078-wardkeep-factory-core.md)
- Changes: [adr-0056](adr-0056-components-not-a-self-hostable-platform.md) (no local Wardkeep product), [adr-0060](adr-0060-wardcase-interactive-sessions-over-acp.md) (no ADE-facing ACP command)

## Context

Four pieces chase the same goal: `wardkeep/` (board rules split out for a local app), the api's factory (the hosted board), `factory-runner/` (pairs a Mac with the board and runs jobs) and `wardcase/` (runs a harness in a sandbox). The local app and its relay were removed (T-1228, adr-0079, adr-0080), so `wardkeep/` has one consumer. Agent IDEs and ADEs are a saturated market; building another is not the goal.

## Decision

- **The factory is the api's.** `wardkeep/` folds back into `api/internal/platform/factory`; the module, its `replace`, the `factory-core` depguard rule and its CI path go.
- **wardcase is a sandbox and harness runner**, the same for every tier: tier 1 and 2 (a person runs `wardcase <harness>` locally, interactive or headless) and tier 3 (factory jobs). It is not an IDE or ADE: the ADE-facing `wardcase acp` command goes; the factory chat keeps its session API.
- **factory-runner becomes part of wardcase** (`wardcase runner`): one binary and version for local use and factory jobs. The macOS menu bar stays as its packaging.
- **Agent tooling leaves this repo** once the three steps above land: wardcase moves to its own repo; this repo keeps the platform, its apps and the factory.

## Alternatives considered

- **Keep wardkeep as an engine** for a future second host: adr-0078's trigger never came, and the boundary costs a module, CI wiring and cross-module go.mod drift (T-1339).
- **Keep factory-runner separate**: two binaries and versions around one VM, and wardcase shipped inside the runner (T-1320) only to keep them in step.
- **Split repos first**: wardkeep would cross the boundary and need a release for every board change.

## Consequences

- Board code moves packages; `wardkeep/boardmcp` handlers move with it.
- The runner merge must keep pairing, heartbeat and the menu bar working through one release, or paired Macs stop taking jobs.
- After the split, the factory consumes wardcase as a versioned dependency and its job image from wardcase's releases.

## Revisit when

A second board host with real users appears.
