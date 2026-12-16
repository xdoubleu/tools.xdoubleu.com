// Package authorname normalizes personal names between "Last, First" and
// "First Last" ordering.
package authorname

import (
	"sort"
	"strings"
)

// Normalize converts a "Last, First" formatted name to "First Last". Names
// without a comma are returned unchanged. Names with two or more commas
// (suffixes like "King, Martin Luther, Jr") are also returned unchanged
// rather than flipped wrong.
func Normalize(name string) string {
	last, first, found := strings.Cut(name, ",")
	if !found || strings.Contains(first, ",") {
		return name
	}
	last = strings.TrimSpace(last)
	first = strings.TrimSpace(first)
	if last == "" || first == "" {
		return name
	}
	return first + " " + last
}

// NormalizeAll splits every element into its people (see Split) and
// normalizes each to "First Last".
func NormalizeAll(names []string) []string {
	out := make([]string, 0, len(names))
	for _, name := range names {
		out = append(out, Split(name)...)
	}
	return out
}

// Split separates one string holding several people ("A B, C D" or
// "A B; C D" or "A B and C D") into normalized names, without splitting a
// single "Last, First". A lone comma splits only when both sides look like a
// full name (two or more words, no initials); a name with a suffix
// ("King, Martin Luther, Jr") stays whole.
func Split(name string) []string {
	var out []string
	for _, seg := range splitSeparators(name) {
		out = append(out, splitCommas(seg)...)
	}
	if len(out) == 0 {
		return []string{name}
	}
	return out
}

func splitSeparators(name string) []string {
	r := strings.NewReplacer(";", "|", " & ", "|", " and ", "|")
	var out []string
	for _, p := range strings.Split(r.Replace(name), "|") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func splitCommas(seg string) []string {
	parts := strings.Split(seg, ",")
	switch {
	case len(parts) == 1:
		return []string{seg}
	case len(parts) == 2 && (!fullName(parts[0]) || !fullName(parts[1])):
		return []string{Normalize(seg)}
	}
	trimmed := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			trimmed = append(trimmed, p)
		}
	}
	for _, p := range trimmed[1:] {
		if isSuffix(p) {
			return []string{seg}
		}
	}
	return trimmed
}

const minFullNameWords = 2

// fullName reports whether s has two or more words and none is an initial.
func fullName(s string) bool {
	words := strings.Fields(s)
	if len(words) < minFullNameWords {
		return false
	}
	for _, w := range words {
		if len(strings.TrimRight(w, ".")) <= 1 {
			return false
		}
	}
	return true
}

func isSuffix(s string) bool {
	switch strings.ToLower(strings.TrimRight(s, ".")) {
	case "jr", "sr", "ii", "iii", "iv", "phd", "md":
		return true
	}
	return false
}

// Reconcile keeps the owner's spelling: an incoming name made of the same words
// as an existing one (in any order) is replaced by the existing spelling.
func Reconcile(existing, incoming []string) []string {
	byKey := make(map[string]string, len(existing))
	for _, e := range existing {
		byKey[key(e)] = e
	}
	out := make([]string, len(incoming))
	for i, n := range incoming {
		out[i] = n
		if e, ok := byKey[key(n)]; ok && key(n) != "" {
			out[i] = e
		}
	}
	return out
}

func key(name string) string {
	words := strings.Fields(strings.ToLower(strings.ReplaceAll(name, ",", " ")))
	sort.Strings(words)
	return strings.Join(words, " ")
}
