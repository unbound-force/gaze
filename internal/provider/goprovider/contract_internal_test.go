package goprovider

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"

	"github.com/unbound-force/gaze/v2/internal/analysis"
	"github.com/unbound-force/gaze/v2/internal/config"
	"github.com/unbound-force/gaze/v2/internal/crap"
	"github.com/unbound-force/gaze/v2/internal/quality"
	"github.com/unbound-force/gaze/v2/internal/taxonomy"
)

// ---------------------------------------------------------------------------
// extractShortPkgName tests
// ---------------------------------------------------------------------------

func TestExtractShortPkgName_WithSlash(t *testing.T) {
	got := extractShortPkgName("github.com/unbound-force/gaze/v2/internal/crap")
	if got != "crap" {
		t.Errorf("extractShortPkgName(...crap) = %q, want %q", got, "crap")
	}
}

func TestExtractShortPkgName_NoSlash(t *testing.T) {
	got := extractShortPkgName("main")
	if got != "main" {
		t.Errorf("extractShortPkgName(main) = %q, want %q", got, "main")
	}
}

func TestExtractShortPkgName_TrailingSlash(t *testing.T) {
	got := extractShortPkgName("github.com/user/repo/")
	if got != "" {
		t.Errorf("extractShortPkgName(.../repo/) = %q, want %q (empty)", got, "")
	}
}

func TestExtractShortPkgName_Empty(t *testing.T) {
	got := extractShortPkgName("")
	if got != "" {
		t.Errorf("extractShortPkgName('') = %q, want %q", got, "")
	}
}

// ---------------------------------------------------------------------------
// analyzePackageCoverage tests
// ---------------------------------------------------------------------------

func TestAnalyzePackageCoverage_ValidPackage(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping: loads real packages via analysis pipeline")
	}
	gazeConfig := config.DefaultConfig()
	var stderr bytes.Buffer
	reports, _, _ := analyzePackageCoverage(
		"github.com/unbound-force/gaze/v2/internal/quality/testdata/src/welltested",
		".",
		gazeConfig,
		&stderr,
	)
	if len(reports) == 0 {
		t.Error("expected non-nil quality reports for well-tested package")
	}
}

func TestAnalyzePackageCoverage_InvalidPackage(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping: invokes go/packages.Load via analysis.LoadAndAnalyze")
	}
	gazeConfig := config.DefaultConfig()
	var stderr bytes.Buffer
	reports, _, _ := analyzePackageCoverage(
		"github.com/nonexistent/does/not/exist",
		".",
		gazeConfig,
		&stderr,
	)
	if reports != nil {
		t.Error("expected nil reports for non-existent package")
	}
}

// ---------------------------------------------------------------------------
// BuildContractCoverageFunc tests
// ---------------------------------------------------------------------------

func TestBuildContractCoverageFunc_InvalidPattern(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping: invokes go/packages.Load via resolvePackagePaths")
	}
	var buf bytes.Buffer
	fn, _, _, allDegraded := BuildContractCoverageFunc(
		[]string{"github.com/nonexistent/package/does/not/exist"},
		t.TempDir(),
		"",
		&buf,
	)
	if allDegraded {
		t.Error("allDegraded = true, want false when package resolution fails (attempted count unknown)")
	}
	if fn != nil {
		_, ok := fn("nonexistent", "Foo")
		if ok {
			t.Error("expected ok=false for unknown pkg:func key")
		}
	}
}

func TestBuildContractCoverageFunc_WelltestedPackage(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping: runs quality pipeline (package loading)")
	}

	pattern := "github.com/unbound-force/gaze/v2/internal/quality/testdata/src/welltested"

	var buf bytes.Buffer
	fn, _, _, allDegraded := BuildContractCoverageFunc([]string{pattern}, ".", "", &buf)

	if allDegraded {
		t.Error("allDegraded = true, want false for a healthy well-tested package")
	}
	if fn == nil {
		t.Fatal("BuildContractCoverageFunc returned nil; expected non-nil closure for well-tested package")
	}

	info, ok := fn("welltested", "Add")
	t.Logf("welltested:Add contract coverage: %.1f%% (found=%v, reason=%q)", info.Percentage, ok, info.Reason)
	if !ok {
		t.Fatal("expected ok=true for welltested:Add, got ok=false")
	}
	if info.Percentage <= 0 {
		t.Errorf("expected pct > 0 for welltested:Add (well-tested fixture should have non-zero coverage), got %.1f", info.Percentage)
	}
}

// TestGoContractCoverageProvider_Build pins the provider handoff: Build
// records the cause-bearing degraded details on SSADegradedDetails
// because the crap.ContractCoverageProvider interface signature cannot
// carry them (spec 041, R4), resets the field to nil on a healthy
// build, and stashes the T025 all-degraded derivation on
// SSAAllDegraded. Empty patterns resolve to an empty package list
// without invoking go/packages.Load, so this exercises Build without
// running the quality pipeline.
func TestGoContractCoverageProvider_Build(t *testing.T) {
	var stderr bytes.Buffer
	p := NewContractCoverageProvider(&stderr)
	ccFunc, degradedPkgs, err := p.Build([]string{}, ".")
	if err != nil {
		t.Fatalf("Build() error = %v, want nil", err)
	}
	if ccFunc != nil {
		t.Error("Build() ccFunc is non-nil, want nil for empty patterns")
	}
	if len(degradedPkgs) != 0 {
		t.Errorf("Build() degradedPkgs = %v, want empty", degradedPkgs)
	}
	if p.SSADegradedDetails != nil {
		t.Errorf("SSADegradedDetails = %+v, want nil on healthy build", p.SSADegradedDetails)
	}
	if p.SSAAllDegraded {
		t.Error("SSAAllDegraded = true, want false on empty-pattern build (attempted count unknown)")
	}

	// Nil Stderr takes the io.Discard branch and still builds cleanly.
	p2 := NewContractCoverageProvider(nil)
	if _, _, err := p2.Build([]string{}, "."); err != nil {
		t.Errorf("Build() with nil Stderr error = %v, want nil", err)
	}
}

// ---------------------------------------------------------------------------
// analyzePackageCoverage DI tests (Task 1.2)
// ---------------------------------------------------------------------------

// syntheticResult returns a minimal AnalysisResult for DI tests.
func syntheticResult() taxonomy.AnalysisResult {
	return taxonomy.AnalysisResult{
		Target: taxonomy.FunctionTarget{
			Package:  "example.com/pkg",
			Function: "DoWork",
		},
		SideEffects: []taxonomy.SideEffect{
			{
				ID:   "se-abc12345",
				Type: taxonomy.ReturnValue,
				Tier: taxonomy.TierP0,
			},
		},
	}
}

