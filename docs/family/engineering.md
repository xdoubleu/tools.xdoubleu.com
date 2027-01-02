# Family: engineering

A small app beside Pocket ID that knows who belongs together, and nothing else. Functional behavior is in [product](product.md).

## Constraints

- It has its own address, its own Pocket ID client and its own tables.
- It has no group of its own: it is open to the groups of the apps that need it ([access](../platform/engineering.md#constraints)). Each page shows only the visitor's own family and invites.
- It stores Pocket ID's user IDs; profile pictures come from Pocket ID. The gateway forwards the signed-in person's display name with their identity; Family stores it per person and refreshes it when they visit or join. It never looks other people up in Pocket ID: that right can't be limited to one family, so the app could then read everyone's account.
- Invites follow the [product](product.md#constraints) rules: an invite is keyed by the invitee's verified Pocket ID email address, sent by mail through Connections, and waits until that person signs in with that address.
- Other apps get one answer from it: the family of this person, with its members. They never read its tables and never change a family.
- An app stores everything owned by a person, never by a family; each request checks whether the owner is in the visitor's family, so joining and leaving changes no stored data.
- Someone on their own is a family of one, so apps have no separate case for them.
- Apps ask for the family on each request and keep no answers; if Family is down, shared data is closed rather than guessing.
