# cloudflare/

The tunnel to the server, for the web and the VPN. The scripts run it there; `main.yml` runs them when one changes.

Everything below is set once, by hand, at Cloudflare. A key that could do it from here could also let anyone onto the VPN, and would stay in GitHub for settings that hardly ever change. So a change there goes in this file too.

`<server>` is the server's IP address.

## The tunnel

- **Networking → Tunnels**: a tunnel `server`. Its token is the GitHub secret `CLOUDFLARED_TUNNEL_TOKEN`.
- **Networking → Routes**: `<server>/32` through that tunnel. It is the server's own address, so SSH and deploys use the same one with the VPN on.
- **The same tunnel → Routes → Published application**: `*.xdoubleu.com` to `https://localhost:443`, with **Match SNI to Host** on and **No TLS Verify** off. One rule for every hostname: agentgateway terminates TLS here, signs people in and applies rights, then forwards by hostname to the internal kamal-proxy, which only picks each app's healthy container. Pocket ID (`id`), Open WebUI (`ai`) and the old tools (`tools`) pass through agentgateway without a gateway session while they are live; their own containers receive the Cloudflare headers through the gateway. No Cloudflare change is needed when moving from kamal-proxy to agentgateway: the tunnel still points at `https://localhost:443` and verifies the same Cloudflare Origin CA certificate. Only agentgateway publishes host port 443; kamal-proxy has no published ports.

- **DNS → Records**: `*` and `tools`, both a proxied CNAME to `<tunnel ID>.cfargotunnel.com`. `tools` has its own because it receives mail: `*` skips a name with any other record. The old `tools` record is removed when the legacy server is retired.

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

To check: `curl -sI` `/api/application-assets/background` and `/api/clients/<id>/logo` twice each; the second answer has `cf-cache-status: HIT`. `/` and `/authorize` answer `DYNAMIC` or `BYPASS`. Change an app's `icon.svg` and apply OpenTofu: the new icon shows on the sign-in page within 15 minutes, or at once when changed in Pocket ID's admin UI.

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

## SSH

SSH answers only over the VPN (`<server>:22` through the Cloudflare One Client / WARP) and still asks for a `deploy` SSH key. A **private hostname** (`ssh.xdoubleu.internal`) can be added without opening a public route.

### Private hostname (VPN-only)

Set once by hand in Cloudflare:

1. On the server, make the private name resolve to loopback for `cloudflared` (for example `127.0.0.1 ssh.xdoubleu.internal` in `/etc/hosts`).
2. **Networking → Tunnels → `server` → Routes → Add route → Private hostname**: `ssh.xdoubleu.internal`. This is not a public hostname and has no public DNS record.
3. **Access → Applications → Create new application → Self-hosted and private** → **Add private hostname**: `ssh.xdoubleu.internal`, port `22`; add an Allow policy for **Members of this Cloudflare account** and turn on **Authenticate with Cloudflare One Client** (so it works when Pocket ID or the gateway is down). Do not use the `cloudflare_one` Pocket ID group: your SSH rule excludes it. Do not use the **Infrastructure** application type for this: it uses Cloudflare-managed short-lived SSH certificates and needs Cloudflare's SSH CA trusted on the server.
4. In the default Cloudflare One Client profile, keep split-tunnel Include entries for `172.64.128.0/20` and `2606:4700:0cf1:4000::/64` (private names) and remove `internal` from **Local Domain Fallback** if it is listed, so Gateway resolves the private hostname. The existing Gateway network policy must allow the private hostname on port 22 (add a hostname/SNI allow rule if the IP-only rule does not match).

Devices on the VPN can then run `ssh deploy@ssh.xdoubleu.internal` with their key, including phones; no `cloudflared` proxy command is needed on the client.

### Public hostname (not VPN-only)

`ssh.xdoubleu.com` via a **Public Hostname** and Access application is a separate, non-VPN path: Cloudflare Tunnel proxies it to `localhost:22` and only the Access policy protects it. Do not add it if only the VPN may reach SSH. If wanted as an emergency path, use service type **SSH** at `localhost:22`, restrict the Access app to **Members of this Cloudflare account**, and connect with `cloudflared access ssh --hostname %h` on a Mac; browser SSH additionally needs the Cloudflare SSH CA in `TrustedUserCAKeys`, which is not configured.

### Over the VPN

1. Install the **Cloudflare One Client** (WARP) on the device, enroll in the team (the host in `CLOUDFLARE_ACCESS_CALLBACK_URL`) and sign in with the **Cloudflare account**, not Pocket ID.
2. Connect WARP with the default profile.
3. `ssh deploy@<server>` — or `ssh deploy@ssh.xdoubleu.internal` once the private hostname route exists — with an authorized key.

### iPhone

1. Install an SSH client (for example Termius or Blink Shell) and create an ed25519 key on the phone:
   - **Termius**: Keychain → New Key → Ed25519 → copy the public key.
   - **Blink**: `ssh-keygen -t ed25519 -f ~/.ssh/deploy_ed25519`, then `cat ~/.ssh/deploy_ed25519.pub`.
2. Add the public key to `deploy_ssh_public_keys` in `infra/terraform.tfvars` (or append it to `/home/deploy/.ssh/authorized_keys` on the server) and apply. `harden.sh` keeps every key listed there.
3. Install **Cloudflare One Client** (WARP) on the phone, sign in with the Cloudflare account, connect, then add a host in the SSH client: address `<server>` (or `ssh.xdoubleu.internal` once the private route exists), user `deploy`, the generated key.

## The key for deploys

**Zero Trust → Access controls → Service credentials → Service tokens**: `GitHub deploys`. GitHub has it as `CLOUDFLARE_DEPLOY_CLIENT_ID` and `CLOUDFLARE_DEPLOY_CLIENT_SECRET`. It ends after a year, and then no deploy reaches the server. **Refresh** gives it another year with the same key.

## Warnings

**Alerts**, both by mail to the owner. They come from Cloudflare, so they arrive when the server is down too.

- **Tunnel Health Alert**: without the tunnel, no app answers, and SSH and deploys don't reach the server.
- **Expiring Access Service Token Alert**: a week before the key for deploys ends.
- The alert for a **leaked** service token: that key was found somewhere public. Make a new one; **Refresh** keeps the same key.