// successDeps returns a contractCoverageDeps that simulates a
// successful 4-step pipeline with synthetic data.
func successDeps() contractCoverageDeps {
	return contractCoverageDeps{
		loadAndAnalyze: func(_ string, _ analysis.Options) ([]taxonomy.AnalysisResult, error) {
			return []taxonomy.AnalysisResult{syntheticResult()}, nil
		},
		classifyResults: func(results []taxonomy.AnalysisResult, _ string, _ string, _ *config.GazeConfig) []taxonomy.AnalysisResult {
			return results
		},
		loadTestPkg: func(_, _ string) (*packages.Package, error) {
			return &packages.Package{Name: "test"}, nil
		},
		assess: func(_ []taxonomy.AnalysisResult, _ *packages.Package, _ quality.Options) ([]taxonomy.QualityReport, *taxonomy.PackageSummary, error) {
			return []taxonomy.QualityReport{
				{
					TestFunction: "TestDoWork",
					TargetFunction: taxonomy.FunctionTarget{
						Package:  "example.com/pkg",
						Function: "DoWork",
					},
					ContractCoverage: taxonomy.ContractCoverage{
						Percentage: 75.0,
					},
				},
			}, &taxonomy.PackageSummary{TotalTests: 1}, nil
		},
	}
}

func TestAnalyzePackageCoverage_DI_Success(t *testing.T) {
	var stderr bytes.Buffer
	reports, degradedPkg, detail := analyzePackageCoverage(
		"example.com/pkg", ".", config.DefaultConfig(), &stderr,
		successDeps(),
	)
	if len(reports) == 0 {
		t.Fatal("expected non-empty reports for successful pipeline")
	}
	if reports[0].ContractCoverage.Percentage != 75.0 {
		t.Errorf("expected 75.0%% coverage, got %.1f%%", reports[0].ContractCoverage.Percentage)
	}
	if degradedPkg != "" {
		t.Errorf("expected empty degradedPkg, got %q", degradedPkg)
	}
	// Healthy path: no degraded detail, no warning bytes.
	if detail != (taxonomy.SSADegradedPackage{}) {
		t.Errorf("expected zero degraded detail on healthy path, got %+v", detail)
	}
	if stderr.Len() != 0 {
		t.Errorf("expected no warning on healthy path, got %q", stderr.String())
	}
}

func TestAnalyzePackageCoverage_DI_AnalysisError(t *testing.T) {
	deps := successDeps()
	deps.loadAndAnalyze = func(_ string, _ analysis.Options) ([]taxonomy.AnalysisResult, error) {
		return nil, errors.New("analysis failed")
	}
	var stderr bytes.Buffer
	reports, degradedPkg, detail := analyzePackageCoverage(
		"example.com/pkg", ".", config.DefaultConfig(), &stderr, deps,
	)
	if reports != nil {
		t.Errorf("expected nil reports on analysis error, got %d reports", len(reports))
	}
	if degradedPkg != "" {
		t.Errorf("expected empty degradedPkg, got %q", degradedPkg)
	}
	// Load failure is not SSA degradation (data-model §5): the error path
	// bypasses the degraded-details channel entirely.
	if detail != (taxonomy.SSADegradedPackage{}) {
		t.Errorf("expected zero degraded detail on analysis error, got %+v", detail)
	}
}

func TestAnalyzePackageCoverage_DI_EmptyResults(t *testing.T) {
	deps := successDeps()
	deps.loadAndAnalyze = func(_ string, _ analysis.Options) ([]taxonomy.AnalysisResult, error) {
		return []taxonomy.AnalysisResult{}, nil
	}
	var stderr bytes.Buffer
	reports, degradedPkg, _ := analyzePackageCoverage(
		"example.com/pkg", ".", config.DefaultConfig(), &stderr, deps,
	)
	if reports != nil {
		t.Errorf("expected nil reports on empty results, got %d reports", len(reports))
	}
	if degradedPkg != "" {
		t.Errorf("expected empty degradedPkg, got %q", degradedPkg)
	}
}

func TestAnalyzePackageCoverage_DI_ClassifyNil(t *testing.T) {
	deps := successDeps()
	deps.classifyResults = func(_ []taxonomy.AnalysisResult, _ string, _ string, _ *config.GazeConfig) []taxonomy.AnalysisResult {
		return nil
	}
	var stderr bytes.Buffer
	reports, degradedPkg, _ := analyzePackageCoverage(
		"example.com/pkg", ".", config.DefaultConfig(), &stderr, deps,
	)
	if reports != nil {
		t.Errorf("expected nil reports when classify returns nil, got %d reports", len(reports))
	}
	if degradedPkg != "" {
		t.Errorf("expected empty degradedPkg, got %q", degradedPkg)
	}
}

func TestAnalyzePackageCoverage_DI_LoadTestError(t *testing.T) {
	deps := successDeps()
	deps.loadTestPkg = func(_, _ string) (*packages.Package, error) {
		return nil, errors.New("no test files")
	}
	var stderr bytes.Buffer
	reports, degradedPkg, detail := analyzePackageCoverage(
		"example.com/pkg", ".", config.DefaultConfig(), &stderr, deps,
	)
	if reports != nil {
		t.Errorf("expected nil reports on loadTestPkg error, got %d reports", len(reports))
	}
	if degradedPkg != "" {
		t.Errorf("expected empty degradedPkg, got %q", degradedPkg)
	}
	// Load failure is not SSA degradation (data-model §5): the error path
	// bypasses the degraded-details channel entirely.
	if detail != (taxonomy.SSADegradedPackage{}) {
		t.Errorf("expected zero degraded detail on loadTestPkg error, got %+v", detail)
	}
}

func TestAnalyzePackageCoverage_DI_AssessError(t *testing.T) {
	deps := successDeps()
	deps.assess = func(_ []taxonomy.AnalysisResult, _ *packages.Package, _ quality.Options) ([]taxonomy.QualityReport, *taxonomy.PackageSummary, error) {
		return nil, nil, errors.New("assess failed")
	}
	var stderr bytes.Buffer
	reports, degradedPkg, _ := analyzePackageCoverage(
		"example.com/pkg", ".", config.DefaultConfig(), &stderr, deps,
	)
	if reports != nil {
		t.Errorf("expected nil reports on assess error, got %d reports", len(reports))
	}
	if degradedPkg != "" {
		t.Errorf("expected empty degradedPkg, got %q", degradedPkg)
	}
}

