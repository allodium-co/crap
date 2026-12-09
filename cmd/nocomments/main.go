package main

import (
	"errors"
	"flag"
	"fmt"
	"go/scanner"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/allodium-co/crap/internal/gitdiff"
)

var (
	goDirective   = regexp.MustCompile(`^//go:[a-z]+`)
	generatedMark = regexp.MustCompile(`^// Code generated .* DO NOT EDIT\.$`)
	gosecNolint   = regexp.MustCompile(`^//nolint:gosec // G\d{3}(/G\d{3})?: [^.;]{1,80}$`)
	otherNolint   = regexp.MustCompile(`^//nolint:[a-z]+ // [^.;]{1,80}$`)
)

const (
	exitPass  = 0
	exitFound = 1
	exitError = 2
)

type comment struct {
	line int
	text string
}

type everyLine = map[int]bool

func main() {
	os.Exit(run(".", os.Args[1:], os.Stdout, os.Stderr))
}

func run(dir string, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("nocomments", flag.ContinueOnError)
	flags.SetOutput(stderr)
	since := flags.String("since", "", "only report comments on lines added since the merge base of this git `ref` and HEAD")
	if err := flags.Parse(args); err != nil || flags.NArg() > 0 {
		flags.Usage()
		return exitError
	}
	scope, err := scopeFor(dir, *since)
	if err != nil {
		fmt.Fprintln(stderr, "nocomments:", err)
		return exitError
	}
	found, err := report(dir, scope, stdout)
	if err != nil {
		fmt.Fprintln(stderr, "nocomments:", err)
		return exitError
	}
	if found {
		return exitFound
	}
	return exitPass
}

func scopeFor(dir, since string) (map[string]map[int]bool, error) {
	if since != "" {
		return gitdiff.AddedLines(dir, since, "*.go")
	}
	files, err := gitdiff.Tracked(dir, "*.go")
	if err != nil {
		return nil, err
	}
	scope := map[string]map[int]bool{}
	for _, name := range files {
		scope[name] = everyLine(nil)
	}
	return scope, nil
}

func report(dir string, scope map[string]map[int]bool, w io.Writer) (bool, error) {
	names := make([]string, 0, len(scope))
	for name := range scope {
		names = append(names, name)
	}
	sort.Strings(names)
	found := false
	for _, name := range names {
		src, err := os.ReadFile(filepath.Join(dir, name))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return found, err
		}
		for _, c := range violations(src) {
			if lines := scope[name]; lines == nil || lines[c.line] {
				fmt.Fprintf(w, "%s:%d: %s\n", name, c.line, strings.Join(strings.Fields(c.text), " "))
				found = true
			}
		}
	}
	return found, nil
}

func violations(src []byte) []comment {
	fset := token.NewFileSet()
	file := fset.AddFile("", fset.Base(), len(src))
	var s scanner.Scanner
	s.Init(file, src, nil, scanner.ScanComments)
	var bad []comment
	for {
		pos, tok, lit := s.Scan()
		if tok == token.EOF {
			return bad
		}
		if tok != token.COMMENT {
			continue
		}
		if generatedMark.MatchString(lit) {
			return nil
		}
		if !allowed(lit) {
			bad = append(bad, comment{line: fset.Position(pos).Line, text: lit})
		}
	}
}

func allowed(text string) bool {
	switch {
	case goDirective.MatchString(text):
		return true
	case strings.HasPrefix(text, "//nolint:gosec"):
		return gosecNolint.MatchString(text)
	default:
		return otherNolint.MatchString(text)
	}
}
