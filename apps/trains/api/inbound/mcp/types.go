package mcp

import (
	"time"

	"tools.xdoubleu.com/apps/trains/api/internal/domain"
)

// Station is a railway station; stop_id is its 9-digit UIC code.
type Station struct {
	StopID      string `json:"stop_id"`
	NameNL      string `json:"name_nl"`
	NameFR      string `json:"name_fr"`
	NameEN      string `json:"name_en"`
	DisplayName string `json:"display_name"`
}

// Leg is one boarded train, board to alight.
type Leg struct {
	TripShortName  string `json:"trip_short_name"`
	RouteShortName string `json:"route_short_name"`
	Headsign       string `json:"headsign"`
	BoardStopID    string `json:"board_stop_id"`
	BoardStopName  string `json:"board_stop_name"`
	BoardPlatform  string `json:"board_platform"`
	BoardTime      string `json:"board_time"`
	AlightStopID   string `json:"alight_stop_id"`
	AlightStopName string `json:"alight_stop_name"`
	AlightPlatform string `json:"alight_platform"`
	AlightTime     string `json:"alight_time"`
}

// Journey is one ordered itinerary from origin to destination.
type Journey struct {
	Legs          []Leg  `json:"legs"`
	DepartureTime string `json:"departure_time"`
	ArrivalTime   string `json:"arrival_time"`
	Transfers     int    `json:"transfers"`
	JourneyID     string `json:"journey_id"`
}

// Alert is a service alert attached to a leg of a journey.
type Alert struct {
	ID              string `json:"id"`
	HeaderText      string `json:"header_text"`
	DescriptionText string `json:"description_text"`
}

// StopCall is one stop's scheduled and live state on a journey detail leg.
type StopCall struct {
	StopID             string `json:"stop_id"`
	StopName           string `json:"stop_name"`
	Platform           string `json:"platform"`
	ScheduledArrival   string `json:"scheduled_arrival,omitempty"`
	ScheduledDeparture string `json:"scheduled_departure,omitempty"`
	Status             string `json:"status"`
	DelaySeconds       int    `json:"delay_seconds,omitempty"`
	IsBoardStop        bool   `json:"is_board_stop"`
	IsAlightStop       bool   `json:"is_alight_stop"`
}

// LegDetail is one boarded train's live state: every stop from board to
// alight, plus alerts.
type LegDetail struct {
	TripShortName  string     `json:"trip_short_name"`
	RouteShortName string     `json:"route_short_name"`
	Headsign       string     `json:"headsign"`
	Cancelled      bool       `json:"cancelled"`
	Stops          []StopCall `json:"stops"`
	Alerts         []Alert    `json:"alerts"`
}

// JourneyAlternative is a re-plan from the next reachable station at its live
// time.
type JourneyAlternative struct {
	Reason       string   `json:"reason"`
	FromStopName string   `json:"from_stop_name"`
	Journey      *Journey `json:"journey,omitempty"`
}

// JourneyDetail is the live state of a searched journey.
type JourneyDetail struct {
	JourneyID     string              `json:"journey_id"`
	Legs          []LegDetail         `json:"legs"`
	DepartureTime string              `json:"departure_time"`
	ArrivalTime   string              `json:"arrival_time"`
	Alternative   *JourneyAlternative `json:"alternative,omitempty"`
}

type SearchStationsResponse struct {
	Stations []Station `json:"stations"`
}

type SearchJourneysResponse struct {
	Journeys []Journey `json:"journeys"`
}

type GetJourneyDetailResponse struct {
	Journey JourneyDetail `json:"journey"`
}

func stationFrom(st *domain.Station) Station {
	return Station{
		StopID:      st.StopID,
		NameNL:      st.NameNL,
		NameFR:      st.NameFR,
		NameEN:      st.NameEN,
		DisplayName: st.DisplayName,
	}
}

