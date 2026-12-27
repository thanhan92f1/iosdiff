package iosdiff

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"testing"
)

func TestQuery(t *testing.T) {
	cfg := mustParseFile(t, filepath.Join("testdata", "golden", "router", "running.cfg"))
	cases := []struct {
		name     string
		patterns []string
		want     string
	}{
		{
			name:     "interface addresses",
			patterns: []string{`interface .*`, `ip address`},
			want:     "interface Loopback0\n ip address 192.0.2.1 255.255.255.255\ninterface GigabitEthernet0/0/0\n ip address 198.51.100.2 255.255.255.252\ninterface GigabitEthernet0/0/1\n ip address 203.0.113.1 255.255.255.0\ninterface Loopback99\n ip address 192.0.2.99 255.255.255.255\n",
		},
		{
			name:     "whole section",
			patterns: []string{`route-map TRANSIT-OUT`},
			want:     "route-map TRANSIT-OUT permit 10\n match ip address prefix-list ANNOUNCE\n set community 64512:100\n",
		},
		{
			name:     "three levels",
			patterns: []string{`router bgp`, `address-family ipv4`, `neighbor \S+ activate`},
			want:     "router bgp 64512\n address-family ipv4\n  neighbor 198.51.100.1 activate\n",
		},
		{
			name:     "shared parent printed once",
			patterns: []string{`line vty`, `.*`},
			want:     "line vty 0 4\n exec-timeout 15 0\n transport input ssh\n",
		},
		{
			name:     "anchored at start",
			patterns: []string{`address-family`},
			want:     "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := CompileQuery(tc.patterns)
			if err != nil {
				t.Fatal(err)
			}
			var buf bytes.Buffer
			if err := WriteMatchesText(&buf, cfg.Query(res...)); err != nil {
				t.Fatal(err)
			}
			if buf.String() != tc.want {
				t.Fatalf("got:\n%s\nwant:\n%s", buf.String(), tc.want)
			}
		})
	}
}

func TestQueryJSONAndErrors(t *testing.T) {
	cfg := mustParse(t, "interface Gi1\n description a\ninterface Gi2\n description b\n")
	res, err := CompileQuery([]string{"interface Gi2", "description"})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := WriteMatchesJSON(&buf, cfg.Query(res...)); err != nil {
		t.Fatal(err)
	}
	var ms []struct {
		Path []string `json:"path"`
		Node struct {
			Text string `json:"text"`
			Line int    `json:"line"`
		} `json:"node"`
	}
	if err := json.Unmarshal(buf.Bytes(), &ms); err != nil {
		t.Fatal(err)
	}
	if len(ms) != 1 || ms[0].Path[0] != "interface Gi2" || ms[0].Node.Text != "description b" || ms[0].Node.Line != 4 {
		t.Fatalf("matches = %+v", ms)
	}
	if _, err := CompileQuery([]string{"("}); err == nil {
		t.Fatal("invalid pattern accepted")
	}
	if cfg.Query() != nil {
		t.Fatal("no patterns must return nil")
	}
	buf.Reset()
	if err := WriteMatchesJSON(&buf, nil); err != nil || buf.String() != "[]\n" {
		t.Fatalf("empty JSON = %q %v", buf.String(), err)
	}
}
