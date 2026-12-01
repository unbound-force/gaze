package adapter

// Task 4.1 regression (openspec/changes/external-analyzer-quality-gap-
// order-is-n, design D5; QEX-FR-001, QEX-FR-002): BuildQualityFromMappings
// must be deterministic — two runs on identical input produce
// byte-identical quality JSON — and must attribute each contract-coverage
// gap to the function that owns it, all without moving any quality score.
//
// The synthetic input (one test function whose mappings reference two
// targets, each with asserted and unasserted contractual effects) is
// defined ONCE as JSON under testdata/quality-determinism/ so the
// pre-change and post-change builds construct it identically from the
// same bytes.
//
// Golden fixture provenance — testdata/quality-determinism/golden_scores.json:
//
// golden_scores.json holds the score-relevant output of the PRE-change
// build (commit 7f39ed8, the last commit before this change's
// internal/adapter/quality.go modifications). It MUST be captured from a
// pre-change build, never regenerated from the current build: a fixture
// captured post-change would make the scores-unchanged assertion below
// vacuous — it would compare the current build against itself and
// false-pass even if a score had moved. The golden deliberately captures
// only order-independent score fields: gap ORDER is the behavior under
// change, so gap content is excluded.
//
// Regeneration procedure (only when the fixture input legitimately
// changes; never regenerate from the post-change build to make a failing
// assertion pass):
//
//  1. Create a detached worktree at the last pre-change commit — this
//     does not touch the working tree's uncommitted changes:
//     git worktree add /tmp/gaze-prechange 7f39ed8 --detach
//  2. Copy mappings.json and results.json from this testdata directory
//     into /tmp/gaze-prechange/internal/adapter/testdata/quality-determinism/.
//  3. In that worktree, write a temporary capture test (never committed;
//     it cannot compile on this branch anyway — the pre-change tree has
//     no ContractCoverage.GapTargets) that reuses this file's fixture
//     loader, golden structs, and extractQualityGolden verbatim, calls
//     the pre-change BuildQualityFromMappings on the same input several
//     times (asserting the projection is order-independent, since the
//     pre-change build orders gaps by random map iteration), and writes
//     json.MarshalIndent of extractQualityGolden's result to a file.
//  4. Run it there (go test ./internal/adapter -run '<capture test>'
//     with the output path in an env var), then copy the emitted JSON
//     back over golden_scores.json in this tree.
//  5. git worktree remove --force /tmp/gaze-prechange

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/unbound-force/gaze/v2/internal/protocol"
	"github.com/unbound-force/gaze/v2/internal/quality"
	"github.com/unbound-force/gaze/v2/internal/taxonomy"
)

// qualityGoldenClassificationCounts is the module-wide classification
// tally of the golden capture.
type qualityGoldenClassificationCounts struct {
	Contractual int `json:"contractual"`
	Incidental  int `json:"incidental"`
	Ambiguous   int `json:"ambiguous"`
}

// qualityGoldenRecord is the score-relevant, order-independent
// projection of one QualityReport. AssertionDetectionConfidence is part
// of the scores-unchanged set (QEX-FR-001, spec.md:78-81 — "Quality
// scores are unchanged": percentage, covered_count, total_contractual,
// over-specification scores, and the assertion-detection confidence).
type qualityGoldenRecord struct {
	TestFunction                 string  `json:"test_function"`
	TestLocation                 string  `json:"test_location"`
	TargetPackage                string  `json:"target_package"`
	TargetFunctionName           string  `json:"target_function_name"`
	TargetLocation               string  `json:"target_location"`
	ContractCoveragePercentage   float64 `json:"contract_coverage_percentage"`
	CoveredCount                 int     `json:"covered_count"`
	TotalContractual             int     `json:"total_contractual"`
	OverSpecificationCount       int     `json:"over_specification_count"`
	OverSpecificationRatio       float64 `json:"over_specification_ratio"`
	AssertionCount               int     `json:"assertion_count"`
	AssertionDetectionConfidence int     `json:"assertion_detection_confidence"`
}

// qualityGoldenSummary is the score-relevant projection of the
// PackageSummary: the aggregate (average) fields plus the worst-coverage
// tests' names and percentages.
type qualityGoldenSummary struct {
	TotalTests                   int                               `json:"total_tests"`
	AverageContractCoverage      float64                           `json:"average_contract_coverage"`
	TotalOverSpecifications      int                               `json:"total_over_specifications"`
	AssertionDetectionConfidence int                               `json:"assertion_detection_confidence"`
	ClassificationCounts         qualityGoldenClassificationCounts `json:"classification_counts"`
	WorstCoverageTestFunctions   []string                          `json:"worst_coverage_test_functions"`
	WorstCoveragePercentages     []float64                         `json:"worst_coverage_percentages"`
}

// qualityGolden is the pre-change expectation fixture compared against
// every build of the current one (task 4.1(e), design D5).
type qualityGolden struct {
	Reports []qualityGoldenRecord `json:"reports"`
	Summary qualityGoldenSummary  `json:"summary"`
}

// readDeterminismJSON reads and parses one fixture file from
// testdata/quality-determinism.
func readDeterminismJSON(t *testing.T, name string, v any) {
	t.Helper()
	path := filepath.Join("testdata", "quality-determinism", name)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixture %s: %v", path, err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		t.Fatalf("parse fixture %s: %v", path, err)
	}
}

// loadQualityDeterminismFixture loads the synthetic multi-target input
// shared by this regression and the pre-change golden capture.
func loadQualityDeterminismFixture(t *testing.T) ([]protocol.AssertionMappingData, []taxonomy.AnalysisResult) {
	t.Helper()
	var mappings []protocol.AssertionMappingData
	var results []taxonomy.AnalysisResult
	readDeterminismJSON(t, "mappings.json", &mappings)
	readDeterminismJSON(t, "results.json", &results)
	return mappings, results
}

// loadQualityGoldenFixture loads the pre-change golden expectation.
func loadQualityGoldenFixture(t *testing.T) qualityGolden {
	t.Helper()
	var golden qualityGolden
	readDeterminismJSON(t, "golden_scores.json", &golden)
	return golden
}

// extractQualityGolden projects built quality reports and their package
// summary onto the score-relevant, order-independent fields the golden
// fixture pins. Gap content (Gaps, GapHints, GapTargets) is deliberately
// excluded: gap order is the behavior under change, and the pre-change
// build's gap order was map-iteration random, so only order-independent
// score fields can be captured stably.
func extractQualityGolden(reports []taxonomy.QualityReport, summary *taxonomy.PackageSummary) qualityGolden {
	records := make([]qualityGoldenRecord, len(reports))
	for i, r := range reports {
		records[i] = qualityGoldenRecord{
			TestFunction:                 r.TestFunction,
			TestLocation:                 r.TestLocation,
			TargetPackage:                r.TargetFunction.Package,
			TargetFunctionName:           r.TargetFunction.Function,
			TargetLocation:               r.TargetFunction.Location,
			ContractCoveragePercentage:   r.ContractCoverage.Percentage,
			CoveredCount:                 r.ContractCoverage.CoveredCount,
			TotalContractual:             r.ContractCoverage.TotalContractual,
			OverSpecificationCount:       r.OverSpecification.Count,
			OverSpecificationRatio:       r.OverSpecification.Ratio,
			AssertionCount:               r.AssertionCount,
			AssertionDetectionConfidence: r.AssertionDetectionConfidence,
		}
	}
	// Sort by the reports' identity pair so the golden does not depend
	// on report order (the pre-change build shuffled reports through
	// mappingsByTest map iteration and an unstable single-key sort).
	sort.Slice(records, func(i, j int) bool {
		if records[i].TestFunction != records[j].TestFunction {
			return records[i].TestFunction < records[j].TestFunction
		}
		return records[i].TestLocation < records[j].TestLocation
	})

	s := qualityGoldenSummary{
		TotalTests:                   summary.TotalTests,
		AverageContractCoverage:      summary.AverageContractCoverage,
		TotalOverSpecifications:      summary.TotalOverSpecifications,
		AssertionDetectionConfidence: summary.AssertionDetectionConfidence,
	}
	if summary.ClassificationCounts != nil {
		s.ClassificationCounts = qualityGoldenClassificationCounts{
			Contractual: summary.ClassificationCounts.Contractual,
			Incidental:  summary.ClassificationCounts.Incidental,
			Ambiguous:   summary.ClassificationCounts.Ambiguous,
		}
	}
	for _, w := range summary.WorstCoverageTests {
		s.WorstCoverageTestFunctions = append(s.WorstCoverageTestFunctions, w.TestFunction)
		s.WorstCoveragePercentages = append(s.WorstCoveragePercentages, w.ContractCoverage.Percentage)
	}
	return qualityGolden{Reports: records, Summary: s}
}

