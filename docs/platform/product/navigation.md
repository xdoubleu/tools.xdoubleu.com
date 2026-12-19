# Navigation

How people move between apps and find the account actions.

## Intent

- One global navigation, the same in every app, that always shows which app you are in.
- Wide screens get a sidebar: Today, then the apps the user can open, admin last.
- Phones get a bottom tab bar: Today, three pinned apps and a full launcher. The user picks the pins; until then they are fixed favourites. The bar never changes on its own, and usage is not tracked.
- One account menu holds settings, family, appearance, report a problem and sign out. Signing out first sends anything still queued offline.
- An app's own sections are tabs inside the page, never a second bar.
- Today is a platform page that summarises the apps a user can open; each app owns its own stats.

## Constraints

- A report from the app carries the route, recent routes and clicked labels and the replay link, never what was typed into fields.
- Sign-in pages and full-screen pages (the reader) render without the navigation.

## Not

- A tab bar per app: two bars compete on a phone and each app invents its own.
- Public share links to stats pages: capability URLs on a personal site that leaked more than a view needs.
