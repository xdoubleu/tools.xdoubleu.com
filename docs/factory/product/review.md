# Review

How a finished change gets from PR to production.

## Intent

- Only Renovate auto-merges, on green CI, except PRs its config holds for `owner-review`. The owner reviews and merges every other PR once CI is green. Auto-merge returns per risk tier, never per author, as the owner allows it.
- Review is a per-repo board setting. With it on, a job's PR waits in In review for the owner; with it off, green PRs auto-merge and the Ready move is the only human gate.
- Feature work adds an automated gate before the PR opens: a code review with findings applied, architecture-boundary lints and diff-scoped mutation testing. Feature work is never completed headless.
- Each job says how its result is verified: the owner tests it, the owner reads the PR, or an automatic signal the board observes. Anything user-visible is owner or review.
- A job can open a separate fix for its own sandbox (the repo's dev-shell pin only); that fix follows the same review rule.

## Constraints

- Never merge on red CI; never push to the default branch.
- Intent (docs) and code never change in the same PR.

## Not

- A per-author exception: authors can be spoofed and a routine files its own tasks.
