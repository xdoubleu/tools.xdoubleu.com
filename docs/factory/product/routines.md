# Routines

Scheduled and event-driven agent jobs that keep repos healthy.

## Intent

- A routine is a factory job with no task, run on a schedule or an event, per repo. Enabling it on the board is the approval, for its findings too.
- The board holds what may run (enabled, schedule, grants, harness); the shared skills marketplace holds the prompt, so a repo needs no copy.
- Each run has its own agent account with board access and, where needed, observability. It can manage routines except its own.
- Missed runs coalesce: one routine runs one job at a time.
- Red-PR repair runs when CI fails, not on a schedule, and pushes fixes only to PRs of known authors.
- Routines that probe production (pentest, UX discovery) are opt-in per repo.

## Constraints

- Due routines wait for a runner; the Mac may sleep.
- Routines on a subscription harness run outside working hours.

## Not

- Cron on the Mac: the board couldn't see or stop it.
- Routine definitions in the repo: a merged PR could enable a routine or widen its grants.
- Repair filing a task instead of pushing: a red dependency PR would wait on the owner.
