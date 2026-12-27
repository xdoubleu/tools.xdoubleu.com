package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	trains "tools.xdoubleu.com/apps/trains/api"
	trainshttp "tools.xdoubleu.com/apps/trains/api/inbound/http"
	"tools.xdoubleu.com/apps/trains/api/internal/outbound/irail/irailtest"
	"tools.xdoubleu.com/apps/trains/api/internal/services"
	"tools.xdoubleu.com/apps/trains/api/internal/trainstest"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/kit/api/logging"
	"tools.xdoubleu.com/platform/api/gate/gatetest"
	sharedmocks "tools.xdoubleu.com/platform/api/mocks"
	"tools.xdoubleu.com/platform/api/testhelper"
)

const (
	brusselsNorth = "008812005"
	liege         = "008841004"

	ok      = http.StatusOK
	created = http.StatusCreated
	refused = http.StatusUnprocessableEntity
	unknown = http.StatusNotFound
)

//nolint:gochecknoglobals //needed for tests
var testDB postgres.DB

func TestMain(m *testing.M) {
	testDB = trainstest.Migrate()
	os.Exit(m.Run())
}

type body map[string]any

// client sends requests to an app of its own.
type client struct {
	t   *testing.T
	url string
}

func serve(t *testing.T, app *trains.Trains) client {
	t.Helper()
	ts := httptest.NewServer(gatetest.BuildMux(trains.Standalone{Trains: app}))
	t.Cleanup(ts.Close)
	return client{t: t, url: ts.URL}
}

// newClient has the recorded iRail answers behind it, and no commutes yet.
func newClient(t *testing.T) client {
	t.Helper()
	_, err := testDB.Exec(context.Background(), "TRUNCATE trains.saved_commutes")
	require.NoError(t, err)
	return serve(t, trainstest.NewApp(t, testDB))
}

// withRailway has railway behind it.
func withRailway(t *testing.T, railway services.Railway) client {
	t.Helper()
	return serve(t, trains.NewInner(
		context.Background(), sharedmocks.NewMockedAuthService(trainstest.UserID),
		logging.NewNopLogger(), testhelper.NewTestConfig(), testDB, railway,
	))
}

// send returns the status and the raw answer.
func (c client) send(method, path string, in any) (int, string) {
	c.t.Helper()
	var sent io.Reader = http.NoBody
	if in != nil {
		raw, err := json.Marshal(in)
		require.NoError(c.t, err)
		sent = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, c.url+path, sent)
	require.NoError(c.t, err)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	require.NoError(c.t, err)
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	require.NoError(c.t, err)
	return res.StatusCode, string(raw)
}

func (c client) status(method, path string, in any) int {
	c.t.Helper()
	status, _ := c.send(method, path, in)
	return status
}

// want sends a request that has to succeed, and reads its answer.
func want[T any](c client, status int, method, path string, in any) T {
	c.t.Helper()
	got, raw := c.send(method, path, in)
	require.Equal(c.t, status, got, raw)
	var out T
	require.NoError(c.t, json.Unmarshal([]byte(raw), &out))
	return out
}

func (c client) meant(text string) []trainshttp.Station {
	c.t.Helper()
	return want[[]trainshttp.Station](c, ok, http.MethodGet,
		"/trains/stations/meant?text="+url.QueryEscape(text), nil)
}

func (c client) commutes() []trainshttp.Commute {
	c.t.Helper()
	return want[[]trainshttp.Commute](c, ok, http.MethodGet, "/trains/commutes", nil)
}

func search(from, to, when string) string {
	return "/trains/journeys?" + url.Values{
		"from": {from}, "to": {to}, "time": {when},
	}.Encode()
}

func TestStations(t *testing.T) {
	c := newClient(t)
	all := want[[]trainshttp.Station](c, ok, http.MethodGet, "/trains/stations", nil)
	assert.Greater(t, len(all), 500)

	const name = "Bruxelles-Nord / Brussel-Noord / Brussels-North"
	north := []trainshttp.Station{{ID: brusselsNorth, Name: name}}
	for _, text := range []string{
		brusselsNorth, name, "brussel-noord", " Brussels-North ",
	} {
		assert.Equal(t, north, c.meant(text), text)
	}

	assert.Greater(t, len(c.meant("brussel")), 1)
	assert.Empty(t, c.meant("nowhere"))
	assert.Equal(t, refused, c.status(http.MethodGet, "/trains/stations/meant", nil))
}

