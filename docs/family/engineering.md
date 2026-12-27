# Family: engineering

A small app beside Pocket ID that knows who belongs together, and nothing else.

## Constraints

- It has its own address, its own Pocket ID client and its own tables. It stores Pocket ID's user IDs; names and pictures come from Pocket ID.
- Its pages come from the server and work without JavaScript.
- Other apps get one answer from it: the family of this person, with its members. They never read its tables and never change a family.
- An app keys shared data by the family's ID, not by its members, so joining and leaving moves no data in any app.
- Everyone has a family ID from the first time an app asks, also alone, so apps have no separate case for one person.
- Apps ask for the family on each request and remember the answer for seconds, as they do for groups. If Family is down, the last answer holds for minutes; after that shared data is closed and personal data still works.

## Direction

- Built before or together with Food, the first app that shares.
- While the apps are one build, the answer comes through one Go interface. It becomes a call over the network when an app moves to its own build.
