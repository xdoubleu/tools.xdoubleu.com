# ADR-0085: A wait is an overlay on a task's column, not a column

- Status: Accepted
- Issues: T-1234 (supersedes the "Waiting is a column" half of T-949 and T-958)
- Affects: `wardkeep/services`, `wardkeep/models`, `web/lib/factory/board.ts`, `web/components/factory`

## Context

Waiting sat between Backlog and Ready. A task left its real stage to be blocked and came back at odd points, so the board no longer read as one left-to-right flow.

## Decision

- `status` is the flow stage only: Backlog, Ready, In progress, In review, Testing, Done (Needs you aside).
- A wait is a record on any task. Cards show it as a chip and stay in their column; pickup skips a task with an open wait.
- A wait that ends clears in place. A blocker dropped without shipping still sends the task to Backlog; an owner wait lifts when the owner answers an agent's question or comments on the task.
- Legacy `waiting` rows migrate to the stage they were really in. The API keeps `TASK_STATUS_WAITING` as the verb for "put this wait on the task where it stands".

## Alternatives considered

- Keep the column and add a stage field: two sources of truth for one task.
- Drop the Waiting verb from the API: breaks agents and routines that move to waiting.

## Consequences

- The "Waiting on" board filter matches any column.
- Waits belong to agents and the factory: cards show the chip read-only and the owner has no Wait / Stop waiting action. Agents set an owner wait through the API or MCP; the owner's answer or comment clears it and the task is picked up again.

## Revisit when

A wait needs to block more than one stage at once.
