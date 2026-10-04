// Package crap scores functions by CRAP (Change Risk Anti-Patterns) and
// decides which of them fail the gate.
package crap

import (
	"cmp"
	"fmt"
	"math"
	"slices"
)

// Score is CRAP = CC² × (1 − coverage)³ + CC, with coverage in percent,
// rounded to one decimal so that the gate agrees with what reports print.
func Score(complexity int, coverage float64) float64 {
	cc := float64(complexity)
	uncovered := 1 - coverage/100
	return math.Round((cc*cc*math.Pow(uncovered, 3)+cc)*10) / 10
}

// Entry is the CRAP measurement of one function.
type Entry struct {
	Function   string   `json:"function"`
	Package    string   `json:"package"` // import path
	File       string   `json:"file"`    // module-relative
	Line       int      `json:"line"`
	Complexity int      `json:"complexity"`
	Coverage   *float64 `json:"coverage"` // percent; nil when the profile has no data for the file
	CRAP       *float64 `json:"crap"`     // nil when Coverage is nil
}

// Key identifies a function across runs: it survives the function moving
// within its package, unlike File and Line.
func (e Entry) Key() string {
	return e.Package + "." + e.Function
}

// Score returns e.CRAP, or -1 when it is unknown.
func (e Entry) Score() float64 {
	if e.CRAP == nil {
		return -1
	}
	return *e.CRAP
}

// Sort orders entries worst first; entries without a score go last.
func Sort(entries []Entry) {
	slices.SortStableFunc(entries, func(a, b Entry) int {
		if c := cmp.Compare(b.Score(), a.Score()); c != 0 {
			return c
		}
		return cmp.Compare(a.Key(), b.Key())
	})
}

// MinCoverage is the coverage, in whole percent, at which a function of
// complexity cc scores at most max. ok is false when no coverage will do:
// CRAP never drops below CC, so above max only less complexity helps.
func MinCoverage(cc int, max float64) (pct float64, ok bool) {
	c := float64(cc)
	if c > max {
		return 0, false
	}
	uncovered := math.Cbrt((max - c) / (c * c))
	return math.Max(0, math.Ceil(100*(1-uncovered))), true
}

// Advice says how to bring e to max or below: test it, or simplify it.
func Advice(e Entry, max float64) string {
	need, ok := MinCoverage(e.Complexity, max)
	if !ok {
		return fmt.Sprintf("split it: CC %d is above %v, so tests alone cannot pass", e.Complexity, max)
	}
	return fmt.Sprintf("add tests: needs %v%% coverage at CC %d", need, e.Complexity)
}
