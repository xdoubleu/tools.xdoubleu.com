# Convention: a deploy secret is declared in three places that must agree

- Enforced by: `make lint/kamal-secrets` (`api/scripts/check_kamal_secrets.sh`), CI job `API Kamal Secrets Lint`
- Issues: #1390, #1404, #1405, #1468, #1504, #1507, #1509, #1517, #1520

## Rule

Every Kamal deploy secret appears in **all three** of:

1. `config/deploy.api.yml` — `env.secret:`
2. `.kamal/secrets`
3. the `Deploy api via Kamal` step's `env:` in `.github/workflows/main.yml`

A new secret also needs a `production` Environment secret; `infra/README.md`
holds the full list.

## Why

A mismatch fails only at `kamal deploy` on `main`, post-merge:
`Secret 'X' not found in .kamal/secrets`.

## Worked examples

`check_kamal_secrets.sh` cross-checks the lists. `api-lint`'s gate includes
`config_api` so a config-only PR still runs it.

## What violating it looked like

- A new deploy secret broke the `main` deploy (#1390, fixed #1404); the lint
  followed (#1405).
- A secret named differently from the variable its service reads is consistent
  in all three lists yet inert in the container (#1517).
- A service deploying a third-party image needs a `registry:` block (Kamal
  requires credentials even for public images), no tag in `image` alongside
  `--version`, and a `service` label for `validate_image`; check with `kamal
  config` (#1509).
