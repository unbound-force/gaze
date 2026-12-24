package main

// Hermetic integration tests for `gaze crap --analysis-root` (task 3.3,
// design D8; openspec/changes/analysis-root-argument). Each test runs the
// real runCrap production path from a scratch invocation directory
// (t.Chdir) with a complete Go module in a separate t.TempDir, using a
// hand-written coverage profile so the core contract never spawns a
// nested `go test` (TC-011 — these tests run unguarded in -short). The
// scenarios pin that every discovery step follows the resolved root —
// module-root narrowing, package resolution, coverage resolution,
// config discovery, auto-detected baseline resolution, and
// report-path relativization:
//
//   - AR-FR-002: package discovery follows the root; a root without a
//     module fails naming the root, distinguishable from a no-packages
//     warning.
//   - AR-FR-003: report paths are root-relative; no absolute root path
//     leaks into the output.
//   - AR-FR-004: config and the auto-detected baseline come from the
//     root, never from the invocation directory.
//   - AR-FR-005: the explicit --coverprofile path still resolves from
//     the invocation directory.
//   - AR-FR-001: a symlinked root produces the canonical report.
//   - Acceptance criterion 1: `--analysis-root <cwd-derived module
//     root>` output is byte-identical to the flag omitted.
//
// The seam-level behaviors (resolveAnalysisRoot table tests, the
// pre-flight error matrix with an injected analyzeFunc, the wiring
// assertions) live in analysis_root_test.go. One test below runs the
// production quality pipeline (SSA build) and is guarded by
// testing.Short per TC-011; the rest are fully hermetic.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/unbound-force/gaze/v2/internal/crap"
	"github.com/unbound-force/gaze/v2/internal/provider/goprovider"
)

// analysisRootWorkGo is the fixture module's primary source file.
// DoWork starts at line 4 with cyclomatic complexity 3 (for + if), so
// the profile block below and the complexity join have non-trivial
// input, and its fully-covered CRAP is exactly Formula(3, 100) = 3.
const analysisRootWorkGo = `package pkg

// DoWork sums the even numbers below n.
func DoWork(n int) int {
	total := 0
	for i := 0; i < n; i++ {
		if i%2 == 0 {
			total += i
		}
	}
	return total
}
`

// analysisRootLegacyGo holds a second exported function. The
// config-discovery test excludes it through the root's .gaze.yaml, and
// the coverage profile has no entry for it, so it scores 0% line
// coverage with GazeCRAP unavailable.
const analysisRootLegacyGo = `package pkg

// LegacyHelper returns twice the input.
func LegacyHelper(x int) int {
	return x * 2
}
`

// analysisRootWorkTestGo gives the fixture module one passing test
// that asserts DoWork's return value directly, so the guarded
// full-pipeline test maps the assertion and reports real contract
// coverage.
const analysisRootWorkTestGo = `package pkg

import "testing"

func TestDoWork(t *testing.T) {
	got := DoWork(5)
	if got != 6 {
		t.Fatalf("DoWork(5) = %d, want 6", got)
	}
}
`

// analysisRootCoverProfile is a hand-written coverage profile for the
// fixture module: one block spanning DoWork's body (lines 4-11 of
// pkg/work.go — column 25 is the opening brace), fully covered. The
// entry names the file by import path exactly the way
// `go test -coverprofile` emits it, so crap.ParseCoverProfile resolves
// it against the root's module path — without ever spawning a nested
// `go test` (TC-011).
const analysisRootCoverProfile = "mode: set\n" +
	"example.com/root/pkg/work.go:4.25,11.14 5 1\n"

