package crap

import (
	"encoding/json"
	"fmt"
	"io"
)

// comparisonScoreJSON is a local struct that merges a Score with
// comparison delta fields for JSON output. The crap.Score type is
// NOT modified — delta fields only appear in the comparison JSON
// output path (D3, SC-007).
type comparisonScoreJSON struct {
	// Inline all Score fields.
	Score

	// BaselineCRAP is the CRAP score from the baseline report.
	BaselineCRAP *float64 `json:"baseline_crap,omitempty"`

	// BaselineGazeCRAP is the GazeCRAP score from the baseline.
	BaselineGazeCRAP *float64 `json:"baseline_gaze_crap,omitempty"`

	// CRAPDelta is current CRAP minus baseline CRAP.
	CRAPDelta *float64 `json:"crap_delta,omitempty"`

	// GazeCRAPDelta is current GazeCRAP minus baseline GazeCRAP.
	GazeCRAPDelta *float64 `json:"gaze_crap_delta,omitempty"`

	// Status classifies this function's change direction.
	Status FunctionStatus `json:"status,omitempty"`

	// Violation marks a regression that fails the comparison. Set only
	// under the over-threshold regression scope, where a regression can
	// pass; under the default scope every regression fails and the
	// field is omitted, keeping that output unchanged.
	Violation bool `json:"violation,omitempty"`
}

// newFunctionJSON is a local struct for new functions in comparison
// JSON output. Includes all Score fields plus a status field.
type newFunctionJSON struct {
	Score
	Status FunctionStatus `json:"status"`
}

// removedFunctionJSON is a local struct for removed functions in
// comparison JSON output. Includes all baseline Score fields plus
// a status field.
type removedFunctionJSON struct {
	Score
	Status FunctionStatus `json:"status"`
}

// comparisonOutputJSON is the top-level JSON envelope for comparison
// output. It assembles scores with delta annotations, new/removed
// function lists, comparison summary, and the normal CRAP summary.
type comparisonOutputJSON struct {
	Scores           []comparisonScoreJSON    `json:"scores"`
	NewFunctions     []newFunctionJSON        `json:"new_functions"`
	RemovedFunctions []removedFunctionJSON    `json:"removed_functions"`
	Comparison       ComparisonSummary        `json:"comparison"`
	Summary          Summary                  `json:"summary"`
	ChangedFunctions []ChangedFunction        `json:"changed_functions,omitempty"`
	ChangedSummary   *ChangedFunctionsSummary `json:"changed_functions_summary,omitempty"`
}

// WriteComparisonJSON writes a merged JSON output combining the
// current CRAP report scores with per-function comparison delta
// fields. This is a separate output path from WriteJSON — the CLI
// chooses which writer based on whether a baseline was loaded (D3).
//
// The JSON structure includes:
//   - scores: current scores enriched with baseline_crap, crap_delta,
//     baseline_gaze_crap, gaze_crap_delta, and status fields
//   - new_functions: functions not in baseline (status: new or new_violation)
//   - removed_functions: functions in baseline but not current (status: removed)
//   - comparison: aggregate counts and pass/fail
//   - summary: the normal CRAP summary from the current report
//   - changed_functions / changed_functions_summary: change-gate results
//     when a change gate result is provided (optional, D8)
func WriteComparisonJSON(w io.Writer, result *ComparisonResult, cgr ...*ChangeGateResult) error {
	// Look deltas and new functions up by position identity (file,
	// function, line, end line), consuming entries in order. scoreKey
	// alone is not unique: several functions can share a file and
	// name, and a lookup on it would attach one function's delta to
	// all of them, hiding the failing one (issue #593). Compare emits
	// both lists in current-report order, so consuming queues in that
	// order lines duplicates up exactly.
	deltaQueue := make(map[string][]FunctionDelta, len(result.Deltas))
	for _, d := range result.Deltas {
		key := scoreIdentity(d.Current)
		deltaQueue[key] = append(deltaQueue[key], d)
	}
	newFuncCount := make(map[string]int, len(result.NewFunctions))
	for _, nf := range result.NewFunctions {
		newFuncCount[scoreIdentity(nf)]++
	}

	// Assemble enriched scores from the current report's scores.
	scores := make([]comparisonScoreJSON, 0, len(result.Report.Scores))
	for _, s := range result.Report.Scores {
		key := scoreIdentity(s)

		// Skip scores that are in the new-functions list — they
		// appear in the separate new_functions section.
		if newFuncCount[key] > 0 {
			newFuncCount[key]--
			continue
		}

		cs := comparisonScoreJSON{Score: s}

		if q := deltaQueue[key]; len(q) > 0 {
			d := q[0]
			deltaQueue[key] = q[1:]
			baselineCRAP := d.Baseline.CRAP
			cs.BaselineCRAP = &baselineCRAP
			cs.CRAPDelta = &d.CRAPDelta

			if d.Baseline.GazeCRAP != nil {
				cs.BaselineGazeCRAP = d.Baseline.GazeCRAP
			}
			if d.GazeCRAPDelta != nil {
				cs.GazeCRAPDelta = d.GazeCRAPDelta
			}
			cs.Status = d.Status
			if result.Summary.RegressionScope == RegressionScopeOverThreshold {
				cs.Violation = result.Summary.IsRegressionViolation(d)
			}
		}

		scores = append(scores, cs)
	}

	// Assemble new functions with status.
	newFuncs := make([]newFunctionJSON, 0, len(result.NewFunctions))
	for _, nf := range result.NewFunctions {
		status := StatusNew
		if isNewFunctionViolation(nf, result.Summary.NewFunctionThreshold, result.Summary.NewFunctionGazeCRAPThreshold) {
			status = StatusNewViolation
		}
		newFuncs = append(newFuncs, newFunctionJSON{
			Score:  nf,
			Status: status,
		})
	}

	// Assemble removed functions with status.
	removedFuncs := make([]removedFunctionJSON, 0, len(result.RemovedFunctions))
	for _, rf := range result.RemovedFunctions {
		removedFuncs = append(removedFuncs, removedFunctionJSON{
			Score:  rf,
			Status: StatusRemoved,
		})
	}

	output := comparisonOutputJSON{
		Scores:           scores,
		NewFunctions:     newFuncs,
		RemovedFunctions: removedFuncs,
		Comparison:       result.Summary,
		Summary:          result.Report.Summary,
	}

	// When a change-gate result is supplied, include its changed-functions
	// data in the combined JSON envelope (design D8).
	if len(cgr) > 0 && cgr[0] != nil {
		output.ChangedFunctions = cgr[0].ChangedFunctions
		output.ChangedSummary = &cgr[0].Summary
	}

	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(output)
}

