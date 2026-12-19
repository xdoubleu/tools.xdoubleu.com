# CI

How changes are checked before they merge.

## Intent

- One required check, `ci-pass`, picks its jobs by which paths changed. `make ci` runs the same set locally.
- Coverage is gated on changed lines (80%), not whole files: a one-line edit to a gappy file shouldn't fail, and an untested function shouldn't hide in a covered file. The gate is its own module, so other repos can use it.
- A factory job's head that the runner already checked in its VM skips the hosted jobs it covers; the runner's signed status is the marker.
- Builds use BuildKit's scoped cache. No workflow both writes a cache and runs on untrusted input.
- Every artifact reports its commit: containers at runtime, desktop helpers at compile time.
- An infrastructure flake is re-run, not fixed.

## Not

- Whole-file thresholds or a hosted coverage service: misleading, and outages blocked every merge.
- Hand-computed cache keys shared across jobs: they silently never hit.
