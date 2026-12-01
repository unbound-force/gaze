package adapter

import (
	"context"
	"sort"

	"github.com/unbound-force/gaze/v2/internal/protocol"
	"github.com/unbound-force/gaze/v2/internal/quality"
	"github.com/unbound-force/gaze/v2/internal/taxonomy"
)

// BuildQualityFromMappings converts external analyzer test_mapping
// data and side effect analysis results into quality reports suitable
// for the quality command output. This bypasses the Go-specific
// quality.Assess pipeline entirely — the external analyzer provides
// pre-computed assertion mappings via the test_mapping protocol
// method.
//
// Design decision D1: Build quality reports from test_mapping data
// directly, reusing quality.ComputeContractCoverage for the metric
// computation.
//
// Design decision D2 (external-analyzer-quality-gap-order-is-n): each
// report's ContractCoverage.GapTargets is index-parallel to its Gaps
// slice — whenever gaps exist, len(GapTargets) == len(Gaps), and
// entry i identifies the target function that owns Gaps[i]'s effect.
// Owners are joined through an effect-ID index built while the
// unioned effect list is assembled; GapTargets stays nil when there
// are no gaps, and the Go-native quality path never populates it.
//
// AssertionDetectionConfidence is computed as a proxy: the fraction of
// this test's emitted mapping rows with a recognized (non-empty)
// AssertionType. This is NOT identical to the Go-native
// quality.computeDetectionConfidence denominator, which counts all
// detected assertion sites (the external protocol does not expose that
// count). See classificationConfidence.
func BuildQualityFromMappings(
	mappings []protocol.AssertionMappingData,
	results []taxonomy.AnalysisResult,
	testFiles map[string]bool,
) ([]taxonomy.QualityReport, *taxonomy.PackageSummary) {
	type funcKey struct {
		pkg      string
		function string
	}

	// Group side effects by target function. targetByFunc keeps each
	// key's full FunctionTarget, first result wins — a generalization
	// of the location-only projection it replaces, so the per-gap
	// attribution below can name the owning function without a second
	// pass over results.
	effectsByFunc := make(map[funcKey][]taxonomy.SideEffect)
	targetByFunc := make(map[funcKey]taxonomy.FunctionTarget)
	for _, r := range results {
		key := funcKey{pkg: r.Target.Package, function: r.Target.Function}
		effectsByFunc[key] = append(effectsByFunc[key], r.SideEffects...)
		if _, ok := targetByFunc[key]; !ok {
			targetByFunc[key] = r.Target
		}
	}

	// Group mappings by test function.
	type testKey struct {
		testFunction string
		testFile     string
	}
	mappingsByTest := make(map[testKey][]protocol.AssertionMappingData)
	for _, m := range mappings {
		key := testKey{testFunction: m.TestFunction, testFile: m.TestFile}
		mappingsByTest[key] = append(mappingsByTest[key], m)
	}

	// Build one QualityReport per test function.
	var reports []taxonomy.QualityReport

	for tk, testMappings := range mappingsByTest {
		// Collect all distinct target functions referenced by this
		// test's mappings. A single test may assert effects across
		// multiple targets (e.g., integration tests).
		targetSet := make(map[funcKey]struct{})
		for _, m := range testMappings {
			targetSet[funcKey{pkg: m.TargetPackage, function: m.TargetFunction}] = struct{}{}
		}

		// Union side effects across all referenced targets so that
		// contract coverage considers the full effect surface the
		// test exercises, not just the first target. Targets are
		// visited in sorted (package, function) order rather than
		// map order: Go randomizes map iteration, and gaps, gap
		// hints, and ambiguous effects inherit this union's order,
		// so identical input must produce identical reports
		// (external-analyzer-quality-gap-order-is-n, design D1).
		// The sort is total by construction — funcKey is exactly
		// the (package, function) pair and targetSet holds no
		// duplicate keys — so sort.Slice's instability cannot
		// reorder tied entries.
		targets := make([]funcKey, 0, len(targetSet))
		for fk := range targetSet {
			targets = append(targets, fk)
		}
		sort.Slice(targets, func(i, j int) bool {
			if targets[i].pkg != targets[j].pkg {
				return targets[i].pkg < targets[j].pkg
			}
			return targets[i].function < targets[j].function
		})
		var effects []taxonomy.SideEffect
		seen := make(map[string]bool)
		// ownerByEffectID joins each unioned effect back to the target
		// whose effectsByFunc entry contributed it, for the per-gap
		// attribution below. The dedup guard makes the index
		// first-wins: a malformed analyzer reusing an effect ID across
		// functions attributes it to whichever target the union took
		// it from, so the join stays deterministic (design D2).
		ownerByEffectID := make(map[string]funcKey)
		for _, fk := range targets {
			for _, e := range effectsByFunc[fk] {
				if !seen[e.ID] {
					seen[e.ID] = true
					effects = append(effects, e)
					ownerByEffectID[e.ID] = fk
				}
			}
		}

		// Use the first target as the primary for the report's
		// TargetFunction metadata (display purposes only).
		primaryTarget := funcKey{
			pkg:      testMappings[0].TargetPackage,
			function: testMappings[0].TargetFunction,
		}

		// Convert protocol mappings to taxonomy mappings for this
		// test function.
		var taxonomyMappings []taxonomy.AssertionMapping
		for _, m := range testMappings {
			fk := funcKey{pkg: m.TargetPackage, function: m.TargetFunction}
			taxonomyMappings = append(taxonomyMappings, taxonomy.AssertionMapping{
				AssertionLocation: m.AssertionLocation,
				AssertionType:     taxonomy.AssertionType(m.AssertionType),
				SideEffectID:      findSideEffectID(effectsByFunc[fk], m.SideEffectType),
				Confidence:        m.Confidence,
			})
		}

		// Compute contract coverage using the shared quality function.
		cc := quality.ComputeContractCoverage(effects, taxonomyMappings)

		// Attribute each gap to its owning function: join the gap's
		// effect ID through ownerByEffectID to targetByFunc (design
		// D2). The join is total by construction — every gap is an
		// element of effects, and every element of effects entered
		// the union through exactly one effectsByFunc entry — so
		// GapTargets lands index-parallel to Gaps. A defensive miss
		// leaves a zero FunctionTarget, which renderers handle via
		// their Function != "" fallback.
		if len(cc.Gaps) > 0 {
			cc.GapTargets = make([]taxonomy.FunctionTarget, len(cc.Gaps))
			for i, gap := range cc.Gaps {
				if fk, ok := ownerByEffectID[gap.ID]; ok {
					cc.GapTargets[i] = targetByFunc[fk]
				}
			}
		}

		// No-contract-expected sentinel: a test function targeting a
		// confirmed test file (via discover) whose unioned target effects
		// are empty has no production contract to assert on. Distinguish it
		// from a production function whose contract is genuinely unasserted.
		// This boundary assumes the analyzer classifies test files accurately.
		if len(effects) == 0 && isTestFile(tk.testFile, testFiles) {
			cc.NoContractExpected = true
			cc.Reason = taxonomy.ContractCoverageReasonNoTargetEffects
		}

		// Compute over-specification: assertions on incidental effects.
		overSpec := computeOverSpecification(effects, taxonomyMappings)

		// Collect ambiguous effects.
		var ambiguousEffects []taxonomy.SideEffect
		for _, e := range effects {
			if e.Classification != nil && e.Classification.Label == taxonomy.Ambiguous {
				ambiguousEffects = append(ambiguousEffects, e)
			}
		}

		// Collect unmapped assertions (those with empty SideEffectID).
		var unmapped []taxonomy.AssertionMapping
		for _, m := range taxonomyMappings {
			if m.SideEffectID == "" {
				unmapped = append(unmapped, m)
			}
		}

		report := taxonomy.QualityReport{
			TestFunction: tk.testFunction,
			TestLocation: tk.testFile,
			// Package and Function stay sourced from the mapping, with
			// only Location borrowed from the first analysis result
			// for the primary target — the pre-change projection, now
			// via the generalized map. Using the full targetByFunc
			// entry here would also populate Receiver and Signature,
			// changing the report JSON beyond this change's scope.
			TargetFunction: taxonomy.FunctionTarget{
				Package:  primaryTarget.pkg,
				Function: primaryTarget.function,
				Location: targetByFunc[primaryTarget].Location,
			},
			ContractCoverage:             cc,
			OverSpecification:            overSpec,
			AmbiguousEffects:             ambiguousEffects,
			UnmappedAssertions:           unmapped,
			AssertionCount:               len(testMappings),
			AssertionDetectionConfidence: classificationConfidence(testMappings),
		}
		reports = append(reports, report)
	}

	// Sort reports by (test function, test location) — the report's
	// identity pair — for a total, deterministic order. The pre-sort
	// order comes from mappingsByTest map iteration and sort.Slice is
	// unstable, so two same-named tests in different files could
	// otherwise swap between runs. The pair is unique per report —
	// mappingsByTest groups by exactly (test function, test file) — so
	// no two distinct reports tie and the order is total
	// (external-analyzer-quality-gap-order-is-n, design D4).
	sort.Slice(reports, func(i, j int) bool {
		if reports[i].TestFunction != reports[j].TestFunction {
			return reports[i].TestFunction < reports[j].TestFunction
		}
		return reports[i].TestLocation < reports[j].TestLocation
	})

	summary := buildQualitySummary(reports)
	summary.ClassificationCounts = countClassifications(results)
	return reports, summary
}

