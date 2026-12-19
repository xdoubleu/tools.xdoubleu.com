# Sharing and family

Who sees what, and how it is shared.

## One `family` concept replaces per-app sharing and standalone contacts

**Why.** Per-app owner-centric sharing and a standalone `contacts` concept overlapped;
each new app had to pick one and reimplement it.

`internal/platform/family` is **the** sharing concept (`contacts` removed in #1403).

- `global.families`/`global.family_members`: at most one family per user, each
  member with a `display_name`. No row means an **implicit family-of-one**,
  materialized by `FamilyRepository.EnsureFamily`.
- `global.family_invites` is **pending-only**; accept/decline deletes the row.
- `InviteByEmail` requires an existing user and emails off the request path (a
  send failure is logged, not returned).
- recipes/mealplans/shoppinglist key data by `family_id` via
  `repositories.FamilyRepository`.

**Rejected.**

- **Keep `contacts`** — it gated nothing.
- **Multiple families per user** — breaks the single-pending-invite and
  family-of-one invariants.
- **Un-merge data on leave** — explicitly rejected (#1349): the leaver starts a
  fresh solo family.

## A family keeps one shared movies list and taste, keyed like a user

**Why.** Movies is per user, and taste ([engineering/integrations](../engineering/integrations.md#the-taste-apps-llm-stages-run-on-openrouter-from-jobs)) never shared a profile. Two people who
watch together want one list and one taste profile for it, next to their own.

- The shared list belongs to the whole family ([product/sharing](sharing.md#one-family-concept-replaces-per-app-sharing-and-standalone-contacts)), not a chosen pair.
  Its owner key is `consumption.SharedSubject(familyID)` (`family:<uuid>`),
  stored where a user ID goes, so the solo and shared lists reuse every query,
  status, rating and watch date. A title can sit on both lists independently.
- Movies and taste RPCs take `shared`; the handler maps it to the owner key
  (`FamilyRepository.EnsureFamily`). Any family member reads and edits the list.
- The shared taste profile and picks are generated under the same key from
  movies and series only. The profile job also covers each family with a
  shared title. Shared watches never feed a solo profile, and shared picks send
  no email.
- Streaming-service flags and bonuses use per-user settings, so the shared
  list has none.

**Rejected.**

- **A pair of users** — needs a pairing concept beside families.
- **A `family_id` column** — touches every query, for the same result.
- **Sharing the solo list** — the solo list stays private.

## Polls are voted on by share token with no account

**Why.** A poll's point is that invitees answer without signing up.

- `PublicPollsService` runs without auth middleware; the poll's 256-bit random
  `share_token` alone authorizes reading and voting. Public handlers never read
  the user-context key.
- The first `CastVote` returns a `vote_secret`; only its SHA-256 is stored.
  `UpdateVote` needs the matching secret (constant-time compare), so a voter
  edits only their own vote, from whichever browser kept the secret.
- Public RPCs share one per-IP token bucket (`middleware.RateLimit`); names are
  capped at 50 characters and a poll at 200 votes.
- Owners use `PollsService` behind `AppAccess`; the share token is only shown
  to them.

**Rejected.**

- **Cookie-bound votes** — lost on another browser and invisible to the API.
- **Voter accounts** — defeats the purpose.
