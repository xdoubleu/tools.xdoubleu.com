# Platform vision

The shared base every app stands on: identity, navigation, sharing, agents and operations.

## Intent

- One place where the owner's family signs in once and finds every app they may open.
- People and agents are both users: access is granted per app, the same way for both.
- It runs on one small server for one operator, and works offline on a phone.

## Constraints

- Identity is always on: the platform owns users, roles, app grants, family, agent accounts and the authorization server.
- Other repos of the owner join by registering with the board and monitoring, never by importing platform code. Each keeps its own sign-in.

## Not

- An app switch or per-app deploys: every app ships in one build.

## Direction

- Co-locate each app: its backend, frontend and protos in one folder, with the same kit / platform / apps tiers on both sides, so a change touches one tree and the web can't import across apps. Moves happen one app per PR, only for apps with no open task, smallest first.
