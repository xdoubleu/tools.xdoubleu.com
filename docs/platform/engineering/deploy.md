# Deploy

How changes reach production.

## Intent

- `main` deploys on every push, without re-testing, so nothing reaches `main` except through a green PR.
- A deploy secret is declared in the three places Kamal and CI read, checked by a lint, because a mismatch fails only after merge.
- Host chores run on the host (an OS release check is a systemd timer), never as an app job with hardcoded values or SSH into the host.

## Not

- Pushing to `main` directly.
