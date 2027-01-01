package mcp

import (
	"time"

	"connectrpc.com/connect/v2"
	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/todos/api/internal/domain"
)

// Subtask is one step of a task.
type Subtask struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Done  bool   `json:"done"`
}

// Task is something to do, as the MCP tools return it.
type Task struct {
	ID          string    `json:"id"`
	Number      int64     `json:"number"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	ProjectID   string    `json:"project_id,omitempty"`
	SectionID   string    `json:"section_id,omitempty"`
	DueDate     string    `json:"due_date,omitempty"`
	Deadline    string    `json:"deadline,omitempty"`
	Recur       string    `json:"recur,omitempty"`
	Priority    int       `json:"priority"`
	Done        bool      `json:"done"`
	LabelIDs    []string  `json:"label_ids"`
	Subtasks    []Subtask `json:"subtasks"`
}

type Project struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
	// Locked projects, created automatically, cannot be deleted.
	Locked bool `json:"locked,omitempty"`
}

type Label struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

type Section struct {
	ID        string `json:"id"`
	ProjectID string `json:"project_id"`
	Name      string `json:"name"`
	Position  int    `json:"position"`
}

type Comment struct {
	ID        string `json:"id"`
	TaskID    string `json:"task_id"`
	Author    string `json:"author"`
	Body      string `json:"body"`
	CreatedAt string `json:"created_at"`
}

type ListTasksResponse struct {
	Tasks []Task `json:"tasks"`
}

type GetTaskResponse struct {
	Task Task `json:"task"`
}

type CreateTaskResponse struct {
	Task Task `json:"task"`
}

type UpdateTaskResponse struct {
	Task Task `json:"task"`
}

type SetTaskDoneResponse struct {
	Task Task `json:"task"`
}

type ListProjectsResponse struct {
	Projects []Project `json:"projects"`
}

type ListLabelsResponse struct {
	Labels []Label `json:"labels"`
}

type ListSectionsResponse struct {
	Sections []Section `json:"sections"`
}

type CreateSectionResponse struct {
	Section Section `json:"section"`
}

type UpdateSectionResponse struct {
	Section Section `json:"section"`
}

type DeleteSectionResponse struct{}

type ListCommentsResponse struct {
	Comments []Comment `json:"comments"`
}

type AddCommentResponse struct {
	Comment Comment `json:"comment"`
}

func parseID(field, raw string) (uuid.UUID, error) {
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, connect.Errorf(connect.CodeInvalidArgument, "invalid %s", field)
	}
	return id, nil
}

// parseOptionalID reads an optional ID; empty means none.
func parseOptionalID(field, raw string) (uuid.NullUUID, error) {
	if raw == "" {
		return uuid.NullUUID{UUID: uuid.Nil, Valid: false}, nil
	}
	id, err := parseID(field, raw)
	return uuid.NullUUID{UUID: id, Valid: err == nil}, err
}

func parseDate(field, raw string) (*time.Time, error) {
	if raw == "" {
		return nil, nil //nolint:nilnil // no date is a valid value
	}
	d, err := time.Parse(time.DateOnly, raw)
	if err != nil {
		return nil, connect.Errorf(
			connect.CodeInvalidArgument, "%s must be YYYY-MM-DD", field,
		)
	}
	return &d, nil
}

func taskInput(
	title, description, projectID, sectionID, dueDate, deadline, recur string,
	priority int32,
	labelIDs []string,
) (domain.TaskInput, error) {
	project, err := parseOptionalID("project ID", projectID)
	if err != nil {
		return domain.TaskInput{}, err
	}
	section, err := parseOptionalID("section ID", sectionID)
	if err != nil {
		return domain.TaskInput{}, err
	}
	due, err := parseDate("due date", dueDate)
	if err != nil {
		return domain.TaskInput{}, err
	}
	dl, err := parseDate("deadline", deadline)
	if err != nil {
		return domain.TaskInput{}, err
	}
	labels := make([]uuid.UUID, len(labelIDs))
	for i, raw := range labelIDs {
		if labels[i], err = parseID("label ID", raw); err != nil {
			return domain.TaskInput{}, err
		}
	}
	return domain.TaskInput{
		Title:       title,
		Description: description,
		ProjectID:   project,
		SectionID:   section,
		DueDate:     due,
		Deadline:    dl,
		RecurRule:   recur,
		Priority:    int(priority),
		LabelIDs:    labels,
		WebhookID:   uuid.NullUUID{UUID: uuid.Nil, Valid: false},
		ExternalID:  "",
	}, nil
}

func formatDate(d *time.Time) string {
	if d == nil {
		return ""
	}
	return d.Format(time.DateOnly)
}

func subtaskFrom(s domain.Subtask) Subtask {
	return Subtask{ID: s.ID, Title: s.Title, Done: s.Done}
}

func taskFrom(t domain.Task) Task {
	subtasks := make([]Subtask, len(t.Subtasks))
	for i, s := range t.Subtasks {
		subtasks[i] = subtaskFrom(s)
	}
	labelIDs := t.LabelIDs
	if labelIDs == nil {
		labelIDs = []string{}
	}
	return Task{
		ID:          t.ID,
		Number:      t.Number,
		Title:       t.Title,
		Description: t.Description,
		ProjectID:   t.ProjectID,
		SectionID:   t.SectionID,
		DueDate:     formatDate(t.DueDate),
		Deadline:    formatDate(t.Deadline),
		Recur:       domain.FormatRecur(t.RecurRule),
		Priority:    t.Priority,
		Done:        t.Done,
		LabelIDs:    labelIDs,
		Subtasks:    subtasks,
	}
}

func projectFrom(p domain.Project) Project {
	return Project{ID: p.ID, Name: p.Name, Color: p.Color, Locked: p.Locked}
}

func labelFrom(l domain.Label) Label {
	return Label{ID: l.ID, Name: l.Name, Color: l.Color}
}

func sectionFrom(s domain.Section) Section {
	return Section{
		ID:        s.ID,
		ProjectID: s.ProjectID,
		Name:      s.Name,
		Position:  s.Position,
	}
}

func commentFrom(c domain.Comment) Comment {
	return Comment{
		ID:        c.ID,
		TaskID:    c.TaskID,
		Author:    c.Author,
		Body:      c.Body,
		CreatedAt: c.CreatedAt.Format(time.RFC3339),
	}
}
