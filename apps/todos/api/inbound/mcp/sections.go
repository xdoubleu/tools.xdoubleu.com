package mcp

import (
	"context"
)

//nolint:lll // struct tags can't wrap
type listSectionsArgs struct {
	ProjectID string `json:"project_id,omitempty" jsonschema:"only sections of this project, from todos_list_projects"`
}

//nolint:lll // struct tags can't wrap
type createSectionArgs struct {
	ID        string `json:"id,omitempty"       jsonschema:"chosen id, so a repeat adds nothing"`
	ProjectID string `json:"project_id"         jsonschema:"project id, from todos_list_projects"`
	Name      string `json:"name"               jsonschema:"section name"`
	Position  int32  `json:"position,omitempty" jsonschema:"sort position, lowest first"`
}

//nolint:lll // struct tags can't wrap
type updateSectionArgs struct {
	ID       string  `json:"id"                 jsonschema:"section id, from todos_list_sections"`
	Name     *string `json:"name,omitempty"     jsonschema:"new section name"`
	Position *int32  `json:"position,omitempty" jsonschema:"new sort position, lowest first"`
}

type deleteSectionArgs struct {
	ID string `json:"id" jsonschema:"section id, from todos_list_sections"`
}

func (t *tools) listSections(
	ctx context.Context, args listSectionsArgs,
) (any, error) {
	uid, err := t.userID(ctx)
	if err != nil {
		return nil, err
	}
	project, err := parseOptionalID("project ID", args.ProjectID)
	if err != nil {
		return nil, err
	}
	sections, err := t.todos.ListSections(ctx, uid, project)
	if err != nil {
		return nil, mapError(err)
	}
	out := make([]Section, len(sections))
	for i, s := range sections {
		out[i] = sectionFrom(s)
	}
	return &ListSectionsResponse{Sections: out}, nil
}

func (t *tools) createSection(
	ctx context.Context, args createSectionArgs,
) (any, error) {
	uid, err := t.userID(ctx)
	if err != nil {
		return nil, err
	}
	projectID, err := parseID("project ID", args.ProjectID)
	if err != nil {
		return nil, err
	}
	id, err := parseOptionalID("section ID", args.ID)
	if err != nil {
		return nil, err
	}
	created, err := t.todos.CreateSection(
		ctx, uid, id, projectID, args.Name, int(args.Position),
	)
	if err != nil {
		return nil, mapError(err)
	}
	return &CreateSectionResponse{Section: sectionFrom(created)}, nil
}

func (t *tools) updateSection(
	ctx context.Context, args updateSectionArgs,
) (any, error) {
	uid, err := t.userID(ctx)
	if err != nil {
		return nil, err
	}
	id, err := parseID("section ID", args.ID)
	if err != nil {
		return nil, err
	}
	current, err := t.todos.GetSection(ctx, uid, id)
	if err != nil {
		return nil, mapError(err)
	}
	name, position := current.Name, current.Position
	if args.Name != nil {
		name = *args.Name
	}
	if args.Position != nil {
		position = int(*args.Position)
	}
	updated, err := t.todos.UpdateSection(ctx, uid, id, name, position)
	if err != nil {
		return nil, mapError(err)
	}
	return &UpdateSectionResponse{Section: sectionFrom(updated)}, nil
}

func (t *tools) deleteSection(
	ctx context.Context, args deleteSectionArgs,
) (any, error) {
	uid, err := t.userID(ctx)
	if err != nil {
		return nil, err
	}
	id, err := parseID("section ID", args.ID)
	if err != nil {
		return nil, err
	}
	if err = t.todos.DeleteSection(ctx, uid, id); err != nil {
		return nil, mapError(err)
	}
	return &DeleteSectionResponse{}, nil
}
