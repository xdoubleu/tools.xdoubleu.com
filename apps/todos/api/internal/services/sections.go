package services

import (
	"context"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/todos/api/internal/domain"
)

// validateTaskSection checks that a task's section belongs to the caller and
// to the task's project.
func (s *TodosService) validateTaskSection(
	ctx context.Context, userID string, in domain.TaskInput,
) error {
	if !in.SectionID.Valid {
		return nil
	}
	if !in.ProjectID.Valid {
		return invalid("a section requires a project")
	}
	section, err := s.repo.GetSection(ctx, caller(ctx, userID), in.SectionID.UUID)
	if err != nil {
		return err
	}
	if section.ProjectID != in.ProjectID.UUID.String() {
		return invalid("section belongs to another project")
	}
	return nil
}

func (s *TodosService) ListSections(
	ctx context.Context,
	userID string,
	projectID uuid.NullUUID,
) ([]domain.Section, error) {
	return s.repo.ListSections(ctx, caller(ctx, userID), projectID)
}

func (s *TodosService) GetSection(
	ctx context.Context,
	userID string,
	id uuid.UUID,
) (domain.Section, error) {
	return s.repo.GetSection(ctx, caller(ctx, userID), id)
}

func (s *TodosService) CreateSection(
	ctx context.Context,
	userID string,
	id uuid.NullUUID,
	projectID uuid.UUID,
	name string,
	position int,
) (domain.Section, error) {
	if projectID == uuid.Nil {
		return domain.Section{}, invalid("projectId is required")
	}
	name, err := validText("name", name, maxNameRunes)
	if err != nil {
		return domain.Section{}, err
	}
	return s.repo.CreateSection(ctx, caller(ctx, userID), id, projectID, name, position)
}

func (s *TodosService) UpdateSection(
	ctx context.Context,
	userID string,
	id uuid.UUID,
	name string,
	position int,
) (domain.Section, error) {
	name, err := validText("name", name, maxNameRunes)
	if err != nil {
		return domain.Section{}, err
	}
	return s.repo.UpdateSection(ctx, caller(ctx, userID), id, name, position)
}

func (s *TodosService) DeleteSection(
	ctx context.Context,
	userID string,
	id uuid.UUID,
) error {
	return s.repo.DeleteSection(ctx, caller(ctx, userID), id)
}
