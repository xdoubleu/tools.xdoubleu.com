# Auth

Sign-in for people, and the authorization server for agents and other clients.

## Intent

- Sign-in is first-party in the api: passwords, sessions with rotating refresh tokens, TOTP, passkeys and recovery codes. It is small, audited and keeps agents first-class principals.
- The api embeds its own OAuth 2.1 authorization server for MCP clients, with dynamic client registration and PKCE. It also issues OIDC ID tokens and supports confidential clients, so other self-hosted tools can use it for SSO.
- MCP clients get offline access granted server-side, since they routinely ask for no scope and would otherwise re-authenticate hourly.
- Headless routines authenticate with client credentials as a service role that sees observability tools and no user data.
- The protocol engine is a maintained fosite fork (Authelia's), so advisories and releases are trackable.

## Constraints

- Every rejected authorization request is logged; refresh-token reuse is an error, other rejections a warning.
- Sessions are revoked on password change; lockout covers MFA.

## Not

- An external identity provider: agents would be apps, not principals, and sign-in would depend on another service.
- The unmaintained upstream fosite or Hydra's in-tree copy: silent advisories and untrackable releases.
- A userinfo endpoint: ID-token claims suffice.
- Making the service role an admin: one injected prompt could escalate.
