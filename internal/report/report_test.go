package report

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/allodium-co/crap/internal/crap"
)

func entry(fn string, cc int, cov float64) crap.Entry {
	score := crap.Score(cc, cov)
	return crap.Entry{
		Function: fn, Package: "example.com/m/p", File: "p/p.go", Line: 7,
		Complexity: cc, Coverage: &cov, CRAP: &score,
	}
}

func result() (crap.Result, crap.Baseline) {
	es := []crap.Entry{
		entry("Fresh", 6, 0),   // 42
		entry("Known", 5, 0),   // 30
		entry("Slipped", 7, 0), // 56
		entry("Fine", 2, 100),
		{Function: "Untested", Package: "example.com/m/p", File: "p/q.go", Line: 1, Complexity: 3},
	}
	base := crap.Baseline{"example.com/m/p.Known": 30, "example.com/m/p.Slipped": 40, "example.com/m/p.Gone": 9}
	return crap.Evaluate(es, 8, base, true), base
}

func TestTextShowsFailuresOnly(t *testing.T) {
	r, base := result()
	var buf bytes.Buffer
	Text(&buf, r, base, false)
	out := buf.String()
	for _, want := range []string{"Fresh", "Slipped", "worse (was 40)", "p/p.go:7", "FAIL: 2 of 4", "1 new, 1 worse", "1 baselined", "1 without coverage", "1 baseline entry is no longer above 8"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	for _, unwanted := range []string{"Known", "Fine", "Untested"} {
		if strings.Contains(out, unwanted) {
			t.Errorf("unexpected %q in:\n%s", unwanted, out)
		}
	}
}

func TestTextAll(t *testing.T) {
	r, base := result()
	var buf bytes.Buffer
	Text(&buf, r, base, true)
	for _, want := range []string{"Known", "baselined", "Fine", "ok", "Untested", "no-coverage", "-"} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("missing %q in:\n%s", want, buf.String())
		}
	}
}

func TestTextPass(t *testing.T) {
	r := crap.Evaluate([]crap.Entry{entry("Fine", 2, 100)}, 8, nil, true)
	var buf bytes.Buffer
	Text(&buf, r, nil, false)
	if got := strings.TrimSpace(buf.String()); got != "PASS: 0 of 1 functions score above 8." {
		t.Errorf("got %q", got)
	}
}

func TestMarkdown(t *testing.T) {
	r, base := result()
	var buf bytes.Buffer
	Markdown(&buf, r, base)
	out := buf.String()
	for _, want := range []string{"## CRAP report", "| 56.0 | 7 | 0.0% | worse (was 40) | `Slipped` | `p/p.go:7` | add tests: needs 73% coverage at CC 7 |", "<details><summary>1 baselined function</summary>", "`Known`"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestJSON(t *testing.T) {
	r, base := result()
	var buf bytes.Buffer
	if err := JSON(&buf, r, base); err != nil {
		t.Fatal(err)
	}
	var got jsonReport
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if !got.Failed || len(got.Functions) != 5 || got.Functions[0].Function != "Slipped" || *got.Functions[0].Baseline != 40 {
		t.Errorf("got %+v", got)
	}
	if len(got.Stale) != 1 || got.Stale[0] != "example.com/m/p.Gone" {
		t.Errorf("stale %v", got.Stale)
	}
}
