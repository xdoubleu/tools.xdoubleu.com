---
name: dependabot-triage
description: Go through every open Dependabot/code-scanning/secret-scanning alert, bump whatever has an available fix (grouped into a small number of reviewable PRs), and file a board task for whatever doesn't. Use whenever the user asks to "triage security alerts", "go through Dependabot", "check security alerts", or as part of a monitoring-sweep.
---

# Dependabot Triage

Bulk triage of Dependabot, code-scanning, and secret-scanning alerts read
through the `gh` credential route. Every alert ends fixed, dismissed, or
tracked in a task — never silently skipped.

Dismiss with `gh api -X PATCH` (a write; if the route allows none, file a task
for the owner instead). Valid reasons per type:

- `dependabot` (`/repos/{owner}/{repo}/dependabot/alerts/{n}`, body
  `{"state":"dismissed","dismissed_reason":...}`): `fix_started`|`inaccurate`|
  `no_bandwidth`|`not_used`|`tolerable_risk`
- `code_scanning` (`/repos/{owner}/{repo}/code-scanning/alerts/{n}`,
  `{"state":"dismissed","dismissed_reason":...}`): `"false positive"`|
  `"won't fix"`|`"used in tests"`
- `secret_scanning` (`/repos/{owner}/{repo}/secret-scanning/alerts/{n}`,
  `{"state":"resolved","resolution":...}`): `false_positive`|`wont_fix`|
  `revoked`|`used_in_tests`|`pattern_deleted`

## Steps

1. **Pull alerts:** `gh api "/repos/{owner}/{repo}/dependabot/alerts?state=open"`,
   `/code-scanning/alerts?state=open` and `/secret-scanning/alerts?state=open`
   for each registered repo.

2. **Dependabot** — per alert, find the module (`api/go.mod`,
   `kobo-gateway/go.mod`, `sentrytools/go.mod`, `web/package.json`), direct
   vs. transitive, and the patched version.
   - Group fixes into **few PRs** — one per Go module (`go get
     <module>@<fixed>` + `go mod tidy`, then `make test`/`make lint`), one
     for npm (`npm install <pkg>@<fixed>`, then `npm run lint`/`npm test`/`npm
     run build`). Each goes through `start-task`/`finish-task`; list the
     alert numbers it resolves in the task/PR body.
   - **One `overrides` PR per manifest.** Every `web/package.json` override
     appends to the same `overrides` map, so two in-flight override tasks
     conflict there. Batch every override bump into the one npm PR, and before
     opening a second check the board for an open override task on the same
     manifest and add to it instead; keep at most one override PR in flight
     per manifest.
   - **No upstream fix:** no workarounds. Collect into one task (via
     `refine-task`) listing each alert's URL, package and reason, created with
     `status: ready` and the `routine-found` label; leave alerts open. Dismiss as
     `tolerable_risk` only once a human accepted the risk in that task, never
     during the sweep.
   - **Breaking major bump** as the only fix → flag for a human decision.

3. **Code scanning** — read the flagged file and the rule's own semantics
   (e.g. `actions/cache-poisoning/direct-cache`); fix the actual hole via
   `start-task`/`finish-task` without breaking the legitimate mechanism the
   code implements (e.g. a cache other workflows depend on).

4. **Secret scanning** — never assume false positive:
   - Search full history: `git log -p -S <distinctive-substring>`.
   - Fixture/placeholder matching a secret regex → replace with an obviously
     fake value via a normal PR; after merge, dismiss each resolved alert as
     `false_positive`.
   - Looks real → **don't dismiss, don't treat as safe.** File a tracking
     task titled as a live credential exposure (rotation needs a human with
     provider access), with the alert URL in its body, created with `status: ready`
     and the `routine-found` label, and move on.

5. **Report** a table: alert → fixed in PR #N / dismissed (number + reason) /
   tracked in task <id> awaiting a human / open pending PR merge.

Usually run from `monitoring-sweep`'s security workstream; also standalone.
