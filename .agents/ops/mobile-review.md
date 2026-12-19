# mobile-review: this repo

- Standards: [engineering/web](../../docs/engineering/web.md#web-ui-standards) (mobile-first is review-only; this is the review).
- Audit: `npx playwright install chromium` once, then `cd web && npm run mobile:audit:local -- /trains /books/library`. It builds `web/dist` if stale, runs the api on its own `mobile_audit` database (Postgres from `docker-compose up -d` in `api/`) and signs in as an admin; pages show empty states unless you seed `mobile_audit` rows. Against your own stack: `npm run mobile:audit -- … --base-url … --storage-state …`.
- Flags: `--expand` (open collapsed groups), `--json`, `--theme dark`, `--width`. Exits 1 on anything `broken`. `CHROMIUM_EXECUTABLE_PATH` reuses an installed Chromium. Pinch-zoom is deliberately disabled.
- Script: `web/scripts/mobile-audit.mjs`; lint rules: `web/eslint-rules/` (`ui/*`, with RuleTester cases).
- Primitives: clickable cards use `interactiveCardClass` (`web/components/ui/card.tsx`); slow taps show `CardLinkStatus`; async text is `Loading…`/`Saving…`; dark theme is `:root[data-theme='dark']`, watch `text-muted` on cards.
- A temporary mock route goes under `web/app/`.
