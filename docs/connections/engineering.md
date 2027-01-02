# Connections: engineering

A small app that keeps tokens and sends mail, and knows nothing of what apps do with them.

## Constraints

- It has no group of its own. It opens for people through the apps that need it, and for its admins through the app whose accounts serve everyone ([access](../platform/engineering.md#constraints)).
- That same list says which accounts an app may ask for and which messages it may send. What isn't listed is refused.
- The dependency goes one way: an app knows Connections, Connections knows no app. An app that can't reach it, or lacks the connection, says so and keeps the rest working.
- An app gets the token as it is now, or "not connected". It never gets what renews a token, and stores neither.
- For a person's account it checks that this person still has the app. No clear answer means no token.
- Tokens are sealed with a key that only this app has.
- For mail, an app names a person, never an address; the address is looked up in Pocket ID. A Family invite is the exception: it goes to the invited address before that person has an account. Shared mail secrets (`RESEND_API_KEY`, `EMAIL_FROM`) are unprefixed.
- Web push is not stored here: `platform/api/push` keeps each person's device subscriptions and sends with VAPID through a service worker at `/sw.js`; apps call that shared service, documented in `platform/api/push/README.md`. Alerts sends a critical alert to every subscribed device through it.
- External accounts connect by signing in at the service and return to `https://connections.xdoubleu.com/callback/<site>`. GitHub, Sentry and Steam are supported; Todoist is not.

## Tried and rejected

- Moving the tokens over from the old server: connecting again takes a few clicks, and no token changes hands.
- A separate group for the platform's accounts: only the factory uses them, so it was a second group for the same people.
- Slack messages and channel selection: dropped; notifications go to devices as web push.