// Any station a visitor picks from the list has to be found by its name again.
func TestEveryStationIsMeantByItsName(t *testing.T) {
	c := newClient(t)
	for _, st := range want[[]trainshttp.Station](
		c, ok, http.MethodGet, "/trains/stations", nil,
	) {
		assert.Contains(t, c.meant(st.Name), st)
	}
}

func TestSearchToJourney(t *testing.T) {
	c := newClient(t)
	journeys := want[[]trainshttp.Journey](c, ok, http.MethodGet,
		search(brusselsNorth, liege, "2026-10-23T08:00:00Z"), nil)
	require.Len(t, journeys, 6)

	j := journeys[0]
	require.NotEmpty(t, j.Legs)
	assert.Equal(t, len(j.Legs)-1, j.Transfers)
	assert.Equal(t, time.UTC, j.DepartureAt.Location())
	assert.Contains(t, j.Legs[0].BoardStation, "Brussels-North")

	detail := want[trainshttp.JourneyDetail](c, ok, http.MethodGet,
		"/trains/journeys/"+j.ID, nil)
	assert.Len(t, detail.Legs, len(j.Legs))
	assert.Equal(t, j.DepartureAt, detail.DepartureAt)
}

func TestSearchRefusals(t *testing.T) {
	c := newClient(t)
	for path, status := range map[string]int{
		search("nope", liege, "2026-10-23T08:00:00Z"): unknown,
		search(brusselsNorth, liege, "noon"):          refused,
		"/trains/journeys?from=" + brusselsNorth:      refused,
		"/trains/journeys/nope":                       refused,
	} {
		assert.Equal(t, status, c.status(http.MethodGet, path, nil), path)
	}
	// Without a time it is about now.
	assert.Equal(t, ok, c.status(http.MethodGet,
		"/trains/journeys?from="+brusselsNorth+"&to="+liege, nil))
}

func TestIrailRefuses(t *testing.T) {
	//nolint:exhaustruct // the rest is not asked
	c := withRailway(t, &irailtest.StubClient{
		StationsFn: func(string) ([]services.Station, error) {
			return nil, services.ErrRateLimited
		},
	})
	busy := http.StatusServiceUnavailable
	assert.Equal(t, busy, c.status(http.MethodGet, "/trains/stations", nil))
	assert.Equal(t, busy, c.status(http.MethodGet, "/trains/stations/meant?text=a", nil))
	assert.Equal(t, busy, c.status(http.MethodGet, search("1", "2", ""), nil))
	// The visitor's own list doesn't depend on it.
	assert.Equal(t, ok, c.status(http.MethodGet, "/trains/commutes", nil))
}

// A cancelled train, with and without another way to get there.
func TestBrokenJourney(t *testing.T) {
	soon := time.Now().Add(time.Hour).Truncate(time.Second).UTC()
	later := soon.Add(time.Hour)
	//nolint:exhaustruct // only what the journey needs
	leg := services.Leg{
		VehicleID: "BE.NMBS.IC2", Type: "IC", Number: "2",
		Board:  services.Endpoint{StationID: "A", Name: "A", Time: soon},
		Alight: services.Endpoint{StationID: "B", Name: "B", Time: later},
	}
	//nolint:exhaustruct // likewise
	railway := &irailtest.StubClient{
		StationsFn: func(string) ([]services.Station, error) {
			return []services.Station{{ID: "A", Name: "Aa"}, {ID: "B", Name: "Bee"}}, nil
		},
		ConnectionsFn: func(string, string) ([]services.Connection, error) {
			return []services.Connection{{Legs: []services.Leg{leg}}}, nil
		},
		VehicleFn: func(id string) (*services.Vehicle, error) {
			return &services.Vehicle{ID: id, Type: "IC", Num: "1", Calls: []services.Call{
				{
					StationID: "A", ScheduledDeparture: soon, DepartureDelay: 120,
					ArrivalCanceled: true, DepartureCanceled: true,
				},
				{
					StationID: "B", ScheduledArrival: later, ArrivalDelay: 300,
					ArrivalCanceled: true, DepartureCanceled: true,
				},
			}}, nil
		},
	}
	c := withRailway(t, railway)
	path := "/trains/journeys/" + services.EncodeJourneyID([]services.LegRef{{
		VehicleID: "BE.NMBS.IC1", BoardStopID: "A", BoardTime: soon,
		AlightStopID: "B", AlightTime: later,
	}})

	got := want[trainshttp.JourneyDetail](c, ok, http.MethodGet, path, nil)
	require.Len(t, got.Legs, 1)
	assert.Equal(t, "IC 1", got.Legs[0].Train)
	assert.True(t, got.Legs[0].Cancelled)
	assert.Equal(t, []trainshttp.Stop{
		{
			Station: "Aa", Platform: "", ArrivalAt: nil, DepartureAt: &soon,
			Status: "cancelled", DelaySeconds: 120,
		},
		{
			Station: "Bee", Platform: "", ArrivalAt: &later, DepartureAt: nil,
			Status: "cancelled", DelaySeconds: 300,
		},
	}, got.Legs[0].Stops)
	require.NotNil(t, got.Alternative)
	assert.NotEmpty(t, got.Alternative.Reason)
	require.NotNil(t, got.Alternative.Journey)
	assert.Equal(t, "IC 2", got.Alternative.Journey.Legs[0].Train)

	railway.ConnectionsFn = nil
	got = want[trainshttp.JourneyDetail](c, ok, http.MethodGet, path, nil)
	require.NotNil(t, got.Alternative)
	assert.Nil(t, got.Alternative.Journey)
}

