# docs/

The owner's intent: what the project is for, how it should behave and the solution concepts behind it. Docs record intent, never state. Where the code exists it is the source of truth for behavior; a doc that disagrees with the code is flagged, not silently followed.

## Layout

Each unit is a functional whole that could live in its own repo, with one `docs/<unit>/vision.md` that moves with it. Detailed docs are added only when a unit needs them.

Units: [platform](platform/vision.md) · [factory](factory/vision.md) · [wardcase](wardcase/vision.md) · [books](books/vision.md) · [games](games/vision.md) · [feeds](feeds/vision.md) · [movies](movies/vision.md) · [food](food/vision.md) · [trains](trains/vision.md) · [learningpaths](learningpaths/vision.md) · [taste](taste/vision.md) · [todos](todos/vision.md) · [polls](polls/vision.md).

## Writing a vision

- Open with one line: what the unit is for and for whom.
- Sections: **Intent** (what and why), **Components** (each part's job, when it has several), **Constraints** (what must stay true), **Not** (non-goals), **Tried and rejected** (approaches tried or weighed, with the reason, so they aren't retried), **Direction** (what isn't built yet).
- Capture what and why, never an inventory of what exists: the product is the source of truth for that. Comparing the two shows what is missing and what was built unintended.
- Leave out anything an agent learns faster from the code. A reason too small for a vision is a one-line comment at its site.
- Current intent only: no dates, ticket numbers or history. Git has the history.
- Intent is written at refine time, in a docs-only PR merged before the task goes to Ready. Implementation never edits intent; a conflict found while building goes to the owner.
