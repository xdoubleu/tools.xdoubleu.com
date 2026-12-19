# Runner

The Mac helper that pairs with the board and runs jobs.

## Intent

- The runner is a device, not a user: it pairs once with a single-use code (created behind a second factor) and proves itself with a revocable device token. One runner at a time.
- It ships as a signed download and updates itself only when idle; the signing key stays with the owner, so the server can't push code to the Mac.
- A menu bar icon shows its state. Stop is a persisted pause flag that never kills a running job; Quit unloads it. Settings live in the menu and the CLI, which share one config.
- A runner fault (missing image, failed sandbox start) pauses the runner, not the job.
- The Mac stays awake only while a job runs.

## Not

- A shared secret in the environment: no revoke or rotate from the phone.
- The runner as an OAuth client: it would carry a user identity and tools it must not have.
- Server-pushed updates: the server could install arbitrary code on the Mac.
