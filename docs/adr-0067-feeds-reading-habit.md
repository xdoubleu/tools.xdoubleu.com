# ADR-0067: Feeds reading habit starts as a dashboard "today's reads" card, pending owner approval

- Status: Proposed
- Issues: T-925
- Affects: `api/apps/feeds`, `api/apps/dashboard`

## Context

The owner's feeds pile up unread. The feeds cleanup (drop, filter, keep) and the
choice of reading feature both need the owner's approval; an unattended job
cannot get it.

## Decision

Recommended, not yet approved: a dashboard card of 3 to 5 items ranked by past
reading, with read and dismiss actions and a PostHog event per action. The
dashboard reaches feeds only through exported methods (ADR-0007).

## Alternatives considered

- Weekly digest section (ADR-0010): only reaches the owner when the mail is opened.
- Per-feed priority plus "mark older than N days as read": clears the backlog but builds no habit.

## Consequences

Nothing is built until the owner picks an option and approves the cleanup table.

## Revisit when

The owner chooses an option.