func TestAnalyzePackageCoverage_DI_SSADegraded(t *testing.T) {
	deps := successDeps()
	deps.assess = func(_ []taxonomy.AnalysisResult, _ *packages.Package, _ quality.Options) ([]taxonomy.QualityReport, *taxonomy.PackageSummary, error) {
		reports := []taxonomy.QualityReport{
			{
				TestFunction: "TestDoWork",
				TargetFunction: taxonomy.FunctionTarget{
					Package:  "example.com/pkg",
					Function: "DoWork",
				},
			},
		}
		summary := &taxonomy.PackageSummary{
			TotalTests:  1,
			SSADegraded: true,
			SSADegradedDetails: []taxonomy.SSADegradedPackage{{
				Package: "example.com/pkg",
				Cause:   "ssa build failed: unsupported Go version",
			}},
		}
		return reports, summary, nil
	}
	var stderr bytes.Buffer
	reports, degradedPkg, detail := analyzePackageCoverage(
		"example.com/pkg", ".", config.DefaultConfig(), &stderr, deps,
	)
	if len(reports) == 0 {
		t.Fatal("expected non-empty reports when SSA is degraded")
	}
	if degradedPkg != "example.com/pkg" {
		t.Errorf("expected degradedPkg = %q, got %q", "example.com/pkg", degradedPkg)
	}
	// The degraded entry carries the sanitized cause read from the
	// summary (T017 capture; not re-sanitized here).
	wantDetail := taxonomy.SSADegradedPackage{
		Package: "example.com/pkg",
		Cause:   "ssa build failed: unsupported Go version",
	}
	if detail != wantDetail {
		t.Errorf("degraded detail = %+v, want %+v", detail, wantDetail)
	}
	// The warning carries the cause (contracts/cause-format.md): exact
	// bytes — ": <cause>" segment, comma retained after the cause,
	// "contract coverage unavailable" retained.
	wantWarning := "warning: SSA degraded for example.com/pkg: ssa build failed: unsupported Go version, contract coverage unavailable\n"
	if stderr.String() != wantWarning {
		t.Errorf("stderr = %q, want %q", stderr.String(), wantWarning)
	}
}

// TestAnalyzePackageCoverage_DI_SSADegradedWithoutCause pins the
// defensive fallback when a degraded summary carries no sanitized
// cause (contracts/cause-format.md rule 5): the entry and the warning
// use "unknown" instead of panicking on the missing details entry.
func TestAnalyzePackageCoverage_DI_SSADegradedWithoutCause(t *testing.T) {
	deps := successDeps()
	deps.assess = func(_ []taxonomy.AnalysisResult, _ *packages.Package, _ quality.Options) ([]taxonomy.QualityReport, *taxonomy.PackageSummary, error) {
		summary := &taxonomy.PackageSummary{
			TotalTests:  1,
			SSADegraded: true,
		}
		return nil, summary, nil
	}
	var stderr bytes.Buffer
	_, degradedPkg, detail := analyzePackageCoverage(
		"example.com/pkg", ".", config.DefaultConfig(), &stderr, deps,
	)
	if degradedPkg != "example.com/pkg" {
		t.Errorf("expected degradedPkg = %q, got %q", "example.com/pkg", degradedPkg)
	}
	wantDetail := taxonomy.SSADegradedPackage{Package: "example.com/pkg", Cause: "unknown"}
	if detail != wantDetail {
		t.Errorf("degraded detail = %+v, want %+v", detail, wantDetail)
	}
	wantWarning := "warning: SSA degraded for example.com/pkg: unknown, contract coverage unavailable\n"
	if stderr.String() != wantWarning {
		t.Errorf("stderr = %q, want %q", stderr.String(), wantWarning)
	}
}

// TestAnalyzePackageCoverage_DI_LoadFailureWarnsSanitizedCauseNotDegraded
// pins the load-error clause of the R4 Options path (FR-005): a
// packages.Load failure (steps 1 and 3) emits a cause-bearing warning
// sanitized via quality.SanitizeCause, while the package stays OUT of
// the degraded list — load failure is not SSA degradation
// (data-model.md §5).
func TestAnalyzePackageCoverage_DI_LoadFailureWarnsSanitizedCauseNotDegraded(t *testing.T) {
	tests := []struct {
		name        string
		mutate      func(*contractCoverageDeps)
		rawErr      error
		wantWarning string
	}{
		{
			name: "analyze load failure sanitizes cause",
			mutate: func(d *contractCoverageDeps) {
				d.loadAndAnalyze = func(_ string, _ analysis.Options) ([]taxonomy.AnalysisResult, error) {
					return nil, fmt.Errorf("load /tmp/secret-build/cache/pkg.go: failed\nstack trace line 2")
				}
			},
			wantWarning: "warning: package example.com/pkg could not be analyzed: load <path>: failed, contract coverage unavailable\n",
		},
		{
			name: "test package load failure sanitizes cause",
			mutate: func(d *contractCoverageDeps) {
				d.loadTestPkg = func(_, _ string) (*packages.Package, error) {
					return nil, fmt.Errorf("boom\x1b[31m /var/folders/x/y.go\nsecond line")
				}
			},
			wantWarning: "warning: test package example.com/pkg could not be loaded: boom <path>, contract coverage unavailable\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			deps := successDeps()
			tt.mutate(&deps)
			var stderr bytes.Buffer
			reports, degradedPkg, detail := analyzePackageCoverage(
				"example.com/pkg", ".", config.DefaultConfig(), &stderr, deps,
			)
			if reports != nil {
				t.Errorf("expected nil reports on load failure, got %d", len(reports))
			}
			if degradedPkg != "" {
				t.Errorf("load failure must not mark the package degraded, got %q", degradedPkg)
			}
			if detail != (taxonomy.SSADegradedPackage{}) {
				t.Errorf("load failure must not produce a degraded detail, got %+v", detail)
			}
			if stderr.String() != tt.wantWarning {
				t.Errorf("stderr = %q, want %q", stderr.String(), tt.wantWarning)
			}
		})
	}
	// Nil stderr must not panic on the warning path.
	deps := successDeps()
	deps.loadTestPkg = func(_, _ string) (*packages.Package, error) {
		return nil, fmt.Errorf("boom")
	}
	analyzePackageCoverage("example.com/pkg", ".", config.DefaultConfig(), nil, deps)
}

