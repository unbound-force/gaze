package crap

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// Tests for issue #593: functions sharing a file and name must be
// matched one to one between baseline and current reports.

// dupScore builds one "execute" method in index.ts.
func dupScore(line, span, complexity int, coverage, crap, gazeCRAP float64) Score {
	return Score{
		Package:      "supervisor",
		Function:     "execute",
		File:         "src/index.ts",
		Line:         line,
		EndLine:      line + span,
		Complexity:   complexity,
		LineCoverage: coverage,
		CRAP:         crap,
		GazeCRAP:     float64Ptr(gazeCRAP),
	}
}

// sixExecutes mirrors the reported repository: six tool methods named
// execute in one file, the one scoring GazeCRAP 210 placed before the
// one scoring 72, so a last-write-wins lookup compares 210 to 72.
func sixExecutes() []Score {
	return []Score{
		dupScore(10, 20, 14, 0, 210, 210),
		dupScore(40, 12, 8, 0, 72, 72),
		dupScore(60, 5, 3, 100, 3, 3),
		dupScore(70, 9, 5, 50, 8.1, 9.4),
		dupScore(90, 4, 2, 100, 2, 2),
		dupScore(100, 30, 8, 0, 72, 72),
	}
}

func gateOpts() CompareOptions {
	return CompareOptions{
		Epsilon:                      0.5,
		NewFunctionThreshold:         30,
		NewFunctionGazeCRAPThreshold: 30,
		RegressionScope:              RegressionScopeOverThreshold,
	}
}

func shifted(scores []Score, by int) []Score {
	out := make([]Score, len(scores))
	for i, s := range scores {
		s.Line += by
		s.EndLine += by
		out[i] = s
	}
	return out
}

// comparisonJSON renders result and decodes the parts the gate reads.
type gateJSON struct {
	Scores []struct {
		Function  string         `json:"function"`
		Line      int            `json:"line"`
		Status    FunctionStatus `json:"status"`
		Violation bool           `json:"violation"`
		GazeCRAP  *float64       `json:"gaze_crap"`
		BaseGaze  *float64       `json:"baseline_gaze_crap"`
	} `json:"scores"`
	NewFunctions []struct {
		Line   int            `json:"line"`
		Status FunctionStatus `json:"status"`
	} `json:"new_functions"`
	Comparison ComparisonSummary `json:"comparison"`
}

func decodeComparison(t *testing.T, result *ComparisonResult) gateJSON {
	t.Helper()
	var buf bytes.Buffer
	if err := WriteComparisonJSON(&buf, result); err != nil {
		t.Fatalf("WriteComparisonJSON: %v", err)
	}
	var out gateJSON
	if err := json.Unmarshal(buf.Bytes(), &out); err != nil {
		t.Fatalf("decoding comparison JSON: %v", err)
	}
	return out
}

// gateRows returns the lines of the rows the PR gate's summary table
// selects: new functions with status new_violation and scores with
// violation true (reusable_gaze_gate.yml, "Run gaze gate").
func gateRows(out gateJSON) []int {
	var lines []int
	for _, nf := range out.NewFunctions {
		if nf.Status == StatusNewViolation {
			lines = append(lines, nf.Line)
		}
	}
	for _, s := range out.Scores {
		if s.Violation {
			lines = append(lines, s.Line)
		}
	}
	return lines
}

func TestCompare_DuplicateNames_SelfComparisonHasNoRegressions(t *testing.T) {
	scores := sixExecutes()
	result := Compare(&Report{Scores: scores}, &Report{Scores: sixExecutes()}, gateOpts())

	s := result.Summary
	if s.Regressions != 0 || s.Improvements != 0 || s.Unchanged != 6 ||
		s.NewFunctions+s.NewViolations != 0 || s.RemovedFunctions != 0 || s.AmbiguousMatches != 0 {
		t.Fatalf("summary = %+v, want 6 unchanged and nothing else", s)
	}
	if !s.Passed {
		t.Errorf("Passed = false, want true")
	}
	for _, d := range result.Deltas {
		if d.Baseline.Line != d.Current.Line {
			t.Errorf("current line %d matched baseline line %d", d.Current.Line, d.Baseline.Line)
		}
	}
}

