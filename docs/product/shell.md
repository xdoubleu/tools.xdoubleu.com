# Shell and notifications

Navigation and the messages users get.

## One global navigation, sidebar on wide screens and a tab bar on phones

**Why.** Apps were reachable only through the home page, nothing showed which app you were in, and every page carried a Settings link and Sign out in its top bar. Each app grew its own sub-navigation.

- **One global bar, driven by the app registry** (`web/lib/apps.ts`): from `lg` a left sidebar (Today, then the apps the user can open grouped as in the registry, admin last, current app highlighted); on phones a bottom tab bar (Today, three pinned apps, Apps) with `/apps` as the full launcher and the pins chosen on the settings page (saved per user in `global.app_users.tab_pins`, returned by `GetCurrentUser`, so they ride the persisted user cache offline; the sidebar ignores them). Until the user chooses, the pins are the fixed favourites (books, feeds, meal plans); the bar never changes on its own, so a pin the user can no longer open is dropped, not replaced, and usage is not tracked; a slim top bar shows the current app name and the account menu.
- **One account menu** (sidebar foot, top-right below `lg`): account settings, family, appearance, report a problem (a sheet that files a user-report task with the route, a capped in-memory trail of routes and clicked control labels, never field values, and the PostHog replay link), sign out. Sign out flushes the offline outbox first. The footer is gone; the release hash lives on the account settings page.
- **An app's sections are in-page tabs** (`SegmentedTabs`), not a second bar.
- **Shared public dashboards and sign-in pages render without the shell**; the book reader hides the tab bar.

### Rejected

- **A tab bar per app**: two bars compete on a phone and each app invents its own.
- **Per-app navigation in the top bar**: the bar can't hold sections and the account actions on a narrow screen.

## Send the weekly digest as two emails, not one

**Why.** `WeeklyDigestJob` (every 7 days, no per-item dedup) emails an admin everything
still open. Its content spanned two unrelated domains — monitoring and feeds —
which left one combined mail neither skimmable, filterable, nor mutable per
domain.

- One email per domain. Only the **feeds** email remains: unhealthy feeds
  (`Feeds.ListUnhealthy`) and feed items (`Feeds.ListDigestItems`, own
  `open_feed_items` toggle, #1355). Unread items expire after a per-feed
  lifetime (#2799), so the item section lists the five newest unread items
  and the five closest to expiring ("last chance", within 48h) with titles
  and links, not per-feed unread counts.
- The **monitoring** email (Sentry, failing dependency PRs, security alerts,
  slow transactions) is gone: Prometheus rules alert on all four in real
  time. Feeds has no alert equivalent.
- Each email sends a **short all-clear** when its enabled sources have nothing
  to report, so a missing email means the job stopped.
- A section is omitted when its source is disabled in
  `global.notification_settings` (#1214); the email is **suppressed entirely**
  when all its sources are disabled (#1253).

- The feeds app's per-user daily email (top 5 unread items, opt-out and
  unsubscribe link; `feeds.email_preferences`) is separate: this digest is
  the admin's all-users view and stays as is.

**Rejected.**

- **One combined digest** — two audiences couldn't filter or mute separately.
- **No all-clears** — "no email" would be ambiguous with "job died".