// computeOverSpecification counts assertions that target incidental
// side effects. An assertion is "over-specified" when it verifies a
// side effect classified as incidental — these assertions make tests
// fragile against refactoring.
func computeOverSpecification(
	effects []taxonomy.SideEffect,
	mappings []taxonomy.AssertionMapping,
) taxonomy.OverSpecificationScore {
	// Build a set of side effect IDs classified as incidental.
	incidentalIDs := make(map[string]bool)
	for _, e := range effects {
		if e.Classification != nil && e.Classification.Label == taxonomy.Incidental {
			incidentalIDs[e.ID] = true
		}
	}

	var incidentalAssertions []taxonomy.AssertionMapping
	var suggestions []string

	for _, m := range mappings {
		if m.SideEffectID != "" && incidentalIDs[m.SideEffectID] {
			incidentalAssertions = append(incidentalAssertions, m)
			suggestions = append(suggestions, "consider removing assertion on incidental effect at "+m.AssertionLocation)
		}
	}

	var ratio float64
	if len(mappings) > 0 {
		ratio = float64(len(incidentalAssertions)) / float64(len(mappings))
	}

	return taxonomy.OverSpecificationScore{
		Count:                len(incidentalAssertions),
		Ratio:                ratio,
		IncidentalAssertions: incidentalAssertions,
		Suggestions:          suggestions,
	}
}

