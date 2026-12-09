# ADR-0083: Todos closes the Todoist gap in ranked slices, phone first

- Status: Accepted
- Issues: T-1199
- Affects: `web/components/todos/`, `api/apps/todos/`

## Context

Goal: todos feels close to Todoist, simple on a phone; no Obsidian. A code audit (no running
app in the sandbox, so no screenshots) found the basics present: Inbox/Today/Upcoming, projects,
labels, quick add with a live parse preview, swipe complete/tomorrow with undo, subtasks,
offline writes. The gaps are in editing, ordering and navigation.

## Decision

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

## Alternatives considered

- One epic task: too large for one job.
- Restoring the old app's workspaces/policies: no Todoist concept.

## Consequences

Each slice is one job; 1-4 change the phone feel most. 6 and 7 need a migration and RPCs.

## Revisit when

The owner reprioritises or Todoist's flows change.
