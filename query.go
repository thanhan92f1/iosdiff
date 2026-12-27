package iosdiff

import (
	"encoding/json"
	"io"
	"regexp"
	"strings"
)

// Match is a node found by Query.
type Match struct {
	// Path holds the texts of the node's ancestors, outermost first.
	Path []string `json:"path"`
	Node *Node    `json:"node"`
}

// CompileQuery compiles query patterns. Each pattern is anchored at the
// start of the line (but not at the end), so "interface Gig" matches every
// GigabitEthernet interface.
func CompileQuery(patterns []string) ([]*regexp.Regexp, error) {
	anchored := make([]string, len(patterns))
	for i, p := range patterns {
		anchored[i] = "^(?:" + p + ")"
	}
	return CompilePatterns(anchored)
}

// Query returns the nodes reached by matching patterns[0] against top-level
// lines, patterns[1] against their children, and so on. The nodes matched by
// the last pattern are returned with their subtrees.
func (c *Config) Query(patterns ...*regexp.Regexp) []Match {
	if len(patterns) == 0 {
		return nil
	}
	var out []Match
	var walk func(nodes []*Node, depth int, path []string)
	walk = func(nodes []*Node, depth int, path []string) {
		for _, n := range nodes {
			if !patterns[depth].MatchString(n.Text) {
				continue
			}
			if depth == len(patterns)-1 {
				out = append(out, Match{Path: append([]string(nil), path...), Node: n})
				continue
			}
			walk(n.Children, depth+1, append(path, n.Text))
		}
	}
	walk(c.Children, 0, nil)
	return out
}

// WriteMatchesText writes matches as configuration snippets: each match
// is preceded by those of its ancestors that differ from the previous
// match's ancestors.
func WriteMatchesText(w io.Writer, matches []Match) error {
	var sb strings.Builder
	var prev []string
	for _, m := range matches {
		common := 0
		for common < len(prev) && common < len(m.Path) && prev[common] == m.Path[common] {
			common++
		}
		for d := common; d < len(m.Path); d++ {
			sb.WriteString(strings.Repeat(" ", d) + m.Path[d] + "\n")
		}
		lines, err := appendLines(nil, m.Node, len(m.Path))
		if err != nil {
			return err
		}
		for _, l := range lines {
			sb.WriteString(l + "\n")
		}
		prev = m.Path
	}
	_, err := io.WriteString(w, sb.String())
	return err
}

// WriteMatchesJSON writes matches as a JSON array.
func WriteMatchesJSON(w io.Writer, matches []Match) error {
	if matches == nil {
		matches = []Match{}
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(matches)
}