// buildQualitySummary aggregates individual quality reports into a
// PackageSummary.
func buildQualitySummary(reports []taxonomy.QualityReport) *taxonomy.PackageSummary {
	if len(reports) == 0 {
		return &taxonomy.PackageSummary{}
	}

	summary := &taxonomy.PackageSummary{
		TotalTests: len(reports),
	}

	var totalCoverage float64
	var totalConfidence int
	countedCoverage := 0
	for _, r := range reports {
		if r.ContractCoverage.NoContractExpected {
			// Excluded from AverageContractCoverage and
			// WorstCoverageTests — no contract to assert on.
		} else {
			totalCoverage += r.ContractCoverage.Percentage
			countedCoverage++
		}
		summary.TotalOverSpecifications += r.OverSpecification.Count
		totalConfidence += r.AssertionDetectionConfidence
	}
	if countedCoverage > 0 {
		summary.AverageContractCoverage = totalCoverage / float64(countedCoverage)
	}
	// When all reports are sentinel, AverageContractCoverage stays 0
	// (zero-value) — no division by zero.
	summary.AssertionDetectionConfidence = int(float64(totalConfidence)/float64(len(reports)) + 0.5)

	// Worst coverage tests: bottom 5 by contract coverage percentage,
	// excluding no-contract-expected reports.
	var nonSentinel []taxonomy.QualityReport
	for _, r := range reports {
		if !r.ContractCoverage.NoContractExpected {
			nonSentinel = append(nonSentinel, r)
		}
	}
	// Total order on (percentage, test function, test location).
	// Percentage alone leaves ties to sort.Slice's instability, and the
	// pre-sort order comes from mappingsByTest map iteration, so tied
	// entries — and bottom-5 membership under boundary ties — could
	// permute between runs. (TestFunction, TestLocation) is each
	// report's unique identity — mappingsByTest groups by exactly that
	// pair — so the three-key comparison admits no ties and the order
	// is total. Percentages are finite by construction
	// (ComputeContractCoverage guards total > 0 before dividing), so
	// the != then < comparisons never observe NaN
	// (external-analyzer-quality-gap-order-is-n, design D4).
	sort.Slice(nonSentinel, func(i, j int) bool {
		if nonSentinel[i].ContractCoverage.Percentage != nonSentinel[j].ContractCoverage.Percentage {
			return nonSentinel[i].ContractCoverage.Percentage < nonSentinel[j].ContractCoverage.Percentage
		}
		if nonSentinel[i].TestFunction != nonSentinel[j].TestFunction {
			return nonSentinel[i].TestFunction < nonSentinel[j].TestFunction
		}
		return nonSentinel[i].TestLocation < nonSentinel[j].TestLocation
	})
	limit := 5
	if len(nonSentinel) < limit {
		limit = len(nonSentinel)
	}
	summary.WorstCoverageTests = nonSentinel[:limit]

	return summary
}

