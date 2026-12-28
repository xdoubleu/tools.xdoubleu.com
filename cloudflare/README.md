# cloudflare/

The tunnel to the server, for the web and the VPN. The scripts run it there; `main.yml` runs them when one changes.

Everything below is set once, by hand, at Cloudflare. A key that could do it from here could also let anyone onto the VPN, and would stay in GitHub for settings that hardly ever change. So a change there goes in this file too.

`<server>` is the server's IP address.

## The tunnel

- **Networking → Tunnels**: a tunnel `server`. Its token is the GitHub secret `CLOUDFLARED_TUNNEL_TOKEN`.
- **Networking → Routes**: `<server>/32` through that tunnel. It is the server's own address, so SSH and deploys use the same one with the VPN on.
- **The same tunnel → Routes → Published application**: `*.xdoubleu.com` to `https://localhost:443`, with **Match SNI to Host** on and **No TLS Verify** off. One rule for every app: which ones exist is in `config/`, and kamal-proxy chooses by name. So a name there is public at once; an app that isn't must not be on that proxy.
- **DNS → Records**: `*` and `tools`, both a proxied CNAME to `<tunnel ID>.cfargotunnel.com`. `tools` has its own because it receives mail: `*` skips a name with any other record.

The server has no open ports (`infra/main.tf`). When the tunnel can't be repaired, open 80 and 443 in Hetzner's console and make both records a proxied A record to `<server>`.

## Signing in

**Zero Trust → Integrations → Identity providers**

- **Pocket ID**, with `groups` under both **OIDC Scopes** (Cloudflare asks for them) and **OIDC Claims** (the rules below can use them).
- **Cloudflare**, with **Restrict to account members** on. The only way for a person to use SSH, and the way in when Pocket ID is down.

**Zero Trust → Team & Resources → Devices → Device profiles → Management → Device enrollment permissions → Manage**

- Login methods: those two, and **Apply instant authentication** off, so Cloudflare asks which one.
- Policies:

  | Policy | Action | Include | Require |
  |---|---|---|---|
  | Pocket ID group cloudflare_one | Allow | Login Methods: Pocket ID | OIDC Claim of Pocket ID: `groups` = `cloudflare_one` |
  | GitHub deploys | Service Auth | Service Token: GitHub deploys | |
  | Members of this Cloudflare account | Allow | Login Methods: Cloudflare | |

## What the VPN lets through

**Zero Trust → Traffic policies → Firewall policies → Network**, in this order:

| Rule | Action | Traffic | Identity |
|---|---|---|---|
| SSH to the server | Allow | `net.dst.ip == <server> and net.dst.port == 22` | `not(any(identity.oidc_claims[*] == "groups=cloudflare_one"))` |
| Nothing else on the server | Block | `net.dst.ip == <server>` | |

SSH is for a member of this Cloudflare account, who can change these rules anyway, and for a deploy. Neither has Pocket ID's groups, so the rule names who is kept out: they end at the second one. Pocket ID itself runs on the server: whoever takes it over can't get to SSH with it. SSH still asks for a key of its own.

## Devices

- The proxy is on for TCP and UDP. UDP carries the DNS lookups of private names.
- **Default profile**, split tunnels in **Include** mode. Only this goes through the VPN: `<server>/32`, `172.64.128.0/20` and `2606:4700:0cf1:4000::/64` (private names), and the hosts `id.xdoubleu.com` and `<team>.cloudflareaccess.com` (signing in).
- **Profile `GitHub deploys`**, for the service token of that name: only `<server>/32`, and traffic only, without DNS, so image builds go on as without the VPN.

## The key for deploys

**Zero Trust → Access controls → Service credentials → Service tokens**: `GitHub deploys`. GitHub has it as `CLOUDFLARE_DEPLOY_CLIENT_ID` and `CLOUDFLARE_DEPLOY_CLIENT_SECRET`. It ends after a year, and then no deploy reaches the server. **Refresh** gives it another year with the same key.

## Warnings

**Alerts**, both by mail to the owner. They come from Cloudflare, so they arrive when the server is down too.

- **Tunnel Health Alert**: without the tunnel, no app answers, and SSH and deploys don't reach the server.
- **Expiring Access Service Token Alert**: a week before the key for deploys ends.
- The alert for a **leaked** service token: that key was found somewhere public. Make a new one; **Refresh** keeps the same key.
