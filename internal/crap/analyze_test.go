package crap_test

import (
	"testing"

	"github.com/unbound-force/gaze/v2/internal/crap"
	"github.com/unbound-force/gaze/v2/internal/provider/goprovider"
	"github.com/unbound-force/gaze/v2/internal/taxonomy"
)

// Spec 041 T024: the production R4 handoff feeding crap.Analyze. The
// collection-side round trip lives in internal/provider/goprovider
// (contract_test.go, package goprovider — the injection seam
// contractCoverageDeps is unexported and unreachable from here). These
// tests pin the consumer-side wiring both construction sites install
// (cmd/gaze/main.go, internal/aireport/runner_steps.go):
// goprovider.PrebuildContractCoverage replays a detailer-carrying
// provider's Build and hands back the collected details, which travel
// on crap.Options.SSADegradedDetails into
// crap.Summary.SSADegradedDetails — index-aligned with the degraded
// package list, causes verbatim. This file is an external test package
// (package crap_test) because goprovider imports internal/crap; an
// internal test file importing goprovider would create an import cycle
// (same shape as degraded_details_test.go).

// TestAnalyze_SSADegradedDetailsViaPrebuiltHandoff pins the production
// handoff end to end: PrebuildContractCoverage runs the detailer
// provider's Build once, returns the replay provider plus the collected
// details and all-degraded flag (T025), and the construction-site wiring
// lands every collected cause on the Summary — same cardinality, same
// order, index-aligned with SSADegradedPackages, non-empty and verbatim —
// and the flag on Summary.SSAAllDegraded.
func TestAnalyze_SSADegradedDetailsViaPrebuiltHandoff(t *testing.T) {
	pkgs := []string{
		"example.com/proj/internal/alpha",
		"example.com/proj/internal/beta",
	}
	details := []taxonomy.SSADegradedPackage{
		{Package: pkgs[0], Cause: "ssa build failed: unsupported Go version"},
		{Package: pkgs[1], Cause: "cannot type-check generics in beta.go"},
	}

	// Collection-shaped data exactly as GoContractCoverageProvider.Build
	// stashes it (R4: an index-aligned pair), replayed through the
	// production handoff.
	pre := &goprovider.PrebuiltContractCoverageProvider{
		DegradedPkgs:       pkgs,
		SSADegradedDetails: details,
		SSAAllDegraded:     true,
	}
	replay, handoffDetails, handoffAll := goprovider.PrebuildContractCoverage(pre, []string{"./..."}, ".")

	opts, dir := degradedAnalysisFixture(t, nil)
	opts.ContractCoverageProvider = replay
	opts.SSADegradedDetails = handoffDetails
	opts.SSAAllDegraded = handoffAll

	rpt, err := crap.Analyze([]string{"./..."}, dir, opts)
	if err != nil {
		t.Fatalf("crap.Analyze: %v", err)
	}

	if !rpt.Summary.SSAAllDegraded {
		t.Error("Summary.SSAAllDegraded = false, want true (carried through the prebuilt handoff)")
	}
	if len(rpt.Summary.SSADegradedPackages) != len(pkgs) {
		t.Fatalf("SSADegradedPackages = %v, want %v",
			rpt.Summary.SSADegradedPackages, pkgs)
	}
	if len(rpt.Summary.SSADegradedDetails) != len(details) {
		t.Fatalf("SSADegradedDetails cardinality = %d, want %d",
			len(rpt.Summary.SSADegradedDetails), len(details))
	}
	for i, want := range details {
		if rpt.Summary.SSADegradedPackages[i] != want.Package {
			t.Errorf("SSADegradedPackages[%d] = %q, want %q",
				i, rpt.Summary.SSADegradedPackages[i], want.Package)
		}
		got := rpt.Summary.SSADegradedDetails[i]
		// Verbatim — and therefore non-empty (task T024 assertion).
		if got != want {
			t.Errorf("SSADegradedDetails[%d] = %+v, want %+v", i, got, want)
		}
	}
}

// TestAnalyze_HealthyPrebuiltHandoffOmitsDegradedFields pins the
// healthy counterpart (spec 041 FR-007 omitempty): a prebuilt handoff
// with no degradation leaves every Summary degraded field unset — no
// synthesized "unknown" entries appear for a healthy run, and the
// all-degraded flag stays false.
func TestAnalyze_HealthyPrebuiltHandoffOmitsDegradedFields(t *testing.T) {
	pre := &goprovider.PrebuiltContractCoverageProvider{}
	replay, handoffDetails, handoffAll := goprovider.PrebuildContractCoverage(pre, []string{"./..."}, ".")

	if handoffDetails != nil {
		t.Errorf("handoff details = %+v, want nil for a healthy build", handoffDetails)
	}
	if handoffAll {
		t.Error("handoff all-degraded flag = true, want false for a healthy build")
	}

	opts, dir := degradedAnalysisFixture(t, nil)
	opts.ContractCoverageProvider = replay
	// opts.SSADegradedDetails and opts.SSAAllDegraded stay unset — the
	// healthy handoff shape.

	rpt, err := crap.Analyze([]string{"./..."}, dir, opts)
	if err != nil {
		t.Fatalf("crap.Analyze: %v", err)
	}
	if rpt.Summary.SSADegradedPackages != nil {
		t.Errorf("Summary.SSADegradedPackages = %v, want nil",
			rpt.Summary.SSADegradedPackages)
	}
	if rpt.Summary.SSADegradedDetails != nil {
		t.Errorf("Summary.SSADegradedDetails = %+v, want nil",
			rpt.Summary.SSADegradedDetails)
	}
	if rpt.Summary.SSAAllDegraded {
		t.Error("Summary.SSAAllDegraded = true, want false on a healthy run (omitempty keeps it unset)")
	}
}

// TestAnalyze_MiswiredAllDegradedFlagWithoutDegradedPkgs pins the
// buildSummary defense-in-depth gate (spec 041 T025): a miswired caller
// that sets crap.Options.SSAAllDegraded without any degraded package
// cannot fabricate Summary.SSAAllDegraded — the formula's non-empty
// clause gates the propagation.
func TestAnalyze_MiswiredAllDegradedFlagWithoutDegradedPkgs(t *testing.T) {
	opts, dir := degradedAnalysisFixture(t, nil)
	opts.SSAAllDegraded = true

	rpt, err := crap.Analyze([]string{"./..."}, dir, opts)
	if err != nil {
		t.Fatalf("crap.Analyze: %v", err)
	}
	if len(rpt.Summary.SSADegradedPackages) != 0 {
		t.Fatalf("SSADegradedPackages = %v, want empty (fixture reports none)", rpt.Summary.SSADegradedPackages)
	}
	if rpt.Summary.SSAAllDegraded {
		t.Error("Summary.SSAAllDegraded = true, want false (no degraded packages: the gate must hold)")
	}
}
