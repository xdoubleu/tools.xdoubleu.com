# Family

Who shares data with whom.

## Intent

- A family is the only sharing concept. Every user is in exactly one family; without one, they are a family of one.
- Joining is by invitation to an existing user; an invitation is pending until accepted or declined.
- Apps that share (recipes, meal plans, shopping lists, a shared movies list) share with the whole family, never a chosen pair.

## Constraints

- One family per user, so a family of one and a single pending invite stay simple.
- Someone who leaves starts a fresh family of one; shared data stays with the family.

## Not

- Per-app sharing or a separate contacts list: each app had to reimplement it.
- Several families per user.
- Splitting data on leave.
