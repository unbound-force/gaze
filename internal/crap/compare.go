package crap

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
)

// CompareOptions configures the baseline comparison algorithm.
type CompareOptions struct {
	// Epsilon is the minimum score delta to trigger a regression
	// or improvement classification. Deltas within [-epsilon,
	// +epsilon] are classified as unchanged.
	Epsilon float64

	// NewFunctionThreshold is the CRAP score above which a new
	// function (not in the baseline) is classified as a
	// violation. Functions at or below this threshold are
	// informational "new" entries.
	NewFunctionThreshold float64

	// NewFunctionGazeCRAPThreshold is the GazeCRAP score above
	// which a new function is classified as a violation. When
	// GazeCRAP is available for a new function, it is evaluated
	// independently from the CRAP threshold — either metric
	// exceeding its threshold triggers a violation.
	NewFunctionGazeCRAPThreshold float64

	// RegressionScope selects which regressions fail the comparison.
	// The zero value means RegressionScopeAll.
	RegressionScope RegressionScope
}

// ParseRegressionScope validates a --baseline-regressions value. The
// empty string maps to RegressionScopeAll.
func ParseRegressionScope(s string) (RegressionScope, error) {
	switch RegressionScope(s) {
	case "", RegressionScopeAll:
		return RegressionScopeAll, nil
	case RegressionScopeOverThreshold:
		return RegressionScopeOverThreshold, nil
	default:
		return "", fmt.Errorf("invalid regression scope %q: want %q or %q",
			s, RegressionScopeAll, RegressionScopeOverThreshold)
	}
}

// LoadBaseline deserializes a crap.Report from JSON read from r.
// It uses standard json.Unmarshal which ignores unknown fields,
// providing forward and backward compatibility with baselines
// created by older or newer gaze versions (D5, R6).
func LoadBaseline(r io.Reader) (*Report, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("reading baseline: %w", err)
	}

	if len(data) == 0 {
		return nil, fmt.Errorf("baseline is empty")
	}

	var report Report
	if err := json.Unmarshal(data, &report); err != nil {
		return nil, fmt.Errorf("parsing baseline JSON: %w", err)
	}

	return &report, nil
}

// scoreKey builds the composite lookup key for matching functions
// between baseline and current results. Uses file + ":" + function
// per D2.
func scoreKey(s Score) string {
	return s.File + ":" + s.Function
}

// Compare performs a deterministic per-function comparison between
// baseline and current CRAP reports. It classifies each function as
// regression, improvement, unchanged, new, new_violation, or
// removed. The result includes a pass/fail gate: passed is true
// when there are zero regressions and zero new-function violations
// (D7).
//
// Functions are paired one to one by matchScores, so several
// functions sharing a file and name (TypeScript methods named
// "execute", two Go init functions) each meet their own baseline
// entry instead of whichever one was read last (issue #593).
//
// The algorithm is a pure function with no I/O or global state (D1).
func Compare(baseline *Report, current *Report, opts CompareOptions) *ComparisonResult {
	curToBase, ambiguous := matchScores(baseline.Scores, current.Scores)

	result := &ComparisonResult{
		Report: current,
	}

	// Track which baseline entries have been matched so we can
	// identify removed functions from what remains.
	matched := make([]bool, len(baseline.Scores))

	for i, cur := range current.Scores {
		bi := curToBase[i]
		if bi < 0 {
			// Function not in baseline (or not matchable to one
			// entry): new or new_violation status determined in
			// buildComparisonSummary (SC-004).
			result.NewFunctions = append(result.NewFunctions, cur)
			continue
		}

		matched[bi] = true
		base := baseline.Scores[bi]

		delta := FunctionDelta{
			Baseline:  base,
			Current:   cur,
			CRAPDelta: cur.CRAP - base.CRAP,
		}

		// Compute GazeCRAP delta only when baseline had coverage
		// (D5: skip when baseline GazeCRAP is nil or zero).
		var hasGazeDelta bool
		if base.GazeCRAP != nil && *base.GazeCRAP > 0 &&
			cur.GazeCRAP != nil {
			gd := *cur.GazeCRAP - *base.GazeCRAP
			delta.GazeCRAPDelta = &gd
			hasGazeDelta = true
		}

		// Classify the function's change status.
		delta.Status = classifyDelta(delta.CRAPDelta,
			delta.GazeCRAPDelta, hasGazeDelta, opts.Epsilon)

		result.Deltas = append(result.Deltas, delta)
	}

	// Remaining unmatched baseline entries are removed functions
	// (SC-005).
	for bi, base := range baseline.Scores {
		if !matched[bi] {
			result.RemovedFunctions = append(result.RemovedFunctions, base)
		}
	}

	// Compute summary counts.
	result.Summary = buildComparisonSummary(result, opts)
	result.Summary.AmbiguousMatches = ambiguous

	return result
}

