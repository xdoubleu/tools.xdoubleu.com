package services

import (
	"context"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	"tools.xdoubleu.com/apps/trains/api/internal/domain"
)

// maxStationResults caps a SearchStations response for a type-ahead.
const maxStationResults = 20

// stationsTTL is how long the station list is reused; stations rarely change.
const stationsTTL = 24 * time.Hour

// stationLanguages are the languages iRail names stations in.
//
//nolint:gochecknoglobals //fixed language set
var stationLanguages = []string{"nl", "fr", "en"}

// StationsService serves iRail's station list from memory, refreshed daily.
type StationsService struct {
	client Railway
	group  singleflight.Group

	mu       sync.RWMutex
	loadedAt time.Time
	list     []domain.Station
	byID     map[string]domain.Station
}

func NewStationsService(client Railway) *StationsService {
	//nolint:exhaustruct //the list is loaded lazily on first use
	return &StationsService{client: client}
}

// SearchStations returns up to maxStationResults stations whose name in any
// language contains query (case-insensitive), sorted by Dutch name.
func (s *StationsService) SearchStations(
	ctx context.Context, query string,
) ([]domain.Station, error) {
	list, _, err := s.load(ctx)
	if err != nil {
		return nil, err
	}
	return matchStations(list, query), nil
}

// All returns every station, sorted by Dutch name.
func (s *StationsService) All(ctx context.Context) ([]domain.Station, error) {
	list, _, err := s.load(ctx)
	return list, err
}

// Meant returns the stations text can stand for: the one with that id or exactly
// that name, or else what SearchStations finds.
func (s *StationsService) Meant(
	ctx context.Context, text string,
) ([]domain.Station, error) {
	list, byID, err := s.load(ctx)
	if err != nil {
		return nil, err
	}
	text = strings.TrimSpace(text)
	if st, ok := byID[text]; ok {
		return []domain.Station{st}, nil
	}
	var named []domain.Station
	for _, st := range list {
		if text != "" && hasName(st, text) {
			named = append(named, st)
		}
	}
	if len(named) > 0 {
		return named, nil
	}
	return matchStations(list, text), nil
}

func hasName(st domain.Station, name string) bool {
	return slices.ContainsFunc(
		[]string{st.DisplayName, st.NameNL, st.NameFR, st.NameEN},
		func(own string) bool { return strings.EqualFold(own, name) },
	)
}

// ByID returns the station with the given UIC id.
func (s *StationsService) ByID(
	ctx context.Context, id string,
) (domain.Station, bool, error) {
	_, byID, err := s.load(ctx)
	if err != nil {
		return domain.Station{}, false, err
	}
	st, ok := byID[id]
	return st, ok, nil
}

func (s *StationsService) load(
	ctx context.Context,
) ([]domain.Station, map[string]domain.Station, error) {
	s.mu.RLock()
	list, byID, fresh := s.list, s.byID, time.Since(s.loadedAt) < stationsTTL
	s.mu.RUnlock()
	if list != nil && fresh {
		return list, byID, nil
	}

	_, err, _ := s.group.Do("load", func() (any, error) {
		return nil, s.refresh(ctx)
	})
	if err != nil {
		if list != nil {
			// Serve the stale list rather than failing every search.
			return list, byID, nil
		}
		return nil, nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.list, s.byID, nil
}

func (s *StationsService) refresh(ctx context.Context) error {
	names := make(map[string]map[string]string)
	for _, lang := range stationLanguages {
		stations, err := s.client.Stations(ctx, lang)
		if err != nil {
			return err
		}
		for _, st := range stations {
			if names[st.ID] == nil {
				names[st.ID] = make(map[string]string, len(stationLanguages))
			}
			names[st.ID][lang] = st.Name
		}
	}

	list := make([]domain.Station, 0, len(names))
	byID := make(map[string]domain.Station, len(names))
	for id, n := range names {
		st := domain.Station{
			StopID:      id,
			NameNL:      n["nl"],
			NameFR:      n["fr"],
			NameEN:      n["en"],
			DisplayName: displayName(n["fr"], n["nl"], n["en"]),
		}
		list = append(list, st)
		byID[id] = st
	}
	sort.Slice(list, func(i, j int) bool {
		return lessStation(list[i], list[j])
	})

	s.mu.Lock()
	s.list, s.byID, s.loadedAt = list, byID, time.Now()
	s.mu.Unlock()
	return nil
}

// displayName joins the distinct non-empty names with " / ".
func displayName(names ...string) string {
	seen := make(map[string]bool, len(names))
	var out []string
	for _, n := range names {
		if n == "" || seen[n] {
			continue
		}
		seen[n] = true
		out = append(out, n)
	}
	return strings.Join(out, " / ")
}

func lessStation(a, b domain.Station) bool {
	na, nb := strings.ToLower(a.NameNL), strings.ToLower(b.NameNL)
	if na != nb {
		return na < nb
	}
	return a.StopID < b.StopID
}

// matchStations filters the sorted list by query, then caps it.
func matchStations(list []domain.Station, query string) []domain.Station {
	q := strings.ToLower(strings.TrimSpace(query))
	matches := make([]domain.Station, 0, maxStationResults)
	for _, st := range list {
		if q != "" &&
			!strings.Contains(strings.ToLower(st.NameNL), q) &&
			!strings.Contains(strings.ToLower(st.NameFR), q) &&
			!strings.Contains(strings.ToLower(st.NameEN), q) {
			continue
		}
		matches = append(matches, st)
		if len(matches) == maxStationResults {
			break
		}
	}
	return matches
}
