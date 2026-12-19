# Auth

Sign-in, the OAuth authorization server and machine identities.

## Replace Supabase GoTrue with first-party auth in `api`

**Why.** Auth ran on Supabase GoTrue in its own Tofu-provisioned container: a network
round trip per token resolution, no recovery codes, and a session lifecycle the
repo didn't control.

Auth is first-party in `internal/platform/auth` against `api`'s own `auth` schema
(`00017_auth_schema.sql`, `00018_auth_oauth2.sql`):

- **Passwords**: bcrypt in `auth.users`; reset links via `internal/platform/mailer`
  (Resend), degrading with `ErrNotConfigured` like other mail.
- **Sessions**: HS256 JWT access tokens (`JWT_SECRET`, verified locally) plus
  opaque refresh tokens stored SHA-256-hashed in `auth.refresh_tokens` and
  **rotated on every use**, so sign-out, password change, and MFA unenroll can
  revoke a session.
- **2FA**: TOTP via `pquerna/otp`, secrets sealed with `internal/kit/crypto.Sealer`.
  `ChallengeMFA` returns a synthetic ID only to keep the two-step call shape;
  `totp.Validate` does the verification.
- **Recovery codes**: bcrypt-hashed, single-use (`auth.recovery_codes`).

The cutover was automatic: `00017` renamed a GoTrue-shaped schema (detected by
`auth.instances`) to `auth_gotrue_legacy`, a boot-time copy moved hashes and
TOTP factors, and `00019` later dropped the legacy schema. No `gotrue`
container remains (`infra/README.md`, "GoTrue is gone").

**Rejected.**

- **Stay on GoTrue** — round trips, no recovery codes, external lifecycle.
- **Manual cutover runbook** — self-detecting migration left no step to forget.

## Keep first-party sign-in and harden it

**Why.** People's sign-in was briefly moved to self-hosted Zitadel. It never ran in production, and no one was linked to it. Every option kept the MCP authorization server, agent accounts and delegation in the api. A provider would only take over passwords, TOTP, recovery codes and reset mail, which are the simpler parts. An audit found the existing code sound: bcrypt with timing-safe unknown-email checks, lockout covering MFA, TOTP replay protection, hashed single-use recovery and reset tokens, and sessions revoked on password change.

