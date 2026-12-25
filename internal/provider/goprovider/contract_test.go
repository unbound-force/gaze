package goprovider

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/packages"

	"github.com/unbound-force/gaze/v2/internal/analysis"
	"github.com/unbound-force/gaze/v2/internal/config"
	"github.com/unbound-force/gaze/v2/internal/crap"
	"github.com/unbound-force/gaze/v2/internal/provider/mockprovider"
	"github.com/unbound-force/gaze/v2/internal/quality"
	"github.com/unbound-force/gaze/v2/internal/taxonomy"
)

// Spec 041 T024: per-package cause collection round trips. These tests
// complement the unit-level DI tests in contract_internal_test.go by
// pinning the cause thread end to end — an Assess whose SSA build
// failed flows its sanitized cause through the collection warning
// (spec 041 SC-002: package path AND cause on the same logical line),
// the index-aligned degraded entry, the production R4 Options-path
// handoff (crap.Options.SSADegradedDetails plus a provider whose Build
// reports the degraded package), and finally
// crap.Summary.SSADegradedDetails. This file is an internal test
// (package goprovider) because the injection seam, contractCoverageDeps,
// is deliberately unexported (openspec/crapload-di-coverage-pr1a).
// Importing crap and mockprovider here is legal: only package crap's
// internal test files would cycle (mockprovider -> crap), and those do
// not import goprovider.

// degradedAssessResult mirrors the values quality.Assess returns when
// its SSA build fails (spec 041 T017 capture shape): reports without
// target functions and a summary carrying the one-line sanitized cause.
// The cause is injected pre-sanitized because sanitization happens once
// at capture inside quality.Assess (contracts/cause-format.md) — pinned
// by quality's own tests.
func degradedAssessResult(pkgPath, cause string) ([]taxonomy.QualityReport, *taxonomy.PackageSummary, error) {
	return []taxonomy.QualityReport{{TestFunction: "TestDoWork"}},
		&taxonomy.PackageSummary{
			TotalTests:          1,
			SSADegraded:         true,
			SSADegradedPackages: []string{pkgPath},
			SSADegradedDetails:  []taxonomy.SSADegradedPackage{{Package: pkgPath, Cause: cause}},
		}, nil
}

// causeAnalyzeFixture builds crap.Analyze options with mock complexity
// and line-coverage providers returning one healthy score, mirroring
// degradedAnalysisFixture in internal/crap (package crap_test, not
// importable from this internal test). The fixture file exists only so
// isGeneratedFile classifies the mock entry's file as a real,
// non-generated source file.
func causeAnalyzeFixture(t *testing.T) (crap.Options, string) {
	t.Helper()
	dir := t.TempDir()
	file := filepath.Join(dir, "sample.go")
	src := "package sample\n\nfunc Foo() {}\n"
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatalf("writing fixture %s: %v", file, err)
	}
	opts := crap.DefaultOptions()
	opts.ComplexityProvider = &mockprovider.MockComplexityProvider{
		Results: []crap.FunctionComplexity{
			{Package: "pkg", Function: "Foo", File: file, Line: 3, Complexity: 1},
		},
	}
	opts.LineCoverageProvider = &mockprovider.MockLineCoverageProvider{
		Results: []crap.FuncCoverage{
			{File: file, FuncName: "Foo", StartLine: 3, EndLine: 3, Percentage: 100.0},
		},
	}
	opts.Stderr = io.Discard
	return opts, dir
}

