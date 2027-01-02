# Connections: product

One place for the accounts at other services and for the messages apps send.

## Intent

- Someone connects an account once, sees what is connected and can disconnect it. It shows only what the visitor's own apps need.
- GitHub, Sentry and Steam are supported; a person connects their own account, such as Steam, by signing in there, never by pasting an ID or a key.
- An account that serves everyone, such as GitHub or Sentry, belongs to the app that uses it: whoever manages that app connects it.
- Disconnecting counts immediately here, and is passed on to the other service where that service allows it.
- Apps send mail through it. For a person's mail it names the person, never an address; the address comes from Pocket ID. A family invite goes to the Pocket ID email address of the existing user who is invited.
- Apps reach the owner's devices with web push through the platform's shared push service: a service worker shows the notification and opens its page, and each device opts in in the app. Urgent alerts from Alerts use the same path.

## Not

- Sending urgent alerts itself: Alerts sends them through the platform's web push path, so they don't depend on Connections being up.
- Newsletters that come in by mail: that is content, and belongs to Feeds.
- A key that one app uses for itself, such as TMDB's: it stays with that app.
- Unsubscribe links in mail: preferences are in the app.
- Todoist: skipped; Learning paths talks to Todos directly.

## Tried and rejected

- Slack messages and channel selection: dropped; the owner's notifications go to devices as web push.
