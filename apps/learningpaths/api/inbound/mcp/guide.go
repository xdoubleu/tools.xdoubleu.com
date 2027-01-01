package mcp

// Authoring guidance lives in code so every MCP client sees it at connect
// time. Keep it in lockstep with the mcp*Arg structs in mcp.go and the result
// DTOs in types.go.

const (
	// authoringGuideURI is the full guidebook's resource URI.
	authoringGuideURI  = "learningpaths://authoring-guide"
	authoringGuideMIME = "text/markdown"
)

// mcpCreatePathDescription carries the data model and confirm-before-create
// rule on the tool itself.
const mcpCreatePathDescription = "Creates a new learning path: a title, a goal " +
	"(what the learner will be able to do afterward), a freeform routine (the " +
	"recurring cadence, e.g. \"30 min every weekday morning\"), ordered modules " +
	"each with ordered items and an optional MCQ quiz, and a freeform resources " +
	"list. One quiz per module, carried on the module's terminal checkpoint " +
	"item; each quiz question has a prompt, ordered options, and a " +
	"correct_answer_index. Suggest whole books only — never a partial-book " +
	"checkpoint; link each book item via linked_book_id (owned) or " +
	"external_book (from books_search_external; added to the To Learn shelf). " +
	"Set reminder_schedules, one reminder due string per item type, matching " +
	"the routine (read daily, do on set weekdays, checkpoint weekly). " +
	"Modules, items, and resources are created in the order given and keep " +
	"that order. Always confirm the " +
	"full proposed tree with the user before calling this — it persists real " +
	"data. Mutating."

// mcpUpdatePathDescription is the description for learningpaths_update_path.
const mcpUpdatePathDescription = "Wholesale-replaces a learning path's " +
	"title/goal/routine/modules/resources — the full tree, not a partial patch: " +
	"every field you pass replaces what's there, and modules/resources replace " +
	"the prior lists entirely. A module may carry one MCQ quiz on its terminal " +
	"checkpoint item (quiz on the module: prompt, options, correct_answer_index). " +
	"Read the current path first with learningpaths_get_path and pass the " +
	"complete desired tree. Suggest whole books only — never a partial-book " +
	"checkpoint; link books via linked_book_id or external_book. Resyncs the " +
	"user's Todos reminders. Mutating."

// mcpRecordProgressDescription is the description for
// learningpaths_record_progress.
const mcpRecordProgressDescription = "Marks a single item complete or " +
	"incomplete by its item_id (read from learningpaths_get_path after " +
	"creating) without resending the whole tree. Mutating."

