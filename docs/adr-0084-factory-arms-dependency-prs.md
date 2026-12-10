# ADR-0084: The factory merges or closes dependency pull requests from the host

- Status: Accepted
- Issues: T-1272, T-1245
- Affects: `wardkeep/services` (`syncDependencies`), `wardkeep/githubapp`, `renovate.json5`

## Context

Job VMs hold no `gh` or GitHub write access ([adr-0045](adr-0045-factory-github-app.md)), so
no agent can arm auto-merge on or close a pull request. Renovate pull requests that its own
automerge skipped sat green until the owner merged them by hand.

## Decision

- **The poll settles `dependencies` PRs**, host-side through the GitHub App, on the same
  listing as [adr-0069](adr-0069-lingering-pull-requests.md). For each open same-repo PR
  labelled `dependencies` with auto-merge not armed:
  - a comment containing `factory:breaking` by the repo owner or an App (never the
    dependency bot itself) **closes** it, so a review can record "breaking" and the next
    poll acts on it;
  - else, `ci-pass` passing: it is **squash-merged**, or **armed** when GitHub refuses the
    merge yet (head behind, a review pending). A refused arm is retried next poll;
  - else it is left alone: pending or failing CI is no business of this step.
- **The App needs** `pull_requests: write` and `contents: write` (already requested by
  `InstallationToken`); reading comments uses the read token.
- **Renovate majors keep the config's rules.** `renovate.json5` stays the place that decides
  what is auto-merged; the factory only finishes what is green. Majors are not blanket
  auto-merged: an npm `overrides` major stays manual-by-config, but once green the factory
  merges it, as AGENTS.md promises for every PR. Breaking ones are closed through the marker.
- `cross-spawn` majors stay disabled in Renovate while the override forces v8 onto execa.

## Alternatives considered

- Arming from the VM with `gh`: the VM must not hold a write credential.
- Renovate `platformAutomerge` only: it is what missed these PRs.
- Closing on any "breaking" text: a stranger's comment could close a PR; only the owner or an App counts.

## Consequences

- One comment and status read per open `dependencies` PR per poll.
- A green major that nobody flagged merges without a human; flag it before CI finishes.

## Revisit when

Majors need a human gate: add a `major` label rule here and in Renovate.
