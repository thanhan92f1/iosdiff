package iosdiff

import (
	"fmt"
	"io"
	"regexp"
	"strings"
	"unicode/utf8"
)

var (
	bannerRe    = regexp.MustCompile(`^banner\s+(\S+)\s+(.+)$`)
	certChainRe = regexp.MustCompile(`^crypto (?:pki|ca) certificate chain\s`)
	certRe      = regexp.MustCompile(`^certificate\s+\S`)
	exitRe      = regexp.MustCompile(`^exit(?:-[a-z-]+)?$`)
)

// ParseError describes malformed input.
type ParseError struct {
	Line int
	Msg  string
}

func (e *ParseError) Error() string { return fmt.Sprintf("line %d: %s", e.Line, e.Msg) }

// Parse reads a configuration. See ParseString for the rules.
func Parse(r io.Reader) (*Config, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	return ParseString(string(data))
}

// ParseString parses a configuration:
//
//   - indentation (spaces or tabs, one column each) defines parent/child
//     relationships; a line belongs to the closest preceding line with less
//     indentation;
//   - empty lines and comments (lines starting with "!") are skipped;
//   - "exit", "exit-address-family" and similar mode terminators are
//     dropped, as the tree already encodes the structure;
//   - an "end" line that has no parent stops parsing;
//   - "banner <type> <d>...<d>" is read verbatim up to the closing
//     delimiter, which is the first character after the type ("^C" counts as
//     one delimiter);
//   - "certificate ..." lines inside "crypto pki certificate chain" are
//     followed by hex lines up to "quit", which become the node's Body.
func ParseString(s string) (*Config, error) {
	lines := strings.Split(s, "\n")
	cfg := &Config{}
	type frame struct {
		indent int
		node   *Node
	}
	var stack []frame
	for i := 0; i < len(lines); i++ {
		raw := strings.TrimRight(lines[i], " \t\r")
		text := strings.TrimSpace(raw)
		if text == "" || strings.HasPrefix(text, "!") {
			continue
		}
		indent := leadingIndent(raw)
		for len(stack) > 0 && stack[len(stack)-1].indent >= indent {
			stack = stack[:len(stack)-1]
		}
		if text == "end" && len(stack) == 0 {
			break
		}
		if exitRe.MatchString(text) {
			continue
		}
		var parent *Node
		if len(stack) > 0 {
			parent = stack[len(stack)-1].node
		}
		node := &Node{Text: text, Line: i + 1}
		leaf := false
		switch {
		case bannerRe.MatchString(text):
			end, err := parseBanner(node, lines, i)
			if err != nil {
				return nil, err
			}
			i, leaf = end, true
		case parent != nil && certRe.MatchString(text) && certChainRe.MatchString(parent.Text):
			end, err := parseCertificate(node, lines, i)
			if err != nil {
				return nil, err
			}
			i, leaf = end, true
		}
		if parent == nil {
			cfg.Children = append(cfg.Children, node)
		} else {
			parent.Children = append(parent.Children, node)
		}
		if !leaf {
			stack = append(stack, frame{indent: indent, node: node})
		}
	}
	return cfg, nil
}

func leadingIndent(s string) int {
	n := 0
	for n < len(s) && (s[n] == ' ' || s[n] == '\t') {
		n++
	}
	return n
}

// parseBanner fills node from the banner starting at lines[start] and
// returns the index of the line holding the closing delimiter.
func parseBanner(node *Node, lines []string, start int) (int, error) {
	m := bannerRe.FindStringSubmatch(node.Text)
	node.Text = "banner " + m[1]
	node.Kind = KindBanner
	rest := m[2]
	delim := "^C"
	if !strings.HasPrefix(rest, delim) {
		_, size := utf8.DecodeRuneInString(rest)
		delim = rest[:size]
	}
	after := rest[len(delim):]
	if idx := strings.Index(after, delim); idx >= 0 {
		addFragment(node, after[:idx])
		return start, nil
	}
	addFragment(node, after)
	for j := start + 1; j < len(lines); j++ {
		line := strings.TrimRight(lines[j], " \t\r")
		if idx := strings.Index(line, delim); idx >= 0 {
			addFragment(node, line[:idx])
			return j, nil
		}
		node.Body = append(node.Body, line)
	}
	return 0, &ParseError{Line: start + 1, Msg: fmt.Sprintf("unterminated banner (no closing %q)", delim)}
}

// addFragment keeps text found on the same line as a banner delimiter
// unless it is blank.
func addFragment(node *Node, s string) {
	s = strings.TrimRight(s, " \t")
	if strings.TrimSpace(s) != "" {
		node.Body = append(node.Body, s)
	}
}

// parseCertificate collects the hex lines of a certificate up to "quit".
func parseCertificate(node *Node, lines []string, start int) (int, error) {
	node.Kind = KindCertificate
	for j := start + 1; j < len(lines); j++ {
		t := strings.TrimSpace(lines[j])
		if t == "quit" {
			return j, nil
		}
		if t != "" {
			node.Body = append(node.Body, t)
		}
	}
	return 0, &ParseError{Line: start + 1, Msg: "unterminated certificate (no closing quit)"}
}
