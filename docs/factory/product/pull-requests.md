# Pull requests

How the factory keeps PRs moving.

## Intent

- The factory watches every armed PR in its repos and fixes the ones that linger (conflicting, red, or blocked by another check): a task's PR gets a job on that task, a known author's PR gets red-PR repair. Others are left alone.
- A fix is tried once per head. Still lingering after that, a task goes to Needs you and anything else gets one finding.
- Auto pickup waits while a repo has a lingering PR nobody has given up on, and the board and menu bar say why.
- Renovate decides which dependency PRs merge. Rules that hold a PR for the owner give a reason, and the factory files those as Needs you.
- The board shows whether the GitHub App covers a repo and links the fix; work on an uncovered repo is refused up front.

## Not

- Webhooks for check events: a public endpoint the poll avoids.
- The factory merging dependency PRs itself: it overrode the rules that hold one for the owner.
- Storing a user token to add repos to the App: a long-lived credential for a one-click step.
