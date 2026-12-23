package services

import (
	"context"
	"errors"
	"strings"
	"time"
)

// stationPrefix precedes the UIC code in iRail station ids.
const stationPrefix = "BE.NMBS."

// ErrRateLimited is returned when iRail answers 429 twice in a row.
var ErrRateLimited = errors.New("irail: rate limited")

// ErrNotFound is returned when iRail has no such train (HTTP 404).
var ErrNotFound = errors.New("irail: not found")

// Railway is the port to the live railway data the app needs.
type Railway interface {
	// Stations lists every station with names in lang ("nl", "fr" or "en").
	Stations(ctx context.Context, lang string) ([]Station, error)
	// Connections plans journeys around when, with live delays.
	Connections(
		ctx context.Context, from, to string, when time.Time, arriveBy bool,
	) ([]Connection, error)
	// Vehicle returns one train's stops with live state on a service date.
	Vehicle(ctx context.Context, vehicleID string, date time.Time) (*Vehicle, error)
	// RawVehicle returns iRail's unparsed response for one train.
	RawVehicle(ctx context.Context, vehicleID string, date time.Time) ([]byte, error)
	// Diagnostics reports recent request failures.
	Diagnostics() Diagnostics
}

// Failure is one failed iRail request.
type Failure struct {
	At       time.Time `json:"at"`
	Endpoint string    `json:"endpoint"`
	Status   int       `json:"status"`
	Message  string    `json:"message"`
}

// Diagnostics counts requests and keeps the most recent failures.
type Diagnostics struct {
	Requests    int       `json:"requests"`
	RateLimited int       `json:"rate_limited"`
	Failures    int       `json:"failures"`
	Recent      []Failure `json:"recent"`
}

// Station is a station with its name in the requested language.
type Station struct {
	ID   string
	Name string
}

// Endpoint is where a leg boards or alights. Time is the scheduled time;
// Delay is live, in seconds (positive = late).
type Endpoint struct {
	StationID string
	Name      string
	Time      time.Time
	Delay     int
	Platform  string
	Canceled  bool
}

// Leg is one boarded train, board to alight.
type Leg struct {
	// VehicleID is iRail's id, e.g. "BE.NMBS.IC530".
	VehicleID string
	// Type and Number split the vehicle's short name ("IC", "530").
	Type      string
	Number    string
	Direction string
	Board     Endpoint
	Alight    Endpoint
}

// Alert is a disruption notice attached to a connection.
type Alert struct {
	Header      string
	Description string
}

// Connection is one planned journey.
type Connection struct {
	Legs   []Leg
	Alerts []Alert
}

// Call is one stop of a vehicle's run.
type Call struct {
	StationID          string
	Name               string
	Platform           string
	ScheduledArrival   time.Time
	ScheduledDeparture time.Time
	ArrivalDelay       int
	DepartureDelay     int
	ArrivalCanceled    bool
	DepartureCanceled  bool
}

// Vehicle is one train's full run with live state.
type Vehicle struct {
	ID    string
	Type  string
	Num   string
	Calls []Call
}

// Canceled reports a whole-trip cancellation: every stop is cancelled.
func (v *Vehicle) Canceled() bool {
	if len(v.Calls) == 0 {
		return false
	}
	for _, c := range v.Calls {
		if !c.ArrivalCanceled && !c.DepartureCanceled {
			return false
		}
	}
	return true
}

// StationUIC strips iRail's "BE.NMBS." prefix: "BE.NMBS.008812005" becomes
// "008812005", the id the app uses everywhere.
func StationUIC(id string) string {
	return strings.TrimPrefix(id, stationPrefix)
}

// ShortName strips the "BE.NMBS." prefix from a vehicle id: "IC530".
func ShortName(vehicleID string) string {
	return strings.TrimPrefix(vehicleID, stationPrefix)
}

// VehicleID rebuilds iRail's vehicle id from a short name like "IC530".
func VehicleID(shortName string) string {
	return stationPrefix + strings.ReplaceAll(shortName, " ", "")
}
