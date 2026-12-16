# ADR-0067: Feeds offers a curated, ranked feed of suggestions

- Status: Accepted
- Affects: `api/apps/feeds/`, `proto/feeds/`

## Context

The inbox is chronological and the existing "Today's top" list only learns
from read-through rates. The owner wants a short list of what is worth reading
that learns from what they open, read and dismiss, and explains itself.

## Decision

- **Home and only page.** The curated feed is the app's home; there is no
  inbox. One ranker serves the stream, the Today card and the morning email.
  Admin pieces (unhealthy feeds, stats, filter rules, drop suggestions) live
  on the monitoring page.
- **Suggestions only.** The curated feed ranks and explains; it never reads,
  archives or acts on an item for the user.
- **No push.** Surfaces are the stream, a Today card and one daily morning email, which
  the user can opt out of. No notifications or other channels.
- **Signals.** `feeds.item_signals` stores one row per `opened`, `read` or
  `dismissed` item (feed, first category as topic, time), written by
  `RecordItemSignal`. A dismissed signal is the only dismiss state: it hides
  the item everywhere and keeps training the ranking.
- **Heuristic score.** Per item: the smoothed share of positive (opened, read)
  against negative (dismissed) signals of its feed and of its topic, averaged,
  times a 48h half-life recency decay. No model or LLM. `ListCuratedFeed`
  returns the items with source, summary and a short "why" string.
- **Quiet expiry.** The hourly expiry job also hides unread items older than
  three days whose undecayed score is under 0.15 (feed and topic both mostly
  dismissed), unconditionally. They land in the
  restorable Expired view like any expiry.
- **MCP.** `feeds_list_curated` and `feeds_get_drop_suggestions` show agents
  what the owner sees.
- **Analytics.** PostHog stays client-side (ADR-0024): the web caller emits
  `feeds_item_signal` (`kind`) through `track()` next to each
  `RecordItemSignal`; the api sends no events.

## Alternatives considered

- **LLM ranking** (as taste, ADR-0032) — cost and latency per item for a
  list that a rate heuristic explains well enough.
- **Reusing `read_at`/`dismissed` columns as signals** — loses the opened
  event and the history once an item expires or is deleted.
- **Push notifications** — rejected by the owner as interruptive.

## Consequences

- Items get ranked from history only after some signals exist; before that
  every item scores the prior and the list is newest first.
- A topic is the first category only; items without categories use their
  feed's rate.

## Revisit when

Suggestions need more than feed and topic, or the email shows little uptake.
