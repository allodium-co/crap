// Package source finds the Go files of a module and measures the cyclomatic
// complexity of every function declared in them.
package source

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Module is the Go module rooted at Dir.
type Module struct {
	Dir  string // absolute path of the directory holding go.mod
	Path string // module path declared in go.mod
}

// FindModule walks up from dir to the nearest go.mod.
func FindModule(dir string) (Module, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return Module{}, err
	}
	for d := abs; ; d = filepath.Dir(d) {
		gomod := filepath.Join(d, "go.mod")
		if _, err := os.Stat(gomod); err == nil {
			path, err := modulePath(gomod)
			return Module{Dir: d, Path: path}, err
		}
		if filepath.Dir(d) == d {
			return Module{}, fmt.Errorf("no go.mod found in %s or any parent directory", abs)
		}
	}
}

// ImportPath is the import path of the package in the module-relative
// directory rel ("" or "." for the module root).
func (m Module) ImportPath(rel string) string {
	rel = filepath.ToSlash(rel)
	if rel == "" || rel == "." {
		return m.Path
	}
	return m.Path + "/" + rel
}

func modulePath(gomod string) (string, error) {
	f, err := os.Open(gomod)
	if err != nil {
		return "", err
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(scanner.Text()), "module"); ok {
			return unquote(strings.TrimSpace(rest)), nil
		}
	}
	if err := scanner.Err(); err != nil {
		return "", err
	}
	return "", errors.New(gomod + ": no module directive")
}

func unquote(s string) string {
	if u, err := strconv.Unquote(s); err == nil {
		return u
	}
	return s
}
