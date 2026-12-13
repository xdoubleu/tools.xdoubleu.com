# ADR-0086: Wikidata is a read-only second series source beside Hardcover

- Status: Accepted
- Issues: T-1247
- Affects: `api/apps/books/pkg/wikidata`, `api/apps/books/internal/services/wikidata_series.go`

## Context

Hardcover is the only series source and its data can't be copied elsewhere (terms, EU database right). We want to know how well Wikidata (CC0) covers series before relying on it.

## Decision

- Wikidata's series sits in `wikidata_series_*` columns next to Hardcover's `series_name`; what the user sees stays Hardcover's.
- A job refreshes books weekly: ISBN-13 batches via SPARQL (`P212` compared with hyphens stripped), then title + author label for what the ISBN missed. Series come from `P179` on the edition or its work (`P629`), ordinal from `P1545`.
- Only series items whose `P31` is a story-series class (novel series, series of creative works) count, which drops publisher's collections.
- The `books_compare_series_sources` MCP tool buckets the user's books as agree, disagree, hardcover_only, wikidata_only; hardcover_only feeds Wikidata contributions.
- Nothing is written to Wikidata, and no Hardcover data is copied into it.

## Alternatives considered

- Open Library: covered 14 of 107 and nothing Wikidata lacks; recheck later.
- Replace Hardcover: Wikidata covered ~30% of its series.
- A per-source table: one source beside the displayed one needs only columns.

## Consequences

- The `P31` allowlist is a guess to tune from the first comparison; a wrong class hides a series.
- The ISBN query scans `P212`, so it runs in small batches at one request per two seconds; SPARQL has no `maxlag`, only `Retry-After`, which the client honours.

## Revisit when

Coverage shows Wikidata could back Hardcover, or Open Library's series coverage grows.
