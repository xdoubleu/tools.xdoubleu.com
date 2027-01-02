package mcp

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/trains/api/internal/outbound/irail/irailtest"
	trainsdb "tools.xdoubleu.com/apps/trains/api/internal/outbound/postgres"
	"tools.xdoubleu.com/apps/trains/api/internal/services"
	shareddomain "tools.xdoubleu.com/common/api/domain"
	"tools.xdoubleu.com/common/api/kit/constants"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
	"tools.xdoubleu.com/common/api/mcptools"
	"tools.xdoubleu.com/common/api/testhelper"
)

type noTopics struct{}

func (noTopics) EnsureTopic(string) {}

// TestMCPTools exercises the tool wrappers over the recorded iRail responses.
//
//nolint:exhaustruct // zero values are the point of these tests
func TestMCPTools(t *testing.T) {
	cfg := testhelper.NewTestConfig()
	var pg postgres.DB = testhelper.ConnectTestDB(cfg.DBDsn)

	const mcpUserID = "mcp-trains-user"
	svc := services.New(irailtest.NewFixtureClient(t), trainsdb.New(pg).SavedCommutes)
	svc.WatchJourneys(noTopics{})

	ctx := context.WithValue(
		context.Background(),
		constants.UserContextKey,
		//nolint:exhaustruct // only ID and AppAccess matter for the gate
		shareddomain.User{
			ID: mcpUserID, Role: shareddomain.RoleUser,
			AppAccess: []string{mcpAppName}, Groups: []string{mcpAppName},
		},
	)
	h := &tools{svc: svc}

	msg, err := h.mcpSearchStations(ctx, mcpSearchStationsArgs{Query: "brussel-noord"})
	require.NoError(t, err)
	assert.Contains(t, mcpJSON(t, msg), "Bruxelles-Nord",
		"the tool reports every language's name")

	//nolint:exhaustruct // time defaults to now
	msg, err = h.mcpSearchJourneys(ctx, mcpSearchJourneysArgs{
		OriginStopID:      "008812005",
		DestinationStopID: "008841004",
	})
	require.NoError(t, err)
	assert.Contains(t, mcpJSON(t, msg), "journey_id")

	t0 := time.Now().UTC()
	journeyID := services.EncodeJourneyID([]services.LegRef{{
		VehicleID: "BE.NMBS.IC530", BoardStopID: "008841004", BoardTime: t0,
		AlightStopID: "008812005", AlightTime: t0.Add(time.Hour),
	}})
	msg, err = h.mcpGetJourneyDetail(ctx, mcpGetJourneyDetailArgs{JourneyID: journeyID})
	require.NoError(t, err)
	assert.Contains(t, mcpJSON(t, msg), journeyID)

	_, err = h.mcpGetJourneyDetail(
		ctx,
		mcpGetJourneyDetailArgs{JourneyID: "!!not-valid!!"},
	)
	require.Error(t, err)
}

//nolint:exhaustruct // zero values are the point of these tests
func TestMCPIrailDiagnostic(t *testing.T) {
	svc := services.New(irailtest.NewFixtureClient(t), nil)
	h := &tools{svc: svc}

	//nolint:exhaustruct //no vehicle: summary only
	msg, err := h.mcpIrailDiagnostic(context.Background(), mcpIrailDiagnosticArgs{})
	require.NoError(t, err)
	out := mcpJSON(t, msg)
	assert.Contains(t, out, "rate_limited")
	assert.NotContains(t, out, "vehicle")

	msg, err = h.mcpIrailDiagnostic(context.Background(), mcpIrailDiagnosticArgs{
		VehicleID: "IC530", Date: "2026-10-23",
	})
	require.NoError(t, err)
	out = mcpJSON(t, msg)
	assert.Contains(t, out, "BE.NMBS.IC530")
	assert.Contains(t, out, "Welkenraedt", "the raw iRail response is included")

	msg, err = h.mcpIrailDiagnostic(context.Background(), mcpIrailDiagnosticArgs{
		VehicleID: "IC1", Date: "2026-10-23",
	})
	require.NoError(t, err)
	assert.Contains(t, mcpJSON(t, msg), "not found")

	_, err = h.mcpIrailDiagnostic(context.Background(), mcpIrailDiagnosticArgs{
		VehicleID: "IC530", Date: "yesterday",
	})
	require.Error(t, err)
}

// TestMCPTools_RequireAppAccess rejects a caller without trains access.
//
//nolint:exhaustruct // zero values are the point of these tests
func TestMCPTools_RequireAppAccess(t *testing.T) {
	ctx := context.WithValue(
		context.Background(),
		constants.UserContextKey,
		//nolint:exhaustruct // a user with no app access at all
		shareddomain.User{ID: "no-access"},
	)
	require.Error(t, mcptools.RequireAppAccess(ctx, mcpAppName))
}

func mcpJSON(t *testing.T, msg any) string {
	t.Helper()
	data, err := json.Marshal(msg)
	require.NoError(t, err)
	return string(data)
}
