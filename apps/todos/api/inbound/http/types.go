package http

import (
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/todos/api/internal/domain"
)

// Subtask is one step of a task.
type Subtask struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Done  bool   `json:"done"`
}

// Task is something to do.
type Task struct {
	ID string `json:"id"`
	// Number is the task's stable human-readable id.
	Number      int64  `json:"number"`
	Title       string `json:"title"`
	Description string `json:"description"`
	// Left out for a task in the Inbox.
	ProjectID string `json:"projectId,omitempty"`
	// Left out for a task not in a section.
	SectionID string `json:"sectionId,omitempty"`
	DueDate   *Day   `json:"dueDate,omitempty"   format:"date"`
	// The hard date, next to the day it is planned for.
	Deadline *Day `json:"deadline,omitempty" format:"date"`
	// Such as "every thursday"; left out when it doesn't repeat.
	Recur string `json:"recur,omitempty"`
	// From 0 (none) to 4 (urgent).
	Priority int       `json:"priority"`
	Done     bool      `json:"done"`
	LabelIDs []string  `json:"labelIds" nullable:"false"`
	Subtasks []Subtask `json:"subtasks" nullable:"false"`
}

// TaskFields is what someone fills in for a task.
type TaskFields struct {
	Title       string     `json:"title"`
	Description string     `json:"description,omitempty"`
	ProjectID   *uuid.UUID `json:"projectId,omitempty"   format:"uuid"`
	SectionID   *uuid.UUID `json:"sectionId,omitempty"   format:"uuid"`
	DueDate     *Day       `json:"dueDate,omitempty"     format:"date"`
	Deadline    *Day       `json:"deadline,omitempty"    format:"date"`
	// Such as "every thursday", "every last friday" or "every 3 days".
	Recur string `json:"recur,omitempty"`
	// From 0 (none) to 4 (urgent).
	Priority int         `json:"priority,omitempty"`
	LabelIDs []uuid.UUID `json:"labelIds,omitempty" nullable:"false"`
}

// Parsed is what a line of quick add would become. Project and labels are names.
type Parsed struct {
	Title    string   `json:"title"`
	Project  string   `json:"project,omitempty"`
	Labels   []string `json:"labels"             nullable:"false"`
	Priority int      `json:"priority"`
	DueDate  *Day     `json:"dueDate,omitempty"                   format:"date"`
	Deadline *Day     `json:"deadline,omitempty"                  format:"date"`
	Recur    string   `json:"recur,omitempty"`
}

// Section is a board column of a project.
type Section struct {
	ID        string `json:"id"`
	ProjectID string `json:"projectId"`
	Name      string `json:"name"`
	Position  int    `json:"position"`
}

// Comment is a note on a task.
type Comment struct {
	ID        string    `json:"id"`
	Author    string    `json:"author"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"createdAt" format:"date-time"`
}

// Tag is a project or a label.
type Tag struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
	// Only set for a project that cannot be deleted.
	Locked bool `json:"locked,omitempty"`
}

// TagFields is what someone fills in for a project or a label.
type TagFields struct {
	Name  string `json:"name"`
	Color string `json:"color,omitempty"`
}

func subtaskFrom(s domain.Subtask) Subtask { return Subtask(s) }

func tagFrom(t domain.Tag) Tag { return Tag(t) }

func sectionFrom(s domain.Section) Section { return Section(s) }

func commentFrom(c domain.Comment) Comment {
	return Comment{
		ID:        c.ID,
		Author:    c.Author,
		Body:      c.Body,
		CreatedAt: c.CreatedAt,
	}
}

func taskFrom(t domain.Task) Task {
	return Task{
		ID:          t.ID,
		Number:      t.Number,
		Title:       t.Title,
		Description: t.Description,
		ProjectID:   t.ProjectID,
		SectionID:   t.SectionID,
		DueDate:     (*Day)(t.DueDate),
		Deadline:    (*Day)(t.Deadline),
		Recur:       domain.FormatRecur(t.RecurRule),
		Priority:    t.Priority,
		Done:        t.Done,
		LabelIDs:    listOf(t.LabelIDs, func(id string) string { return id }),
		Subtasks:    listOf(t.Subtasks, subtaskFrom),
	}
}

func parsedFrom(p domain.QuickParse) Parsed {
	return Parsed{
		Title:    p.Title,
		Project:  p.Project,
		Labels:   listOf(p.Labels, func(name string) string { return name }),
		Priority: p.Priority,
		DueDate:  (*Day)(p.Due),
		Deadline: (*Day)(p.Deadline),
		Recur:    domain.FormatRecur(p.RecurRule),
	}
}

func (f TaskFields) input() domain.TaskInput {
	return domain.TaskInput{
		Title:       f.Title,
		Description: f.Description,
		ProjectID:   optional(f.ProjectID),
		SectionID:   optional(f.SectionID),
		DueDate:     (*time.Time)(f.DueDate),
		Deadline:    (*time.Time)(f.Deadline),
		RecurRule:   f.Recur,
		Priority:    f.Priority,
		LabelIDs:    f.LabelIDs,
		WebhookID:   uuid.NullUUID{UUID: uuid.Nil, Valid: false},
		ExternalID:  "",
	}
}

// listOf converts a list; an empty one becomes [], not null.
func listOf[In, Out any](in []In, convert func(In) Out) []Out {
	out := make([]Out, len(in))
	for i, item := range in {
		out[i] = convert(item)
	}
	return out
}

func optional(id *uuid.UUID) uuid.NullUUID {
	if id == nil {
		return uuid.NullUUID{UUID: uuid.Nil, Valid: false}
	}
	return uuid.NullUUID{UUID: *id, Valid: true}
}
