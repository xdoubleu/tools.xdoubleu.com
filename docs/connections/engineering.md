# Connections: engineering

A small app that keeps tokens and passes messages on, and knows nothing of what apps do with them.

## Constraints

- It has no group of its own. It opens for people through the apps that need it, and for its admins through the app whose accounts serve everyone ([access](../platform/engineering.md#constraints)).
- That same list says which accounts an app may ask for and which messages it may send. What isn't listed is refused.
- The dependency goes one way: an app knows Connections, Connections knows no app. An app that can't reach it, or lacks the connection, says so and keeps the rest working.
- An app gets the token as it is now, or "not connected". It never gets what renews a token, and stores neither.
- For a person's account it checks that this person still has the app. No clear answer means no token.
- Tokens are sealed with a key that only this app has.
- For Slack, an app names a type of message, never a channel. For mail, it names a person, never an address.
- A channel can be chosen only where the Slack app was invited, and counts once a test message arrived there.
- In Slack, someone may choose channels only if Pocket ID says so at that moment: anyone in the workspace can open that page.
- A Slack message is tried a few times and then lost, so nothing urgent goes this way.

## Tried and rejected

- Moving the tokens over from the old server: connecting again takes a few clicks, and no token changes hands.
- A separate group for the platform's accounts: only the factory uses them, so it was a second group for the same people.
