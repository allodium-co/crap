package gitdiff

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

func run(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestChanged(t *testing.T) {
	repo := t.TempDir()
	sub := filepath.Join(repo, "mod")
	os.MkdirAll(filepath.Join(sub, "pkg"), 0o755)
	for _, f := range []string{"outside.go", "mod/kept.go", "mod/edited.go", "mod/deleted.go"} {
		os.WriteFile(filepath.Join(repo, f), []byte("package x\n"), 0o644)
	}
	run(t, repo, "init", "-q")
	run(t, repo, "add", ".")
	run(t, repo, "commit", "-qm", "init")

	os.WriteFile(filepath.Join(sub, "edited.go"), []byte("package y\n"), 0o644)
	os.WriteFile(filepath.Join(repo, "outside.go"), []byte("package y\n"), 0o644)
	os.Remove(filepath.Join(sub, "deleted.go"))
	os.WriteFile(filepath.Join(sub, "pkg", "new file.go"), []byte("package x\n"), 0o644)

	got, err := Changed(sub, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(got)
	if want := []string{"edited.go", "pkg/new file.go"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if _, err := Changed(sub, "no-such-ref"); err == nil {
		t.Error("expected an error for an unknown ref")
	}
	if _, err := Changed(t.TempDir(), "HEAD"); err == nil {
		t.Error("expected an error outside a repository")
	}
}