// assertQualityGoldenUnchanged asserts that every score-relevant field
// of the current build's output equals the pre-change golden fixture —
// quality scores MUST NOT move (QEX-FR-001, "Quality scores are
// unchanged": contract-coverage percentage, covered_count,
// total_contractual, over-specification values, and — per the
// strengthened spec-review adjudication — assertion-detection
// confidence on both the reports and the summary).
func assertQualityGoldenUnchanged(t *testing.T, iteration int, want qualityGolden, reports []taxonomy.QualityReport, summary *taxonomy.PackageSummary) {
	t.Helper()
	got := extractQualityGolden(reports, summary)

	if len(got.Reports) != len(want.Reports) {
		t.Fatalf("iteration %d: got %d reports, pre-change golden holds %d",
			iteration, len(got.Reports), len(want.Reports))
	}
	for i := range want.Reports {
		w, g := want.Reports[i], got.Reports[i]
		if g.TestFunction != w.TestFunction {
			t.Errorf("iteration %d: reports[%d].TestFunction = %q, pre-change golden %q",
				iteration, i, g.TestFunction, w.TestFunction)
		}
		if g.TestLocation != w.TestLocation {
			t.Errorf("iteration %d: reports[%d].TestLocation = %q, pre-change golden %q",
				iteration, i, g.TestLocation, w.TestLocation)
		}
		if g.TargetPackage != w.TargetPackage {
			t.Errorf("iteration %d: reports[%d].TargetFunction.Package = %q, pre-change golden %q",
				iteration, i, g.TargetPackage, w.TargetPackage)
		}
		if g.TargetFunctionName != w.TargetFunctionName {
			t.Errorf("iteration %d: reports[%d].TargetFunction.Function = %q, pre-change golden %q",
				iteration, i, g.TargetFunctionName, w.TargetFunctionName)
		}
		if g.TargetLocation != w.TargetLocation {
			t.Errorf("iteration %d: reports[%d].TargetFunction.Location = %q, pre-change golden %q",
				iteration, i, g.TargetLocation, w.TargetLocation)
		}
		if g.ContractCoveragePercentage != w.ContractCoveragePercentage {
			t.Errorf("iteration %d: reports[%d].ContractCoverage.Percentage = %v, pre-change golden %v — quality scores MUST be unchanged (QEX-FR-001)",
				iteration, i, g.ContractCoveragePercentage, w.ContractCoveragePercentage)
		}
		if g.CoveredCount != w.CoveredCount {
			t.Errorf("iteration %d: reports[%d].ContractCoverage.CoveredCount = %d, pre-change golden %d — quality scores MUST be unchanged (QEX-FR-001)",
				iteration, i, g.CoveredCount, w.CoveredCount)
		}
		if g.TotalContractual != w.TotalContractual {
			t.Errorf("iteration %d: reports[%d].ContractCoverage.TotalContractual = %d, pre-change golden %d — quality scores MUST be unchanged (QEX-FR-001)",
				iteration, i, g.TotalContractual, w.TotalContractual)
		}
		if g.OverSpecificationCount != w.OverSpecificationCount {
			t.Errorf("iteration %d: reports[%d].OverSpecification.Count = %d, pre-change golden %d — quality scores MUST be unchanged (QEX-FR-001)",
				iteration, i, g.OverSpecificationCount, w.OverSpecificationCount)
		}
		if g.OverSpecificationRatio != w.OverSpecificationRatio {
			t.Errorf("iteration %d: reports[%d].OverSpecification.Ratio = %v, pre-change golden %v — quality scores MUST be unchanged (QEX-FR-001)",
				iteration, i, g.OverSpecificationRatio, w.OverSpecificationRatio)
		}
		if g.AssertionCount != w.AssertionCount {
			t.Errorf("iteration %d: reports[%d].AssertionCount = %d, pre-change golden %d — quality scores MUST be unchanged (QEX-FR-001)",
				iteration, i, g.AssertionCount, w.AssertionCount)
		}
		// STRENGTHENED (e): assertion-detection confidence belongs to
		// the scores-unchanged set (QEX-FR-001, spec.md:78-81).
		if g.AssertionDetectionConfidence != w.AssertionDetectionConfidence {
			t.Errorf("iteration %d: reports[%d].AssertionDetectionConfidence = %d, pre-change golden %d — quality scores MUST be unchanged (QEX-FR-001)",
				iteration, i, g.AssertionDetectionConfidence, w.AssertionDetectionConfidence)
		}
	}

	ws, gs := want.Summary, got.Summary
	if gs.TotalTests != ws.TotalTests {
		t.Errorf("iteration %d: summary.TotalTests = %d, pre-change golden %d",
			iteration, gs.TotalTests, ws.TotalTests)
	}
	if gs.AverageContractCoverage != ws.AverageContractCoverage {
		t.Errorf("iteration %d: summary.AverageContractCoverage = %v, pre-change golden %v — quality scores MUST be unchanged (QEX-FR-001)",
			iteration, gs.AverageContractCoverage, ws.AverageContractCoverage)
	}
	if gs.TotalOverSpecifications != ws.TotalOverSpecifications {
		t.Errorf("iteration %d: summary.TotalOverSpecifications = %d, pre-change golden %d — quality scores MUST be unchanged (QEX-FR-001)",
			iteration, gs.TotalOverSpecifications, ws.TotalOverSpecifications)
	}
	// STRENGTHENED (e): the summary's aggregate assertion-detection
	// confidence is part of the scores-unchanged set too.
	if gs.AssertionDetectionConfidence != ws.AssertionDetectionConfidence {
		t.Errorf("iteration %d: summary.AssertionDetectionConfidence = %d, pre-change golden %d — quality scores MUST be unchanged (QEX-FR-001)",
			iteration, gs.AssertionDetectionConfidence, ws.AssertionDetectionConfidence)
	}
	if gs.ClassificationCounts != ws.ClassificationCounts {
		t.Errorf("iteration %d: summary.ClassificationCounts = %+v, pre-change golden %+v — quality scores MUST be unchanged (QEX-FR-001)",
			iteration, gs.ClassificationCounts, ws.ClassificationCounts)
	}
	if len(gs.WorstCoverageTestFunctions) != len(ws.WorstCoverageTestFunctions) {
		t.Fatalf("iteration %d: summary.WorstCoverageTests holds %d entries, pre-change golden %d",
			iteration, len(gs.WorstCoverageTestFunctions), len(ws.WorstCoverageTestFunctions))
	}
	for i := range ws.WorstCoverageTestFunctions {
		if gs.WorstCoverageTestFunctions[i] != ws.WorstCoverageTestFunctions[i] {
			t.Errorf("iteration %d: summary.WorstCoverageTests[%d].TestFunction = %q, pre-change golden %q",
				iteration, i, gs.WorstCoverageTestFunctions[i], ws.WorstCoverageTestFunctions[i])
		}
		if gs.WorstCoveragePercentages[i] != ws.WorstCoveragePercentages[i] {
			t.Errorf("iteration %d: summary.WorstCoverageTests[%d].ContractCoverage.Percentage = %v, pre-change golden %v — percentages MUST be unchanged (QEX-FR-001)",
				iteration, i, gs.WorstCoveragePercentages[i], ws.WorstCoveragePercentages[i])
		}
	}
}

