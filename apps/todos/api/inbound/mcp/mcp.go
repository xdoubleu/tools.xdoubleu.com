// Package mcp exposes Todos tools over MCP.
package mcp

import (
	"context"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/todos/api/internal/domain"
	"tools.xdoubleu.com/apps/todos/api/internal/services"
	"tools.xdoubleu.com/common/api/connecttools"
	shareddomain "tools.xdoubleu.com/common/api/domain"
	"tools.xdoubleu.com/common/api/kit/constants"
	"tools.xdoubleu.com/common/api/kit/contexttools"
	"tools.xdoubleu.com/common/api/mcptools"
)

//nolint:gochecknoglobals // read-only lookup
var views = map[string]domain.View{
	"":         domain.ViewOpen,
	"open":     domain.ViewOpen,
	"inbox":    domain.ViewInbox,
	"today":    domain.ViewToday,
	"upcoming": domain.ViewUpcoming,
	"done":     domain.ViewDone,
}

//nolint:lll // struct tags can't wrap
type listTasksArgs struct {
	View      string `json:"view,omitempty"       jsonschema:"inbox, today, upcoming or done; empty for every open task"`
	ProjectID string `json:"project_id,omitempty" jsonschema:"only tasks in this project, from todos_list_projects"`
	LabelID   string `json:"label_id,omitempty"   jsonschema:"only tasks with this label, from todos_list_labels"`
	Today     string `json:"today,omitempty"      jsonschema:"YYYY-MM-DD date counted as today; defaults to today in UTC"`
}

type getTaskArgs struct {
	ID string `json:"id" jsonschema:"task id, from todos_list_tasks"`
}

type noArgs struct{}

//nolint:lll // struct tags can't wrap
type addTaskArgs struct {
	ID          string   `json:"id,omitempty"          jsonschema:"chosen id, so a repeat adds nothing"`
	Title       string   `json:"title"                 jsonschema:"task title"`
	Description string   `json:"description,omitempty" jsonschema:"longer notes"`
	ProjectID   string   `json:"project_id,omitempty"  jsonschema:"project id; empty puts the task in the Inbox"`
	SectionID   string   `json:"section_id,omitempty"  jsonschema:"section id in the project; empty for none"`
	DueDate     string   `json:"due_date,omitempty"    jsonschema:"YYYY-MM-DD; empty for none"`
	Deadline    string   `json:"deadline,omitempty"    jsonschema:"YYYY-MM-DD hard deadline; empty for none"`
	Recur       string   `json:"recur,omitempty"       jsonschema:"such as every thursday, every last friday or every 3 days"`
	Priority    int32    `json:"priority,omitempty"    jsonschema:"0 (none) to 4 (urgent)"`
	LabelIDs    []string `json:"label_ids,omitempty"   jsonschema:"label ids from todos_list_labels"`
}

//nolint:lll // struct tags can't wrap
type completeTaskArgs struct {
	ID     string `json:"id"               jsonschema:"task id, from todos_list_tasks"`
	Reopen bool   `json:"reopen,omitempty" jsonschema:"mark the task open again instead of completing it"`
}

// Optional fields are pointers: absent keeps the stored value, and an empty
// project_id or due_date clears it.
//
//nolint:lll // struct tags can't wrap
type updateTaskArgs struct {
	ID          string    `json:"id"                    jsonschema:"task id, from todos_list_tasks"`
	Title       *string   `json:"title,omitempty"       jsonschema:"new title"`
	Description *string   `json:"description,omitempty" jsonschema:"new notes; empty clears them"`
	ProjectID   *string   `json:"project_id,omitempty"  jsonschema:"new project id; empty moves the task to the Inbox"`
	SectionID   *string   `json:"section_id,omitempty"  jsonschema:"new section id; empty clears it"`
	DueDate     *string   `json:"due_date,omitempty"    jsonschema:"new YYYY-MM-DD due date; empty clears it"`
	Deadline    *string   `json:"deadline,omitempty"    jsonschema:"new YYYY-MM-DD deadline; empty clears it"`
	Recur       *string   `json:"recur,omitempty"       jsonschema:"new recurrence; empty clears it"`
	Priority    *int32    `json:"priority,omitempty"    jsonschema:"0 (none) to 4 (urgent)"`
	LabelIDs    *[]string `json:"label_ids,omitempty"   jsonschema:"replaces the task's labels; empty removes them all"`
}

