# Jobs

How approved work reaches the Mac and runs to a merged PR.

## Intent

- Jobs queue on the server; the runner pulls them over long-held requests, so the Mac takes no inbound connection and work survives it being offline.
- Unblock work (conflict and red-PR fixes, usage-limit continuations) is claimed before new work. One unfinished job per task.
- The prompt is frozen when the job is created, from the task as approved; agent comments never enter it.
- A job runs until its PR merges: the runner keeps the sandbox and resumes the same session with whatever failed (a gate, the push, CI). It stops to Needs you with a reason when it can't go on.
- Silence means lost: a job not heard from for minutes goes to Needs you, swept on reads, with no server timer.
- A usage limit pauses claims for that harness until reset and continues the job then.
- The harness and model are the Mac's choice, recorded on the job.
- Logs are polled, with secrets removed, capped and expiring.
- The runner, not the agent, runs the repo's gates after each push and reports the result as a commit status.

## Not

- Pushing jobs to the Mac: it accepts no inbound connection.
- A server-side timer for lost jobs: a read-time sweep needs none.