// learningPathsAuthoringGuide is the guidebook served at
// learningpaths://authoring-guide.
const learningPathsAuthoringGuide = `# Authoring learning paths on ` +
	`learningpaths.xdoubleu.com

A learning path is a curriculum a user owns: a title, a goal (what they want
to be able to do afterward), and a freeform routine (how often they'll work at
it, e.g. "30 min every weekday morning"), plus two ordered lists:

- Modules — the stages, each with a title and ordered items.
- Items — the concrete, checkable steps in a module. Each has a freeform type
  (e.g. read, do, checkpoint, watch, practice) and a description saying exactly
  what to do.
- Resources — freeform supporting entries (a URL, "Book: …"), not steps to
  check off.

Everything operates only on the calling user's own paths (scoped server-side).

## Tools

- learningpaths_list_paths — all of the user's paths (read).
- learningpaths_get_path — one path's full tree; returns the ids you need for
  updates and progress (read).
- learningpaths_get_progress — completion counts, overall and per module (read).
- learningpaths_create_path — create a path with its full tree (write).
- learningpaths_update_path — wholesale-replace title/goal/routine/modules/
  resources; not a partial patch (write).
- learningpaths_record_progress — toggle one item's completed flag by item_id
  (write).

## create_path / update_path argument shape

    title        string   required
    goal         string   optional  (what the learner can do afterward)
    routine      string   optional  (freeform cadence, e.g. "daily morning")
    reminder_schedules  map  optional  (item type -> reminder due string, e.g.
                                {"read": "every day at 20:00"})
    modules[]    ordered
      title      string   required
      quiz[]     optional  (one quiz per module, MCQ)
        prompt         string  required
        options[]      string  required, ordered
        correct_answer_index int  required (index into options)
      items[]    ordered
        type            string  optional (freeform verb: read / do / checkpoint …)
        description     string  required
        completed       bool    optional
        due             string  optional (reminder due string overriding
                                reminder_schedules for this item)
        linked_book_id  string  optional (a library book id; this item then
                                auto-completes at 100% read — no manual toggle)
        external_book   object  optional (a book not in the library: provider +
                                provider_id from books_search_external; added to
                                the "To Learn" shelf, then linked as above)
    resources[]  ordered
      text       string   required (a URL, "Book: …", etc.)

## record_progress argument shape

    item_id    string   required (from learningpaths_get_path)
    completed  bool     required

## Result shape

All tool results are JSON objects with snake_case fields.

- learningpaths_list_paths returns learning_paths (array) and has_more.
- learningpaths_get_path, learningpaths_create_path, and
  learningpaths_update_path return learning_path with id, user_id, title, goal,
  routine, created_at, updated_at, paused, reminder_schedules, module_count,
  item_count, completed_item_count, modules, and resources.
- A module carries id, learning_path_id, title, sort_order, items, and quiz
  (prompt, options, correct_answer_index).
- An item carries id, module_id, type, description, sort_order, completed, due,
  and optional linked_book_id and linked_book (title, status, progress_percent,
  cover_url).
- A resource carries id, learning_path_id, text, sort_order, and optional
  linked_book_id / linked_feed_item_id and their resolved linked_book /
  linked_feed_item (title, source_url, read, bookmarked) objects.
- learningpaths_get_progress returns learning_path_id, title, total_items,
  completed_items, and modules (id, title, total_items, completed_items).

Arrays are always arrays (never null); absent optional links are omitted.

## Authoring workflow

1. Elicit before drafting: topic/goal, current level, time budget, cadence.
   Don't guess a curriculum uninvited — a path built on a guessed goal or an
   unkeepable cadence is wasted persisted data.
2. Draft the full tree and confirm the full proposed tree with the user before
   creating anything (a wrong curriculum is far cheaper to review as text than
   to delete after it's stored). This is unconditional before any write.
3. Create with learningpaths_create_path.
4. Verify with learningpaths_get_path and report the path id and its web URL
   https://learningpaths.xdoubleu.com/<id>.
5. Refine with learningpaths_update_path (resend the entire tree) or check
   items off with learningpaths_record_progress(item_id, completed).

## Curation rubric

- Goal framing: state what the learner can do afterward, not just know.
- Realistic routine: a real cadence with a time bound ("15 min every weekday
  morning"), not "take a course".
- Prerequisite ordering: modules progress foundations → advanced.
- Actionable, checkable items: not "learn X" but a concrete completing action
  ("read chapter 3 and summarize it"). Each item is checkable.
- Book-linked items: when an item maps to a whole book the user will read,
  set its linked_book_id from their library, or external_book when they don't
  own it yet (search with books_search_external). The item then auto-completes
  when the book is on the read shelf or at 100% — the user doesn't check it
  off. Prefer wrapping
  a book with "read" items (suggest whole books, never a partial-book
  checkpoint). For items a user can check off themselves (a "do" task, a
  feed-article read), leave linked_book_id unset so the manual toggle applies.
- Shape: roughly 3–6 items per module; one goal per path. Suggest a more
  focused path before writing 20+ modules or 60+ items.
- End each module with one terminal checkpoint item that carries its quiz:
  a checkpoint-type item with a quiz[] of exactly 10 MCQs whose passing
  completes the checkpoint (and thus the module). A module without a quiz
  still completes on its items.
- Suggest whole books only — never a partial-book checkpoint.
- Reminders: each path's next incomplete item (a book already being read
  in the active module goes first) becomes a task in the user's "Learning
  paths" Todos project, due per reminder_schedules[type] unless the item
  sets its own due. Only one task per item type is open across all paths
  (one book at a time), so order items so each next step stands alone, and
  keep item types consistent (read, do, checkpoint) since they decide the
  balancing. Derive reminder_schedules from the routine: read/study
  recurring daily ("every day at 20:00"), do on the routine's practice days
  ("every wed at 19:00"), checkpoint on its review day ("every sun at
  18:00"). Confirm times with the user. A paused path (paused=true) has no
  reminders until the user resumes it on the web.
- Resource curation: link a real books library entry or feeds item when one
  matches, else a freeform URL/description.

## Guardrails

- Never create empty modules (a module with no items).
- Always confirm before a write.
- Use record_progress for completion toggles, not update_path; use update_path
  only for structural changes.
- update_path replaces: pass the full title/goal/routine AND the full
  modules/resources arrays read from get_path, or you'll drop what you omit.
- update_path replaces the path's Todos reminder tasks and resyncs the
  user's, except on a paused path, which it leaves paused.
- Scoping is automatic: these tools can only touch the calling user's own
  paths.
`
