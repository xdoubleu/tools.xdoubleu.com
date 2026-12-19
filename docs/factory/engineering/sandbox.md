# Job sandbox

What a job's sandbox may reach and hold.

## Intent

- Each job runs in its own fresh Linux sandbox, provided by wardcase, holding only its clone and session. The agent inside is assumed hostile.
- The host clones and pushes; the sandbox has no route to GitHub.
- Egress goes only through fixed routes: the model provider, the board's MCP with a job-scoped token, and read-only dependency registries. The prod-pentest routine alone gets narrow, rate-limited routes to production and vulnerability databases, set by the runner, never by a repo file or task.
- The toolchain comes from the repo's own flake, so a sandbox gap is fixed in the repo.

## Constraints

- Commit authors are labels, not proof: the App opens the PR.
- An agent that can read a credential can send it to that credential's own provider; placeholders swapped at the gateway narrow this.

## Not

- A shared VM (Docker Desktop) or a process-level sandbox: weaker isolation.
- A general per-job egress allowlist: repo-defined egress is how a hostile agent gets out.