// TestAnalyzePackageCoverage_Cause pins the spec-041 R4 cause-threading
// seam end to end (plan.md "Write -> read round trip"): an Assess whose
// SSA build failed — mirrored as quality.Assess's post-T017 degraded
// summary — surfaces its cause at every hop: the per-package collection
// warning (SC-002: package path and cause on the same logical line),
// the degraded entry analyzePackageCoverage returns, and, through the
// production Options-path handoff, crap.Summary.SSADegradedDetails —
// non-empty and verbatim.
func TestAnalyzePackageCoverage_Cause(t *testing.T) {
	const pkgPath = "example.com/proj/internal/foo"
	const cause = "ssa build failed: unsupported Go version"

	deps := successDeps()
	deps.assess = func(_ []taxonomy.AnalysisResult, _ *packages.Package, _ quality.Options) ([]taxonomy.QualityReport, *taxonomy.PackageSummary, error) {
		return degradedAssessResult(pkgPath, cause)
	}

	var stderr bytes.Buffer
	_, degradedPkg, detail := analyzePackageCoverage(pkgPath, ".", config.DefaultConfig(), &stderr, deps)

	// SC-002: the warning names the package AND carries the cause.
	wantWarning := "warning: SSA degraded for " + pkgPath + ": " + cause + ", contract coverage unavailable\n"
	if stderr.String() != wantWarning {
		t.Errorf("warning = %q, want %q", stderr.String(), wantWarning)
	}
	if degradedPkg != pkgPath {
		t.Errorf("degradedPkg = %q, want %q", degradedPkg, pkgPath)
	}
	if detail.Package != pkgPath || detail.Cause != cause {
		t.Errorf("degraded detail = %+v, want {Package: %q, Cause: %q}", detail, pkgPath, cause)
	}

	// Production R4 Options-path handoff — the shape both construction
	// sites install (cmd/gaze/main.go, internal/aireport/runner_steps.go):
	// the provider reports the degraded package via Build, Options
	// carries the collected detail.
	opts, dir := causeAnalyzeFixture(t)
	opts.ContractCoverageProvider = &PrebuiltContractCoverageProvider{
		DegradedPkgs: []string{degradedPkg},
	}
	opts.SSADegradedDetails = []taxonomy.SSADegradedPackage{detail}

	rpt, err := crap.Analyze([]string{"./..."}, dir, opts)
	if err != nil {
		t.Fatalf("crap.Analyze: %v", err)
	}
	if len(rpt.Summary.SSADegradedPackages) != 1 {
		t.Fatalf("Summary.SSADegradedPackages = %v, want exactly [%q]",
			rpt.Summary.SSADegradedPackages, degradedPkg)
	}
	if rpt.Summary.SSADegradedPackages[0] != degradedPkg {
		t.Errorf("Summary.SSADegradedPackages[0] = %q, want %q",
			rpt.Summary.SSADegradedPackages[0], degradedPkg)
	}
	if len(rpt.Summary.SSADegradedDetails) != 1 {
		t.Fatalf("Summary.SSADegradedDetails = %+v, want exactly one entry",
			rpt.Summary.SSADegradedDetails)
	}
	got := rpt.Summary.SSADegradedDetails[0]
	// Verbatim — and therefore non-empty (task T024 assertion).
	if got.Package != degradedPkg || got.Cause != cause {
		t.Errorf("Summary.SSADegradedDetails[0] = %+v, want {Package: %q, Cause: %q}",
			got, degradedPkg, cause)
	}
}

