# Legacy factory board migration prep

Offline tooling that exports the retired `factory` schema board, lets the owner
choose which cards to keep, and normalizes them into Todos board-hook payloads
for PR #4470 (`feat/factory-board-hook`). It reads a restored database dump,
never production, and does not change the factory schema or migrations.

The contract was taken from PR #4470 at commit `2962230c6` while still open:
`POST /board-hooks/{token}/{hookId}` with a JSON envelope of `externalId`,
optional `title`, `description`, `section`, `labels`, `priority` and `comment`.
Cards are matched by `externalId`; comments are additional POSTs with the same
`externalId` and a `comment`. Limits: title 500 runes, description and comment
10000, labels 50 names of 100 runes, priority 0..4, externalId 200.

## Files

- `export.sql` — read-only SQL for a scratch Postgres copy of the old database.
  Exports every card with comments, signals, wait, linked pull requests, job
  summaries, repos and lingering pull requests as one JSON document.
- `filter_cards.py` — explicit kept-card step. `--kept-cards FILE` lists one old
  task UUID or old number (`T-123` or `123`) per line; blank lines and `#`
  comments are ignored. Unknown selectors and empty files fail.
- `normalize.py` — emits JSONL Todos board-hook payloads and an optional mapping
  report. Card fields go in the first payload; each old comment and any
  oversized description continuation is a separate `comment` payload.
- `send.py` — optional resumable sender. Dry-run by default; `--send` POSTs to
  the URL in the env var named by `--url-env` (default `TODOS_BOARD_HOOK_URL`)
  and journals each success so a re-run does not duplicate comments.
- `test_migration.py` and `fixtures/` — unit tests with a realistic export.

## Mapping

| Legacy | Todos board hook |
| --- | --- |
| task UUID | `externalId` (canonical UUID) |
| `backlog`, `ready`, `in_progress`, `in_review`, `needs_you`, `testing`, `done` | section `Backlog`, `Ready`, `In progress`, `In review`, `Needs you`, `Testing`, `Done` |
| `waiting` with wait | `pull_request` -> `In review`, `owner` -> `Needs you`, `system:waiting`/`system:job-image` -> `In progress`, other wait -> `Ready`; no wait -> `Backlog` |
| priority `p0`, `p1`, `p2` | `4`, `3`, `2` |
| labels | trimmed, case-insensitively deduped; overflow kept in description text |
| title | trimmed; over 500 runes truncated with the original title in description |
| body | description, followed by a legacy metadata block |
| comments | separate comment payloads prefixed with old actor and timestamp |
| linked PRs, signals, wait, jobs | listed with URLs/state/timestamps in the description |

Old task numbers are deliberately not imported as a Todos number; `T-<n>` is
only text in the description. Todos `completed_at` is not settable through the
hook, so old `done` cards land in the Done section but are not marked
completed. The hook has no comment author/timestamp or PR-link fields, so those
stay in the description/comment text (oversized text continues in comments).

## Owner steps

1. Restore the legacy database dump into a local scratch Postgres (never point
   these at production).
2. Export all cards:
   ```sh
   psql "$SCRATCH_DB_URL" -qAtX -v ON_ERROR_STOP=1 \
     -f scripts/factory_board_migration/export.sql \
     > factory-board-export.json
   ```
3. Create `kept-cards.txt` with the cards to keep (one old UUID or `T-<n>` per
   line), then filter:
   ```sh
   python3 scripts/factory_board_migration/filter_cards.py \
     factory-board-export.json --kept-cards kept-cards.txt \
     --out factory-board-filtered.json
   ```
4. Normalize and inspect the report:
   ```sh
   python3 scripts/factory_board_migration/normalize.py \
     factory-board-filtered.json --payloads board-payloads.jsonl \
     --report board-migration-report.json
   ```
5. Dry-run, then send once the Todos board hook is deployed:
   ```sh
   python3 scripts/factory_board_migration/send.py board-payloads.jsonl \
     --journal board-send-journal.jsonl
   TODOS_BOARD_HOOK_URL='https://.../board-hooks/<token>/<hookId>' \
     python3 scripts/factory_board_migration/send.py board-payloads.jsonl \
     --journal board-send-journal.jsonl --send
   ```
6. Check `/board` in Todos. If old done cards must be marked completed rather
   than only sitting in Done, complete them from the admin board UI (or extend
   the hook contract and re-normalize).

## Tests

```sh
python3 -m unittest discover -s scripts/factory_board_migration -p 'test_*.py' -v
```

No network or database is needed. The hook contract may change before PR #4470
merges; if it does, update the constants/validation in `normalize.py` and the
snapshot test together.
