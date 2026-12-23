// Package protomap maps between the todos domain and their wire
// messages and parses request fields, for the Connect and MCP adapters.
package protomap

import (
	"time"

	"connectrpc.com/connect/v2"
	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/todos/api/internal/domain"
	todosv1 "tools.xdoubleu.com/gen/todos/v1"
)

func ParseID(field, raw string) (uuid.UUID, error) {
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, connect.Errorf(connect.CodeInvalidArgument, "invalid %s", field)
	}
	return id, nil
}

// ParseOptionalID reads an optional ID; empty means none.
func ParseOptionalID(field, raw string) (uuid.NullUUID, error) {
	if raw == "" {
		return uuid.NullUUID{UUID: uuid.Nil, Valid: false}, nil
	}
	id, err := ParseID(field, raw)
	return uuid.NullUUID{UUID: id, Valid: err == nil}, err
}

func ParseDate(field, raw string) (*time.Time, error) {
	if raw == "" {
		return nil, nil //nolint:nilnil //no date is a valid value
	}
	d, err := time.Parse(time.DateOnly, raw)
	if err != nil {
		return nil, connect.Errorf(
			connect.CodeInvalidArgument, "%s must be YYYY-MM-DD", field,
		)
	}
	return &d, nil
}

func TaskInput(
	title, description, projectID, dueDate, deadline, recur string,
	priority int32,
	labelIDs []string,
) (domain.TaskInput, error) {
	project, err := ParseOptionalID("project ID", projectID)
	if err != nil {
		return domain.TaskInput{}, err
	}
	due, err := ParseDate("due date", dueDate)
	if err != nil {
		return domain.TaskInput{}, err
	}
	dl, err := ParseDate("deadline", deadline)
	if err != nil {
		return domain.TaskInput{}, err
	}
	labels := make([]uuid.UUID, len(labelIDs))
	for i, raw := range labelIDs {
		if labels[i], err = ParseID("label ID", raw); err != nil {
			return domain.TaskInput{}, err
		}
	}
	return domain.TaskInput{
		Title:       title,
		Description: description,
		ProjectID:   project,
		DueDate:     due,
		Deadline:    dl,
		RecurRule:   recur,
		Priority:    int(priority),
		LabelIDs:    labels,
	}, nil
}

func Task(t domain.Task) *todosv1.Task {
	subtasks := make([]*todosv1.Subtask, len(t.Subtasks))
	for i, s := range t.Subtasks {
		subtasks[i] = Subtask(s)
	}
	return &todosv1.Task{
		Id:          t.ID,
		Title:       t.Title,
		Description: t.Description,
		ProjectId:   t.ProjectID,
		DueDate:     FormatDate(t.DueDate),
		Priority:    int32(t.Priority), //nolint:gosec //bounded by MaxPriority
		Done:        t.Done,
		LabelIds:    t.LabelIDs,
		Subtasks:    subtasks,
		Deadline:    FormatDate(t.Deadline),
		Recur:       domain.FormatRecur(t.RecurRule),
	}
}

func FormatDate(d *time.Time) string {
	if d == nil {
		return ""
	}
	return d.Format(time.DateOnly)
}

func Subtask(s domain.Subtask) *todosv1.Subtask {
	return &todosv1.Subtask{Id: s.ID, Title: s.Title, Done: s.Done}
}

func View(v todosv1.TaskView) (domain.View, bool) {
	switch v {
	case todosv1.TaskView_TASK_VIEW_UNSPECIFIED:
		return domain.ViewOpen, true
	case todosv1.TaskView_TASK_VIEW_INBOX:
		return domain.ViewInbox, true
	case todosv1.TaskView_TASK_VIEW_TODAY:
		return domain.ViewToday, true
	case todosv1.TaskView_TASK_VIEW_UPCOMING:
		return domain.ViewUpcoming, true
	case todosv1.TaskView_TASK_VIEW_DONE:
		return domain.ViewDone, true
	}
	return domain.ViewOpen, false
}

func Project(p domain.Project) *todosv1.Project {
	return &todosv1.Project{Id: p.ID, Name: p.Name, Color: p.Color}
}

func Label(l domain.Label) *todosv1.Label {
	return &todosv1.Label{Id: l.ID, Name: l.Name, Color: l.Color}
}
