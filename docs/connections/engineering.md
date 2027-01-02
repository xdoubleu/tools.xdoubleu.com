# Connections: engineering

A small app that keeps tokens and sends mail, and knows nothing of what apps do with them. Functional behavior is in [product](product.md).

## Constraints

- It has no group of its own. It opens for people through the apps that need it, and for its admins through the app whose accounts serve everyone ([access](../platform/engineering.md#constraints)).
- That same list says which accounts an app may ask for and which messages it may send. What isn't listed is refused.
- The dependency goes one way: an app knows Connections, Connections knows no app. An app that can't reach it, or lacks the connection, says so and keeps the rest working.
- An app gets the token as it is now, or "not connected". It never gets what renews a token, and stores neither.
- For a person's account it checks that this person still has the app. No clear answer means no token.
- Tokens are sealed with a key that only this app has.
- Mail follows the [product](product.md#intent) recipient rules: this app resolves a person's Pocket ID address, with a Family invite as the only address-addressed case. Shared mail secrets (`RESEND_API_KEY`, `EMAIL_FROM`) are unprefixed.
- Web push is not stored here: `platform/api/push` keeps device subscriptions and sends with VAPID through `/sw.js` (see [product](product.md#intent)); details are in `platform/api/push/README.md`. Alerts reaches it directly.
- External accounts return from their sign-in to `https://connections.xdoubleu.com/callback/<site>`; supported services are in [product](product.md#intent).

## Tried and rejected

- Moving the tokens over from the old server: connecting again takes a few clicks, and no token changes hands.
- A separate group for the platform's accounts: only the factory uses them, so it was a second group for the same people.