- People keep signing in through `internal/platform/auth` ([engineering/auth](auth.md#replace-supabase-gotrue-with-first-party-auth-in-api) stands).
- The Zitadel container, OIDC sign-in, Zitadel user API and import are removed. Deactivating a person stays as a first-party feature.
- The gaps found are fixed in place: passkeys, lockout in Postgres, an Origin check on cookie-authenticated writes, a 72-byte maximum and breached-password check, and bcrypt cost 12.

**Rejected.**

- **Self-hosted Zitadel**: about 512 MB, sign-in depends on another service, and its login UI has had account-takeover advisories.
- **A hosted provider (Auth0, Zitadel Cloud, WorkOS)**: agents would be apps, not principals, unless Auth0's early-access agent identities ship to free plans.

## Embed the MCP authorization server in the api, and grant `offline_access` server-side

**Why.** `/apps/mcp` needs OAuth 2.1. The authorization server was a hardcoded Supabase
Cloud URL, even though first-party auth ([engineering/auth](auth.md#replace-supabase-gotrue-with-first-party-auth-in-api)) already had every piece.

The api is **both** resource server and authorization server:
`internal/platform/identity/oauth2as` embeds the fosite protocol engine (Authelia's fork, below) with PKCE, RFC 7591 dynamic client
registration, and RFC 8414 metadata. `mcpAuthServerIssuer` is `cfg.AuthIssuer`
(default `cfg.APIURL`). The web `/oauth/consent` page drives approval.

- **`offline_access` is granted server-side** (`grantOfflineAccess`,
  `scopes.go`), not just advertised. MCP clients routinely send no `scope`;
  without the grant they get no refresh token and must re-authenticate hourly
  (#1177).
- **Every `/oauth2/*` rejection is logged** (`observe.go`), because fosite
  writes errors only to the response, never slog. A failed `refresh_token`
  grant logs at **Error only on detected reuse** (a rotated-out token replayed
  past the 30s `refreshTokenReuseGracePeriod`, matched via
  `fosite.ErrInactiveToken`), since fosite then revokes the whole token family.
  Every other 4xx — expiry, unknown token, bad PKCE, denied consent — is
  **Warn** (#1715).

**Rejected.**

- **External AS** — one needless external dependency in a self-contained flow.
- **Advertise-only `offline_access`** — what broke in #1177.

## The protocol engine is Authelia's fosite fork, `authelia.com/provider/oauth2`

**Why.** fosite is the protocol engine of the embedded AS ([engineering/auth](auth.md#embed-the-mcp-authorization-server-in-the-api-and-grant-offline_access-server-side), [engineering/auth](auth.md#the-embedded-authorization-server-also-issues-oidc-id-tokens-and-supports-confidential-clients), [engineering/auth](auth.md#headless-routines-authenticate-by-client_credentials-as-an-observability-only-service-role)); registration, discovery, JWKS and consent are our own code. As of 2026-10-25:

- The last tag is v0.49.0 (2024-12) and the last master commit is 2025-07; OpenSSF Scorecard "Maintained" is 0.
- The code moved into Hydra's `fosite/`, and Ory files advisories against Hydra's modules, so a future fix would likely not flag `github.com/ory/fosite`.
- 231 of the 955 packages in `cmd/api` exist only for fosite (deprecated jaeger exporter, logrus, pop, grpc, archived `golang/mock`).

(c), Authelia's fork: it is maintained and Renovate-trackable, drops every flagged dependency, keeps issued token strings valid, and passed both suites. Migration as shipped:

1. **Fixtures** written by v0.49.0 are captured before the swap.
2. **Swap**: the root package is aliased as `fosite`, with `NewHMACCoreStrategy(cfg, "ory_%s_")` so issued tokens stay valid.
3. **Backfill** (migration 00058): v0.49 stored claim times as RFC 3339 strings and absent claims as `null`, which the fork rejects. Unmigrated rows still introspect, but refresh and code exchange fail. The Down block restores the old shape, so a rollback runs it before the old binary starts.
4. **Compatibility test** on the backfilled fixture covers introspection, refresh rotation, PKCE exchange and reuse revocation.
5. **Monitoring**: govulncheck runs daily rather than per PR.

Fallback: (a) is a one-time bridge if the fork stalls (34 lines, no data migration).

### Options

(a) and (c) were prototyped on a scratch copy and passed the `oauth2as` suite and the OAuth/MCP tests. (c) drops `go.sum` from 1046 to 294 lines and `cmd/api` from 955 to 784 packages, and links none of the deprecated dependencies; (a) keeps them.

- **(a) Hydra's in-tree fosite** (`github.com/ory/hydra/v2/fosite`, not `internal/`). Storage and strategies become provider accessors (`AuthorizeCodeStorage()`, `CommonStrategyProvider`), and `fosite.Transactional` is required (a pass-through matches today). It is a dead end, though:
  - Hydra's calver tags are invalid for the `/v2` module path, so it pins only by pseudo-version (`v2.3.1-0.20260320110106-0b84568fffcc`), and Renovate can't follow releases.
  - v26.2.0 builds outside Hydra only because it still requires a published `ory/x` (v0.0.724). Master requires `ory/x v0.0.0-00010101000000-000000000000`, which only its own `replace => ./oryx` resolves ([go.mod](https://proxy.golang.org/github.com/ory/hydra/v2/@v/v2.3.1-0.20260729093009-4174065ffb05.mod)), so `go get …@master` fails. `ory/x` stopped tagging at v0.0.729 (2025-07-07).
  - The deprecated dependencies stay.
- **(b) Fork or vendor fosite at `a5f0b09`.** It is API-compatible: master mainly adds the RFC 8628 device flow. Replacing `ory/x` (`errorsx` in 42 files, `otelx` in 9) drops the jaeger/logrus/pop/grpc chain. But we would own ~11.8k lines of security-critical code and hand-port Hydra's fixes into its diverged API.
- **(c) A maintained library:**
  - **[Authelia's fork](https://github.com/authelia/oauth2-provider)**: 65 tags since 2024-03, v0.3.3 released 2026-09-19, Scorecard Maintained 10, required by Authelia v4.39.28. No `ory/x`, otel or grpc in its [go.mod](https://proxy.golang.org/authelia.com/provider/oauth2/@v/v0.3.3.mod). It keeps v0.49's storage and strategy shape and adds RFC 7591/7592, DPoP and mTLS. The port renames `OAuth2Provider` to `Provider`, signs through a `jwt.Strategy` whose JWKS issuer uses `OIDCKeyID`, switches to `NumericDate` claims and `BCryptClientSecret`, and stubs `ClientRegistrationManager`. It is pre-1.0 and shaped by Authelia's needs.
  - **[zitadel/oidc](https://github.com/zitadel/oidc) `op`** (v3.51.16, 2026-10-15, Scorecard Maintained 10) has PKCE, client_credentials, refresh, discovery/JWKS and device flow. Its [feature table](https://github.com/zitadel/oidc/blob/v3.51.16/README.md) has no dynamic registration. Storage is a different model (`AuthRequest` IDs, with the app owning refresh rotation and reuse detection). Opaque access tokens are encrypted `tokenID:subject` strings ([token.go](https://github.com/zitadel/oidc/blob/v3.51.16/pkg/op/token.go)). Moving to it means rewriting `oauth2as` and the consent flow, and every client re-authenticates. It also requires the archived `golang/mock`.
  - **[luikyv/go-oidc](https://github.com/luikyv/go-oidc)** (v0.25.0, 2026-07-23): OpenID-certified, Dynamic OP included, with three direct dependencies. It has a single maintainer, is v0.x, and would be a full rewrite.
- **(d) Stay on v0.49.0.** It works today, but the risk is silent: fixes and advisories land on Hydra, which neither Dependabot nor govulncheck connects to our module. The deprecated dependencies stay.

## The embedded authorization server also issues OIDC ID tokens and supports confidential clients

**Why.** The AS first served only MCP: public clients, `offline_access`, opaque tokens and dynamic registration. Self-hosted tools that want SSO need OIDC and a confidential client. A general OIDC IdP is reusable.

- **ID tokens**: fosite's `OpenIDConnectExplicitFactory`/`RefreshFactory`, RS256
  with `OAUTH_OIDC_PRIVATE_KEY` (ephemeral per boot if unset). Access tokens
  stay opaque HMAC. JWKS at `GET /oauth2/jwks`; discovery at
  `/.well-known/openid-configuration`.
- **Scopes**: `openid`, `profile`, `email` join `offline_access`. Clients get
  only scopes they're registered for, so MCP clients are unaffected.
- **Confidential clients**: `public = false` with a bcrypt `secret_hash`;
  `client_secret_basic` or `_post`. PKCE stays enforced for all clients.
- `email_verified` is hardcoded `true` (accounts are admin-provisioned).

**Rejected.**

- **Userinfo endpoint** — ID-token claims suffice; less attack surface.
- **Confidential registration via `/oauth2/register`** — needs admin-gated
  registration tokens for one client.
- **External IdP** — out of scope ([engineering/auth](auth.md#replace-supabase-gotrue-with-first-party-auth-in-api)).

## Headless routines authenticate by client_credentials as an observability-only service role

**Why.** The scheduled agent routines move to GitHub Actions (`opencode run`), which
can't do the interactive OAuth 2.1 + PKCE flow `/apps/mcp` requires. Refresh
tokens rotate ([engineering/auth](auth.md#replace-supabase-gotrue-with-first-party-auth-in-api)), so
a stored refresh token isn't an option either. The routines need the
observability tools, and they must not see user data.

- The embedded AS enables the **client_credentials** grant. fosite only honours
  it for a confidential client whose `grant_types` includes it. The one such
  client is the static `routines` client, seeded by a migration
  ([engineering/auth](auth.md#the-embedded-authorization-server-also-issues-oidc-id-tokens-and-supports-confidential-clients)): the migration
  leaves `secret_hash` NULL, and boot reconciles it from
  `OAUTH_ROUTINES_CLIENT_SECRET`. Tokens last an hour; there is no refresh
  token.
- `TokenHandler` sets the token's subject to the seeded service user
  (`machineSubject`). A client_credentials client without a mapping is refused
  with `unauthorized_client`.
- The service user has the new **`service`** role and no app access. It has no
  usable password hash, so it can't sign in, and `GetAllUsers` leaves it out.
- Observability MCP tools use `requireObservability` (admin or service).
  Everything else is unchanged and denies `service`: `requireAdmin` (access
  RPCs, admin pages), `RequireAppAccess` (app tools, learningpaths writes).
  Fosite tokens are only accepted on `/apps/mcp`.

**Rejected.**

- Static bearer token mapped to the user: bypasses the AS, never expires, and
  can't be revoked without a deploy.
- The service user as `admin`: admin also means `ListUsers`, `SetRole`, every
  app's data and admin pages, so one injected prompt could escalate.
- One client per routine with a tool allowlist: tighter, but the owner chose a
  single identity limited to observability.
