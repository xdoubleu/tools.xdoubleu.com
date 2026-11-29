# ADR-0070: todos gets MCP read tools and add/complete/update write tools

- Status: Accepted
- Affects: `api/apps/todos/mcp/mcp.go`, `api/apps/todos/routes.go`

## Context

An agent could not see or change the user's tasks without the web UI.
ADR-0023 requires a separate justification and ADR for each app's mutating
tools.

## Decision

- Read tools `todos_list_tasks`, `todos_get_task`, `todos_list_projects` and
  `todos_list_labels` wrap the `TodosService` RPCs, for the caller's own data.
- Write tools `todos_add_task`, `todos_complete_task` and `todos_update_task`
  call the same handler methods as the site, so validation and storage are
  identical.
- Trust model as ADR-0023/0058: `RequireAppWrite(ctx, "todos")`; the user comes
  from context.
- `todos_update_task` is partial: it reads the task and sends the RPC's
  replace-all update with only the passed fields changed. An empty
  `project_id` or `due_date` clears it; `label_ids` replaces the labels.
- `todos_complete_task` takes `reopen` to undo; completing twice keeps the
  first completion time.

## Alternatives considered

- **Exposing the replace-all `UpdateTask` as is**: an agent changing one field
  would wipe the others.
- **Tools for projects, labels, subtasks and delete**: more reach than agents
  need now; a mistaken delete needs the UI to undo.

## Consequences

- A `todos` write grant lets an agent create and change the caller's tasks,
  including moving them between projects and completing them.
- Update is read-then-write, so a concurrent edit between the two is lost.
- `mcp_test.go` covers the tools end to end, partial updates and the gate.

## Revisit when

Agents need subtasks, project or label management, or deleting tasks.
