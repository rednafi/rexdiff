package tui

import (
	"strings"
	"unicode"

	"github.com/sahilm/fuzzy"
)

// maxFileMatches limits the number of file search results.
const maxFileMatches = 50

// fuzzyFiles returns up to limit paths that match query and the total number of
// matches. If query is empty, recent paths come first.
func fuzzyFiles(paths, recent []string, query string, limit int) (hits []string, total int) {
	if query == "" {
		return recentFirst(paths, recent, limit), len(paths)
	}
	ms := fuzzy.Find(query, paths)
	for _, m := range ms[:min(len(ms), limit)] {
		hits = append(hits, m.Str)
	}
	return hits, len(ms)
}

// fuzzyIndices returns the indices of the labels that match query, best first.
func fuzzyIndices(query string, labels []string) []int {
	ms := fuzzy.Find(query, labels)
	indices := make([]int, len(ms))
	for i, m := range ms {
		indices[i] = m.Index
	}
	return indices
}

func recentFirst(paths, recent []string, limit int) []string {
	isRecent := make(map[string]bool, len(recent))
	for _, p := range recent {
		isRecent[p] = true
	}
	found := make(map[string]bool, len(recent))
	var others []string
	for _, p := range paths {
		if len(found) == len(isRecent) && len(others) >= limit {
			break
		}
		switch {
		case isRecent[p]:
			found[p] = true
		case len(others) < limit:
			others = append(others, p)
		}
	}
	var hits []string
	for _, p := range recent {
		if found[p] {
			hits = append(hits, p)
			delete(found, p) // a path listed twice in recent appears once
		}
	}
	hits = append(hits, others...)
	return hits[:min(len(hits), limit)]
}

// searchMatches reports whether text contains query, with smart case. It ignores
// case for ASCII letters only.
func searchMatches(text, query string) bool { return searchIndex(text, query) >= 0 }

// searchIndex returns the byte offset of the first searchMatches match, or -1.
func searchIndex(text, query string) int {
	if query == "" {
		return -1
	}
	if strings.ContainsFunc(query, unicode.IsUpper) {
		return strings.Index(text, query)
	}
	// Lowering ASCII letters keeps the byte offsets.
	return strings.Index(lowerASCII(text), query)
}

// searchAll returns the byte offsets of the searchMatches matches, without overlaps.
func searchAll(text, query string) []int {
	if query == "" {
		return nil
	}
	if !strings.ContainsFunc(query, unicode.IsUpper) {
		text = lowerASCII(text)
	}
	var found []int
	for from := 0; ; {
		i := strings.Index(text[from:], query)
		if i < 0 {
			return found
		}
		found = append(found, from+i)
		from += i + len(query)
	}
}

func lowerASCII(s string) string {
	i := strings.IndexFunc(s, func(r rune) bool { return 'A' <= r && r <= 'Z' })
	if i < 0 {
		return s
	}
	b := []byte(s)
	for k := i; k < len(b); k++ {
		if c := b[k]; 'A' <= c && c <= 'Z' {
			b[k] = c + 'a' - 'A'
		}
	}
	return string(b)
}
