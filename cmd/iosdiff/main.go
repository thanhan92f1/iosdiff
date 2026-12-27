// Command iosdiff compares, remediates and queries Cisco IOS style
// configurations.
package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"strings"

	"github.com/thanhan92f1/iosdiff"
)

// version is set with -ldflags "-X main.version=...".
var version = "dev"

const usage = `iosdiff - semantic diff for Cisco IOS style configurations

Usage:
  iosdiff [diff] [flags] RUNNING INTENDED   show what differs
  iosdiff remediate [flags] RUNNING INTENDED
                                            print commands that move RUNNING towards INTENDED
  iosdiff query [-format text|json] [-f FILE] PATTERN...
                                            print sections matching PATTERN at each level
  iosdiff parse [-format text|json] FILE    print the parsed tree
  iosdiff version

Use "-" as a file name to read standard input.

Diff and remediate flags:
  -format text|json|remediation   output format (diff only, default text)
  -ignore FILE                    file with one regular expression per line to ignore (repeatable)
  -ignore-re REGEX                ignore lines matching REGEX (repeatable)
  -ordered REGEX                  treat sections matching REGEX as order-sensitive (repeatable)
  -no-default-ignores             do not drop the built-in volatile lines
  -ignore-certificates            compare certificate headers but not their hex bodies

Exit status: 0 no differences, 1 differences found, 2 error.
`

type multiFlag []string

func (m *multiFlag) String() string     { return strings.Join(*m, ",") }
func (m *multiFlag) Set(v string) error { *m = append(*m, v); return nil }

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	cmd := "diff"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		switch args[0] {
		case "diff", "remediate", "query", "parse", "version", "help":
			cmd, args = args[0], args[1:]
		}
	}
	var err error
	code := 0
	switch cmd {
	case "diff", "remediate":
		code, err = diffCmd(cmd, args, stdin, stdout, stderr)
	case "query":
		err = queryCmd(args, stdin, stdout, stderr)
	case "parse":
		err = parseCmd(args, stdin, stdout, stderr)
	case "version":
		fmt.Fprintf(stdout, "iosdiff %s\n", versionString())
	case "help":
		fmt.Fprint(stdout, usage)
	}
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		fmt.Fprintf(stderr, "iosdiff: %v\n", err)
		return 2
	}
	return code
}

func versionString() string {
	if version != "dev" {
		return version
	}
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return bi.Main.Version
	}
	return version
}

func newFlagSet(name string, stderr io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { fmt.Fprint(stderr, usage) }
	return fs
}

func diffCmd(cmd string, args []string, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
	fs := newFlagSet(cmd, stderr)
	format := fs.String("format", "text", "output format")
	var ignoreFiles, ignoreRes, ordered multiFlag
	fs.Var(&ignoreFiles, "ignore", "ignore file")
	fs.Var(&ignoreRes, "ignore-re", "ignore regex")
	fs.Var(&ordered, "ordered", "ordered section regex")
	noDefaults := fs.Bool("no-default-ignores", false, "disable built-in ignore rules")
	ignoreCerts := fs.Bool("ignore-certificates", false, "ignore certificate bodies")
	if err := fs.Parse(args); err != nil {
		return 0, err
	}
	if cmd == "remediate" {
		*format = "remediation"
	}
	switch *format {
	case "text", "json", "remediation":
	default:
		return 0, fmt.Errorf("unknown format %q (want text, json or remediation)", *format)
	}
	if fs.NArg() != 2 {
		return 0, fmt.Errorf("%s needs exactly two files: RUNNING INTENDED", cmd)
	}
	if fs.Arg(0) == "-" && fs.Arg(1) == "-" {
		return 0, errors.New("only one input can be standard input")
	}

	opts := iosdiff.DefaultOptions()
	if *noDefaults {
		opts.Ignore = nil
	}
	opts.IgnoreCertificates = *ignoreCerts
	patterns := append([]string(nil), ignoreRes...)
	for _, f := range ignoreFiles {
		ps, err := readPatternFile(f)
		if err != nil {
			return 0, err
		}
		patterns = append(patterns, ps...)
	}
	extra, err := iosdiff.CompilePatterns(patterns)
	if err != nil {
		return 0, err
	}
	opts.Ignore = append(opts.Ignore, extra...)
	extraOrdered, err := iosdiff.CompilePatterns(ordered)
	if err != nil {
		return 0, err
	}
	opts.OrderedSections = append(opts.OrderedSections, extraOrdered...)

	running, err := load(fs.Arg(0), stdin)
	if err != nil {
		return 0, err
	}
	intended, err := load(fs.Arg(1), stdin)
	if err != nil {
		return 0, err
	}
	res := iosdiff.Diff(running, intended, opts)

	switch *format {
	case "json":
		err = res.WriteJSON(stdout)
	case "remediation":
		err = res.WriteRemediation(stdout)
	default:
		if !res.Equal() {
			fmt.Fprintf(stdout, "--- %s\n+++ %s\n", fs.Arg(0), fs.Arg(1))
		}
		err = res.WriteText(stdout)
	}
	if err != nil {
		return 0, err
	}
	if res.Equal() {
		return 0, nil
	}
	return 1, nil
}

func queryCmd(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	fs := newFlagSet("query", stderr)
	format := fs.String("format", "text", "output format: text or json")
	file := fs.String("f", "-", "configuration file")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() == 0 {
		return errors.New("query needs at least one pattern")
	}
	if *format != "text" && *format != "json" {
		return fmt.Errorf("unknown format %q (want text or json)", *format)
	}
	res, err := iosdiff.CompileQuery(fs.Args())
	if err != nil {
		return err
	}
	cfg, err := load(*file, stdin)
	if err != nil {
		return err
	}
	matches := cfg.Query(res...)
	if *format == "json" {
		return iosdiff.WriteMatchesJSON(stdout, matches)
	}
	return iosdiff.WriteMatchesText(stdout, matches)
}

func parseCmd(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	fs := newFlagSet("parse", stderr)
	format := fs.String("format", "json", "output format: json or text")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("parse needs exactly one file")
	}
	cfg, err := load(fs.Arg(0), stdin)
	if err != nil {
		return err
	}
	switch *format {
	case "json":
		return writeJSON(stdout, cfg)
	case "text":
		_, err := cfg.WriteTo(stdout)
		return err
	}
	return fmt.Errorf("unknown format %q (want json or text)", *format)
}

func load(name string, stdin io.Reader) (*iosdiff.Config, error) {
	var r io.Reader = stdin
	if name != "-" {
		f, err := os.Open(name)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		r = f
	}
	cfg, err := iosdiff.Parse(r)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return cfg, nil
}

// readPatternFile reads one regular expression per line; blank lines and
// lines starting with "#" are skipped.
func readPatternFile(name string) ([]string, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		out = append(out, line)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return out, nil
}
