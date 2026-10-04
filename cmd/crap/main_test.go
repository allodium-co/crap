package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A module with one tested simple function, one untested complex one
// (CC 4, CRAP 20), and an untested helper package excluded by tests below.
var files = map[string]string{
	"go.mod": "module example.com/m\n\ngo 1.26\n",
	"calc/calc.go": `package calc

func Add(a, b int) int { return a + b }

func Classify(n int) string {
	if n < 0 {
		return "neg"
	}
	if n == 0 {
		return "zero"
	}
	if n > 100 {
		return "big"
	}
	return "pos"
}
`,
	"calc/calc_test.go": `package calc

import "testing"

func TestAdd(t *testing.T) {
	if Add(1, 2) != 3 {
		t.Fatal("bad")
	}
}
`,
	"helper/helper.go": "package helper\n\nfunc H(b bool) int {\n\tif b {\n\t\treturn 1\n\t}\n\treturn 0\n}\n",
}

func module(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for rel, content := range files {
		p := filepath.Join(dir, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func runCrap(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(append([]string{"-summary="}, args...), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestGateAndBaseline(t *testing.T) {
	dir := module(t)
	code, out, errOut := runCrap(t, "-C", dir, "-max", "8")
	if code != exitFail || !strings.Contains(out, "Classify") || !strings.Contains(out, "calc/calc.go:5") {
		t.Fatalf("exit %d\n%s\n%s", code, out, errOut)
	}
	if !strings.Contains(out, "FAIL: 1 of 3 functions score above 8") {
		t.Errorf("summary:\n%s", out)
	}

	if code, out, _ := runCrap(t, "-C", dir, "-max", "20"); code != exitPass || !strings.Contains(out, "PASS") {
		t.Errorf("-max 20: exit %d\n%s", code, out)
	}

	base := filepath.Join(dir, "crap-baseline.json")
	if code, out, _ := runCrap(t, "-C", dir, "-max", "8", "-write-baseline", base); code != exitPass || !strings.Contains(out, "Wrote 1 function") {
		t.Fatalf("-write-baseline: exit %d\n%s", code, out)
	}
	if code, out, _ := runCrap(t, "-C", dir, "-max", "8", "-baseline", base); code != exitPass || !strings.Contains(out, "1 baselined") {
		t.Errorf("with baseline: exit %d\n%s", code, out)
	}
}

func TestExcludeJSONAndSummary(t *testing.T) {
	dir := module(t)
	summary := filepath.Join(dir, "summary.md")
	var stdout, stderr bytes.Buffer
	code := run([]string{"-C", dir, "-max", "8", "-exclude", "helper", "-format", "json", "-summary", summary}, &stdout, &stderr)
	if code != exitFail {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	var rep struct {
		Functions []struct{ Function, Package string }
	}
	if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
		t.Fatalf("stdout is not JSON (%v):\n%s", err, stdout.String())
	}
	if len(rep.Functions) != 2 || rep.Functions[0].Function != "Classify" || rep.Functions[0].Package != "example.com/m/calc" {
		t.Errorf("got %+v", rep.Functions)
	}
	md, err := os.ReadFile(summary)
	if err != nil || !strings.Contains(string(md), "## CRAP report") {
		t.Errorf("summary file: %v\n%s", err, md)
	}
}

func TestCoverprofileAndMarkdown(t *testing.T) {
	dir := module(t)
	profile := filepath.Join(dir, "c.out")
	os.WriteFile(profile, []byte("mode: set\nexample.com/m/calc/calc.go:3.24,3.40 1 1\nexample.com/m/calc/calc.go:5.29,6.12 1 0\n"), 0o644)
	code, out, _ := runCrap(t, "-C", dir, "-max", "8", "-coverprofile", profile, "-format", "markdown")
	if code != exitFail || !strings.Contains(out, "| `Classify` |") || !strings.Contains(out, "1 without coverage data") {
		t.Errorf("exit %d\n%s", code, out)
	}
}

func TestChanged(t *testing.T) {
	dir := module(t)
	for _, args := range [][]string{{"init", "-q"}, {"add", "."}, {"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-qm", "init"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	code, _, errOut := runCrap(t, "-C", dir, "-max", "8", "-changed", "HEAD")
	if code != exitPass || !strings.Contains(errOut, "no Go source files") {
		t.Errorf("nothing changed: exit %d\n%s", code, errOut)
	}
	os.WriteFile(filepath.Join(dir, "helper", "helper.go"), []byte(files["helper/helper.go"]+"\nfunc J() {}\n"), 0o644)
	code, out, errOut := runCrap(t, "-C", dir, "-max", "2", "-changed", "HEAD")
	if code != exitFail || !strings.Contains(out, "helper.H") && !strings.Contains(out, "FAIL: 1 of 2") || strings.Contains(out, "Classify") {
		t.Errorf("helper changed: exit %d\n%s\n%s", code, out, errOut)
	}
	if strings.Contains(errOut, "example.com/m/calc") {
		t.Errorf("tested an unchanged package:\n%s", errOut)
	}
	if code, _, _ := runCrap(t, "-C", dir, "-changed", "no-such-ref"); code != exitError {
		t.Errorf("bad ref: exit %d", code)
	}
}

func TestErrors(t *testing.T) {
	dir := module(t)
	os.WriteFile(filepath.Join(dir, "calc", "fail_test.go"), []byte("package calc\nimport \"testing\"\nfunc TestFail(t *testing.T) { t.Fatal(\"x\") }\n"), 0o644)
	cases := map[string][]string{
		"failing tests":    {"-C", dir},
		"no module":        {"-C", t.TempDir()},
		"missing baseline": {"-C", dir, "-coverprofile", "/dev/null", "-baseline", filepath.Join(dir, "nope.json")},
		"missing profile":  {"-C", dir, "-coverprofile", filepath.Join(dir, "nope.out")},
		"unwritable base":  {"-C", dir, "-coverprofile", "/dev/null", "-write-baseline", filepath.Join(dir, "no", "dir.json")},
		"bad summary":      {"-C", dir, "-coverprofile", "/dev/null", "-summary", filepath.Join(dir, "no", "s.md")},
		"bad format":       {"-format", "xml"},
		"bad flag":         {"-nope"},
		"extra argument":   {"./..."},
	}
	for name, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := run(args, &stdout, &stderr); code != exitError {
			t.Errorf("%s: exit %d, want %d\n%s", name, code, exitError, stderr.String())
		}
	}
}

func TestEmptyModuleAndHelp(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/e\n"), 0o644)
	if code, _, errOut := runCrap(t, "-C", dir); code != exitPass || !strings.Contains(errOut, "no Go source files") {
		t.Errorf("empty module: exit %d\n%s", code, errOut)
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{"-h"}, &stdout, &stderr); code != exitPass || !strings.Contains(stderr.String(), "Usage: crap") {
		t.Errorf("-h: exit %d\n%s", code, stderr.String())
	}
}

func TestConfigFlag(t *testing.T) {
	dir := module(t)
	cfg := filepath.Join(dir, "ci", "crap.json")
	os.MkdirAll(filepath.Dir(cfg), 0o755)
	os.WriteFile(cfg, []byte(`{"max": 8, "exclude": ["helper"], "baseline": "base.json"}`), 0o644)

	if code, out, _ := runCrap(t, "-C", dir, "-config", cfg, "-write-baseline", filepath.Join(dir, "ci", "base.json")); code != exitPass || !strings.Contains(out, "Wrote 1 function") {
		t.Fatalf("write baseline: exit %d\n%s", code, out)
	}
	if code, out, _ := runCrap(t, "-C", dir, "-config", cfg); code != exitPass || !strings.Contains(out, "0 of 2 functions score above 8; 1 baselined") {
		t.Errorf("config run: exit %d\n%s", code, out)
	}
	code, out, _ := runCrap(t, "-C", dir, "-config", cfg, "-max", "1.5", "-exclude", "calc", "-baseline", "")
	if code != exitFail || !strings.Contains(out, "helper.go") || !strings.Contains(out, "split it") {
		t.Errorf("flags should override config: exit %d\n%s", code, out)
	}
	os.WriteFile(cfg, []byte(`{"maximum": 8}`), 0o644)
	for _, path := range []string{cfg, filepath.Join(dir, "missing.json")} {
		if code, _, _ := runCrap(t, "-C", dir, "-config", path); code != exitError {
			t.Errorf("-config %s: exit %d", path, code)
		}
	}
}
