package mcp

import (
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/learningpaths/api/internal/domain"
)

// LearningPath is a path with its tree, as the MCP tools return it.
type LearningPath struct {
	ID                 string            `json:"id"`
	UserID             string            `json:"user_id"`
	Title              string            `json:"title"`
	Goal               string            `json:"goal"`
	Routine            string            `json:"routine"`
	CreatedAt          string            `json:"created_at"`
	UpdatedAt          string            `json:"updated_at"`
	Modules            []Module          `json:"modules"`
	Resources          []Resource        `json:"resources"`
	ReminderSchedules  map[string]string `json:"reminder_schedules"`
	Paused             bool              `json:"paused"`
	ModuleCount        int32             `json:"module_count"`
	ItemCount          int32             `json:"item_count"`
	CompletedItemCount int32             `json:"completed_item_count"`
}

// Module is one stage of a path.
type Module struct {
	ID             string         `json:"id"`
	LearningPathID string         `json:"learning_path_id"`
	Title          string         `json:"title"`
	SortOrder      int            `json:"sort_order"`
	Items          []Item         `json:"items"`
	Quiz           []QuizQuestion `json:"quiz"`
}

// Item is one checkable step of a module.
type Item struct {
	ID           string      `json:"id"`
	ModuleID     string      `json:"module_id"`
	Type         string      `json:"type"`
	Description  string      `json:"description"`
	SortOrder    int         `json:"sort_order"`
	Completed    bool        `json:"completed"`
	LinkedBookID string      `json:"linked_book_id,omitempty"`
	LinkedBook   *LinkedBook `json:"linked_book,omitempty"`
	Due          string      `json:"due"`
}

// QuizQuestion is one multiple-choice question in a module's quiz.
type QuizQuestion struct {
	Prompt             string   `json:"prompt"`
	Options            []string `json:"options"`
	CorrectAnswerIndex int      `json:"correct_answer_index"`
}

// LinkedBook is the resolved state of a book-linked item or resource.
type LinkedBook struct {
	Title           string `json:"title"`
	Status          string `json:"status"`
	ProgressPercent int    `json:"progress_percent"`
	CoverURL        string `json:"cover_url"`
}

// LinkedFeedItem is the resolved state of a feed-linked resource.
type LinkedFeedItem struct {
	Title      string `json:"title"`
	SourceURL  string `json:"source_url"`
	Read       bool   `json:"read"`
	Bookmarked bool   `json:"bookmarked"`
}

// Resource is a freeform supporting entry, optionally linked.
type Resource struct {
	ID               string          `json:"id"`
	LearningPathID   string          `json:"learning_path_id"`
	Text             string          `json:"text"`
	SortOrder        int             `json:"sort_order"`
	LinkedBookID     string          `json:"linked_book_id,omitempty"`
	LinkedFeedItemID string          `json:"linked_feed_item_id,omitempty"`
	LinkedBook       *LinkedBook     `json:"linked_book,omitempty"`
	LinkedFeedItem   *LinkedFeedItem `json:"linked_feed_item,omitempty"`
}

// ModuleProgress is one module's completion count.
type ModuleProgress struct {
	ID             string `json:"id"`
	Title          string `json:"title"`
	TotalItems     int32  `json:"total_items"`
	CompletedItems int32  `json:"completed_items"`
}

// ListLearningPathsResponse is the result of learningpaths_list_paths.
type ListLearningPathsResponse struct {
	LearningPaths []LearningPath `json:"learning_paths"`
	HasMore       bool           `json:"has_more"`
}

// GetLearningPathResponse is the result of learningpaths_get_path.
type GetLearningPathResponse struct {
	LearningPath LearningPath `json:"learning_path"`
}

// CreateLearningPathResponse is the result of learningpaths_create_path.
type CreateLearningPathResponse struct {
	LearningPath LearningPath `json:"learning_path"`
}

// UpdateLearningPathResponse is the result of learningpaths_update_path.
type UpdateLearningPathResponse struct {
	LearningPath LearningPath `json:"learning_path"`
}

// RecordItemProgressResponse is the result of learningpaths_record_progress.
type RecordItemProgressResponse struct{}

// GetLearningPathProgressResponse is the result of
// learningpaths_get_progress.
type GetLearningPathProgressResponse struct {
	LearningPathID string           `json:"learning_path_id"`
	Title          string           `json:"title"`
	TotalItems     int32            `json:"total_items"`
	CompletedItems int32            `json:"completed_items"`
	Modules        []ModuleProgress `json:"modules"`
}