// TestBuildQualityFromMappings_MultiTargetDeterminism drives
// BuildQualityFromMappings at least 25 times on a synthetic test
// function whose mappings reference two targets (app.parse — the
// alphabetically first, "app" < "store" byte-wise — and store.save),
// each with asserted and unasserted contractual effects, and asserts:
//
//   - (a) every iteration's marshaled reports (and summary) JSON is
//     byte-identical to the first iteration's;
//   - (b) gaps are ordered canonically: all of the alphabetically-first
//     target's gaps, then the second target's, in analysis-result order
//     within each group — cross-checked both against a hand-derived
//     literal sequence and against per-target single-target reference
//     builds;
//   - (c) len(GapTargets) == len(Gaps) and each GapTargets[i] entry is
//     the owning function's VERBATIM FunctionTarget (Package, Function,
//     AND Location — plus Receiver and Signature — matching the
//     analysis result);
//   - (d) GapHints remains index-parallel to Gaps;
//   - (e) contract-coverage percentages, covered/total counts,
//     over-specification values, and assertion-detection confidence are
//     unchanged versus the pre-change golden fixture.
//
// Map-iteration randomization gives each of the 25 iterations a fresh
// internal iteration order, so an implementation that still leans on
// map order fails quickly (design D5).
func TestBuildQualityFromMappings_MultiTargetDeterminism(t *testing.T) {
	mappings, results := loadQualityDeterminismFixture(t)
	golden := loadQualityGoldenFixture(t)

	// ownerByEffectID joins each effect ID to the full FunctionTarget
	// of the analysis result that contributed it — first result wins,
	// mirroring the adapter's targetByFunc. This is the expectation for
	// (c), derived from the fixture rather than hand-copied.
	ownerByEffectID := make(map[string]taxonomy.FunctionTarget)
	for _, r := range results {
		for _, e := range r.SideEffects {
			if _, ok := ownerByEffectID[e.ID]; !ok {
				ownerByEffectID[e.ID] = r.Target
			}
		}
	}

	// Single-target reference builds: mappings filtered to one target
	// each. A single-target report unions exactly one effectsByFunc
	// entry, so its gaps appear in analysis-result order — an order
	// that is stable pre- and post-change (design D1: single-target
	// reports keep exactly their current effect order). The multi-target
	// gap and hint sequences must equal the alphabetical concatenation
	// of these references.
	var mappingsA, mappingsB []protocol.AssertionMappingData
	for _, m := range mappings {
		switch m.TargetPackage {
		case "app":
			mappingsA = append(mappingsA, m)
		case "store":
			mappingsB = append(mappingsB, m)
		}
	}
	reportsA, _ := BuildQualityFromMappings(mappingsA, results, nil)
	reportsB, _ := BuildQualityFromMappings(mappingsB, results, nil)
	if len(reportsA) != 1 || len(reportsB) != 1 {
		t.Fatalf("single-target reference builds: got %d (app) and %d (store) reports, want 1 each",
			len(reportsA), len(reportsB))
	}
	ccA, ccB := reportsA[0].ContractCoverage, reportsB[0].ContractCoverage
	if len(ccA.Gaps) != 2 || len(ccB.Gaps) != 1 {
		t.Fatalf("single-target gaps: got %d (app) and %d (store), want 2 and 1 (app.parse's unasserted contractual effects, then store.save's)", len(ccA.Gaps), len(ccB.Gaps))
	}
	if len(ccA.GapHints) != len(ccA.Gaps) || len(ccB.GapHints) != len(ccB.Gaps) {
		t.Fatalf("single-target reference: GapHints not parallel to Gaps (app %d/%d, store %d/%d)",
			len(ccA.GapHints), len(ccA.Gaps), len(ccB.GapHints), len(ccB.Gaps))
	}
	var wantGapIDs, wantGapHints []string
	for i, g := range ccA.Gaps {
		wantGapIDs = append(wantGapIDs, g.ID)
		wantGapHints = append(wantGapHints, ccA.GapHints[i])
	}
	for i, g := range ccB.Gaps {
		wantGapIDs = append(wantGapIDs, g.ID)
		wantGapHints = append(wantGapHints, ccB.GapHints[i])
	}

	// The canonical order demanded by QEX-FR-001's "Gap order is
	// canonical" scenario, hand-derived from the fixture: all of
	// app.parse's gaps in analysis-result order (se-zeta-err is
	// declared before se-alpha-mut), then store.save's. The IDs and
	// locations are chosen so that target-grouped order, ID-lexicographic
	// order, and location-lexicographic order are pairwise distinct —
	// an implementation that sorts by effect ID or location instead of
	// grouping by target fails this pin.
	literalGapIDs := []string{"se-zeta-err", "se-alpha-mut", "se-mid-map"}
	if !slices.Equal(wantGapIDs, literalGapIDs) {
		t.Fatalf("fixture wiring: single-target gap order %v does not match the hand-derived canonical order %v",
			wantGapIDs, literalGapIDs)
	}

	const iterations = 25
	var firstReportsJSON, firstSummaryJSON []byte
	for iteration := 0; iteration < iterations; iteration++ {
		reports, summary := BuildQualityFromMappings(mappings, results, nil)
		if len(reports) != 1 {
			t.Fatalf("iteration %d: got %d reports, want 1", iteration, len(reports))
		}
		r := reports[0]
		cc := r.ContractCoverage

		// (a) Byte-identical JSON across iterations: map-iteration
		// randomization hands every iteration a fresh internal order,
		// so any order dependence anywhere on the output path surfaces
		// here as a marshaled diff.
		reportsJSON, err := json.Marshal(reports)
		if err != nil {
			t.Fatalf("iteration %d: marshal reports: %v", iteration, err)
		}
		summaryJSON, err := json.Marshal(summary)
		if err != nil {
			t.Fatalf("iteration %d: marshal summary: %v", iteration, err)
		}
		if iteration == 0 {
			firstReportsJSON, firstSummaryJSON = reportsJSON, summaryJSON
		} else {
			if !bytes.Equal(reportsJSON, firstReportsJSON) {
				t.Fatalf("iteration %d: reports JSON differs from the first iteration\nfirst: %s\ngot:   %s",
					iteration, firstReportsJSON, reportsJSON)
			}
			if !bytes.Equal(summaryJSON, firstSummaryJSON) {
				t.Fatalf("iteration %d: summary JSON differs from the first iteration\nfirst: %s\ngot:   %s",
					iteration, firstSummaryJSON, summaryJSON)
			}
		}

		// (b) Canonical gap order: all of the alphabetically-first
		// target's gaps, then the second target's, in analysis-result
		// order within each group. Both the hand-derived literal pin
		// and the single-target concatenation (wantGapIDs) must hold.
		gotGapIDs := make([]string, len(cc.Gaps))
		for i, g := range cc.Gaps {
			gotGapIDs[i] = g.ID
		}
		if !slices.Equal(gotGapIDs, literalGapIDs) {
			t.Errorf("iteration %d: gap effect IDs = %v, want canonical order %v (all of app.parse's gaps in analysis-result order, then store.save's)",
				iteration, gotGapIDs, literalGapIDs)
		}
		if !slices.Equal(gotGapIDs, wantGapIDs) {
			t.Errorf("iteration %d: gap effect IDs = %v, want the single-target concatenation %v",
				iteration, gotGapIDs, wantGapIDs)
		}

		// (c) GapTargets is index-parallel to Gaps, and each entry is
		// the owning function's verbatim FunctionTarget.
		if len(cc.GapTargets) != len(cc.Gaps) {
			t.Fatalf("iteration %d: len(GapTargets) = %d, want %d (index-parallel to Gaps)",
				iteration, len(cc.GapTargets), len(cc.Gaps))
		}
		for i, gap := range cc.Gaps {
			want, ok := ownerByEffectID[gap.ID]
			if !ok {
				t.Fatalf("iteration %d: fixture wiring: no owning target for gap effect %q", iteration, gap.ID)
			}
			got := cc.GapTargets[i]
			// STRENGTHENED (c) — the verbatim-copy guard (QEX-FR-002,
			// spec.md:111-112): Package, Function, AND Location must
			// each equal the corresponding field of the FunctionTarget
			// that owns Gaps[i]'s effect ID — not Function alone. A
			// regression to a partial projection (e.g. the pre-change
			// location-only locationByFunc map) must fail here.
			if got.Package != want.Package || got.Function != want.Function || got.Location != want.Location {
				t.Errorf("iteration %d: GapTargets[%d] = %q/%q (%q), want %q/%q (%q) — the owner of gap effect %q",
					iteration, i,
					got.Package, got.Function, got.Location,
					want.Package, want.Function, want.Location, gap.ID)
			}
			// The entry must be the owner's FULL FunctionTarget copied
			// verbatim from the analysis result — receiver and
			// signature included — so a Package/Function/Location-only
			// copy (like the report-level TargetFunction projection)
			// fails here too.
			if got != want {
				t.Errorf("iteration %d: GapTargets[%d] = %+v, want the owner's verbatim FunctionTarget %+v",
					iteration, i, got, want)
			}
		}

		// (d) GapHints remains index-parallel: the hint at index i is
		// the hint for Gaps[i]'s effect, verified against the
		// single-target reference concatenation (each target's gap
		// types have distinct hints, so a shifted or regrouped hint
		// sequence cannot pass as aligned).
		if len(cc.GapHints) != len(cc.Gaps) {
			t.Fatalf("iteration %d: len(GapHints) = %d, want %d (index-parallel to Gaps)",
				iteration, len(cc.GapHints), len(cc.Gaps))
		}
		if len(cc.GapHints) != len(wantGapHints) {
			t.Fatalf("iteration %d: got %d gaps, want %d", iteration, len(cc.GapHints), len(wantGapHints))
		}
		for i, hint := range cc.GapHints {
			if hint != wantGapHints[i] {
				t.Errorf("iteration %d: GapHints[%d] = %q, want the hint for Gaps[%d] (%q) — hints must stay index-parallel to gaps",
					iteration, i, hint, i, wantGapHints[i])
			}
		}

		// Hand-derived score pins, independent of both the golden
		// capture and the implementation: the union holds 5 contractual
		// effects (app.parse: se-keep-ret, se-zeta-err, se-alpha-mut;
		// store.save: se-mid-write, se-mid-map), of which 2 are
		// asserted (se-keep-ret via the equality mapping, se-mid-write
		// via the error_check mapping) → 2*100/5 = 40%. The third
		// mapping asserts the incidental se-keep-log → over-specification
		// 1 of 3 mappings. Two of the three mapping rows carry a
		// recognized assertion type → 2*100/3 = 66.
		if cc.Percentage != 40 {
			t.Errorf("iteration %d: ContractCoverage.Percentage = %v, want 40 (2 of 5 contractual effects asserted)", iteration, cc.Percentage)
		}
		if cc.CoveredCount != 2 {
			t.Errorf("iteration %d: ContractCoverage.CoveredCount = %d, want 2", iteration, cc.CoveredCount)
		}
		if cc.TotalContractual != 5 {
			t.Errorf("iteration %d: ContractCoverage.TotalContractual = %d, want 5", iteration, cc.TotalContractual)
		}
		if r.OverSpecification.Count != 1 {
			t.Errorf("iteration %d: OverSpecification.Count = %d, want 1 (the asserted incidental se-keep-log)", iteration, r.OverSpecification.Count)
		}
		if r.OverSpecification.Ratio != 1.0/3.0 {
			t.Errorf("iteration %d: OverSpecification.Ratio = %v, want %v (1 incidental assertion of 3 mappings)", iteration, r.OverSpecification.Ratio, 1.0/3.0)
		}
		if r.AssertionCount != 3 {
			t.Errorf("iteration %d: AssertionCount = %d, want 3", iteration, r.AssertionCount)
		}
		if r.AssertionDetectionConfidence != 66 {
			t.Errorf("iteration %d: AssertionDetectionConfidence = %d, want 66 (2 of 3 mapping rows recognized)", iteration, r.AssertionDetectionConfidence)
		}
		if len(r.AmbiguousEffects) != 1 {
			t.Errorf("iteration %d: len(AmbiguousEffects) = %d, want 1 (se-mid-amb)", iteration, len(r.AmbiguousEffects))
		} else if r.AmbiguousEffects[0].ID != "se-mid-amb" {
			t.Errorf("iteration %d: AmbiguousEffects[0].ID = %q, want %q", iteration, r.AmbiguousEffects[0].ID, "se-mid-amb")
		}
		if len(r.UnmappedAssertions) != 0 {
			t.Errorf("iteration %d: len(UnmappedAssertions) = %d, want 0 (every mapping resolves to a real effect)", iteration, len(r.UnmappedAssertions))
		}

		// (e) Scores unchanged versus the pre-change golden fixture.
		assertQualityGoldenUnchanged(t, iteration, golden, reports, summary)
	}
}

