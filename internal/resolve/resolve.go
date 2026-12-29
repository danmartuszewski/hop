package resolve

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/danmartuszewski/hop/internal/config"
	"github.com/danmartuszewski/hop/internal/fuzzy"
)

// MatchMethod describes how a target was resolved.
type MatchMethod int

const (
	MatchNamedGroup MatchMethod = iota
	MatchProjectEnv
	MatchGlob
	MatchFuzzy
	MatchNone
)

func (m MatchMethod) String() string {
	switch m {
	case MatchNamedGroup:
		return "named group"
	case MatchProjectEnv:
		return "project-env pattern"
	case MatchGlob:
		return "glob pattern"
	case MatchFuzzy:
		return "fuzzy match"
	default:
		return "none"
	}
}

// ResolveResult contains the resolved connections and how they were matched.
type ResolveResult struct {
	Connections []config.Connection
	Method      MatchMethod
}

// ResolveTarget resolves a target string to connections, returning
// both the matched connections and the method used.
func ResolveTarget(target string, cfg *config.Config) (*ResolveResult, error) {
	// Named groups take precedence even when no members resolve.
	matches := fuzzy.MatchGroup(target, cfg)
	if _, ok := cfg.Groups[target]; ok {
		return &ResolveResult{Connections: matches, Method: MatchNamedGroup}, nil
	}

	// Project-env pattern
	if len(matches) > 0 {
		return &ResolveResult{Connections: matches, Method: MatchProjectEnv}, nil
	}

	// Glob pattern
	if strings.ContainsAny(target, "*?") {
		match, err := globMatcher(target)
		if err != nil {
			return nil, fmt.Errorf("invalid pattern '%s': %w", target, err)
		}

		connections := fuzzy.FilterConnections(cfg.Connections, func(conn *config.Connection) bool {
			return match(conn.ID)
		})
		return &ResolveResult{Connections: connections, Method: MatchGlob}, nil
	}

	// Fuzzy match
	if conn := fuzzy.FindBestMatch(target, cfg.Connections); conn != nil {
		return &ResolveResult{Connections: []config.Connection{*conn}, Method: MatchFuzzy}, nil
	}

	return &ResolveResult{Method: MatchNone}, nil
}

// globMatcher handles a single '*' without compiling or running a regexp.
func globMatcher(glob string) (func(string) bool, error) {
	before, after, star := strings.Cut(glob, "*")
	// Keep regexp's handling of invalid UTF-8 and Unicode replacement runes.
	if star && !strings.Contains(after, "*") && !strings.Contains(glob, "?") && !strings.ContainsRune(glob, utf8.RuneError) {
		return func(id string) bool {
			if len(id) < len(before)+len(after) || !strings.HasPrefix(id, before) || !strings.HasSuffix(id, after) {
				return false
			}
			// Like regexp's .*, the wildcard cannot span a newline.
			return !strings.Contains(id[len(before):len(id)-len(after)], "\n")
		}, nil
	}
	re, err := regexp.Compile(globToRegex(glob))
	if err != nil {
		return nil, err
	}
	return re.MatchString, nil
}

// globToRegex converts a simple glob pattern to a regex pattern.
func globToRegex(glob string) string {
	pattern := regexp.QuoteMeta(glob)
	pattern = strings.ReplaceAll(pattern, "\\*", ".*")
	pattern = strings.ReplaceAll(pattern, "\\?", ".")
	return "^" + pattern + "$"
}
