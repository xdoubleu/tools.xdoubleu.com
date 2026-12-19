# Vision

What tools.xdoubleu.com is for, across all units.

## Intent

- The owner's own AI-native platform: the apps the owner and their family need, where anyone with the right grants asks an agent to add or change one.
- A proof of concept for a way of working with agents: work is refined into intent, approved, built in a sandbox, reviewed and shipped.
- What others can take are the components it is built from, each usable alone, ideally as inspiration for existing agent tools.

## Constraints

- A component is useful without this platform, has one small contract (a CLI, a Go API, a protocol or a file format), holds no app domain and never imports the monorepo. The monorepo consumes it as an outsider would.
- Each extracted component gets its own repo under `xdoubleu`, Apache-2.0; the platform stays GPL-3.0.
- Extract a large component once its contract is stable; a small helper only once it has a second consumer.
- Skills are generic: none is specific to this repo. They read repo specifics from config and live in the owner's marketplace.

## Not

- A self-hostable platform for others: no Compose file, chart or app switch.
- A repo or module per app: release overhead with one consumer.
- Another agent IDE: that market is saturated.

## Direction

- Extract wardcase to its own repo; this repo keeps the platform, its apps and the factory.
- Agent identity (the authorization server, agent accounts, delegation, grants) once it is decoupled from the user model and the factory.