// ---------------------------------------------------------------------------
// Task 4.2 tie-break tests (design D4; QEX-FR-001)
// ---------------------------------------------------------------------------

// contractualEffect builds a contractually classified side effect for the
// inline tie-break fixtures below. The multi-target regression above reads
// its input from testdata so pre-change and post-change builds construct
// it from identical bytes; these fixtures are small enough to build inline
// — they assert order stability, not scores, so no golden capture is
// needed.
func contractualEffect(id string, typ taxonomy.SideEffectType, tier taxonomy.Tier, location, description string) taxonomy.SideEffect {
	return taxonomy.SideEffect{
		ID:          id,
		Type:        typ,
		Tier:        tier,
		Location:    location,
		Description: description,
		Classification: &taxonomy.Classification{
			Label:      taxonomy.Contractual,
			Confidence: 90,
		},
	}
}

// TestBuildQualityFromMappings_SameNameDifferentFilesStableOrder pins the
// reports-sort tie-break (design D4; QEX-FR-001, "Same-named tests in
// different files are stably ordered"). Two DISTINCT test functions share
// the test_function name "TestRender" but live in different files and
// reference different targets, so the TestFunction sort key ties exactly
// and only TestLocation can order the pair.
//
// The fixture is shaped so a wrong implementation fails:
//   - the mappings slice lists the beta-file test first, so an
//     implementation that preserved mapping-slice order (or any other
//     incidental order) instead of sorting would emit beta before alpha;
//   - BuildQualityFromMappings groups mappings by (test function, test
//     file) in a map and appends reports in map-iteration order, which Go
//     randomizes per call. The pre-change sort compared TestFunction only,
//     leaving the tied pair in that random order — the defect this test
//     regresses. Each of the 25 iterations draws a fresh map layout, so a
//     name-only sort fails quickly and with near-certainty.
//
// Every iteration must hold the exact ascending (TestFunction,
// TestLocation) sequence — the alpha-file report targeting renderAlpha,
// then the beta-file report targeting renderBeta — and the marshaled
// reports JSON must be byte-identical to the first iteration's.
func TestBuildQualityFromMappings_SameNameDifferentFilesStableOrder(t *testing.T) {
	mappings := []protocol.AssertionMappingData{
		{
			TestFunction:      "TestRender",
			TestFile:          "src/beta_test.ts",
			AssertionLocation: "src/beta_test.ts:34",
			AssertionType:     "error_check",
			TargetFunction:    "renderBeta",
			TargetPackage:     "ui",
			SideEffectType:    "ErrorReturn",
			Confidence:        90,
		},
		{
			TestFunction:      "TestRender",
			TestFile:          "src/alpha_test.ts",
			AssertionLocation: "src/alpha_test.ts:12",
			AssertionType:     "equality",
			TargetFunction:    "renderAlpha",
			TargetPackage:     "ui",
			SideEffectType:    "ReturnValue",
			Confidence:        85,
		},
	}
	// Each target carries one asserted and one unasserted contractual
	// effect, so each report lands at exactly 50% with one gap — enough
	// serialized surface (gaps, hints) for the byte-identity check below
	// to be meaningful, while staying a pure two-report fixture.
	results := []taxonomy.AnalysisResult{
		{
			Target: taxonomy.FunctionTarget{
				Package:   "ui",
				Function:  "renderAlpha",
				Signature: "func renderAlpha(model Model) string",
				Location:  "src/alpha.ts:10",
			},
			SideEffects: []taxonomy.SideEffect{
				contractualEffect("tb-alpha-ret", taxonomy.ReturnValue, taxonomy.TierP0, "src/alpha.ts:11", "returns the rendered markup"),
				contractualEffect("tb-alpha-ch", taxonomy.ChannelSend, taxonomy.TierP1, "src/alpha.ts:12", "notifies the render subscriber"),
			},
		},
		{
			Target: taxonomy.FunctionTarget{
				Package:   "ui",
				Function:  "renderBeta",
				Signature: "func renderBeta(model Model) (string, error)",
				Location:  "src/beta.ts:20",
			},
			SideEffects: []taxonomy.SideEffect{
				contractualEffect("tb-beta-err", taxonomy.ErrorReturn, taxonomy.TierP0, "src/beta.ts:21", "returns a render error"),
				contractualEffect("tb-beta-cache", taxonomy.MapMutation, taxonomy.TierP1, "src/beta.ts:22", "updates the render cache map"),
			},
		},
	}

	// The exact expected sequence. Both reports share the TestFunction
	// name, so ascending (TestFunction, TestLocation) order is decided by
	// the location tie-break alone; the target pairing is pinned too, so
	// the alpha-file report must be the renderAlpha report.
	wantReports := []struct {
		testLocation   string
		targetFunction string
	}{
		{"src/alpha_test.ts", "renderAlpha"},
		{"src/beta_test.ts", "renderBeta"},
	}

	const iterations = 25
	var firstJSON []byte
	for iteration := 0; iteration < iterations; iteration++ {
		reports, _ := BuildQualityFromMappings(mappings, results, nil)
		if len(reports) != len(wantReports) {
			t.Fatalf("iteration %d: got %d reports, want %d", iteration, len(reports), len(wantReports))
		}
		for i, want := range wantReports {
			r := reports[i]
			if r.TestFunction != "TestRender" {
				t.Errorf("iteration %d: reports[%d].TestFunction = %q, want %q", iteration, i, r.TestFunction, "TestRender")
			}
			if r.TestLocation != want.testLocation {
				t.Errorf("iteration %d: reports[%d].TestLocation = %q, want %q — same-named reports must tie-break by test location", iteration, i, r.TestLocation, want.testLocation)
			}
			if r.TargetFunction.Function != want.targetFunction {
				t.Errorf("iteration %d: reports[%d].TargetFunction.Function = %q, want %q (the %s report)", iteration, i, r.TargetFunction.Function, want.targetFunction, want.testLocation)
			}
			// Fixture wiring, not a score assertion: each mapping must
			// resolve to a real effect of its target — a typo'd
			// SideEffectType would silently map nothing and degenerate
			// this report to 0% coverage.
			if r.ContractCoverage.Percentage != 50 {
				t.Errorf("iteration %d: reports[%d] (%s): ContractCoverage.Percentage = %v, want 50 (fixture wiring: 1 of 2 contractual effects asserted)", iteration, i, r.TestLocation, r.ContractCoverage.Percentage)
			}
		}

		// Byte-identical JSON across iterations: any order dependence
		// anywhere on the reports path — including the same-name tie —
		// surfaces here as a marshaled diff.
		reportsJSON, err := json.Marshal(reports)
		if err != nil {
			t.Fatalf("iteration %d: marshal reports: %v", iteration, err)
		}
		if iteration == 0 {
			firstJSON = reportsJSON
		} else if !bytes.Equal(reportsJSON, firstJSON) {
			t.Fatalf("iteration %d: reports JSON differs from the first iteration\nfirst: %s\ngot:   %s",
				iteration, firstJSON, reportsJSON)
		}
	}
}