// TestDegradedDetail_Table pins the degradedDetail contract: the entry
// always carries pkgPath (index alignment with the degraded package
// list) and the cause captured by quality.Assess, with the rule-5
// "unknown" fallback when the degraded summary carries no cause.
func TestDegradedDetail_Table(t *testing.T) {
	tests := []struct {
		name    string
		pkgPath string
		summary *taxonomy.PackageSummary
		want    taxonomy.SSADegradedPackage
	}{
		{
			name:    "carries captured cause",
			pkgPath: "example.com/pkg",
			summary: &taxonomy.PackageSummary{
				SSADegraded: true,
				SSADegradedDetails: []taxonomy.SSADegradedPackage{{
					Package: "example.com/pkg",
					Cause:   "cannot parse file ./internal/foo/bar.go",
				}},
			},
			want: taxonomy.SSADegradedPackage{
				Package: "example.com/pkg",
				Cause:   "cannot parse file ./internal/foo/bar.go",
			},
		},
		{
			name:    "missing details falls back to unknown",
			pkgPath: "example.com/pkg",
			summary: &taxonomy.PackageSummary{SSADegraded: true},
			want:    taxonomy.SSADegradedPackage{Package: "example.com/pkg", Cause: "unknown"},
		},
		{
			name:    "empty cause falls back to unknown",
			pkgPath: "example.com/pkg",
			summary: &taxonomy.PackageSummary{
				SSADegraded: true,
				SSADegradedDetails: []taxonomy.SSADegradedPackage{{
					Package: "example.com/pkg",
					Cause:   "",
				}},
			},
			want: taxonomy.SSADegradedPackage{Package: "example.com/pkg", Cause: "unknown"},
		},
		{
			name:    "package always from pkgPath for index alignment",
			pkgPath: "example.com/requested",
			summary: &taxonomy.PackageSummary{
				SSADegraded: true,
				SSADegradedDetails: []taxonomy.SSADegradedPackage{{
					Package: "example.com/stale-mismatch",
					Cause:   "boom",
				}},
			},
			want: taxonomy.SSADegradedPackage{Package: "example.com/requested", Cause: "boom"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := degradedDetail(tt.pkgPath, tt.summary)
			if got != tt.want {
				t.Errorf("degradedDetail(%q, summary) = %+v, want %+v", tt.pkgPath, got, tt.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// computeCoverageReason tests (Task 2.1)
// ---------------------------------------------------------------------------

func TestComputeCoverageReason_WithContractualEffects(t *testing.T) {
	report := taxonomy.QualityReport{
		ContractCoverage: taxonomy.ContractCoverage{
			Percentage:       75.0,
			TotalContractual: 3,
		},
	}
	info := computeCoverageReason(report)
	if info.Percentage != 75.0 {
		t.Errorf("Percentage = %.1f, want 75.0", info.Percentage)
	}
	if info.Reason != "" {
		t.Errorf("Reason = %q, want empty string", info.Reason)
	}
}

func TestComputeCoverageReason_AllAmbiguous(t *testing.T) {
	report := taxonomy.QualityReport{
		ContractCoverage: taxonomy.ContractCoverage{
			TotalContractual: 0,
		},
		AmbiguousEffects: []taxonomy.SideEffect{
			{Classification: &taxonomy.Classification{Confidence: 78}},
			{Classification: &taxonomy.Classification{Confidence: 79}},
		},
	}
	info := computeCoverageReason(report)
	if info.Reason != "all_effects_ambiguous" {
		t.Errorf("Reason = %q, want %q", info.Reason, "all_effects_ambiguous")
	}
	if info.MinConfidence != 78 {
		t.Errorf("MinConfidence = %d, want 78", info.MinConfidence)
	}
	if info.MaxConfidence != 79 {
		t.Errorf("MaxConfidence = %d, want 79", info.MaxConfidence)
	}
}

func TestComputeCoverageReason_NoEffects(t *testing.T) {
	report := taxonomy.QualityReport{
		ContractCoverage: taxonomy.ContractCoverage{
			TotalContractual: 0,
		},
		AmbiguousEffects: []taxonomy.SideEffect{},
	}
	info := computeCoverageReason(report)
	if info.Reason != "no_effects_detected" {
		t.Errorf("Reason = %q, want %q", info.Reason, "no_effects_detected")
	}
}

func TestComputeCoverageReason_NilClassification(t *testing.T) {
	report := taxonomy.QualityReport{
		ContractCoverage: taxonomy.ContractCoverage{
			TotalContractual: 0,
		},
		AmbiguousEffects: []taxonomy.SideEffect{
			{Classification: nil},
			{Classification: nil},
		},
	}
	info := computeCoverageReason(report)
	// Nil classifications are skipped; with no valid entries,
	// effectCount == 0, so reason should be "no_effects_detected".
	if info.Reason != "no_effects_detected" {
		t.Errorf("Reason = %q, want %q", info.Reason, "no_effects_detected")
	}
	if info.MinConfidence != 0 {
		t.Errorf("MinConfidence = %d, want 0", info.MinConfidence)
	}
	if info.MaxConfidence != 0 {
		t.Errorf("MaxConfidence = %d, want 0", info.MaxConfidence)
	}
}

// ---------------------------------------------------------------------------
// buildEffectsSet tests (Task 2.2)
// ---------------------------------------------------------------------------

func TestBuildEffectsSet_WithEffects(t *testing.T) {
	fakeFn := func(_ string, _ analysis.Options) ([]taxonomy.AnalysisResult, error) {
		return []taxonomy.AnalysisResult{syntheticResult()}, nil
	}
	got := buildEffectsSet([]string{"example.com/pkg"}, ".", fakeFn)
	if !got["pkg:DoWork"] {
		t.Errorf("expected key %q in effects set, got %v", "pkg:DoWork", got)
	}
}

func TestBuildEffectsSet_NoEffects(t *testing.T) {
	fakeFn := func(_ string, _ analysis.Options) ([]taxonomy.AnalysisResult, error) {
		return []taxonomy.AnalysisResult{
			{
				Target: taxonomy.FunctionTarget{
					Package:  "example.com/pkg",
					Function: "NoOp",
				},
				SideEffects: []taxonomy.SideEffect{}, // no effects
			},
		}, nil
	}
	got := buildEffectsSet([]string{"example.com/pkg"}, ".", fakeFn)
	if len(got) != 0 {
		t.Errorf("expected empty effects set, got %v", got)
	}
}

func TestBuildEffectsSet_AnalysisError(t *testing.T) {
	fakeFn := func(_ string, _ analysis.Options) ([]taxonomy.AnalysisResult, error) {
		return nil, errors.New("analysis failed")
	}
	got := buildEffectsSet([]string{"example.com/broken"}, ".", fakeFn)
	if len(got) != 0 {
		t.Errorf("expected empty effects set on error, got %v", got)
	}
}

func TestBuildEffectsSet_EmptyPaths(t *testing.T) {
	fakeFn := func(_ string, _ analysis.Options) ([]taxonomy.AnalysisResult, error) {
		t.Fatal("loadAndAnalyze should not be called with empty paths")
		return nil, nil
	}
	got := buildEffectsSet([]string{}, ".", fakeFn)
	if len(got) != 0 {
		t.Errorf("expected empty effects set for empty paths, got %v", got)
	}
}

// ---------------------------------------------------------------------------
// buildCoverageMap tests (Task 2.3)
// ---------------------------------------------------------------------------

func TestBuildCoverageMap_Success(t *testing.T) {
	var stderr bytes.Buffer
	deps := successDeps()
	coverageMap, degradedPkgs, degradedDetails := buildCoverageMap(
		[]string{"example.com/pkg"}, ".", config.DefaultConfig(), &stderr, deps,
	)
	if len(coverageMap) != 1 {
		t.Fatalf("expected 1 entry in coverage map, got %d", len(coverageMap))
	}
	info, ok := coverageMap["pkg:DoWork"]
	if !ok {
		t.Fatal("expected key \"pkg:DoWork\" in coverage map")
	}
	if info.Percentage != 75.0 {
		t.Errorf("Percentage = %.1f, want 75.0", info.Percentage)
	}
	if len(degradedPkgs) != 0 {
		t.Errorf("expected no degraded packages, got %v", degradedPkgs)
	}
	// Healthy path: the details slice stays empty alongside the list.
	if len(degradedDetails) != 0 {
		t.Errorf("expected no degraded details, got %+v", degradedDetails)
	}
}

func TestBuildCoverageMap_DegradedReport(t *testing.T) {
	deps := successDeps()
	deps.assess = func(_ []taxonomy.AnalysisResult, _ *packages.Package, _ quality.Options) ([]taxonomy.QualityReport, *taxonomy.PackageSummary, error) {
		return []taxonomy.QualityReport{
			{
				TestFunction: "TestDoWork",
				TargetFunction: taxonomy.FunctionTarget{
					Package:  "example.com/pkg",
					Function: "", // degraded — empty function name
				},
				ContractCoverage: taxonomy.ContractCoverage{
					Percentage: 50.0,
				},
			},
		}, &taxonomy.PackageSummary{TotalTests: 1}, nil
	}
	var stderr bytes.Buffer
	coverageMap, _, _ := buildCoverageMap(
		[]string{"example.com/pkg"}, ".", config.DefaultConfig(), &stderr, deps,
	)
	if len(coverageMap) != 0 {
		t.Errorf("expected empty coverage map for degraded report, got %d entries", len(coverageMap))
	}
}

func TestBuildCoverageMap_SSADegradation(t *testing.T) {
	deps := successDeps()
	deps.assess = func(_ []taxonomy.AnalysisResult, _ *packages.Package, _ quality.Options) ([]taxonomy.QualityReport, *taxonomy.PackageSummary, error) {
		reports := []taxonomy.QualityReport{
			{
				TestFunction: "TestDoWork",
				TargetFunction: taxonomy.FunctionTarget{
					Package:  "example.com/pkg",
					Function: "DoWork",
				},
			},
		}
		summary := &taxonomy.PackageSummary{
			TotalTests:  1,
			SSADegraded: true,
			SSADegradedDetails: []taxonomy.SSADegradedPackage{{
				Package: "example.com/pkg",
				Cause:   "ssa build failed: unsupported Go version",
			}},
		}
		return reports, summary, nil
	}
	var stderr bytes.Buffer
	_, degradedPkgs, degradedDetails := buildCoverageMap(
		[]string{"example.com/pkg"}, ".", config.DefaultConfig(), &stderr, deps,
	)
	if len(degradedPkgs) != 1 || degradedPkgs[0] != "example.com/pkg" {
		t.Errorf("expected degraded packages [\"example.com/pkg\"], got %v", degradedPkgs)
	}
	// The details slice is index-aligned with degradedPkgs (dual-field
	// contract, spec 041 R4): same cardinality, same order, same
	// package at i, cause from the summary.
	if len(degradedDetails) != 1 {
		t.Fatalf("expected 1 degraded detail, got %d (%+v)", len(degradedDetails), degradedDetails)
	}
	wantDetail := taxonomy.SSADegradedPackage{
		Package: "example.com/pkg",
		Cause:   "ssa build failed: unsupported Go version",
	}
	if degradedDetails[0] != wantDetail {
		t.Errorf("degradedDetails[0] = %+v, want %+v", degradedDetails[0], wantDetail)
	}
	if degradedDetails[0].Package != degradedPkgs[0] {
		t.Errorf("details not index-aligned: details[0].Package = %q, degradedPkgs[0] = %q",
			degradedDetails[0].Package, degradedPkgs[0])
	}
}

// TestBuildCoverageMap_MultiPackageDegradedOrder pins the pkgPaths loop
// order of the dual-field contract (spec 041, R4): with the first package
// healthy and the second degraded, the degraded list and the details
// slice both carry the second package, index-aligned, in loop order —
// the order T019's Options threading preserves end to end.
func TestBuildCoverageMap_MultiPackageDegradedOrder(t *testing.T) {
	deps := successDeps()
	calls := 0
	deps.assess = func(_ []taxonomy.AnalysisResult, _ *packages.Package, _ quality.Options) ([]taxonomy.QualityReport, *taxonomy.PackageSummary, error) {
		calls++
		if calls == 2 {
			// Second package in pkgPaths order degrades.
			return nil, &taxonomy.PackageSummary{
				TotalTests:         1,
				SSADegraded:        true,
				SSADegradedDetails: []taxonomy.SSADegradedPackage{{Cause: "ssa build failed: unsupported Go version"}},
			}, nil
		}
		return nil, &taxonomy.PackageSummary{TotalTests: 1}, nil
	}
	var stderr bytes.Buffer
	_, degradedPkgs, degradedDetails := buildCoverageMap(
		[]string{"example.com/first", "example.com/second"}, ".", config.DefaultConfig(), &stderr, deps,
	)
	if len(degradedPkgs) != 1 || degradedPkgs[0] != "example.com/second" {
		t.Errorf("degradedPkgs = %v, want [example.com/second] (loop order: first healthy, second degraded)", degradedPkgs)
	}
	wantDetail := taxonomy.SSADegradedPackage{Package: "example.com/second", Cause: "ssa build failed: unsupported Go version"}
	if len(degradedDetails) != 1 || degradedDetails[0] != wantDetail {
		t.Errorf("degradedDetails = %+v, want [%+v]", degradedDetails, wantDetail)
	}
	if degradedDetails[0].Package != degradedPkgs[0] {
		t.Errorf("details not index-aligned: %q vs %q", degradedDetails[0].Package, degradedPkgs[0])
	}
}

func TestBuildCoverageMap_HigherCoverageWins(t *testing.T) {
	// Helper that builds deps returning two reports for the same function
	// in the given percentage order.
	makeDeps := func(first, second float64) contractCoverageDeps {
		deps := successDeps()
		deps.assess = func(_ []taxonomy.AnalysisResult, _ *packages.Package, _ quality.Options) ([]taxonomy.QualityReport, *taxonomy.PackageSummary, error) {
			return []taxonomy.QualityReport{
				{
					TestFunction: "TestDoWork_A",
					TargetFunction: taxonomy.FunctionTarget{
						Package:  "example.com/pkg",
						Function: "DoWork",
					},
					ContractCoverage: taxonomy.ContractCoverage{
						Percentage:       first,
						TotalContractual: 2,
					},
				},
				{
					TestFunction: "TestDoWork_B",
					TargetFunction: taxonomy.FunctionTarget{
						Package:  "example.com/pkg",
						Function: "DoWork",
					},
					ContractCoverage: taxonomy.ContractCoverage{
						Percentage:       second,
						TotalContractual: 2,
					},
				},
			}, &taxonomy.PackageSummary{TotalTests: 2}, nil
		}
		return deps
	}

	// Order 1: 50 then 80 → 80 wins.
	var stderr bytes.Buffer
	coverageMap, _, _ := buildCoverageMap(
		[]string{"example.com/pkg"}, ".", config.DefaultConfig(), &stderr,
		makeDeps(50.0, 80.0),
	)
	info, ok := coverageMap["pkg:DoWork"]
	if !ok {
		t.Fatal("expected key \"pkg:DoWork\" in coverage map")
	}
	if info.Percentage != 80.0 {
		t.Errorf("order 50→80: Percentage = %.1f, want 80.0", info.Percentage)
	}

	// Order 2: 80 then 50 → 80 still wins.
	stderr.Reset()
	coverageMap, _, _ = buildCoverageMap(
		[]string{"example.com/pkg"}, ".", config.DefaultConfig(), &stderr,
		makeDeps(80.0, 50.0),
	)
	info, ok = coverageMap["pkg:DoWork"]
	if !ok {
		t.Fatal("expected key \"pkg:DoWork\" in coverage map")
	}
	if info.Percentage != 80.0 {
		t.Errorf("order 80→50: Percentage = %.1f, want 80.0", info.Percentage)
	}
}

func TestBuildCoverageMap_EmptyPaths(t *testing.T) {
	var stderr bytes.Buffer
	coverageMap, degradedPkgs, degradedDetails := buildCoverageMap(
		[]string{}, ".", config.DefaultConfig(), &stderr,
	)
	if len(coverageMap) != 0 {
		t.Errorf("expected empty coverage map for empty paths, got %d entries", len(coverageMap))
	}
	if len(degradedPkgs) != 0 {
		t.Errorf("expected no degraded packages, got %v", degradedPkgs)
	}
	if len(degradedDetails) != 0 {
		t.Errorf("expected no degraded details, got %+v", degradedDetails)
	}
}

// ---------------------------------------------------------------------------
// LoadTestPackage tests (Task 1.3)
// ---------------------------------------------------------------------------

func TestLoadTestPackage_WithTests(t *testing.T) {
	pkg, err := LoadTestPackage(".", "github.com/unbound-force/gaze/v2/internal/quality/testdata/src/welltested")
	if err != nil {
		t.Fatalf("expected no error for package with tests, got: %v", err)
	}
	if pkg == nil {
		t.Fatal("expected non-nil package")
	}
}

func TestLoadTestPackage_WithoutTests(t *testing.T) {
	_, err := LoadTestPackage(".", "github.com/unbound-force/gaze/v2/internal/analysis/testdata/src/returns")
	if err == nil {
		t.Fatal("expected error for package without test files")
	}
	if !strings.Contains(err.Error(), "no test files found") {
		t.Errorf("expected error containing %q, got %q", "no test files found", err.Error())
	}
}

func TestLoadTestPackage_NonExistent(t *testing.T) {
	_, err := LoadTestPackage(".", "github.com/nonexistent/does-not-exist")
	if err == nil {
		t.Fatal("expected error for non-existent package")
	}
}

// ---------------------------------------------------------------------------
// buildContractCoverageFuncImpl DI tests (Task 2.2 / 2.3)
// ---------------------------------------------------------------------------

// successBCCFDeps returns a buildContractCoverageFuncDeps with synthetic
// implementations that simulate a successful pipeline. The effects set
// contains "pkg:DoWork" and the coverage map contains "pkg:DoWork" at 75%.
func successBCCFDeps() buildContractCoverageFuncDeps {
	return buildContractCoverageFuncDeps{
		resolvePackagePaths: func(_ []string, _ string, _ io.Writer) ([]string, error) {
			return []string{"example.com/pkg"}, nil
		},
		loadConfig: func(_ string, _ io.Writer) *config.GazeConfig {
			return config.DefaultConfig()
		},
		buildEffectsSetFn: func(_ []string, _ string, _ func(string, analysis.Options) ([]taxonomy.AnalysisResult, error)) map[string]bool {
			return map[string]bool{"pkg:DoWork": true}
		},
		buildCoverageMapFn: func(_ []string, _ string, _ *config.GazeConfig, _ io.Writer, _ ...contractCoverageDeps) (map[string]crap.ContractCoverageInfo, []string, []taxonomy.SSADegradedPackage) {
			return map[string]crap.ContractCoverageInfo{
				"pkg:DoWork": {Percentage: 75.0},
			}, nil, nil
		},
	}
}

func TestBuildContractCoverageFuncImpl_ResolveError(t *testing.T) {
	deps := buildContractCoverageFuncDeps{
		resolvePackagePaths: func(_ []string, _ string, _ io.Writer) ([]string, error) {
			return nil, errors.New("resolve failed")
		},
	}
	var stderr bytes.Buffer
	fn, degraded, details, allDegraded := buildContractCoverageFuncImpl(
		[]string{"./..."}, ".", "", &stderr, deps,
	)
	if fn != nil {
		t.Fatal("expected nil function when resolve fails")
	}
	if degraded != nil {
		t.Errorf("expected nil degradedPkgs, got %v", degraded)
	}
	if details != nil {
		t.Errorf("expected nil degradedDetails, got %+v", details)
	}
	if allDegraded {
		t.Error("expected allDegraded=false when resolve fails (attempted count unknown)")
	}
	if !strings.Contains(stderr.String(), "failed to resolve packages") {
		t.Errorf("expected stderr to contain resolve error, got %q", stderr.String())
	}
}

func TestBuildContractCoverageFuncImpl_EmptyPkgPaths(t *testing.T) {
	deps := buildContractCoverageFuncDeps{
		resolvePackagePaths: func(_ []string, _ string, _ io.Writer) ([]string, error) {
			return []string{}, nil
		},
	}
	var stderr bytes.Buffer
	fn, degraded, details, allDegraded := buildContractCoverageFuncImpl(
		[]string{"./..."}, ".", "", &stderr, deps,
	)
	if fn != nil {
		t.Fatal("expected nil function for empty package paths")
	}
	if degraded != nil {
		t.Errorf("expected nil degradedPkgs, got %v", degraded)
	}
	if details != nil {
		t.Errorf("expected nil degradedDetails, got %+v", details)
	}
	if allDegraded {
		t.Error("expected allDegraded=false for empty package paths (nothing attempted)")
	}
}

func TestBuildContractCoverageFuncImpl_BothMapsEmpty(t *testing.T) {
	deps := buildContractCoverageFuncDeps{
		resolvePackagePaths: func(_ []string, _ string, _ io.Writer) ([]string, error) {
			return []string{"example.com/pkg"}, nil
		},
		loadConfig: func(_ string, _ io.Writer) *config.GazeConfig {
			return config.DefaultConfig()
		},
		buildEffectsSetFn: func(_ []string, _ string, _ func(string, analysis.Options) ([]taxonomy.AnalysisResult, error)) map[string]bool {
			return map[string]bool{}
		},
		buildCoverageMapFn: func(_ []string, _ string, _ *config.GazeConfig, _ io.Writer, _ ...contractCoverageDeps) (map[string]crap.ContractCoverageInfo, []string, []taxonomy.SSADegradedPackage) {
			return map[string]crap.ContractCoverageInfo{}, []string{"example.com/pkg"},
				[]taxonomy.SSADegradedPackage{{Package: "example.com/pkg", Cause: "ssa build failed"}}
		},
	}
	var stderr bytes.Buffer
	fn, degraded, details, allDegraded := buildContractCoverageFuncImpl(
		[]string{"./..."}, ".", "", &stderr, deps,
	)
	if fn != nil {
		t.Fatal("expected nil function when both maps are empty")
	}
	if len(degraded) != 1 || degraded[0] != "example.com/pkg" {
		t.Errorf("expected degradedPkgs=[example.com/pkg], got %v", degraded)
	}
	// The details ride alongside the degraded list even when the
	// coverage maps are empty — the T019 Options-path collection is a
	// straight append of this slice.
	if len(details) != 1 || details[0] != (taxonomy.SSADegradedPackage{Package: "example.com/pkg", Cause: "ssa build failed"}) {
		t.Errorf("expected degradedDetails=[{example.com/pkg ssa build failed}], got %+v", details)
	}
	// Spec 041 T025: the single attempted package degraded, so the
	// early-return branch (both maps empty) still derives
	// allDegraded=true — GazeCRAP coverage data is wholly unavailable.
	if !allDegraded {
		t.Error("expected allDegraded=true when every attempted package degraded (both maps empty branch)")
	}
}

func TestBuildContractCoverageFuncImpl_ClosureFound(t *testing.T) {
	deps := successBCCFDeps()
	var stderr bytes.Buffer
	fn, _, _, _ := buildContractCoverageFuncImpl(
		[]string{"./..."}, ".", "", &stderr, deps,
	)
	if fn == nil {
		t.Fatal("expected non-nil closure")
	}
	info, ok := fn("pkg", "DoWork")
	if !ok {
		t.Fatal("expected ok=true for known function")
	}
	if info.Percentage != 75.0 {
		t.Errorf("expected 75.0%% coverage, got %.1f%%", info.Percentage)
	}
}

func TestBuildContractCoverageFuncImpl_ClosureNoTestCoverage(t *testing.T) {
	deps := buildContractCoverageFuncDeps{
		resolvePackagePaths: func(_ []string, _ string, _ io.Writer) ([]string, error) {
			return []string{"example.com/pkg"}, nil
		},
		loadConfig: func(_ string, _ io.Writer) *config.GazeConfig {
			return config.DefaultConfig()
		},
		buildEffectsSetFn: func(_ []string, _ string, _ func(string, analysis.Options) ([]taxonomy.AnalysisResult, error)) map[string]bool {
			return map[string]bool{"pkg:Untested": true}
		},
		buildCoverageMapFn: func(_ []string, _ string, _ *config.GazeConfig, _ io.Writer, _ ...contractCoverageDeps) (map[string]crap.ContractCoverageInfo, []string, []taxonomy.SSADegradedPackage) {
			// Coverage map has at least one entry so
			// len(coverageMap)==0 && len(effectsSet)==0 is false.
			return map[string]crap.ContractCoverageInfo{
				"pkg:Other": {Percentage: 50.0},
			}, nil, nil
		},
	}
	var stderr bytes.Buffer
	fn, _, _, _ := buildContractCoverageFuncImpl(
		[]string{"./..."}, ".", "", &stderr, deps,
	)
	if fn == nil {
		t.Fatal("expected non-nil closure")
	}
	info, ok := fn("pkg", "Untested")
	if ok {
		t.Fatal("expected ok=false for function with effects but no coverage")
	}
	if info.Reason != "no_test_coverage" {
		t.Errorf("expected Reason=%q, got %q", "no_test_coverage", info.Reason)
	}
}

func TestBuildContractCoverageFuncImpl_ClosureNoEffects(t *testing.T) {
	deps := successBCCFDeps()
	var stderr bytes.Buffer
	fn, _, _, _ := buildContractCoverageFuncImpl(
		[]string{"./..."}, ".", "", &stderr, deps,
	)
	if fn == nil {
		t.Fatal("expected non-nil closure")
	}
	info, ok := fn("pkg", "Unknown")
	if ok {
		t.Fatal("expected ok=false for unknown function")
	}
	if info.Reason != "no_effects_detected" {
		t.Errorf("expected Reason=%q, got %q", "no_effects_detected", info.Reason)
	}
}

func TestBuildContractCoverageFuncImpl_HappyPath(t *testing.T) {
	deps := buildContractCoverageFuncDeps{
		resolvePackagePaths: func(_ []string, _ string, _ io.Writer) ([]string, error) {
			// Two attempted packages: the healthy one carrying
			// coverage data and the one that will degrade — matching
			// the production invariant that degraded packages are
			// drawn from the attempted set (partial degradation).
			return []string{"example.com/pkg", "example.com/degraded"}, nil
		},
		loadConfig: func(_ string, _ io.Writer) *config.GazeConfig {
			return config.DefaultConfig()
		},
		buildEffectsSetFn: func(_ []string, _ string, _ func(string, analysis.Options) ([]taxonomy.AnalysisResult, error)) map[string]bool {
			return map[string]bool{"pkg:DoWork": true, "pkg:Helper": true}
		},
		buildCoverageMapFn: func(_ []string, _ string, _ *config.GazeConfig, _ io.Writer, _ ...contractCoverageDeps) (map[string]crap.ContractCoverageInfo, []string, []taxonomy.SSADegradedPackage) {
			return map[string]crap.ContractCoverageInfo{
					"pkg:DoWork": {Percentage: 80.0},
				}, []string{"example.com/degraded"},
				[]taxonomy.SSADegradedPackage{{Package: "example.com/degraded", Cause: "cannot build SSA"}}
		},
	}
	var stderr bytes.Buffer
	fn, degraded, details, allDegraded := buildContractCoverageFuncImpl(
		[]string{"./..."}, ".", "", &stderr, deps,
	)
	if fn == nil {
		t.Fatal("expected non-nil closure")
	}

	// Verify degraded packages are passed through.
	if len(degraded) != 1 || degraded[0] != "example.com/degraded" {
		t.Errorf("expected degradedPkgs=[example.com/degraded], got %v", degraded)
	}

	// Spec 041 T025: one of two attempted packages degraded — partial
	// degradation keeps the flag false.
	if allDegraded {
		t.Error("expected allDegraded=false when only a subset of attempted packages degraded")
	}

	// Verify the cause-bearing details ride alongside them,
	// index-aligned.
	if len(details) != 1 {
		t.Fatalf("expected 1 degraded detail, got %d (%+v)", len(details), details)
	}
	wantDetail := taxonomy.SSADegradedPackage{
		Package: "example.com/degraded",
		Cause:   "cannot build SSA",
	}
	if details[0] != wantDetail {
		t.Errorf("details[0] = %+v, want %+v", details[0], wantDetail)
	}
	if details[0].Package != degraded[0] {
		t.Errorf("details not index-aligned: details[0].Package = %q, degraded[0] = %q",
			details[0].Package, degraded[0])
	}

	// Verify stderr contains completion message.
	if !strings.Contains(stderr.String(), "quality pipeline complete") {
		t.Errorf("expected completion message in stderr, got %q", stderr.String())
	}

	// Verify closure: known function returns coverage.
	info, ok := fn("pkg", "DoWork")
	if !ok {
		t.Fatal("expected ok=true for DoWork")
	}
	if info.Percentage != 80.0 {
		t.Errorf("expected 80.0%%, got %.1f%%", info.Percentage)
	}

	// Verify closure: function with effects but no coverage.
	info, ok = fn("pkg", "Helper")
	if ok {
		t.Fatal("expected ok=false for Helper (has effects, no coverage)")
	}
	if info.Reason != "no_test_coverage" {
		t.Errorf("expected Reason=%q, got %q", "no_test_coverage", info.Reason)
	}

	// Verify closure: unknown function returns no_effects_detected.
	info, ok = fn("pkg", "Missing")
	if ok {
		t.Fatal("expected ok=false for Missing")
	}
	if info.Reason != "no_effects_detected" {
		t.Errorf("expected Reason=%q, got %q", "no_effects_detected", info.Reason)
	}
}

// TestBuildContractCoverageFuncImpl_ConfigDirZeroValueReadsModuleDir pins
// the zero-value contract of the configDir parameter (openspec
// analysis-root-config-from-invocation-dir, design D3, AR-FR-004): an
// empty configDir keeps the .gaze.yaml read anchored on moduleDir,
// byte-identical to before the split existed, so un-migrated callers
// behave exactly as they always have.
func TestBuildContractCoverageFuncImpl_ConfigDirZeroValueReadsModuleDir(t *testing.T) {
	var gotConfigDir string
	deps := successBCCFDeps()
	deps.loadConfig = func(dir string, _ io.Writer) *config.GazeConfig {
		gotConfigDir = dir
		return config.DefaultConfig()
	}
	var stderr bytes.Buffer
	fn, _, _, _ := buildContractCoverageFuncImpl(
		[]string{"./..."}, "/analysis/root", "", &stderr, deps,
	)
	if fn == nil {
		t.Fatal("expected non-nil closure")
	}
	if gotConfigDir != "/analysis/root" {
		t.Errorf("config read anchored on %q, want moduleDir %q (zero-value behavior)",
			gotConfigDir, "/analysis/root")
	}
}

// TestBuildContractCoverageFuncImpl_ConfigDirReadsInvocationDir pins the
// flag-set half of the split (AR-FR-004): a non-empty configDir moves the
// .gaze.yaml read to the invocation side while package resolution and the
// coverage pipeline stay anchored on moduleDir — the analysis root is
// never the config source.
func TestBuildContractCoverageFuncImpl_ConfigDirReadsInvocationDir(t *testing.T) {
	const (
		moduleDir = "/analysis/root"
		configDir = "/invocation/dir"
	)
	var gotConfigDir, gotResolveDir, gotCoverageDir string
	deps := successBCCFDeps()
	deps.loadConfig = func(dir string, _ io.Writer) *config.GazeConfig {
		gotConfigDir = dir
		return config.DefaultConfig()
	}
	deps.resolvePackagePaths = func(_ []string, dir string, _ io.Writer) ([]string, error) {
		gotResolveDir = dir
		return []string{"example.com/pkg"}, nil
	}
	deps.buildCoverageMapFn = func(_ []string, dir string, _ *config.GazeConfig, _ io.Writer, _ ...contractCoverageDeps) (map[string]crap.ContractCoverageInfo, []string, []taxonomy.SSADegradedPackage) {
		gotCoverageDir = dir
		return map[string]crap.ContractCoverageInfo{
			"pkg:DoWork": {Percentage: 75.0},
		}, nil, nil
	}
	var stderr bytes.Buffer
	fn, _, _, _ := buildContractCoverageFuncImpl(
		[]string{"./..."}, moduleDir, configDir, &stderr, deps,
	)
	if fn == nil {
		t.Fatal("expected non-nil closure")
	}
	if gotConfigDir != configDir {
		t.Errorf("config read anchored on %q, want the config dir %q", gotConfigDir, configDir)
	}
	if gotResolveDir != moduleDir {
		t.Errorf("package resolution anchored on %q, want moduleDir %q", gotResolveDir, moduleDir)
	}
	if gotCoverageDir != moduleDir {
		t.Errorf("coverage pipeline anchored on %q, want moduleDir %q", gotCoverageDir, moduleDir)
	}
}
