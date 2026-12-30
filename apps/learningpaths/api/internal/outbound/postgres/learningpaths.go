package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"tools.xdoubleu.com/apps/learningpaths/api/internal/domain"
	"tools.xdoubleu.com/apps/learningpaths/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/kit/api/database"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/kit/api/pagination"
)

type LearningPathsRepository struct {
	db postgres.DB
}

func textPtr(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	s := t.String
	return &s
}

func timestamptzPtr(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	v := t.Time
	return &v
}

func toTimestamptz(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{} //nolint:exhaustruct // zero value is NULL
	}
	//nolint:exhaustruct // infinity not used
	return pgtype.Timestamptz{Time: *t, Valid: true}
}

// ListForUser returns a page of the user's learning paths, top-level fields
// only.
func (r *LearningPathsRepository) ListForUser(
	ctx context.Context,
	userID string,
	limit int32,
	offset int32,
) ([]domain.LearningPath, bool, error) {
	safeLimit, sqlLimit := pagination.Clamp(limit)

	rows, err := sqlc.New(r.db).ListForUser(ctx, sqlc.ListForUserParams{
		UserID: userID,
		Limit:  int32(sqlLimit), //nolint:gosec // Clamp bounds the limit
		Offset: offset,
	})
	if err != nil {
		return nil, false, postgres.PgxErrorToHTTPError(err)
	}

	var result []domain.LearningPath
	for _, row := range rows {
		//nolint:exhaustruct // top-level fields only
		result = append(result, domain.LearningPath{
			ID:                 row.ID,
			UserID:             row.UserID,
			Title:              row.Title,
			Goal:               row.Goal,
			Routine:            row.Routine,
			CreatedAt:          row.CreatedAt.Time,
			UpdatedAt:          row.UpdatedAt.Time,
			Paused:             row.Paused,
			ModuleCount:        row.ModuleCount,
			ItemCount:          row.ItemCount,
			CompletedItemCount: row.CompletedItemCount,
		})
	}

	page, hasMore := pagination.Split(result, safeLimit)
	return page, hasMore, nil
}

func (r *LearningPathsRepository) GetByID(
	ctx context.Context,
	id uuid.UUID,
) (*domain.LearningPath, error) {
	row, err := sqlc.New(r.db).GetByID(ctx, id)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	lp := domain.LearningPath{ //nolint:exhaustruct // top-level fields only
		ID:               row.ID,
		UserID:           row.UserID,
		Title:            row.Title,
		Goal:             row.Goal,
		Routine:          row.Routine,
		CreatedAt:        row.CreatedAt.Time,
		UpdatedAt:        row.UpdatedAt.Time,
		TodoistSectionID: textPtr(row.TodoistSectionID),
		Paused:           row.Paused,
	}
	if err = json.Unmarshal(row.ReminderSchedules, &lp.ReminderSchedules); err != nil {
		return nil, err
	}
	return &lp, nil
}

// ListForSync returns all of userID's paths, top-level fields with their
// Todoist state, oldest first.
func (r *LearningPathsRepository) ListForSync(
	ctx context.Context, userID string,
) ([]domain.LearningPath, error) {
	rows, err := sqlc.New(r.db).ListForSync(ctx, userID)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}

	var result []domain.LearningPath
	for _, row := range rows {
		//nolint:exhaustruct // top-level fields only
		lp := domain.LearningPath{
			ID:               row.ID,
			UserID:           row.UserID,
			Title:            row.Title,
			Goal:             row.Goal,
			Routine:          row.Routine,
			CreatedAt:        row.CreatedAt.Time,
			UpdatedAt:        row.UpdatedAt.Time,
			TodoistSectionID: textPtr(row.TodoistSectionID),
			Paused:           row.Paused,
		}
		if err = json.Unmarshal(row.ReminderSchedules, &lp.ReminderSchedules); err != nil {
			return nil, err
		}
		result = append(result, lp)
	}
	return result, nil
}

func (r *LearningPathsRepository) Create(
	ctx context.Context,
	lp domain.LearningPath,
) (*domain.LearningPath, error) {
	schedulesJSON, err := schedulesToJSON(lp.ReminderSchedules)
	if err != nil {
		return nil, err
	}
	row, err := sqlc.New(r.db).CreatePath(ctx, sqlc.CreatePathParams{
		UserID:            lp.UserID,
		Title:             lp.Title,
		Goal:              lp.Goal,
		Routine:           lp.Routine,
		ReminderSchedules: schedulesJSON,
	})
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	lp.ID = row.ID
	lp.CreatedAt = row.CreatedAt.Time
	lp.UpdatedAt = row.UpdatedAt.Time
	return &lp, nil
}

