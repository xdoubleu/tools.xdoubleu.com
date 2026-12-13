# ADR-0080: Remote control is a relay mounted in the api, holding no board

- Status: Reverted: standalone Wardkeep is paused (T-345) and its local-only code removed (T-1228)
- Issues: T-345, T-1065
- Affects: `wardkeep/relay/`, `wardkeep/local/tunnel.go`, `api/internal/platform/factory/routes.go`

## Context

The owner wants to see and steer the local board from a phone. The local app is
authoritative and must work with the server down; the server must not become a
second board, and a move to Ready must stay a human act.

## Decision

- **A relay, not a board.** `wardkeep/relay` queues each browser request; the local app polls outbound (the long-poll of [adr-0041](adr-0041-factory-runner-pairing.md)), replays the request against its own handler and posts the answer back. No inbound connection to the Mac.
- **Mounted in the api, not its own service.** The api already owns owner login and the domain, so `Factory.Routes` mounts the relay under `/factory/relay` behind the same cookie gate; `wardkeep/relay` imports neither the api nor `kit`.
- **Pairing like a runner's.** The owner's page issues a ten-minute single-use code; the app trades it for a `wkt_` device token (SHA-256 on the server, Keychain on the Mac) through `relayCode` in the config. One paired app at a time.
- **The human mark survives only from the owner's browser.** The relay forwards `Sec-Fetch-Site: same-origin` only for a request the browser sent with no `Authorization` header; every other request goes on as `cross-site`, which the local board treats as a script that cannot mark Ready. Cookies and bearer tokens never leave the server.
- **The local app is the allowlist.** `tunnelAllowed` admits the SPA's GETs (never `/settings`) and the task procedures to read, move, edit, comment and stop a job; repo writes, chats, task creation and settings stay on the machine, whatever the server sends.
- **The SPA is the shared board.** The relay rewrites the page's absolute links and `API_URL` to its prefix; the board bundle builds with relative assets.

## Alternatives considered

- **A separate relay service** — a second deploy and a second login for no isolation the allowlist does not give.
- **Persisting pairings in Postgres** — a migration for one row; deferred.
- **An inbound tunnel (WebSocket) to the Mac** — needs the Mac reachable or a held socket; polling reuses what runners do.

## Consequences

- Pairing state is in memory: an api restart means a new code and `relayCode` change. The local app stays fully usable meanwhile; the tunnel retries and logs.
- The server is trusted to authenticate the owner; a compromised server can send `same-origin`. The allowlist bounds that to the board's task procedures.
- Requests are capped at 1 MiB, answers wait 25 seconds, and one request waits per poll.

## Revisit when

A hosted-resident board lands (T-1080), or restarts make re-pairing a chore.
