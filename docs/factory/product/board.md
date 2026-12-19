# Board

How work flows across the board.

## Intent

- Columns are the flow stage only: Backlog, Ready, In progress, In review, Testing, Done, with Needs you aside for decisions only a person can make.
- A wait (on another task, on the owner, on a sandbox fix) is an overlay on a task in its column, never a column. Pickup skips a waiting task; a wait clears in place.
- A card says who is on it: the running job, its place in the queue, or nobody.
- A merged change moves its task to Testing; the owner checks it there and moves it to Done, unless the task declared an automatic signal the board itself observes.
- Spikes are settled by the owner during refinement and never run as jobs.

## Constraints

- A task is one job's worth of work. Slices that touch the same proto message, migration or component run in sequence.

## Not

- A Waiting column: tasks left their real stage and came back at odd points.
