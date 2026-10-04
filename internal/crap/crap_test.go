package crap

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestScore(t *testing.T) {
	cases := []struct {
		cc   int
		cov  float64
		want float64
	}{
		{1, 100, 1},
		{1, 0, 2},
		{5, 0, 30},
		{5, 100, 5},
		{12, 45, 12*12*0.55*0.55*0.55 + 12},
	}
	for _, c := range cases {
		want := float64(int(c.want*10+0.5)) / 10
		if got := Score(c.cc, c.cov); got != want {
			t.Errorf("Score(%d, %v) = %v, want %v", c.cc, c.cov, got, want)
		}
	}
}

func entry(pkg, fn string, score float64) Entry {
	e := Entry{Package: pkg, Function: fn}
	if score >= 0 {
		e.CRAP = &score
		cov := 0.0
		e.Coverage = &cov
	}
	return e
}

func TestSort(t *testing.T) {
	es := []Entry{entry("p", "b", 3), entry("p", "na", -1), entry("p", "a", 3), entry("p", "c", 9)}
	Sort(es)
	var got []string
	for _, e := range es {
		got = append(got, e.Function)
	}
	if !slices.Equal(got, []string{"c", "a", "b", "na"}) {
		t.Errorf("got %v", got)
	}
}

func TestEvaluate(t *testing.T) {
	es := []Entry{
		entry("p", "fine", 5),
		entry("p", "fresh", 12),
		entry("p", "known", 20),
		entry("p", "slipped", 31),
		entry("p", "unscored", -1),
	}
	base := Baseline{"p.known": 20.04, "p.slipped": 30, "p.fixed": 50, "p.fine": 9}
	r := Evaluate(es, 8, base, true)
	want := map[string]Status{
		"fine": OK, "fresh": New, "known": Baselined, "slipped": Worse, "unscored": NoCoverage,
	}
	for i, e := range r.Entries {
		if r.Statuses[i] != want[e.Function] {
			t.Errorf("%s: %s, want %s", e.Function, r.Statuses[i], want[e.Function])
		}
	}
	if !New.Fails() || !Worse.Fails() || Baselined.Fails() || OK.Fails() {
		t.Error("only new and worse should fail")
	}
	if !r.Failed() || r.Count(New) != 1 || r.Count(Worse) != 1 {
		t.Errorf("Failed=%v new=%d worse=%d", r.Failed(), r.Count(New), r.Count(Worse))
	}
	if !slices.Equal(r.Stale, []string{"p.fine", "p.fixed"}) {
		t.Errorf("stale %v", r.Stale)
	}
	if partial := Evaluate(es, 8, base, false); partial.Stale != nil {
		t.Errorf("partial run reported stale %v", partial.Stale)
	}
	if Evaluate(es, 100, nil, true).Failed() {
		t.Error("nothing is above 100")
	}
}

func TestBaselineRoundTrip(t *testing.T) {
	es := []Entry{entry("p", "init", 12), entry("p", "init", 15), entry("p", "ok", 3), entry("p", "na", -1)}
	b := NewBaseline(es, 8)
	if len(b) != 1 || b["p.init"] != 15 {
		t.Fatalf("got %v", b)
	}
	path := filepath.Join(t.TempDir(), "baseline.json")
	if err := b.Write(path); err != nil {
		t.Fatal(err)
	}
	got, err := LoadBaseline(path)
	if err != nil || got["p.init"] != 15 {
		t.Fatalf("got %v, err %v", got, err)
	}
}

func TestLoadBaselineErrors(t *testing.T) {
	dir := t.TempDir()
	if _, err := LoadBaseline(filepath.Join(dir, "missing.json")); err == nil {
		t.Error("expected an error for a missing file")
	}
	bad := filepath.Join(dir, "bad.json")
	os.WriteFile(bad, []byte("{"), 0o644)
	if _, err := LoadBaseline(bad); err == nil {
		t.Error("expected an error for bad JSON")
	}
	if err := (Baseline{}).Write(filepath.Join(dir, "no", "such", "dir.json")); err == nil {
		t.Error("expected a write error")
	}
}

func TestMinCoverage(t *testing.T) {
	want := map[int]float64{1: 0, 2: 0, 3: 18, 4: 38, 5: 51, 6: 62, 7: 73, 8: 100}
	for cc, pct := range want {
		got, ok := MinCoverage(cc, 8)
		if !ok || got != pct {
			t.Errorf("MinCoverage(%d, 8) = %v, %v; want %v", cc, got, ok, pct)
		}
		if s := Score(cc, got); s > 8 {
			t.Errorf("CC %d at %v%% scores %v", cc, got, s)
		}
	}
	if _, ok := MinCoverage(9, 8); ok {
		t.Error("CC 9 cannot reach 8")
	}
}

func TestAdvice(t *testing.T) {
	if got := Advice(Entry{Complexity: 13}, 8); got != "split it: CC 13 is above 8, so tests alone cannot pass" {
		t.Errorf("got %q", got)
	}
	if got := Advice(Entry{Complexity: 6}, 8); got != "add tests: needs 62% coverage at CC 6" {
		t.Errorf("got %q", got)
	}
}
