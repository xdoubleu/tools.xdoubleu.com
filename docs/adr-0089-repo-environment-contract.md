# ADR-0089: A repo declares its environment; wardcase caches it, no per-repo image required

- Status: Proposed
- Issues: T-1410
- Affects: `wardcase/Containerfile`, `wardcase/Containerfile.devshell`, `.github/workflows/build-wardcase-image.yml`, `wardcase/vm/`
- Changes: [adr-0081](adr-0081-openshell-job-sandbox.md) (where the dev shell comes from)

## Context

Each wardcase release publishes a `-tools` image with this repo's flake dev shell built into `/nix` (T-1400). That ties a general tool's release to one consumer, and gives other repos only a cold, slow setup. Tier 1, 2 and 3 runs should set up the same way for any repo.

## Decision

- **The repo declares its environment**: `flake.nix` with a dev shell, or else a Containerfile or devcontainer. That is all a repo must provide.
- **wardcase publishes one generic base image** and builds the declared environment in the sandbox.
- **Dev shells come from a Nix binary cache** the repo's CI pushes to; a sandbox pulls what its flake hash needs and builds only the rest.
- **A golden image is opt-in**: a busy repo's own CI builds it and the repo's config names it. The `-tools` build moves from wardcase's release workflow into this repo's CI.

## Alternatives considered

- **A golden image per repo, required**: image upkeep for every repo, and a stale image whenever the flake changes.
- **A persistent per-repo `/nix` volume on the runner**: works only for jobs on that runner, not for tier 1 and 2 on another machine, and the runner must manage the volumes.
- **Keep the `-tools` image in wardcase's release**: couples wardcase to this repo and blocks the repo split ([adr-0088](adr-0088-agent-tooling-consolidation.md)).

## Consequences

- A binary cache to run (Cachix or self-hosted attic), a push token in each repo's CI, and egress to it in the sandbox policy.
- A repo without Nix gets slower setup unless it opts into an image.

## Revisit when

Cache pulls are slower than a golden image for most jobs.
