# App integrations

External services apps depend on.

## The taste app's LLM stages run on OpenRouter, from jobs

**Why.** The taste app writes a readable profile from the consumption log and, next,
recommends content across domains. With one user, collaborative filtering is
out, so both stages need an LLM with broad world knowledge. Generation takes
tens of seconds, which is longer than a request may run ([engineering/architecture](architecture.md#one-request-budget-under-the-servers-writetimeout)).

- **OpenRouter as the only LLM provider**, reached through a minimal
  chat-completions client (`internal/kit/openrouter`). It asks for strict JSON
  schema answers and logs token usage and cost on every call.
- **One model, `TASTE_GENERATOR_MODEL`** (default `mistralai/mistral-medium-3-5`).
  It writes the profile, proposes candidates and gives each a 0-100 score in
  the same call. Catalog verification, not a second model, is the check on
  its picks.
- **The generator may search the web** for candidates through OpenRouter's
  `openrouter:web_search` server tool. Each generation caps it with
  `max_results`, `max_total_results` and `max_tool_calls`. The profile itself
  is written from the log alone.
- **Generation only runs in jobs:**
  - An hourly job writes profiles that are pending or were last attempted
    over 7 days ago.
  - `RefreshProfile` marks a profile pending and force-runs the job. It is
    refused within 6 hours of the last request.
  - A failed attempt counts as an attempt, so a broken model isn't retried
    every hour.
- **Cost guard:** the weekly cadence and the 6-hour refresh limit. The hard
  ceiling is the credit limit on a dedicated `OPENROUTER_API_KEY`, separate
  from the agent routines' key. There is no dollar tracking in the app.
- **Without a key** the stages are off: the job idles and the UI says so.
- **A successful run emails the user** the best of their new picks and a link,
  through `internal/platform/notifications`, unless they turned it off
  (`taste.preferences.email_new_picks`, on by default). A failed run, a run
  without picks, a missing address or an unconfigured mailer sends nothing,
  and a send failure never fails the run.

**Rejected.**

- **Direct provider APIs**: one key and client per vendor.
- **A separate judge model** scoring the candidates: an independent second
  opinion, but a second env var, call and failure path for one user.
- **Generating inside the request**: exceeds kamal-proxy's response timeout.
- **A monthly token budget enforced in the app**: more code than the key's
  credit limit for the same protection.

## Back trains with the iRail API instead of our own GTFS pipeline

**Why.** For ~105 requests in 30 days, trains held 1.9 GB of Postgres (the largest
schema), polled the realtime feed every 30 s, and peaked the api heap near
1 GB during the static import. The GTFS pipeline also had repeated feed-correlation
bugs.

`pkg/irail` replaces the GTFS import, realtime decoding and CSA router:

- `SearchStations`: iRail `stations` in nl/fr/en, cached in memory for a day.
- `SearchJourneys`: iRail `connections` (planned up to ~2 months ahead).
- `GetJourneyDetail`: iRail `vehicle` per leg. A cancelled stop on a running
  train is `skipped`; a train with every stop cancelled is `cancelled`.
- Journey break detection, re-planning, the websocket push and saved commutes
  stay. The push now polls only journeys that have not yet ended.
- Station ids are 9-digit UIC codes. Migration `00010` rewrites saved
  commutes from the `S`-prefixed GTFS ids and drops the GTFS tables.
- `journey_id` carries the iRail vehicle id, so old links stop resolving.
- The client sends a User-Agent naming the site, spaces requests under iRail's
  3 req/s limit, retries a 429 once, and caches responses for 20 s.
- `trains_get_irail_diagnostic` replaces the feed-info and realtime-trip
  tools: request/429/failure counts plus one train's raw response.

**Rejected.**

- **Keep the GTFS pipeline** — 1.9 GB of Postgres, a 30 s realtime poll and ~1 GB heap peaks for ~105 requests in 30 days.

## Wikidata is a read-only second series source beside Hardcover

**Why.** Hardcover is the only series source and its data can't be copied elsewhere (terms, EU database right). We want to know how well Wikidata (CC0) covers series before relying on it.

- Wikidata's series sits in `wikidata_series_*` columns next to Hardcover's `series_name`; what the user sees stays Hardcover's.
- A job refreshes books weekly: ISBN-13 batches via SPARQL (`P212` compared with hyphens stripped), then title + author label for what the ISBN missed. Series come from `P179` on the edition or its work (`P629`), ordinal from `P1545`.
- Only series items whose `P31` is a story-series class (novel series, series of creative works) count, which drops publisher's collections.
- The `books_compare_series_sources` MCP tool buckets the user's books as agree, disagree, hardcover_only, wikidata_only; hardcover_only feeds Wikidata contributions.
- Nothing is written to Wikidata, and no Hardcover data is copied into it.

**Rejected.**

- Open Library: covered 14 of 107 and nothing Wikidata lacks; recheck later.
- Replace Hardcover: Wikidata covered ~30% of its series.
- A per-source table: one source beside the displayed one needs only columns.
