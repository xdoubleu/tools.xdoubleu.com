# ADR-0084: Renovate merges dependency pull requests; the factory lists the held ones

- Status: Accepted
- Issues: T-1272, T-1245, T-1312
- Affects: `wardkeep/services` (`syncDependencies`, `holdPullRequest`), `renovate.json5`

## Context

The factory once merged or armed green `dependencies` PRs itself. Renovate already
auto-merges (`automerge`, `platformAutomerge`), so that was redundant, and it overrode
the rules that deliberately hold a PR for the owner.

## Decision

- **Renovate decides what merges.** The factory never merges or arms a dependency PR.
- **Closing stays.** A comment containing `factory:breaking` by the repo owner or an App
  (never the dependency bot) closes an open, unarmed `dependencies` PR.
- **Held PRs go to Needs you.** A rule that holds a PR adds the `owner-review` label and a
  `prBodyNotes` line `> Held for owner review: <reason>`. For an open same-repo PR with
  that label and no linked task, the poll files a routine-found task in Needs you titled
  with the PR link and the reason. Merging moves it to Done; closing moves it to Done too.
- **Reasons live in `renovate.json5`**, beside each rule; there is no copy in Go.

## Alternatives considered

- A hard-coded reason table in Go: drifts from the rules.
- Arming from the VM with `gh`: the VM holds no write credential.

## Consequences

- A new holding rule needs the label and note, nothing else.
- A held PR with no note is listed with a generic reason.
