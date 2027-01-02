package services

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/todos/api/internal/domain"
)

// ParseQuickAdd previews what QuickAdd would read from input, without storing
// anything. today is the caller's local date; the zero time means the server's.
func (s *TodosService) ParseQuickAdd(input string, today time.Time) domain.QuickParse {
	return domain.ParseQuickAdd(input, s.day(today))
}

func (s *TodosService) day(today time.Time) time.Time {
	if today.IsZero() {
		today = s.now().UTC()
	}
	return time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
}

// QuickAdd creates a task from input. Unknown #project and @label names are
// created. A valid id makes a replayed add idempotent.
func (s *TodosService) QuickAdd(
	ctx context.Context,
	userID string,
	id uuid.NullUUID,
	input string,
	today time.Time,
) (domain.Task, error) {
	p := domain.ParseQuickAdd(input, s.day(today))
	in := domain.TaskInput{
		Title:       p.Title,
		Description: "",
		ProjectID:   uuid.NullUUID{UUID: uuid.Nil, Valid: false},
		SectionID:   uuid.NullUUID{UUID: uuid.Nil, Valid: false},
		DueDate:     p.Due,
		Deadline:    p.Deadline,
		RecurRule:   domain.FormatRecur(p.RecurRule),
		Priority:    p.Priority,
		LabelIDs:    nil,
		WebhookID:   uuid.NullUUID{UUID: uuid.Nil, Valid: false},
		ExternalID:  "",
	}
	// Validate before creating projects and labels the task would not use.
	if _, err := normalizeTask(in); err != nil {
		return domain.Task{}, err
	}

	if p.Project != "" {
		id, err := s.projectByName(ctx, userID, p.Project)
		if err != nil {
			return domain.Task{}, err
		}
		in.ProjectID = uuid.NullUUID{UUID: id, Valid: true}
	}
	if len(p.Labels) > 0 {
		ids, err := s.labelsByName(ctx, userID, p.Labels)
		if err != nil {
			return domain.Task{}, err
		}
		in.LabelIDs = ids
	}
	return s.CreateTask(ctx, userID, id, in)
}

func (s *TodosService) projectByName(
	ctx context.Context,
	userID, name string,
) (uuid.UUID, error) {
	projects, err := s.repo.ListProjects(ctx, caller(ctx, userID))
	if err != nil {
		return uuid.Nil, err
	}
	for _, p := range projects {
		if strings.EqualFold(p.Name, name) {
			return uuid.Parse(p.ID)
		}
	}
	created, err := s.CreateLockedProject(
		ctx, userID, uuid.NullUUID{UUID: uuid.Nil, Valid: false}, name, "",
	)
	if err != nil {
		return uuid.Nil, err
	}
	return uuid.Parse(created.ID)
}

func (s *TodosService) labelsByName(
	ctx context.Context,
	userID string,
	names []string,
) ([]uuid.UUID, error) {
	labels, err := s.repo.ListLabels(ctx, caller(ctx, userID))
	if err != nil {
		return nil, err
	}
	byName := make(map[string]string, len(labels))
	for _, l := range labels {
		byName[strings.ToLower(l.Name)] = l.ID
	}
	ids := make([]uuid.UUID, 0, len(names))
	for _, name := range names {
		raw, ok := byName[strings.ToLower(name)]
		if !ok {
			created, createErr := s.CreateLabel(
				ctx, userID, uuid.NullUUID{UUID: uuid.Nil, Valid: false}, name, "",
			)
			if createErr != nil {
				return nil, createErr
			}
			raw = created.ID
			byName[strings.ToLower(name)] = raw
		}
		id, parseErr := uuid.Parse(raw)
		if parseErr != nil {
			return nil, parseErr
		}
		ids = append(ids, id)
	}
	return ids, nil
}