func TestCompare_DuplicateNames_LinesAddedAboveChangeNothing(t *testing.T) {
	result := Compare(&Report{Scores: sixExecutes()},
		&Report{Scores: shifted(sixExecutes(), 25)}, gateOpts())

	s := result.Summary
	if s.Unchanged != 6 || s.Regressions != 0 || s.NewViolations != 0 ||
		s.NewFunctions != 0 || s.RemovedFunctions != 0 || !s.Passed {
		t.Fatalf("summary = %+v, want 6 unchanged, passed", s)
	}
}

func TestCompare_DuplicateNames_ReorderAndRemoveKeepUnchanged(t *testing.T) {
	base := sixExecutes()
	// Drop the second function and move the last one to the top.
	cur := []Score{base[5], base[0], base[2], base[3], base[4]}
	cur[0].Line, cur[0].EndLine = 1, 31
	result := Compare(&Report{Scores: base}, &Report{Scores: cur}, gateOpts())

	s := result.Summary
	if s.Unchanged != 5 || s.Regressions != 0 || s.RemovedFunctions != 1 ||
		s.NewFunctions+s.NewViolations != 0 || !s.Passed {
		t.Fatalf("summary = %+v, want 5 unchanged, 1 removed, passed", s)
	}
}

func TestCompare_DuplicateNames_OneWorsePastThresholdFails(t *testing.T) {
	base := sixExecutes()
	cur := shifted(sixExecutes(), 3)
	// The 8.1/9.4 method grows a branch and loses tests: GazeCRAP 9.4 → 42.
	cur[3] = dupScore(73, 11, 6, 0, 42, 42)

	result := Compare(&Report{Scores: base}, &Report{Scores: cur}, gateOpts())

	s := result.Summary
	if s.Passed {
		t.Fatalf("Passed = true, want false: %+v", s)
	}
	if s.Regressions != 1 || s.RegressionViolations == nil || *s.RegressionViolations != 1 ||
		s.Unchanged != 5 || s.NewViolations != 0 {
		t.Fatalf("summary = %+v, want 1 regression violation and 5 unchanged", s)
	}
	var reg FunctionDelta
	for _, d := range result.Deltas {
		if d.Status == StatusRegression {
			reg = d
		}
	}
	if reg.Current.Line != 73 || reg.Baseline.Line != 70 {
		t.Errorf("regression paired current line %d with baseline line %d, want 73 with 70",
			reg.Current.Line, reg.Baseline.Line)
	}

	out := decodeComparison(t, result)
	rows := gateRows(out)
	if len(rows) != 1 || rows[0] != 73 {
		t.Errorf("gate table rows at lines %v, want [73]", rows)
	}

	var text bytes.Buffer
	if err := WriteComparisonText(&text, result); err != nil {
		t.Fatalf("WriteComparisonText: %v", err)
	}
	if !strings.Contains(text.String(), "execute (src/index.ts:73)") {
		t.Errorf("text report does not name execute at line 73:\n%s", text.String())
	}
}

// Under last-write-wins every execute was compared with the last one
// (GazeCRAP 72), so a regression from 3 to 60 read as an improvement.
func TestCompare_DuplicateNames_RegressionNotMaskedByWorseNeighbor(t *testing.T) {
	base := sixExecutes()
	cur := sixExecutes()
	cur[2] = dupScore(60, 5, 3, 0, 12, 60)

	result := Compare(&Report{Scores: base}, &Report{Scores: cur}, gateOpts())
	if result.Summary.Passed {
		t.Fatalf("Passed = true, want false: %+v", result.Summary)
	}
	if rows := gateRows(decodeComparison(t, result)); len(rows) != 1 || rows[0] != 60 {
		t.Errorf("gate table rows at lines %v, want [60]", rows)
	}
}

func TestCompare_DuplicateNames_SeventhOverThresholdIsNewViolation(t *testing.T) {
	cur := append(shifted(sixExecutes(), 2), dupScore(140, 15, 9, 0, 90, 90))
	result := Compare(&Report{Scores: sixExecutes()}, &Report{Scores: cur}, gateOpts())

	s := result.Summary
	if s.Passed || s.NewViolations != 1 || s.Unchanged != 6 || s.Regressions != 0 {
		t.Fatalf("summary = %+v, want 1 new violation, 6 unchanged, failed", s)
	}
	if len(result.NewFunctions) != 1 || result.NewFunctions[0].Line != 140 {
		t.Fatalf("new functions = %+v, want the one at line 140", result.NewFunctions)
	}
	if rows := gateRows(decodeComparison(t, result)); len(rows) != 1 || rows[0] != 140 {
		t.Errorf("gate table rows at lines %v, want [140]", rows)
	}
}

