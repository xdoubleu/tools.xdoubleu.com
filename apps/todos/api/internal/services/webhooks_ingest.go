package services

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/todos/api/internal/domain"
	"tools.xdoubleu.com/common/api/kit/database"
)

const (
	maxExternalIDRunes = 200
	maxLabelsPerTask   = 50
)

// webhookPayload is a validated envelope with trimmed strings.
type webhookPayload struct {
	externalID  string
	title       *string
	description *string
	section     *string
	labels      *[]string
	priority    *int
	comment     string
}

func parseWebhookEnvelope(env domain.WebhookEnvelope) (webhookPayload, error) {
	var p webhookPayload
	p.externalID = strings.TrimSpace(env.ExternalID)
	if utf8.RuneCountInString(p.externalID) > maxExternalIDRunes {
		return p, invalid("externalId is longer than %d characters", maxExternalIDRunes)
	}
	if env.Section != nil {
		section := strings.TrimSpace(*env.Section)
		p.section = &section
	}
	if env.Labels != nil {
		names, err := parseWebhookLabels(*env.Labels)
		if err != nil {
			return p, err
		}
		p.labels = &names
	}
	if err := parseWebhookFields(&p, env); err != nil {
		return p, err
	}
	return p, nil
}

func parseWebhookFields(p *webhookPayload, env domain.WebhookEnvelope) error {
	if env.Title != nil {
		title, err := validText("title", *env.Title, maxTitleRunes)
		if err != nil {
			return err
		}
		p.title = &title
	}
	if env.Description != nil {
		if utf8.RuneCountInString(*env.Description) > maxDescriptionRunes {
			return invalid(
				"description is longer than %d characters", maxDescriptionRunes,
			)
		}
		description := *env.Description
		p.description = &description
	}
	if env.Priority != nil {
		if *env.Priority < 0 || *env.Priority > domain.MaxPriority {
			return invalid(
				"priority must be between 0 and %d", domain.MaxPriority,
			)
		}
		priority := *env.Priority
		p.priority = &priority
	}
	if env.Comment != nil {
		comment := strings.TrimSpace(*env.Comment)
		if comment != "" {
			if utf8.RuneCountInString(comment) > maxCommentRunes {
				return invalid(
					"comment is longer than %d characters", maxCommentRunes,
				)
			}
			p.comment = comment
		}
	}
	return nil
}

func parseWebhookLabels(raw []string) ([]string, error) {
	if len(raw) > maxLabelsPerTask {
		return nil, invalid("labels has more than %d entries", maxLabelsPerTask)
	}
	names := make([]string, len(raw))
	for i, item := range raw {
		name := strings.TrimSpace(item)
		if name == "" {
			return nil, invalid("label name is required")
		}
		if utf8.RuneCountInString(name) > maxNameRunes {
			return nil, invalid(
				"label name is longer than %d characters", maxNameRunes,
			)
		}
		names[i] = name
	}
	return names, nil
}

// resolveWebhookSection reads a section by id or case-insensitive name inside
// the hook's project. An empty value clears the section.
func (s *TodosService) resolveWebhookSection(
	ctx context.Context,
	userID string,
	projectID uuid.UUID,
	raw string,
) (uuid.NullUUID, error) {
	none := uuid.NullUUID{UUID: uuid.Nil, Valid: false}
	if raw == "" {
		return none, nil
	}
	sections, err := s.repo.ListSections(
		ctx, caller(ctx, userID), uuid.NullUUID{UUID: projectID, Valid: true},
	)
	if err != nil {
		return none, err
	}
	if id, parseErr := uuid.Parse(raw); parseErr == nil {
		for _, section := range sections {
			if section.ID == id.String() {
				return uuid.NullUUID{UUID: id, Valid: true}, nil
			}
		}
	}
	for _, section := range sections {
		if strings.EqualFold(section.Name, raw) {
			id, parseErr := uuid.Parse(section.ID)
			if parseErr != nil {
				return none, parseErr
			}
			return uuid.NullUUID{UUID: id, Valid: true}, nil
		}
	}
	return none, invalid("unknown section %q", raw)
}

func taskInputFrom(t domain.Task) (domain.TaskInput, error) {
	in := domain.TaskInput{
		Title:       t.Title,
		Description: t.Description,
		ProjectID:   uuid.NullUUID{UUID: uuid.Nil, Valid: false},
		SectionID:   uuid.NullUUID{UUID: uuid.Nil, Valid: false},
		DueDate:     t.DueDate,
		Deadline:    t.Deadline,
		RecurRule:   domain.FormatRecur(t.RecurRule),
		Priority:    t.Priority,
		LabelIDs:    make([]uuid.UUID, 0, len(t.LabelIDs)),
		WebhookID:   uuid.NullUUID{UUID: uuid.Nil, Valid: false},
		ExternalID:  "",
	}
	if t.ProjectID != "" {
		id, err := uuid.Parse(t.ProjectID)
		if err != nil {
			return in, err
		}
		in.ProjectID = uuid.NullUUID{UUID: id, Valid: true}
	}
	if t.SectionID != "" {
		id, err := uuid.Parse(t.SectionID)
		if err != nil {
			return in, err
		}
		in.SectionID = uuid.NullUUID{UUID: id, Valid: true}
	}
	for _, raw := range t.LabelIDs {
		id, err := uuid.Parse(raw)
		if err != nil {
			return in, err
		}
		in.LabelIDs = append(in.LabelIDs, id)
	}
	return in, nil
}

