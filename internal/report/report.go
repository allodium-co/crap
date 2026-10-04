// Package report renders a gate result as text, Markdown or JSON.
package report

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/allodium-co/crap/internal/crap"
)

type row struct {
	crap.Entry
	Status crap.Status `json:"status"`
	// Baseline is the recorded score for a baselined or worse function.
	Baseline *float64 `json:"baseline,omitempty"`
	// Advice says how to fix a function scoring above the threshold.
	Advice string `json:"advice,omitempty"`
}

func rows(r crap.Result, base crap.Baseline, keep func(crap.Status) bool) []row {
	var out []row
	for i, e := range r.Entries {
		if !keep(r.Statuses[i]) {
			continue
		}
		rw := row{Entry: e, Status: r.Statuses[i]}
		if b, ok := base[e.Key()]; ok && rw.Status != crap.OK {
			rw.Baseline = &b
		}
		if e.Score() > r.Max {
			rw.Advice = crap.Advice(e, r.Max)
		}
		out = append(out, rw)
	}
	return out
}

func failing(s crap.Status) bool  { return s.Fails() }
func everything(crap.Status) bool { return true }

// Text writes a table for a terminal: the failing functions, or every
// function when all is set, followed by a one-line verdict.
func Text(w io.Writer, r crap.Result, base crap.Baseline, all bool) {
	keep := failing
	if all {
		keep = everything
	}
	if rs := rows(r, base, keep); len(rs) > 0 {
		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "  CRAP    CC    Cov%\tStatus\tFunction\tLocation\tFix")
		for _, rw := range rs {
			fmt.Fprintf(tw, "%6s  %4d  %6s\t%s\t%s\t%s:%d\t%s\n",
				score(rw.CRAP), rw.Complexity, percent(rw.Coverage),
				statusLabel(rw), rw.Function, rw.File, rw.Line, rw.Advice)
		}
		tw.Flush()
		fmt.Fprintln(w)
	}
	fmt.Fprintln(w, Summary(r))
	if len(r.Stale) > 0 {
		fmt.Fprintf(w, "%d baseline entr%s no longer above %s; refresh with -write-baseline: %s\n",
			len(r.Stale), plural(len(r.Stale), "y is", "ies are"), num(r.Max), strings.Join(r.Stale, ", "))
	}
}

// Summary is the one-line verdict, e.g.
// "FAIL: 3 of 412 functions score above 8 (2 new, 1 worse); 5 baselined; 7 without coverage data."
func Summary(r crap.Result) string {
	verdict := "PASS"
	if r.Failed() {
		verdict = "FAIL"
	}
	scored := len(r.Entries) - r.Count(crap.NoCoverage)
	fails := r.Count(crap.New) + r.Count(crap.Worse)
	s := fmt.Sprintf("%s: %d of %d functions score above %s", verdict, fails, scored, num(r.Max))
	if r.Count(crap.Worse) > 0 {
		s += fmt.Sprintf(" (%d new, %d worse than baseline)", r.Count(crap.New), r.Count(crap.Worse))
	}
	if n := r.Count(crap.Baselined); n > 0 {
		s += fmt.Sprintf("; %d baselined", n)
	}
	if n := r.Count(crap.NoCoverage); n > 0 {
		s += fmt.Sprintf("; %d without coverage data", n)
	}
	return s + "."
}

// Markdown writes a report for a GitHub job summary or PR comment: the
// verdict, the failing functions, and the baselined ones folded away.
func Markdown(w io.Writer, r crap.Result, base crap.Baseline) {
	fmt.Fprintf(w, "## CRAP report\n\n%s\n\n", Summary(r))
	if rs := rows(r, base, failing); len(rs) > 0 {
		markdownTable(w, rs)
	}
	if rs := rows(r, base, func(s crap.Status) bool { return s == crap.Baselined }); len(rs) > 0 {
		fmt.Fprintf(w, "<details><summary>%d baselined function%s</summary>\n\n", len(rs), plural(len(rs), "", "s"))
		markdownTable(w, rs)
		fmt.Fprint(w, "</details>\n\n")
	}
}

func markdownTable(w io.Writer, rs []row) {
	fmt.Fprint(w, "| CRAP | CC | Cov% | Status | Function | Location | Fix |\n|---:|---:|---:|---|---|---|---|\n")
	for _, rw := range rs {
		fmt.Fprintf(w, "| %s | %d | %s | %s | `%s` | `%s:%d` | %s |\n",
			score(rw.CRAP), rw.Complexity, percent(rw.Coverage), statusLabel(rw), rw.Function, rw.File, rw.Line, rw.Advice)
	}
	fmt.Fprintln(w)
}

type jsonReport struct {
	Max       float64  `json:"max"`
	Failed    bool     `json:"failed"`
	Summary   string   `json:"summary"`
	Functions []row    `json:"functions"`
	Stale     []string `json:"staleBaseline,omitempty"`
}

// JSON writes every function with its status, for tools and dashboards.
func JSON(w io.Writer, r crap.Result, base crap.Baseline) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(jsonReport{
		Max: r.Max, Failed: r.Failed(), Summary: Summary(r),
		Functions: rows(r, base, everything), Stale: r.Stale,
	})
}

func statusLabel(rw row) string {
	if rw.Status == crap.Worse && rw.Baseline != nil {
		return "worse (was " + num(*rw.Baseline) + ")"
	}
	return string(rw.Status)
}

func score(v *float64) string {
	if v == nil {
		return "-"
	}
	return strconv.FormatFloat(*v, 'f', 1, 64)
}

func percent(v *float64) string {
	if v == nil {
		return "-"
	}
	return strconv.FormatFloat(*v, 'f', 1, 64) + "%"
}

func num(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
