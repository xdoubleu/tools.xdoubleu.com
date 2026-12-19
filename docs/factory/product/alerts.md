# Alerts

How a firing alert becomes work.

## Intent

- The factory is the one entry point for alerts, from Prometheus, PostHog and Sentry. A firing alert queues the routine its rule names, with the alert as data for the routine.
- Only critical alerts reach Slack, as one message per job; the routine's progress threads under it.
- Each repo has its own alert webhook, so alerts only queue that repo's routines.
- Slack is only for what needs the owner: failures, lost jobs, a stalled queue, no runner online, tasks in Needs you. Everything else stays on the board.

## Constraints

- A routine must exist and be enabled in the repo for an alert to queue it.
- Alert text is never part of a prompt.

## Not

- The alert system posting to Slack itself: no message to thread under.
- A queue per alert: runs of one routine would share a branch.