func (r *LearningPathsRepository) Update(
	ctx context.Context,
	lp domain.LearningPath,
) error {
	schedulesJSON, err := schedulesToJSON(lp.ReminderSchedules)
	if err != nil {
		return err
	}
	err = sqlc.New(r.db).UpdatePath(ctx, sqlc.UpdatePathParams{
		ID:                lp.ID,
		Title:             lp.Title,
		Goal:              lp.Goal,
		Routine:           lp.Routine,
		UserID:            lp.UserID,
		ReminderSchedules: schedulesJSON,
	})
	return postgres.PgxErrorToHTTPError(err)
}

// schedulesToJSON encodes schedules, storing nil as '{}'.
func schedulesToJSON(schedules map[string]string) ([]byte, error) {
	if schedules == nil {
		schedules = map[string]string{}
	}
	return json.Marshal(schedules)
}

func (r *LearningPathsRepository) Delete(
	ctx context.Context,
	id uuid.UUID,
	userID string,
) error {
	err := sqlc.New(r.db).DeletePath(ctx, sqlc.DeletePathParams{
		ID:     id,
		UserID: userID,
	})
	return postgres.PgxErrorToHTTPError(err)
}

// ReplaceModules reconciles a path's modules and items in place: each row is
// matched by the content the client round-trips (title for modules, type and
// description for items), falling back to position, so an edit keeps the IDs —
// and with them recorded progress, Todoist task ids and book links. New rows
// are inserted; rows with no incoming match are deleted (items cascade). A
// matched item's completed flag is never overwritten: progress belongs to
// RecordItemProgress.
func (r *LearningPathsRepository) ReplaceModules(
	ctx context.Context,
	learningPathID uuid.UUID,
	modules []domain.Module,
) error {
	existing, err := r.GetModules(ctx, learningPathID)
	if err != nil {
		return err
	}

	q := sqlc.New(r.db)
	used := make([]bool, len(existing))
	for i := range modules {
		quizJSON, marshalErr := json.Marshal(modules[i].Quiz)
		if marshalErr != nil {
			return marshalErr
		}

		var (
			moduleID uuid.UUID
			oldItems []domain.Item
		)
		if k := matchModule(existing, used, i, &modules[i]); k >= 0 {
			used[k] = true
			moduleID = existing[k].ID
			oldItems = existing[k].Items
			err = q.UpdateModule(ctx, sqlc.UpdateModuleParams{
				ID:        moduleID,
				Title:     modules[i].Title,
				SortOrder: int32(i),
				Quiz:      quizJSON,
			})
		} else {
			moduleID, err = q.InsertModule(ctx, sqlc.InsertModuleParams{
				LearningPathID: learningPathID,
				Title:          modules[i].Title,
				SortOrder:      int32(i),
				Quiz:           quizJSON,
			})
		}
		if err != nil {
			return postgres.PgxErrorToHTTPError(err)
		}
		modules[i].ID = moduleID
		modules[i].LearningPathID = learningPathID

		if err = replaceModuleItems(
			ctx, r.db, moduleID, oldItems, modules[i].Items,
		); err != nil {
			return err
		}
	}

	// Delete modules with no incoming match; their items cascade.
	for i, m := range existing {
		if !used[i] {
			if err = q.DeleteModule(ctx, m.ID); err != nil {
				return postgres.PgxErrorToHTTPError(err)
			}
		}
	}
	return nil
}

// matchModule finds the existing module the incoming one continues: the same
// title first (the stable key the client round-trips), then the unused module
// at the same position, so a removed module's row is not taken over by the
// one that shifts into its place.
func matchModule(existing []domain.Module, used []bool, pos int, m *domain.Module) int {
	for i := range existing {
		if !used[i] && existing[i].Title == m.Title {
			return i
		}
	}
	if pos < len(existing) && !used[pos] {
		return pos
	}
	return -1
}

// replaceModuleItems reconciles a module's items: matched rows are updated in
// place, keeping their IDs and completed flags; new items are inserted with
// the caller's flag; unmatched old rows are deleted.
func replaceModuleItems(
	ctx context.Context,
	db postgres.DB,
	moduleID uuid.UUID,
	oldItems, newItems []domain.Item,
) error {
	q := sqlc.New(db)
	used := make([]bool, len(oldItems))
	for j := range newItems {
		item := &newItems[j]
		if k := matchItem(oldItems, used, j, item); k >= 0 {
			used[k] = true
			err := q.UpdateItem(ctx, sqlc.UpdateItemParams{
				ID:           oldItems[k].ID,
				Type:         item.Type,
				Description:  item.Description,
				SortOrder:    int32(j),
				LinkedBookID: item.LinkedBookID,
				Due:          item.Due,
			})
			if err != nil {
				return postgres.PgxErrorToHTTPError(err)
			}
			item.ID = oldItems[k].ID
			item.ModuleID = moduleID
			continue
		}

		id, err := q.InsertItem(ctx, sqlc.InsertItemParams{
			ModuleID:     moduleID,
			Type:         item.Type,
			Description:  item.Description,
			SortOrder:    int32(j),
			Completed:    item.Completed,
			LinkedBookID: item.LinkedBookID,
			Due:          item.Due,
		})
		if err != nil {
			return postgres.PgxErrorToHTTPError(err)
		}
		item.ID = id
		item.ModuleID = moduleID
	}

	for i, old := range oldItems {
		if !used[i] {
			if err := q.DeleteItem(ctx, old.ID); err != nil {
				return postgres.PgxErrorToHTTPError(err)
			}
		}
	}
	return nil
}

