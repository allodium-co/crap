package gitdiff

import (
	"regexp"
	"strconv"
	"strings"
)

var hunkAddedLines = regexp.MustCompile(`^@@ -\S+ \+(\d+)(?:,(\d+))? @@`)

func Tracked(dir string, pathspec ...string) ([]string, error) {
	return git(dir, append([]string{"ls-files", "--"}, pathspec...)...)
}

func AddedLines(dir, ref string, pathspec ...string) (map[string]map[int]bool, error) {
	base, err := git(dir, "merge-base", ref, "HEAD")
	if err != nil {
		return nil, err
	}
	diff, err := git(dir, append([]string{"diff", "--relative", "--no-color", "--no-ext-diff", "-U0", base[0], "--"}, pathspec...)...)
	if err != nil {
		return nil, err
	}
	added := parseAddedLines(diff)
	untracked, err := git(dir, append([]string{"ls-files", "--others", "--exclude-standard", "--"}, pathspec...)...)
	if err != nil {
		return nil, err
	}
	for _, name := range untracked {
		added[name] = nil
	}
	return added, nil
}

func parseAddedLines(diff []string) map[string]map[int]bool {
	added := map[string]map[int]bool{}
	var current map[int]bool
	for _, line := range diff {
		if name, ok := strings.CutPrefix(line, "+++ "); ok {
			current = nil
			if name, ok = strings.CutPrefix(name, "b/"); ok {
				current = map[int]bool{}
				added[name] = current
			}
			continue
		}
		m := hunkAddedLines.FindStringSubmatch(line)
		if m == nil || current == nil {
			continue
		}
		start, _ := strconv.Atoi(m[1])
		count := 1
		if m[2] != "" {
			count, _ = strconv.Atoi(m[2])
		}
		for n := start; n < start+count; n++ {
			current[n] = true
		}
	}
	return added
}
