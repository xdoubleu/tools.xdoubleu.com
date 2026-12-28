# Connections: product

One place for the accounts at other services and for the messages that apps send.

## Intent

- Someone connects an account once, sees what is connected and can disconnect it. It shows only what the visitor's own apps need.
- A person connects their own account, such as Todoist or Steam, by signing in there, never by pasting an ID or a key.
- An account that serves everyone, such as GitHub or Sentry, belongs to the app that uses it: whoever manages that app connects it.
- Disconnecting counts immediately here, and is passed on to the other service where that service allows it.
- Apps send Slack messages and mail through it. Alerts, agents and apps each have their own channel, chosen on its page or in Slack itself.

## Not

- Urgent alerts: they have to arrive when this app is down.
- Newsletters that come in by mail: that is content, and belongs to Feeds.
- A key that one app uses for itself, such as TMDB's: it stays with that app.
- Unsubscribe links in mail: preferences are in the app.
