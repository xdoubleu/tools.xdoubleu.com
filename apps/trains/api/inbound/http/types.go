package http

import (
	"time"

	"tools.xdoubleu.com/apps/trains/api/internal/domain"
)

// Station is a station a passenger can pick.
type Station struct {
	ID string `json:"id"`
	// Every name it has, in one line.
	Name string `json:"name"`
}

// Commute is a saved pair of stations.
type Commute struct {
	ID          string  `json:"id"`
	Label       string  `json:"label"`
	Origin      Station `json:"origin"`
	Destination Station `json:"destination"`
	Position    int     `json:"position"`
}

// Leg is one train of a journey, from boarding to alighting.
type Leg struct {
	// The train, such as "IC 530".
	Train          string    `json:"train"`
	Headsign       string    `json:"headsign"`
	BoardStation   string    `json:"boardStation"`
	BoardPlatform  string    `json:"boardPlatform"`
	BoardTime      time.Time `json:"boardTime"`
	AlightStation  string    `json:"alightStation"`
	AlightPlatform string    `json:"alightPlatform"`
	AlightTime     time.Time `json:"alightTime"`
}

// Journey is one way to get from one station to another, as planned.
type Journey struct {
	// Holds the whole journey: nothing is saved.
	ID          string    `json:"id"`
	DepartureAt time.Time `json:"departureAt"`
	ArrivalAt   time.Time `json:"arrivalAt"`
	Transfers   int       `json:"transfers"`
	Legs        []Leg     `json:"legs"        nullable:"false"`
}

// Alert is a notice about a train.
type Alert struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

// Stop is a station a train calls at, with its live state.
type Stop struct {
	Station  string `json:"station"`
	Platform string `json:"platform"`
	// Left out where the train starts.
	ArrivalAt *time.Time `json:"arrivalAt,omitempty"`
	// Left out where the train ends.
	DepartureAt *time.Time `json:"departureAt,omitempty"`
	// "unknown" is not "on_time": there is no live data.
	Status string `json:"status" enum:"on_time,delayed,skipped,cancelled,unknown"`
	// Positive is late.
	DelaySeconds int `json:"delaySeconds"`
}

// LiveLeg is one train of a journey with every stop on the way.
type LiveLeg struct {
	Train     string  `json:"train"`
	Headsign  string  `json:"headsign"`
	Cancelled bool    `json:"cancelled"`
	Stops     []Stop  `json:"stops"     nullable:"false"`
	Alerts    []Alert `json:"alerts"    nullable:"false"`
}

// Alternative is what to do now that the planned journey no longer works.
type Alternative struct {
	Reason      string `json:"reason"`
	FromStation string `json:"fromStation"`
	// Left out when there is none.
	Journey *Journey `json:"journey,omitempty"`
}

// JourneyDetail is a journey as it is going right now.
type JourneyDetail struct {
	DepartureAt time.Time `json:"departureAt"`
	ArrivalAt   time.Time `json:"arrivalAt"`
	Legs        []LiveLeg `json:"legs"        nullable:"false"`
	// Only when the planned journey is broken.
	Alternative *Alternative `json:"alternative,omitempty"`
}

func mapped[In, Out any](in []In, convert func(In) Out) []Out {
	out := make([]Out, len(in))
	for i, v := range in {
		out[i] = convert(v)
	}
	return out
}

func stationFrom(s domain.Station) Station {
	return Station{ID: s.StopID, Name: s.DisplayName}
}

func commuteFrom(c domain.SavedCommute) Commute {
	return Commute{
		ID: c.ID.String(), Label: c.Label, Position: c.Position,
		Origin: stationFrom(c.Origin), Destination: stationFrom(c.Destination),
	}
}

func journeyFrom(j domain.JourneyOption) Journey {
	return Journey{
		ID:          j.JourneyID,
		DepartureAt: j.DepartureTime.UTC(),
		ArrivalAt:   j.ArrivalTime.UTC(),
		Transfers:   j.Transfers,
		Legs:        mapped(j.Legs, legFrom),
	}
}

func legFrom(l domain.JourneyOptionLeg) Leg {
	return Leg{
		Train:          l.RouteShortName + " " + l.TripShortName,
		Headsign:       l.Headsign,
		BoardStation:   l.BoardStopName,
		BoardPlatform:  l.BoardPlatform,
		BoardTime:      l.BoardTime.UTC(),
		AlightStation:  l.AlightStopName,
		AlightPlatform: l.AlightPlatform,
		AlightTime:     l.AlightTime.UTC(),
	}
}

func detailFrom(d *domain.JourneyDetail) JourneyDetail {
	return JourneyDetail{
		DepartureAt: d.DepartureTime.UTC(),
		ArrivalAt:   d.ArrivalTime.UTC(),
		Legs:        mapped(d.Legs, liveLegFrom),
		Alternative: alternativeFrom(d.Alternative),
	}
}

func liveLegFrom(l domain.LegDetail) LiveLeg {
	return LiveLeg{
		Train:     l.RouteShortName + " " + l.TripShortName,
		Headsign:  l.Headsign,
		Cancelled: l.Cancelled,
		Stops:     mapped(l.Stops, stopFrom),
		Alerts:    mapped(l.Alerts, alertFrom),
	}
}

func alertFrom(a domain.Alert) Alert {
	return Alert{Title: a.HeaderText, Description: a.DescriptionText}
}

func stopFrom(s domain.StopDetail) Stop {
	delay := 0
	switch {
	case s.ArrivalDelay != nil:
		delay = *s.ArrivalDelay
	case s.DepartureDelay != nil:
		delay = *s.DepartureDelay
	}
	return Stop{
		Station:      s.StopName,
		Platform:     s.Platform,
		ArrivalAt:    inUTC(s.ScheduledArrival),
		DepartureAt:  inUTC(s.ScheduledDeparture),
		Status:       s.State.String(),
		DelaySeconds: delay,
	}
}

func alternativeFrom(a *domain.JourneyAlternative) *Alternative {
	if a == nil {
		return nil
	}
	out := &Alternative{Reason: a.Reason, FromStation: a.FromStopName, Journey: nil}
	if a.Journey != nil {
		journey := journeyFrom(*a.Journey)
		out.Journey = &journey
	}
	return out
}

func inUTC(at *time.Time) *time.Time {
	if at == nil {
		return nil
	}
	utc := at.UTC()
	return &utc
}
