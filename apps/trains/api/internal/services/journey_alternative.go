package services

import (
	"context"
	"fmt"
	"strings"
	"time"

	"tools.xdoubleu.com/apps/trains/api/internal/domain"
)

// finalArrivalSlipSeconds is how far the final arrival must slip before it
// alone triggers a re-plan.
const finalArrivalSlipSeconds = 900

// journeyBreak is a detected break: reason, re-plan origin and time,
// destination, and trips known dead so the re-plan doesn't return them.
type journeyBreak struct {
	reason       string
	fromStopID   string
	fromStopName string
	at           time.Time
	destStopID   string
	deadTrips    map[string]bool
}

// detectJourneyBreak returns the first positive signal the journey broke.
// Missing live data (DelayUnknown) is never such a signal.
func detectJourneyBreak(
	refs []LegRef,
	legs []domain.LegDetail,
	minTransfer func(fromStopID, toStopID string) int,
) (journeyBreak, bool) {
	if len(refs) == 0 || len(legs) != len(refs) {
		//nolint:exhaustruct //sentinel "no break" zero value
		return journeyBreak{}, false
	}
	destStopID := refs[len(refs)-1].AlightStopID

	for i := range legs {
		if brk, ok := brokenLeg(refs, legs, i, destStopID); ok {
			return brk, true
		}
		if i+1 < len(legs) {
			if brk, ok := missedConnection(
				refs, legs, i, destStopID, minTransfer,
			); ok {
				return brk, true
			}
		}
	}

	return finalArrivalBreak(refs, legs, destStopID)
}

// Planned times come from the LegRef (the frame a fresh SearchJourneys
// expects), not the overlay's scheduled times; only live delays are read off
// the overlay.

// brokenLeg fires when the trip is cancelled or the board/alight stop is
// skipped; the re-plan starts at that leg's board stop.
func brokenLeg(
	refs []LegRef, legs []domain.LegDetail, i int, destStopID string,
) (journeyBreak, bool) {
	leg := legs[i]
	boardSkipped := stopStateAt(leg, refs[i].BoardStopID) == domain.DelaySkipped
	alightSkipped := stopStateAt(leg, refs[i].AlightStopID) == domain.DelaySkipped
	if !leg.Cancelled && !boardSkipped && !alightSkipped {
		//nolint:exhaustruct //sentinel "no break" zero value
		return journeyBreak{}, false
	}

	fromID, at, fromName := boardingPoint(refs, legs, i)
	return journeyBreak{
		reason:       brokenLegReason(leg, refs[i], boardSkipped, alightSkipped),
		fromStopID:   fromID,
		fromStopName: fromName,
		at:           at,
		destStopID:   destStopID,
		deadTrips: map[string]bool{
			vehicleKey(leg.RouteShortName, leg.TripShortName): true,
		},
	}, true
}

// missedConnection fires when leg i's live arrival plus the change time is
// after leg i+1's live departure. No live arrival reading means no break.
func missedConnection(
	refs []LegRef,
	legs []domain.LegDetail,
	i int,
	destStopID string,
	minTransfer func(fromStopID, toStopID string) int,
) (journeyBreak, bool) {
	arrDelay, ok := arrivalDelayAt(legs[i], refs[i].AlightStopID)
	if !ok {
		//nolint:exhaustruct //sentinel "no break" zero value
		return journeyBreak{}, false
	}
	arr := refs[i].AlightTime.Add(time.Duration(arrDelay) * time.Second)
	depDelay := departureDelayAt(legs[i+1], refs[i+1].BoardStopID)
	dep := refs[i+1].BoardTime.Add(time.Duration(depDelay) * time.Second)

	gap := time.Duration(
		minTransfer(refs[i].AlightStopID, refs[i+1].BoardStopID),
	) * time.Second
	if !arr.Add(gap).After(dep) {
		//nolint:exhaustruct //sentinel "no break" zero value
		return journeyBreak{}, false
	}

	name := stopNameAt(legs[i], refs[i].AlightStopID)
	clock := departureClock(legs[i+1], refs[i+1].BoardStopID, depDelay, dep)
	return journeyBreak{
		reason:       missedConnectionReason(clock, name, arr.Add(gap).Sub(dep)),
		fromStopID:   refs[i].AlightStopID,
		fromStopName: name,
		at:           arr,
		destStopID:   destStopID,
		deadTrips:    map[string]bool{},
	}, true
}

// finalArrivalBreak fires when the final arrival slips at least
// finalArrivalSlipSeconds.
func finalArrivalBreak(
	refs []LegRef, legs []domain.LegDetail, destStopID string,
) (journeyBreak, bool) {
	last := len(legs) - 1
	arrDelay, ok := arrivalDelayAt(legs[last], refs[last].AlightStopID)
	if !ok || arrDelay < finalArrivalSlipSeconds {
		//nolint:exhaustruct //sentinel "no break" zero value
		return journeyBreak{}, false
	}

	fromID, at, fromName := boardingPoint(refs, legs, last)
	return journeyBreak{
		reason: finalSlipReason(
			stopNameAt(legs[last], refs[last].AlightStopID),
			time.Duration(arrDelay)*time.Second,
		),
		fromStopID:   fromID,
		fromStopName: fromName,
		at:           at,
		destStopID:   destStopID,
		deadTrips:    map[string]bool{},
	}, true
}

// boardingPoint is where a re-plan of leg i starts: its board stop, at the
// original departure (first leg) or the previous leg's live arrival.
func boardingPoint(
	refs []LegRef, legs []domain.LegDetail, i int,
) (string, time.Time, string) {
	fromID := refs[i].BoardStopID
	fromName := stopNameAt(legs[i], fromID)
	if i == 0 {
		return fromID, refs[0].BoardTime, fromName
	}
	prevDelay, _ := arrivalDelayAt(legs[i-1], refs[i-1].AlightStopID)
	at := refs[i-1].AlightTime.Add(time.Duration(prevDelay) * time.Second)
	return fromID, at, fromName
}

