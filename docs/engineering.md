# tools.xdoubleu.com: engineering

How the platform is built, and the technical decisions behind it.

## Intent

- Reuse open source before rebuilding, and help those projects add what is missing.

## Constraints

- A component is useful without this platform, has one small contract (a CLI, a Go API, a protocol or a file format), holds no app domain and never imports the monorepo. The monorepo consumes it as an outsider would.
- Each extracted component gets its own repo under `xdoubleu`, Apache-2.0; the platform stays GPL-3.0.
- Extract a large component once its contract is stable; a small helper only once it has a second consumer.
- Skills are generic: none is specific to this repo. They read repo specifics from config and live in the owner's marketplace.
- Mac-native tools are written in Swift; Go never wraps Mac-native APIs.

## Not

- A repo or module per app: release overhead with one consumer.

## Direction

- Extract wardcase to its own repo; this repo keeps the platform, its apps and the factory.
- Agent identity (the authorization server, agent accounts, delegation, grants) once it is decoupled from the user model and the factory.
