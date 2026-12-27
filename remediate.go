package iosdiff

import (
	"io"
	"regexp"
	"strings"
)

// logicalIfRe matches interface names that can be deleted with
// "no interface"; physical interfaces are reset with "default interface".
var (
	interfaceRe = regexp.MustCompile(`^interface\s+(\S+)$`)
	logicalIfRe = regexp.MustCompile(`(?i)^(loopback|tunnel|vlan|port-channel|bdi|bvi|dialer|virtual-template|nve|multilink|vasileft|vasiright|lisp)`)
)

// Remediation returns candidate configuration lines that move the running
// configuration towards the intended one. Within every section, negations
// come first, followed by additions and subsection changes in the intended
// order (so that, for example, a BGP neighbor is defined before it is
// activated in an address family). Ordered sections
// are edited in place when possible (sequence numbers, appended or removed
// entries) and otherwise removed and re-created.
//
// The output is a starting point for review: iosdiff does not know
// platform-specific defaults, dependencies between sections, or commands
// that disconnect the session.
func (r *Result) Remediation() ([]string, error) {
	return remediate(r.Changes, 0, r.opts, false)
}

// WriteRemediation writes Remediation to w, one line per command.
func (r *Result) WriteRemediation(w io.Writer) error {
	lines, err := r.Remediation()
	if err != nil {
		return err
	}
	var sb strings.Builder
	for _, l := range lines {
		sb.WriteString(l)
		sb.WriteByte('\n')
	}
	_, err = io.WriteString(w, sb.String())
	return err
}

func remediate(changes []*Change, depth int, opts Options, seqKeyed bool) ([]string, error) {
	ind := strings.Repeat(" ", depth)
	added := map[string]bool{}
	for _, c := range changes {
		if c.Op == Add {
			if k := replaceKey(c, opts); k != "" {
				added[k] = true
			}
		}
	}
	var out []string
	for _, c := range changes {
		if c.Op != Remove {
			continue
		}
		if k := replaceKey(c, opts); k != "" && added[k] {
			continue
		}
		out = append(out, ind+negate(c, seqKeyed))
	}
	for _, c := range changes {
		var err error
		switch c.Op {
		case Context:
			var lines []string
			if lines, err = remediateContext(c, depth, opts); err == nil {
				out = append(out, lines...)
			}
		case Add:
			out, err = appendLines(out, c.node, depth)
		}
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func remediateContext(c *Change, depth int, opts Options) ([]string, error) {
	n := c.intended
	ind := strings.Repeat(" ", depth)
	switch {
	case n.Kind == KindGroup && c.appendOnly:
		// Numbered lists can only be extended in place.
		return remediate(c.Children, depth, opts, false)
	case n.Kind == KindGroup, n.ordered && !c.seqKeyed && !c.appendOnly && !c.removeOnly:
		// Re-create the whole list in the intended order.
		out := []string{ind + negate(c, false)}
		return appendLines(out, n, depth)
	}
	sub, err := remediate(c.Children, depth+1, opts, c.seqKeyed)
	if err != nil || len(sub) == 0 {
		return nil, err
	}
	return append([]string{ind + n.Text}, sub...), nil
}

// replaceKey returns the key under which an added line replaces a removed
// one without a negation, or "".
func replaceKey(c *Change, opts Options) string {
	switch c.Kind {
	case KindBanner:
		return "banner\x00" + c.Text
	case "":
	default:
		return ""
	}
	for _, re := range opts.Replaceable {
		if m := re.FindStringSubmatch(c.Text); m != nil {
			return "line\x00" + strings.Join(m[1:], "\x00")
		}
	}
	return ""
}

// negate returns the command that removes c.
func negate(c *Change, seqKeyed bool) string {
	switch c.Kind {
	case KindBanner, KindCertificate, KindGroup:
		return "no " + c.Text
	}
	if seqKeyed {
		if m := seqRe.FindStringSubmatch(c.Text); m != nil {
			return "no " + m[1]
		}
	}
	if m := interfaceRe.FindStringSubmatch(c.Text); m != nil && !strings.Contains(m[1], ".") && !logicalIfRe.MatchString(m[1]) {
		return "default interface " + m[1]
	}
	if strings.HasPrefix(c.Text, "no ") {
		return strings.TrimPrefix(c.Text, "no ")
	}
	return "no " + c.Text
}
