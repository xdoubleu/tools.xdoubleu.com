// Package sentrytools reports Error-level slog records to Sentry.
package sentrytools

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/getsentry/sentry-go"
)

// devEnv matches every component's config.DevEnv literal; it enables Debug.
const devEnv = "development"

// LogHandler sends log records to Sentry.
type LogHandler struct {
	level   slog.Level
	handler slog.Handler
	goas    []groupOrAttrs
}

type groupOrAttrs struct {
	group string      // group name if non-empty
	attrs []slog.Attr // attrs if non-empty
}

// NewLogHandler returns a new [LogHandler]; env picks the log level.
func NewLogHandler(env string, handler slog.Handler) slog.Handler {
	level := slog.LevelInfo

	if env == devEnv {
		level = slog.LevelDebug
	}

	return &LogHandler{
		handler: handler,
		level:   level,
		goas:    []groupOrAttrs{},
	}
}

// Enabled reports whether level is enabled.
func (l *LogHandler) Enabled(_ context.Context, level slog.Level) bool {
	return level >= l.level
}

// WithAttrs adds [[]slog.Attr] to a [LogHandler].
func (l *LogHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	if len(attrs) == 0 {
		return l
	}

	l.handler = l.handler.WithAttrs(attrs)
	return l.withGroupOrAttrs(groupOrAttrs{group: "", attrs: attrs})
}

// WithGroup adds a group to a [LogHandler].
func (l *LogHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return l
	}

	l.handler = l.handler.WithGroup(name)
	return l.withGroupOrAttrs(groupOrAttrs{group: name, attrs: []slog.Attr{}})
}

func (l *LogHandler) withGroupOrAttrs(goa groupOrAttrs) slog.Handler {
	l2 := *l
	l2.goas = make([]groupOrAttrs, len(l.goas)+1)
	copy(l2.goas, l.goas)
	l2.goas[len(l2.goas)-1] = goa
	return &l2
}

// Handle handles a [slog.Record] by a [LogHandler].
func (l *LogHandler) Handle(ctx context.Context, record slog.Record) error {
	if record.Level == slog.LevelError {
		l.sendErrorToSentry(ctx, record)
	}

	return l.handler.Handle(ctx, record)
}

func (l *LogHandler) sendErrorToSentry(ctx context.Context, record slog.Record) {
	hub := sentry.GetHubFromContext(ctx)
	if hub == nil {
		return
	}

	hub.WithScope(func(scope *sentry.Scope) {
		prefix := l.setGoasTags(scope)

		captureErr := l.setRecordTags(scope, record, prefix)

		// A cancelled context is a shutdown or client abort, not a defect.
		if errors.Is(captureErr, context.Canceled) {
			return
		}

		// Transient upstream 5xx are retried by the next poll; sustained
		// outages are reported by httpclient after consecutive failures.
		if IsTransientUpstream(captureErr) {
			return
		}

		scope.SetLevel(sentry.LevelError)
		hub.CaptureException(captureErr)
	})
}

func (l *LogHandler) setGoasTags(scope *sentry.Scope) string {
	prefix := ""

	for _, goa := range l.goas {
		temporaryPrefix := prefix
		if goa.group != "" {
			temporaryPrefix = fmt.Sprintf("%s.", goa.group)
		}

		if len(goa.attrs) == 0 {
			prefix = temporaryPrefix
			continue
		}

		for _, attr := range goa.attrs {
			scope.SetTag(
				fmt.Sprintf("%s%s", temporaryPrefix, attr.Key),
				attr.Value.String(),
			)
		}
	}

	return prefix
}

func (l *LogHandler) setRecordTags(
	scope *sentry.Scope,
	record slog.Record,
	prefix string,
) error {
	// First error attr is captured; the rest become tags.
	var captureErr error
	record.Attrs(func(attr slog.Attr) bool {
		if captureErr == nil && attr.Value.Kind() == slog.KindAny {
			if err, ok := attr.Value.Any().(error); ok {
				captureErr = err
				return true
			}
		}
		scope.SetTag(
			fmt.Sprintf("%s%s", prefix, attr.Key),
			attr.Value.String(),
		)
		return true
	})

	if captureErr == nil {
		captureErr = errors.New(record.Message)
	}

	return captureErr
}