// writeAnalysisRootModule creates the fixture module under a temp
// directory: go.mod, pkg/work.go, pkg/legacy.go, and pkg/work_test.go.
// It returns the module root directory.
func writeAnalysisRootModule(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"go.mod":           "module example.com/root\n\ngo 1.21\n",
		"pkg/work.go":      analysisRootWorkGo,
		"pkg/legacy.go":    analysisRootLegacyGo,
		"pkg/work_test.go": analysisRootWorkTestGo,
	}
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// writeAnalysisRootCoverProfile writes the hand-written coverage
// profile into dir under name and returns the written path.
func writeAnalysisRootCoverProfile(t *testing.T, dir, name string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(analysisRootCoverProfile), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// analysisRootStubProvider is a hermetic crap.ContractCoverageProvider.
// Build records the root directory it received — pinning that the
// resolved analysis root reaches the contract-coverage seam — and
// serves a fixed 100% contract coverage for the fixture's DoWork so
// GazeCRAP and quadrant scoring run with controlled data. It
// deliberately does not implement goprovider.DegradedDetailer, so
// goprovider.PrebuildContractCoverage passes it through untouched and
// crap.Analyze invokes Build exactly once. The production quality
// pipeline is exercised by the Short-guarded test below instead.
type analysisRootStubProvider struct {
	buildCalls int
	buildRoot  string
}

// Build implements crap.ContractCoverageProvider.
func (p *analysisRootStubProvider) Build(_ []string, rootDir string) (func(pkg, function string) (crap.ContractCoverageInfo, bool), []string, error) {
	p.buildCalls++
	p.buildRoot = rootDir
	return func(pkg, function string) (crap.ContractCoverageInfo, bool) {
		if pkg == "pkg" && function == "DoWork" {
			return crap.ContractCoverageInfo{Percentage: 100}, true
		}
		return crap.ContractCoverageInfo{}, false
	}, nil, nil
}

// Compile-time interface conformance check.
var _ crap.ContractCoverageProvider = (*analysisRootStubProvider)(nil)

// newAnalysisRootCrapParams wires crapParams the way newCrapCmd's RunE
// does — default options plus the Go complexity and line-coverage
// providers — with the hermetic swaps: captured stdout/stderr, a stub
// contract-coverage provider instead of the production quality
// pipeline, and the hand-written coverage profile (avoiding a nested
// `go test`). cwd seeds moduleDir the way the command layer seeds it
// from os.Getwd(). It returns the params, the stub (for Build-call
// assertions), and the stdout/stderr buffers.
func newAnalysisRootCrapParams(cwd, analysisRoot, profilePath string, rootSet bool) (crapParams, *analysisRootStubProvider, *bytes.Buffer, *bytes.Buffer) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	opts := crap.DefaultOptions()
	opts.CoverProfile = profilePath
	opts.Stderr = stderr
	opts.ComplexityProvider = goprovider.NewComplexityProvider()
	opts.LineCoverageProvider = goprovider.NewLineCoverageProvider(stderr)
	stub := &analysisRootStubProvider{}
	return crapParams{
		patterns:         []string{"./..."},
		format:           "json",
		opts:             opts,
		moduleDir:        cwd,
		analysisRoot:     analysisRoot,
		analysisRootSet:  rootSet,
		stdout:           stdout,
		stderr:           stderr,
		contractProvider: stub,
	}, stub, stdout, stderr
}

// findAnalysisRootScore returns the score for fn from rpt, failing the
// test when absent.
func findAnalysisRootScore(t *testing.T, rpt *crap.Report, fn string) *crap.Score {
	t.Helper()
	for i := range rpt.Scores {
		if rpt.Scores[i].Function == fn {
			return &rpt.Scores[i]
		}
	}
	t.Fatalf("expected a score for %s, got %d scores: %+v", fn, len(rpt.Scores), rpt.Scores)
	return nil
}

