# docs/

The intent behind the codebase: what was decided, and why. The code is the spec for current behavior; nothing here walks through how a subsystem works.

- **`product/`**: functional decisions, meaning what the product does and for whom.
- **`engineering/`**: solution decisions, meaning architecture, design, tooling and the rules contributors follow.

One file per area, one `##` section per decision. The heading states the decision. The section then gives **Why.** (the constraint that forced it), the decision itself, and **Rejected.** (the alternatives, one line each). When a decision changes, rewrite its section to say what holds now. Git has the history, so don't keep superseded sections. A decision that fits both folders goes where its main concern lies. Register a new area file in the root [`AGENTS.md`](../AGENTS.md).

Only record a choice that is hard to reverse and has real alternatives a future agent might otherwise undo. A business rule belongs at its code site or in a test, and feature wiring belongs in the code. Keep it short ([engineering/workflow](engineering/workflow.md#concise-docs-and-comments)). A merged change to either folder sends its task to Testing so the owner reviews the decision.
