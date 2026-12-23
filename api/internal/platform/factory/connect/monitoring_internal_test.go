package connect

import (
	"context"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	factoryv1 "tools.xdoubleu.com/gen/factory/v1"
	shareddomain "tools.xdoubleu.com/internal/domain"
	"tools.xdoubleu.com/internal/kit/constants"
	"tools.xdoubleu.com/internal/platform/factory/internal/services"
)

type staticSource struct{ err error }

func (staticSource) Name() string { return "Static" }

func (s staticSource) Issues(context.Context) ([]services.Issue, error) {
	return []services.Issue{{
		Title: "t", Severity: services.SeverityWarning, Link: "https://x.test",
		Since: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
	}}, s.err
}

func userWithRole(role shareddomain.Role) shareddomain.User {
	var u shareddomain.User
	u.Role = role
	return u
}

func monitoringDeps(src services.MonitorSource) *Deps {
	return &Deps{
		Services: nil, Logger: nil, HeartbeatHold: 0, StepUp: nil,
		Monitor: &services.Monitor{Sources: []services.MonitorSource{src}},
		WebDir:  "",
	}
}

func TestGetMonitoringReturnsTheReportToAnAdmin(t *testing.T) {
	h := &monitoringHandler{app: monitoringDeps(staticSource{err: nil})}
	ctx := context.WithValue(t.Context(), constants.UserContextKey,
		userWithRole(shareddomain.RoleAdmin))

	res, err := h.GetMonitoring(ctx, &factoryv1.GetMonitoringRequest{})

	require.NoError(t, err)
	assert.Equal(t, int32(1), res.Count)
	require.Len(t, res.Sections, 1)
	assert.Equal(t, "Static", res.Sections[0].Name)
	assert.Equal(t, "2026-12-01T00:00:00Z", res.Sections[0].Issues[0].Since)
}

func TestGetMonitoringRefusesEveryoneButAdmins(t *testing.T) {
	h := &monitoringHandler{app: monitoringDeps(staticSource{err: nil})}

	_, err := h.GetMonitoring(t.Context(), &factoryv1.GetMonitoringRequest{})
	require.Error(t, err)

	ctx := context.WithValue(t.Context(), constants.UserContextKey,
		userWithRole(shareddomain.RoleUser))
	_, err = h.GetMonitoring(ctx, &factoryv1.GetMonitoringRequest{})
	assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
}
