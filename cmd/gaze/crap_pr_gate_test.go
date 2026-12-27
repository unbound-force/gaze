package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/unbound-force/gaze/v2/internal/crap"
)

// These tests pin the CLI half of the PR gate (issue #563): the gate
// workflow analyzes the PR's base, writes that report, and runs
// `gaze crap --baseline=<base report> --baseline-regressions=over-threshold`
// at the head, so the verdicts below are the gate's verdicts.

// gateScore builds a score with an explicit complexity and coverage so
// the CRAP value follows the real formula.
func gateScore(function string, complexity int, coverage float64) crap.Score {
	return crap.Score{
		Package:      "example.com/pkg",
		Function:     function,
		File:         "pkg/pkg.go",
		Line:         10,
		Complexity:   complexity,
		LineCoverage: coverage,
		CRAP:         crap.Formula(complexity, coverage),
	}
}

// gateReport builds a report whose summary CRAPload counts scores at
// or above the default CRAP threshold (15), as the real summary does.
func gateReport(scores ...crap.Score) *crap.Report {
	load := 0
	for _, s := range scores {
		if s.CRAP >= 15 {
			load++
		}
	}
	return &crap.Report{
		Scores:  scores,
		Summary: crap.Summary{TotalFunctions: len(scores), CRAPload: load, CRAPThreshold: 15},
	}
}

// runGate runs `gaze crap` the way the gate workflow does: an explicit
// base-report baseline and the over-threshold regression scope.
// maxCrapload stays 0 (unset) unless the caller passes one.
func runGate(t *testing.T, base, head *crap.Report, maxCrapload int) (string, string, error) {
	t.Helper()
	dir := t.TempDir()
	baselinePath := filepath.Join(dir, "base.json")
	writeBaselineFile(t, baselinePath, base)
	var stdout, stderr bytes.Buffer
	err := runCrap(crapParams{
		patterns:            []string{"./..."},
		format:              "json",
		opts:                crap.DefaultOptions(),
		moduleDir:           dir,
		baselinePath:        baselinePath,
		baselineRegressions: "over-threshold",
		maxCrapload:         maxCrapload,
		thresholdSet:        maxCrapload > 0,
		stdout:              &stdout,
		stderr:              &stderr,
		analyzeFunc: func([]string, string, crap.Options) (*crap.Report, error) {
			return head, nil
		},
	})
	return stdout.String(), stderr.String(), err
}

// Acceptance: a PR that adds an untested complex function fails.
func TestPRGate_NewUntestedComplexFunctionFails(t *testing.T) {
	base := gateReport(gateScore("Existing", 2, 100))
	head := gateReport(gateScore("Existing", 2, 100), gateScore("Added", 8, 0)) // CRAP 72
	_, stderr, err := runGate(t, base, head, 0)
	if err == nil {
		t.Fatal("gate passed, want a failure for a new untested complex function")
	}
	if !strings.Contains(err.Error(), "1 new-function violations") {
		t.Errorf("error = %q, want it to count one new-function violation", err)
	}
	if !strings.Contains(stderr, "baseline comparison: FAIL") {
		t.Errorf("stderr missing the FAIL line:\n%s", stderr)
	}
}

// Acceptance: a PR that makes an existing function worse fails, even
// with the repository total under its limit.
func TestPRGate_WorsenedFunctionFailsUnderRepoLimit(t *testing.T) {
	base := gateReport(gateScore("Parse", 6, 100), gateScore("Other", 1, 100)) // CRAP 6
	head := gateReport(gateScore("Parse", 6, 10), gateScore("Other", 1, 100))  // CRAP ~32
	_, _, err := runGate(t, base, head, 100)                                   // CRAPload 1, far under 100
	if err == nil {
		t.Fatal("gate passed, want a failure for a function made worse past the threshold")
	}
	if !strings.Contains(err.Error(), "1 regressions over threshold") {
		t.Errorf("error = %q, want it to name one regression over threshold", err)
	}
}

