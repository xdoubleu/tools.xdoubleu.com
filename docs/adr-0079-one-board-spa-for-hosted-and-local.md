# ADR-0079: One board SPA serves the hosted app and the local Wardkeep

- Status: Reverted: standalone Wardkeep is paused (T-345) and its local-only code removed (T-1228)
- Issues: T-345, T-1079
- Affects: `web/board/`, `web/vite.board.config.ts`, `wardkeep/ui/`, `web/components/factory/FactoryClient.tsx`

## Context

[adr-0078](adr-0078-wardkeep-factory-core.md) makes the local app a second host of the board. A separate SPA for it would fork the board, and every board change would land twice.

## Decision

- **The board components stay in `web/`.** `web/board/` is a second Vite entry that renders the hosted `FactoryClient` over the same hooks and generated client; `npm run build:board` writes it to `wardkeep/ui/dist`, which `wardkeep/ui` embeds.
- **Only the transport differs.** `lib/client.ts` targets `window.__ENV__.API_URL`; the local host serves an `/env.js` with an empty value, so calls go to its own origin.
- **No local-only copies.** Hosted-only chrome is switched off by a prop (`showSections`), not forked.

## Alternatives considered

- **A separate `board` npm package** — moves the ui primitives, SWR hooks and keys with it for no gain until a third consumer exists.
- **A hand-adapted SPA in wardkeep** — the fork this ADR avoids.

## Consequences

- The built bundle is not committed; `dist/` holds a placeholder so the embed compiles.
- The local server (T-1066) must serve `ui.FS()` plus `/env.js`, `/theme-init.js` and the board RPCs.
