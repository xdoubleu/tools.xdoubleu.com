package services

import (
	"fmt"
	"sort"
	"strings"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
)

const (
	maxReportExamples = 3
	// fieldNotFound counts books no source found; it isn't a metadata field.
	fieldNotFound = "not found anywhere"
)

// SourceCounts is how a source answered over one scan.
type SourceCounts struct {
	Matched  int
	NotFound int
	Errors   int
	// Skipped books were already resolved for the source, so not queried.
	Skipped int
}

// ResyncReport is the outcome of one catalog scan.
type ResyncReport struct {
	Books   int
	Sources map[string]*SourceCounts
	// Proposals is the number of books flagged for review.
	Proposals int
	// ByField counts flagged books per differing field.
	ByField map[string]int
	// Examples are a few book titles per ByField key.
	Examples     map[string][]string
	SeriesFilled int
}

func newResyncReport() ResyncReport {
	//nolint:exhaustruct // counters start at zero
	return ResyncReport{
		Sources:  map[string]*SourceCounts{},
		ByField:  map[string]int{},
		Examples: map[string][]string{},
	}
}

// sourceOutcome is one source's answer for one book.
type sourceOutcome struct {
	source string
	kind   string // matched, notfound, error or skipped
}

// sourceOutcomes classifies each configured source's answer for the book;
// unsearchable books are left out.
func (s *BookService) sourceOutcomes(
	book domain.Book,
	proposals []SourceProposal,
	unresolved map[string]bool,
	opts *scanOptions,
) []sourceOutcome {
	if (book.ISBN13 == nil || *book.ISBN13 == "") && book.Title == "" {
		return nil
	}
	var configured []string
	if s.uniCat != nil {
		configured = append(configured, "unicat")
	}
	if s.hardcover != nil {
		configured = append(configured, "hardcover")
	}
	var out []sourceOutcome
	for _, src := range configured {
		kind := "notfound"
		switch {
		case opts.skipKnown(src):
			kind = "skipped"
		case unresolved[src]:
			kind = "error"
		default:
			for _, p := range proposals {
				if p.Source == src {
					kind = "matched"
				}
			}
		}
		out = append(out, sourceOutcome{source: src, kind: kind})
	}
	return out
}

func (a *resyncAccumulator) countSources(outcomes []sourceOutcome) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, o := range outcomes {
		c := a.report.Sources[o.source]
		if c == nil {
			c = &SourceCounts{} //nolint:exhaustruct // counters start at zero
			a.report.Sources[o.source] = c
		}
		switch o.kind {
		case "matched":
			c.Matched++
		case "notfound":
			c.NotFound++
		case "error":
			c.Errors++
		default:
			c.Skipped++
		}
	}
}

// addFlagged counts a flagged book under each field a proposal changes.
func (a *resyncAccumulator) addFlagged(book domain.Book, proposals []SourceProposal) {
	fields := map[string]bool{}
	for _, p := range proposals {
		for _, f := range computeDifferences(book, p) {
			fields[f] = true
		}
	}
	if len(proposals) == 0 {
		fields[fieldNotFound] = true
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for f := range fields {
		a.report.ByField[f]++
		if len(a.report.Examples[f]) < maxReportExamples {
			a.report.Examples[f] = append(a.report.Examples[f], book.Title)
		}
	}
}

func (a *resyncAccumulator) addSeriesFilled() {
	a.mu.Lock()
	a.report.SeriesFilled++
	a.mu.Unlock()
}

// Changed reports whether the scan produced anything to look at.
func (r ResyncReport) Changed() bool {
	return r.Proposals > 0 || r.SeriesFilled > 0
}

// Text renders the scan's counts as plain text.
func (r ResyncReport) Text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Books scanned: %d\n", r.Books)

	for _, name := range sortedKeys(r.Sources) {
		c := r.Sources[name]
		fmt.Fprintf(&b, "%s: %d matched, %d not found, %d errors, %d already known\n",
			name, c.Matched, c.NotFound, c.Errors, c.Skipped)
	}

	fmt.Fprintf(&b, "\nProposals to review: %d\n", r.Proposals)
	for _, f := range sortedKeys(r.ByField) {
		fmt.Fprintf(&b, "- %s: %d (e.g. %s)\n",
			f, r.ByField[f], strings.Join(r.Examples[f], "; "))
	}
	fmt.Fprintf(&b, "\nSeries filled automatically: %d\n", r.SeriesFilled)
	return b.String()
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
