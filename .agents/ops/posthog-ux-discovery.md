# posthog-ux-discovery: this repo

- A family app with a few mostly-mobile users; the skill's thresholds fit as-is.
- Key flows, e.g. books → update progress; recipes → add to meal plan → export shopping list. Custom events are `track()` callers in `web/lib/analytics.ts`.
- Dead-click capture is enabled client-side (`web/instrumentation-client.ts`), so the project's `capture_dead_clicks` setting is not the gate; mention it when setting and events disagree.
- Slow loading: `image_slow`, `image_failed`, `screen_slow` (`web/lib/uxTiming.ts`), query `.agents/ops/posthog-ux-discovery/slow-loading.sql`. p75 limits: 3000 ms (`image_slow`), 5000 ms (`screen_slow`). Cached images are never reported.
- Completion pairs, e.g. `book_progress_dialog_opened` → `book_progress_updated`, by `source`.
- Scopes: `reading`, `games`, `recipes`, `mealplans`, `shoppinglist`, else `platform`.
- Prevention rules: `web/eslint-rules/` (`ui/*`) or a check in `web/scripts/mobile-audit.mjs`.
