// Command crap reports CRAP (Change Risk Anti-Patterns) scores for the
// functions of a Go module and fails when any score is above a threshold.
//
// CRAP = CC² × (1 − coverage)³ + CC weighs cyclomatic complexity against
// unit-test coverage: complex, untested code scores high. Inspired by
// github.com/unclebob/crap4go and crap4j.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/allodium-co/crap/internal/coverage"
	"github.com/allodium-co/crap/internal/crap"
	"github.com/allodium-co/crap/internal/gitdiff"
	"github.com/allodium-co/crap/internal/report"
	"github.com/allodium-co/crap/internal/source"
)

// Exit codes.
const (
	exitPass  = 0
	exitFail  = 1 // a function failed the gate
	exitError = 2 // bad usage, failing tests, unreadable input
)

const usage = `Usage: crap [flags]

Runs the module's unit tests with coverage, scores every function by
CRAP = CC² × (1 − coverage)³ + CC, and exits 1 if any scores above -max.

Exit status: 0 pass, 1 gate failed, 2 error (including failing tests).

Flags:
`

type stringList []string

func (s *stringList) String() string     { return strings.Join(*s, ",") }
func (s *stringList) Set(v string) error { *s = append(*s, v); return nil }

type options struct {
	dir           string
	max           float64
	coverprofile  string
	testFlags     string
	exclude       stringList
	baseline      string
	writeBaseline string
	changed       string
	format        string
	all           bool
	summary       string
	config        string
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	opts, err := parseFlags(args, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return exitPass
	}
	if err != nil {
		return exitError
	}
	code, err := execute(opts, stdout, stderr)
	if err != nil {
		fmt.Fprintln(stderr, "crap:", err)
		return exitError
	}
	return code
}

func parseFlags(args []string, stderr io.Writer) (options, error) {
	var o options
	fs := flag.NewFlagSet("crap", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprint(stderr, usage)
		fs.PrintDefaults()
	}
	fs.StringVar(&o.dir, "C", ".", "run in `dir` (any directory inside the module)")
	fs.Float64Var(&o.max, "max", 8, "fail when a function scores above `n`")
	fs.StringVar(&o.coverprofile, "coverprofile", "", "read coverage from `file` instead of running go test")
	fs.StringVar(&o.testFlags, "test-flags", "", "extra `flags` for go test, e.g. \"-tags=unit -race\"")
	fs.Var(&o.exclude, "exclude", "skip module-relative paths matching `glob` (** spans directories; repeatable)")
	fs.StringVar(&o.baseline, "baseline", "", "let functions recorded in `file` through unless their score rises")
	fs.StringVar(&o.writeBaseline, "write-baseline", "", "record every function above -max in `file` and exit 0")
	fs.StringVar(&o.changed, "changed", "", "only test and check files changed since git `ref` (e.g. HEAD, origin/main)")
	fs.StringVar(&o.format, "format", "text", "output `format`: text, markdown or json")
	fs.BoolVar(&o.all, "all", false, "text format: list every function, not only the failing ones")
	fs.StringVar(&o.summary, "summary", os.Getenv("GITHUB_STEP_SUMMARY"), "also append a Markdown report to `file` (default $GITHUB_STEP_SUMMARY)")
	fs.StringVar(&o.config, "config", "", "read max, exclude, baseline and testFlags from JSON `file`; flags override it")
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	if err := applyConfig(fs, &o); err != nil {
		fmt.Fprintln(stderr, "crap:", err)
		return o, err
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "crap: unexpected argument %q\n", fs.Arg(0))
		fs.Usage()
		return o, errors.New("unexpected arguments")
	}
	if !slices.Contains([]string{"text", "markdown", "json"}, o.format) {
		fmt.Fprintf(stderr, "crap: unknown -format %q\n", o.format)
		return o, errors.New("bad format")
	}
	return o, nil
}

func applyConfig(fs *flag.FlagSet, o *options) error {
	if o.config == "" {
		return nil
	}
	cfg, err := loadConfig(o.config)
	if err != nil {
		return err
	}
	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	cfg.apply(o, set)
	return nil
}

func execute(o options, stdout, stderr io.Writer) (int, error) {
	mod, err := source.FindModule(o.dir)
	if err != nil {
		return 0, err
	}
	entries, err := score(mod, o, stderr)
	if err != nil || entries == nil {
		return exitPass, err
	}
	if o.writeBaseline != "" {
		return saveBaseline(entries, o, stdout)
	}
	return gate(entries, o, stdout)
}

// score measures every function in scope. It returns nil entries, after
// saying so, when there is nothing to check.
func score(mod source.Module, o options, stderr io.Writer) ([]crap.Entry, error) {
	files, err := sourceFiles(mod, o)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		fmt.Fprintln(stderr, "crap: no Go source files to check.")
		return nil, nil
	}
	profile, err := loadCoverage(mod, files, o, stderr)
	if err != nil {
		return nil, err
	}
	return measure(mod, files, profile)
}