// TestBuildContractCoverageFuncImpl_PerPackageCauseCollection pins the
// multi-package collection loop (spec 041 R4): each degraded package
// contributes its own cause-bearing warning in loop order — per-package
// attribution, never a shared cause — while a healthy package emits
// nothing; the impl returns degradedPkgs and degradedDetails as an
// index-aligned pair. The injected Assess dispatches on the test
// package's PkgPath to degrade two of the three packages with distinct
// causes; the wrapper delegating to the real buildCoverageMap is the
// impl-level injection seam, because the impl constructs its own
// aiMapper-only contractCoverageDeps internally.
func TestBuildContractCoverageFuncImpl_PerPackageCauseCollection(t *testing.T) {
	const healthyPkg = "example.com/proj/internal/healthy"
	const alphaPkg = "example.com/proj/internal/alpha"
	const betaPkg = "example.com/proj/internal/beta"
	const alphaCause = "ssa build failed: unsupported Go version"
	const betaCause = "cannot type-check generics in beta.go"

	ccDeps := contractCoverageDeps{
		loadAndAnalyze: func(_ string, _ analysis.Options) ([]taxonomy.AnalysisResult, error) {
			return []taxonomy.AnalysisResult{syntheticResult()}, nil
		},
		classifyResults: func(results []taxonomy.AnalysisResult, _ string, _ string, _ *config.GazeConfig) []taxonomy.AnalysisResult {
			return results
		},
		loadTestPkg: func(_ string, pkgPath string) (*packages.Package, error) {
			return &packages.Package{PkgPath: pkgPath}, nil
		},
		assess: func(_ []taxonomy.AnalysisResult, testPkg *packages.Package, _ quality.Options) ([]taxonomy.QualityReport, *taxonomy.PackageSummary, error) {
			switch testPkg.PkgPath {
			case alphaPkg:
				return degradedAssessResult(alphaPkg, alphaCause)
			case betaPkg:
				return degradedAssessResult(betaPkg, betaCause)
			}
			return []taxonomy.QualityReport{{
				TestFunction: "TestDoWork",
				TargetFunction: taxonomy.FunctionTarget{
					Package:  healthyPkg,
					Function: "DoWork",
				},
				ContractCoverage: taxonomy.ContractCoverage{Percentage: 75.0},
			}}, &taxonomy.PackageSummary{TotalTests: 1}, nil
		},
	}

	deps := buildContractCoverageFuncDeps{
		resolvePackagePaths: func(_ []string, _ string, _ io.Writer) ([]string, error) {
			return []string{healthyPkg, alphaPkg, betaPkg}, nil
		},
		loadConfig: func(_ string, _ io.Writer) *config.GazeConfig {
			return config.DefaultConfig()
		},
		buildEffectsSetFn: func(_ []string, _ string, _ func(string, analysis.Options) ([]taxonomy.AnalysisResult, error)) map[string]bool {
			return map[string]bool{"healthy:DoWork": true}
		},
		buildCoverageMapFn: func(pkgPaths []string, moduleDir string, gazeConfig *config.GazeConfig, w io.Writer, _ ...contractCoverageDeps) (map[string]crap.ContractCoverageInfo, []string, []taxonomy.SSADegradedPackage) {
			return buildCoverageMap(pkgPaths, moduleDir, gazeConfig, w, ccDeps)
		},
	}

	var stderr bytes.Buffer
	ccFunc, degradedPkgs, degradedDetails, allDegraded := buildContractCoverageFuncImpl([]string{"./..."}, ".", "", &stderr, deps)

	// Spec 041 T025: two of three attempted packages degraded — the
	// healthy package keeps the flag false.
	if allDegraded {
		t.Error("allDegraded = true, want false when one of three attempted packages stayed healthy")
	}

	// SC-002 per-package attribution, in loop order: the healthy package
	// emits nothing; each degraded package warns with its own cause.
	wantStderr := "warning: SSA degraded for " + alphaPkg + ": " + alphaCause + ", contract coverage unavailable\n" +
		"warning: SSA degraded for " + betaPkg + ": " + betaCause + ", contract coverage unavailable\n" +
		"quality pipeline complete: 1 functions with coverage\n"
	if stderr.String() != wantStderr {
		t.Errorf("stderr = %q, want %q", stderr.String(), wantStderr)
	}

	if ccFunc == nil {
		t.Fatal("ccFunc = nil, want non-nil (healthy coverage data present)")
	}
	if _, ok := ccFunc("healthy", "DoWork"); !ok {
		t.Error("ccFunc(healthy, DoWork) lookup = false, want true")
	}

	wantDetails := []taxonomy.SSADegradedPackage{
		{Package: alphaPkg, Cause: alphaCause},
		{Package: betaPkg, Cause: betaCause},
	}
	if len(degradedPkgs) != len(wantDetails) {
		t.Fatalf("degradedPkgs = %v, want %v", degradedPkgs, wantDetails)
	}
	if len(degradedDetails) != len(wantDetails) {
		t.Fatalf("degradedDetails = %+v, want %+v", degradedDetails, wantDetails)
	}
	for i, want := range wantDetails {
		if degradedPkgs[i] != want.Package {
			t.Errorf("degradedPkgs[%d] = %q, want %q", i, degradedPkgs[i], want.Package)
		}
		if degradedDetails[i] != want {
			t.Errorf("degradedDetails[%d] = %+v, want %+v", i, degradedDetails[i], want)
		}
	}
}

