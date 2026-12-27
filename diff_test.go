package iosdiff

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite golden files")

func mustParseFile(t *testing.T, path string) *Config {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	cfg, err := Parse(f)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return cfg
}

func mustParse(t *testing.T, s string) *Config {
	t.Helper()
	cfg, err := ParseString(s)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func checkGolden(t *testing.T, path, got string) {
	t.Helper()
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("%s mismatch\n--- got ---\n%s--- want ---\n%s", path, got, want)
	}
}

func TestGolden(t *testing.T) {
	dirs, err := filepath.Glob(filepath.Join("testdata", "golden", "*"))
	if err != nil || len(dirs) == 0 {
		t.Fatalf("no golden cases: %v", err)
	}
	for _, dir := range dirs {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			running := mustParseFile(t, filepath.Join(dir, "running.cfg"))
			intended := mustParseFile(t, filepath.Join(dir, "intended.cfg"))
			res := Diff(running, intended, DefaultOptions())

			var text bytes.Buffer
			if err := res.WriteText(&text); err != nil {
				t.Fatal(err)
			}
			checkGolden(t, filepath.Join(dir, "diff.txt"), text.String())

			var rem bytes.Buffer
			if err := res.WriteRemediation(&rem); err != nil {
				t.Fatal(err)
			}
			checkGolden(t, filepath.Join(dir, "remediation.txt"), rem.String())

			if !Diff(running, running, DefaultOptions()).Equal() {
				t.Error("a configuration must equal itself")
			}
			if !Diff(intended, intended, DefaultOptions()).Equal() {
				t.Error("a configuration must equal itself")
			}
		})
	}
}

func TestIgnoreCertificates(t *testing.T) {
	dir := filepath.Join("testdata", "golden", "router")
	running := mustParseFile(t, filepath.Join(dir, "running.cfg"))
	intended := mustParseFile(t, filepath.Join(dir, "intended.cfg"))
	opts := DefaultOptions()
	opts.IgnoreCertificates = true
	var buf bytes.Buffer
	if err := Diff(running, intended, opts).WriteText(&buf); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), "certificate") {
		t.Fatalf("certificate bodies should be ignored:\n%s", buf.String())
	}
	if !strings.Contains(buf.String(), "banner motd") {
		t.Fatal("other differences must remain")
	}
}

func TestVolatileLinesIgnored(t *testing.T) {
	a := mustParse(t, "Building configuration...\nCurrent configuration : 100 bytes\nntp clock-period 17179869\nhostname r1\n")
	b := mustParse(t, "Current configuration : 2000 bytes\nntp clock-period 17179000\nhostname r1\n")
	if !Diff(a, b, DefaultOptions()).Equal() {
		t.Fatal("volatile lines must be ignored by default")
	}
	if Diff(a, b, Options{}).Equal() {
		t.Fatal("zero Options must compare literally")
	}
}

func TestCustomIgnore(t *testing.T) {
	a := mustParse(t, "interface Gi1\n description old\n mtu 9000\n")
	b := mustParse(t, "interface Gi1\n description new\n mtu 9000\n")
	opts := DefaultOptions()
	opts.Ignore = append(opts.Ignore, regexp.MustCompile(`^description `))
	if !Diff(a, b, opts).Equal() {
		t.Fatal("custom ignore rule not applied")
	}
}

func TestUnorderedSiblings(t *testing.T) {
	a := mustParse(t, "interface Gi1\n mtu 9000\n description x\nhostname r1\n")
	b := mustParse(t, "hostname r1\ninterface Gi1\n description x\n mtu 9000\n")
	if !Diff(a, b, DefaultOptions()).Equal() {
		t.Fatal("order of unordered lines must not matter")
	}
}

func TestDuplicateSiblings(t *testing.T) {
	a := mustParse(t, "x\n y\n y\n")
	b := mustParse(t, "x\n y\n")
	res := Diff(a, b, Options{})
	if added, removed := res.Stats(); added != 0 || removed != 1 {
		t.Fatalf("stats = %d/%d", added, removed)
	}
}

func remediation(t *testing.T, running, intended string) string {
	t.Helper()
	lines, err := Diff(mustParse(t, running), mustParse(t, intended), DefaultOptions()).Remediation()
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(lines, "\n")
}

