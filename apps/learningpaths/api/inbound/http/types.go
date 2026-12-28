package http

import (
	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/learningpaths/api/internal/domain"
)

// PathList is a page of paths.
type PathList struct {
	Paths []Summary `json:"paths" nullable:"false"`

	HasMore bool `json:"hasMore"`
}

// Summary is a path in the list.
type Summary struct {
	ID                 string `json:"id"`
	Title              string `json:"title"`
	Goal               string `json:"goal"`
	Paused             bool   `json:"paused"`
	ModuleCount        int32  `json:"moduleCount"`
	ItemCount          int32  `json:"itemCount"`
	CompletedItemCount int32  `json:"completedItemCount"`
}

// Path is one path with everything in it.
type Path struct {
	ID                string            `json:"id"`
	Title             string            `json:"title"`
	Goal              string            `json:"goal"`
	Routine           string            `json:"routine"`
	Paused            bool              `json:"paused"`
	ReminderSchedules map[string]string `json:"reminderSchedules"`
	ItemCount         int32             `json:"itemCount"`
	CompletedCount    int32             `json:"completedItemCount"`

	Modules   []Module   `json:"modules"   nullable:"false"`
	Resources []Resource `json:"resources" nullable:"false"`
}

// Module is a stage of a path.
type Module struct {
	ID    string `json:"id"`
	Title string `json:"title"`

	Items []Item     `json:"items" nullable:"false"`
	Quiz  []Question `json:"quiz"  nullable:"false"`

	QuizPassed bool `json:"quizPassed"`
}

// Question is one multiple-choice question of a module's quiz.
type Question struct {
	Prompt string `json:"prompt" maxLength:"2000"`

	Options []string `json:"options" nullable:"false" maxItems:"20"`

	CorrectAnswerIndex int `json:"correctAnswerIndex"`
}

// Item is a step of a module. Its linked book is there only if Books knows it.
type Item struct {
	ID           string `json:"id"`
	Type         string `json:"type"`
	Description  string `json:"description"`
	Completed    bool   `json:"completed"`
	Due          string `json:"due"`
	LinkedBookID string `json:"linkedBookId,omitempty"`
	LinkedBook   *Book  `json:"linkedBook,omitempty"`
}

// Resource is a line of supporting material.
type Resource struct {
	Text             string    `json:"text"`
	LinkedBookID     string    `json:"linkedBookId,omitempty"`
	LinkedFeedItemID string    `json:"linkedFeedItemId,omitempty"`
	LinkedBook       *Book     `json:"linkedBook,omitempty"`
	LinkedFeedItem   *FeedItem `json:"linkedFeedItem,omitempty"`
}

// Book is a linked book as Books has it now.
type Book struct {
	Title           string `json:"title"`
	Status          string `json:"status"`
	ProgressPercent int    `json:"progressPercent"`
}

// FeedItem is a linked item as Feeds has it now.
type FeedItem struct {
	Title string `json:"title"`
	Read  bool   `json:"read"`
}

// PathFields is what can be written of a path.
type PathFields struct {
	Title string `json:"title" minLength:"1" maxLength:"500"`

	Goal    string `json:"goal"    maxLength:"5000"`
	Routine string `json:"routine" maxLength:"1000"`

	ReminderSchedules map[string]string `json:"reminderSchedules,omitempty"`

	Modules   []ModuleFields   `json:"modules"   nullable:"false" maxItems:"100"`
	Resources []ResourceFields `json:"resources" nullable:"false" maxItems:"200"`
}

// ModuleFields is a module as it is written.
type ModuleFields struct {
	Title string `json:"title" maxLength:"500"`

	Items []ItemFields `json:"items"          nullable:"false" maxItems:"200"`
	Quiz  []Question   `json:"quiz,omitempty" nullable:"false" maxItems:"100"`
}

// ItemFields is a step as it is written. A step that is there already keeps
// its progress, whatever Completed says.
type ItemFields struct {
	Type        string `json:"type"        maxLength:"100"`
	Description string `json:"description" maxLength:"2000"`

	Completed bool `json:"completed,omitempty"`

	Due string `json:"due,omitempty" maxLength:"200"`

	LinkedBookID string `json:"linkedBookId,omitempty" format:"uuid"`
}

// ResourceFields is a resource as it is written.
type ResourceFields struct {
	Text string `json:"text" maxLength:"2000"`

	LinkedBookID     string `json:"linkedBookId,omitempty"     format:"uuid"`
	LinkedFeedItemID string `json:"linkedFeedItemId,omitempty" format:"uuid"`
}

// Created says where the new path is.
type Created struct {
	ID string `json:"id"`
}

// QuizResult is how an attempt went.
type QuizResult struct {
	Correct []bool `json:"correct" nullable:"false"`

	Percent int  `json:"percent"`
	Passed  bool `json:"passed"`
}

// Links says which apps can be linked to from here.
type Links struct {
	Books bool `json:"books"`
	Feeds bool `json:"feeds"`
}

// Choice is something to link.
type Choice struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// Todoist is the state of the visitor's reminders.
type Todoist struct {
	Available      bool   `json:"available"`
	Connected      bool   `json:"connected"`
	NeedsReconnect bool   `json:"needsReconnect"`
	ConnectedAt    string `json:"connectedAt,omitempty"`
}

