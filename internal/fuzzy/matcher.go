package fuzzy

import (
	"cmp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/danmartuszewski/hop/internal/config"
)

type Match struct {
	Connection *config.Connection
	Score      int
}

func FindMatches(query string, connections []config.Connection) []Match {
	return findMatches(strings.Fields(strings.ToLower(query)), connections)
}

// FindExactOrMatches skips fuzzy scoring when a single exact ID wins.
// Ambiguous case variants need the same tie-breaking as a full search.
func FindExactOrMatches(query string, connections []config.Connection) []Match {
	keywords := strings.Fields(strings.ToLower(query))
	if len(keywords) == 1 {
		var exact *config.Connection
		for i := range connections {
			if equalLower(connections[i].ID, keywords[0]) {
				if exact != nil {
					return findMatches(keywords, connections)
				}
				exact = &connections[i]
			}
		}
		if exact != nil {
			return []Match{{Connection: exact, Score: 1000}}
		}
	}
	return findMatches(keywords, connections)
}

func findMatches(keywords []string, connections []config.Connection) []Match {
	if len(keywords) == 0 {
		return nil
	}

	var matches []Match
nextConnection:
	for i := range connections {
		conn := &connections[i]
		id := strings.ToLower(conn.ID)
		totalScore := 0
		for _, kw := range keywords {
			score := scoreConnection(kw, id, conn)
			if score <= 0 {
				continue nextConnection
			}
			totalScore += score
		}
		matches = append(matches, Match{Connection: conn, Score: totalScore})
	}

	slices.SortFunc(matches, func(a, b Match) int {
		if a.Score != b.Score {
			return cmp.Compare(b.Score, a.Score)
		}
		return cmp.Compare(len(a.Connection.ID), len(b.Connection.ID))
	})

	return matches
}

func FindBestMatch(query string, connections []config.Connection) *config.Connection {
	matches := FindExactOrMatches(query, connections)
	if len(matches) == 0 {
		return nil
	}
	return matches[0].Connection
}

func FindByID(id string, connections []config.Connection) *config.Connection {
	for i := range connections {
		if connections[i].ID == id {
			return &connections[i]
		}
	}
	return nil
}

func scoreConnection(query, id string, conn *config.Connection) int {
	score := 0

	if id == query {
		return 1000
	}

	if strings.HasPrefix(id, query) {
		score = 200 - len(conn.ID)
	} else if strings.Contains(id, query) {
		score = 100 - len(conn.ID)
	} else if fuzzyMatch(query, id) {
		score = 50 - len(conn.ID)
	}

	// No other field can outrank an exact tag.
	if score >= 80 {
		return score
	}
	for _, tag := range conn.Tags {
		if equalLower(tag, query) {
			return 80
		}
		if score < 30 && containsLower(tag, query) {
			score = 30
		}
	}
	if score < 40 && containsLower(conn.Host, query) {
		return 40
	}
	if score < 35 && (containsLower(conn.Project, query) || containsLower(conn.Env, query)) {
		return 35
	}
	return score
}

func fuzzyMatch(pattern, text string) bool {
	if len(pattern) > len(text) {
		return false
	}
	pIdx := 0
	for tIdx := 0; tIdx < len(text) && pIdx < len(pattern); tIdx++ {
		if text[tIdx] == pattern[pIdx] {
			pIdx++
		}
	}
	return pIdx == len(pattern)
}

func MatchGroup(query string, cfg *config.Config) []config.Connection {
	if members, ok := cfg.Groups[query]; ok {
		return matchMembers(members, cfg.Connections)
	}

	queryLower := strings.ToLower(query)
	return FilterConnections(cfg.Connections, func(conn *config.Connection) bool {
		// The project name alone is already a prefix of project-env.
		prefix, _ := matchPrefixLower(conn.Project+"-"+conn.Env, queryLower)
		return prefix || (conn.Env != "" && equalLower(conn.Env, queryLower))
	})
}

func matchMembers(members []string, connections []config.Connection) []config.Connection {
	// For small groups a few linear scans are cheaper than building an index.
	var index map[string]*config.Connection
	if len(members) > 8 {
		index = make(map[string]*config.Connection, len(members))
		for _, id := range members {
			index[id] = nil
		}
		remaining := len(index)
		for i := range connections {
			id := connections[i].ID
			if conn, ok := index[id]; ok && conn == nil {
				index[id] = &connections[i]
				remaining--
				if remaining == 0 {
					break
				}
			}
		}
	}

	var matches []config.Connection
	for _, id := range members {
		var conn *config.Connection
		if index == nil {
			conn = FindByID(id, connections)
		} else {
			conn = index[id]
		}
		if conn != nil {
			if matches == nil {
				matches = make([]config.Connection, 0, len(members))
			}
			matches = append(matches, *conn)
		}
	}
	return matches
}

func MatchByTag(tag string, connections []config.Connection) []config.Connection {
	tagLower := strings.ToLower(tag)
	return FilterConnections(connections, func(conn *config.Connection) bool {
		return hasLowerTag(conn, tagLower)
	})
}

// HasTag reports whether any tag matches the full name, ignoring case.
func HasTag(conn *config.Connection, tag string) bool {
	return hasLowerTag(conn, strings.ToLower(tag))
}

func hasLowerTag(conn *config.Connection, tagLower string) bool {
	for _, t := range conn.Tags {
		if equalLower(t, tagLower) {
			return true
		}
	}
	return false
}

// FilterConnections collects lightweight indices before allocating the result,
// avoiding repeated copies of full connection structs as a slice grows.
func FilterConnections(connections []config.Connection, include func(*config.Connection) bool) []config.Connection {
	indices := make([]int, 0, 16)
	for i := range connections {
		if include(&connections[i]) {
			indices = append(indices, i)
		}
	}
	if len(indices) == 0 {
		return nil
	}
	result := make([]config.Connection, len(indices))
	for i, index := range indices {
		result[i] = connections[index]
	}
	return result
}

// ContainsIgnoreCase returns true if text contains substr, case-insensitively.
func ContainsIgnoreCase(text, substr string) bool {
	return containsLower(text, strings.ToLower(substr))
}

func equalLower(text, lower string) bool {
	_, exact := matchPrefixLower(text, lower)
	return exact
}

// Compare ASCII names directly, falling back to ToLower for Unicode (which
// can change the byte length and has different semantics from EqualFold).
func matchPrefixLower(text, lower string) (prefix, exact bool) {
	for i := 0; i < len(text) && i < len(lower); i++ {
		if text[i] >= utf8.RuneSelf {
			text = strings.ToLower(text)
			return strings.HasPrefix(text, lower), text == lower
		}
		if asciiLower(text[i]) != lower[i] {
			return false, false
		}
	}
	return len(text) >= len(lower), len(text) == len(lower)
}

func containsLower(text, lower string) bool {
	if lower == "" {
		return true
	}
	// Limit the direct prefix checks to short names to bound worst-case work.
	if len(text) > 64 {
		return strings.Contains(strings.ToLower(text), lower)
	}
	for i := 0; i < len(text); i++ {
		if text[i] >= utf8.RuneSelf {
			return strings.Contains(strings.ToLower(text), lower)
		}
		if asciiLower(text[i]) == lower[0] {
			if prefix, _ := matchPrefixLower(text[i+1:], lower[1:]); prefix {
				return true
			}
		}
	}
	return false
}

func asciiLower(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + 'a' - 'A'
	}
	return c
}
