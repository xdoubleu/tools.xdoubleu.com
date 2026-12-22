package connect

import (
	"context"
	"time"

	"connectrpc.com/connect/v2"

	factoryv1 "tools.xdoubleu.com/gen/factory/v1"
	"tools.xdoubleu.com/gen/factory/v1/factoryv1connect"
	"tools.xdoubleu.com/internal/platform/factory/internal/services"
)

type monitoringHandler struct {
	app *Deps
}

var _ factoryv1connect.MonitoringServiceHandler = (*monitoringHandler)(nil)

func (h *monitoringHandler) GetMonitoring(
	ctx context.Context,
	_ *factoryv1.GetMonitoringRequest,
) (*factoryv1.GetMonitoringResponse, error) {
	actor, err := actorFrom(ctx)
	if err != nil {
		return nil, err
	}
	if !actor.Admin {
		return nil, connect.NewError(connect.CodePermissionDenied, "admins only")
	}
	return protoMonitoring(h.app.Monitor.Report(ctx)), nil
}

func protoMonitoring(rep services.MonitorReport) *factoryv1.GetMonitoringResponse {
	sections := make([]*factoryv1.MonitoringSection, len(rep.Sections))
	for i, sec := range rep.Sections {
		issues := make([]*factoryv1.MonitoringIssue, len(sec.Issues))
		for j, is := range sec.Issues {
			issues[j] = &factoryv1.MonitoringIssue{
				Title: is.Title, Severity: is.Severity, Link: is.Link,
				Since: is.Since.Format(time.RFC3339),
			}
		}
		sections[i] = &factoryv1.MonitoringSection{
			Name: sec.Name, Error: sec.Error, Issues: issues,
		}
	}
	return &factoryv1.GetMonitoringResponse{
		Count:    int32(rep.Count), //nolint:gosec // a handful of issues
		Sections: sections,
	}
}
