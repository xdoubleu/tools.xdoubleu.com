// Package domain holds the todos domain: tasks, their tags and their dates.
package domain

import (
	"time"

	"github.com/google/uuid"
)

// View selects a task list.
type View int

const (
	// ViewOpen lists every open task.
	ViewOpen View = iota
	// ViewInbox lists open tasks without a project.
	ViewInbox
	// ViewToday lists open tasks due today or overdue.
	ViewToday
	// ViewUpcoming lists open tasks due after today.
	ViewUpcoming
	// ViewDone lists completed tasks, newest first.
	ViewDone
)

// MaxPriority is the most urgent task priority; 0 means none.
const MaxPriority = 4

type Subtask struct {
	ID    string
	Title string
	Done  bool
}

type Task struct {
	ID string
	// Number is the task's stable human-readable id.
	Number      int64
	Title       string
	Description string
	// ProjectID is empty for tasks in the Inbox.
	ProjectID string
	// SectionID is empty when the task is not in a section.
	SectionID string
	// DueDate is nil when the task has none.
	DueDate *time.Time
	// Deadline is the hard date, nil when the task has none.
	Deadline *time.Time
	// RecurRule is the stored recurrence such as "weekday:4", empty for none.
	RecurRule string
	Priority  int
	Done      bool
	LabelIDs  []string
	Subtasks  []Subtask
}

// TaskInput holds a task's editable fields.
type TaskInput struct {
	Title       string
	Description string
	ProjectID   uuid.NullUUID
	SectionID   uuid.NullUUID
	DueDate     *time.Time
	Deadline    *time.Time
	// RecurRule is input such as "every thursday"; the service stores its
	// normalised rule.
	RecurRule string
	Priority  int
	LabelIDs  []uuid.UUID
	// WebhookID and ExternalID tie a task created by a webhook to its source.
	WebhookID  uuid.NullUUID
	ExternalID string
}

// TaskFilter narrows a task list.
type TaskFilter struct {
	View      View
	ProjectID uuid.NullUUID
	LabelID   uuid.NullUUID
	// Today is the caller's local date, used by the Today and Upcoming views.
	Today time.Time
}