// matchItem finds the old item the incoming one continues: same type and
// description first (the stable key the client round-trips), then the unused
// item at the same position.
func matchItem(oldItems []domain.Item, used []bool, pos int, item *domain.Item) int {
	for i := range oldItems {
		if !used[i] && oldItems[i].Type == item.Type &&
			oldItems[i].Description == item.Description {
			return i
		}
	}
	if pos < len(oldItems) && !used[pos] {
		return pos
	}
	return -1
}

func (r *LearningPathsRepository) GetModules(
	ctx context.Context,
	learningPathID uuid.UUID,
) ([]domain.Module, error) {
	rows, err := sqlc.New(r.db).ListModules(ctx, learningPathID)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}

	var modules []domain.Module
	for _, row := range rows {
		m := domain.Module{ //nolint:exhaustruct // items and quiz filled below
			ID:             row.ID,
			LearningPathID: row.LearningPathID,
			Title:          row.Title,
			SortOrder:      int(row.SortOrder),
		}
		if len(row.Quiz) > 0 {
			if jsonErr := json.Unmarshal(row.Quiz, &m.Quiz); jsonErr != nil {
				return nil, jsonErr
			}
		}
		modules = append(modules, m)
	}

	items, err := r.getItemsForPath(ctx, learningPathID)
	if err != nil {
		return nil, err
	}
	for i := range modules {
		modules[i].Items = items[modules[i].ID]
	}

	return modules, nil
}

// getItemsForPath fetches all of a path's items in one query, by module_id.
func (r *LearningPathsRepository) getItemsForPath(
	ctx context.Context,
	learningPathID uuid.UUID,
) (map[uuid.UUID][]domain.Item, error) {
	rows, err := sqlc.New(r.db).ListItemsForPath(ctx, learningPathID)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}

	result := map[uuid.UUID][]domain.Item{}
	for _, row := range rows {
		item := domain.Item{ //nolint:exhaustruct // resolved fields left nil
			ID:            row.ID,
			ModuleID:      row.ModuleID,
			Type:          row.Type,
			Description:   row.Description,
			SortOrder:     int(row.SortOrder),
			Completed:     row.Completed,
			LinkedBookID:  row.LinkedBookID,
			TodoistTaskID: textPtr(row.TodoistTaskID),
			Due:           row.Due,
		}
		result[item.ModuleID] = append(result[item.ModuleID], item)
	}
	return result, nil
}

func (r *LearningPathsRepository) ReplaceResources(
	ctx context.Context,
	learningPathID uuid.UUID,
	resources []domain.Resource,
) error {
	q := sqlc.New(r.db)
	if err := q.DeleteResources(ctx, learningPathID); err != nil {
		return postgres.PgxErrorToHTTPError(err)
	}

	if len(resources) == 0 {
		return nil
	}

	for i, resource := range resources {
		resourceID, err := q.InsertResource(ctx, sqlc.InsertResourceParams{
			LearningPathID:   learningPathID,
			Text:             resource.Text,
			SortOrder:        int32(i),
			LinkedBookID:     resource.LinkedBookID,
			LinkedFeedItemID: resource.LinkedFeedItemID,
		})
		if err != nil {
			return postgres.PgxErrorToHTTPError(err)
		}
		resources[i].ID = resourceID
		resources[i].LearningPathID = learningPathID
	}
	return nil
}

func (r *LearningPathsRepository) GetResources(
	ctx context.Context,
	learningPathID uuid.UUID,
) ([]domain.Resource, error) {
	rows, err := sqlc.New(r.db).ListResources(ctx, learningPathID)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}

	var resources []domain.Resource
	for _, row := range rows {
		//nolint:exhaustruct // resolved fields left nil
		resources = append(resources, domain.Resource{
			ID:               row.ID,
			LearningPathID:   row.LearningPathID,
			Text:             row.Text,
			SortOrder:        int(row.SortOrder),
			LinkedBookID:     row.LinkedBookID,
			LinkedFeedItemID: row.LinkedFeedItemID,
		})
	}
	return resources, nil
}

