# Family: engineering

A small app beside Pocket ID that knows who belongs together, and nothing else.

## Constraints

- It has its own address, its own Pocket ID client and its own tables.
- It has no group of its own: it is open to the groups of the apps that need it ([access](../platform/engineering.md#constraints)). Each page shows only the visitor's own family and invites.
- It stores Pocket ID's user IDs and shows each member by their profile picture, which comes from Pocket ID and is always current. It keeps no names, since a copy goes stale, and doesn't look them up: Pocket ID can't limit that right to one family, so the app could then read everyone's account.
- An invite is kept under an email address and waits until someone signs in with that address, verified by Pocket ID. So it never tells whether an address has an account.
- Other apps get one answer from it: the family of this person, with its members. They never read its tables and never change a family.
- An app keys shared data by the family's ID, not by its members, so joining and leaving moves no data in any app.
- Everyone has a family ID from the first time an app asks, also alone, so apps have no separate case for one person.
- Apps ask for the family on each request and remember the answer for seconds, as they do for groups. If Family is down, the last answer holds for minutes; after that shared data is closed and personal data still works.

## Direction

- Built before or together with Food, the first app that shares.
- While the apps are one build, the answer comes through one Go interface. It becomes a call over the network when an app moves to its own build.