func pair(label, from, to string) body {
	return body{"label": label, "originId": from, "destinationId": to}
}

func TestCommutes(t *testing.T) {
	c := newClient(t)
	assert.Empty(t, c.commutes())
	there := want[trainshttp.Commute](c, created, http.MethodPost, "/trains/commutes",
		pair("Home to work", brusselsNorth, liege))
	assert.Contains(t, there.Origin.Name, "Bruxelles-Nord")
	assert.Equal(t, liege, there.Destination.ID)
	back := want[trainshttp.Commute](c, created, http.MethodPost, "/trains/commutes",
		pair("Work to home", liege, brusselsNorth))
	assert.Equal(t, []trainshttp.Commute{there, back}, c.commutes())

	assert.Equal(t, http.StatusConflict, c.status(http.MethodPost, "/trains/commutes",
		pair("again", brusselsNorth, liege)))

	path := "/trains/commutes/" + there.ID
	moved := want[trainshttp.Commute](c, ok, http.MethodPut, path,
		body{"label": "Renamed", "position": 5})
	assert.Equal(t, "Renamed", moved.Label)
	assert.Equal(t, []trainshttp.Commute{back, moved}, c.commutes())
	assert.Equal(t, refused,
		c.status(http.MethodPut, path, body{"label": "x", "position": -1}))

	assert.Equal(t, http.StatusNoContent, c.status(http.MethodDelete, path, nil))
	assert.Equal(t, unknown, c.status(http.MethodDelete, path, nil))
	assert.Equal(t, []trainshttp.Commute{back}, c.commutes())
}

func TestCommuteRefusals(t *testing.T) {
	c := newClient(t)
	for _, in := range []body{
		pair(" ", brusselsNorth, liege),
		pair("same", liege, liege),
		pair("ghost", brusselsNorth, "nope"),
		{},
	} {
		assert.Equal(t, refused, c.status(http.MethodPost, "/trains/commutes", in))
	}
}

func TestSomeoneElsesCommute(t *testing.T) {
	c := newClient(t)
	mine := want[trainshttp.Commute](c, created, http.MethodPost, "/trains/commutes",
		pair("c", brusselsNorth, liege))
	_, err := testDB.Exec(context.Background(),
		"UPDATE trains.saved_commutes SET user_id = 'other' WHERE id = $1", mine.ID)
	require.NoError(t, err)

	assert.Empty(t, c.commutes())
	for _, id := range []string{mine.ID, uuid.NewString(), "nope"} {
		assert.Equal(t, unknown,
			c.status(http.MethodDelete, "/trains/commutes/"+id, nil), id)
		assert.Equal(t, unknown, c.status(http.MethodPut, "/trains/commutes/"+id,
			body{"label": "x", "position": 0}), id)
	}
}

func TestTheDatabaseIsDown(t *testing.T) {
	c := serve(t, trainstest.NewApp(t, testhelper.FailingDB{
		DB: nil, Fuse: &testhelper.Fuse{Left: 0, Err: assert.AnError, Blown: false},
	}))
	assert.Equal(t, http.StatusInternalServerError,
		c.status(http.MethodGet, "/trains/commutes", nil))
}