// RecordItemProgress sets an item's completed flag, scoped to userID's paths.
// Returns database.ErrResourceNotFound when not found or not owned.
func (r *LearningPathsRepository) RecordItemProgress(
	ctx context.Context,
	itemID uuid.UUID,
	userID string,
	completed bool,
) error {
	n, err := sqlc.New(r.db).RecordItemProgress(ctx, sqlc.RecordItemProgressParams{
		Completed: completed,
		ID:        itemID,
		UserID:    userID,
	})
	if err != nil {
		return postgres.PgxErrorToHTTPError(err)
	}
	if n == 0 {
		return database.ErrResourceNotFound
	}
	return nil
}

// GetItemForUser returns an owned item's description/type plus its path's
// title (404 on foreign ownership).
func (r *LearningPathsRepository) GetItemForUser(
	ctx context.Context, itemID uuid.UUID, userID string,
) (*domain.ItemForTask, error) {
	row, err := sqlc.New(r.db).GetItemForUser(ctx, sqlc.GetItemForUserParams{
		ID:     itemID,
		UserID: userID,
	})
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return &domain.ItemForTask{
		Item: domain.Item{ //nolint:exhaustruct // resolved fields left nil
			ID:           row.ID,
			ModuleID:     row.ModuleID,
			Type:         row.Type,
			Description:  row.Description,
			SortOrder:    int(row.SortOrder),
			Completed:    row.Completed,
			LinkedBookID: row.LinkedBookID,
			Due:          row.Due,
		},
		PathTitle: row.PathTitle,
	}, nil
}

// GetPathIDForItem returns the id of the path that owns itemID for userID,
// scoped so a foreign item reads as not found.
func (r *LearningPathsRepository) GetPathIDForItem(
	ctx context.Context, itemID uuid.UUID, userID string,
) (uuid.UUID, error) {
	pathID, err := sqlc.New(r.db).GetPathIDForItem(
		ctx,
		sqlc.GetPathIDForItemParams{ID: itemID, UserID: userID},
	)
	if err != nil {
		return uuid.UUID{}, postgres.PgxErrorToHTTPError(err)
	}
	return pathID, nil
}

// SetItemTodoistTaskID stores/clears the Todoist task id for an item.
func (r *LearningPathsRepository) SetItemTodoistTaskID(
	ctx context.Context, itemID uuid.UUID, taskID string,
) error {
	err := sqlc.New(r.db).SetItemTodoistTaskID(ctx, sqlc.SetItemTodoistTaskIDParams{
		TodoistTaskID: pgtype.Text{String: taskID, Valid: true},
		ID:            itemID,
	})
	return postgres.PgxErrorToHTTPError(err)
}

// SetTodoistSectionID stores/clears a path's section in the user's project.
func (r *LearningPathsRepository) SetTodoistSectionID(
	ctx context.Context, pathID uuid.UUID, sectionID string,
) error {
	err := sqlc.New(r.db).SetTodoistSectionID(ctx, sqlc.SetTodoistSectionIDParams{
		Column1: sectionID,
		ID:      pathID,
	})
	return postgres.PgxErrorToHTTPError(err)
}

// GetUserTodoistProjectID returns userID's shared project id, or "" if none.
func (r *LearningPathsRepository) GetUserTodoistProjectID(
	ctx context.Context, userID string,
) (string, error) {
	projectID, err := sqlc.New(r.db).GetUserTodoistProjectID(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return projectID, postgres.PgxErrorToHTTPError(err)
}

// SetUserTodoistProjectID stores userID's shared project id.
func (r *LearningPathsRepository) SetUserTodoistProjectID(
	ctx context.Context, userID, projectID string,
) error {
	err := sqlc.New(r.db).SetUserTodoistProjectID(
		ctx,
		sqlc.SetUserTodoistProjectIDParams{UserID: userID, ProjectID: projectID},
	)
	return postgres.PgxErrorToHTTPError(err)
}

// ListSyncUserIDs returns every user with at least one learning path.
func (r *LearningPathsRepository) ListSyncUserIDs(
	ctx context.Context,
) ([]string, error) {
	rows, err := r.db.Query(ctx, `
		SELECT DISTINCT user_id
		FROM learningpaths.learning_paths
		ORDER BY user_id`,
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			return nil, postgres.PgxErrorToHTTPError(err)
		}
		ids = append(ids, id)
	}
	return ids, postgres.PgxErrorToHTTPError(rows.Err())
}

// SetPaused stores whether userID's path is paused.
func (r *LearningPathsRepository) SetPaused(
	ctx context.Context, id uuid.UUID, userID string, paused bool,
) error {
	err := sqlc.New(r.db).SetPaused(ctx, sqlc.SetPausedParams{
		ID:     id,
		UserID: userID,
		Paused: paused,
	})
	return postgres.PgxErrorToHTTPError(err)
}