func TestRemediation(t *testing.T) {
	cases := []struct {
		name, running, intended, want string
	}{
		{
			name:     "unnumbered ACL append",
			running:  "ip access-list extended A\n permit tcp any any eq 22\n",
			intended: "ip access-list extended A\n permit tcp any any eq 22\n deny ip any any log\n",
			want:     "ip access-list extended A\n deny ip any any log",
		},
		{
			name:     "unnumbered ACL removal",
			running:  "ip access-list extended A\n permit tcp any any eq 22\n permit icmp any any\n deny ip any any\n",
			intended: "ip access-list extended A\n permit tcp any any eq 22\n deny ip any any\n",
			want:     "ip access-list extended A\n no permit icmp any any",
		},
		{
			name:     "unnumbered ACL insert in the middle",
			running:  "ip access-list extended A\n permit tcp any any eq 22\n deny ip any any\n",
			intended: "ip access-list extended A\n permit tcp any any eq 22\n permit icmp any any\n deny ip any any\n",
			want:     "no ip access-list extended A\nip access-list extended A\n permit tcp any any eq 22\n permit icmp any any\n deny ip any any",
		},
		{
			name:     "numbered ACL append",
			running:  "access-list 20 permit 192.0.2.0 0.0.0.255\n",
			intended: "access-list 20 permit 192.0.2.0 0.0.0.255\naccess-list 20 permit 203.0.113.0 0.0.0.255\n",
			want:     "access-list 20 permit 203.0.113.0 0.0.0.255",
		},
		{
			name:     "numbered ACL removal recreates the list",
			running:  "access-list 20 permit 192.0.2.0 0.0.0.255\naccess-list 20 permit 203.0.113.0 0.0.0.255\n",
			intended: "access-list 20 permit 192.0.2.0 0.0.0.255\n",
			want:     "no access-list 20\naccess-list 20 permit 192.0.2.0 0.0.0.255",
		},
		{
			name:     "removed numbered ACL",
			running:  "hostname r1\naccess-list 20 permit 192.0.2.0 0.0.0.255\n",
			intended: "hostname r1\n",
			want:     "no access-list 20",
		},
		{
			name:     "negating a no command",
			running:  "no ip domain lookup\nno ip http server\n",
			intended: "no ip http server\n",
			want:     "ip domain lookup",
		},
		{
			name:     "replaceable value",
			running:  "hostname old\ninterface Gi1\n ip address 192.0.2.1 255.255.255.0\n",
			intended: "hostname new\ninterface Gi1\n ip address 192.0.2.2 255.255.255.0\n",
			want:     "hostname new\ninterface Gi1\n ip address 192.0.2.2 255.255.255.0",
		},
		{
			name:     "secondary address is not replaceable",
			running:  "interface Gi1\n ip address 192.0.2.1 255.255.255.0\n ip address 198.51.100.1 255.255.255.0 secondary\n",
			intended: "interface Gi1\n ip address 192.0.2.1 255.255.255.0\n ip address 203.0.113.1 255.255.255.0 secondary\n",
			want:     "interface Gi1\n no ip address 198.51.100.1 255.255.255.0 secondary\n ip address 203.0.113.1 255.255.255.0 secondary",
		},
		{
			name:     "subinterface and physical interface removal",
			running:  "interface Gi1\n description a\ninterface Gi1.100\n encapsulation dot1Q 100\ninterface Tunnel5\n description t\n",
			intended: "",
			want:     "default interface Gi1\nno interface Gi1.100\nno interface Tunnel5",
		},
		{
			name:     "policy-map class before class-default",
			running:  "policy-map P\n class A\n  police 1000000\n class class-default\n  fair-queue\n",
			intended: "policy-map P\n class A\n  police 1000000\n class B\n  priority percent 10\n class class-default\n  fair-queue\n",
			want:     "policy-map P\n class B\n  priority percent 10",
		},
		{
			name:     "policy-map class reorder recreates it",
			running:  "policy-map P\n class A\n  police 1000000\n class B\n  priority percent 10\n",
			intended: "policy-map P\n class B\n  priority percent 10\n class A\n  police 1000000\n",
			want:     "no policy-map P\npolicy-map P\n class B\n  priority percent 10\n class A\n  police 1000000",
		},
		{
			name:     "change inside an ordered entry stays in place",
			running:  "policy-map P\n class A\n  police 1000000\n class class-default\n",
			intended: "policy-map P\n class A\n  police 2000000\n class class-default\n",
			want:     "policy-map P\n class A\n  no police 1000000\n  police 2000000",
		},
		{
			name:     "BGP neighbor defined before activation",
			running:  "router bgp 64512\n address-family ipv4\n  network 192.0.2.0\n",
			intended: "router bgp 64512\n neighbor 198.51.100.9 remote-as 64600\n address-family ipv4\n  network 192.0.2.0\n  neighbor 198.51.100.9 activate\n",
			want:     "router bgp 64512\n neighbor 198.51.100.9 remote-as 64600\n address-family ipv4\n  neighbor 198.51.100.9 activate",
		},
		{
			name:     "new banner",
			running:  "hostname r1\n",
			intended: "hostname r1\nbanner login ^C\nHi #1\n^C\n",
			want:     "banner login %\nHi #1\n%",
		},
		{
			name:     "removed banner",
			running:  "banner exec ^Cbye^C\n",
			intended: "",
			want:     "no banner exec",
		},
		{
			name:     "identical",
			running:  "hostname r1\n",
			intended: "hostname r1\n",
			want:     "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := remediation(t, tc.running, tc.intended); got != tc.want {
				t.Fatalf("remediation mismatch\n got:\n%s\nwant:\n%s", got, tc.want)
			}
		})
	}
}

