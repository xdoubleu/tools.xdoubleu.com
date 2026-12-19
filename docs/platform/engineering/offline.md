# Offline

How the web app keeps working without a connection.

## Intent

- Pages and data seen online load offline. A hand-written service worker serves pages network-first with a saved fallback, and every successful data fetch is saved in IndexedDB and served on a network error, with its age shown.
- Writes that must work offline go through a client outbox: queued in order, sent one at a time across tabs, applied optimistically to the cached data until sent. Creates take a client-generated id so replays never duplicate and offline rows can reference each other.
- Books being read are stored on the device and open offline.
- Sign-out, or another user appearing, wipes everything stored. A kill switch unregisters the worker.

## Constraints

- Last write wins; replays carry no version checks.
- A refetch never hides a pending write.
- Only a live library fetch may delete stored books.

## Not

- Background Sync: not in iOS Safari.
- Caching API responses in the worker: POST bodies can't be cache keys.
- An idempotency-key table: a cleanup job, and offline rows still couldn't reference each other.
- Conflict UI: more than one family's data needs.
