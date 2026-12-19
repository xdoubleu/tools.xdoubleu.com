# dependabot-triage: this repo

- Manifests: `api/go.mod`, `wardkeep/go.mod`, `wardcase/go.mod`, `factory-runner/go.mod`, `kobo-gateway/go.mod`, `selfupdate/go.mod`, `web/package.json`.
- Go: `go get <module>@<fixed>` + `go mod tidy`, then the module's `make test`/`make lint`. npm: `npm install <pkg>@<fixed>`, then `npm run lint`/`npm test`/`npm run build` in `web/`.
- `web/package.json` `overrides` is the shared map: one override PR in flight.
- Usually run from monitoring-sweep's security workstream.
