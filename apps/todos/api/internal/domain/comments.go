package domain

import "time"

// Comment is a note on a task, written by a person or an agent.
type Comment struct {
	ID        string
	TaskID    string
	Author    string
	Body      string
	CreatedAt time.Time
}
