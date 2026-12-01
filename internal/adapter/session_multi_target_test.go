package adapter_test

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/unbound-force/gaze/v2/internal/adapter"
	"github.com/unbound-force/gaze/v2/internal/taxonomy"
)

// TestSession_MultiTargetMappingDeterministicGapOrder runs the full
// external-analyzer protocol path — initialize, discover, test_mapping,
// analyze, then BuildQualityFromMappings — against the fake analyzer's
// --multi-target-mapping mode (one test whose mappings reference two
// targets, each with unasserted contractual effects) across repeated
// sessions, each session a fresh analyzer subprocess, and asserts (task
// 4.5, design D5; QEX-FR-001, QEX-FR-002):
//
//   - (a) every session's marshaled quality JSON (reports and summary) is
//     byte-identical to the first session's — cross-process determinism,
//     the property the in-process Task 4.1 regression cannot see;
//   - (b) gaps are ordered canonically — all of the alphabetically-first
//     target's gaps, then the second's, in analyze-result order within
//     each group — asserted as the exact expected effect-ID sequence;
//   - (c) len(GapTargets) == len(Gaps) and each GapTargets[i] names the
//     function that owns Gaps[i]'s effect ID (Package, Function, AND
//     Location).
//
// Fixture shape (internal/protocol/testdata/fake_analyzer,
// --multi-target-mapping): test_pipeline's mappings reference
// alpha_utils.combine ("alpha_utils" sorts before "zeta_utils" byte-wise)
// and zeta_utils.blend. combine carries ReturnValue (asserted), ErrorReturn,
// and MapMutation; blend carries DatabaseWrite and ReturnValue (asserted) —
// 2 of 5 contractual effects asserted → 40%, with the three unasserted
// effects as gaps. The gap effect IDs (sha256-derived via
// taxonomy.GenerateID) and locations are chosen so that target-grouped
// order, ID-lexicographic order, and location-lexicographic order are
// pairwise distinct — an implementation that sorts gaps by effect ID or
// location instead of grouping by target fails the (b) pin, mirroring the
// fixture-design discipline of TestBuildQualityFromMappings_MultiTargetDeterminism.
//
// Subprocess isolation guards (TC-011): skips in short mode, skips when
// GAZE_COVERAGE_RUN is set (nested-coverage recursion guard), and scopes
// filesystem state to t.TempDir().
func TestSession_MultiTargetMappingDeterministicGapOrder(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping: subprocess session test in short mode")
	}
	if os.Getenv("GAZE_COVERAGE_RUN") != "" {
		t.Skip("skipping: GAZE_COVERAGE_RUN set (recursion guard)")
	}

	// The canonical gap order demanded by QEX-FR-001's "Gap order is
	// canonical" scenario, derived from the fixture: all of
	// alpha_utils.combine's gaps in analyze-result order (ErrorReturn is
	// emitted before MapMutation), then zeta_utils.blend's DatabaseWrite.
	// Effect IDs are deterministic — sha256 of pkg:func:type:location — so
	// the exact sequence is computable from the fixture definition.
	wantGapIDs := []string{
		taxonomy.GenerateID("alpha_utils", "combine", "ErrorReturn", "alpha_utils/blend.py:9:5"),
		taxonomy.GenerateID("alpha_utils", "combine", "MapMutation", "alpha_utils/blend.py:14:5"),
		taxonomy.GenerateID("zeta_utils", "blend", "DatabaseWrite", "zeta_utils/blend.py:32:5"),
	}

	// Fixture wiring: the canonical order must stay distinguishable from
	// an ID-lexicographic sort (IDs are sha256-derived, so the two orders
	// are independent) and from a location-lexicographic sort (":14:5"
	// sorts before ":9:5", flipping combine's within-group pair). If a
	// fixture edit ever makes either coincide, the (b) pin below can no
	// longer distinguish target grouping from sorting.
	sortedIDs := slices.Clone(wantGapIDs)
	slices.Sort(sortedIDs)
	if slices.Equal(sortedIDs, wantGapIDs) {
		t.Fatalf("fixture wiring: canonical gap order %v equals ID-lexicographic order — the fixture cannot distinguish target grouping from ID sorting", wantGapIDs)
	}
	wantGapLocations := []string{
		"alpha_utils/blend.py:9:5",
		"alpha_utils/blend.py:14:5",
		"zeta_utils/blend.py:32:5",
	}
	sortedLocations := slices.Clone(wantGapLocations)
	slices.Sort(sortedLocations)
	if slices.Equal(sortedLocations, wantGapLocations) {
		t.Fatalf("fixture wiring: canonical gap locations %v are already lexicographically sorted — the fixture cannot distinguish target grouping from location sorting", wantGapLocations)
	}

	// The owning FunctionTarget for each gap, exactly as the adapter
	// copies it verbatim from the analyze result: Location is the
	// function declaration's file:line, and Receiver/Signature stay empty
	// on the external path.
	wantGapTargets := []taxonomy.FunctionTarget{
		{Package: "alpha_utils", Function: "combine", Location: "alpha_utils/blend.py:10"},
		{Package: "alpha_utils", Function: "combine", Location: "alpha_utils/blend.py:10"},
		{Package: "zeta_utils", Function: "blend", Location: "zeta_utils/blend.py:30"},
	}

	// Per-test temp directory for the session's filesystem state (TC-011):
	// the root dir reaches the analyzer both as protocol RootPath and as
	// the doc-scan root, so it is scoped to the test's lifetime.
	rootDir := t.TempDir()

	const sessions = 5
	var firstReportsJSON, firstSummaryJSON []byte
	for session := 0; session < sessions; session++ {
		var stderr bytes.Buffer
		// Every session spawns a fresh analyzer subprocess: the point is
		// cross-process determinism, where map-iteration randomization
		// and any per-process state differ, not just in-process order.
		s := adapter.NewSession(fakeBinaryPath, []string{"--stdio", "--multi-target-mapping"}, rootDir, []string{"./..."}, &stderr, nil)
		defer func() { _ = s.Close() }()

		providers, err := s.Initialize()
		if err != nil {
			t.Fatalf("session %d: Initialize: %v", session, err)
		}
		mappings, err := adapter.FetchTestMappings(s.Client(), []string{"./..."}, rootDir)
		if err != nil {
			t.Fatalf("session %d: FetchTestMappings: %v", session, err)
		}
		results, err := providers.SideEffects.AllResults()
		if err != nil {
			t.Fatalf("session %d: AllResults: %v", session, err)
		}

		if tf := s.DiscoverTestFiles(); !tf["tests/test_pipeline.py"] {
			t.Errorf("session %d: DiscoverTestFiles() = %v, want entry for tests/test_pipeline.py (multi-target discover fixture)", session, tf)
		}

		reports, summary := adapter.BuildQualityFromMappings(mappings, results, s.DiscoverTestFiles())

		if len(reports) != 1 {
			t.Fatalf("session %d: got %d reports, want 1 (test_pipeline)", session, len(reports))
		}
		r := reports[0]
		if r.TestFunction != "test_pipeline" {
			t.Errorf("session %d: reports[0].TestFunction = %q, want %q", session, r.TestFunction, "test_pipeline")
		}
		cc := r.ContractCoverage

		// (a) Byte-identical quality JSON across sessions: each session
		// is a distinct analyzer subprocess, so any order or content
		// dependence on process state surfaces here as a marshaled diff.
		reportsJSON, err := json.Marshal(reports)
		if err != nil {
			t.Fatalf("session %d: marshal reports: %v", session, err)
		}
		summaryJSON, err := json.Marshal(summary)
		if err != nil {
			t.Fatalf("session %d: marshal summary: %v", session, err)
		}
		if session == 0 {
			firstReportsJSON, firstSummaryJSON = reportsJSON, summaryJSON
		} else {
			if !bytes.Equal(reportsJSON, firstReportsJSON) {
				t.Fatalf("session %d: reports JSON differs from the first session\nfirst: %s\ngot:   %s",
					session, firstReportsJSON, reportsJSON)
			}
			if !bytes.Equal(summaryJSON, firstSummaryJSON) {
				t.Fatalf("session %d: summary JSON differs from the first session\nfirst: %s\ngot:   %s",
					session, firstSummaryJSON, summaryJSON)
			}
		}

		// (b) Canonical gap order: all of the alphabetically-first
		// target's gaps, then the second target's, in analyze-result
		// order within each group — the exact expected ID sequence.
		if len(cc.Gaps) != len(wantGapIDs) {
			t.Fatalf("session %d: got %d gaps, want %d", session, len(cc.Gaps), len(wantGapIDs))
		}
		gotGapIDs := make([]string, len(cc.Gaps))
		for i, g := range cc.Gaps {
			gotGapIDs[i] = g.ID
		}
		if !slices.Equal(gotGapIDs, wantGapIDs) {
			t.Errorf("session %d: gap effect IDs = %v, want canonical order %v (all of alpha_utils.combine's gaps in analyze-result order, then zeta_utils.blend's)",
				session, gotGapIDs, wantGapIDs)
		}
		if len(cc.GapHints) != len(cc.Gaps) {
			t.Errorf("session %d: len(GapHints) = %d, want %d (index-parallel to Gaps)", session, len(cc.GapHints), len(cc.Gaps))
		}

		// (c) GapTargets is index-parallel to Gaps, and each entry names
		// the function that owns Gaps[i]'s effect ID — Package, Function,
		// AND Location — so a mislabeled or blanket-first-target
		// attribution fails here (QEX-FR-002).
		if len(cc.GapTargets) != len(cc.Gaps) {
			t.Fatalf("session %d: len(GapTargets) = %d, want %d (index-parallel to Gaps)",
				session, len(cc.GapTargets), len(cc.Gaps))
		}
		for i, gap := range cc.Gaps {
			want := wantGapTargets[i]
			got := cc.GapTargets[i]
			if got.Package != want.Package || got.Function != want.Function || got.Location != want.Location {
				t.Errorf("session %d: GapTargets[%d] = %q/%q (%q), want %q/%q (%q) — the function that owns gap effect %q",
					session, i,
					got.Package, got.Function, got.Location,
					want.Package, want.Function, want.Location, gap.ID)
			}
			if got != want {
				t.Errorf("session %d: GapTargets[%d] = %+v, want the owner's verbatim FunctionTarget %+v",
					session, i, got, want)
			}
		}

		// Hand-derived score pins, independent of the implementation: the
		// union holds 5 contractual effects (combine: ReturnValue,
		// ErrorReturn, MapMutation; blend: DatabaseWrite, ReturnValue), of
		// which 2 are asserted (each target's ReturnValue) → 2*100/5 =
		// 40%. Both mapping rows carry a recognized assertion type →
		// 2*100/2 = 100.
		if cc.Percentage != 40 {
			t.Errorf("session %d: ContractCoverage.Percentage = %v, want 40 (2 of 5 contractual effects asserted)", session, cc.Percentage)
		}
		if cc.CoveredCount != 2 {
			t.Errorf("session %d: ContractCoverage.CoveredCount = %d, want 2", session, cc.CoveredCount)
		}
		if cc.TotalContractual != 5 {
			t.Errorf("session %d: ContractCoverage.TotalContractual = %d, want 5", session, cc.TotalContractual)
		}
		if r.AssertionCount != 2 {
			t.Errorf("session %d: AssertionCount = %d, want 2", session, r.AssertionCount)
		}
		if r.AssertionDetectionConfidence != 100 {
			t.Errorf("session %d: AssertionDetectionConfidence = %d, want 100 (2 of 2 mapping rows recognized)", session, r.AssertionDetectionConfidence)
		}
		if len(r.UnmappedAssertions) != 0 {
			t.Errorf("session %d: len(UnmappedAssertions) = %d, want 0 (every mapping resolves to a real effect)", session, len(r.UnmappedAssertions))
		}
		if summary.TotalTests != 1 {
			t.Errorf("session %d: summary.TotalTests = %d, want 1", session, summary.TotalTests)
		}
		if len(summary.WorstCoverageTests) != 1 || summary.WorstCoverageTests[0].TestFunction != "test_pipeline" {
			t.Errorf("session %d: summary.WorstCoverageTests = %d entries, want [test_pipeline]", session, len(summary.WorstCoverageTests))
		}
	}
}