// Account returns who a user of the server with the tools is in Todos.
type Account func(ctx context.Context, userID string) (string, error)

type tools struct {
	todos   *services.TodosService
	account Account
}

// Register exposes the app's read and write tools, scoped to the caller.
func Register(add *mcptools.Tools, svc *services.TodosService, account Account) {
	t := &tools{todos: svc, account: account}

	mcptools.AddReadTool(add, "todos_list_tasks",
		"The user's tasks with subtasks. Without a view, every open task; view "+
			"narrows to inbox, today (due today or overdue), upcoming or done.",
		t.listTasks)
	mcptools.AddReadTool(add, "todos_get_task",
		"A single task with its subtasks.", t.getTask)
	mcptools.AddReadTool(add, "todos_list_projects",
		"The user's task projects.", t.listProjects)
	mcptools.AddReadTool(add, "todos_list_labels",
		"The user's task labels.", t.listLabels)
	mcptools.AddReadTool(add, "todos_list_sections",
		"The user's task sections, optionally of one project.", t.listSections)
	mcptools.AddReadTool(add, "todos_list_comments",
		"A task's comments, oldest first.", t.listComments)

	// Writes, behind the agent write grant.
	mcptools.AddWriteTool(add, "todos_add_task",
		"Add a task. Without a project it lands in the Inbox. Project and "+
			"label ids come from todos_list_projects and todos_list_labels.",
		t.addTask)
	mcptools.AddWriteTool(add, "todos_complete_task",
		"Complete a task, or with reopen mark it open again. Completing an "+
			"already completed task keeps its first completion time.",
		t.completeTask)
	mcptools.AddWriteTool(add, "todos_update_task",
		"Change a task's title, notes, project, section, due date, priority or "+
			"labels. Only the fields passed change.", t.updateTask)
	mcptools.AddWriteTool(add, "todos_create_section",
		"Create a board column in a project.", t.createSection)
	mcptools.AddWriteTool(add, "todos_update_section",
		"Change a section's name or position. Only the fields passed change.",
		t.updateSection)
	mcptools.AddWriteTool(add, "todos_delete_section",
		"Delete a section; its tasks stay in their project.", t.deleteSection)
	mcptools.AddWriteTool(add, "todos_add_comment",
		"Add a comment to a task.", t.addComment)
}

func (t *tools) userID(ctx context.Context) (string, error) {
	user := contexttools.GetValue[shareddomain.User](ctx, constants.UserContextKey)
	if user == nil {
		return "", connect.Errorf(connect.CodeUnauthenticated, "user not authenticated")
	}
	return t.account(ctx, user.ID)
}

func mapError(err error) error {
	return connecttools.MapError(
		err,
		connecttools.Code(services.ErrInvalid, connect.CodeInvalidArgument),
	)
}

func (t *tools) listTasks(
	ctx context.Context, args listTasksArgs,
) (any, error) {
	uid, err := t.userID(ctx)
	if err != nil {
		return nil, err
	}
	view, ok := views[args.View]
	if !ok {
		return nil, connect.Errorf(
			connect.CodeInvalidArgument,
			"view must be open, inbox, today, upcoming or done",
		)
	}
	project, err := parseOptionalID("project ID", args.ProjectID)
	if err != nil {
		return nil, err
	}
	label, err := parseOptionalID("label ID", args.LabelID)
	if err != nil {
		return nil, err
	}
	today, err := parseDate("today", args.Today)
	if err != nil {
		return nil, err
	}
	f := domain.TaskFilter{
		View: view, ProjectID: project, LabelID: label, Today: time.Time{},
	}
	if today != nil {
		f.Today = *today
	}
	tasks, err := t.todos.ListTasks(ctx, uid, f)
	if err != nil {
		return nil, mapError(err)
	}
	out := make([]Task, len(tasks))
	for i, task := range tasks {
		out[i] = taskFrom(task)
	}
	return &ListTasksResponse{Tasks: out}, nil
}

// task resolves the caller and task id of a tool taking one.
func (t *tools) task(ctx context.Context, rawID string) (string, uuid.UUID, error) {
	uid, err := t.userID(ctx)
	if err != nil {
		return "", uuid.Nil, err
	}
	id, err := parseID("task ID", rawID)
	return uid, id, err
}

