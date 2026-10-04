package source

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// ListFiles returns the module-relative, slash-separated paths of the
// non-test .go files in m, sorted. It skips vendor/, testdata/, directories
// starting with "." or "_" (the go tool ignores those too), nested modules,
// and anything matching one of the exclude patterns (see Match).
func ListFiles(m Module, exclude []string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(m.Dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(m.Dir, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			return visitDir(p, rel, exclude)
		}
		if isSource(rel) && !Excluded(exclude, rel) {
			files = append(files, rel)
		}
		return nil
	})
	sort.Strings(files)
	return files, err
}

func visitDir(abs, rel string, exclude []string) error {
	if rel == "." {
		return nil
	}
	if skippedDir(path.Base(rel)) || Excluded(exclude, rel) || isNestedModule(abs) {
		return filepath.SkipDir
	}
	return nil
}

func skippedDir(name string) bool {
	return name == "vendor" || name == "testdata" ||
		strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")
}

func isNestedModule(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, "go.mod"))
	return err == nil
}

func isSource(rel string) bool {
	return strings.HasSuffix(rel, ".go") && !strings.HasSuffix(rel, "_test.go")
}

// Excluded reports whether rel matches any of the patterns.
func Excluded(patterns []string, rel string) bool {
	for _, p := range patterns {
		if Match(p, rel) {
			return true
		}
	}
	return false
}

// Match reports whether the slash-separated path name matches pattern.
// Segments are matched with path.Match, and a "**" segment matches any
// number of segments, including none. A trailing "/" or "/**" is optional,
// since a directory that matches excludes everything below it anyway.
func Match(pattern, name string) bool {
	pattern = strings.TrimSuffix(strings.TrimSuffix(pattern, "/"), "/**")
	return matchSegments(strings.Split(pattern, "/"), strings.Split(name, "/"))
}

func matchSegments(pat, name []string) bool {
	for len(pat) > 0 {
		if pat[0] == "**" {
			return matchAnyTail(pat[1:], name)
		}
		if len(name) == 0 {
			return false
		}
		if ok, _ := path.Match(pat[0], name[0]); !ok {
			return false
		}
		pat, name = pat[1:], name[1:]
	}
	return len(name) == 0
}

func matchAnyTail(pat, name []string) bool {
	for i := 0; i <= len(name); i++ {
		if matchSegments(pat, name[i:]) {
			return true
		}
	}
	return false
}