// TestBuildQualityFromMappings_EqualPercentageWorstCoverageStableOrder
// pins the WorstCoverageTests tie-break (design D4; QEX-FR-001,
// "Worst-coverage-tests ties are stably ordered"). Two non-sentinel test
// functions — distinct names, distinct files, distinct targets — each
// cover exactly 1 of 2 contractual effects, so both percentages are the
// identical expression float64(1)*100.0/float64(2): the primary sort key
// ties exactly, and only (TestFunction, TestLocation) can order the pair.
//
// The fixture is shaped so a wrong tie-break fails:
//   - the two names and locations order OPPOSITELY (TestDeposit lives in
//     src/zz_deposit_test.ts, TestWithdraw in src/aa_withdraw_test.ts), so
//     a tie-break that dropped the name key and fell through to location
//     alone would emit TestWithdraw first and fail the pin;
//   - the mappings slice lists TestWithdraw first, so an implementation
//     preserving input order instead of sorting fails too;
//   - both test files are in the testFiles set while both tests union
//     non-empty effects, so the reports are non-sentinel under the
//     strictest form of the sentinel rule (a recognized test file whose
//     effects exist) — asserted below, because buildQualitySummary drops
//     no-contract-expected reports from WorstCoverageTests and a sentinel
//     fixture would silently vacate the ordering assertion.
//
// Every iteration must hold the exact (Percentage, TestFunction,
// TestLocation) sequence — TestDeposit (zz) first, then TestWithdraw (aa),
// the name tie-break overriding the reversed locations — and the marshaled
// summary JSON must be byte-identical to the first iteration's. (For two
// tied reports the pre-change percentage-only sort happened to preserve
// the name-sorted reports order — insertion sort is stable at this size —
// so this test's value is the contract pin: it fails any comparator that
// drops or reorders the tie-break keys, and any order dependence
// reintroduced on the summary path. The historical randomized ordering
// required same-name ties, which the test above regresses.)
func TestBuildQualityFromMappings_EqualPercentageWorstCoverageStableOrder(t *testing.T) {
	mappings := []protocol.AssertionMappingData{
		{
			TestFunction:      "TestWithdraw",
			TestFile:          "src/aa_withdraw_test.ts",
			AssertionLocation: "src/aa_withdraw_test.ts:18",
			AssertionType:     "error_check",
			TargetFunction:    "withdraw",
			TargetPackage:     "accounts",
			SideEffectType:    "ErrorReturn",
			Confidence:        90,
		},
		{
			TestFunction:      "TestDeposit",
			TestFile:          "src/zz_deposit_test.ts",
			AssertionLocation: "src/zz_deposit_test.ts:27",
			AssertionType:     "equality",
			TargetFunction:    "deposit",
			TargetPackage:     "accounts",
			SideEffectType:    "DatabaseWrite",
			Confidence:        85,
		},
	}
	results := []taxonomy.AnalysisResult{
		{
			Target: taxonomy.FunctionTarget{
				Package:   "accounts",
				Function:  "withdraw",
				Signature: "func withdraw(acct *Account, amount int) error",
				Location:  "src/accounts.ts:40",
			},
			SideEffects: []taxonomy.SideEffect{
				contractualEffect("tb-wd-err", taxonomy.ErrorReturn, taxonomy.TierP0, "src/accounts.ts:41", "returns an insufficient-funds error"),
				contractualEffect("tb-wd-cache", taxonomy.MapMutation, taxonomy.TierP1, "src/accounts.ts:42", "updates the balance cache map"),
			},
		},
		{
			Target: taxonomy.FunctionTarget{
				Package:   "accounts",
				Function:  "deposit",
				Signature: "func deposit(acct *Account, amount int) error",
				Location:  "src/accounts.ts:12",
			},
			SideEffects: []taxonomy.SideEffect{
				contractualEffect("tb-dep-write", taxonomy.DatabaseWrite, taxonomy.TierP2, "src/accounts.ts:13", "persists the new balance"),
				contractualEffect("tb-dep-notify", taxonomy.ChannelSend, taxonomy.TierP1, "src/accounts.ts:14", "notifies the deposit listener"),
			},
		},
	}
	// Both files are known test files; the reports stay non-sentinel
	// because each test's unioned target effects are non-empty.
	testFiles := map[string]bool{
		"src/aa_withdraw_test.ts": true,
		"src/zz_deposit_test.ts":  true,
	}

	// The exact expected worst-tests sequence: percentages tie at 50, so
	// the name tie-break decides — TestDeposit before TestWithdraw — even
	// though TestDeposit's location sorts last.
	wantWorst := []struct {
		testFunction string
		testLocation string
	}{
		{"TestDeposit", "src/zz_deposit_test.ts"},
		{"TestWithdraw", "src/aa_withdraw_test.ts"},
	}

	const iterations = 25
	var firstSummaryJSON []byte
	for iteration := 0; iteration < iterations; iteration++ {
		reports, summary := BuildQualityFromMappings(mappings, results, testFiles)
		if len(reports) != len(wantWorst) {
			t.Fatalf("iteration %d: got %d reports, want %d", iteration, len(reports), len(wantWorst))
		}

		// GIVEN verification: both reports are non-sentinel and both
		// percentages are exactly 50 — the tie this test exists to pin.
		// A sentinel report would be excluded from WorstCoverageTests
		// and silently vacate the ordering assertion; a non-tied
		// percentage would order the pair without exercising the
		// tie-break at all.
		for i, r := range reports {
			if r.ContractCoverage.NoContractExpected {
				t.Fatalf("iteration %d: reports[%d] (%s) is a no-contract-expected sentinel — the fixture requires non-sentinel reports",
					iteration, i, r.TestFunction)
			}
			if r.ContractCoverage.Percentage != 50 {
				t.Fatalf("iteration %d: reports[%d] (%s): ContractCoverage.Percentage = %v, want 50 (fixture wiring: 1 of 2 contractual effects asserted, and the tie must be exact)",
					iteration, i, r.TestFunction, r.ContractCoverage.Percentage)
			}
		}

		// The reports slice carries the same total order: the names
		// differ, so (TestFunction, TestLocation) sorts TestDeposit
		// first here too.
		if reports[0].TestFunction != "TestDeposit" || reports[1].TestFunction != "TestWithdraw" {
			t.Errorf("iteration %d: reports order = [%s, %s], want [TestDeposit, TestWithdraw]",
				iteration, reports[0].TestFunction, reports[1].TestFunction)
		}

		worst := summary.WorstCoverageTests
		if len(worst) != len(wantWorst) {
			t.Fatalf("iteration %d: summary.WorstCoverageTests holds %d entries, want %d",
				iteration, len(worst), len(wantWorst))
		}
		for i, want := range wantWorst {
			w := worst[i]
			if w.TestFunction != want.testFunction {
				t.Errorf("iteration %d: WorstCoverageTests[%d].TestFunction = %q, want %q — equal percentages must tie-break by test function name",
					iteration, i, w.TestFunction, want.testFunction)
			}
			if w.TestLocation != want.testLocation {
				t.Errorf("iteration %d: WorstCoverageTests[%d].TestLocation = %q, want %q",
					iteration, i, w.TestLocation, want.testLocation)
			}
			if w.ContractCoverage.Percentage != 50 {
				t.Errorf("iteration %d: WorstCoverageTests[%d].ContractCoverage.Percentage = %v, want 50 (the tied percentage)",
					iteration, i, w.ContractCoverage.Percentage)
			}
		}

		// Byte-identical summary JSON across iterations: the summary
		// embeds the full worst-tests reports, so any order dependence
		// on the summary path surfaces here as a marshaled diff.
		summaryJSON, err := json.Marshal(summary)
		if err != nil {
			t.Fatalf("iteration %d: marshal summary: %v", iteration, err)
		}
		if iteration == 0 {
			firstSummaryJSON = summaryJSON
		} else if !bytes.Equal(summaryJSON, firstSummaryJSON) {
			t.Fatalf("iteration %d: summary JSON differs from the first iteration\nfirst: %s\ngot:   %s",
				iteration, firstSummaryJSON, summaryJSON)
		}
	}
}