// matchScores pairs current scores with baseline scores one to one.
// It returns, for each current score, the index of its baseline
// score or -1 when it has none, plus the number of current scores
// left unpaired because their baseline counterpart was ambiguous.
//
// Scores are grouped by scoreKey (file + function). A key with one
// score on each side pairs directly, exactly as before issue #593.
// A key carrying several scores on either side is resolved by
// resolveDuplicates; line numbers only order functions that are
// otherwise identical, never decide a match, because any edit above a
// function moves it.
func matchScores(baseline, current []Score) ([]int, int) {
	curToBase := make([]int, len(current))
	for i := range curToBase {
		curToBase[i] = -1
	}

	baseGroups := make(map[string][]int, len(baseline))
	for i, s := range baseline {
		k := scoreKey(s)
		baseGroups[k] = append(baseGroups[k], i)
	}
	var keys []string
	curGroups := make(map[string][]int, len(current))
	for i, s := range current {
		k := scoreKey(s)
		if _, seen := curGroups[k]; !seen {
			keys = append(keys, k)
		}
		curGroups[k] = append(curGroups[k], i)
	}

	ambiguous := 0
	for _, k := range keys {
		bases, curs := baseGroups[k], curGroups[k]
		switch {
		case len(bases) == 0:
			continue
		case len(bases) == 1 && len(curs) == 1:
			curToBase[curs[0]] = bases[0]
		default:
			ambiguous += resolveDuplicates(baseline, current, bases, curs, curToBase)
		}
	}
	return curToBase, ambiguous
}

// scoreSignature identifies a function's measurements independent of
// where it sits in the file. Span is EndLine - Line, or zero when
// either side of the group lacks end lines (baselines written before
// end_line existed).
type scoreSignature struct {
	complexity          int
	span                int
	lineCoverage        float64
	crap                float64
	hasGazeCRAP         bool
	gazeCRAP            float64
	hasContractCoverage bool
	contractCoverage    float64
}

// structureSignature is the part of scoreSignature that a test change
// cannot move: complexity and length.
type structureSignature struct {
	complexity int
	span       int
}

// resolveDuplicates pairs the scores of one file + function key that
// carries several scores on at least one side, writing pairs into
// curToBase. It works in tiers, each pairing only what it can pair
// without guessing:
//
//  1. Identical measurements (complexity, length, coverage, CRAP,
//     GazeCRAP). Such functions are unchanged; when several are
//     identical they are indistinguishable, so they pair in line
//     order. Adding, removing, reordering or shifting functions
//     leaves these pairs intact.
//  2. Identical structure (complexity and length) when exactly one
//     baseline and one current score share it: the same code whose
//     coverage moved.
//  3. Exactly one baseline and one current score left: the one
//     function that was edited.
//
// Whatever remains on both sides cannot be matched with confidence.
// Those current scores stay unpaired, so Compare judges them as new
// functions against the absolute thresholds (an ambiguous function
// over a threshold fails rather than borrowing a worse neighbor's
// baseline), and the leftover baseline scores are reported removed.
// It returns how many current scores were left unpaired that way.
func resolveDuplicates(baseline, current []Score, bases, curs []int, curToBase []int) int {
	span := groupSpan(baseline, current, bases, curs)
	bases = sortedByLine(baseline, bases)
	curs = sortedByLine(current, curs)

	pairByMeasurements(baseline, current, bases, curs, curToBase, span)
	bases, curs = unpaired(bases, curs, curToBase)

	pairByUniqueStructure(baseline, current, bases, curs, curToBase, span)
	bases, curs = unpaired(bases, curs, curToBase)

	// Tier 3: a single function left on each side.
	if len(bases) == 1 && len(curs) == 1 {
		curToBase[curs[0]] = bases[0]
		return 0
	}
	if len(bases) == 0 {
		return 0
	}
	return len(curs)
}

// groupSpan returns the span (EndLine - Line) function for one group.
// When any score in the group lacks an end line (baselines written
// before end_line existed), span is left out of matching entirely so
// both sides stay comparable.
func groupSpan(baseline, current []Score, bases, curs []int) func(Score) int {
	for _, i := range bases {
		if baseline[i].EndLine == 0 {
			return func(Score) int { return 0 }
		}
	}
	for _, i := range curs {
		if current[i].EndLine == 0 {
			return func(Score) int { return 0 }
		}
	}
	return func(s Score) int { return s.EndLine - s.Line }
}

