package crap

import (
	"encoding/json"
	"fmt"
	"io"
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
// The algorithm is a pure function with no I/O or global state (D1).
func Compare(baseline *Report, current *Report, opts CompareOptions) *ComparisonResult {
	// Build lookup map from baseline scores.
	baselineMap := make(map[string]Score, len(baseline.Scores))
	for _, s := range baseline.Scores {
		baselineMap[scoreKey(s)] = s
	}

	result := &ComparisonResult{
		Report: current,
	}

	// Track which baseline entries have been matched so we can
	// identify removed functions from what remains.
	matched := make(map[string]bool, len(baseline.Scores))

	for _, cur := range current.Scores {
		key := scoreKey(cur)
		base, found := baselineMap[key]
		if !found {
			// Function not in baseline: new or new_violation
			// status determined in buildComparisonSummary (SC-004).
			result.NewFunctions = append(result.NewFunctions, cur)
			continue
		}

		matched[key] = true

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
	for _, base := range baseline.Scores {
		key := scoreKey(base)
		if !matched[key] {
			result.RemovedFunctions = append(result.RemovedFunctions, base)
		}
	}

	// Compute summary counts.
	result.Summary = buildComparisonSummary(result, opts)

	return result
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