// TestRunCrap_AnalysisRootHermeticReportsRootModule pins AR-FR-002
// "package discovery follows the root", AR-FR-003 "paths do not leak
// the absolute root", and AR-FR-005 "the explicit --coverprofile path
// still resolves from the invocation directory" end to end: from a
// scratch working directory with no Go source, `--analysis-root <root>`
// makes the run analyze the module at <root> — its functions reported
// with root-relative paths — while the coverage profile is read from
// the invocation directory (relative "coverage.out"). The stub
// provider's recorded Build root pins that the resolved root reaches
// the contract-coverage seam.
func TestRunCrap_AnalysisRootHermeticReportsRootModule(t *testing.T) {
	root := writeAnalysisRootModule(t)
	wantRoot := canonicalOf(t, root)

	// The scratch invocation directory has no Go source and no config:
	// nothing here can satisfy the analysis, so any reported function
	// proves discovery followed the root.
	scratch := t.TempDir()
	t.Chdir(scratch)
	writeAnalysisRootCoverProfile(t, scratch, "coverage.out")

	params, stub, stdout, _ := newAnalysisRootCrapParams(scratch, root, "coverage.out", true)
	if err := runCrap(params); err != nil {
		t.Fatalf("runCrap returned error: %v", err)
	}

	var rpt crap.Report
	if err := json.Unmarshal(stdout.Bytes(), &rpt); err != nil {
		t.Fatalf("parsing JSON output: %v\noutput:\n%s", err, stdout.String())
	}
	if rpt.Summary.TotalFunctions != 2 {
		t.Errorf("TotalFunctions = %d, want 2 (DoWork, LegacyHelper); scores: %+v",
			rpt.Summary.TotalFunctions, rpt.Scores)
	}

	doWork := findAnalysisRootScore(t, &rpt, "DoWork")
	if doWork.File != "pkg/work.go" {
		t.Errorf("DoWork.File = %q, want root-relative %q", doWork.File, "pkg/work.go")
	}
	if doWork.Package != "pkg" {
		t.Errorf("DoWork.Package = %q, want %q", doWork.Package, "pkg")
	}
	if doWork.Line != 4 {
		t.Errorf("DoWork.Line = %d, want 4 (function declaration line)", doWork.Line)
	}
	if doWork.Complexity != 3 {
		t.Errorf("DoWork.Complexity = %d, want 3 (for + if)", doWork.Complexity)
	}
	if doWork.LineCoverage != 100.0 {
		t.Errorf("DoWork.LineCoverage = %g, want 100 (profile read from the invocation dir)", doWork.LineCoverage)
	}
	if doWork.CRAP != 3.0 {
		t.Errorf("DoWork.CRAP = %g, want 3 (complexity 3 at 100%% line coverage)", doWork.CRAP)
	}
	if doWork.GazeCRAP == nil || *doWork.GazeCRAP != 3.0 {
		t.Errorf("DoWork.GazeCRAP = %v, want 3 (stub contract coverage 100%%)", doWork.GazeCRAP)
	}
	if doWork.Quadrant == nil || *doWork.Quadrant != crap.Q1Safe {
		t.Errorf("DoWork.Quadrant = %v, want %s", doWork.Quadrant, crap.Q1Safe)
	}

	legacy := findAnalysisRootScore(t, &rpt, "LegacyHelper")
	if legacy.File != "pkg/legacy.go" {
		t.Errorf("LegacyHelper.File = %q, want root-relative %q", legacy.File, "pkg/legacy.go")
	}
	if legacy.LineCoverage != 0 {
		t.Errorf("LegacyHelper.LineCoverage = %g, want 0 (no profile entry)", legacy.LineCoverage)
	}
	if legacy.GazeCRAP != nil {
		t.Errorf("LegacyHelper.GazeCRAP = %v, want nil (no contract data from the stub)", legacy.GazeCRAP)
	}

	// AR-FR-003: no absolute root path may leak into the report —
	// neither the canonical form nor the raw t.TempDir spelling.
	if strings.Contains(stdout.String(), wantRoot) || strings.Contains(stdout.String(), root) {
		t.Errorf("report leaks the absolute root path %q", wantRoot)
	}

	// The resolved root reaches the contract-coverage seam, and Build
	// runs exactly once (prebuild passes non-DegradedDetailer providers
	// through untouched).
	if stub.buildCalls != 1 {
		t.Errorf("stub Build calls = %d, want 1", stub.buildCalls)
	}
	if stub.buildRoot != wantRoot {
		t.Errorf("stub Build root = %q, want the resolved root %q", stub.buildRoot, wantRoot)
	}
}