// TestBuildContractCoverageFuncImpl_AllDegradedDerivation pins the spec
// 041 T025 formula at the derivation site:
// allDegraded = len(degradedPkgs) > 0 && len(degradedPkgs) == len(pkgPaths).
// The injected deps let each case pair an attempted-package count with a
// degraded count without running the real pipeline. Cases mirror the
// contracts/all-degraded.md truth table: all-degraded is true only when
// at least one package degraded AND the degraded count equals the
// attempted count; resolve failure and an empty attempted set keep the
// flag false (the count is unknown or zero).
func TestBuildContractCoverageFuncImpl_AllDegradedDerivation(t *testing.T) {
	const (
		pkgA = "example.com/proj/internal/a"
		pkgB = "example.com/proj/internal/b"
	)
	coverageWith := func(degraded []string, details []taxonomy.SSADegradedPackage) func([]string, string, *config.GazeConfig, io.Writer, ...contractCoverageDeps) (map[string]crap.ContractCoverageInfo, []string, []taxonomy.SSADegradedPackage) {
		return func(_ []string, _ string, _ *config.GazeConfig, _ io.Writer, _ ...contractCoverageDeps) (map[string]crap.ContractCoverageInfo, []string, []taxonomy.SSADegradedPackage) {
			return map[string]crap.ContractCoverageInfo{"pkg:DoWork": {Percentage: 75.0}}, degraded, details
		}
	}

	tests := []struct {
		name         string
		resolvePkgs  []string
		resolveErr   error
		degradedPkgs []string
		wantAll      bool
	}{
		{
			name:         "all two packages degraded",
			resolvePkgs:  []string{pkgA, pkgB},
			degradedPkgs: []string{pkgA, pkgB},
			wantAll:      true,
		},
		{
			name:         "single package degraded of one attempted",
			resolvePkgs:  []string{pkgA},
			degradedPkgs: []string{pkgA},
			wantAll:      true,
		},
		{
			name:         "subset degraded",
			resolvePkgs:  []string{pkgA, pkgB},
			degradedPkgs: []string{pkgA},
			wantAll:      false,
		},
		{
			name:         "none degraded",
			resolvePkgs:  []string{pkgA, pkgB},
			degradedPkgs: nil,
			wantAll:      false,
		},
		{
			name:        "resolve failed",
			resolvePkgs: nil,
			resolveErr:  errors.New("resolve failed"),
			wantAll:     false,
		},
		{
			name:        "empty package list",
			resolvePkgs: []string{},
			wantAll:     false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var details []taxonomy.SSADegradedPackage
			for _, pkg := range tt.degradedPkgs {
				details = append(details, taxonomy.SSADegradedPackage{Package: pkg, Cause: "ssa build failed: probe"})
			}
			deps := buildContractCoverageFuncDeps{
				resolvePackagePaths: func(_ []string, _ string, _ io.Writer) ([]string, error) {
					return tt.resolvePkgs, tt.resolveErr
				},
				loadConfig: func(_ string, _ io.Writer) *config.GazeConfig {
					return config.DefaultConfig()
				},
				buildEffectsSetFn: func(_ []string, _ string, _ func(string, analysis.Options) ([]taxonomy.AnalysisResult, error)) map[string]bool {
					return map[string]bool{"pkg:DoWork": true}
				},
				buildCoverageMapFn: coverageWith(tt.degradedPkgs, details),
			}
			var stderr bytes.Buffer
			_, _, _, gotAll := buildContractCoverageFuncImpl(
				[]string{"./..."}, ".", "", &stderr, deps,
			)
			if gotAll != tt.wantAll {
				t.Errorf("allDegraded = %t, want %t (attempted=%d degraded=%d)",
					gotAll, tt.wantAll, len(tt.resolvePkgs), len(tt.degradedPkgs))
			}
		})
	}
}
