package services

import (
	"cmp"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/apps/books/api/internal/ebookmeta"
)

// DuplicateGroup holds library entries judged to be the same book. Entries[0]
// is the suggested winner: the most complete metadata, which MergeBooks does
// not consolidate.
type DuplicateGroup struct {
	Entries []domain.UserBook
	// Reason is the strongest matching signal: "isbn13" | "title+author"
	Reason string
}

// parentheticalRe matches series/edition annotations like "(Series, #1)".
var parentheticalRe = regexp.MustCompile(`[(\[][^)\]]*[)\]]`)

// volumeNumberRe matches a keyword-marked volume number ("Vol. 2", "Part 1").
// A bare "#1" has no keyword and stays stripped as noise.
var volumeNumberRe = regexp.MustCompile(
	`(?i)\b(?:volume|vol|book|part|edition|ed)\.?\s*#?\s*(\d+)`,
)

func volumeNumbers(s string) []string {
	matches := volumeNumberRe.FindAllStringSubmatch(s, -1)
	nums := make([]string, 0, len(matches))
	for _, m := range matches {
		nums = append(nums, m[1])
	}
	return nums
}

// stripAnnotations drops subtitle/series/edition noise (after ':', ';', " - ",
// and bracketed segments), re-appending any stripped volume number so distinct
// volumes never normalize the same.
func stripAnnotations(s string) string {
	raw := s
	main := s
	if idx := strings.IndexByte(main, ':'); idx >= 0 {
		main = main[:idx]
	}
	if idx := strings.IndexByte(main, ';'); idx >= 0 {
		main = main[:idx]
	}
	if idx := strings.Index(main, " - "); idx >= 0 {
		main = main[:idx]
	}
	main = strings.TrimSpace(parentheticalRe.ReplaceAllString(main, ""))

	if lost := lostVolumeNumbers(raw, main); lost != "" {
		main = strings.TrimSpace(main + " " + lost)
	}
	return main
}

// lostVolumeNumbers returns the volume numbers in raw but not main (multiset
// difference), space-joined.
func lostVolumeNumbers(raw, main string) string {
	mainCounts := map[string]int{}
	for _, n := range volumeNumbers(main) {
		mainCounts[n]++
	}
	var missing []string
	for _, n := range volumeNumbers(raw) {
		if mainCounts[n] > 0 {
			mainCounts[n]--
			continue
		}
		missing = append(missing, n)
	}
	return strings.Join(missing, " ")
}

func isLeadingArticle(w string) bool {
	return strings.EqualFold(w, "the") || strings.EqualFold(w, "a") ||
		strings.EqualFold(w, "an")
}

func stripLeadingArticle(s string) string {
	fields := strings.Fields(s)
	if len(fields) > 1 && isLeadingArticle(fields[0]) {
		return strings.Join(fields[1:], " ")
	}
	return s
}

// normalizeTitle folds case and diacritics, strips annotations, a leading
// article and non-alphanumerics. Returns "" for garbage metadata.
func normalizeTitle(s string) string {
	s = stripAnnotations(s)
	s = stripLeadingArticle(s)
	return normalizeString(s)
}

// titleTokens is normalizeTitle but keeps word boundaries, for fuzzy matching.
func titleTokens(s string) []string {
	s = stripAnnotations(s)
	words := strings.Fields(s)
	tokens := make([]string, 0, len(words))
	for i, w := range words {
		if i == 0 && isLeadingArticle(w) {
			continue
		}
		if nw := normalizeString(w); nw != "" {
			tokens = append(tokens, nw)
		}
	}
	return tokens
}

// tokenSimilarity returns the Jaccard similarity of two token sets (0 if
// either is empty).
func tokenSimilarity(a, b []string) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	setA := make(map[string]struct{}, len(a))
	for _, t := range a {
		setA[t] = struct{}{}
	}
	setB := make(map[string]struct{}, len(b))
	for _, t := range b {
		setB[t] = struct{}{}
	}
	intersection := 0
	for t := range setA {
		if _, ok := setB[t]; ok {
			intersection++
		}
	}
	union := len(setA) + len(setB) - intersection
	if union == 0 {
		return 0
	}
	return float64(intersection) / float64(union)
}