// TestRunCrap_AnalysisRootConfigDiscoveredAtRoot pins AR-FR-004
// "config is discovered at the root": the exclude list of the root's
// .gaze.yaml is applied to the report, while a .gaze.yaml sitting in
// the invocation directory is never consulted — its exclude list would
// drop every fixture function if it were. (The delta spec's scenario
// illustrates the requirement with a `crap_threshold` key; the
// flagging threshold on `gaze crap` is the --crap-threshold flag, not
// a config key, so this pin uses `exclude` — the config knob the crap
// command actually applies from .gaze.yaml — which exercises the same
// discovery contract: config loads start at the resolved root.)
func TestRunCrap_AnalysisRootConfigDiscoveredAtRoot(t *testing.T) {
	root := writeAnalysisRootModule(t)
	// Root config: exclude only the legacy file.
	if err := os.WriteFile(filepath.Join(root, ".gaze.yaml"),
		[]byte("exclude:\n  - pkg/legacy.go\n"), 0o644); err != nil {
		t.Fatalf("writing root .gaze.yaml: %v", err)
	}

	scratch := t.TempDir()
	t.Chdir(scratch)
	writeAnalysisRootCoverProfile(t, scratch, "coverage.out")
	// Poison config at the invocation dir: excludes every fixture
	// file. A run that consulted it would report zero functions.
	if err := os.WriteFile(filepath.Join(scratch, ".gaze.yaml"),
		[]byte("exclude:\n  - pkg/work.go\n  - pkg/legacy.go\n"), 0o644); err != nil {
		t.Fatalf("writing scratch .gaze.yaml: %v", err)
	}

	params, _, stdout, _ := newAnalysisRootCrapParams(scratch, root, "coverage.out", true)
	if err := runCrap(params); err != nil {
		t.Fatalf("runCrap returned error: %v", err)
	}

	var rpt crap.Report
	if err := json.Unmarshal(stdout.Bytes(), &rpt); err != nil {
		t.Fatalf("parsing JSON output: %v\noutput:\n%s", err, stdout.String())
	}
	// Root config applied (TotalFunctions 1); neither-config case
	// would report 2, scratch-config case 0 — the count discriminates
	// all three.
	if rpt.Summary.TotalFunctions != 1 {
		t.Errorf("TotalFunctions = %d, want 1 (root config excludes pkg/legacy.go); scores: %+v",
			rpt.Summary.TotalFunctions, rpt.Scores)
	}
	doWork := findAnalysisRootScore(t, &rpt, "DoWork")
	if doWork.File != "pkg/work.go" {
		t.Errorf("DoWork.File = %q, want %q", doWork.File, "pkg/work.go")
	}
	for _, s := range rpt.Scores {
		if s.Function == "LegacyHelper" {
			t.Error("LegacyHelper must be excluded by the root .gaze.yaml (AR-FR-004)")
		}
	}
}

