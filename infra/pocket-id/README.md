# pocket-id/

OpenTofu for Pocket ID's groups and clients, applied on merge. Who is in a group is managed in Pocket ID.

Two things can't come from here and are made once by hand, signed in as an admin. Pocket ID's own settings are in `config/deploy.pocket-id.yml`; what isn't there has its default.

## The client OpenTofu signs in with

It has to exist before the first apply. Without it the apply fails and changes nothing.

1. **Clients → Add client**: name `OpenTofu`, custom client ID `opentofu`, no callback URL and no allowed groups. Its client secret isn't used.
2. On its page, add a **federated client credential**. GitHub's token for the `production` environment is what proves the job's identity, so no key is stored:

   | Field | Value |
   |---|---|
   | Issuer | `https://token.actions.githubusercontent.com` |
   | Subject | `repo:xdoubleu/tools.xdoubleu.com:environment:production` |
   | Audience | empty |
   | JWKS URL | `https://token.actions.githubusercontent.com/.well-known/jwks` |
   | Replay protection | on |

3. **API access → Add API → Pocket ID**, as itself: `groups:read`, `groups:write`, `clients:read` and `clients:write`. Nothing more: other rights would let it manage people.
4. Give it an icon. Only an admin can change a client with rights in Pocket ID, so OpenTofu can't do this itself; its log warns while there is none.

## The gateway's read key

The gateway asks Pocket ID with it whether someone is still signed in and in which groups they are. Pocket ID only lets a signed-in person make an API key.

1. **My account → API keys → Create API key**: name `Gateway`, an end date years away, and under **Custom** only **Users: Read**. The form starts with full access and 30 days, so change both.
2. `gh secret set POCKET_ID_READ_KEY --env production`, and paste the key.

Once it expires, nobody gets past the gateway. Pocket ID emails its owner a week before. **Rotate** then makes a new key while the old one still works for a while: repeat step 2 and deploy the gateway again.
