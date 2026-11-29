package services

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/google/uuid"

	"tools.xdoubleu.com/internal/platform/factory/internal/models"
)

// ReporterMail emails a user who reported a problem.
type ReporterMail struct {
	// Email is the address of a user, empty when they have none.
	Email func(ctx context.Context, userID string) (string, error)
	// Send queues the email.
	Send   func(to, subject, body string)
	WebURL string
}

// reporterNotices emails the reporter of a task once, when it moves to Done.
// Every move goes through the store, so no path to Done is missed.
type reporterNotices struct {
	TaskStore
	mail ReporterMail
}

// NotifyReporters wraps store so a move to Done emails the task's reporter,
// once however often the task is reopened. Without mail it returns store.
func NotifyReporters(store TaskStore, mail ReporterMail) TaskStore {
	if mail.Email == nil || mail.Send == nil {
		return store
	}
	return reporterNotices{TaskStore: store, mail: mail}
}

func (n reporterNotices) Move(
	ctx context.Context,
	id uuid.UUID,
	status models.Status,
) (*models.Task, error) {
	task, err := n.TaskStore.Move(ctx, id, status)
	if err != nil || status != models.StatusDone {
		return task, err
	}
	// The move is done: a failure to tell the reporter must not undo or fail it.
	reporter, claimed, err := n.ClaimReporterNotice(ctx, id)
	if err != nil || !claimed {
		if err != nil {
			slog.WarnContext(ctx, "factory: claiming the reporter notice failed",
				slog.String("task_id", id.String()), slog.Any("error", err))
		}
		return task, nil
	}
	to, err := n.mail.Email(ctx, reporter)
	if err != nil || to == "" {
		slog.WarnContext(ctx, "factory: no address to tell the reporter",
			slog.String("task_id", id.String()), slog.Any("error", err))
		return task, nil
	}
	n.mail.Send(to, "Your report was handled: "+task.Title, fmt.Sprintf(
		"The problem you reported is done:\n\n%s\n\nThanks for telling us. "+
			"See the app at %s",
		task.Title, n.mail.WebURL))
	return task, nil
}