// countClassifications tallies the module-wide distribution of side
// effects by contractual classification label, de-duplicated by effect
// ID. Effects without a classification (nil) are not counted in any
// bucket. Returns nil when no effect was classified, preserving the
// omitempty JSON behavior so the field stays absent for analyzers that
// did not run classify_signals.
func countClassifications(results []taxonomy.AnalysisResult) *taxonomy.ClassificationCounts {
	counts := &taxonomy.ClassificationCounts{}
	seen := make(map[string]bool)
	classified := false
	for _, r := range results {
		for _, e := range r.SideEffects {
			if e.Classification == nil {
				continue
			}
			classified = true
			if seen[e.ID] {
				continue
			}
			seen[e.ID] = true
			switch e.Classification.Label {
			case taxonomy.Contractual:
				counts.Contractual++
			case taxonomy.Incidental:
				counts.Incidental++
			case taxonomy.Ambiguous:
				counts.Ambiguous++
				// No default: the classifier only emits the three canonical
				// labels above, so an unknown/future label is intentionally
				// not bucketed rather than silently counted.
			}
		}
	}
	if !classified {
		return nil
	}
	return counts
}

// classificationConfidence computes a proxy for assertion-detection
// confidence: the percentage of emitted mapping rows whose AssertionType
// is non-empty (recognized). This is NOT identical to the Go-native
// quality.computeDetectionConfidence denominator, which counts all
// detected assertion sites; the external protocol only exposes the
// mappings an analyzer chose to emit, so the closest available proxy is
// the recognized/total ratio over those emitted rows. Returns 0 when
// there are no mappings.
func classificationConfidence(mappings []protocol.AssertionMappingData) int {
	if len(mappings) == 0 {
		return 0
	}
	recognized := 0
	for _, m := range mappings {
		if m.AssertionType != "" {
			recognized++
		}
	}
	return recognized * 100 / len(mappings)
}

// FetchTestMappings calls the test_mapping protocol method on the
// given client and returns the assertion mapping data. This is a
// standalone function used by the quality CLI path (which doesn't
// go through ExternalContractCoverageProvider).
//
// It intentionally parallels
// (*ExternalContractCoverageProvider).fetchTestMappings in contract.go,
// which serves the crap/contract-coverage provider path. The two differ
// in error handling: this function returns errors to the caller, while
// the provider variant warns and degrades internally. Keep both in sync
// when the test_mapping protocol changes.
//
// Returns the error on failure. The caller is responsible for
// graceful degradation (e.g., producing a zero-coverage report).
func FetchTestMappings(
	client *protocol.Client,
	patterns []string,
	rootDir string,
) ([]protocol.AssertionMappingData, error) {
	ctx, cancel := context.WithTimeout(context.Background(), protocol.AnalysisTimeout)
	defer cancel()

	result, err := callAndUnmarshal[protocol.TestMappingResult](
		ctx, client, protocol.MethodTestMapping,
		protocol.TestMappingParams{
			RootPath: rootDir,
			Patterns: patterns,
		},
	)
	if err != nil {
		return nil, err
	}
	return result.Mappings, nil
}