func (t *tools) getTask(ctx context.Context, args getTaskArgs) (any, error) {
	uid, id, err := t.task(ctx, args.ID)
	if err != nil {
		return nil, err
	}
	got, err := t.todos.GetTask(ctx, uid, id)
	if err != nil {
		return nil, mapError(err)
	}
	return &GetTaskResponse{Task: taskFrom(got)}, nil
}

func (t *tools) listProjects(ctx context.Context, _ noArgs) (any, error) {
	uid, err := t.userID(ctx)
	if err != nil {
		return nil, err
	}
	projects, err := t.todos.ListProjects(ctx, uid)
	if err != nil {
		return nil, mapError(err)
	}
	out := make([]Project, len(projects))
	for i, p := range projects {
		out[i] = projectFrom(p)
	}
	return &ListProjectsResponse{Projects: out}, nil
}

func (t *tools) listLabels(ctx context.Context, _ noArgs) (any, error) {
	uid, err := t.userID(ctx)
	if err != nil {
		return nil, err
	}
	labels, err := t.todos.ListLabels(ctx, uid)
	if err != nil {
		return nil, mapError(err)
	}
	out := make([]Label, len(labels))
	for i, l := range labels {
		out[i] = labelFrom(l)
	}
	return &ListLabelsResponse{Labels: out}, nil
}

func (t *tools) addTask(ctx context.Context, args addTaskArgs) (any, error) {
	uid, err := t.userID(ctx)
	if err != nil {
		return nil, err
	}
	in, err := taskInput(
		args.Title, args.Description, args.ProjectID, args.SectionID, args.DueDate,
		args.Deadline, args.Recur, args.Priority, args.LabelIDs,
	)
	if err != nil {
		return nil, err
	}
	id, err := parseOptionalID("task ID", args.ID)
	if err != nil {
		return nil, err
	}
	created, err := t.todos.CreateTask(ctx, uid, id, in)
	if err != nil {
		return nil, mapError(err)
	}
	return &CreateTaskResponse{Task: taskFrom(created)}, nil
}

func (t *tools) completeTask(
	ctx context.Context, args completeTaskArgs,
) (any, error) {
	uid, id, err := t.task(ctx, args.ID)
	if err != nil {
		return nil, err
	}
	done, err := t.todos.SetTaskDone(ctx, uid, id, !args.Reopen)
	if err != nil {
		return nil, mapError(err)
	}
	return &SetTaskDoneResponse{Task: taskFrom(done)}, nil
}

func (t *tools) updateTask(
	ctx context.Context, args updateTaskArgs,
) (any, error) {
	uid, id, err := t.task(ctx, args.ID)
	if err != nil {
		return nil, err
	}
	cur, err := t.todos.GetTask(ctx, uid, id)
	if err != nil {
		return nil, mapError(err)
	}
	p := taskFrom(cur)
	title, description := p.Title, p.Description
	projectID, sectionID, dueDate := p.ProjectID, p.SectionID, p.DueDate
	deadline, recur := p.Deadline, p.Recur
	//nolint:gosec // bounded by MaxPriority
	priority, labelIDs := int32(p.Priority), p.LabelIDs
	if args.Title != nil {
		title = *args.Title
	}
	if args.Description != nil {
		description = *args.Description
	}
	if args.ProjectID != nil {
		projectID = *args.ProjectID
	}
	if args.SectionID != nil {
		sectionID = *args.SectionID
	}
	if args.DueDate != nil {
		dueDate = *args.DueDate
	}
	if args.Deadline != nil {
		deadline = *args.Deadline
	}
	if args.Recur != nil {
		recur = *args.Recur
	}
	if args.Priority != nil {
		priority = *args.Priority
	}
	if args.LabelIDs != nil {
		labelIDs = *args.LabelIDs
	}
	in, err := taskInput(
		title, description, projectID, sectionID, dueDate, deadline, recur,
		priority, labelIDs,
	)
	if err != nil {
		return nil, err
	}
	updated, err := t.todos.UpdateTask(ctx, uid, id, in)
	if err != nil {
		return nil, mapError(err)
	}
	return &UpdateTaskResponse{Task: taskFrom(updated)}, nil
}
