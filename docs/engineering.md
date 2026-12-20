# tools.xdoubleu.com: engineering

How the platform is built, and the technical decisions behind it.

## Intent

- Reuse open source before rebuilding, and help those projects add what is missing.
- An app built because the alternatives carry too much is weighed against them again when it gains a feature, and moves to one once they converge.

## Constraints

- A component is useful without this platform, has one small contract (a CLI, a Go API, a protocol or a file format), holds no app domain and never imports the monorepo. The monorepo consumes it as an outsider would.
- Each extracted component gets its own repo under `xdoubleu`, Apache-2.0; the platform stays GPL-3.0.
- Extract a large component once its contract is stable; a small helper only once it has a second consumer.
- Skills are generic: none is specific to this repo. They read repo specifics from config and live in the owner's marketplace.
- Mac-native tools are written in Swift; Go never wraps Mac-native APIs.
- Everything server-side runs on one shared VPS: a separate service has to earn its memory against an app in the one binary.

## Not

- A repo or module per app: release overhead with one consumer.

## Direction

- Extract wardcase to its own repo; this repo keeps the platform, its apps and the factory.
- Agent identity (the authorization server, agent accounts, delegation, grants) once it is decoupled from the user model and the factory.
- Make this repo private once the components have their own public repos, after weighing what private loses (code scanning, Actions minutes).
