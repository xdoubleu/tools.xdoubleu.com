# docs/

The owner's intent: what the project is for, how it should behave and the solution concepts behind it. Docs record intent, never state. Where the code exists it is the source of truth for behavior; a doc that disagrees with the code is flagged, not silently followed.

## Layout

The whole project and each unit have a `product.md`. A unit also has an `engineering.md` only when it has real technical complexity (architecture, access, data, deployment or non-trivial technical decisions); a small app keeps technical constraints in its product doc instead of a standalone engineering file. A unit is a functional whole that could live in its own repo; its folder moves with it. Detailed docs are added only when a unit needs them. Put each fact in one canonical file; link to it from elsewhere instead of repeating it.

- **product.md**: what it is for and for whom, and the product decisions (data sources, sharing, what it replaces).
- **engineering.md**: how it is built, and the technical decisions (languages, architecture, infrastructure). It points to `product.md` for functional descriptions instead of restating them.

Project: [product](product.md) · [engineering](engineering.md). Units: [platform](platform/product.md) · [family](family/product.md) · [connections](connections/product.md) · [alerts](alerts/product.md) · [factory](factory/product.md) · [books](books/product.md) · [games](games/product.md) · [feeds](feeds/product.md) · [movies](movies/product.md) · [food](food/product.md) · [trains](trains/product.md) · [learningpaths](learningpaths/product.md) · [taste](taste/product.md) · [todos](todos/product.md) · [polls](polls/product.md).

## Writing intent

- Open with one line: what the unit is for (product) or how it is built (engineering).
- Sections: **Intent** (what and why), **Components** (each part's job, when it has several), **Constraints** (what must stay true), **Not** (non-goals), **Direction** (what isn't built yet), **Tried and rejected** (approaches tried or weighed, with the reason, so they aren't retried).
- Capture what and why, never an inventory of what exists: the product is the source of truth for that. Comparing the two shows what is missing and what was built unintended.
- Leave out anything an agent learns faster from the code. A reason too small for these files is a one-line comment at its site.
- Current intent only: no dates, ticket numbers or history. Git has the history.
- Docs describe the situation we want; the board shows the path or the intermediate issues to get there. Anything settled as intent on a board card is also written here in a docs-only PR.
- Intent is written at refine time, in a docs-only PR merged before the task goes to Ready. Implementation never edits intent; a conflict found while building goes to the owner.
