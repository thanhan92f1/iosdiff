package iosdiff

import "regexp"

// Normalize returns a copy of c prepared for comparison: ignored lines are
// removed, certificate bodies are cleared if requested, ordered sections are
// marked and top-level ordered list entries are grouped under KindGroup
// nodes placed where the first entry of each list appeared.
func (c *Config) Normalize(opts Options) *Config {
	return &Config{Children: normalizeNodes(c.Children, opts, true)}
}

func normalizeNodes(nodes []*Node, opts Options, top bool) []*Node {
	var out []*Node
	groups := map[string]*Node{}
	for _, n := range nodes {
		if n.Kind != KindGroup && matchAny(opts.Ignore, n.Text) {
			continue
		}
		c := &Node{Text: n.Text, Line: n.Line, Kind: n.Kind}
		if n.Kind != KindCertificate || !opts.IgnoreCertificates {
			c.Body = append([]string(nil), n.Body...)
		}
		c.ordered = n.Kind == KindGroup || (n.Kind == "" && matchAny(opts.OrderedSections, n.Text))
		c.Children = normalizeNodes(n.Children, opts, false)
		if top && n.Kind == "" && len(c.Children) == 0 {
			if key := groupKey(opts.OrderedGroups, n.Text); key != "" {
				g, ok := groups[key]
				if !ok {
					g = &Node{Text: key, Kind: KindGroup, ordered: true}
					groups[key] = g
					out = append(out, g)
				}
				g.Children = append(g.Children, c)
				continue
			}
		}
		out = append(out, c)
	}
	return out
}

// groupKey returns the first non-empty first capture group of the patterns
// that match text.
func groupKey(res []*regexp.Regexp, text string) string {
	for _, re := range res {
		if m := re.FindStringSubmatch(text); len(m) > 1 && m[1] != "" {
			return m[1]
		}
	}
	return ""
}