// ---------------------------------------------------------------------------
// Task 4.4 gap-free omission test (QEX-FR-002, spec.md:113)
// ---------------------------------------------------------------------------

// TestBuildQualityFromMappings_GapFreeReportOmitsGapTargets pins the spec
// MUST at specs/quality-external-analyzer/spec.md:113 — "gap_targets MUST
// be omitted from JSON when there are no gaps" — on the actual
// external-analyzer path, not on a hand-built struct. The fixture is
// deliberately MULTI-target: a test whose mappings reference more than one
// target is the only shape where GapTargets would ever be populated (the
// adapter's ownerByEffectID/targetByFunc join machinery is fully in play),
// so a gap-free multi-target report exercises the omission where it is
// least trivial. Every contractual effect of both targets is asserted, so
// the union holds a real three-effect contract with zero gaps.
//
// Per the strengthened spec-review adjudication (iteration 3), the test
// asserts the gap_targets key is ABSENT from the marshaled bytes — not
// merely empty. The document is marshaled through quality.WriteJSON — the
// exact {quality_reports, quality_summary} shape the embedded QualitySchema
// describes, i.e. the same document shape TestQualitySchema_ValidatesGapTargets
// in internal/report validates against the schema.
func TestBuildQualityFromMappings_GapFreeReportOmitsGapTargets(t *testing.T) {
	// One test function whose mappings reference two targets, app.parse
	// and store.save. Each mapping's SideEffectType is distinct within
	// its target, so findSideEffectID resolves every mapping to a
	// distinct contractual effect — all effects asserted, no gaps.
	mappings := []protocol.AssertionMappingData{
		{
			TestFunction:      "TestSyncAll",
			TestFile:          "src/sync_test.ts",
			AssertionLocation: "src/sync_test.ts:12",
			AssertionType:     "equality",
			TargetFunction:    "parse",
			TargetPackage:     "app",
			SideEffectType:    "ReturnValue",
			Confidence:        90,
		},
		{
			TestFunction:      "TestSyncAll",
			TestFile:          "src/sync_test.ts",
			AssertionLocation: "src/sync_test.ts:13",
			AssertionType:     "error_check",
			TargetFunction:    "parse",
			TargetPackage:     "app",
			SideEffectType:    "ErrorReturn",
			Confidence:        90,
		},
		{
			TestFunction:      "TestSyncAll",
			TestFile:          "src/sync_test.ts",
			AssertionLocation: "src/sync_test.ts:14",
			AssertionType:     "equality",
			TargetFunction:    "save",
			TargetPackage:     "store",
			SideEffectType:    "DatabaseWrite",
			Confidence:        85,
		},
	}
	results := []taxonomy.AnalysisResult{
		{
			Target: taxonomy.FunctionTarget{
				Package:   "app",
				Function:  "parse",
				Signature: "func parse(src string) (Row, error)",
				Location:  "src/parse.ts:10",
			},
			SideEffects: []taxonomy.SideEffect{
				contractualEffect("gf-parse-ret", taxonomy.ReturnValue, taxonomy.TierP0, "src/parse.ts:11", "returns the parsed row"),
				contractualEffect("gf-parse-err", taxonomy.ErrorReturn, taxonomy.TierP0, "src/parse.ts:12", "returns a parse error"),
			},
		},
		{
			Target: taxonomy.FunctionTarget{
				Package:   "store",
				Function:  "save",
				Signature: "func save(row Row) error",
				Location:  "src/store.ts:20",
			},
			SideEffects: []taxonomy.SideEffect{
				contractualEffect("gf-save-write", taxonomy.DatabaseWrite, taxonomy.TierP2, "src/store.ts:21", "persists the row"),
			},
		},
	}

	reports, summary := BuildQualityFromMappings(mappings, results, nil)
	if len(reports) != 1 {
		t.Fatalf("got %d reports, want 1", len(reports))
	}
	cc := reports[0].ContractCoverage

	// GIVEN verification — the report is genuinely gap-free but holds a
	// real contract: three contractual effects across two targets, all
	// asserted. This guards the vacuous pass: an empty-effects
	// (no-contract-expected sentinel) report would trivially omit
	// gap_targets without exercising the omission the spec mandates.
	if cc.NoContractExpected {
		t.Fatal("report is a no-contract-expected sentinel — the fixture requires a real contract")
	}
	if cc.TotalContractual != 3 || cc.CoveredCount != 3 {
		t.Fatalf("ContractCoverage = %d/%d, want 3/3 (every contractual effect of both targets asserted)",
			cc.CoveredCount, cc.TotalContractual)
	}
	if cc.Percentage != 100 {
		t.Fatalf("ContractCoverage.Percentage = %v, want 100", cc.Percentage)
	}
	if len(cc.Gaps) != 0 {
		t.Fatalf("len(Gaps) = %d, want 0 (gap-free fixture)", len(cc.Gaps))
	}
	if len(cc.GapHints) != 0 {
		t.Fatalf("len(GapHints) = %d, want 0 (index-parallel to the empty Gaps)", len(cc.GapHints))
	}

	// The omission itself, in memory: the external-analyzer path leaves
	// GapTargets empty when ComputeContractCoverage returns no gaps, even
	// though this fixture's multi-target join built the full
	// ownerByEffectID/targetByFunc machinery (design D2's guard is
	// len(cc.Gaps) > 0, not "the test referenced multiple targets").
	if len(cc.GapTargets) != 0 {
		t.Fatalf("len(GapTargets) = %d, want 0 — gap_targets MUST stay empty when there are no gaps (spec.md:113)",
			len(cc.GapTargets))
	}

	// And in the marshaled document: quality.WriteJSON emits the exact
	// {quality_reports, quality_summary} shape the embedded QualitySchema
	// describes (including the worst_coverage_tests embeds of the same
	// reports). gap_targets must be ABSENT from the bytes — key absence,
	// not a present-but-empty array.
	var doc bytes.Buffer
	if err := quality.WriteJSON(&doc, reports, summary); err != nil {
		t.Fatalf("quality.WriteJSON: %v", err)
	}
	if strings.Contains(doc.String(), "gap_targets") {
		t.Errorf("gap-free quality JSON must omit the gap_targets key entirely; document contains it:\n%s", doc.String())
	}

	// Precise key-absence check on the report's contract_coverage object
	// — the exact object the schema's ContractCoverage definition governs.
	var parsed struct {
		Reports []map[string]interface{} `json:"quality_reports"`
	}
	if err := json.Unmarshal(doc.Bytes(), &parsed); err != nil {
		t.Fatalf("parse marshaled quality JSON: %v\n document:\n%s", err, doc.String())
	}
	if len(parsed.Reports) != 1 {
		t.Fatalf("marshaled document holds %d quality_reports, want 1", len(parsed.Reports))
	}
	contractCoverage, ok := parsed.Reports[0]["contract_coverage"].(map[string]interface{})
	if !ok {
		t.Fatalf("quality_reports[0].contract_coverage is not an object: %T",
			parsed.Reports[0]["contract_coverage"])
	}
	if _, ok := contractCoverage["gap_targets"]; ok {
		t.Errorf("contract_coverage must not carry a gap_targets key when there are no gaps (spec.md:113), got: %v",
			contractCoverage["gap_targets"])
	}
}

