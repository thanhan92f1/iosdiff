package iosdiff

import (
	"os"
	"path/filepath"
	"testing"
)

// equalTrees compares trees ignoring line numbers.
func equalTrees(a, b []*Node) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !sameContent(a[i], b[i]) || !equalTrees(a[i].Children, b[i].Children) {
			return false
		}
	}
	return true
}

func FuzzParse(f *testing.F) {
	seeds, _ := filepath.Glob(filepath.Join("testdata", "golden", "*", "*.cfg"))
	for _, s := range seeds {
		if data, err := os.ReadFile(s); err == nil {
			f.Add(string(data))
		}
	}
	f.Add("banner motd #\nx\n#\n")
	f.Add("crypto pki certificate chain A\n certificate 01\n  AB\n quit\n")
	f.Add("a\n   b\n c\n\t d\nend\n")
	f.Fuzz(func(t *testing.T, input string) {
		cfg, err := ParseString(input)
		if err != nil {
			return
		}
		// Rendering and parsing again must give the same tree.
		lines, err := cfg.Lines()
		if err == nil {
			again, err := ParseString(cfg.String())
			if err != nil {
				t.Fatalf("re-parse failed: %v\nrendered %d lines:\n%s", err, len(lines), cfg.String())
			}
			if !equalTrees(cfg.Children, again.Children) {
				t.Fatalf("round trip changed the tree:\n%s\nvs\n%s", shape(cfg.Children), shape(again.Children))
			}
		}
		// A configuration always equals itself, and diffing and
		// remediating against an empty one must not panic.
		opts := DefaultOptions()
		if !Diff(cfg, cfg, opts).Equal() {
			t.Fatalf("self-diff is not empty for:\n%s", shape(cfg.Children))
		}
		empty := &Config{}
		_, _ = Diff(cfg, empty, opts).Remediation()
		_, _ = Diff(empty, cfg, opts).Remediation()
	})
}
