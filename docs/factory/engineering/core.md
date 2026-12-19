# Core

Where the board's rules live.

## Intent

- The board rules (columns, the Ready guard, task ids, jobs, chats) are one engine, `wardkeep`, behind store ports and an actor (person, agent or job). The api hosts it with the Postgres store, auth, GitHub, Slack and transport.
- The engine never imports the host; a lint enforces it.

## Not

- Its own repo now: a cross-repo release for every board change while one host consumes it.
