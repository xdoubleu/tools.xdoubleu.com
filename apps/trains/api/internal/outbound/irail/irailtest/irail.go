// Package irailtest holds iRail test doubles for the trains app.
package irailtest

import (
	"compress/gzip"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"tools.xdoubleu.com/apps/trains/api/internal/outbound/irail"
	"tools.xdoubleu.com/apps/trains/api/internal/services"
)

// StubClient is an services.Railway whose answers each test sets; an unset func
// returns nothing.
type StubClient struct {
	StationsFn    func(lang string) ([]services.Station, error)
	ConnectionsFn func(from, to string) ([]services.Connection, error)
	VehicleFn     func(vehicleID string) (*services.Vehicle, error)
	// Calls counts Vehicle lookups.
	Calls int
}

var _ services.Railway = (*StubClient)(nil)

func (s *StubClient) Stations(
	_ context.Context,
	lang string,
) ([]services.Station, error) {
	if s.StationsFn == nil {
		return nil, nil
	}
	return s.StationsFn(lang)
}

func (s *StubClient) Connections(
	_ context.Context, from, to string, _ time.Time, _ bool,
) ([]services.Connection, error) {
	if s.ConnectionsFn == nil {
		return nil, nil
	}
	return s.ConnectionsFn(from, to)
}

func (s *StubClient) Vehicle(
	_ context.Context, vehicleID string, _ time.Time,
) (*services.Vehicle, error) {
	s.Calls++
	if s.VehicleFn == nil {
		return nil, services.ErrNotFound
	}
	return s.VehicleFn(vehicleID)
}

func (s *StubClient) RawVehicle(
	_ context.Context, _ string, _ time.Time,
) ([]byte, error) {
	return []byte(`{}`), nil
}

func (s *StubClient) Diagnostics() services.Diagnostics {
	//nolint:exhaustruct //a stub has no request history
	return services.Diagnostics{}
}

// NewFixtureClient returns the real client pointed at a local server that
// replays the responses recorded in pkg/irail/testdata: stations in each
// language, Brussels-North to Liège-Guillemins connections, and train IC 530.
func NewFixtureClient(t testing.TB) *irail.HTTPClient {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	dir := filepath.Join(filepath.Dir(file), "..", "outbound", "irail", "testdata")

	srv := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			name := ""
			switch r.URL.Path {
			case "/stations":
				name = "stations_" + r.URL.Query().Get("lang")
			case "/connections":
				name = "connections"
			case "/vehicle":
				if r.URL.Query().Get("id") == "BE.NMBS.IC530" {
					name = "vehicle"
				}
			}
			// name carries a query value, so keep it inside dir.
			if name == "" || strings.Contains(name, "..") {
				http.NotFound(w, r)
				return
			}
			body, err := readGzip(filepath.Join(dir, name+".json.gz"))
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			_, _ = w.Write(body) //nolint:gosec //test server replaying recorded JSON
		}),
	)
	t.Cleanup(srv.Close)
	return irail.New(slog.New(slog.DiscardHandler), srv.URL, "trains-test")
}

func readGzip(path string) ([]byte, error) {
	f, err := os.Open(path) //nolint:gosec //path is built from fixed fixture names
	if err != nil {
		return nil, err
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	return io.ReadAll(zr)
}
