# pocket-id/

OpenTofu for Pocket ID's groups and clients, applied on merge. Who is in a group is managed in Pocket ID. Pocket ID's own settings are in `infra/runtime/pocket-id.env`; what isn't there has its default.

Groups and clients in `main.tf` are destructive: removing one from the config deletes it from Pocket ID on the next apply. Clients that exist in Pocket ID but aren't in `main.tf` are reported as a warning and left untouched.

## Clients made by hand

Three clients are made once by hand, signed in as an admin:

| Client | Client ID | Name | Why by hand |
|---|---|---|---|
| OpenTofu | `opentofu` | `OpenTofu` | Signs in to apply this folder; it has to exist before the first apply. |
| Connections | `connections-api` | `Connections API` | Reads people for Connections. |
| Gateway | `gateway-api` | `Gateway API` | Reads people and sessions for the gateway's sidecar. |

These and only these: the Pocket ID provider can make ordinary OAuth clients, groups and custom APIs, but it can't grant a client access to Pocket ID's own admin API. Pocket ID only lets an admin change a client with such rights, so OpenTofu can't manage them. OpenTofu allowlists the three IDs in its unlisted check (`infra/pocket-id/main.tf`).

For each one:

1. **Clients → Add client**: the name and custom client ID from the table, no callback URL and no allowed groups.
2. **API access → Add API → Pocket ID**, granted **as itself** only (not on behalf of a user):
   - `opentofu`: `groups:read`, `groups:write`, `clients:read` and `clients:write`. Nothing more: other rights would let it manage people.
   - `connections-api` and `gateway-api`: `users:read` only.
3. Give it an icon. Only an admin can change a client with rights in Pocket ID, so the apply can't add one; its log warns while `opentofu` has none.

The client IDs are code values, not secrets: `connections-api` is in `infra/config/deploy.app.yml` and `gateway-api` is in `infra/runtime/pocket-id-proxy.env` (and is the sidecar's default). Only the client secrets go in GitHub production secrets.

### OpenTofu

It has to exist before the first apply. Without it the apply fails and changes nothing. Its client secret isn't used.

On its page, add a **federated client credential**. GitHub's token for the `production` environment is what proves the job's identity, so no key is stored:

| Field | Value |
|---|---|
| Issuer | `https://token.actions.githubusercontent.com` |
| Subject | `repo:xdoubleu/tools.xdoubleu.com:environment:production` |
| Audience | empty |
| JWKS URL | `https://token.actions.githubusercontent.com/.well-known/jwks` |
| Replay protection | on |

### Connections API

Connections signs in with `connections-api` using the OAuth client-credentials grant: it asks Pocket ID's token endpoint for a token for resource `https://id.xdoubleu.com/api` with scope `users:read`, and reads people with it. No one signs in as this client.

On its page, create a client secret and set it:

```bash
gh secret set CONNECTIONS_POCKET_ID_CLIENT_SECRET --env production
```

To rotate it, create a new client secret on the client's page, set the same GitHub secret, deploy Connections, then delete the old client secret in Pocket ID. A person lookup working after the deploy proves the new secret.

### Gateway API

agentgateway v1.8.1 can't fetch an outbound client-credentials token for `extAuthz`, so a small `pocket-id-proxy` sidecar holds the `gateway-api` client secret. It gets a `users:read` client-credentials token and adds its bearer to the gateway's admin reads of people and sessions; it forwards only `GET /api/admin/users/<id>` and `.../sessions`. The gateway still calls Pocket ID directly for bearer userinfo. The sidecar is never public; only the gateway reaches it (`infra/runtime/pocket-id-proxy.env`).

On its page, create a client secret and set it:

```bash
gh secret set GATEWAY_POCKET_ID_CLIENT_SECRET --env production
```

To rotate it, create a new client secret on the client's page, set the same GitHub secret, deploy the runtime stack (`scripts/kamal/deploy_runtime.sh`), then delete the old client secret in Pocket ID. A sign-in through the gateway working after the deploy proves the new secret.

## Retiring the personal read keys

Connections and the gateway no longer use personal Pocket ID API keys. Once both run on their clients and a sign-in through the gateway and a person lookup in Connections work, delete the old keys and their GitHub production secrets:

1. **My account → API keys**: delete the old personal keys (including the one named `Gateway`).
2. Delete the secrets, and the interim client ID secret if one was set:

```bash
gh secret delete POCKET_ID_READ_KEY --env production
gh secret delete CONNECTIONS_POCKET_ID_READ_KEY --env production
gh secret delete CONNECTIONS_POCKET_ID_CLIENT_ID --env production 2>/dev/null || true
```
