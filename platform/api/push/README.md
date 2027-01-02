# Web Push

Web Push notifications for the standalone apps, built on the standard Push API,
a service worker at `/sw.js`, and VAPID. The shared page frame shows an opt-in
only for apps whose `FramedApp` sets `push: true`; the control stays hidden
without JavaScript, and pages keep working server-rendered.

## Secrets (owner)

Add these repository secrets; never commit their values:

- `WEB_PUSH_VAPID_PUBLIC_KEY` — the VAPID public key (base64url, 65 bytes).
- `WEB_PUSH_VAPID_PRIVATE_KEY` — the matching VAPID private key (base64url).
- `WEB_PUSH_SUBJECT` — a contact URI starting with `mailto:` or `https://`.

Generate a pair once with a standard tool, for example
`npx web-push generate-vapid-keys`, and keep the same pair for every app that
turns push on. Set all three per app (`config/deploy.app.yml` currently passes
them to Feeds, Taste and Alerts). When all three are empty push is off; a
partial set fails startup.

On the iPhone, open the app in Safari, use Share → Add to Home Screen, then open
it from the Home Screen icon and tap "Turn on notifications". iOS 16.4+ only
delivers Web Push to Home Screen web apps, and the permission prompt requires
that tap.

## Moving parts

- `platform/web/app/sw.ts` is built into `/sw.js`: it shows pushed payloads, opens
  the notification URL on tap, runs the shared offline shell (cached visited pages
  and `/page-assets`, with `/offline.html` fallback), and clears its caches on
  `clear-offline` at sign-out.
- `platform/web/app/manifest.ts` and `platform/web/lib/appMeta.ts` serve the
  per-app manifest and home-screen tags.
- `platform/web/components/PushControl.tsx` is the hydrated opt-in: it registers
  `/sw.js`, asks for permission, subscribes and posts through
  `platform/web/app/push.ts` to this package's API. Without JavaScript it stays
  hidden.
- `platform/api/push` stores subscriptions per user and sends with VAPID.
  Feeds' daily email and problem-feed notifications and Taste's new-picks
  notification call `Service.Notify` through `push.FromContext`; Alerts sends
  critical alerts to every subscribed device with `Service.NotifyAll`. Other
  apps hook in the same way. Family's invite mail is not wired yet: Family sends
  it through Connections to an email address, before the recipient has a user
  session.
