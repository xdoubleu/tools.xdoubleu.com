package connect

import (
	"context"

	"connectrpc.com/connect/v2"

	factoryv1 "tools.xdoubleu.com/gen/factory/v1"
	"tools.xdoubleu.com/gen/factory/v1/factoryv1connect"
	"tools.xdoubleu.com/internal/kit/constants"
	"tools.xdoubleu.com/internal/kit/contexttools"
	sharedmodels "tools.xdoubleu.com/internal/models"
	"tools.xdoubleu.com/internal/platform/factory/internal/models"
	"tools.xdoubleu.com/internal/platform/factory/internal/services"
	"tools.xdoubleu.com/internal/platform/factory/present"
)

type reportConnectHandler struct {
	app *Deps
}

var _ factoryv1connect.ReportServiceHandler = (*reportConnectHandler)(nil)

func (h *reportConnectHandler) ReportProblem(
	ctx context.Context,
	req *factoryv1.ReportProblemRequest,
) (*factoryv1.ReportProblemResponse, error) {
	user := contexttools.GetValue[sharedmodels.User](ctx, constants.UserContextKey)
	if user == nil || user.Role == sharedmodels.RoleAgent {
		return nil, connect.NewError(
			connect.CodeUnauthenticated, "user not authenticated",
		)
	}
	actor := models.Actor{
		Kind:    models.ActorHuman,
		ID:      user.ID,
		Browser: false,
		Admin:   false,
		Via:     "",
	}
	c := req.Context
	if c == nil {
		c = &factoryv1.ReportContext{}
	}
	in := services.ReportInput{
		Kind: reportKindFromProto(req.Kind),
		Text: req.Text,
		Context: services.ReportContext{
			App: c.App, Route: c.Route, Trail: c.Trail, ReplayURL: c.ReplayUrl,
			Viewport: c.Viewport, UserAgent: c.UserAgent, Mobile: c.Mobile,
		},
	}
	task, err := h.app.Services.Reports.Report(ctx, actor, in)
	if err != nil {
		return nil, present.MapError(err)
	}
	return &factoryv1.ReportProblemResponse{TaskId: models.TaskRef(task.Number)}, nil
}

// reportKindFromProto maps unspecified to "", which the service rejects.
func reportKindFromProto(k factoryv1.ReportKind) services.ReportKind {
	switch k {
	case factoryv1.ReportKind_REPORT_KIND_BUG:
		return services.ReportBug
	case factoryv1.ReportKind_REPORT_KIND_IDEA:
		return services.ReportIdea
	case factoryv1.ReportKind_REPORT_KIND_UNSPECIFIED:
		return ""
	}
	return ""
}