// pairByMeasurements is tier 1: it pairs scores with identical
// measurements, in line order among identical ones.
func pairByMeasurements(baseline, current []Score, bases, curs []int, curToBase []int, span func(Score) int) {
	queues := make(map[scoreSignature][]int)
	for _, bi := range bases {
		sig := measurementSignature(baseline[bi], span(baseline[bi]))
		queues[sig] = append(queues[sig], bi)
	}
	for _, ci := range curs {
		sig := measurementSignature(current[ci], span(current[ci]))
		if q := queues[sig]; len(q) > 0 {
			curToBase[ci] = q[0]
			queues[sig] = q[1:]
		}
	}
}

// pairByUniqueStructure is tier 2: it pairs a current score with a
// baseline score when they are the only ones on their sides sharing a
// complexity and span.
func pairByUniqueStructure(baseline, current []Score, bases, curs []int, curToBase []int, span func(Score) int) {
	structure := func(s Score) structureSignature {
		return structureSignature{complexity: s.Complexity, span: span(s)}
	}
	baseByStruct := make(map[structureSignature][]int)
	for _, bi := range bases {
		k := structure(baseline[bi])
		baseByStruct[k] = append(baseByStruct[k], bi)
	}
	curCount := make(map[structureSignature]int)
	for _, ci := range curs {
		curCount[structure(current[ci])]++
	}
	for _, ci := range curs {
		k := structure(current[ci])
		if curCount[k] == 1 && len(baseByStruct[k]) == 1 {
			curToBase[ci] = baseByStruct[k][0]
		}
	}
}

// measurementSignature builds the scoreSignature for s with the given
// span.
func measurementSignature(s Score, span int) scoreSignature {
	sig := scoreSignature{
		complexity:   s.Complexity,
		span:         span,
		lineCoverage: s.LineCoverage,
		crap:         s.CRAP,
	}
	if s.GazeCRAP != nil {
		sig.hasGazeCRAP = true
		sig.gazeCRAP = *s.GazeCRAP
	}
	if s.ContractCoverage != nil {
		sig.hasContractCoverage = true
		sig.contractCoverage = *s.ContractCoverage
	}
	return sig
}

// sortedByLine returns a copy of idx ordered by the scores' line
// numbers, keeping report order among equal lines.
func sortedByLine(scores []Score, idx []int) []int {
	out := append([]int(nil), idx...)
	sort.SliceStable(out, func(a, b int) bool {
		return scores[out[a]].Line < scores[out[b]].Line
	})
	return out
}

// unpaired returns the baseline and current indices not yet paired in
// curToBase, preserving their order.
func unpaired(bases, curs []int, curToBase []int) ([]int, []int) {
	used := make(map[int]bool, len(curs))
	var restCurs []int
	for _, ci := range curs {
		if curToBase[ci] >= 0 {
			used[curToBase[ci]] = true
		} else {
			restCurs = append(restCurs, ci)
		}
	}
	var restBases []int
	for _, bi := range bases {
		if !used[bi] {
			restBases = append(restBases, bi)
		}
	}
	return restBases, restCurs
}

// classifyDelta determines the FunctionStatus for a matched function
// based on CRAP and GazeCRAP deltas relative to epsilon.
//
// When signals conflict (e.g., CRAP regresses but GazeCRAP improves),
// regression takes precedence (SC-003). This is conservative: a
// regression in any metric is a regression overall.
func classifyDelta(crapDelta float64, gazeCRAPDelta *float64, hasGazeDelta bool, epsilon float64) FunctionStatus {
	crapRegression := crapDelta > epsilon
	crapImprovement := crapDelta < -epsilon

	var gazeRegression, gazeImprovement bool
	if hasGazeDelta && gazeCRAPDelta != nil {
		gazeRegression = *gazeCRAPDelta > epsilon
		gazeImprovement = *gazeCRAPDelta < -epsilon
	}

	// Any regression signal wins (conservative approach per
	// SC-003 conflicting signals scenario).
	if crapRegression || gazeRegression {
		return StatusRegression
	}

	// Improvement only if no regression and at least one metric
	// improved. If CRAP improved but GazeCRAP regressed, the
	// regression check above already caught it.
	if crapImprovement || gazeImprovement {
		return StatusImprovement
	}

	return StatusUnchanged
}

