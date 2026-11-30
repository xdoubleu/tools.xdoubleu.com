// Package connect serves the PollsService and PublicPollsService RPCs.
package connect

import (
	"context"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/polls/internal/models"
	"tools.xdoubleu.com/apps/polls/internal/services"
	pollsv1 "tools.xdoubleu.com/gen/polls/v1"
	"tools.xdoubleu.com/gen/polls/v1/pollsv1connect"
	"tools.xdoubleu.com/internal/connecttools"
	"tools.xdoubleu.com/internal/kit/constants"
	"tools.xdoubleu.com/internal/kit/contexttools"
	sharedmodels "tools.xdoubleu.com/internal/models"
)

// Handler serves the owner's RPCs, behind auth.
type Handler struct {
	polls *services.PollsService
}

func NewHandler(svc *services.PollsService) *Handler {
	return &Handler{polls: svc}
}

var _ pollsv1connect.PollsServiceHandler = (*Handler)(nil)

func callerID(ctx context.Context) (string, error) {
	user := contexttools.GetValue[sharedmodels.User](ctx, constants.UserContextKey)
	if user == nil {
		return "", connect.Errorf(connect.CodeUnauthenticated, "user not authenticated")
	}
	return user.ID, nil
}

func mapError(err error) error {
	return connecttools.MapError(
		err,
		connecttools.Code(services.ErrInvalid, connect.CodeInvalidArgument),
		connecttools.Code(models.ErrWrongSecret, connect.CodePermissionDenied),
		connecttools.Code(models.ErrPollClosed, connect.CodeFailedPrecondition),
		connecttools.Code(models.ErrPollFull, connect.CodeResourceExhausted),
	)
}

func (h *Handler) CreatePoll(
	ctx context.Context,
	req *pollsv1.CreatePollRequest,
) (*pollsv1.CreatePollResponse, error) {
	userID, err := callerID(ctx)
	if err != nil {
		return nil, err
	}
	times := make([]time.Time, 0, len(req.OptionStartsAt))
	for _, raw := range req.OptionStartsAt {
		at, parseErr := time.Parse(time.RFC3339, raw)
		if parseErr != nil {
			return nil, connect.Errorf(
				connect.CodeInvalidArgument, "option %q is not an RFC 3339 time", raw,
			)
		}
		times = append(times, at.UTC())
	}
	closesAt, err := parseDeadline(req.ClosesAt)
	if err != nil {
		return nil, err
	}
	poll, err := h.polls.CreatePoll(
		ctx, userID, req.Title, req.HideParticipants, closesAt, times,
	)
	if err != nil {
		return nil, mapError(err)
	}
	return &pollsv1.CreatePollResponse{Poll: h.pollToProto(poll, true)}, nil
}

func (h *Handler) ListPolls(
	ctx context.Context,
	_ *pollsv1.ListPollsRequest,
) (*pollsv1.ListPollsResponse, error) {
	userID, err := callerID(ctx)
	if err != nil {
		return nil, err
	}
	polls, err := h.polls.ListPolls(ctx, userID)
	if err != nil {
		return nil, mapError(err)
	}
	out := make([]*pollsv1.Poll, len(polls))
	for i, p := range polls {
		out[i] = h.pollToProto(p, false)
	}
	return &pollsv1.ListPollsResponse{Polls: out}, nil
}

func (h *Handler) GetPoll(
	ctx context.Context,
	req *pollsv1.GetPollRequest,
) (*pollsv1.GetPollResponse, error) {
	userID, err := callerID(ctx)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "invalid poll ID")
	}
	poll, err := h.polls.GetPoll(ctx, userID, id)
	if err != nil {
		return nil, mapError(err)
	}
	return &pollsv1.GetPollResponse{Poll: h.pollToProto(poll, true)}, nil
}

func (h *Handler) SetDeadline(
	ctx context.Context,
	req *pollsv1.SetDeadlineRequest,
) (*pollsv1.SetDeadlineResponse, error) {
	userID, err := callerID(ctx)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "invalid poll ID")
	}
	closesAt, err := parseDeadline(req.ClosesAt)
	if err != nil {
		return nil, err
	}
	poll, err := h.polls.SetDeadline(ctx, userID, id, closesAt)
	if err != nil {
		return nil, mapError(err)
	}
	return &pollsv1.SetDeadlineResponse{Poll: h.pollToProto(poll, true)}, nil
}

func (h *Handler) ClosePoll(
	ctx context.Context,
	req *pollsv1.ClosePollRequest,
) (*pollsv1.ClosePollResponse, error) {
	userID, err := callerID(ctx)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "invalid poll ID")
	}
	poll, err := h.polls.ClosePoll(ctx, userID, id)
	if err != nil {
		return nil, mapError(err)
	}
	return &pollsv1.ClosePollResponse{Poll: h.pollToProto(poll, true)}, nil
}

func (h *Handler) pollToProto(p models.Poll, withVotes bool) *pollsv1.Poll {
	return pollToProto(p, withVotes, h.polls.IsClosed(p))
}