func TestRemediationAppliedYieldsIntended(t *testing.T) {
	// For purely additive changes the remediation, merged into the running
	// configuration, must produce the intended configuration.
	running := mustParse(t, "hostname r1\ninterface Loopback0\n ip address 192.0.2.1 255.255.255.255\n")
	intended := mustParse(t, "hostname r1\ninterface Loopback0\n ip address 192.0.2.1 255.255.255.255\n description rid\nlogging host 192.0.2.50\n")
	lines, err := Diff(running, intended, DefaultOptions()).Remediation()
	if err != nil {
		t.Fatal(err)
	}
	merged := mustParse(t, running.String()+strings.Join(lines, "\n")+"\n")
	// Merging by text: the remediation repeats "interface Loopback0" as
	// context, so collapse duplicate sections before comparing.
	if !Diff(collapse(merged), intended, DefaultOptions()).Equal() {
		t.Fatalf("merged config differs from intended:\n%s", merged.String())
	}
}

// collapse merges top-level sections with identical text, as a device
// does when a section is entered twice.
func collapse(c *Config) *Config {
	out := &Config{}
	seen := map[string]*Node{}
	for _, n := range c.Children {
		if prev, ok := seen[n.Text]; ok {
			prev.Children = append(prev.Children, n.Children...)
			continue
		}
		cp := n.clone()
		seen[n.Text] = cp
		out.Children = append(out.Children, cp)
	}
	return out
}

func TestJSONOutput(t *testing.T) {
	a := mustParse(t, "hostname r1\ninterface Gi1\n shutdown\n")
	b := mustParse(t, "hostname r2\ninterface Gi1\n")
	var buf bytes.Buffer
	if err := Diff(a, b, DefaultOptions()).WriteJSON(&buf); err != nil {
		t.Fatal(err)
	}
	var out struct {
		Equal   bool `json:"equal"`
		Added   int  `json:"added"`
		Removed int  `json:"removed"`
		Changes []struct {
			Op       string `json:"op"`
			Text     string `json:"text"`
			Children []struct {
				Op   string `json:"op"`
				Text string `json:"text"`
			} `json:"children"`
		} `json:"changes"`
	}
	if err := json.Unmarshal(buf.Bytes(), &out); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, buf.String())
	}
	if out.Equal || out.Added != 1 || out.Removed != 2 || len(out.Changes) != 3 {
		t.Fatalf("unexpected JSON: %s", buf.String())
	}
	if out.Changes[0].Op != "remove" || out.Changes[1].Op != "add" || out.Changes[2].Op != "context" || out.Changes[2].Children[0].Text != "shutdown" {
		t.Fatalf("unexpected changes: %s", buf.String())
	}
	buf.Reset()
	if err := Diff(a, a, DefaultOptions()).WriteJSON(&buf); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), `"changes": []`) || !strings.Contains(buf.String(), `"equal": true`) {
		t.Fatalf("equal JSON: %s", buf.String())
	}
}

func TestLargeOrderedSectionFallsBack(t *testing.T) {
	var a, b strings.Builder
	a.WriteString("ip access-list extended BIG\n")
	b.WriteString("ip access-list extended BIG\n")
	for i := 0; i < 5000; i++ {
		a.WriteString(" permit tcp any any eq " + itoa(i) + "\n")
		b.WriteString(" permit udp any any eq " + itoa(i) + "\n")
	}
	res := Diff(mustParse(t, a.String()), mustParse(t, b.String()), DefaultOptions())
	if added, removed := res.Stats(); added != 5000 || removed != 5000 {
		t.Fatalf("stats = %d/%d", added, removed)
	}
}

func itoa(i int) string {
	const digits = "0123456789"
	if i == 0 {
		return "0"
	}
	var b []byte
	for ; i > 0; i /= 10 {
		b = append([]byte{digits[i%10]}, b...)
	}
	return string(b)
}

func TestNormalizeGroupsAndIsIdempotent(t *testing.T) {
	cfg := mustParse(t, "access-list 10 permit any\nhostname r1\naccess-list 10 deny any\nip as-path access-list 5 permit ^64512_\n")
	n := cfg.Normalize(DefaultOptions())
	if got := shape(n.Children); got != "access-list 10 [group]\n.access-list 10 permit any\n.access-list 10 deny any\nhostname r1\nip as-path access-list 5 [group]\n.ip as-path access-list 5 permit ^64512_\n" {
		t.Fatalf("groups:\n%s", got)
	}
	if shape(n.Normalize(DefaultOptions()).Children) != shape(n.Children) {
		t.Fatal("Normalize must be idempotent")
	}
	if cfg.Children[0].Kind != "" {
		t.Fatal("Normalize must not modify its input")
	}
}
