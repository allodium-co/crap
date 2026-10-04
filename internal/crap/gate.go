package crap

import (
	"encoding/json"
	"math"
	"os"
	"slices"
)

// Tolerance absorbs rounding: a baselined function only counts as worse
// once its score rises by more than this.
const Tolerance = 0.05

// Status is a function's standing against the gate.
type Status string

const (
	OK         Status = "ok"          // at or below the threshold
	New        Status = "new"         // above the threshold and not in the baseline
	Worse      Status = "worse"       // in the baseline, and scoring higher than recorded
	Baselined  Status = "baselined"   // in the baseline, at or below the recorded score
	NoCoverage Status = "no-coverage" // no coverage data, so not scored
)

// Fails reports whether s fails the gate.
func (s Status) Fails() bool {
	return s == New || s == Worse
}

// Baseline records accepted offenders: functions known to score above the
// threshold, keyed by Entry.Key, with the score they had when recorded.
type Baseline map[string]float64

type baselineFile struct {
	Functions Baseline `json:"functions"`
}

// LoadBaseline reads a baseline written by Baseline.Write.
func LoadBaseline(path string) (Baseline, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var f baselineFile
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, err
	}
	return f.Functions, nil
}

// Write saves b to path as indented JSON with sorted keys, so it diffs well.
func (b Baseline) Write(path string) error {
	data, err := json.MarshalIndent(baselineFile{Functions: b}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

// NewBaseline records every entry scoring above max. Where two entries share
// a key (several init functions in one package), the worst score is kept.
func NewBaseline(entries []Entry, max float64) Baseline {
	b := Baseline{}
	for _, e := range entries {
		if e.Score() > max {
			b[e.Key()] = math.Max(b[e.Key()], e.Score())
		}
	}
	return b
}

// Result is the outcome of checking entries against the gate.
type Result struct {
	Max      float64
	Entries  []Entry // sorted worst first
	Statuses []Status
	// Stale lists baseline keys that no longer score above the threshold
	// (or no longer exist), so their baseline entries can be dropped. It is
	// only filled in when every function was checked, not a subset.
	Stale []string
}

// Evaluate checks entries against max, letting baselined functions through
// unless they got worse. Pass complete=false when entries are a subset of
// the module (a changed-files run) so that missing functions are not
// reported as stale.
func Evaluate(entries []Entry, max float64, base Baseline, complete bool) Result {
	entries = slices.Clone(entries)
	Sort(entries)
	r := Result{Max: max, Entries: entries, Statuses: make([]Status, len(entries))}
	stillBad := map[string]bool{}
	for i, e := range entries {
		r.Statuses[i] = status(e, max, base)
		if e.Score() > max {
			stillBad[e.Key()] = true
		}
	}
	if complete {
		r.Stale = staleKeys(base, stillBad)
	}
	return r
}

func status(e Entry, max float64, base Baseline) Status {
	if e.CRAP == nil {
		return NoCoverage
	}
	if *e.CRAP <= max {
		return OK
	}
	recorded, ok := base[e.Key()]
	if !ok {
		return New
	}
	if *e.CRAP > recorded+Tolerance {
		return Worse
	}
	return Baselined
}

func staleKeys(base Baseline, stillBad map[string]bool) []string {
	var stale []string
	for k := range base {
		if !stillBad[k] {
			stale = append(stale, k)
		}
	}
	slices.Sort(stale)
	return stale
}

// Count returns how many entries have status s.
func (r Result) Count(s Status) int {
	n := 0
	for _, st := range r.Statuses {
		if st == s {
			n++
		}
	}
	return n
}

// Failed reports whether any entry fails the gate.
func (r Result) Failed() bool {
	return r.Count(New)+r.Count(Worse) > 0
}
