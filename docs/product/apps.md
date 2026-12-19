# Apps

What individual apps do and why.

## Feeds offers a curated, ranked feed of suggestions

**Why.** The inbox is chronological and the existing "Today's top" list only learns
from read-through rates. The owner wants a short list of what is worth reading
that learns from what they open, read and dismiss, and explains itself.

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
- **Analytics.** PostHog stays client-side ([engineering/observability](../engineering/observability.md#posthog-cloud-eu-for-product-analytics--session-replay-no-consent-gate)): the web caller emits
  `feeds_item_signal` (`kind`) through `track()` next to each
  `RecordItemSignal`; the api sends no events.

**Rejected.**

- **LLM ranking** (as taste, [engineering/integrations](../engineering/integrations.md#the-taste-apps-llm-stages-run-on-openrouter-from-jobs)) — cost and latency per item for a
  list that a rate heuristic explains well enough.
- **Reusing `read_at`/`dismissed` columns as signals** — loses the opened
  event and the history once an item expires or is deleted.
- **Push notifications** — rejected by the owner as interruptive.

## Todos closes the Todoist gap in ranked slices, phone first

**Why.** Goal: todos feels close to Todoist, simple on a phone; no Obsidian. A code audit (no running
app in the sandbox, so no screenshots) found the basics present: Inbox/Today/Upcoming, projects,
labels, quick add with a live parse preview, swipe complete/tomorrow with undo, subtasks,
offline writes. The gaps are in editing, ordering and navigation.

Ranked gaps, each filed as its own task when the owner picks it:

1. Quick add as an inline-highlighted single field, with `#`/`@` autocomplete and date/priority chips.
2. Inline edit: tap the title/date/priority in the row or sheet, no Save button, autosave.
3. Overdue section on Today with a bulk "Reschedule" to today.
4. Reschedule picker (Today, Tomorrow, Next week, Pick date) from a swipe or the row menu.
5. Undo for delete, plus Done view reopen.
6. Manual reorder (drag, per-project order) instead of the fixed priority/due sort.
7. Sections within a project.
8. Search over open and done tasks, plus filters by priority and label.
9. Desktop keyboard: `q` add, `j/k` move, `x` complete, `e` edit, `?` help.
10. Denser list: priority colour on the checkbox, due date coloured, subtask and label chips.
11. Sub-subtasks, subtask to task promotion, task comments.
12. Project colours and favourites, shown in the row and the nav.

**Rejected.**

- One epic task: too large for one job.
- Restoring the old app's workspaces/policies: no Todoist concept.
