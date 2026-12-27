package iosdiff

import (
	"errors"
	"strings"
	"testing"
)

// shape renders a tree compactly for comparisons: one node per line,
// indented by depth, with kind and body in brackets.
func shape(nodes []*Node) string {
	var sb strings.Builder
	var walk func([]*Node, int)
	walk = func(ns []*Node, depth int) {
		for _, n := range ns {
			sb.WriteString(strings.Repeat(".", depth) + n.Text)
			if n.Kind != "" {
				sb.WriteString(" [" + n.Kind + "]")
			}
			if len(n.Body) > 0 {
				sb.WriteString(" {" + strings.Join(n.Body, "|") + "}")
			}
			sb.WriteString("\n")
			walk(n.Children, depth+1)
		}
	}
	walk(nodes, 0)
	return sb.String()
}

func TestParse(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "nesting and comments",
			input: "!\nhostname r1\n!\ninterface Loopback0\n description lo\n ip address 192.0.2.1 255.255.255.255\n!\n",
			want:  "hostname r1\ninterface Loopback0\n.description lo\n.ip address 192.0.2.1 255.255.255.255\n",
		},
		{
			name:  "address family with exit",
			input: "router bgp 64512\n neighbor 198.51.100.1 remote-as 64513\n !\n address-family ipv4\n  neighbor 198.51.100.1 activate\n exit-address-family\n !\n address-family ipv6\n  neighbor 2001:db8::1 activate\n exit-address-family\n",
			want:  "router bgp 64512\n.neighbor 198.51.100.1 remote-as 64513\n.address-family ipv4\n..neighbor 198.51.100.1 activate\n.address-family ipv6\n..neighbor 2001:db8::1 activate\n",
		},
		{
			name:  "end stops parsing",
			input: "hostname r1\nend\nr1#show clock\n",
			want:  "hostname r1\n",
		},
		{
			name:  "indented end is a normal line",
			input: "event manager applet X\n action 1.0 cli command \"enable\"\n end\nhostname r1\n",
			want:  "event manager applet X\n.action 1.0 cli command \"enable\"\n.end\nhostname r1\n",
		},
		{
			name:  "crlf and trailing spaces",
			input: "interface Vlan10   \r\n ip address 192.0.2.1 255.255.255.0 \r\n",
			want:  "interface Vlan10\n.ip address 192.0.2.1 255.255.255.0\n",
		},
		{
			name:  "irregular indentation",
			input: "a\n   b\n c\n  d\ne\n",
			want:  "a\n.b\n.c\n..d\ne\n",
		},
		{
			name:  "tabs count as indentation",
			input: "a\n\tb\n\t\tc\n",
			want:  "a\n.b\n..c\n",
		},
		{
			name:  "multi-line banner with ^C",
			input: "banner motd ^C\nAuthorized access only.\n\n! not a comment\n^C\nhostname r1\n",
			want:  "banner motd [banner] {Authorized access only.||! not a comment}\nhostname r1\n",
		},
		{
			name:  "single-line banner",
			input: "banner login ^CNo entry^C\nhostname r1\n",
			want:  "banner login [banner] {No entry}\nhostname r1\n",
		},
		{
			name:  "custom delimiter and text on delimiter lines",
			input: "banner exec # Welcome\n to the lab #\n",
			want:  "banner exec [banner] { Welcome| to the lab}\n",
		},
		{
			name:  "certificate chain",
			input: "crypto pki certificate chain TP-1\n certificate self-signed 01\n  3082 0101\n  \n  0203 FFFF\n  \tquit\n certificate ca 02\n  AB\n  quit\nhostname r1\n",
			want:  "crypto pki certificate chain TP-1\n.certificate self-signed 01 [certificate] {3082 0101|0203 FFFF}\n.certificate ca 02 [certificate] {AB}\nhostname r1\n",
		},
		{
			name:  "certificate outside a chain is a plain line",
			input: "license udi\n certificate foo\n",
			want:  "license udi\n.certificate foo\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := ParseString(tc.input)
			if err != nil {
				t.Fatalf("ParseString: %v", err)
			}
			if got := shape(cfg.Children); got != tc.want {
				t.Fatalf("tree mismatch\n got:\n%s\nwant:\n%s", got, tc.want)
			}
		})
	}
}

func TestParseLineNumbers(t *testing.T) {
	cfg, err := ParseString("!\nhostname r1\n\ninterface Loopback0\n ip address 192.0.2.1 255.255.255.255\n")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Children[0].Line != 2 || cfg.Children[1].Line != 4 || cfg.Children[1].Children[0].Line != 5 {
		t.Fatalf("line numbers: %+v", cfg.Children)
	}
}

func TestParseErrors(t *testing.T) {
	cases := map[string]string{
		"unterminated banner":      "banner motd ^C\nhello\n",
		"unterminated certificate": "crypto pki certificate chain X\n certificate 01\n  AB\n",
	}
	for name, input := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := ParseString(input)
			var pe *ParseError
			if !errors.As(err, &pe) {
				t.Fatalf("want ParseError, got %v", err)
			}
			if pe.Line == 0 || !strings.Contains(err.Error(), "line ") {
				t.Fatalf("error lacks a line number: %v", err)
			}
		})
	}
}

func TestParseReader(t *testing.T) {
	cfg, err := Parse(strings.NewReader("hostname r1\n"))
	if err != nil || len(cfg.Children) != 1 {
		t.Fatalf("Parse: %v %+v", err, cfg)
	}
}

func TestRenderRoundTrip(t *testing.T) {
	input := "hostname r1\nbanner motd ^C\nline with # and %\n^C\ncrypto pki certificate chain X\n certificate 01\n  AB CD\n  quit\ninterface Loopback0\n description x\n"
	cfg, err := ParseString(input)
	if err != nil {
		t.Fatal(err)
	}
	out := cfg.String()
	if !strings.Contains(out, "banner motd @\nline with # and %\n@\n") {
		t.Fatalf("banner delimiter not chosen safely:\n%s", out)
	}
	again, err := ParseString(out)
	if err != nil {
		t.Fatalf("re-parse: %v\n%s", err, out)
	}
	if shape(again.Children) != shape(cfg.Children) {
		t.Fatalf("round trip changed the tree:\n%s\nvs\n%s", shape(again.Children), shape(cfg.Children))
	}
}

func TestBannerWithoutDelimiter(t *testing.T) {
	cfg := &Config{Children: []*Node{{Text: "banner motd", Kind: KindBanner, Body: []string{bannerDelimiters}}}}
	if _, err := cfg.Lines(); !errors.Is(err, ErrNoBannerDelimiter) {
		t.Fatalf("want ErrNoBannerDelimiter, got %v", err)
	}
}
