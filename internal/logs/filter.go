package logs

import (
	"regexp"
	"strings"
)

// Matcher applies a Filter to log entries and reports whether each passes.
type Matcher struct {
	filter      Filter
	minSeverity int
	grepRe      *regexp.Regexp
	grepLower   string
}

// NewMatcher compiles a Filter into an efficient Matcher.
func NewMatcher(f Filter) (*Matcher, error) {
	m := &Matcher{
		filter:      f,
		minSeverity: levelSeverity(f.MinLevel),
	}

	if f.Grep != "" {
		if f.CaseSensitive {
			re, err := regexp.Compile(f.Grep)
			if err != nil {
				// Fall back to literal substring match.
				m.grepLower = f.Grep
			} else {
				m.grepRe = re
			}
		} else {
			re, err := regexp.Compile("(?i)" + f.Grep)
			if err != nil {
				m.grepLower = strings.ToLower(f.Grep)
			} else {
				m.grepRe = re
			}
		}
	}

	return m, nil
}

// Match returns true if the entry passes all filter criteria.
func (m *Matcher) Match(e Entry) bool {
	// Level filter.
	if m.filter.MinLevel != "" {
		entrySeverity := levelSeverity(e.Level)
		// Unknown (-1) always passes the level filter.
		if entrySeverity >= 0 && entrySeverity < m.minSeverity {
			return false
		}
	}

	// Time range filter.
	if !m.filter.Since.IsZero() && !e.Timestamp.IsZero() {
		if e.Timestamp.Before(m.filter.Since) {
			return false
		}
	}
	if !m.filter.Until.IsZero() && !e.Timestamp.IsZero() {
		if e.Timestamp.After(m.filter.Until) {
			return false
		}
	}

	// Grep filter.
	if m.grepRe != nil {
		if !m.grepRe.MatchString(e.Message) && !m.grepRe.MatchString(e.Raw) {
			return false
		}
	} else if m.grepLower != "" {
		target := e.Message
		if !m.filter.CaseSensitive {
			target = strings.ToLower(target)
		}
		if !strings.Contains(target, m.grepLower) {
			raw := e.Raw
			if !m.filter.CaseSensitive {
				raw = strings.ToLower(raw)
			}
			if !strings.Contains(raw, m.grepLower) {
				return false
			}
		}
	}

	return true
}

// FilterEntries applies a filter to a slice of entries, returning only matches.
func FilterEntries(entries []Entry, f Filter) ([]Entry, error) {
	matcher, err := NewMatcher(f)
	if err != nil {
		return nil, err
	}

	var out []Entry
	for _, e := range entries {
		if matcher.Match(e) {
			out = append(out, e)
		}
	}
	return out, nil
}

// SearchWithContext returns matching entries plus N lines of context around each.
func SearchWithContext(entries []Entry, f Filter, contextLines int) ([]Entry, error) {
	matcher, err := NewMatcher(f)
	if err != nil {
		return nil, err
	}

	// Find matching indices.
	matchIndices := make(map[int]bool)
	for i, e := range entries {
		if matcher.Match(e) {
			matchIndices[i] = true
		}
	}

	if len(matchIndices) == 0 {
		return nil, nil
	}

	// Expand context window around each match.
	include := make(map[int]bool)
	for idx := range matchIndices {
		start := idx - contextLines
		if start < 0 {
			start = 0
		}
		end := idx + contextLines
		if end >= len(entries) {
			end = len(entries) - 1
		}
		for i := start; i <= end; i++ {
			include[i] = true
		}
	}

	// Collect in order.
	var out []Entry
	for i := 0; i < len(entries); i++ {
		if include[i] {
			out = append(out, entries[i])
		}
	}
	return out, nil
}
