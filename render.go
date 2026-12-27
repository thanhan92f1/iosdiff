package iosdiff

import (
	"errors"
	"io"
	"strings"
)

// bannerDelimiters are tried in order; the first one that does not occur
// in the banner text is used when a banner is written out.
const bannerDelimiters = "#%@~|^&*$+=:;"

// ErrNoBannerDelimiter is returned when every candidate delimiter occurs in
// a banner's text, so it cannot be written back unambiguously.
var ErrNoBannerDelimiter = errors.New("iosdiff: banner text contains every candidate delimiter")

func bannerDelimiter(body []string) (string, error) {
	for _, d := range bannerDelimiters {
		ds := string(d)
		clash := false
		for _, line := range body {
			if strings.Contains(line, ds) {
				clash = true
				break
			}
		}
		if !clash {
			return ds, nil
		}
	}
	return "", ErrNoBannerDelimiter
}

// appendLines renders n at the given depth (one space per level).
func appendLines(out []string, n *Node, depth int) ([]string, error) {
	ind := strings.Repeat(" ", depth)
	switch n.Kind {
	case KindGroup:
		for _, c := range n.Children {
			var err error
			if out, err = appendLines(out, c, depth); err != nil {
				return nil, err
			}
		}
		return out, nil
	case KindBanner:
		d, err := bannerDelimiter(n.Body)
		if err != nil {
			return nil, err
		}
		out = append(out, ind+n.Text+" "+d)
		out = append(out, n.Body...)
		return append(out, d), nil
	case KindCertificate:
		out = append(out, ind+n.Text)
		for _, b := range n.Body {
			out = append(out, ind+"  "+b)
		}
		return append(out, ind+" quit"), nil
	}
	out = append(out, ind+n.Text)
	for _, c := range n.Children {
		var err error
		if out, err = appendLines(out, c, depth+1); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Lines renders the configuration in IOS style, one space of indentation
// per level. Banners get a delimiter that does not occur in their text.
func (c *Config) Lines() ([]string, error) {
	var out []string
	for _, n := range c.Children {
		var err error
		if out, err = appendLines(out, n, 0); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// WriteTo writes the configuration in IOS style. It implements io.WriterTo.
func (c *Config) WriteTo(w io.Writer) (int64, error) {
	var sb strings.Builder
	if err := c.render(&sb); err != nil {
		return 0, err
	}
	n, err := io.WriteString(w, sb.String())
	return int64(n), err
}

func (c *Config) render(sb *strings.Builder) error {
	lines, err := c.Lines()
	if err != nil {
		return err
	}
	for _, l := range lines {
		sb.WriteString(l)
		sb.WriteByte('\n')
	}
	return nil
}