// Acceptance: an unrelated PR passes when the base is already over a
// whole-repository limit that is not set on the gate — including a PR
// that touches an already-bad function without making it worse.
func TestPRGate_UnrelatedPRPassesWhenBaseOverRepoLimit(t *testing.T) {
	bad := []crap.Score{gateScore("BadA", 10, 0), gateScore("BadB", 9, 0), gateScore("BadC", 12, 0)}
	base := gateReport(append(bad, gateScore("Small", 2, 100))...)
	// The PR adds a well-tested function, makes a small one a little
	// worse (still far under the threshold), and edits BadA without
	// changing its score.
	head := gateReport(append(bad, gateScore("Small", 3, 100), gateScore("Added", 2, 100))...)
	stdout, stderr, err := runGate(t, base, head, 0)
	if err != nil {
		t.Fatalf("gate failed for an unrelated PR: %v\nstderr:\n%s", err, stderr)
	}
	var out struct {
		Comparison crap.ComparisonSummary `json:"comparison"`
		Summary    crap.Summary           `json:"summary"`
	}
	if err := json.Unmarshal([]byte(stdout), &out); err != nil {
		t.Fatalf("parsing gate JSON: %v\n%s", err, stdout)
	}
	if !out.Comparison.Passed || out.Comparison.Regressions != 1 ||
		out.Comparison.RegressionViolations == nil || *out.Comparison.RegressionViolations != 0 {
		t.Errorf("comparison = %+v, want passed with 1 regression and 0 over threshold", out.Comparison)
	}
	if out.Summary.CRAPload != 3 {
		t.Errorf("CRAPload = %d, want 3 (the base's debt is still reported)", out.Summary.CRAPload)
	}
}

// A whole-repository limit set on the gate still applies after the
// change-judgment passes.
func TestPRGate_RepoLimitStillEnforcedWhenSet(t *testing.T) {
	bad := gateReport(gateScore("BadA", 10, 0), gateScore("BadB", 9, 0))
	_, _, err := runGate(t, bad, bad, 1)
	if err == nil || !strings.Contains(err.Error(), "CRAPload 2 exceeds maximum 1") {
		t.Errorf("err = %v, want the CRAPload limit failure", err)
	}
}

// The default scope is unchanged: any regression fails, so the PR gate
// has to opt in to the over-threshold rule.
func TestRunCrap_BaselineRegressionsDefaultFailsAnyRegression(t *testing.T) {
	dir := t.TempDir()
	baselinePath := filepath.Join(dir, "base.json")
	writeBaselineFile(t, baselinePath, gateReport(gateScore("Small", 2, 100)))
	var stdout, stderr bytes.Buffer
	err := runCrap(crapParams{
		patterns:     []string{"./..."},
		format:       "text",
		opts:         crap.DefaultOptions(),
		moduleDir:    dir,
		baselinePath: baselinePath,
		stdout:       &stdout,
		stderr:       &stderr,
		analyzeFunc: func([]string, string, crap.Options) (*crap.Report, error) {
			return gateReport(gateScore("Small", 3, 100)), nil
		},
	})
	if err == nil || !strings.Contains(err.Error(), "1 regressions, 0 new-function violations") {
		t.Errorf("err = %v, want the default scope to fail on the small regression", err)
	}
}

func TestRunCrap_BaselineRegressionsInvalidValue(t *testing.T) {
	called := false
	var stdout, stderr bytes.Buffer
	err := runCrap(crapParams{
		patterns:            []string{"./..."},
		format:              "text",
		opts:                crap.DefaultOptions(),
		moduleDir:           t.TempDir(),
		baselineRegressions: "changed",
		stdout:              &stdout,
		stderr:              &stderr,
		analyzeFunc: func([]string, string, crap.Options) (*crap.Report, error) {
			called = true
			return stubReport(), nil
		},
	})
	if err == nil || !strings.Contains(err.Error(), "--baseline-regressions") {
		t.Errorf("err = %v, want an error naming --baseline-regressions", err)
	}
	if called {
		t.Error("analysis ran before the flag was validated")
	}
}

func TestCrapCmd_BaselineRegressionsFlag(t *testing.T) {
	f := newCrapCmd().Flags().Lookup("baseline-regressions")
	if f == nil {
		t.Fatal("crap command has no --baseline-regressions flag")
	}
	if f.DefValue != "all" {
		t.Errorf("--baseline-regressions default = %q, want %q", f.DefValue, "all")
	}
}

