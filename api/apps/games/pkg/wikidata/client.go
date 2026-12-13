// Package wikidata reads video-game series membership from the Wikidata
// Query Service.
package wikidata

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"tools.xdoubleu.com/internal/kit/httpclient"
)

// QueryURL is the public Wikidata SPARQL endpoint; it is never user-supplied.
const QueryURL = "https://query.wikidata.org/sparql"

const (
	userAgent     = "tools.xdoubleu.com/games (https://tools.xdoubleu.com; wikidata series sync)"
	queryTimeout  = 60 * time.Second
	maxAttempts   = 3
	entityPrefix  = "http://www.wikidata.org/entity/"
	maxLagSeconds = 5
)

// Entry is a game's place in a series. A zero SeriesQID means the game has
// a Wikidata item but is in no series.
type Entry struct {
	SteamAppID  int
	QID         string
	SeriesQID   string
	SeriesLabel string
	Position    string
}

// Client looks up series membership by Steam app id.
type Client interface {
	// SeriesBySteamID returns an Entry for each id Wikidata knows; unknown ids
	// are absent. One batched query serves all ids.
	SeriesBySteamID(ctx context.Context, ids []int) (map[int]Entry, error)
}

type client struct {
	endpoint string
	http     *httpclient.Client
}

// New queries endpoint (QueryURL in production). Retry-After is honoured by
// the shared HTTP client.
func New(endpoint string) Client {
	return client{
		endpoint: endpoint,
		http: httpclient.New(httpclient.Config{
			Name:        "wikidata",
			UserAgent:   userAgent,
			Timeout:     queryTimeout,
			MaxAttempts: maxAttempts,
		}),
	}
}

type sparqlValue struct {
	Value string `json:"value"`
}

type sparqlResponse struct {
	Results struct {
		Bindings []map[string]sparqlValue `json:"bindings"`
	} `json:"results"`
}

func buildQuery(ids []int) string {
	values := make([]string, len(ids))
	for i, id := range ids {
		values[i] = strconv.Quote(strconv.Itoa(id))
	}
	return `SELECT ?id ?item ?series ?seriesLabel ?pos WHERE {
  VALUES ?id { ` + strings.Join(values, " ") + ` }
  ?item wdt:P1733 ?id.
  OPTIONAL {
    ?item p:P179 ?st.
    ?st ps:P179 ?series.
    OPTIONAL { ?st pq:P1545 ?pos. }
  }
  SERVICE wikibase:label { bd:serviceParam wikibase:language "en". }
}`
}

func (c client) SeriesBySteamID(
	ctx context.Context,
	ids []int,
) (map[int]Entry, error) {
	out := map[int]Entry{}
	if len(ids) == 0 {
		return out, nil
	}

	q := url.Values{
		"query":  {buildQuery(ids)},
		"format": {"json"},
		"maxlag": {strconv.Itoa(maxLagSeconds)},
	}
	req := httpclient.NewRequest(http.MethodGet, c.endpoint+"?"+q.Encode()).
		SetHeader("Accept", "application/sparql-results+json")
	resp, err := c.http.Do(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("wikidata query: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("wikidata query: status %d", resp.StatusCode)
	}

	var body sparqlResponse
	if err = json.Unmarshal(resp.Body, &body); err != nil {
		return nil, fmt.Errorf("wikidata query: %w", err)
	}

	for _, b := range body.Results.Bindings {
		id, convErr := strconv.Atoi(b["id"].Value)
		if convErr != nil {
			continue
		}
		e := Entry{
			SteamAppID:  id,
			QID:         qid(b["item"].Value),
			SeriesQID:   qid(b["series"].Value),
			SeriesLabel: b["seriesLabel"].Value,
			Position:    b["pos"].Value,
		}
		// A game can sit in several series; keep the first, preferring any
		// row that has one.
		if prev, ok := out[id]; ok && (prev.SeriesQID != "" || e.SeriesQID == "") {
			continue
		}
		out[id] = e
	}
	return out, nil
}

func qid(uri string) string {
	return strings.TrimPrefix(uri, entityPrefix)
}
