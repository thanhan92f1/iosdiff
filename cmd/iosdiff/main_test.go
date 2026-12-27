package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func golden(name string) string {
	return filepath.Join("..", "..", "testdata", "golden", "router", name)
}

func runCLI(t *testing.T, stdin string, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := run(args, strings.NewReader(stdin), &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestDiffText(t *testing.T) {
	code, out, errOut := runCLI(t, "", golden("running.cfg"), golden("intended.cfg"))
	if code != 1 {
		t.Fatalf("exit %d, want 1; stderr %s", code, errOut)
	}
	want, err := os.ReadFile(golden("diff.txt"))
	if err != nil {
		t.Fatal(err)
	}
	header := "--- " + golden("running.cfg") + "\n+++ " + golden("intended.cfg") + "\n"
	if out != header+string(want) {
		t.Fatalf("unexpected output:\n%s", out)
	}
}

func TestDiffEqualAndStdin(t *testing.T) {
	data, err := os.ReadFile(golden("running.cfg"))
	if err != nil {
		t.Fatal(err)
	}
	code, out, errOut := runCLI(t, string(data), "diff", "-", golden("running.cfg"))
	if code != 0 || out != "" {
		t.Fatalf("exit %d, out %q, stderr %q", code, out, errOut)
	}
}

func TestRemediateAndJSON(t *testing.T) {
	code, out, _ := runCLI(t, "", "remediate", golden("running.cfg"), golden("intended.cfg"))
	want, err := os.ReadFile(golden("remediation.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if code != 1 || out != string(want) {
		t.Fatalf("remediate: exit %d\n%s", code, out)
	}
	code, out, _ = runCLI(t, "", "diff", "-format", "json", "-ignore-certificates", golden("running.cfg"), golden("intended.cfg"))
	var parsed struct {
		Equal   bool `json:"equal"`
		Added   int  `json:"added"`
		Removed int  `json:"removed"`
	}
	if code != 1 || json.Unmarshal([]byte(out), &parsed) != nil || parsed.Equal || parsed.Added == 0 {
		t.Fatalf("json: exit %d\n%s", code, out)
	}
	if strings.Contains(out, "certificate") {
		t.Fatal("-ignore-certificates not applied")
	}
}

func TestIgnoreOptions(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.cfg")
	b := filepath.Join(dir, "b.cfg")
	ign := filepath.Join(dir, "ignore.txt")
	write := func(p, s string) {
		if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(a, "hostname r1\nsnmp-server location rack 1\nntp clock-period 1\n")
	write(b, "hostname r1\nsnmp-server location rack 2\nntp clock-period 2\n")
	write(ign, "# volatile on our boxes\n\n^snmp-server location\n")
	if code, _, _ := runCLI(t, "", a, b); code != 1 {
		t.Fatalf("expected a difference, exit %d", code)
	}
	if code, out, _ := runCLI(t, "", "-ignore", ign, a, b); code != 0 {
		t.Fatalf("-ignore file: exit %d\n%s", code, out)
	}
	if code, _, _ := runCLI(t, "", "-ignore-re", "^snmp-server", a, b); code != 0 {
		t.Fatalf("-ignore-re: exit %d", code)
	}
	if code, out, _ := runCLI(t, "", "-ignore-re", "^snmp-server", "-no-default-ignores", a, b); code != 1 || !strings.Contains(out, "ntp clock-period") {
		t.Fatalf("-no-default-ignores: exit %d\n%s", code, out)
	}
}

func TestOrderedFlag(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.cfg")
	b := filepath.Join(dir, "b.cfg")
	if err := os.WriteFile(a, []byte("key chain K\n key 1\n key 2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(b, []byte("key chain K\n key 2\n key 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := runCLI(t, "", a, b); code != 0 {
		t.Fatal("key chain children are unordered by default")
	}
	if code, _, _ := runCLI(t, "", "-ordered", "^key chain ", a, b); code != 1 {
		t.Fatal("-ordered not applied")
	}
}

func TestQueryCommand(t *testing.T) {
	data, err := os.ReadFile(golden("running.cfg"))
	if err != nil {
		t.Fatal(err)
	}
	code, out, errOut := runCLI(t, string(data), "query", "interface Loopback0", "ip address")
	if code != 0 || out != "interface Loopback0\n ip address 192.0.2.1 255.255.255.255\n" {
		t.Fatalf("query: exit %d %q %q", code, out, errOut)
	}
	code, out, _ = runCLI(t, "", "query", "-f", golden("running.cfg"), "-format", "json", "hostname")
	if code != 0 || !strings.Contains(out, `"text": "hostname edge-rtr-01"`) {
		t.Fatalf("query json: exit %d\n%s", code, out)
	}
}

func TestParseCommand(t *testing.T) {
	code, out, _ := runCLI(t, "", "parse", golden("running.cfg"))
	if code != 0 || !strings.Contains(out, `"kind": "certificate"`) {
		t.Fatalf("parse json: exit %d", code)
	}
	code, out, _ = runCLI(t, "banner motd ^Chi^C\n", "parse", "-format", "text", "-")
	if code != 0 || out != "banner motd #\nhi\n#\n" {
		t.Fatalf("parse text: exit %d %q", code, out)
	}
}

func TestErrors(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"one file", []string{golden("running.cfg")}, "exactly two files"},
		{"both stdin", []string{"-", "-"}, "only one input"},
		{"missing file", []string{golden("running.cfg"), "does-not-exist.cfg"}, "does-not-exist.cfg"},
		{"bad format", []string{"-format", "xml", golden("running.cfg"), golden("intended.cfg")}, "unknown format"},
		{"bad regex", []string{"-ignore-re", "(", golden("running.cfg"), golden("intended.cfg")}, "invalid pattern"},
		{"missing ignore file", []string{"-ignore", "nope.txt", golden("running.cfg"), golden("intended.cfg")}, "nope.txt"},
		{"query without pattern", []string{"query"}, "at least one pattern"},
		{"parse without file", []string{"parse"}, "exactly one file"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, _, errOut := runCLI(t, "", tc.args...)
			if code != 2 || !strings.Contains(errOut, tc.want) {
				t.Fatalf("exit %d, stderr %q (want %q)", code, errOut, tc.want)
			}
		})
	}
	code, _, errOut := runCLI(t, "banner motd ^C\nno end\n", "parse", "-")
	if code != 2 || !strings.Contains(errOut, "unterminated banner") {
		t.Fatalf("parse error: %d %q", code, errOut)
	}
}

func TestVersionAndHelp(t *testing.T) {
	if code, out, _ := runCLI(t, "", "version"); code != 0 || !strings.HasPrefix(out, "iosdiff ") {
		t.Fatalf("version: %d %q", code, out)
	}
	if code, out, _ := runCLI(t, "", "help"); code != 0 || !strings.Contains(out, "Exit status") {
		t.Fatalf("help: %d", code)
	}
	if code, _, _ := runCLI(t, "", "-h"); code != 0 {
		t.Fatalf("-h: exit %d", code)
	}
}
