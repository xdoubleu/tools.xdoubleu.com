# Factory vision

A board where the owner and agents plan work, and a runner that does approved work unattended on the owner's Mac.

## Intent

- The owner captures intent on the board; agents refine, build, repair and monitor; the owner approves and reviews.
- Unattended work is safe by construction: the agent is assumed hostile, every approval is a person's (or an agent the person trusts), and no credential reaches the agent.
- Routines keep the repos healthy (red PRs, alerts, security, UX friction) without the owner polling for problems.
- It works for any of the owner's repos, not just this one.

## Constraints

- The board is the only place approval happens. GitHub issues are not used.
- The runner pulls work; the Mac accepts no inbound connection.

## Not

- A local app or an ADE: agent IDEs are a saturated market, and the owner prefers the board's simple UI.

## Direction

- Fold the board core (wardkeep) back into the api's factory: a second host never came, and the module boundary costs CI wiring and go.mod drift.
- Make the runner part of wardcase (`wardcase runner`): one binary and version for local use and factory jobs, with the menu bar as packaging.
- A WIP limit across In progress, In review and Testing, and a separate verifier that signs off a job's work before review.
