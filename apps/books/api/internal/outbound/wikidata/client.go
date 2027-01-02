package wikidata

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"golang.org/x/time/rate"

	"tools.xdoubleu.com/apps/books/api/internal/services"
	"tools.xdoubleu.com/common/api/kit/httpclient"
)

//nolint:gochecknoglobals // overridable in tests
var endpoint = "https://query.wikidata.org/sparql"

const (
	apiTimeout = 60 * time.Second
	// userAgent follows the Wikimedia policy: a descriptive name with a way to
	// reach the operator.
	userAgent = "tools.xdoubleu.com-books/1.0 " +
		"(https://tools.xdoubleu.com; book series coverage check)"
	// requestInterval keeps well under the query service's concurrency limits.
	requestInterval = 2 * time.Second
	maxAttempts     = 3
)

// Wikidata classes of a series item that make it a story series. Publisher's
// collections (Penguin Classics and similar) are instances of other classes
// and so dropped.
const (
	classNovelSeries           = "Q1667921"
	classSeriesOfCreativeWorks = "Q7725310"
)

type client struct {
	http *httpclient.Client
}

// New creates a Wikidata client.
func New(logger *slog.Logger) services.SeriesLookup {
	return client{http: httpclient.New(httpclient.Config{
		Name:        "wikidata",
		Logger:      logger,
		UserAgent:   userAgent,
		Timeout:     apiTimeout,
		MaxAttempts: maxAttempts,
		Limiter:     rate.NewLimiter(rate.Every(requestInterval), 1),
		// The job returns one joined error per run, which is reported once.
		NoReport: true,
	})}
}

// SetEndpoint overrides the SPARQL endpoint. Tests only.
func SetEndpoint(u string) { endpoint = u }

const seriesFragment = `
  ?st ps:P179 ?series .
  OPTIONAL { ?st pq:P1545 ?ordinal . }
  ?series wdt:P31 ?class .
  ?series rdfs:label ?seriesLabel . FILTER(LANG(?seriesLabel) = "en")`

func (c client) SeriesByISBN13(
	ctx context.Context,
	isbns []string,
) (map[string]services.SeriesClaim, error) {
	if len(isbns) == 0 {
		return nil, nil //nolint:nilnil // nothing to look up
	}
	byHyphenated := map[string]string{}
	var values []string
	for _, isbn := range isbns {
		for _, h := range hyphenations(isbn) {
			byHyphenated[h] = isbn
			values = append(values, strconv.Quote(h))
		}
	}
	// P212 is stored hyphenated; matching its literal lets the query service
	// use the index instead of scanning every ISBN-13 statement.
	query := `SELECT ?raw ?seriesLabel ?ordinal ?class WHERE {
  VALUES ?raw { ` + strings.Join(values, " ") + ` }
  ?ed wdt:P212 ?raw .
  ?ed wdt:P629 ?work .
  { ?work p:P179 ?st } UNION { ?ed p:P179 ?st }` + seriesFragment + `
}`
	rows, err := c.query(ctx, query)
	if err != nil {
		return nil, err
	}
	out := map[string]services.SeriesClaim{}
	for _, row := range pickSeries(rows, "raw") {
		if isbn, ok := byHyphenated[row.key]; ok {
			out[isbn] = row.series
		}
	}
	return out, nil
}

func (c client) SeriesByTitleAuthor(
	ctx context.Context,
	title, author string,
) (*services.SeriesClaim, error) {
	if title == "" || author == "" {
		return nil, nil //nolint:nilnil // too little to match on
	}
	query := `SELECT ?seriesLabel ?ordinal ?class WHERE {
  ?work rdfs:label ` + strconv.Quote(title) + `@en ;
        wdt:P50 ?author ;
        p:P179 ?st .
  ?author rdfs:label ` + strconv.Quote(author) + `@en .` + seriesFragment + `
}`
	rows, err := c.query(ctx, query)
	if err != nil {
		return nil, err
	}
	picked := pickSeries(rows, "")
	if len(picked) == 0 {
		return nil, nil //nolint:nilnil // no match
	}
	return &picked[0].series, nil
}

type bindingValue struct {
	Value string `json:"value"`
}

type sparqlResponse struct {
	Results struct {
		Bindings []map[string]bindingValue `json:"bindings"`
	} `json:"results"`
}

func (c client) query(
	ctx context.Context,
	q string,
) ([]map[string]bindingValue, error) {
	req := httpclient.NewRequest(
		http.MethodGet, endpoint+"?format=json&query="+url.QueryEscape(q),
	).SetHeader("Accept", "application/sparql-results+json")

	resp, err := c.http.Do(ctx, req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf(
			"wikidata API returned %d: %s",
			resp.StatusCode,
			resp.Snippet(),
		)
	}
	var out sparqlResponse
	if err = json.NewDecoder(bytes.NewReader(resp.Body)).Decode(&out); err != nil {
		return nil, err
	}
	return out.Results.Bindings, nil
}

type keyedSeries struct {
	key    string
	series services.SeriesClaim
}

// pickSeries keeps rows whose series class is a literary one and returns one
// series per key (the value of keyVar; "" for a single-book query), the first
// seen, in row order.
func pickSeries(rows []map[string]bindingValue, keyVar string) []keyedSeries {
	var out []keyedSeries
	seen := map[string]bool{}
	for _, row := range rows {
		class := row["class"].Value
		if !isLiteraryClass(class) {
			continue
		}
		key := row[keyVar].Value
		name := row["seriesLabel"].Value
		if name == "" || seen[key] {
			continue
		}
		seen[key] = true
		s := services.SeriesClaim{Name: name, Position: nil}
		if p, err := strconv.ParseFloat(row["ordinal"].Value, 64); err == nil {
			s.Position = &p
		}
		out = append(out, keyedSeries{key: key, series: s})
	}
	return out
}

func isLiteraryClass(uri string) bool {
	id := uri[strings.LastIndex(uri, "/")+1:]
	return id == classNovelSeries || id == classSeriesOfCreativeWorks
}

// hyphenations returns the plausible hyphenated forms of a 13-digit ISBN:
// every split of the 9 digits after the prefix into registration group,
// registrant and publication of 1-5, 1-7 and at least 1 digits. Without the
// registration-group range tables the right one is unknown, and a few extra
// literals cost the index lookup nothing.
func hyphenations(isbn string) []string {
	const prefixLen, bodyLen, maxGroup, maxRegistrant = 3, 9, 5, 7
	if len(isbn) != prefixLen+bodyLen+1 {
		return nil
	}
	var out []string
	for g := 1; g <= maxGroup; g++ {
		for r := 1; r <= maxRegistrant && g+r < bodyLen; r++ {
			a := prefixLen + g
			b := a + r
			out = append(out, isbn[:prefixLen]+"-"+isbn[prefixLen:a]+"-"+
				isbn[a:b]+"-"+isbn[b:prefixLen+bodyLen]+"-"+isbn[prefixLen+bodyLen:])
		}
	}
	return out
}