// arrivalDelayAt returns a stop's arrival delay from a positive reading, or
// (0, false) for NO_DATA/skipped/cancelled.
func arrivalDelayAt(leg domain.LegDetail, stopID string) (int, bool) {
	sd, ok := stopDetailAt(leg, stopID)
	if !ok {
		return 0, false
	}
	switch sd.State {
	case domain.DelayOnTime:
		return 0, true
	case domain.DelayDelayed:
		if sd.ArrivalDelay == nil {
			return 0, false
		}
		return *sd.ArrivalDelay, true
	case domain.DelayUnknown, domain.DelaySkipped, domain.DelayCancelled:
		return 0, false
	default:
		return 0, false
	}
}

// departureDelayAt returns the published departure delay, or 0 if none.
func departureDelayAt(leg domain.LegDetail, stopID string) int {
	sd, ok := stopDetailAt(leg, stopID)
	if !ok || sd.State != domain.DelayDelayed || sd.DepartureDelay == nil {
		return 0
	}
	return *sd.DepartureDelay
}

// departureClock is the overlay's scheduled departure plus live delay,
// falling back to the LegRef-derived instant.
func departureClock(
	leg domain.LegDetail, stopID string, depDelay int, fallback time.Time,
) time.Time {
	if sd, ok := stopDetailAt(leg, stopID); ok && sd.ScheduledDeparture != nil {
		return sd.ScheduledDeparture.Add(time.Duration(depDelay) * time.Second)
	}
	return fallback
}

func stopDetailAt(leg domain.LegDetail, stopID string) (domain.StopDetail, bool) {
	for _, sd := range leg.Stops {
		if sd.StopID == stopID {
			return sd, true
		}
	}
	//nolint:exhaustruct //sentinel "not found" zero value
	return domain.StopDetail{}, false
}

func stopStateAt(leg domain.LegDetail, stopID string) domain.DelayState {
	if sd, ok := stopDetailAt(leg, stopID); ok {
		return sd.State
	}
	return domain.DelayUnknown
}

func stopNameAt(leg domain.LegDetail, stopID string) string {
	if sd, ok := stopDetailAt(leg, stopID); ok && sd.StopName != "" {
		return sd.StopName
	}
	return stopID
}

func brokenLegReason(
	leg domain.LegDetail, ref LegRef, boardSkipped, alightSkipped bool,
) string {
	train := strings.TrimSpace(leg.RouteShortName + " " + leg.TripShortName)
	switch {
	case leg.Cancelled:
		return fmt.Sprintf("%s is cancelled", train)
	case boardSkipped:
		return fmt.Sprintf(
			"%s no longer stops at %s", train, stopNameAt(leg, ref.BoardStopID),
		)
	case alightSkipped:
		return fmt.Sprintf(
			"%s no longer stops at %s", train, stopNameAt(leg, ref.AlightStopID),
		)
	default:
		return fmt.Sprintf("%s is disrupted", train)
	}
}

func missedConnectionReason(dep time.Time, station string, by time.Duration) string {
	return fmt.Sprintf(
		"You'll miss the %s at %s by %s",
		dep.In(brusselsLoc).Format("15:04"), station, humanizeDuration(by),
	)
}

func finalSlipReason(destination string, slip time.Duration) string {
	return fmt.Sprintf(
		"Arrival at %s is running %s late", destination, humanizeDuration(slip),
	)
}

// humanizeDuration renders whole minutes, rounding sub-minute up to one.
func humanizeDuration(d time.Duration) string {
	mins := int((d + 30*time.Second) / time.Minute)
	if mins < 1 {
		mins = 1
	}
	return fmt.Sprintf("%d min", mins)
}

// evaluateAlternative re-plans via iRail when a break is detected. If the re-plan fails
// or finds nothing, the reason is still returned.
func (s *JourneyDetailService) evaluateAlternative(
	ctx context.Context, refs []LegRef, legs []domain.LegDetail,
) *domain.JourneyAlternative {
	if s.replan == nil {
		return nil
	}
	brk, ok := detectJourneyBreak(refs, legs, s.replan.MinTransferSeconds)
	if !ok {
		return nil
	}

	alt := &domain.JourneyAlternative{
		Reason:       brk.reason,
		FromStopName: brk.fromStopName,
		Journey:      nil,
	}

	journeys, err := s.replan.SearchJourneys(
		ctx, brk.fromStopID, brk.destStopID, brk.at, false,
	)
	if err != nil {
		return alt
	}
	// Skip journeys departing before brk.at, then pick the earliest arrival;
	// it isn't necessarily journeys[0].
	var best *domain.JourneyOption
	for i := range journeys {
		j := &journeys[i]
		if j.DepartureTime.Before(brk.at) {
			continue
		}
		if reusesDeadTrip(*j, brk.deadTrips) {
			continue
		}
		if best == nil || j.ArrivalTime.Before(best.ArrivalTime) {
			best = j
		}
	}
	if best != nil {
		alt.Journey = best
	}
	return alt
}

func reusesDeadTrip(j domain.JourneyOption, dead map[string]bool) bool {
	for _, l := range j.Legs {
		if dead[vehicleKey(l.RouteShortName, l.TripShortName)] {
			return true
		}
	}
	return false
}

// vehicleKey identifies a train by type and number, e.g. "IC530".
func vehicleKey(routeShortName, tripShortName string) string {
	return routeShortName + tripShortName
}
