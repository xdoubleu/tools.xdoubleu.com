# Family: engineering

A small app beside Pocket ID that knows who belongs together, and nothing else.

## Constraints

- It has its own address, its own Pocket ID client and its own tables.
- It has no group of its own: it is open to the groups of the apps that need it ([access](../platform/engineering.md#constraints)). Each page shows only the visitor's own family and invites.
- It stores Pocket ID's user IDs and shows each member by their profile picture, which comes from Pocket ID and is always current, and by a display name.
- The gateway forwards the signed-in person's display name from Pocket ID with their identity; Family stores it per person and refreshes it when they visit or join. It never looks other people up in Pocket ID: that right can't be limited to one family, so the app could then read everyone's account.
- An invite is kept under an email address and waits until someone signs in with that address, verified by Pocket ID. So it never tells whether an address has an account.
- Other apps get one answer from it: the family of this person, with its members. They never read its tables and never change a family.
- An app stores with everything whose it is, a person, never a family. Whether someone may use it is asked at that moment: is its owner in their family now? So joining and leaving changes no data in any app.
- Someone on their own is a family of one, so apps have no separate case for them.
- Apps ask for the family on each request and remember the answer for seconds. If Family is down, the last answer holds for minutes; after that shared data is closed and personal data still works.

## Direction

- Built before or together with Food, the first app that shares.
- An app gets the answer over the network once it runs in its own container. Until then it comes through one Go interface.
