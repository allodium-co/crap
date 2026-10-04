// Package coverage reads Go coverage profiles (go test -coverprofile) and
// works out how much of a source range they cover.
package coverage

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/allodium-co/crap/internal/source"
)

// Block is one basic block of a coverage profile.
type Block struct {
	Start, End source.Pos
	Statements int
	Covered    bool
}

// Profile maps a profile file name ("<import path>/<file>.go") to its blocks.
type Profile map[string][]Block

// Load reads the profile at path.
func Load(path string) (Profile, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return Parse(f)
}

type blockKey struct {
	file       string
	start, end source.Pos
}

// merger collects blocks, folding repeated listings of the same block.
type merger struct {
	blocks map[blockKey]*Block
	order  []blockKey
}

func (m *merger) add(key blockKey, b Block) {
	if prev, ok := m.blocks[key]; ok {
		prev.Covered = prev.Covered || b.Covered
		return
	}
	m.blocks[key] = &b
	m.order = append(m.order, key)
}

func (m *merger) profile() Profile {
	p := Profile{}
	for _, k := range m.order {
		p[k.file] = append(p[k.file], *m.blocks[k])
	}
	return p
}

// Parse reads a profile. A block listed more than once, as happens when
// several test binaries instrument the same package (-coverpkg), counts as
// covered if any of its listings does.
func Parse(r io.Reader) (Profile, error) {
	m := &merger{blocks: map[blockKey]*Block{}}
	scanner := bufio.NewScanner(r)
	for n := 1; scanner.Scan(); n++ {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "mode:") {
			continue
		}
		key, b, err := parseLine(line)
		if err != nil {
			return nil, fmt.Errorf("coverage profile line %d: %w", n, err)
		}
		m.add(key, b)
	}
	return m.profile(), scanner.Err()
}

// parseLine parses "file.go:12.3,15.4 2 1".
func parseLine(line string) (blockKey, Block, error) {
	i := strings.LastIndex(line, ":")
	if i < 0 {
		return blockKey{}, Block{}, fmt.Errorf("missing ':' in %q", line)
	}
	var b Block
	var count int
	_, err := fmt.Sscanf(line[i+1:], "%d.%d,%d.%d %d %d",
		&b.Start.Line, &b.Start.Col, &b.End.Line, &b.End.Col, &b.Statements, &count)
	if err != nil {
		return blockKey{}, Block{}, fmt.Errorf("malformed block %q: %w", line, err)
	}
	b.Covered = count > 0
	return blockKey{file: line[:i], start: b.Start, end: b.End}, b, nil
}

// Blocks returns the blocks recorded for file, and whether the profile has
// any entry for it. A file the tests never compiled (a build-tagged file,
// say) has none.
func (p Profile) Blocks(file string) ([]Block, bool) {
	b, ok := p[file]
	return b, ok
}

// Percent is the share of statements in blocks lying within [start, end]
// that were executed, from 0 to 100. A range with no statements is fully
// covered: there is nothing in it left untested.
func Percent(blocks []Block, start, end source.Pos) float64 {
	total, covered := 0, 0
	for _, b := range blocks {
		if b.Start.Before(start) || end.Before(b.End) {
			continue
		}
		total += b.Statements
		if b.Covered {
			covered += b.Statements
		}
	}
	if total == 0 {
		return 100
	}
	return 100 * float64(covered) / float64(total)
}