// WriteComparisonText writes the comparison report as human-readable
// text. It first writes the normal CRAP report via WriteText, then
// appends comparison-specific sections: summary line, counts,
// regressions table, improvements table, new functions list, and
// removed functions list. Empty sections are omitted (SC-008).
func WriteComparisonText(w io.Writer, result *ComparisonResult) error {
	// Write the base CRAP report first.
	if err := WriteText(w, result.Report); err != nil {
		return err
	}

	_, _ = fmt.Fprintln(w)

	// Comparison summary line: PASS or FAIL.
	passLabel := "PASS"
	if !result.Summary.Passed {
		passLabel = "FAIL"
	}
	_, _ = fmt.Fprintf(w, "--- Baseline Comparison: %s ---\n", passLabel)

	// Counts line. The over-threshold scope names how many of the
	// regressions fail, since the rest pass.
	regressions := fmt.Sprintf("%d regressions", result.Summary.Regressions)
	if result.Summary.RegressionViolations != nil {
		regressions = fmt.Sprintf("%d regressions (%d over threshold)",
			result.Summary.Regressions, *result.Summary.RegressionViolations)
	}
	_, _ = fmt.Fprintf(w, "%s, %d improvements, %d new, %d removed, %d unchanged\n",
		regressions,
		result.Summary.Improvements,
		result.Summary.NewFunctions+result.Summary.NewViolations,
		result.Summary.RemovedFunctions,
		result.Summary.Unchanged,
	)

	if n := result.Summary.AmbiguousMatches; n > 0 {
		_, _ = fmt.Fprintf(w, "%d functions share a file and name with others and could not be matched to one baseline entry; judged as new functions\n", n)
	}

	// Regressions table. Under the over-threshold scope the failing
	// regressions and the passing ones get separate tables.
	if result.Summary.RegressionScope == RegressionScopeOverThreshold {
		isViolation := result.Summary.IsRegressionViolation
		writeComparisonDeltaTable(w, "Regressions (over threshold)", result.Deltas, isViolation)
		writeComparisonDeltaTable(w, "Regressions (within threshold)", result.Deltas, func(d FunctionDelta) bool {
			return d.Status == StatusRegression && !isViolation(d)
		})
	} else {
		writeComparisonDeltaTable(w, "Regressions", result.Deltas, hasStatus(StatusRegression))
	}

	// Improvements table.
	writeComparisonDeltaTable(w, "Improvements", result.Deltas, hasStatus(StatusImprovement))

	// New functions with violations.
	writeComparisonNewFunctions(w, result.NewFunctions,
		result.Summary.NewFunctionThreshold,
		result.Summary.NewFunctionGazeCRAPThreshold)

	// Removed functions.
	writeComparisonRemovedFunctions(w, result.RemovedFunctions)

	return nil
}

// hasStatus returns a delta filter matching one status.
func hasStatus(status FunctionStatus) func(FunctionDelta) bool {
	return func(d FunctionDelta) bool { return d.Status == status }
}

