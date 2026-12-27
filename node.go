// Package iosdiff parses Cisco IOS / IOS-XE style hierarchical
// configurations into a tree, compares two trees semantically and produces
// a candidate remediation that moves a running configuration towards an
// intended one.
//
// The parser understands indentation-based sections, comments ("!"),
// banners with arbitrary delimiters, certificate chains terminated by
// "quit", the "exit-*" lines that close sub-modes and the final "end".
// The comparison ignores the order of lines where IOS does not care about
// it, keeps it where it matters (access lists, policy maps, numbered
// list entries) and can drop volatile lines through regular expressions.
//
// iosdiff is not affiliated with Cisco Systems. The output is a candidate
// for review, not a guaranteed-safe change script.
package iosdiff

import (
	"strings"
)

// Kinds of nodes. Plain configuration lines have an empty Kind.
const (
	KindBanner      = "banner"
	KindCertificate = "certificate"
	// KindGroup marks a synthetic node created by Normalize that groups
	// top-level lines whose order matters, such as "access-list 10 ...".
	KindGroup = "group"
)

// Node is one configuration line and its children.
type Node struct {
	// Text is the line without indentation and trailing whitespace. For a
	// banner it is "banner <type>" without the delimiter; for a group it
	// is the group key, for example "access-list 10".
	Text string `json:"text"`
	// Line is the 1-based line number in the parsed input (0 for
	// synthetic nodes).
	Line int `json:"line,omitempty"`
	// Kind is empty, KindBanner, KindCertificate or KindGroup.
	Kind string `json:"kind,omitempty"`
	// Body holds the verbatim lines of a banner or the hex lines of a
	// certificate.
	Body []string `json:"body,omitempty"`
	// Children are the lines indented below this one, in input order.
	Children []*Node `json:"children,omitempty"`

	ordered bool
}

// Config is a parsed configuration.
type Config struct {
	Children []*Node `json:"children"`
}

// clone returns a deep copy of n.
func (n *Node) clone() *Node {
	c := *n
	c.Body = append([]string(nil), n.Body...)
	c.Children = cloneNodes(n.Children)
	return &c
}

func cloneNodes(ns []*Node) []*Node {
	if ns == nil {
		return nil
	}
	out := make([]*Node, len(ns))
	for i, n := range ns {
		out[i] = n.clone()
	}
	return out
}

// Clone returns a deep copy of c.
func (c *Config) Clone() *Config { return &Config{Children: cloneNodes(c.Children)} }

// sameContent reports whether two nodes have the same text, kind and body
// (children are not compared).
func sameContent(a, b *Node) bool {
	if a.Text != b.Text || a.Kind != b.Kind || len(a.Body) != len(b.Body) {
		return false
	}
	for i := range a.Body {
		if a.Body[i] != b.Body[i] {
			return false
		}
	}
	return true
}

// String renders c in IOS style; see WriteTo.
func (c *Config) String() string {
	var sb strings.Builder
	_ = c.render(&sb)
	return sb.String()
}