func isNumericToken(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

// romanNumeralRe matches only canonical numerals so words like "civil" are
// rejected; the empty match is guarded in isEnumeratorToken.
var romanNumeralRe = regexp.MustCompile(
	`(?i)^m{0,3}(?:c[md]|d?c{0,3})(?:x[cl]|l?x{0,3})(?:i[xv]|v?i{0,3})$`,
)

func isEnumeratorToken(s string) bool {
	return s != "" && (isNumericToken(s) || romanNumeralRe.MatchString(s))
}

func enumeratorTokens(tokens []string) []string {
	var nums []string
	for _, t := range tokens {
		if isEnumeratorToken(t) {
			nums = append(nums, t)
		}
	}
	return nums
}

// enumeratorTokensDiffer reports whether a and b disagree on their ordered
// volume/edition tokens: "Book 1" vs "Book 2" must never fuzzy-match, and
// "Book 1 Edition 2" vs "Book 2 Edition 1" differ too.
func enumeratorTokensDiffer(a, b []string) bool {
	na, nb := enumeratorTokens(a), enumeratorTokens(b)
	if len(na) != len(nb) {
		return true
	}
	for i := range na {
		if na[i] != nb[i] {
			return true
		}
	}
	return false
}

func titlesFuzzyMatch(a, b []string) bool {
	return tokenSimilarity(a, b) >= titleSimilarityThreshold &&
		!enumeratorTokensDiffer(a, b)
}

// titleSimilarityThreshold: "The Fellowship of the Ring" matches its reordered
// form (1.0) but not "The Return of the King" (~0.33).
const titleSimilarityThreshold = 0.7

// normalizeAuthor reduces a name to its folded last name, from either
// "Last, First" or "First Last".
func normalizeAuthor(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if idx := strings.IndexByte(s, ','); idx >= 0 {
		s = s[:idx]
	} else {
		parts := strings.Fields(s)
		if len(parts) > 0 {
			s = parts[len(parts)-1]
		}
	}
	return normalizeString(s)
}

// nameTokens folds a name into its word set, whatever the order or comma use.
// Single-letter initials are dropped unless nothing else remains.
func nameTokens(s string) map[string]struct{} {
	all := map[string]struct{}{}
	long := map[string]struct{}{}
	for _, w := range strings.FieldsFunc(s, func(r rune) bool {
		return unicode.IsSpace(r) || r == ','
	}) {
		n := normalizeString(w)
		if n == "" {
			continue
		}
		all[n] = struct{}{}
		if len([]rune(n)) > 1 {
			long[n] = struct{}{}
		}
	}
	if len(long) > 0 {
		return long
	}
	return all
}

// nameKey is the sorted token set, equal for names differing only in order.
func nameKey(s string) string {
	toks := slices.Sorted(maps.Keys(nameTokens(s)))
	return strings.Join(toks, " ")
}

func hasNames(authors []string) bool {
	return slices.ContainsFunc(
		authors,
		func(a string) bool { return len(nameTokens(a)) > 0 },
	)
}

// namesMatch reports whether one name's words all appear in the other's, so
// "Brandon Sanderson", "Sanderson, Brandon" and "Sanderson" all match.
func namesMatch(a, b string) bool {
	ta, tb := nameTokens(a), nameTokens(b)
	if len(ta) == 0 || len(tb) == 0 {
		return false
	}
	if len(ta) > len(tb) {
		ta, tb = tb, ta
	}
	for k := range ta {
		if _, ok := tb[k]; !ok {
			return false
		}
	}
	return true
}

// authorsOverlap reports whether any author in a matches any in b.
func authorsOverlap(a, b []string) bool {
	for _, x := range a {
		for _, y := range b {
			if namesMatch(x, y) {
				return true
			}
		}
	}
	return false
}

// normalizeISBN strips non-digits so formatted and plain ISBNs compare equal.
func normalizeISBN(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// normalizeString folds case and diacritics and drops non-alphanumerics.
func normalizeString(s string) string {
	t := transform.Chain(
		norm.NFD,
		runes.Remove(runes.In(unicode.Mn)),
		norm.NFC,
	)
	folded, _, _ := transform.String(t, s)

	var b strings.Builder
	for _, r := range strings.ToLower(folded) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Status ranks for merge consolidation (higher wins). A custom shelf is a
// deliberate placement so outranks built-ins; dropped ranks lowest.
const (
	statusRankShelf   = 4
	statusRankRead    = 3
	statusRankReading = 2
	statusRankToRead  = 1
	statusRankDropped = 0
)

// Richness weights: bucket sizes ensure a higher-weight field is never
// outweighed by lower ones. Metadata > status > tags > age; formats are
// excluded since MergeBooks repoints every format anyway.
const (
	richnessCompletenessWeight = 100_000_000
	richnessStatusWeight       = 1_000_000
	richnessTagsWeight         = 100
	richnessSecondsPerHour     = 3600
	// richnessMaxAgeHours keeps the age penalty out of the tags bucket (~7.5 years).
	richnessMaxAgeHours = 65535
)

// Signal strength for duplicate matching (higher = more confident).
const (
	signalISBN13      = 2
	signalTitleAuthor = 1
)

const minDuplicateGroupSize = 2

// statusRank ranks a status for merge consolidation (higher wins); "" is 0.
func statusRank(status string) int {
	switch status {
	case domain.StatusRead:
		return statusRankRead
	case domain.StatusReading:
		return statusRankReading
	case domain.StatusToRead:
		return statusRankToRead
	case domain.StatusDropped:
		return statusRankDropped
	case "":
		return 0
	default:
		return statusRankShelf
	}
}

// metadataCompleteness counts populated Book fields; 0 for nil.
func metadataCompleteness(book *domain.Book) int {
	if book == nil {
		return 0
	}
	score := 0
	if len(book.Authors) > 0 {
		score++
	}
	if book.ISBN13 != nil && *book.ISBN13 != "" {
		score++
	}
	if book.CoverURL != nil && *book.CoverURL != "" {
		score++
	}
	if book.Description != nil && *book.Description != "" {
		score++
	}
	if book.PageCount != nil && *book.PageCount > 0 {
		score++
	}
	return score
}

// richness scores a UserBook for winner selection (higher is better).
func richness(ub domain.UserBook) int {
	score := metadataCompleteness(ub.Book) * richnessCompletenessWeight
	score += statusRank(ub.Status) * richnessStatusWeight
	score += len(ub.Tags) * richnessTagsWeight
	// Earlier added_at wins; clamped so it never flips higher-weight buckets.
	seconds := int(ub.AddedAt.Unix())
	if seconds > 0 {
		score -= min(seconds/richnessSecondsPerHour, richnessMaxAgeHours)
	}
	return score
}

func signalStrengthFor(reason string) int {
	switch reason {
	case "isbn13":
		return signalISBN13
	case "title+author":
		return signalTitleAuthor
	default:
		return 0
	}
}

// FindDuplicateGroups groups entries sharing an ISBN13, or a normalised title
// (exact or fuzzy, see titlesFuzzyMatch) plus an author last name. Entries[0]
// is the richest; groups are sorted by signal strength, winner title, then
// BookID so the order is deterministic.
func FindDuplicateGroups(lib []domain.UserBook) []DuplicateGroup {
	if len(lib) < minDuplicateGroupSize {
		return nil
	}
	norms := normalizeBooks(lib)
	groups := newDuplicateSet(len(lib))
	groups.unionBuckets(isbnBuckets(norms), "isbn13")
	groups.unionBuckets(titleAuthorBuckets(norms), "title+author")
	groups.unionFuzzy(norms, authorBuckets(norms))
	return groups.collect(lib)
}

// bookNorm is an entry's matching keys; the zero value has no book.
type bookNorm struct {
	isbn13  string
	title   string
	tokens  []string // fuzzy-matching title tokens
	authors []string // normalised last names
}

func normalizeBooks(lib []domain.UserBook) []bookNorm {
	norms := make([]bookNorm, len(lib))
	for i, ub := range lib {
		b := ub.Book
		if b == nil {
			continue
		}
		var bn bookNorm
		if b.ISBN13 != nil {
			bn.isbn13 = normalizeISBN(*b.ISBN13)
		}
		bn.title = normalizeTitle(b.Title)
		bn.tokens = titleTokens(b.Title)
		bn.authors = make([]string, 0, len(b.Authors))
		for _, a := range b.Authors {
			if na := normalizeAuthor(a); na != "" {
				bn.authors = append(bn.authors, na)
			}
		}
		norms[i] = bn
	}
	return norms
}

func isbnBuckets(norms []bookNorm) map[string][]int {
	buckets := make(map[string][]int, len(norms))
	for i, bn := range norms {
		if bn.isbn13 != "" {
			buckets[bn.isbn13] = append(buckets[bn.isbn13], i)
		}
	}
	return buckets
}

func titleAuthorBuckets(norms []bookNorm) map[string][]int {
	buckets := make(map[string][]int, len(norms))
	for i, bn := range norms {
		if bn.title == "" {
			continue
		}
		for _, a := range bn.authors {
			key := bn.title + "\x00" + a
			buckets[key] = append(buckets[key], i)
		}
	}
	return buckets
}

func authorBuckets(norms []bookNorm) map[string][]int {
	buckets := make(map[string][]int, len(norms))
	for i, bn := range norms {
		for _, a := range bn.authors {
			buckets[a] = append(buckets[a], i)
		}
	}
	return buckets
}

// duplicateSet is a union-find over library entries that keeps, per group, the
// strongest signal that joined it.
type duplicateSet struct {
	parent []int
	reason []string
}

func newDuplicateSet(n int) *duplicateSet {
	parent := make([]int, n)
	for i := range parent {
		parent[i] = i
	}
	return &duplicateSet{parent: parent, reason: make([]string, n)}
}

func (d *duplicateSet) find(x int) int {
	if d.parent[x] != x {
		d.parent[x] = d.find(d.parent[x])
	}
	return d.parent[x]
}

func (d *duplicateSet) union(a, b int, signal string) {
	ra, rb := d.find(a), d.find(b)
	if ra != rb {
		d.parent[rb] = ra
	}
	if signalStrengthFor(signal) > signalStrengthFor(d.reason[ra]) {
		d.reason[ra] = signal
	}
}

func (d *duplicateSet) unionBuckets(buckets map[string][]int, signal string) {
	for _, members := range buckets {
		for k := 1; k < len(members); k++ {
			d.union(members[0], members[k], signal)
		}
	}
}

// unionFuzzy compares pairwise within each author bucket. Fine at
// personal-library scale; add a blocking index if that ever changes.
func (d *duplicateSet) unionFuzzy(norms []bookNorm, buckets map[string][]int) {
	for _, members := range buckets {
		for x := 1; x < len(members); x++ {
			for y := range x {
				a, b := members[x], members[y]
				if d.find(a) != d.find(b) &&
					titlesFuzzyMatch(norms[a].tokens, norms[b].tokens) {
					d.union(a, b, "title+author")
				}
			}
		}
	}
}

// richestFirst orders entries by richness, then BookID.
func richestFirst(lib []domain.UserBook) func(a, b int) int {
	return func(a, b int) int {
		ra, rb := richness(lib[a]), richness(lib[b])
		if ra != rb {
			return rb - ra
		}
		return strings.Compare(lib[a].BookID.String(), lib[b].BookID.String())
	}
}

// collect builds the groups large enough to report, in their reported order.
func (d *duplicateSet) collect(lib []domain.UserBook) []DuplicateGroup {
	groups := make(map[int][]int)
	for i := range lib {
		r := d.find(i)
		groups[r] = append(groups[r], i)
	}

	var result []DuplicateGroup
	for root, members := range groups {
		if len(members) < minDuplicateGroupSize {
			continue
		}
		slices.SortFunc(members, richestFirst(lib))
		entries := make([]domain.UserBook, len(members))
		for k, idx := range members {
			entries[k] = lib[idx]
		}
		result = append(result, DuplicateGroup{
			Entries: entries,
			Reason:  d.reason[root],
		})
	}

	if len(result) == 0 {
		return nil
	}
	slices.SortFunc(result, compareGroups)
	return result
}

// compareGroups orders groups by signal strength, winner title, then BookID.
func compareGroups(a, b DuplicateGroup) int {
	return cmp.Or(
		cmp.Compare(signalStrengthFor(b.Reason), signalStrengthFor(a.Reason)),
		strings.Compare(winnerTitle(a), winnerTitle(b)),
		strings.Compare(winnerID(a), winnerID(b)),
	)
}

func winnerTitle(g DuplicateGroup) string {
	if len(g.Entries) == 0 || g.Entries[0].Book == nil {
		return ""
	}
	return strings.ToLower(g.Entries[0].Book.Title)
}

func winnerID(g DuplicateGroup) string {
	if len(g.Entries) == 0 {
		return ""
	}
	return g.Entries[0].BookID.String()
}

// matchLibraryByMetadata returns the entry whose normalized title matches and
// which shares an author last name, or nil (also when the file has no title
// or no authors).
func matchLibraryByMetadata(
	lib []domain.UserBook,
	meta ebookmeta.Metadata,
) *domain.UserBook {
	fileTitle := normalizeTitle(meta.Title)
	if fileTitle == "" || len(meta.Authors) == 0 {
		return nil
	}

	fileAuthors := make(map[string]struct{}, len(meta.Authors))
	for _, a := range meta.Authors {
		if n := normalizeAuthor(a); n != "" {
			fileAuthors[n] = struct{}{}
		}
	}
	if len(fileAuthors) == 0 {
		return nil
	}

	for i := range lib {
		ub := &lib[i]
		if ub.Book == nil {
			continue
		}
		if normalizeTitle(ub.Book.Title) != fileTitle {
			continue
		}
		for _, a := range ub.Book.Authors {
			if _, ok := fileAuthors[normalizeAuthor(a)]; ok {
				return ub
			}
		}
	}
	return nil
}

// matchCatalogByMetadata adds a fuzzy fallback (FindDuplicateGroups' title
// similarity) to matchLibraryByMetadata so a reordered or subtitle-variant
// title still resolves to an existing catalog entry.
func matchCatalogByMetadata(
	catalog []domain.UserBook,
	meta ebookmeta.Metadata,
) *domain.UserBook {
	if ub := matchLibraryByMetadata(catalog, meta); ub != nil {
		return ub
	}

	fileAuthors := make(map[string]struct{}, len(meta.Authors))
	for _, a := range meta.Authors {
		if n := normalizeAuthor(a); n != "" {
			fileAuthors[n] = struct{}{}
		}
	}
	if len(fileAuthors) == 0 {
		return nil
	}
	fileTokens := titleTokens(meta.Title)
	if len(fileTokens) == 0 {
		return nil
	}

	for i := range catalog {
		ub := &catalog[i]
		if ub.Book == nil {
			continue
		}
		if !titlesFuzzyMatch(fileTokens, titleTokens(ub.Book.Title)) {
			continue
		}
		for _, a := range ub.Book.Authors {
			if _, ok := fileAuthors[normalizeAuthor(a)]; ok {
				return ub
			}
		}
	}
	return nil
}
