# cloudflare/

The tunnel to the server, for the web and the VPN. The scripts run it there; `main.yml` runs them when one changes.

Everything below is set once, by hand, at Cloudflare. A key that could do it from here could also let anyone onto the VPN, and would stay in GitHub for settings that hardly ever change. So a change there goes in this file too.

`<server>` is the server's IP address.

## The tunnel

- **Networking → Tunnels**: a tunnel `server`. Its token is the GitHub secret `CLOUDFLARED_TUNNEL_TOKEN`.
- **Networking → Routes**: `<server>/32` through that tunnel. It is the server's own address, so SSH and deploys use the same one with the VPN on.
- **The same tunnel → Routes → Published application**: `*.xdoubleu.com` to `https://localhost:443`, with **Match SNI to Host** on and **No TLS Verify** off. One rule for every hostname: agentgateway terminates TLS here, signs people in and applies rights, then forwards by hostname to the internal kamal-proxy, which only picks each app's healthy container. Pocket ID (`id`) and Open WebUI (`ai`) pass through agentgateway without a gateway session; their own containers receive the Cloudflare headers through the gateway. No Cloudflare change is needed when moving from kamal-proxy to agentgateway: the tunnel still points at `https://localhost:443` and verifies the same Cloudflare Origin CA certificate. Only agentgateway publishes host port 443; kamal-proxy has no published ports.
- **Coding VM tunnel**: a second remote-managed tunnel `coding-vm`, with a **Private hostname** route `opencode.xdoubleu.internal` -> `coding-vm` (Match **Only this hostname**). Its token lives in the Mac Keychain (`coding-terminal` / `cloudflared-vm`) and is injected into the VM's `/run/coding-keys/cloudflared-vm`; it is not in GitHub or the Nix store. The VM's `dnsmasq` answers the hostname with the private non-loopback address `10.88.0.1`, where OpenCode listens on port `49374`; no public DNS record or inbound port exists.

- **DNS → Records**: `*`, a proxied CNAME to `<tunnel ID>.cfargotunnel.com`. It skips a name with any other record.

The server has no open ports (`infra/main.tf`). When the tunnel can't be repaired, open 80 and 443 in Hetzner's console and make the records a proxied A record to `<server>`.

**Internal apps, SSH and the coding VM** use private hostnames under `xdoubleu.internal`, a domain with no public DNS record; the public `*` CNAME does not cover it:

- **Networking → Routes → Tunnel hostname**: on tunnel `server`, explicit routes for `ssh.xdoubleu.internal` and each internal app hostname (for example `grafana.xdoubleu.internal`), not a wildcard; `opencode.xdoubleu.internal` stays on tunnel `coding-vm` as an exact route.
- **Private hostname resolution:** Cloudflare Gateway resolves a private hostname by asking the tunnel host's DNS resolver, and requires a non-loopback routable private address. Loopback `/etc/hosts` answers return NXDOMAIN. On the coding VM `dnsmasq` answers `10.88.0.1`; the server's tunnel host needs equivalent private, non-loopback resolution for its internal hostnames.
- **Zero Trust → Traffic policies → Firewall policies → Network**: see the rules below; internal apps still require Pocket ID sign-in at agentgateway even when the Cloudflare-account WARP identity reaches the network.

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

To check: `curl -sI` `/api/application-assets/background` and `/api/clients/<id>/logo` twice each; the second answer has `cf-cache-status: HIT`. `/` and `/authorize` answer `DYNAMIC` or `BYPASS`. Change an app's `icon.svg` and apply OpenTofu: the new icon shows on the sign-in page within 15 minutes, or at once when changed in Pocket ID's admin UI.

## Signing in

**Zero Trust → Integrations → Identity providers**

- **Pocket ID**, with `groups` under both **OIDC Scopes** (Cloudflare asks for them) and **OIDC Claims** (the rules below can use them).
- **Cloudflare**, with **Restrict to account members** on. A member of this Cloudflare account can use SSH and the coding VM, and it is the way in when Pocket ID is down; this WARP identity also reaches the internal-app network, but apps still require Pocket ID sign-in at agentgateway.

**Zero Trust → Team & Resources → Devices → Device profiles → Management → Device enrollment permissions → Manage**

- Login methods: those two, and **Apply instant authentication** off, so Cloudflare asks which one. Both identities are in this one team; one WARP identity is active per client, and a multi-organization profile is not needed.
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
| Internal apps — Pocket ID | Allow | SNI Domain `xdoubleu.internal`, port `443`, TCP | OIDC Claim of Pocket ID: `groups` = `cloudflare_one` |
| Internal apps — Cloudflare account | Allow | same traffic | Cloudflare account / `not groups=cloudflare_one` |
| SSH to the server | Allow | `net.dst.ip == <server> and net.dst.port == 22` | `not(any(identity.oidc_claims[*] == "groups=cloudflare_one"))` |
| SSH over its internal hostname | Allow | `ssh.xdoubleu.internal` port 22 | Cloudflare account only, never Pocket ID |
| Coding VM OpenCode — Cloudflare account | Allow | Destination Port `49374`, TCP | Cloudflare account / `not groups=cloudflare_one` |
| Coding VM OpenCode — block others | Block | Destination Port `49374`, TCP | Everyone |
| Nothing else on the server | Block | `net.dst.ip == <server>` | |

SSH and the coding VM are for a member of this Cloudflare account, who can change these rules anyway, and for the deploy service token (SSH only). Pocket ID group `cloudflare_one` reaches internal apps but not SSH or OpenCode. Pocket ID itself runs on the server: whoever takes it over can't get to the shell with it. SSH still asks for a key of its own, and OpenCode keeps its own pairing/password. The Cloudflare-account WARP identity can reach internal app hostnames at the network layer; agentgateway still requires Pocket ID sign-in, so Pocket ID remains the only way to use the apps and Pocket ID/VPS outages do not lock out SSH or the coding VM. Partner uses WARP with Pocket ID only.

## Devices

- The proxy is on for TCP and UDP. UDP carries the DNS lookups of private names.
- **Default profile**, split tunnels in **Include** mode. Only this goes through the VPN: `<server>/32`, `172.64.128.0/20` and `2606:4700:0cf1:4000::/64` (private hostnames), and the hosts `id.xdoubleu.com` and `<team>.cloudflareaccess.com` (signing in). Local Domain Fallback must not list `internal`, or the private hostname never reaches Gateway.
- **Profile `GitHub deploys`**, for the service token of that name: only `<server>/32`, and traffic only, without DNS, so image builds go on as without the VPN.

## The key for deploys

**Zero Trust → Access controls → Service credentials → Service tokens**: `GitHub deploys`. GitHub has it as `CLOUDFLARE_DEPLOY_CLIENT_ID` and `CLOUDFLARE_DEPLOY_CLIENT_SECRET`. It ends after a year, and then no deploy reaches the server. **Refresh** gives it another year with the same key.

## Warnings

**Alerts**, both by mail to the owner. They come from Cloudflare, so they arrive when the server is down too.

- **Tunnel Health Alert**: without the tunnel, no app answers, and SSH and deploys don't reach the server.
- **Expiring Access Service Token Alert**: a week before the key for deploys ends.
- The alert for a **leaked** service token: that key was found somewhere public. Make a new one; **Refresh** keeps the same key.
