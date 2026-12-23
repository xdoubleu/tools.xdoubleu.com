# tools.xdoubleu.com: engineering

How the platform is built, and the technical decisions behind it.

## Intent

- Reuse open source before rebuilding, and help those projects add what is missing.
- Every new feature or component starts with researching the internet for what already exists.
- An app built because the alternatives carry too much is weighed against them again when it gains a feature, and moves to one once they converge.

## Constraints

- A component is useful without this platform, has one small contract (a CLI, a Go API, a protocol or a file format), holds no app domain and never imports the monorepo. The monorepo consumes it as an outsider would.
- Each extracted component gets its own repo under `xdoubleu`, Apache-2.0; the platform stays GPL-3.0.
- Extract a large component once its contract is stable; a small helper only once it has a second consumer.
- Skills are generic: none is specific to this repo. They read repo specifics from config and live in the owner's marketplace.
- Mac-native tools are written in Swift; Go never wraps Mac-native APIs.
- Everything server-side runs on one shared VPS: a separate service has to earn its memory against an app in the one binary.
- Each CI check is defined once: one script lists the checks and when they apply, and it runs the same way locally and on CI runners. Workflows and agent configuration call it rather than repeat it.
- No backwards compatibility between this repo's own parts: change both sides at once and delete the old field or path.

## Not

- A repo or module per app: release overhead with one consumer.

## Direction

- Nothing moves out to its own repo for now: the platform, the factory and wardcase stay here.
- A wardcase SDK keeps extracting wardcase possible. The factory might later follow as a server-side client of it; there is no plan for that.
- CI may skip a check a local run already passed. How such a result is verified is open; until then CI reruns everything.