func learningPathFrom(lp *domain.LearningPath) LearningPath {
	if lp == nil {
		var empty LearningPath
		empty.Modules = []Module{}
		empty.Resources = []Resource{}
		empty.ReminderSchedules = map[string]string{}
		return empty
	}
	modules := make([]Module, len(lp.Modules))
	for i, m := range lp.Modules {
		modules[i] = moduleFrom(m)
	}
	resources := make([]Resource, len(lp.Resources))
	for i, r := range lp.Resources {
		resources[i] = resourceFrom(r)
	}
	schedules := lp.ReminderSchedules
	if schedules == nil {
		schedules = map[string]string{}
	}
	return LearningPath{
		ID:                 lp.ID.String(),
		UserID:             lp.UserID,
		Title:              lp.Title,
		Goal:               lp.Goal,
		Routine:            lp.Routine,
		CreatedAt:          lp.CreatedAt.Format(time.RFC3339),
		UpdatedAt:          lp.UpdatedAt.Format(time.RFC3339),
		Modules:            modules,
		Resources:          resources,
		ReminderSchedules:  schedules,
		Paused:             lp.Paused,
		ModuleCount:        lp.ModuleCount,
		ItemCount:          lp.ItemCount,
		CompletedItemCount: lp.CompletedItemCount,
	}
}

func learningPathsFrom(list []domain.LearningPath) []LearningPath {
	result := make([]LearningPath, len(list))
	for i := range list {
		result[i] = learningPathFrom(&list[i])
	}
	return result
}

func moduleFrom(m domain.Module) Module {
	items := make([]Item, len(m.Items))
	for i, it := range m.Items {
		items[i] = itemFrom(it)
	}
	quiz := make([]QuizQuestion, len(m.Quiz))
	for i, q := range m.Quiz {
		options := q.Options
		if options == nil {
			options = []string{}
		}
		quiz[i] = QuizQuestion{
			Prompt:             q.Prompt,
			Options:            options,
			CorrectAnswerIndex: q.CorrectAnswerIndex,
		}
	}
	return Module{
		ID:             m.ID.String(),
		LearningPathID: m.LearningPathID.String(),
		Title:          m.Title,
		SortOrder:      m.SortOrder,
		Items:          items,
		Quiz:           quiz,
	}
}

func itemFrom(it domain.Item) Item {
	var out Item
	out.ID = it.ID.String()
	out.ModuleID = it.ModuleID.String()
	out.Type = it.Type
	out.Description = it.Description
	out.SortOrder = it.SortOrder
	out.Completed = it.Completed
	out.Due = it.Due
	out.LinkedBook = linkedBookFrom(it.LinkedBook)
	if it.LinkedBookID != nil {
		out.LinkedBookID = it.LinkedBookID.String()
	}
	return out
}

func resourceFrom(r domain.Resource) Resource {
	var out Resource
	out.ID = r.ID.String()
	out.LearningPathID = r.LearningPathID.String()
	out.Text = r.Text
	out.SortOrder = r.SortOrder
	out.LinkedBook = linkedBookFrom(r.LinkedBook)
	out.LinkedFeedItem = linkedFeedItemFrom(r.LinkedFeedItem)
	if r.LinkedBookID != nil {
		out.LinkedBookID = r.LinkedBookID.String()
	}
	if r.LinkedFeedItemID != nil {
		out.LinkedFeedItemID = r.LinkedFeedItemID.String()
	}
	return out
}

func linkedBookFrom(lb *domain.LinkedBook) *LinkedBook {
	if lb == nil {
		return nil
	}
	return &LinkedBook{
		Title:           lb.Title,
		Status:          lb.Status,
		ProgressPercent: lb.ProgressPercent,
		CoverURL:        lb.CoverURL,
	}
}

func linkedFeedItemFrom(li *domain.LinkedFeedItem) *LinkedFeedItem {
	if li == nil {
		return nil
	}
	return &LinkedFeedItem{
		Title:      li.Title,
		SourceURL:  li.SourceURL,
		Read:       li.Read,
		Bookmarked: li.Bookmarked,
	}
}

func progressFrom(p *domain.Progress) *GetLearningPathProgressResponse {
	modules := make([]ModuleProgress, len(p.Modules))
	for i, m := range p.Modules {
		modules[i] = ModuleProgress{
			ID:             m.ID.String(),
			Title:          m.Title,
			TotalItems:     m.TotalItems,
			CompletedItems: m.CompletedItems,
		}
	}
	return &GetLearningPathProgressResponse{
		LearningPathID: p.PathID.String(),
		Title:          p.Title,
		TotalItems:     p.TotalItems,
		CompletedItems: p.CompletedItems,
		Modules:        modules,
	}
}

func parseOptionalUUID(s *string) *uuid.UUID {
	if s == nil || *s == "" {
		return nil
	}
	id, err := uuid.Parse(*s)
	if err != nil {
		return nil
	}
	return &id
}