// externalGateDir builds a fake-analyzer module dir whose .gaze.yaml
// lowers the gate thresholds to 20, so the fake analyzer's divide
// (complexity 5, 0% coverage, CRAP 30) is over them.
func externalGateDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module fake\ngo 1.25\n"), 0o644); err != nil {
		t.Fatalf("writing go.mod: %v", err)
	}
	cfg := "baseline:\n  new_function_threshold: 20\n  new_function_gaze_crap_threshold: 20\n"
	if err := os.WriteFile(filepath.Join(dir, ".gaze.yaml"), []byte(cfg), 0o644); err != nil {
		t.Fatalf("writing .gaze.yaml: %v", err)
	}
	return dir
}

// externalBase is a base report matching the fake analyzer's functions,
// with divide at the given CRAP.
func externalBase(divideCRAP float64) *crap.Report {
	mk := func(name string, line, complexity int, value float64) crap.Score {
		return crap.Score{Package: "math_utils", Function: name, File: "math_utils/ops.py",
			Line: line, Complexity: complexity, CRAP: value}
	}
	return &crap.Report{Scores: []crap.Score{
		mk("add", 1, 2, crap.Formula(2, 90)),
		mk("multiply", 10, 3, crap.Formula(3, 60)),
		mk("divide", 20, 5, divideCRAP),
	}}
}

func runExternalGate(t *testing.T, dir, baselinePath string) (string, error) {
	t.Helper()
	opts := crap.DefaultOptions()
	var stdout, stderr bytes.Buffer
	opts.Stderr = &stderr
	err := runCrap(crapParams{
		patterns:            []string{"./..."},
		format:              "json",
		opts:                opts,
		moduleDir:           dir,
		analyzerFlag:        fakeBinaryPath,
		baselinePath:        baselinePath,
		baselineRegressions: "over-threshold",
		stdout:              &stdout,
		stderr:              &stderr,
	})
	return stdout.String(), err
}

// The gate supports external analyzers: an explicit --baseline is
// compared on the external-analyzer path, by the same rule.
func TestPRGate_ExternalAnalyzerWorsenedFunctionFails(t *testing.T) {
	dir := externalGateDir(t)
	baselinePath := filepath.Join(dir, "base.json")
	writeBaselineFile(t, baselinePath, externalBase(10)) // divide 10 -> 30
	stdout, err := runExternalGate(t, dir, baselinePath)
	if err == nil {
		t.Fatalf("gate passed, want divide's regression past threshold 20 to fail\nstdout:\n%s", stdout)
	}
	if !strings.Contains(err.Error(), "1 regressions over threshold") {
		t.Errorf("error = %q, want one regression over threshold", err)
	}
	if !strings.Contains(stdout, `"regression_scope": "over-threshold"`) {
		t.Errorf("stdout is not the comparison JSON:\n%s", stdout)
	}
}

func TestPRGate_ExternalAnalyzerAlreadyBadUnchangedPasses(t *testing.T) {
	dir := externalGateDir(t)
	baselinePath := filepath.Join(dir, "base.json")
	writeBaselineFile(t, baselinePath, externalBase(30)) // divide already over 20, unchanged
	if stdout, err := runExternalGate(t, dir, baselinePath); err != nil {
		t.Fatalf("gate failed for an unchanged already-bad function: %v\nstdout:\n%s", err, stdout)
	}
}

// The external-analyzer path compares only an explicit --baseline: an
// auto-detectable .gaze/baseline.json it never read before stays
// ignored, so existing external-analyzer runs keep their exit codes.
func TestCrapWithExternalAnalyzer_DoesNotAutoDetectBaseline(t *testing.T) {
	dir := externalGateDir(t)
	writeDefaultBaseline(t, dir, externalBase(10))
	stdout, err := runExternalGate(t, dir, "")
	if err != nil {
		t.Fatalf("external run without --baseline failed: %v", err)
	}
	if strings.Contains(stdout, `"comparison"`) {
		t.Errorf("external run without --baseline compared against the auto-detected baseline:\n%s", stdout)
	}
}
