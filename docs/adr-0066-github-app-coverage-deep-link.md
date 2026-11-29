# ADR-0066: The factory shows GitHub App coverage and links the fix instead of storing a user token

- Status: Accepted
- Issues: T-825
- Affects: `api/internal/platform/githubapp/access.go`, `api/internal/platform/factory`, `web/components/factory/ReposClient.tsx`

## Context

Adding a repo on the board didn't give the GitHub App access to it. Jobs ran to
the end and only then reported "pushing is not set up". An installation token
can't change its own repo list: that is `PUT /user/installations/{id}/repositories/{repo}`
and needs a user token.

## Decision

- The App checks `GET /repos/{o}/{r}/installation` per repo. The repo list
  shows covered, not covered (with the installation's settings URL) or unknown.
- Run and auto pickup refuse a task on a repo known to be uncovered, with the
  reason and link on the task. Unknown (no App, GitHub failing) blocks nothing.
- Removing a repo from the board leaves the installation alone.

## Alternatives considered

- One-time user authorization of the App, stored server-side, then adding repos
  by API: a long-lived user credential for a one-click step.

## Consequences

- The owner still clicks once on GitHub per new repo.
- A pickup refusal lasts until the task's next Ready move.

## Revisit when

Adding repos becomes frequent enough that the click matters.
