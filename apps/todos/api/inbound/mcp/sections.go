package mcp

import (
	"context"

	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"

	"tools.xdoubleu.com/apps/todos/api/inbound/protomap"
	todosv1 "tools.xdoubleu.com/gen/todos/v1"
)

//nolint:lll // struct tags can't wrap
type listSectionsArgs struct {
	ProjectID string `json:"project_id,omitempty" jsonschema:"only sections of this project, from todos_list_projects"`
}

//nolint:lll // struct tags can't wrap
type createSectionArgs struct {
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
) (proto.Message, error) {
	uid, err := t.userID(ctx)
	if err != nil {
		return nil, err
	}
	project, err := protomap.ParseOptionalID("project ID", args.ProjectID)
	if err != nil {
		return nil, err
	}
	sections, err := t.todos.ListSections(ctx, uid, project)
	if err != nil {
		return nil, mapError(err)
	}
	pb := make([]*todosv1.Section, len(sections))
	for i, s := range sections {
		pb[i] = protomap.Section(s)
	}
	return &todosv1.ListSectionsResponse{Sections: pb}, nil
}

func (t *tools) createSection(
	ctx context.Context, args createSectionArgs,
) (proto.Message, error) {
	uid, err := t.userID(ctx)
	if err != nil {
		return nil, err
	}
	projectID, err := protomap.ParseID("project ID", args.ProjectID)
	if err != nil {
		return nil, err
	}
	created, err := t.todos.CreateSection(
		ctx, uid, uuid.NullUUID{UUID: uuid.Nil, Valid: false}, projectID,
		args.Name, int(args.Position),
	)
	if err != nil {
		return nil, mapError(err)
	}
	return &todosv1.CreateSectionResponse{Section: protomap.Section(created)}, nil
}

func (t *tools) updateSection(
	ctx context.Context, args updateSectionArgs,
) (proto.Message, error) {
	uid, err := t.userID(ctx)
	if err != nil {
		return nil, err
	}
	id, err := protomap.ParseID("section ID", args.ID)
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
	return &todosv1.UpdateSectionResponse{Section: protomap.Section(updated)}, nil
}

func (t *tools) deleteSection(
	ctx context.Context, args deleteSectionArgs,
) (proto.Message, error) {
	uid, err := t.userID(ctx)
	if err != nil {
		return nil, err
	}
	id, err := protomap.ParseID("section ID", args.ID)
	if err != nil {
		return nil, err
	}
	if err = t.todos.DeleteSection(ctx, uid, id); err != nil {
		return nil, mapError(err)
	}
	return &todosv1.DeleteSectionResponse{}, nil
}
