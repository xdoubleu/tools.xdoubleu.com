# Vision

What tools.xdoubleu.com is for, across all units.

## Intent

- The owner's own AI-native platform: their own tools in place of scattered consumer apps, for the owner and their family, where anyone with the right grants asks an agent to add or change one.
- The data is the owner's. Its foundations are open data such as Wikidata; the apps list what is missing there so the owner can add it by hand.
- Reuse open source before rebuilding, and help those projects add what is missing.
- A proof of concept for a way of working with agents: work is refined into intent, approved, built in a sandbox, reviewed and shipped.
- What others can take are the components it is built from, each usable alone, ideally as inspiration for existing agent tools.

## Constraints

- A component is useful without this platform, has one small contract (a CLI, a Go API, a protocol or a file format), holds no app domain and never imports the monorepo. The monorepo consumes it as an outsider would.
- Each extracted component gets its own repo under `xdoubleu`, Apache-2.0; the platform stays GPL-3.0.
- Extract a large component once its contract is stable; a small helper only once it has a second consumer.
- Skills are generic: none is specific to this repo. They read repo specifics from config and live in the owner's marketplace.

## Not

- Automated or bulk edits to open data: AI may help gather sources, but maintainers never carry the load of high-volume AI contributions.

- A self-hostable platform for others: no Compose file, chart or app switch.
- A repo or module per app: release overhead with one consumer.
- Another agent IDE: that market is saturated.

## Direction

- The internet moves to everyone running their own tools that talk to each other: share with friends over ActivityPub (read this, watched that, four stars).

- Extract wardcase to its own repo; this repo keeps the platform, its apps and the factory.
- Agent identity (the authorization server, agent accounts, delegation, grants) once it is decoupled from the user model and the factory.
