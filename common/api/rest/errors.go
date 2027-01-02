package rest

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"tools.xdoubleu.com/common/api/kit/database"
)

// Status is the HTTP status that goes with an app's own error.
type Status struct {
	Err    error
	Status int
}

// Errors turns errors of an app's services into answers.
type Errors struct {
	logger *slog.Logger
	known  []Status
}

// NewErrors knows the app's own errors, and those of the database.
func NewErrors(logger *slog.Logger, own ...Status) Errors {
	return Errors{logger: logger, known: append(own,
		Status{Err: database.ErrResourceNotFound, Status: http.StatusNotFound},
		Status{Err: database.ErrResourceConflict, Status: http.StatusConflict},
	)}
}

// Answer returns the answer for err. An unknown error is logged, and the visitor
// only hears that something went wrong.
func (e Errors) Answer(ctx context.Context, err error) error {
	for _, known := range e.known {
		if errors.Is(err, known.Err) {
			return huma.NewError(known.Status, err.Error())
		}
	}
	e.logger.ErrorContext(ctx, "request failed", slog.Any("error", err))
	return huma.NewError(http.StatusInternalServerError, "internal error")
}