func gate(entries []crap.Entry, o options, stdout io.Writer) (int, error) {
	base, err := loadBaseline(o.baseline)
	if err != nil {
		return 0, err
	}
	result := crap.Evaluate(entries, o.max, base, o.changed == "")
	if err := write(result, base, o, stdout); err != nil {
		return 0, err
	}
	if result.Failed() {
		return exitFail, nil
	}
	return exitPass, nil
}

// sourceFiles lists the files to check: all of the module's, or with
// -changed only those changed since the ref.
func sourceFiles(mod source.Module, o options) ([]string, error) {
	files, err := source.ListFiles(mod, o.exclude)
	if err != nil || o.changed == "" {
		return files, err
	}
	changed, err := gitdiff.Changed(mod.Dir, o.changed)
	if err != nil {
		return nil, err
	}
	return intersect(files, changed), nil
}

func intersect(files, keep []string) []string {
	var out []string
	for _, f := range files {
		if slices.Contains(keep, f) {
			out = append(out, f)
		}
	}
	return out
}

func loadCoverage(mod source.Module, files []string, o options, stderr io.Writer) (coverage.Profile, error) {
	if o.coverprofile != "" {
		return coverage.Load(o.coverprofile)
	}
	tmp, err := os.CreateTemp("", "crap-*.out")
	if err != nil {
		return nil, err
	}
	tmp.Close()
	defer os.Remove(tmp.Name())
	cmd := exec.Command("go", testArgs(tmp.Name(), o.testFlags, testPackages(files, o.changed != ""))...)
	cmd.Dir = mod.Dir
	cmd.Stdout = stderr // keep stdout for the report, so -format json pipes cleanly
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("go test failed (%w); CRAP scores need a passing test run", err)
	}
	return coverage.Load(tmp.Name())
}

func testArgs(profile, testFlags string, pkgs []string) []string {
	args := []string{"test", "-covermode=set", "-coverprofile=" + profile}
	args = append(args, strings.Fields(testFlags)...)
	return append(args, pkgs...)
}

// testPackages is ./... for a full run. A changed-files run tests only the
// packages holding those files: a package's coverage comes from its own tests.
func testPackages(files []string, onlyThese bool) []string {
	if !onlyThese {
		return []string{"./..."}
	}
	var pkgs []string
	for _, f := range files {
		pkg := "./" + path.Dir(f)
		if !slices.Contains(pkgs, pkg) {
			pkgs = append(pkgs, pkg)
		}
	}
	return pkgs
}

func measure(mod source.Module, files []string, profile coverage.Profile) ([]crap.Entry, error) {
	var entries []crap.Entry
	for _, rel := range files {
		fns, err := source.Functions(filepath.Join(mod.Dir, filepath.FromSlash(rel)))
		if err != nil {
			return nil, err
		}
		importPath := mod.ImportPath(path.Dir(rel))
		blocks, ok := profile.Blocks(importPath + "/" + path.Base(rel))
		for _, fn := range fns {
			entries = append(entries, entry(fn, rel, importPath, blocks, ok))
		}
	}
	return entries, nil
}

func entry(fn source.Function, rel, importPath string, blocks []coverage.Block, haveCoverage bool) crap.Entry {
	e := crap.Entry{
		Function: fn.Name, Package: importPath, File: rel,
		Line: fn.Start.Line, Complexity: fn.Complexity,
	}
	if haveCoverage {
		cov := coverage.Percent(blocks, fn.Start, fn.End)
		score := crap.Score(fn.Complexity, cov)
		e.Coverage, e.CRAP = &cov, &score
	}
	return e
}

func saveBaseline(entries []crap.Entry, o options, stdout io.Writer) (int, error) {
	b := crap.NewBaseline(entries, o.max)
	if err := b.Write(o.writeBaseline); err != nil {
		return 0, err
	}
	fmt.Fprintf(stdout, "Wrote %d function(s) scoring above %v to %s.\n", len(b), o.max, o.writeBaseline)
	return exitPass, nil
}

func loadBaseline(file string) (crap.Baseline, error) {
	if file == "" {
		return crap.Baseline{}, nil
	}
	return crap.LoadBaseline(file)
}

func write(result crap.Result, base crap.Baseline, o options, stdout io.Writer) error {
	if err := appendSummary(result, base, o.summary); err != nil {
		return err
	}
	switch o.format {
	case "json":
		return report.JSON(stdout, result, base)
	case "markdown":
		report.Markdown(stdout, result, base)
	default:
		report.Text(stdout, result, base, o.all)
	}
	return nil
}

func appendSummary(result crap.Result, base crap.Baseline, file string) error {
	if file == "" {
		return nil
	}
	f, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	report.Markdown(f, result, base)
	return f.Close()
}
