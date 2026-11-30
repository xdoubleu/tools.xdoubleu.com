# ADR-0071: Polls are voted on by share token with no account

- Status: Accepted
- Affects: `api/apps/polls/`, `proto/polls/`

## Context

A poll's point is that invitees answer without signing up.

## Decision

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

## Alternatives considered

- **Cookie-bound votes** — lost on another browser and invisible to the API.
- **Voter accounts** — defeats the purpose.

## Consequences

- Anyone with the link can vote and see all names; there is no revoking a
  token yet.
- A lost secret means the vote cannot be edited.

## Revisit when

Owners need to rotate tokens or remove votes.
