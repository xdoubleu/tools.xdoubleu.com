# ADR-0074: Books and games own their stats; the Today summary is platform

- Status: Accepted
- Supersedes: [ADR-0007](adr-0007-dashboard-app-owns-public-sharing.md)
- Affects: `api/apps/books`, `api/apps/games`, `api/internal/platform/home`, `web/app/{books,games}/stats`

## Context

Public dashboard share links were capability URLs published on a personal site.
They also returned more than a read-only view needs: the public RPCs reused the
internal protos, so a token holder got the owner's internal `userId`, private
tags and second-precision timestamps, and the tokens themselves were stored in
plaintext.

That public surface was the only reason for a separate `dashboard` app. What was
left of it besides sharing was the signed-in Today summary, which aggregates
seven apps, and two owner stats pages reading only `books`/`feeds` and `games`.

## Decision

- **Public sharing is gone.** No share tokens, no `global.profile_shares`, no
  `Public*DashboardService`. Sharing a stats page means sending the link that
  requires an account.
- **Stats pages belong to their app:** `web/app/books/stats` and
  `web/app/games/stats`, served by `books.v1` and `games.v1`. No redirects from
  the old `/dashboard/{reading,games}` paths.
- **The Today summary is platform:** `home.v1.HomeService` in
  `api/internal/platform/home`. It declares one port per app block and filters
  each block by the caller's app access. The adapters live in `api/cmd/api`, so
  `platform/home` imports no app package.
- The `dashboard_get_today` MCP tool is dropped with the app.

## Alternatives considered

- **Seven per-app Today RPCs** — clean, but seven new proto surfaces for one
  page.
- **Compose Today on the client from existing RPCs** — no today-meals query
  exists (`ListPlans` plus per-plan paging), and the movies "new season" flag is
  server-computed, so the page would have lost blocks.
- **Keep a `dashboard` app for the summary alone** — an app with one read RPC and
  no schema is platform's job, not an app's.

## Consequences

Adding a block to the home page is one port plus one adapter. The summary moves
whenever platform moves, and it is no longer reachable under an app's access
grant: per-block filtering inside the service is what gates it.

## Amendment: feeds

Feeds has no stats page or section tabs: per-feed item count, read rate and cadence show on each Manage feeds row, and `/feeds/stats` redirects to `/feeds?sheet=manage`. The 90-day chart is dropped.