// TestRunCrap_AnalysisRootAutoDetectedBaselineFromRoot pins AR-FR-004
// "the auto-detected baseline comes from the root": with
// .gaze/baseline.json at the root, no --baseline flag, and no .gaze/
// directory in the invocation dir, the run performs the baseline
// comparison against the root's file. The baseline keys DoWork by its
// root-relative path (pkg/work.go), so its "unchanged" classification
// also proves the current report's paths are root-relative — an
// absolute-path leak would miss the join and classify DoWork as new.
func TestRunCrap_AnalysisRootAutoDetectedBaselineFromRoot(t *testing.T) {
	root := writeAnalysisRootModule(t)

	// Baseline: DoWork at the exact score the current run produces
	// (complexity 3, 100% line coverage → CRAP 3.0), plus a function
	// that no longer exists so the comparison has a removed entry.
	baseline := &crap.Report{
		Scores: []crap.Score{
			{
				Package: "pkg", Function: "DoWork", File: "pkg/work.go",
				Line: 4, EndLine: 12, Complexity: 3,
				LineCoverage: 100.0, CRAP: 3.0,
			},
			{
				Package: "pkg", Function: "RetiredHelper", File: "pkg/retired.go",
				Line: 5, EndLine: 7, Complexity: 12,
				LineCoverage: 0, CRAP: 12.3,
			},
		},
	}
	baselineData, err := json.Marshal(baseline)
	if err != nil {
		t.Fatalf("marshaling baseline: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".gaze"), 0o755); err != nil {
		t.Fatalf("creating root .gaze dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, ".gaze", "baseline.json"), baselineData, 0o644); err != nil {
		t.Fatalf("writing root baseline: %v", err)
	}

	// The invocation dir has no .gaze/ directory (the scenario's
	// GIVEN): had baseline resolution started here, no comparison
	// would run and stdout would carry the plain report instead.
	scratch := t.TempDir()
	t.Chdir(scratch)
	writeAnalysisRootCoverProfile(t, scratch, "coverage.out")

	params, _, stdout, _ := newAnalysisRootCrapParams(scratch, root, "coverage.out", true)
	if err := runCrap(params); err != nil {
		t.Fatalf("runCrap returned error: %v", err)
	}

	// The comparison JSON envelope (not the plain report) proves the
	// root's baseline was loaded and used.
	var out struct {
		Scores []struct {
			Function     string   `json:"function"`
			File         string   `json:"file"`
			Status       string   `json:"status"`
			BaselineCRAP *float64 `json:"baseline_crap"`
		} `json:"scores"`
		NewFunctions []struct {
			Function string `json:"function"`
			File     string `json:"file"`
			Status   string `json:"status"`
		} `json:"new_functions"`
		RemovedFunctions []struct {
			Function string `json:"function"`
			Status   string `json:"status"`
		} `json:"removed_functions"`
		Comparison struct {
			Unchanged        int  `json:"unchanged"`
			NewFunctions     int  `json:"new_functions"`
			RemovedFunctions int  `json:"removed_functions"`
			Regressions      int  `json:"regressions"`
			NewViolations    int  `json:"new_violations"`
			Passed           bool `json:"passed"`
		} `json:"comparison"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
		t.Fatalf("parsing comparison JSON: %v\noutput:\n%s", err, stdout.String())
	}
	if !out.Comparison.Passed {
		t.Errorf("comparison passed = false, want true (regressions %d, new violations %d)",
			out.Comparison.Regressions, out.Comparison.NewViolations)
	}
	if out.Comparison.Unchanged != 1 || out.Comparison.NewFunctions != 1 || out.Comparison.RemovedFunctions != 1 {
		t.Errorf("comparison counts = unchanged %d, new %d, removed %d; want 1, 1, 1",
			out.Comparison.Unchanged, out.Comparison.NewFunctions, out.Comparison.RemovedFunctions)
	}
	// DoWork matched the baseline by its root-relative key and is
	// unchanged at the identical CRAP.
	if len(out.Scores) != 1 || out.Scores[0].Function != "DoWork" {
		t.Fatalf("scores = %+v, want exactly DoWork (matched the baseline)", out.Scores)
	}
	if out.Scores[0].Status != "unchanged" {
		t.Errorf("DoWork status = %q, want %q", out.Scores[0].Status, "unchanged")
	}
	if out.Scores[0].File != "pkg/work.go" {
		t.Errorf("DoWork file = %q, want root-relative %q", out.Scores[0].File, "pkg/work.go")
	}
	if out.Scores[0].BaselineCRAP == nil || *out.Scores[0].BaselineCRAP != 3.0 {
		t.Errorf("DoWork baseline_crap = %v, want 3", out.Scores[0].BaselineCRAP)
	}
	// LegacyHelper is new (CRAP 2 is below the new-function threshold,
	// so plain "new", not "new_violation")...
	if len(out.NewFunctions) != 1 || out.NewFunctions[0].Function != "LegacyHelper" {
		t.Errorf("new_functions = %+v, want exactly LegacyHelper", out.NewFunctions)
	} else if out.NewFunctions[0].Status != "new" {
		t.Errorf("LegacyHelper status = %q, want %q", out.NewFunctions[0].Status, "new")
	}
	// ...and RetiredHelper is removed.
	if len(out.RemovedFunctions) != 1 || out.RemovedFunctions[0].Function != "RetiredHelper" {
		t.Errorf("removed_functions = %+v, want exactly RetiredHelper", out.RemovedFunctions)
	} else if out.RemovedFunctions[0].Status != "removed" {
		t.Errorf("RetiredHelper status = %q, want %q", out.RemovedFunctions[0].Status, "removed")
	}
}

// TestRunCrap_AnalysisRootInvalidRootFailsBeforeAnalysis pins the
// AR-FR-001 fail-closed rule through the full production wiring (no
// analyzeFunc stub): a missing root fails before any analysis runs —
// nothing reaches stdout or stderr and the contract-coverage Build is
// never invoked. analysis_root_test.go pins the complete error matrix
// at the same seam; this test proves the ordering hermetically with
// the real provider stack behind it.
func TestRunCrap_AnalysisRootInvalidRootFailsBeforeAnalysis(t *testing.T) {
	scratch := t.TempDir()
	t.Chdir(scratch)

	missing := filepath.Join(scratch, "no-such-root")
	params, stub, stdout, stderr := newAnalysisRootCrapParams(scratch, missing, "", true)
	err := runCrap(params)
	if err == nil {
		t.Fatal("expected a pre-flight error for a missing --analysis-root, got nil")
	}
	if !strings.Contains(err.Error(), "--analysis-root") {
		t.Errorf("error must name the flag: %s", err)
	}
	if !strings.Contains(err.Error(), fmt.Sprintf("%q", missing)) {
		t.Errorf("error must embed the quoted offending value: %s", err)
	}
	if !strings.Contains(err.Error(), "no such file or directory") {
		t.Errorf("error must preserve the underlying os.Stat failure: %s", err)
	}
	if stub.buildCalls != 0 {
		t.Errorf("contract-coverage Build calls = %d, want 0 (no analysis may start)", stub.buildCalls)
	}
	if stdout.Len() != 0 {
		t.Errorf("nothing may reach stdout before the pre-flight failure, got %q", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Errorf("nothing may reach stderr before the pre-flight failure, got %q", stderr.String())
	}
}

// TestRunCrap_AnalysisRootModuleRootErrors pins the AR-FR-002
// no-module contract from the invocation directory: a go.mod-free root
// fails naming the resolved root — not the invocation directory — with
// the module-root error, while a module root with zero packages
// produces the no-functions warning instead. The two outcomes stay
// distinguishable, so an empty pattern match can never masquerade as a
// missing module.
func TestRunCrap_AnalysisRootModuleRootErrors(t *testing.T) {
	scratch := t.TempDir()

	t.Run("root without a module fails naming the root", func(t *testing.T) {
		root := t.TempDir() // readable, but no go.mod at the root or any parent
		t.Chdir(scratch)

		params, _, stdout, _ := newAnalysisRootCrapParams(scratch, root, "", true)
		err := runCrap(params)
		if err == nil {
			t.Fatal("expected an error for a go.mod-free analysis root")
		}
		wantRoot := canonicalOf(t, root)
		if want := fmt.Sprintf("no go.mod found in %q", wantRoot); !strings.Contains(err.Error(), want) {
			t.Errorf("error must name the resolved root %q: %s", wantRoot, err)
		}
		if !strings.Contains(err.Error(), "finding module root:") {
			t.Errorf("error must carry the module-root context: %s", err)
		}
		// Distinguishable from the no-packages outcome (AR-FR-002)...
		if strings.Contains(err.Error(), "no functions analyzed") {
			t.Errorf("the no-module-root error must stay distinguishable from a no-packages error: %s", err)
		}
		// ...and it names the root, not the invocation directory.
		if strings.Contains(err.Error(), scratch) {
			t.Errorf("error must name the root, not the invocation dir %q: %s", scratch, err)
		}
		if stdout.Len() != 0 {
			t.Errorf("nothing may reach stdout before the failure, got %q", stdout.String())
		}
	})

	t.Run("module root with zero packages warns instead", func(t *testing.T) {
		emptyRoot := t.TempDir()
		if err := os.WriteFile(filepath.Join(emptyRoot, "go.mod"),
			[]byte("module example.com/empty\n\ngo 1.21\n"), 0o644); err != nil {
			t.Fatalf("writing empty module go.mod: %v", err)
		}
		t.Chdir(scratch)
		// A profile with no blocks keeps the run hermetic: no nested
		// `go test`, and no entries to mis-resolve.
		if err := os.WriteFile(filepath.Join(scratch, "coverage.out"),
			[]byte("mode: set\n"), 0o644); err != nil {
			t.Fatalf("writing empty profile: %v", err)
		}

		params, _, stdout, stderr := newAnalysisRootCrapParams(scratch, emptyRoot, "coverage.out", true)
		err := runCrap(params)
		if err != nil {
			t.Fatalf("a module with zero packages is not a module-root error: %v", err)
		}
		if !strings.Contains(stderr.String(), "warning: no functions analyzed") {
			t.Errorf("expected the no-functions warning on stderr, got %q", stderr.String())
		}
		var rpt crap.Report
		if err := json.Unmarshal(stdout.Bytes(), &rpt); err != nil {
			t.Fatalf("parsing JSON output: %v\noutput:\n%s", err, stdout.String())
		}
		if rpt.Summary.TotalFunctions != 0 {
			t.Errorf("TotalFunctions = %d, want 0", rpt.Summary.TotalFunctions)
		}
	})
}

// TestRunCrap_AnalysisRootByteIdentity pins acceptance criterion 1 as
// an executable contract, plus the scratch-cwd and symlinked-root
// equivalences: four runs of the same analysis must produce identical
// stdout bytes —
//
//	A. from inside the module, flag omitted (today's behavior);
//	B. from inside the module, --analysis-root <module root> (the
//	   acceptance criterion: explicit root == omitted when the root is
//	   the cwd-derived module root);
//	C. from a scratch invocation dir, --analysis-root <module root>
//	   (the review-worktree form; report paths are root-relative in
//	   both, so the bytes match);
//	D. from the scratch dir, --analysis-root <symlink alias>
//	   (AR-FR-001: the canonicalized root produces the canonical
//	   report).
//
// The profile is passed as a relative path in every run, so AR-FR-005
// (explicit file-path flags resolve from the invocation directory)
// holds in all four forms.
func TestRunCrap_AnalysisRootByteIdentity(t *testing.T) {
	root := writeAnalysisRootModule(t)
	writeAnalysisRootCoverProfile(t, root, "coverage.out")

	scratch := t.TempDir()
	writeAnalysisRootCoverProfile(t, scratch, "coverage.out")
	alias := filepath.Join(scratch, "root-alias")
	if err := os.Symlink(root, alias); err != nil {
		t.Fatalf("creating root symlink: %v", err)
	}

	run := func(cwd, analysisRoot, profile string, set bool) string {
		t.Helper()
		t.Chdir(cwd)
		params, _, stdout, _ := newAnalysisRootCrapParams(cwd, analysisRoot, profile, set)
		if err := runCrap(params); err != nil {
			t.Fatalf("runCrap(cwd %q, root %q, set %v) returned error: %v",
				cwd, analysisRoot, set, err)
		}
		return stdout.String()
	}

	// A: today's behavior — flag omitted, run from inside the module,
	// profile resolved relative to the invocation dir.
	omitted := run(root, "", "coverage.out", false)
	if !strings.Contains(omitted, "DoWork") {
		t.Fatalf("test bug: reference run does not report DoWork:\n%s", omitted)
	}

	// B: acceptance criterion 1 — the explicit root equals the omitted
	// flag when it names the cwd-derived module root.
	explicit := run(root, root, "coverage.out", true)
	if explicit != omitted {
		t.Errorf("--analysis-root <cwd-derived module root> output differs from the flag omitted:\n"+
			"--- omitted ---\n%s\n--- explicit ---\n%s", omitted, explicit)
	}

	// C: the scratch-cwd form — the same report from outside the module.
	fromScratch := run(scratch, root, "coverage.out", true)
	if fromScratch != omitted {
		t.Errorf("scratch-cwd run output differs from the in-module run:\n"+
			"--- in-module ---\n%s\n--- scratch ---\n%s", omitted, fromScratch)
	}

	// D: AR-FR-001 — a symlinked root produces the canonical report.
	viaSymlink := run(scratch, alias, "coverage.out", true)
	if viaSymlink != omitted {
		t.Errorf("symlinked-root output differs from the direct-root run:\n"+
			"--- direct ---\n%s\n--- symlink ---\n%s", omitted, viaSymlink)
	}
}

// TestRunCrap_AnalysisRootFullPipelineFromScratchCwd pins AR-FR-002's
// full discovery list through the production quality pipeline: with
// the real GoContractCoverageProvider wired (stub dropped), a run from
// a scratch invocation dir analyzes the root module's side effects,
// classification, test mappings, and assertion coverage, so DoWork
// carries real contract coverage and a quadrant. Guarded by
// testing.Short because the pipeline builds SSA (TC-011; the
// goprovider-level dir contract is pinned unguarded in
// internal/provider/goprovider/analysis_root_test.go).
func TestRunCrap_AnalysisRootFullPipelineFromScratchCwd(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping: full quality pipeline (SSA build) in -short mode")
	}
	root := writeAnalysisRootModule(t)

	scratch := t.TempDir()
	t.Chdir(scratch)
	writeAnalysisRootCoverProfile(t, scratch, "coverage.out")

	params, _, stdout, stderr := newAnalysisRootCrapParams(scratch, root, "coverage.out", true)
	// Drop the stub: runCrap wires the production
	// GoContractCoverageProvider and PrebuildContractCoverage runs the
	// real quality pipeline in the root.
	params.contractProvider = nil

	if err := runCrap(params); err != nil {
		t.Fatalf("runCrap returned error: %v\nstderr:\n%s", err, stderr.String())
	}

	var rpt crap.Report
	if err := json.Unmarshal(stdout.Bytes(), &rpt); err != nil {
		t.Fatalf("parsing JSON output: %v\noutput:\n%s", err, stdout.String())
	}
	doWork := findAnalysisRootScore(t, &rpt, "DoWork")
	if doWork.File != "pkg/work.go" {
		t.Errorf("DoWork.File = %q, want root-relative %q", doWork.File, "pkg/work.go")
	}
	if doWork.ContractCoverage == nil || *doWork.ContractCoverage != 100.0 {
		t.Errorf("DoWork.ContractCoverage = %v, want 100 (TestDoWork asserts the return value directly)",
			doWork.ContractCoverage)
	}
	if doWork.GazeCRAP == nil {
		t.Error("DoWork.GazeCRAP is nil, want a real GazeCRAP score from the root's quality pipeline")
	}
	if doWork.Quadrant == nil {
		t.Error("DoWork.Quadrant is nil, want a quadrant classification")
	}
	if rpt.Summary.GazeCRAPload == nil {
		t.Error("Summary.GazeCRAPload is nil, want the pipeline's aggregate")
	}
}