// TestBuildQualityFromMappings_DuplicateEffectIDFirstWins pins task 4.6(a)
// (design D1/D2/D5; spec.md:116-126, "Malformed analyzer input degrades
// deterministically"): when analyzer data emits the SAME side-effect ID from
// two different functions, the first-wins join must stay deterministic AND
// its winner must be derivable from the sorted assembly — the
// lexicographically-first (package, function) key — never an incidental
// slice order.
//
// The fixture is shaped so no incidental order can masquerade as the winner:
//   - the results slice lists zeta.DoThing FIRST and alpha.MakeThing SECOND,
//     while ("alpha", "MakeThing") < ("zeta", "DoThing") in (package,
//     function) sort order — appearance order points at the loser;
//   - the mappings slice likewise lists zeta's mapping first, so the
//     report-level primary target is zeta.DoThing — a renderer fallback to
//     the report target cannot masquerade as gap attribution;
//   - both functions contribute an effect with the duplicated ID
//     "dup-se-shared", and the two copies carry distinct locations and
//     descriptions so the surviving union content identifies the winner.
//
// Design D1 assembles the union over targets sorted by (package, function)
// behind a seen[e.ID] guard, and D2 builds the ownerByEffectID index in that
// same pass, so the lexicographically-first function's copy enters the union
// and owns the index slot; later copies are dropped by the seen guard. The
// exact pinned winner below therefore follows from D1+D2 alone.
//
// The scenario's sibling malformed shape — a gap whose effect ID has NO
// index entry — is unreachable through BuildQualityFromMappings: the index
// is built in the same loop that assembles the union the gaps are drawn
// from, so the join is total by construction (a gap's effect was necessarily
// unioned, and every unioned effect set its index entry). The zero-valued
// GapTargets entry a defensive miss would leave is pinned end-to-end at the
// renderer boundary instead, where the shape can be constructed directly:
// TestRenderMarkdown_GapRowsMalformedGapTargets,
// TestWriteText_GapRowsMalformedGapTargets, and
// TestWriteHTML_GapRowsMalformedGapTargets.
func TestBuildQualityFromMappings_DuplicateEffectIDFirstWins(t *testing.T) {
	// One test whose mappings reference both functions; the zeta mapping is
	// listed first so the report's primary target is zeta.DoThing.
	mappings := []protocol.AssertionMappingData{
		{
			TestFunction:      "TestSharedContract",
			TestFile:          "src/shared_test.ts",
			AssertionLocation: "src/shared_test.ts:10",
			AssertionType:     "error_check",
			TargetFunction:    "DoThing",
			TargetPackage:     "zeta",
			SideEffectType:    "ErrorReturn", // asserts zeta's dup-zeta-err
			Confidence:        90,
		},
		{
			TestFunction:      "TestSharedContract",
			TestFile:          "src/shared_test.ts",
			AssertionLocation: "src/shared_test.ts:11",
			AssertionType:     "equality",
			TargetFunction:    "MakeThing",
			TargetPackage:     "alpha",
			SideEffectType:    "ReturnValue", // asserts alpha's dup-alpha-ret
			Confidence:        85,
		},
	}
	// The results slice deliberately reverses the sort order: zeta appears
	// first, but ("alpha", "MakeThing") sorts before ("zeta", "DoThing").
	// Each function contributes an asserted unique effect plus a copy of the
	// duplicated-ID effect; the two shared-ID copies carry distinct
	// locations and descriptions so the union content identifies which copy
	// survived.
	results := []taxonomy.AnalysisResult{
		{
			Target: taxonomy.FunctionTarget{
				Package:   "zeta",
				Function:  "DoThing",
				Signature: "func DoThing(row Row) error",
				Location:  "src/zeta.ts:40",
			},
			SideEffects: []taxonomy.SideEffect{
				contractualEffect("dup-se-shared", taxonomy.MapMutation, taxonomy.TierP1, "src/zeta.ts:41", "zeta's copy of the shared effect"),
				contractualEffect("dup-zeta-err", taxonomy.ErrorReturn, taxonomy.TierP0, "src/zeta.ts:42", "returns a zeta error"),
			},
		},
		{
			Target: taxonomy.FunctionTarget{
				Package:   "alpha",
				Function:  "MakeThing",
				Signature: "func MakeThing(row Row) (Row, error)",
				Location:  "src/alpha.ts:30",
			},
			SideEffects: []taxonomy.SideEffect{
				contractualEffect("dup-alpha-ret", taxonomy.ReturnValue, taxonomy.TierP0, "src/alpha.ts:31", "returns the made thing"),
				contractualEffect("dup-se-shared", taxonomy.MapMutation, taxonomy.TierP1, "src/alpha.ts:32", "alpha's copy of the shared effect"),
			},
		},
	}

	// The exact pinned winner: the lexicographically-first (package,
	// function) key — alpha.MakeThing — whose verbatim FunctionTarget must
	// land in GapTargets[0]. Derived from D1's sorted assembly plus D2's
	// index construction, not from any slice order above.
	wantWinner := taxonomy.FunctionTarget{
		Package:   "alpha",
		Function:  "MakeThing",
		Signature: "func MakeThing(row Row) (Row, error)",
		Location:  "src/alpha.ts:30",
	}

	const iterations = 25
	var firstJSON []byte
	for iteration := 0; iteration < iterations; iteration++ {
		reports, _ := BuildQualityFromMappings(mappings, results, nil)
		if len(reports) != 1 {
			t.Fatalf("iteration %d: got %d reports, want 1", iteration, len(reports))
		}
		r := reports[0]

		// Wiring check: the report-level target is the mappings-first
		// function (zeta.DoThing), so the gap-owner pin below cannot pass
		// through a renderer fallback to the report target.
		if r.TargetFunction.Package != "zeta" || r.TargetFunction.Function != "DoThing" {
			t.Fatalf("iteration %d: report target = %s/%s, want zeta/DoThing (the mappings-first primary target)",
				iteration, r.TargetFunction.Package, r.TargetFunction.Function)
		}

		cc := r.ContractCoverage
		// GIVEN verification — three contractual effects across the two
		// functions, two asserted, so the duplicated shared effect is the
		// one gap; a vacuous empty-union fixture would not exercise the
		// first-wins resolution at all.
		if cc.TotalContractual != 3 || cc.CoveredCount != 2 {
			t.Fatalf("iteration %d: ContractCoverage = %d/%d, want 2/3 (one gap: the duplicated shared effect)",
				iteration, cc.CoveredCount, cc.TotalContractual)
		}
		if len(cc.Gaps) != 1 {
			t.Fatalf("iteration %d: len(Gaps) = %d, want 1", iteration, len(cc.Gaps))
		}
		if len(cc.GapTargets) != len(cc.Gaps) {
			t.Fatalf("iteration %d: len(GapTargets) = %d, want %d (index-parallel to Gaps)",
				iteration, len(cc.GapTargets), len(cc.Gaps))
		}

		// The surviving union content is the sorted-first function's copy —
		// alpha's location and description, never zeta's.
		got := cc.Gaps[0]
		if got.ID != "dup-se-shared" || got.Location != "src/alpha.ts:32" || got.Description != "alpha's copy of the shared effect" {
			t.Errorf("iteration %d: Gaps[0] = ID %q at %q (%q), want the alpha copy: ID %q at %q (%q) — the duplicated effect ID must resolve first-wins to the sorted-first function's content",
				iteration, got.ID, got.Location, got.Description,
				"dup-se-shared", "src/alpha.ts:32", "alpha's copy of the shared effect")
		}

		// The attribution pin: GapTargets[0] is the winner's verbatim
		// FunctionTarget — derivable from the (package, function) sort key
		// alone, not from the results-slice order (zeta first) or the
		// mappings order (zeta first).
		if cc.GapTargets[0] != wantWinner {
			t.Errorf("iteration %d: GapTargets[0] = %+v, want the lexicographically-first (package, function) key %+v — the duplicated effect ID %q must resolve first-wins to alpha.MakeThing, not the results-slice-first zeta.DoThing",
				iteration, cc.GapTargets[0], wantWinner, "dup-se-shared")
		}

		// Byte-identity across iterations: the first-wins join must be
		// deterministic, not merely stable within one draw of Go's map
		// iteration order.
		current, err := json.Marshal(reports)
		if err != nil {
			t.Fatalf("iteration %d: marshal reports: %v", iteration, err)
		}
		if iteration == 0 {
			firstJSON = current
			continue
		}
		if !bytes.Equal(firstJSON, current) {
			t.Fatalf("iteration %d: reports JSON changed across identical builds:\nfirst:\n%s\ncurrent:\n%s",
				iteration, firstJSON, current)
		}
	}
}

