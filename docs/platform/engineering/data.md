# Data

How apps store and read data.

## Intent

- Each app owns a Postgres schema. Data crosses apps through exported app methods.
- Raw SQL may name another app's schema only downstream along recipes ← mealplans ← shoppinglist, as reads and foreign keys, because the shopping export needs one joined query and plan deletes must cascade. A lint enforces the chain.
- List queries never return wide text columns; a list returns whether the text exists, and a single-row read returns the text. Every byte costs egress on every request.
- A scalar subquery must be provably single-row. A seed with fan-out rows is read through every RPC, tool and job to prove it.

## Constraints

- Upstream never names downstream; apps off the chain never name each other's schemas. A new edge needs the lint and this file changed together.

## Not

- Exported methods for every cross read: round trips or duplicated aggregation for no ownership gain.
- One shared schema: loses per-app ownership of migrations.