// IngestWebhook creates or updates a task from a webhook's envelope. A non-empty
// externalId identifies the task within the hook. The hook must belong to the
// user the gateway signed in.
func (s *TodosService) IngestWebhook(
	ctx context.Context,
	userID string,
	hookID uuid.UUID,
	env domain.WebhookEnvelope,
) (domain.Task, *domain.Comment, bool, error) {
	hook, err := s.repo.GetWebhook(ctx, userID, hookID)
	if err != nil {
		return domain.Task{}, nil, false, err
	}
	payload, err := parseWebhookEnvelope(env)
	if err != nil {
		return domain.Task{}, nil, false, err
	}
	owner := hook.OwnerUserID
	projectID, err := uuid.Parse(hook.ProjectID)
	if err != nil {
		return domain.Task{}, nil, false, err
	}

	var existing domain.Task
	found := false
	if payload.externalID != "" {
		existing, err = s.repo.FindWebhookTask(
			ctx, owner, hookID, payload.externalID,
		)
		switch {
		case err == nil:
			found = true
		case errors.Is(err, database.ErrResourceNotFound):
			found = false
		default:
			return domain.Task{}, nil, false, err
		}
	}

	task, err := s.ingestWebhookTask(
		ctx, owner, hookID, projectID, payload, existing, found,
	)
	if err != nil {
		return domain.Task{}, nil, false, err
	}

	taskID, err := uuid.Parse(task.ID)
	if err != nil {
		return domain.Task{}, nil, false, err
	}
	var comment *domain.Comment
	if payload.comment != "" {
		added, addErr := s.AddComment(
			ctx, owner, taskID, hook.Name, payload.comment,
		)
		if addErr != nil {
			return domain.Task{}, nil, false, addErr
		}
		comment = &added
	}
	return task, comment, !found, nil
}

func (s *TodosService) ingestWebhookTask(
	ctx context.Context,
	owner string,
	hookID, projectID uuid.UUID,
	payload webhookPayload,
	existing domain.Task,
	found bool,
) (domain.Task, error) {
	if !found && payload.title == nil {
		return domain.Task{}, invalid("title is required")
	}
	var sectionID uuid.NullUUID
	var labelIDs []uuid.UUID
	if payload.section != nil {
		resolved, err := s.resolveWebhookSection(
			ctx, owner, projectID, *payload.section,
		)
		if err != nil {
			return domain.Task{}, err
		}
		sectionID = resolved
	}
	if payload.labels != nil {
		resolved, err := s.labelsByName(ctx, owner, *payload.labels)
		if err != nil {
			return domain.Task{}, err
		}
		labelIDs = resolved
	}

	if !found {
		return s.createWebhookTask(
			ctx, owner, hookID, projectID, payload, sectionID, labelIDs,
		)
	}
	return s.updateWebhookTask(
		ctx, owner, existing, payload, sectionID, labelIDs,
	)
}

func (s *TodosService) createWebhookTask(
	ctx context.Context,
	owner string,
	hookID, projectID uuid.UUID,
	payload webhookPayload,
	sectionID uuid.NullUUID,
	labelIDs []uuid.UUID,
) (domain.Task, error) {
	if payload.title == nil {
		return domain.Task{}, invalid("title is required")
	}
	priority := 0
	if payload.priority != nil {
		priority = *payload.priority
	}
	description := ""
	if payload.description != nil {
		description = *payload.description
	}
	in := domain.TaskInput{
		Title:       *payload.title,
		Description: description,
		ProjectID:   uuid.NullUUID{UUID: projectID, Valid: true},
		SectionID:   sectionID,
		DueDate:     nil,
		Deadline:    nil,
		RecurRule:   "",
		Priority:    priority,
		LabelIDs:    labelIDs,
		WebhookID:   uuid.NullUUID{UUID: hookID, Valid: true},
		ExternalID:  payload.externalID,
	}
	return s.CreateTask(
		ctx, owner, uuid.NullUUID{UUID: uuid.Nil, Valid: false}, in,
	)
}

func (s *TodosService) updateWebhookTask(
	ctx context.Context,
	owner string,
	existing domain.Task,
	payload webhookPayload,
	sectionID uuid.NullUUID,
	labelIDs []uuid.UUID,
) (domain.Task, error) {
	if payload.title == nil && payload.description == nil &&
		payload.section == nil && payload.labels == nil && payload.priority == nil {
		return existing, nil
	}
	in, err := taskInputFrom(existing)
	if err != nil {
		return domain.Task{}, err
	}
	if payload.title != nil {
		in.Title = *payload.title
	}
	if payload.description != nil {
		in.Description = *payload.description
	}
	if payload.section != nil {
		in.SectionID = sectionID
	}
	if payload.labels != nil {
		in.LabelIDs = labelIDs
	}
	if payload.priority != nil {
		in.Priority = *payload.priority
	}
	id, err := uuid.Parse(existing.ID)
	if err != nil {
		return domain.Task{}, err
	}
	return s.UpdateTask(ctx, owner, id, in)
}