// TestBuildQualityFromMappings_SamePackageTargetsUnionOrder pins the
// target sort's function-name tie-break (task 6.5 coverage ratchet,
// design D1): when one test's mappings reference two targets in the SAME
// package, the union must visit them in (package, function) order — the
// sort's second arm — with gaps, hints, and per-gap owners inheriting
// that order. The fixture makes results-slice order, effect-ID order,
// and effect-location order all disagree with the function-name order,
// so only the tie-break produces the pinned gap sequence.
func TestBuildQualityFromMappings_SamePackageTargetsUnionOrder(t *testing.T) {
	// One test whose mappings reference both same-package functions. The
	// mappings list zulu first so the report's primary target is app.zulu
	// — the gap-order pin below therefore cannot pass through any
	// primary-target fallback; only the sorted union order produces it.
	mappings := []protocol.AssertionMappingData{
		{
			TestFunction:      "TestSharedPackage",
			TestFile:          "src/shared_pkg_test.ts",
			AssertionLocation: "src/shared_pkg_test.ts:10",
			AssertionType:     "error_check",
			TargetFunction:    "zulu",
			TargetPackage:     "app",
			SideEffectType:    "ErrorReturn", // asserts se-err-zulu
			Confidence:        90,
		},
		{
			TestFunction:      "TestSharedPackage",
			TestFile:          "src/shared_pkg_test.ts",
			AssertionLocation: "src/shared_pkg_test.ts:11",
			AssertionType:     "error_check",
			TargetFunction:    "alpha",
			TargetPackage:     "app",
			SideEffectType:    "ErrorReturn", // asserts se-err-alpha
			Confidence:        90,
		},
	}
	// The results slice deliberately lists zulu FIRST — the reverse of
	// the (package, function) sort order — and each target's gap effect
	// carries an ID and location chosen so both lexicographic orders
	// also disagree with the function-name order: an implementation
	// visiting targets in results order, or ordering the union by effect
	// ID or location, emits a different gap sequence than the pinned one.
	results := []taxonomy.AnalysisResult{
		{
			Target: taxonomy.FunctionTarget{
				Package:   "app",
				Function:  "zulu",
				Signature: "func zulu(row Row) error",
				Location:  "src/aaa.ts:40",
			},
			SideEffects: []taxonomy.SideEffect{
				contractualEffect("se-err-zulu", taxonomy.ErrorReturn, taxonomy.TierP0, "src/aaa.ts:41", "returns a zulu error"),
				contractualEffect("se-a-gap-zulu", taxonomy.PointerArgMutation, taxonomy.TierP0, "src/aaa.ts:42", "mutates zulu's argument"),
			},
		},
		{
			Target: taxonomy.FunctionTarget{
				Package:   "app",
				Function:  "alpha",
				Signature: "func alpha(row Row) error",
				Location:  "src/zzz.ts:30",
			},
			SideEffects: []taxonomy.SideEffect{
				contractualEffect("se-err-alpha", taxonomy.ErrorReturn, taxonomy.TierP0, "src/zzz.ts:31", "returns an alpha error"),
				contractualEffect("se-z-gap-alpha", taxonomy.PointerArgMutation, taxonomy.TierP0, "src/zzz.ts:32", "mutates alpha's argument"),
			},
		},
	}

	// The pinned gap sequence: all of the function-name-first target's
	// (alpha's) unasserted contractual effects, then zulu's, each gap
	// attributed to the same-package function that contributed it.
	wantGapIDs := []string{"se-z-gap-alpha", "se-a-gap-zulu"}
	wantOwners := []string{"alpha", "zulu"}

	const iterations = 25
	var firstJSON []byte
	for iteration := 0; iteration < iterations; iteration++ {
		reports, _ := BuildQualityFromMappings(mappings, results, nil)
		if len(reports) != 1 {
			t.Fatalf("iteration %d: got %d reports, want 1", iteration, len(reports))
		}
		cc := reports[0].ContractCoverage

		// GIVEN verification — four contractual effects across the two
		// same-package targets, two asserted, so exactly one gap per
		// target survives to expose the union's visiting order.
		if cc.TotalContractual != 4 || cc.CoveredCount != 2 {
			t.Fatalf("iteration %d: ContractCoverage = %d/%d, want 2/4 (one gap per target)",
				iteration, cc.CoveredCount, cc.TotalContractual)
		}
		gotGapIDs := make([]string, len(cc.Gaps))
		for i, g := range cc.Gaps {
			gotGapIDs[i] = g.ID
		}
		if !slices.Equal(gotGapIDs, wantGapIDs) {
			t.Errorf("iteration %d: gap effect IDs = %v, want %v — same-package targets must be visited in function-name order (alpha before zulu), not results-slice, effect-ID, or effect-location order",
				iteration, gotGapIDs, wantGapIDs)
		}
		if len(cc.GapTargets) != len(cc.Gaps) {
			t.Fatalf("iteration %d: len(GapTargets) = %d, want %d (index-parallel to Gaps)",
				iteration, len(cc.GapTargets), len(cc.Gaps))
		}
		for i, owner := range wantOwners {
			if cc.GapTargets[i].Package != "app" || cc.GapTargets[i].Function != owner {
				t.Errorf("iteration %d: GapTargets[%d] = %s/%s, want app/%s — each gap's owner must be the same-package function that contributed it",
					iteration, i, cc.GapTargets[i].Package, cc.GapTargets[i].Function, owner)
			}
		}

		// Byte-identity across iterations: the union order must come from
		// the sort, not from any one draw of Go's map iteration order
		// over targetSet.
		current, err := json.Marshal(reports)
		if err != nil {
			t.Fatalf("iteration %d: marshal reports: %v", iteration, err)
		}
		if iteration == 0 {
			firstJSON = current
			continue
		}
		if !bytes.Equal(firstJSON, current) {
			t.Fatalf("iteration %d: reports JSON changed across identical builds:\nfirst:\n%s\ncurrent:\n%s",
				iteration, firstJSON, current)
		}
	}
}