func stationsFrom(list []domain.Station) []Station {
	out := make([]Station, len(list))
	for i := range list {
		out[i] = stationFrom(&list[i])
	}
	return out
}

func journeysFrom(list []domain.JourneyOption) []Journey {
	out := make([]Journey, len(list))
	for i := range list {
		out[i] = journeyFrom(&list[i])
	}
	return out
}

func journeyDetailFrom(journeyID string, d *domain.JourneyDetail) JourneyDetail {
	legs := make([]LegDetail, len(d.Legs))
	for i := range d.Legs {
		legs[i] = legDetailFrom(&d.Legs[i])
	}
	return JourneyDetail{
		JourneyID:     journeyID,
		Legs:          legs,
		DepartureTime: d.DepartureTime.Format(time.RFC3339),
		ArrivalTime:   d.ArrivalTime.Format(time.RFC3339),
		Alternative:   journeyAlternativeFrom(d.Alternative),
	}
}

func journeyAlternativeFrom(a *domain.JourneyAlternative) *JourneyAlternative {
	if a == nil {
		return nil
	}
	out := &JourneyAlternative{
		Reason:       a.Reason,
		FromStopName: a.FromStopName,
		Journey:      nil,
	}
	if a.Journey != nil {
		journey := journeyFrom(a.Journey)
		out.Journey = &journey
	}
	return out
}

func journeyFrom(o *domain.JourneyOption) Journey {
	legs := make([]Leg, len(o.Legs))
	for i, l := range o.Legs {
		legs[i] = Leg{
			TripShortName:  l.TripShortName,
			RouteShortName: l.RouteShortName,
			Headsign:       l.Headsign,
			BoardStopID:    l.BoardStopID,
			BoardStopName:  l.BoardStopName,
			BoardPlatform:  l.BoardPlatform,
			BoardTime:      l.BoardTime.Format(time.RFC3339),
			AlightStopID:   l.AlightStopID,
			AlightStopName: l.AlightStopName,
			AlightPlatform: l.AlightPlatform,
			AlightTime:     l.AlightTime.Format(time.RFC3339),
		}
	}
	return Journey{
		Legs:          legs,
		DepartureTime: o.DepartureTime.Format(time.RFC3339),
		ArrivalTime:   o.ArrivalTime.Format(time.RFC3339),
		Transfers:     o.Transfers,
		JourneyID:     o.JourneyID,
	}
}

func legDetailFrom(l *domain.LegDetail) LegDetail {
	stops := make([]StopCall, len(l.Stops))
	for i := range l.Stops {
		stops[i] = stopCallFrom(&l.Stops[i])
	}
	alerts := make([]Alert, len(l.Alerts))
	for i, a := range l.Alerts {
		alerts[i] = Alert{
			ID:              a.ID,
			HeaderText:      a.HeaderText,
			DescriptionText: a.DescriptionText,
		}
	}
	return LegDetail{
		TripShortName:  l.TripShortName,
		RouteShortName: l.RouteShortName,
		Headsign:       l.Headsign,
		Cancelled:      l.Cancelled,
		Stops:          stops,
		Alerts:         alerts,
	}
}

func stopCallFrom(sc *domain.StopDetail) StopCall {
	var out StopCall
	out.StopID = sc.StopID
	out.StopName = sc.StopName
	out.Platform = sc.Platform
	out.Status = sc.State.String()
	out.IsBoardStop = sc.IsBoardStop
	out.IsAlightStop = sc.IsAlightStop
	if sc.ScheduledArrival != nil {
		out.ScheduledArrival = sc.ScheduledArrival.Format(time.RFC3339)
	}
	if sc.ScheduledDeparture != nil {
		out.ScheduledDeparture = sc.ScheduledDeparture.Format(time.RFC3339)
	}
	switch {
	case sc.ArrivalDelay != nil:
		out.DelaySeconds = *sc.ArrivalDelay
	case sc.DepartureDelay != nil:
		out.DelaySeconds = *sc.DepartureDelay
	}
	return out
}
