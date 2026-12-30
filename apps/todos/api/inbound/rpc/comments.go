package rpc

import (
	"context"

	"tools.xdoubleu.com/apps/todos/api/inbound/protomap"
	todosv1 "tools.xdoubleu.com/gen/todos/v1"
)

func (h *Handler) ListComments(
	ctx context.Context,
	req *todosv1.ListCommentsRequest,
) (*todosv1.ListCommentsResponse, error) {
	userID, err := callerID(ctx)
	if err != nil {
		return nil, err
	}
	taskID, err := protomap.ParseID("task ID", req.TaskId)
	if err != nil {
		return nil, err
	}
	comments, err := h.todos.ListComments(ctx, userID, taskID)
	if err != nil {
		return nil, mapError(err)
	}
	pb := make([]*todosv1.Comment, len(comments))
	for i, c := range comments {
		pb[i] = protomap.Comment(c)
	}
	return &todosv1.ListCommentsResponse{Comments: pb}, nil
}

func (h *Handler) AddComment(
	ctx context.Context,
	req *todosv1.AddCommentRequest,
) (*todosv1.AddCommentResponse, error) {
	userID, err := callerID(ctx)
	if err != nil {
		return nil, err
	}
	taskID, err := protomap.ParseID("task ID", req.TaskId)
	if err != nil {
		return nil, err
	}
	c, err := h.todos.AddComment(ctx, userID, taskID, userID, req.Body)
	if err != nil {
		return nil, mapError(err)
	}
	return &todosv1.AddCommentResponse{Comment: protomap.Comment(c)}, nil
}
