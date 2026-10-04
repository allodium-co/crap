package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// config is the file given to -config: a repository's CI settings in one
// place instead of a long flag list. Flags on the command line win.
type config struct {
	Max       *float64 `json:"max"`
	Exclude   []string `json:"exclude"`
	Baseline  string   `json:"baseline"`  // relative to the config file
	TestFlags string   `json:"testFlags"` // extra go test flags
}

func loadConfig(path string) (config, error) {
	var c config
	data, err := os.ReadFile(path)
	if err != nil {
		return c, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return c, fmt.Errorf("%s: %w", path, err)
	}
	if c.Baseline != "" && !filepath.IsAbs(c.Baseline) {
		c.Baseline = filepath.Join(filepath.Dir(path), filepath.FromSlash(c.Baseline))
	}
	return c, nil
}

// apply fills in every option that set, the flags given on the command
// line, leaves open.
func (c config) apply(o *options, set map[string]bool) {
	if c.Max != nil && !set["max"] {
		o.max = *c.Max
	}
	if !set["exclude"] {
		o.exclude = c.Exclude
	}
	if !set["baseline"] {
		o.baseline = c.Baseline
	}
	if !set["test-flags"] {
		o.testFlags = c.TestFlags
	}
}
