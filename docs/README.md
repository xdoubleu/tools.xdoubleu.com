# docs/

The owner's intent: what the project is for, how it should behave and the solution concepts behind it. Docs record intent, never state. Where the code exists it is the source of truth for behavior; a doc that disagrees with the code is flagged, not silently followed.

## Layout

Each unit is a functional whole that could live in its own repo. A unit's folder moves with it.

```
docs/<unit>/
  vision.md       what the unit is for, for whom, its components, non-goals and direction
  product/        functional intent: what it does, for whom, and why
  engineering/    technical intent: solution concepts and the constraints they keep
```

Units: [platform](platform/vision.md) · [factory](factory/vision.md) · [wardcase](wardcase/vision.md) · [books](books/vision.md) · [games](games/vision.md) · [feeds](feeds/vision.md) · [movies](movies/vision.md) · [food](food/vision.md) · [trains](trains/vision.md) · [learningpaths](learningpaths/vision.md) · [taste](taste/vision.md) · [todos](todos/vision.md) · [polls](polls/vision.md).

## Writing a doc

- One concept per file, readable in a minute (about 60 lines at most). Open with one line saying what the file covers.
- Sections: **Intent** (what and why), **Constraints** (what must stay true), **Not** (rejected approaches and non-goals, one line each). `vision.md` opens with what the unit is for and whom, adds **Components** (each part's job) when it has several, and **Direction**.
- Docs capture what and why, never an inventory of what exists: the product is the source of truth for that. Comparing the two shows what is missing and what was built unintended.
- Product docs name no code: no types, tables, routes, flags or numbers from the code. Engineering docs describe concepts and may name modules, not fields.
- Leave out anything an agent learns faster from the code: field lists, flows, inventories, tuning values. A reason too small for a doc is a one-line comment at its site.
- Current intent only: no dates, ticket numbers, amendments or history. Git has the history.
- Intent is written at refine time, in a docs-only PR merged before the task goes to Ready. Implementation never edits intent; a conflict found while building goes to the owner.
