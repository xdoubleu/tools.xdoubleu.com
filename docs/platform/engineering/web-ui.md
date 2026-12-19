# Web UI

The rules that keep every page consistent, especially on a phone.

## Intent

- The same job uses the same primitive everywhere. The generated catalogue in `web/components/ui/README.md` is the inventory; if nothing fits, add a primitive rather than styling a raw element.
- Mobile first: every control is touch-sized on phones, fields are large enough to avoid zoom, and pinch-zoom is off, which makes both mandatory.
- Only what the user changed moves: lists have a stable order, mutations patch the cache, loading reserves the final size.
- One type stack, theme tokens only, destructive actions always confirm.
- Every rule fails something when broken: ESLint's `ui/*` rules, the mobile audit, or the build. Review covers the rest.

## Constraints

- When adding a rule, say what fails when it's broken; if nothing does, build that check first.

## Not

- Documented but unchecked rules: the code drifted from them.
