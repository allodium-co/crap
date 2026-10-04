package coverage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/allodium-co/crap/internal/source"
)

const profile = `mode: set
example.com/m/a/a.go:3.20,5.2 2 1
example.com/m/a/a.go:5.2,7.3 1 0
example.com/m/a/a.go:10.14,12.2 3 0
example.com/m/a/a.go:10.14,12.2 3 1
example.com/m/b/b.go:1.1,2.2 1 0
`

func TestParseMergesDuplicates(t *testing.T) {
	p, err := Parse(strings.NewReader(profile))
	if err != nil {
		t.Fatal(err)
	}
	blocks, ok := p.Blocks("example.com/m/a/a.go")
	if !ok || len(blocks) != 3 {
		t.Fatalf("got %d blocks (ok=%v), want 3", len(blocks), ok)
	}
	if !blocks[2].Covered {
		t.Error("a block covered by any listing should be covered")
	}
	if _, ok := p.Blocks("example.com/m/c/c.go"); ok {
		t.Error("unknown file reported as present")
	}
}

func TestParseErrors(t *testing.T) {
	for _, bad := range []string{"no-colon 1 1", "a.go:1.1,2 1 1", "a.go:x"} {
		if _, err := Parse(strings.NewReader("mode: set\n" + bad + "\n")); err == nil {
			t.Errorf("Parse(%q): expected an error", bad)
		}
	}
}

func TestPercent(t *testing.T) {
	p, _ := Parse(strings.NewReader(profile))
	blocks, _ := p.Blocks("example.com/m/a/a.go")
	cases := []struct {
		start, end source.Pos
		want       float64
	}{
		{source.Pos{Line: 3, Col: 1}, source.Pos{Line: 8, Col: 2}, 200.0 / 3}, // first two blocks
		{source.Pos{Line: 10, Col: 1}, source.Pos{Line: 12, Col: 2}, 100},     // merged block
		{source.Pos{Line: 3, Col: 1}, source.Pos{Line: 6, Col: 1}, 100},       // second block straddles the end
		{source.Pos{Line: 20, Col: 1}, source.Pos{Line: 30, Col: 1}, 100},     // no statements at all
	}
	for _, c := range cases {
		if got := Percent(blocks, c.start, c.end); got != c.want {
			t.Errorf("Percent(%v, %v) = %v, want %v", c.start, c.end, got, c.want)
		}
	}
}

func TestLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.out")
	if err := os.WriteFile(path, []byte(profile), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := Load(path)
	if err != nil || len(p) != 2 {
		t.Fatalf("Load: %v files, err %v", len(p), err)
	}
	if _, err := Load(path + ".missing"); err == nil {
		t.Error("expected an error for a missing file")
	}
}
