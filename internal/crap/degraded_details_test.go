package crap_test

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/unbound-force/gaze/v2/internal/crap"
	"github.com/unbound-force/gaze/v2/internal/provider/mockprovider"
	"github.com/unbound-force/gaze/v2/internal/taxonomy"
)

// Spec 041 T020: SSADegradedDetails propagation end to end through
// crap.Analyze. These tests exercise the production handoff shape the
// R4 prebuild path established (T019): the ContractCoverageProvider
// interface's Build returns only the degraded package names, while the
// cause-bearing details travel on crap.Options.SSADegradedDetails —
// set by goprovider.PrebuildContractCoverage before Analyze runs at
// both construction sites (cmd/gaze/main.go, internal/aireport/
// runner_steps.go). buildSummary must merge the two into an
// index-aligned pair on Summary.
//
// This file is an external test package (package crap_test) because
// internal/provider/mockprovider imports internal/crap; an internal
// test file importing mockprovider would create an import cycle (same
// shape as join_collision_test.go).

// degradedAnalysisFixture builds Analyze options with mock providers
// returning one healthy score and a contract coverage provider that
// reports the given degraded packages, rooted at the returned module
// directory.
func degradedAnalysisFixture(t *testing.T, degradedPkgs []string) (crap.Options, string) {
	t.Helper()
	dir := t.TempDir()
	// The fixture exists only so isGeneratedFile classifies the mock
	// entries' file as a real, non-generated source file; the mock
	// providers supply all per-function data.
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
	opts.ContractCoverageProvider = &mockprovider.MockContractCoverageProvider{
		DegradedPackages: degradedPkgs,
	}
	opts.Stderr = io.Discard
	return opts, dir
}

// TestAnalyze_SSADegradedDetailsFlowThrough pins the prebuild handoff
// end to end: the provider reports degraded packages via Build, Options
// carries the matching cause-bearing details, and the Summary emits both
// fields as an index-aligned pair — same cardinality, same order, causes
// verbatim.
func TestAnalyze_SSADegradedDetailsFlowThrough(t *testing.T) {
	pkgs := []string{"example.com/proj/internal/foo"}
	details := []taxonomy.SSADegradedPackage{
		{Package: "example.com/proj/internal/foo", Cause: "SSA build failed: cannot type-check generic"},
	}

	opts, dir := degradedAnalysisFixture(t, pkgs)
	opts.SSADegradedDetails = details

	rpt, err := crap.Analyze([]string{"./..."}, dir, opts)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}

	if len(rpt.Summary.SSADegradedPackages) != len(pkgs) {
		t.Fatalf("SSADegradedPackages cardinality = %d, want %d",
			len(rpt.Summary.SSADegradedPackages), len(pkgs))
	}
	if rpt.Summary.SSADegradedPackages[0] != pkgs[0] {
		t.Errorf("SSADegradedPackages[0] = %q, want %q",
			rpt.Summary.SSADegradedPackages[0], pkgs[0])
	}
	if len(rpt.Summary.SSADegradedDetails) != len(details) {
		t.Fatalf("SSADegradedDetails cardinality = %d, want %d",
			len(rpt.Summary.SSADegradedDetails), len(details))
	}
	got := rpt.Summary.SSADegradedDetails[0]
	if got.Package != details[0].Package {
		t.Errorf("details[0].Package = %q, want %q", got.Package, details[0].Package)
	}
	if got.Cause != details[0].Cause {
		t.Errorf("details[0].Cause = %q, want %q (verbatim)", got.Cause, details[0].Cause)
	}
	// Spec 041 T025: Options.SSAAllDegraded is unset here, so the Summary
	// keeps the flag false even with a degraded package present.
	if rpt.Summary.SSAAllDegraded {
		t.Error("Summary.SSAAllDegraded = true, want false (Options flag unset)")
	}
}

// TestAnalyze_SSADegradedDetailsSynthesizedForBaseProvider pins the
// alignment safety net end to end: a provider implementing only the base
// ContractCoverageProvider interface reports degraded packages with no
// details on Options, and the Summary still carries an index-aligned
// details list with Cause "unknown" for every entry.
func TestAnalyze_SSADegradedDetailsSynthesizedForBaseProvider(t *testing.T) {
	pkgs := []string{
		"example.com/proj/internal/foo",
		"example.com/proj/internal/bar",
	}

	// No opts.SSADegradedDetails — the base-interface provider shape.
	opts, dir := degradedAnalysisFixture(t, pkgs)

	rpt, err := crap.Analyze([]string{"./..."}, dir, opts)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}

	if len(rpt.Summary.SSADegradedDetails) != len(pkgs) {
		t.Fatalf("SSADegradedDetails cardinality = %d, want %d (synthesized)",
			len(rpt.Summary.SSADegradedDetails), len(pkgs))
	}
	for i, pkg := range pkgs {
		got := rpt.Summary.SSADegradedDetails[i]
		if got.Package != pkg {
			t.Errorf("details[%d].Package = %q, want %q", i, got.Package, pkg)
		}
		if got.Cause != "unknown" {
			t.Errorf("details[%d].Cause = %q, want %q", i, got.Cause, "unknown")
		}
	}
	// Spec 041 T025: Options.SSAAllDegraded is unset on the base-interface
	// shape, so the Summary keeps the flag false even with degraded
	// packages present.
	if rpt.Summary.SSAAllDegraded {
		t.Error("Summary.SSAAllDegraded = true, want false (Options flag unset)")
	}
}
