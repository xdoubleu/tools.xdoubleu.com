package mcp

import (
	"context"

	"google.golang.org/protobuf/proto"

	"tools.xdoubleu.com/apps/todos/api/inbound/protomap"
	todosv1 "tools.xdoubleu.com/gen/todos/v1"
)

type listCommentsArgs struct {
	TaskID string `json:"task_id" jsonschema:"task id, from todos_list_tasks"`
}

type addCommentArgs struct {
	TaskID string `json:"task_id" jsonschema:"task id, from todos_list_tasks"`
	Body   string `json:"body"    jsonschema:"comment text"`
}

func (t *tools) listComments(
	ctx context.Context, args listCommentsArgs,
) (proto.Message, error) {
	uid, err := t.userID(ctx)
	if err != nil {
		return nil, err
	}
	taskID, err := protomap.ParseID("task ID", args.TaskID)
	if err != nil {
		return nil, err
	}
	comments, err := t.todos.ListComments(ctx, uid, taskID)
	if err != nil {
		return nil, mapError(err)
	}
	pb := make([]*todosv1.Comment, len(comments))
	for i, c := range comments {
		pb[i] = protomap.Comment(c)
	}
	return &todosv1.ListCommentsResponse{Comments: pb}, nil
}

func (t *tools) addComment(
	ctx context.Context, args addCommentArgs,
) (proto.Message, error) {
	uid, err := t.userID(ctx)
	if err != nil {
		return nil, err
	}
	taskID, err := protomap.ParseID("task ID", args.TaskID)
	if err != nil {
		return nil, err
	}
	created, err := t.todos.AddComment(ctx, uid, taskID, "agent", args.Body)
	if err != nil {
		return nil, mapError(err)
	}
	return &todosv1.AddCommentResponse{Comment: protomap.Comment(created)}, nil
}