// writeComparisonDeltaTable writes a table of the function deltas
// that match the filter. Omitted if no deltas match.
//
// When any matching delta has GazeCRAP data, the table uses a
// two-row-per-function format: function name on its own line,
// then indented GazeCRAP row (first) and CRAP row (second).
// When no GazeCRAP data is available, the single-row format is
// preserved for backward compatibility.
func writeComparisonDeltaTable(w io.Writer, title string, deltas []FunctionDelta, match func(FunctionDelta) bool) {
	var matching []FunctionDelta
	for _, d := range deltas {
		if match(d) {
			matching = append(matching, d)
		}
	}
	if len(matching) == 0 {
		return
	}

	// Detect whether any matching delta has GazeCRAP data.
	hasGaze := false
	for _, d := range matching {
		if d.GazeCRAPDelta != nil {
			hasGaze = true
			break
		}
	}

	_, _ = fmt.Fprintf(w, "\n%s:\n", title)
	_, _ = fmt.Fprintf(w, "  %-40s  %-10s  %-10s  %-10s\n",
		"Function", "Baseline", "Current", "Delta")

	if hasGaze {
		// Two-row format: function name on its own line,
		// then indented GazeCRAP (first) and CRAP (second).
		for _, d := range matching {
			label := comparisonLabel(d.Current)
			_, _ = fmt.Fprintf(w, "  %s\n", label)

			if d.GazeCRAPDelta != nil &&
				d.Baseline.GazeCRAP != nil &&
				d.Current.GazeCRAP != nil {
				_, _ = fmt.Fprintf(w, "    %-38s  %-10.1f  %-10.1f  %+.1f\n",
					"GazeCRAP", *d.Baseline.GazeCRAP,
					*d.Current.GazeCRAP, *d.GazeCRAPDelta)
			}

			_, _ = fmt.Fprintf(w, "    %-38s  %-10.1f  %-10.1f  %+.1f\n",
				"CRAP", d.Baseline.CRAP, d.Current.CRAP,
				d.CRAPDelta)
		}
	} else {
		// Single-row format (no GazeCRAP data).
		for _, d := range matching {
			label := comparisonLabel(d.Current)
			_, _ = fmt.Fprintf(w, "  %-40s  %-10.1f  %-10.1f  %+.1f\n",
				label, d.Baseline.CRAP, d.Current.CRAP,
				d.CRAPDelta)
		}
	}
}

// writeComparisonNewFunctions writes the new functions section.
// Functions above either threshold are marked as violations.
// Omitted if there are no new functions.
func writeComparisonNewFunctions(w io.Writer, newFuncs []Score, crapThreshold, gazeCRAPThreshold float64) {
	if len(newFuncs) == 0 {
		return
	}

	// Separate violations from informational new functions.
	var violations, informational []Score
	for _, s := range newFuncs {
		if isNewFunctionViolation(s, crapThreshold, gazeCRAPThreshold) {
			violations = append(violations, s)
		} else {
			informational = append(informational, s)
		}
	}

	if len(violations) > 0 {
		_, _ = fmt.Fprintf(w, "\nNew Functions (violations):\n")
		for _, s := range violations {
			label := comparisonLabel(s)
			if s.GazeCRAP != nil {
				_, _ = fmt.Fprintf(w, "  %-40s  CRAP: %.1f  GazeCRAP: %.1f  [VIOLATION]\n",
					label, s.CRAP, *s.GazeCRAP)
			} else {
				_, _ = fmt.Fprintf(w, "  %-40s  CRAP: %.1f  [VIOLATION]\n",
					label, s.CRAP)
			}
		}
	}

	if len(informational) > 0 {
		_, _ = fmt.Fprintf(w, "\nNew Functions:\n")
		for _, s := range informational {
			_, _ = fmt.Fprintf(w, "  %-40s  CRAP: %.1f\n",
				comparisonLabel(s),
				s.CRAP)
		}
	}
}

// writeComparisonRemovedFunctions writes the removed functions
// section. Omitted if no functions were removed.
func writeComparisonRemovedFunctions(w io.Writer, removed []Score) {
	if len(removed) == 0 {
		return
	}

	_, _ = fmt.Fprintf(w, "\nRemoved Functions:\n")
	for _, s := range removed {
		_, _ = fmt.Fprintf(w, "  %-40s  CRAP: %.1f\n",
			comparisonLabel(s),
			s.CRAP)
	}
}

// scoreIdentity identifies one function within a single report: file,
// function name, and its line span. Unlike scoreKey it tells apart
// functions that share a file and name.
func scoreIdentity(s Score) string {
	return fmt.Sprintf("%s:%s:%d:%d", s.File, s.Function, s.Line, s.EndLine)
}

// comparisonLabel renders a function for the comparison text tables
// as "name (file:line)", so functions sharing a name stay apart.
func comparisonLabel(s Score) string {
	return fmt.Sprintf("%s (%s:%d)", s.Function, shortenPath(s.File), s.Line)
}