// Every failure the summary counts must appear as a row in the gate's
// table, including when several same-named functions fail at once.
func TestCompare_DuplicateNames_GateTableListsEveryFailure(t *testing.T) {
	base := sixExecutes()
	cur := sixExecutes()
	cur[2] = dupScore(60, 5, 3, 0, 12, 60) // regression over threshold
	cur = append(cur, dupScore(200, 8, 7, 0, 56, 56))

	result := Compare(&Report{Scores: base}, &Report{Scores: cur}, gateOpts())
	out := decodeComparison(t, result)
	failures := out.Comparison.NewViolations + *out.Comparison.RegressionViolations
	rows := gateRows(out)
	if failures != 2 || len(rows) != failures {
		t.Errorf("failures = %d, gate rows = %v; want 2 failures each with a row", failures, rows)
	}
}

// Two same-named functions both edited so neither measurements nor
// structure identify them: they are judged as new functions, so one
// over the threshold fails instead of borrowing a baseline.
func TestCompare_DuplicateNames_AmbiguousJudgedAsNew(t *testing.T) {
	base := []Score{dupScore(10, 10, 4, 50, 5, 5), dupScore(30, 10, 4, 0, 20, 20)}
	cur := []Score{dupScore(10, 12, 5, 0, 30, 45), dupScore(32, 12, 5, 80, 5.2, 5.2)}

	result := Compare(&Report{Scores: base}, &Report{Scores: cur}, gateOpts())

	s := result.Summary
	if s.AmbiguousMatches != 2 || s.NewViolations != 1 || s.NewFunctions != 1 ||
		s.RemovedFunctions != 2 || len(result.Deltas) != 0 || s.Passed {
		t.Fatalf("summary = %+v, deltas = %d; want 2 ambiguous judged as new, 1 violation", s, len(result.Deltas))
	}
	var text bytes.Buffer
	if err := WriteComparisonText(&text, result); err != nil {
		t.Fatalf("WriteComparisonText: %v", err)
	}
	if !strings.Contains(text.String(), "2 functions share a file and name") {
		t.Errorf("text report lacks the ambiguity note:\n%s", text.String())
	}
}

// Coverage moved but the code did not: unique structure pairs them.
func TestCompare_DuplicateNames_CoverageChangeMatchedByStructure(t *testing.T) {
	base := sixExecutes()
	cur := shifted(sixExecutes(), 4)
	cur[0] = dupScore(14, 20, 14, 60, 26.5, 26.5) // 210 → 26.5
	cur[3] = dupScore(74, 9, 5, 0, 30, 30)        // 8.1 → 30

	result := Compare(&Report{Scores: base}, &Report{Scores: cur}, gateOpts())
	s := result.Summary
	if s.Improvements != 1 || s.Regressions != 1 || s.Unchanged != 4 || s.AmbiguousMatches != 0 {
		t.Fatalf("summary = %+v, want 1 improvement, 1 regression, 4 unchanged", s)
	}
	for _, d := range result.Deltas {
		if d.Current.Line-d.Baseline.Line != 4 {
			t.Errorf("current line %d paired with baseline line %d", d.Current.Line, d.Baseline.Line)
		}
	}
}

// Baselines from releases before end_line existed carry no end lines;
// duplicates still match on measurements.
func TestCompare_DuplicateNames_BaselineWithoutEndLine(t *testing.T) {
	var baseJSON strings.Builder
	baseJSON.WriteString(`{"scores":[`)
	for i, s := range sixExecutes() {
		if i > 0 {
			baseJSON.WriteString(",")
		}
		fmt.Fprintf(&baseJSON, `{"package":%q,"function":%q,"file":%q,"line":%d,"complexity":%d,"line_coverage":%v,"crap":%v,"gaze_crap":%v}`,
			s.Package, s.Function, s.File, s.Line, s.Complexity, s.LineCoverage, s.CRAP, *s.GazeCRAP)
	}
	baseJSON.WriteString(`],"summary":{}}`)
	baseline, err := LoadBaseline(strings.NewReader(baseJSON.String()))
	if err != nil {
		t.Fatalf("LoadBaseline: %v", err)
	}

	result := Compare(baseline, &Report{Scores: shifted(sixExecutes(), 7)}, gateOpts())
	s := result.Summary
	if s.Unchanged != 6 || s.Regressions != 0 || s.NewFunctions+s.NewViolations != 0 || !s.Passed {
		t.Fatalf("summary = %+v, want 6 unchanged, passed", s)
	}
}
