# cloudflare/

The tunnel to the server, for the web and the VPN. The scripts run it there; `main.yml` runs them when one changes.

Everything below is set once, by hand, at Cloudflare. A key that could do it from here could also let anyone onto the VPN, and would stay in GitHub for settings that hardly ever change. So a change there goes in this file too.

`<server>` is the server's IP address.

## The tunnel

- **Networking → Tunnels**: a tunnel `server`. Its token is the GitHub secret `CLOUDFLARED_TUNNEL_TOKEN`.
- **Networking → Routes**: `<server>/32` through that tunnel. It is the server's own address, so SSH and deploys use the same one with the VPN on.
- **The same tunnel → Routes → Published application**: `*.xdoubleu.com` to `https://localhost:443`, with **Match SNI to Host** on and **No TLS Verify** off. One rule for every hostname: what exists is in `config/`, and kamal-proxy chooses by name. So a name there is public at once; only public services may be on that proxy.

Today kamal-proxy terminates public TLS and routes app and MCP hostnames to agentgateway, while Pocket ID (`id`), Open WebUI (`ai`) and the old tools (`tools`) pass straight through to their own containers. The decided target is one public entry point: the tunnel reaches agentgateway (TLS, sign-in and rights), which forwards to an internal kamal-proxy that only picks each app's healthy container; Pocket ID, Open WebUI and the old tools keep their direct pass-throughs while they are live.

- **DNS → Records**: `*` and `tools`, both a proxied CNAME to `<tunnel ID>.cfargotunnel.com`. `tools` has its own because it receives mail: `*` skips a name with any other record. Keep `tools` while the old server still answers there; remove it when that server is retired.

The server has no open ports (`infra/main.tf`). When the tunnel can't be repaired, open 80 and 443 in Hetzner's console and make the records a proxied A record to `<server>`.

**Internal apps:** later internal apps share one tunnel route and one Zero Trust policy set by hand, so adding one is only code and config; don't add a rule per app. What is behind the VPN has no public hostname.

## Pocket ID's images

Pocket ID's sign-in page loads its background, logo, font and app icons from paths under `/api` without a file extension: Cloudflare does not cache those by default, so each one goes to the server every time.

**Rules → Cache Rules → Create rule**, both with **When incoming requests match → Custom filter expression**:

1. `id.xdoubleu.com assets`:
   `http.host eq "id.xdoubleu.com" and http.request.method eq "GET" and (starts_with(http.request.uri.path, "/_app/") or starts_with(http.request.uri.path, "/fonts/") or starts_with(http.request.uri.path, "/img/") or starts_with(http.request.uri.path, "/api/application-assets/") or (starts_with(http.request.uri.path, "/api/clients/") and ends_with(http.request.uri.path, "/logo")))`
   **Then**: **Cache eligibility → Eligible for cache**, **Edge TTL → Use cache-control header if present, bypass cache if not**. Leave the rest alone.
2. `id.xdoubleu.com everything else`, placed after it:
   `http.host eq "id.xdoubleu.com" and not (starts_with(http.request.uri.path, "/_app/") or starts_with(http.request.uri.path, "/fonts/") or starts_with(http.request.uri.path, "/img/") or starts_with(http.request.uri.path, "/api/application-assets/") or (starts_with(http.request.uri.path, "/api/clients/") and ends_with(http.request.uri.path, "/logo")))`
   **Then**: **Cache eligibility → Bypass cache**.

Cache Rules are all checked and the last match wins, so the second rule, matching only what the first does not, keeps HTML, `/authorize`, `/oidc/...` and the rest of `/api/...` uncached. Pocket ID sends `Cache-Control: public, max-age=900` on its images, so the edge answers `HIT` for 15 minutes.

The app icons Pocket ID stores come from the `?v=<hash>` addresses in `infra/pocket-id/main.tf`: a changed icon is a new address, so Pocket ID downloads it again. Pocket ID's admin UI also adds a query to a changed logo or background, which misses the edge cache at once; after OpenTofu changes an icon, the old `/api/clients/<id>/logo` can stay at the edge for up to 15 minutes.

To check: `curl -s -o /dev/null -D -` (a GET, not `-I`, which sends HEAD and does not match the rule's method condition) on `/api/application-assets/background` and `/api/clients/<id>/logo` twice each; the second answer has `cf-cache-status: HIT`. `/` and `/authorize` answer `DYNAMIC` or `BYPASS`. Change an app's `icon.svg` and apply OpenTofu: the new icon shows on the sign-in page within 15 minutes, or at once when changed in Pocket ID's admin UI.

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
