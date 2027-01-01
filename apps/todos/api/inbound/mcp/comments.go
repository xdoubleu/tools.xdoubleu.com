package mcp

import (
	"context"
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
) (any, error) {
	uid, err := t.userID(ctx)
	if err != nil {
		return nil, err
	}
	taskID, err := parseID("task ID", args.TaskID)
	if err != nil {
		return nil, err
	}
	comments, err := t.todos.ListComments(ctx, uid, taskID)
	if err != nil {
		return nil, mapError(err)
	}
	out := make([]Comment, len(comments))
	for i, c := range comments {
		out[i] = commentFrom(c)
	}
	return &ListCommentsResponse{Comments: out}, nil
}

func (t *tools) addComment(
	ctx context.Context, args addCommentArgs,
) (any, error) {
	uid, err := t.userID(ctx)
	if err != nil {
		return nil, err
	}
	taskID, err := parseID("task ID", args.TaskID)
	if err != nil {
		return nil, err
	}
	created, err := t.todos.AddComment(ctx, uid, taskID, uid, args.Body)
	if err != nil {
		return nil, mapError(err)
	}
	return &AddCommentResponse{Comment: commentFrom(created)}, nil
}