// buildComparisonSummary computes aggregate counts from the
// comparison result and determines pass/fail.
func buildComparisonSummary(result *ComparisonResult, opts CompareOptions) ComparisonSummary {
	summary := ComparisonSummary{
		Epsilon:                      opts.Epsilon,
		NewFunctionThreshold:         opts.NewFunctionThreshold,
		NewFunctionGazeCRAPThreshold: opts.NewFunctionGazeCRAPThreshold,
		RemovedFunctions:             len(result.RemovedFunctions),
	}

	for _, d := range result.Deltas {
		switch d.Status {
		case StatusRegression:
			summary.Regressions++
		case StatusImprovement:
			summary.Improvements++
		case StatusUnchanged:
			summary.Unchanged++
		}
	}

	for _, s := range result.NewFunctions {
		if isNewFunctionViolation(s, opts.NewFunctionThreshold, opts.NewFunctionGazeCRAPThreshold) {
			summary.NewViolations++
		} else {
			summary.NewFunctions++
		}
	}

	// Pass when zero failing regressions and zero new-function
	// violations (D7). Under RegressionScopeAll every regression fails;
	// under RegressionScopeOverThreshold only the ones that end above a
	// threshold on the metric that got worse do.
	failingRegressions := summary.Regressions
	if opts.RegressionScope == RegressionScopeOverThreshold {
		violations := 0
		for _, d := range result.Deltas {
			if isRegressionViolation(d, opts.Epsilon, opts.NewFunctionThreshold, opts.NewFunctionGazeCRAPThreshold) {
				violations++
			}
		}
		summary.RegressionScope = RegressionScopeOverThreshold
		summary.RegressionViolations = &violations
		failingRegressions = violations
	}
	summary.Passed = failingRegressions == 0 && summary.NewViolations == 0

	return summary
}

// isRegressionViolation reports whether a matched function's
// regression fails the over-threshold gate: the CRAP score rose by more
// than epsilon and now strictly exceeds crapThreshold, or the GazeCRAP
// score (when both sides carry it) rose by more than epsilon and now
// strictly exceeds gazeCRAPThreshold. Judging each metric on its own
// keeps a small CRAP rise in a function whose GazeCRAP was already, and
// unchangedly, over its threshold from failing the gate. The strict
// greater-than boundary matches isNewFunctionViolation, so a function
// added at a score and a function raised to that score are judged the
// same.
func isRegressionViolation(d FunctionDelta, epsilon, crapThreshold, gazeCRAPThreshold float64) bool {
	if d.Status != StatusRegression {
		return false
	}
	if d.CRAPDelta > epsilon && d.Current.CRAP > crapThreshold {
		return true
	}
	return d.GazeCRAPDelta != nil && *d.GazeCRAPDelta > epsilon &&
		d.Current.GazeCRAP != nil && *d.Current.GazeCRAP > gazeCRAPThreshold
}

// IsRegressionViolation reports whether d is a regression that fails
// the comparison summarized by s: every regression under
// RegressionScopeAll, and under RegressionScopeOverThreshold only one
// whose worsened metric ends above its threshold. Renderers use it to
// mark the failing rows.
func (s ComparisonSummary) IsRegressionViolation(d FunctionDelta) bool {
	if s.RegressionScope != RegressionScopeOverThreshold {
		return d.Status == StatusRegression
	}
	return isRegressionViolation(d, s.Epsilon, s.NewFunctionThreshold, s.NewFunctionGazeCRAPThreshold)
}

// exceedsThreshold reports whether s meets or exceeds either the CRAP or
// GazeCRAP threshold for the change gate. A GazeCRAP threshold of zero
// (or less) disables GazeCRAP gating. This predicate uses the "at or
// above threshold" convention (>=), matching writeScoreTable and CRAPload
// counting. It is intentionally distinct from isNewFunctionViolation,
// which enforces the baseline new-function gate's strict greater-than
// (>) boundary defined by the extract-violation-helper spec.
func exceedsThreshold(s Score, crapThreshold, gazeCRAPThreshold float64) bool {
	if s.CRAP >= crapThreshold {
		return true
	}
	if gazeCRAPThreshold <= 0 {
		return false
	}
	return s.GazeCRAP != nil && *s.GazeCRAP >= gazeCRAPThreshold
}

// isNewFunctionViolation reports whether a new function (not present
// in the baseline) strictly exceeds either the CRAP threshold or the
// GazeCRAP threshold. The strict greater-than boundary is mandated by
// the extract-violation-helper spec ("Exact threshold boundary MUST
// return false"). This centralizes the violation check used by summary
// counting (buildComparisonSummary), JSON output (WriteComparisonJSON),
// and text output (writeComparisonNewFunctions).
func isNewFunctionViolation(s Score, crapThreshold, gazeCRAPThreshold float64) bool {
	if s.CRAP > crapThreshold {
		return true
	}
	return s.GazeCRAP != nil && *s.GazeCRAP > gazeCRAPThreshold
}