// Connect is where to go to connect Todoist.
type Connect struct {
	URL string `json:"url"`
}

func listFrom(paths []domain.LearningPath, hasMore bool) PathList {
	out := PathList{Paths: make([]Summary, len(paths)), HasMore: hasMore}
	for i, p := range paths {
		out.Paths[i] = Summary{
			ID: p.ID.String(), Title: p.Title, Goal: p.Goal, Paused: p.Paused,
			ModuleCount: p.ModuleCount, ItemCount: p.ItemCount,
			CompletedItemCount: p.CompletedItemCount,
		}
	}
	return out
}

func pathFrom(lp *domain.LearningPath) Path {
	progress := domain.ProgressOf(lp)
	out := Path{
		ID: lp.ID.String(), Title: lp.Title, Goal: lp.Goal,
		Routine: lp.Routine, Paused: lp.Paused,
		ReminderSchedules: lp.ReminderSchedules,
		ItemCount:         progress.TotalItems,
		CompletedCount:    progress.CompletedItems,
		Modules:           make([]Module, len(lp.Modules)),
		Resources:         make([]Resource, len(lp.Resources)),
	}
	for i, m := range lp.Modules {
		out.Modules[i] = moduleFrom(m)
	}
	for i, r := range lp.Resources {
		out.Resources[i] = resourceFrom(r)
	}
	return out
}

func moduleFrom(m domain.Module) Module {
	out := Module{
		ID: m.ID.String(), Title: m.Title, QuizPassed: m.QuizPassed(),
		Items: make([]Item, len(m.Items)),
		Quiz:  make([]Question, len(m.Quiz)),
	}
	for i, it := range m.Items {
		out.Items[i] = Item{
			ID: it.ID.String(), Type: it.Type, Description: it.Description,
			Completed: it.Completed, Due: it.Due,
			LinkedBookID: textOf(it.LinkedBookID),
			LinkedBook:   bookFrom(it.LinkedBook),
		}
	}
	for i, q := range m.Quiz {
		out.Quiz[i] = Question(q)
	}
	return out
}

func resourceFrom(r domain.Resource) Resource {
	out := Resource{
		Text:             r.Text,
		LinkedBookID:     textOf(r.LinkedBookID),
		LinkedFeedItemID: textOf(r.LinkedFeedItemID),
		LinkedBook:       bookFrom(r.LinkedBook),
		LinkedFeedItem:   nil,
	}
	if r.LinkedFeedItem != nil {
		out.LinkedFeedItem = &FeedItem{
			Title: r.LinkedFeedItem.Title, Read: r.LinkedFeedItem.Read,
		}
	}
	return out
}

func bookFrom(b *domain.LinkedBook) *Book {
	if b == nil {
		return nil
	}
	return &Book{
		Title: b.Title, Status: b.Status, ProgressPercent: b.ProgressPercent,
	}
}

func textOf(id *uuid.UUID) string {
	if id == nil {
		return ""
	}
	return id.String()
}

// linkOf is the ID a link was written as; the routes refuse anything else.
func linkOf(raw string) *uuid.UUID {
	id, err := uuid.Parse(raw)
	if err != nil {
		return nil
	}
	return &id
}

func choicesFrom(found []domain.LinkChoice) []Choice {
	out := make([]Choice, len(found))
	for i, c := range found {
		out[i] = Choice{ID: c.ID.String(), Title: c.Title}
	}
	return out
}

func (f PathFields) domain(id uuid.UUID) domain.LearningPath {
	//nolint:exhaustruct // the rest is the service's and the database's
	lp := domain.LearningPath{
		ID: id, Title: f.Title, Goal: f.Goal, Routine: f.Routine,
		ReminderSchedules: f.ReminderSchedules,
		Modules:           make([]domain.Module, len(f.Modules)),
		Resources:         make([]domain.Resource, len(f.Resources)),
	}
	for i, m := range f.Modules {
		lp.Modules[i] = m.domain(i)
	}
	for i, r := range f.Resources {
		//nolint:exhaustruct // the database assigns the IDs
		lp.Resources[i] = domain.Resource{
			Text: r.Text, SortOrder: i,
			LinkedBookID:     linkOf(r.LinkedBookID),
			LinkedFeedItemID: linkOf(r.LinkedFeedItemID),
		}
	}
	return lp
}

func (m ModuleFields) domain(order int) domain.Module {
	//nolint:exhaustruct // the database assigns the IDs
	out := domain.Module{
		Title: m.Title, SortOrder: order,
		Items: make([]domain.Item, len(m.Items)),
		Quiz:  make([]domain.QuizQuestion, len(m.Quiz)),
	}
	for i, it := range m.Items {
		//nolint:exhaustruct // the database assigns the IDs
		out.Items[i] = domain.Item{
			Type: it.Type, Description: it.Description, SortOrder: i,
			Completed: it.Completed, Due: it.Due,
			LinkedBookID: linkOf(it.LinkedBookID),
		}
	}
	for i, q := range m.Quiz {
		out.Quiz[i] = domain.QuizQuestion(q)
	}
	return out
}
