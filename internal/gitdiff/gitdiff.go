// Package gitdiff lists the files changed in a working tree.
package gitdiff

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
)

// Changed returns the files under dir that differ from ref — committed,
// staged or unstaged — plus untracked files that are not ignored. Paths are
// slash-separated and relative to dir; deleted files are left out.
func Changed(dir, ref string) ([]string, error) {
	diff, err := git(dir, "diff", "--name-only", "--relative", "--diff-filter=d", ref, "--")
	if err != nil {
		return nil, err
	}
	untracked, err := git(dir, "ls-files", "--others", "--exclude-standard")
	if err != nil {
		return nil, err
	}
	return append(diff, untracked...), nil
}

func git(dir string, args ...string) ([]string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	var files []string
	for _, line := range strings.Split(string(out), "\n") {
		if line != "" {
			files = append(files, line)
		}
	}
	return files, nil
}
