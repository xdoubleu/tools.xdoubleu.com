# cloudflare/

The VPN to the server. The scripts run Cloudflare's tunnel on it; `main.yml` runs them when one changes.

Everything below is set once, by hand, at Cloudflare. A key that could do it from here could also let anyone onto the VPN, and would stay in GitHub for settings that hardly ever change. So a change there goes in this file too.

`<server>` is the server's IP address.

## The tunnel

- **Networking → Tunnels**: a tunnel `server`. Its token is the GitHub secret `CLOUDFLARED_TUNNEL_TOKEN`.
- **Networking → Routes**: `<server>/32` through that tunnel. It is the server's own address, so SSH and deploys use the same one with the VPN on.

## Signing in

**Zero Trust → Integrations → Identity providers**

- **Pocket ID**, with `cloudflare_one` and `server_ssh` under **OIDC Claims**. In Pocket ID each of those groups has a custom claim of its own name with the value `member`; `pocket-id/` sets the one of `server_ssh`. Not Pocket ID's `groups`: Cloudflare only gets those when it asks for them, and that can't be set on its pages.
- **Cloudflare**, with **Restrict to account members** on. The way in when Pocket ID is down.

**Zero Trust → Team & Resources → Devices → Device profiles → Management → Device enrollment permissions → Manage**

- Login methods: those two, and **Apply instant authentication** off, so Cloudflare asks which one.
- Policies:

  | Policy | Action | Include | Require |
  |---|---|---|---|
  | Pocket ID group cloudflare_one | Allow | Login Methods: Pocket ID | OIDC Claim of Pocket ID: `cloudflare_one` = `member` |
  | GitHub deploys | Service Auth | Service Token: GitHub deploys | |
  | Members of this Cloudflare account | Allow | Login Methods: Cloudflare | |

## What the VPN lets through

**Zero Trust → Traffic policies → Firewall policies → Network**, in this order:

| Rule | Action | Traffic | Identity |
|---|---|---|---|
| SSH only for Pocket ID group server_ssh | Block | `net.dst.ip == <server> and net.dst.port == 22` | `any(identity.oidc_claims[*] == "cloudflare_one=member") and not(any(identity.oidc_claims[*] == "server_ssh=member"))` |
| SSH to the server | Allow | `net.dst.ip == <server> and net.dst.port == 22` | |
| Nothing else on the server | Block | `net.dst.ip == <server>` | |

The first one names who is kept out, because the two others who can join have no Pocket ID claims: a deploy, which is no person, and a member of the Cloudflare account, who can change these rules anyway. SSH still asks for a key of its own.

## Devices

- The proxy is on for TCP and UDP. UDP carries the DNS lookups of private names.
- **Default profile**, split tunnels in **Include** mode. Only this goes through the VPN: `<server>/32`, `172.64.128.0/20` and `2606:4700:0cf1:4000::/64` (private names), and the hosts `id.xdoubleu.com` and `<team>.cloudflareaccess.com` (signing in).
- **Profile `GitHub deploys`**, for the service token of that name: only `<server>/32`, and traffic only, without DNS, so image builds go on as without the VPN.

## The key for deploys

**Zero Trust → Access controls → Service credentials → Service tokens**: `GitHub deploys`. GitHub has it as `CLOUDFLARE_DEPLOY_CLIENT_ID` and `CLOUDFLARE_DEPLOY_CLIENT_SECRET`. It ends after a year, and then no deploy reaches the server. **Refresh** gives it another year with the same key.

## Warnings

**Alerts**, both to a webhook to the Slack channel of our urgent alerts. They come from Cloudflare, so they arrive when the server is down too.

- **Tunnel Health Alert**: without the tunnel, SSH and deploys don't reach the server.
- **Expiring Access Service Token Alert**: a week before the key for deploys ends.
