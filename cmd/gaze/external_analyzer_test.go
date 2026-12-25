package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/unbound-force/gaze/v2/internal/adapter"
	"github.com/unbound-force/gaze/v2/internal/aireport"
	"github.com/unbound-force/gaze/v2/internal/config"
	"github.com/unbound-force/gaze/v2/internal/crap"
)

// TestCrapWithExternalAnalyzer verifies that runCrap correctly uses
// an external analyzer binary via the --analyzer flag. The fake
// analyzer provides canned complexity and coverage data:
//
//   - add:      complexity=2, coverage=90%
//   - multiply: complexity=3, coverage=60%
//   - divide:   complexity=5, coverage=0%
//
// CRAP scores are computed from these values using the standard
// formula: CRAP(c,cov) = c² × (1 - cov)³ + c.
func TestCrapWithExternalAnalyzer(t *testing.T) {
	var stdout, stderr bytes.Buffer

	// Use a temp directory as the "module root" — the external
	// analyzer doesn't need a real Go module.
	moduleDir := t.TempDir()

	// Create a minimal go.mod so crap.Analyze can resolve patterns.
	// The external providers bypass Go tooling, but the framework
	// still validates the module directory.
	goMod := filepath.Join(moduleDir, "go.mod")
	if err := os.WriteFile(goMod, []byte("module fake\ngo 1.25\n"), 0o644); err != nil {
		t.Fatalf("writing go.mod: %v", err)
	}

	opts := crap.DefaultOptions()
	opts.Stderr = &stderr

	err := runCrap(crapParams{
		patterns:     []string{"./..."},
		format:       "json",
		opts:         opts,
		moduleDir:    moduleDir,
		analyzerFlag: fakeBinaryPath,
		stdout:       &stdout,
		stderr:       &stderr,
	})
	if err != nil {
		t.Fatalf("runCrap with external analyzer: %v\nstderr: %s", err, stderr.String())
	}

	// Parse the JSON output to verify CRAP scores.
	var report crap.Report
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatalf("parsing JSON output: %v\nraw: %s", err, stdout.String())
	}

	if len(report.Scores) == 0 {
		t.Fatal("no scores in report")
	}

	// Build a map of function name → CRAP score for verification.
	scores := make(map[string]float64)
	for _, s := range report.Scores {
		scores[s.Function] = s.CRAP
	}

	// Verify CRAP scores match expected values from the fake data.
	// CRAP formula: c² × (1 - cov)³ + c
	//
	// add:      2² × (1 - 0.90)³ + 2 = 4 × 0.001 + 2 = 2.004
	// multiply: 3² × (1 - 0.60)³ + 3 = 9 × 0.064 + 3 = 3.576
	// divide:   5² × (1 - 0.00)³ + 5 = 25 × 1.0 + 5 = 30.0
	wantApprox := map[string]struct {
		min, max float64
	}{
		"add":      {1.5, 3.0},
		"multiply": {3.0, 4.5},
		"divide":   {29.0, 31.0},
	}

	for name, want := range wantApprox {
		got, ok := scores[name]
		if !ok {
			t.Errorf("function %q not found in scores", name)
			continue
		}
		if got < want.min || got > want.max {
			t.Errorf("%s CRAP = %g, want in [%g, %g]", name, got, want.min, want.max)
		}
	}

	// Verify cognitive complexity + GazeCRAP-CC are populated from the
	// external analyzer's cognitive_complexity method (add=2, multiply=3,
	// divide=5). GazeCRAP-CC uses the same formula as CRAP, so with the
	// fake analyzer's identical complexity/cognitive values the two
	// metrics coincide.
	wantCC := map[string]int{"add": 2, "multiply": 3, "divide": 5}
	for _, s := range report.Scores {
		w, ok := wantCC[s.Function]
		if !ok {
			continue
		}
		if s.CognitiveComplexity == nil {
			t.Errorf("%s: cognitive_complexity is nil, want %d", s.Function, w)
			continue
		}
		if *s.CognitiveComplexity != w {
			t.Errorf("%s: cognitive_complexity = %d, want %d", s.Function, *s.CognitiveComplexity, w)
		}
		if s.GazeCRAPCC == nil {
			t.Errorf("%s: gaze_crap_cc is nil, want populated", s.Function)
		}
	}

	// Verify the test-file function (tests/test_ops.py::test_add) was
	// filtered out of CRAP scoring entirely (spec Scenario 1).
	if len(report.Scores) != 3 {
		t.Errorf("got %d scores, want 3 (test file should be excluded): %v",
			len(report.Scores), scores)
	}
	if _, ok := scores["test_add"]; ok {
		t.Errorf("test_add should be excluded from CRAP scores")
	}
	if report.Summary.TotalFunctions != 3 {
		t.Errorf("TotalFunctions = %d, want 3 (test file should be excluded)",
			report.Summary.TotalFunctions)
	}
	// divide is the only source function with 0% coverage → the sole
	// add_tests entry. If test_add leaked it would also be 0%-coverage and
	// push this to 2.
	if got := report.Summary.FixStrategyCounts[crap.FixAddTests]; got != 1 {
		t.Errorf("add_tests fix-strategy count = %d, want 1 (test file must not contribute)", got)
	}
	for _, action := range report.Summary.RecommendedActions {
		if action.Function == "test_add" {
			t.Errorf("test_add leaked into recommended_actions")
		}
	}

	// Verify the stderr mentions the external analyzer.
	stderrStr := stderr.String()
	if !bytes.Contains([]byte(stderrStr), []byte("fake-analyzer")) {
		t.Errorf("stderr should mention analyzer name, got: %s", stderrStr)
	}
}

func TestCrapWithExternalAnalyzer_HTML(t *testing.T) {
	moduleDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(moduleDir, "go.mod"), []byte("module fake\ngo 1.25\n"), 0o644); err != nil {
		t.Fatalf("writing go.mod: %v", err)
	}
	var stdout, stderr bytes.Buffer
	opts := crap.DefaultOptions()
	opts.Stderr = &stderr

	err := runCrap(crapParams{
		patterns:     []string{"./..."},
		format:       "html",
		opts:         opts,
		moduleDir:    moduleDir,
		analyzerFlag: fakeBinaryPath,
		stdout:       &stdout,
		stderr:       &stderr,
	})
	if err != nil {
		t.Fatalf("runCrap HTML with external analyzer: %v\nstderr: %s", err, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{"<title>Gaze CRAP Report</title>", "add", "multiply", "divide"} {
		if !strings.Contains(out, want) {
			t.Errorf("expected external-analyzer HTML to contain %q", want)
		}
	}
}

// TestCrapWithExternalAnalyzer_NotFound verifies that a nonexistent
// analyzer binary produces a clear error.
func TestCrapWithExternalAnalyzer_NotFound(t *testing.T) {
	var stdout, stderr bytes.Buffer

	opts := crap.DefaultOptions()
	opts.Stderr = &stderr

	err := runCrap(crapParams{
		patterns:     []string{"./..."},
		format:       "text",
		opts:         opts,
		moduleDir:    t.TempDir(),
		analyzerFlag: "/nonexistent/analyzer",
		stdout:       &stdout,
		stderr:       &stderr,
	})
	if err == nil {
		t.Fatal("expected error for nonexistent analyzer")
	}
}

// TestCrapWithExternalAnalyzer_BypassesFindModuleRoot verifies that
// runCrap with --analyzer set does NOT call FindModuleRoot. This is
// the regression test for issue #250: gaze crap --analyzer fails
// with 'no go.mod found' for non-Go projects.
func TestCrapWithExternalAnalyzer_BypassesFindModuleRoot(t *testing.T) {
	var stdout, stderr bytes.Buffer

	opts := crap.DefaultOptions()
	opts.Stderr = &stderr

	err := runCrap(crapParams{
		patterns:     []string{"."},
		format:       "text",
		opts:         opts,
		moduleDir:    t.TempDir(), // directory without go.mod
		analyzerFlag: "nonexistent-analyzer",
		stdout:       &stdout,
		stderr:       &stderr,
	})
	if err == nil {
		t.Fatal("expected error for nonexistent analyzer")
	}
	errMsg := err.Error()

	// The error must NOT be about FindModuleRoot — that's the bug.
	if strings.Contains(errMsg, "finding module root") {
		t.Errorf("error should not mention FindModuleRoot, got: %s", errMsg)
	}
	if strings.Contains(errMsg, "no go.mod found") {
		t.Errorf("error should not mention go.mod, got: %s", errMsg)
	}

	// The error MUST be about the analyzer binary (proving the
	// external analyzer path was reached).
	if !strings.Contains(errMsg, "discovering analyzer") && !strings.Contains(errMsg, "not found") {
		t.Errorf("error should be about analyzer discovery, got: %s", errMsg)
	}
}

// TestRunCrap_GoNativePath_FindModuleRootFailure verifies that runCrap
// without --analyzer, called from a directory without go.mod, returns
// an error with the "finding module root" wrapping format. This proves
// FindModuleRoot was moved into runCrap and the error format is preserved.
func TestRunCrap_GoNativePath_FindModuleRootFailure(t *testing.T) {
	var stdout, stderr bytes.Buffer

	opts := crap.DefaultOptions()
	opts.Stderr = &stderr

	err := runCrap(crapParams{
		patterns:  []string{"."},
		format:    "text",
		opts:      opts,
		moduleDir: t.TempDir(), // directory without go.mod
		stdout:    &stdout,
		stderr:    &stderr,
	})
	if err == nil {
		t.Fatal("expected error when moduleDir has no go.mod")
	}
	if !strings.Contains(err.Error(), "finding module root") {
		t.Errorf("error should contain 'finding module root', got: %s", err)
	}
}

// TestQualityWithExternalAnalyzer_HappyPath verifies the full quality
// pipeline with an external analyzer that supports test_mapping.
// The fake analyzer provides:
//   - analyze: divide (ReturnValue+ErrorReturn), multiply (ReturnValue), add (no effects)
//   - test_mapping: test_multiply → multiply:ReturnValue, test_divide_basic → divide:ReturnValue,
//     test_divide_error → divide:ErrorReturn
//
// Expected quality report: 3 test functions. Per-test assertion-detection
// confidence is the fraction of that test's mapping rows with a recognized
// (non-empty) assertion_type: test_multiply=100, test_divide_basic=100,
// test_divide_error=0. Summary confidence is the arithmetic mean = 67.
func TestQualityWithExternalAnalyzer_HappyPath(t *testing.T) {
	var stdout, stderr bytes.Buffer

	moduleDir := t.TempDir()
	goMod := filepath.Join(moduleDir, "go.mod")
	if err := os.WriteFile(goMod, []byte("module fake\ngo 1.25\n"), 0o644); err != nil {
		t.Fatalf("writing go.mod: %v", err)
	}

	err := runQuality(qualityParams{
		patterns:     []string{"./..."},
		format:       "json",
		analyzerFlag: fakeBinaryPath,
		stdout:       &stdout,
		stderr:       &stderr,
	})
	if err != nil {
		t.Fatalf("runQuality with external analyzer: %v\nstderr: %s", err, stderr.String())
	}

	// Parse JSON output.
	var output struct {
		QualityReports []struct {
			TestFunction                 string `json:"test_function"`
			AssertionCount               int    `json:"assertion_count"`
			AssertionDetectionConfidence int    `json:"assertion_detection_confidence"`
			ContractCoverage             struct {
				Percentage         float64 `json:"percentage"`
				CoveredCount       int     `json:"covered_count"`
				TotalContractual   int     `json:"total_contractual"`
				NoContractExpected bool    `json:"no_contract_expected"`
				Reason             string  `json:"reason"`
			} `json:"contract_coverage"`
		} `json:"quality_reports"`
		Summary struct {
			TotalTests                   int     `json:"total_tests"`
			AverageContractCoverage      float64 `json:"average_contract_coverage"`
			AssertionDetectionConfidence int     `json:"assertion_detection_confidence"`
			ClassificationCounts         struct {
				Contractual int `json:"contractual"`
				Incidental  int `json:"incidental"`
				Ambiguous   int `json:"ambiguous"`
			} `json:"classification_counts"`
		} `json:"quality_summary"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &output); err != nil {
		t.Fatalf("parsing JSON output: %v\nraw: %s", err, stdout.String())
	}

	if len(output.QualityReports) != 4 {
		t.Fatalf("got %d quality reports, want 4", len(output.QualityReports))
	}

	// Per-test-function confidence: fraction of that test's mapping rows
	// with a recognized (non-empty) assertion_type.
	wantConfidence := map[string]int{
		"test_multiply":     100,
		"test_divide_basic": 100,
		"test_divide_error": 0,
		"test_add":          0,
	}
	seen := make(map[string]bool)
	for _, r := range output.QualityReports {
		want, ok := wantConfidence[r.TestFunction]
		if !ok {
			t.Errorf("unexpected test function %q in report", r.TestFunction)
			continue
		}
		seen[r.TestFunction] = true
		if r.AssertionCount != 1 {
			t.Errorf("%s AssertionCount = %d, want 1", r.TestFunction, r.AssertionCount)
		}
		if r.AssertionDetectionConfidence != want {
			t.Errorf("%s AssertionDetectionConfidence = %d, want %d",
				r.TestFunction, r.AssertionDetectionConfidence, want)
		}
	}
	if len(seen) != 4 {
		t.Errorf("got %d distinct test functions, want 4", len(seen))
	}

	// test_multiply targets multiply, which has 1 contractual effect
	// (ReturnValue) covered by 1 mapping → 100% contract coverage.
	for _, r := range output.QualityReports {
		if r.TestFunction != "test_multiply" {
			continue
		}
		if r.ContractCoverage.Percentage != 100 {
			t.Errorf("test_multiply ContractCoverage.Percentage = %g, want 100",
				r.ContractCoverage.Percentage)
		}
		if r.ContractCoverage.CoveredCount != 1 {
			t.Errorf("test_multiply CoveredCount = %d, want 1", r.ContractCoverage.CoveredCount)
		}
		if r.ContractCoverage.TotalContractual != 1 {
			t.Errorf("test_multiply TotalContractual = %d, want 1",
				r.ContractCoverage.TotalContractual)
		}
	}

	if output.Summary.TotalTests != 4 {
		t.Errorf("Summary.TotalTests = %d, want 4", output.Summary.TotalTests)
	}
	// Average over 3 non-sentinel reports: (100 + 50 + 50) / 3 ≈ 66.67.
	// test_add is a no-contract-expected report and is excluded.
	wantAvgCoverage := (100.0 + 50.0 + 50.0) / 3.0
	if output.Summary.AverageContractCoverage != wantAvgCoverage {
		t.Errorf("Summary.AverageContractCoverage = %g, want %g",
			output.Summary.AverageContractCoverage, wantAvgCoverage)
	}
	// Mean of per-report confidence: (100 + 100 + 0 + 0) / 4 → 50.
	if output.Summary.AssertionDetectionConfidence != 50 {
		t.Errorf("Summary.AssertionDetectionConfidence = %d, want 50",
			output.Summary.AssertionDetectionConfidence)
	}

	// test_add targets `add`, which the analyzer reports with zero side
	// effects; test_add lives in the analyzer's discover test_files set, so
	// its report is marked no-contract-expected rather than "0% coverage".
	for _, r := range output.QualityReports {
		if r.TestFunction != "test_add" {
			continue
		}
		if !r.ContractCoverage.NoContractExpected {
			t.Errorf("test_add NoContractExpected = false, want true")
		}
		if r.ContractCoverage.Reason != "test_function_no_target_effects" {
			t.Errorf("test_add Reason = %q, want %q", r.ContractCoverage.Reason, "test_function_no_target_effects")
		}
	}

	// The headline feature: the analyzer's analyze response emits three
	// side effects, all classified "contractual" (divide:ReturnValue,
	// divide:ErrorReturn, multiply:ReturnValue), surfaced as a
	// classification_counts distribution in the quality summary.
	cc := output.Summary.ClassificationCounts
	if cc.Contractual != 3 || cc.Incidental != 0 || cc.Ambiguous != 0 {
		t.Errorf("classification_counts = %+v, want contractual=3 incidental=0 ambiguous=0", cc)
	}

	// Verify stderr mentions the external analyzer.
	stderrStr := stderr.String()
	if !strings.Contains(stderrStr, "fake-analyzer") {
		t.Errorf("stderr should mention analyzer name, got: %s", stderrStr)
	}
}

func TestQualityWithExternalAnalyzer_HTMLTypedOutput(t *testing.T) {
	moduleDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(moduleDir, "go.mod"), []byte("module fake\ngo 1.25\n"), 0o644); err != nil {
		t.Fatalf("writing go.mod: %v", err)
	}
	var stdout, stderr bytes.Buffer

	err := runQuality(qualityParams{
		patterns:     []string{"./..."},
		format:       "html",
		analyzerFlag: fakeBinaryPath,
		stdout:       &stdout,
		stderr:       &stderr,
	})
	if err != nil {
		t.Fatalf("runQuality HTML with external analyzer: %v\nstderr: %s", err, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{
		"<title>Gaze Quality Report</title>",
		"Classification Counts",
		"test_multiply",
		"test_divide_basic",
		"test_divide_error",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("expected typed external-analyzer HTML to contain %q", want)
		}
	}
}

// TestQualityWithExternalAnalyzer_NoTestMapping_NoThresholds verifies
// that when the analyzer doesn't support test_mapping and no thresholds
// are set, the command succeeds with a zero-coverage report.
func TestQualityWithExternalAnalyzer_NoTestMapping_NoThresholds(t *testing.T) {
	var stdout, stderr bytes.Buffer

	moduleDir := t.TempDir()
	goMod := filepath.Join(moduleDir, "go.mod")
	if err := os.WriteFile(goMod, []byte("module fake\ngo 1.25\n"), 0o644); err != nil {
		t.Fatalf("writing go.mod: %v", err)
	}

	// Use --crash-after=test_mapping so the fake analyzer supports
	// test_mapping in capabilities but crashes if called. We need
	// to test the "no test_mapping capability" path, which requires
	// a fake that declares test_mapping: false.
	// Since we can't easily change the fake's capabilities, we test
	// the handler function directly.
	err := handleQualityNoTestMapping(qualityParams{
		stdout: &stdout,
		stderr: &stderr,
		format: "json",
	}, &adapter.Providers{AnalyzerName: "test-analyzer"})

	if err != nil {
		t.Fatalf("expected nil error with no thresholds, got: %v", err)
	}

	stderrStr := stderr.String()
	if !strings.Contains(stderrStr, "does not support test_mapping") {
		t.Errorf("expected test_mapping warning in stderr, got: %s", stderrStr)
	}
	if !strings.Contains(stderrStr, "test-analyzer") {
		t.Errorf("expected analyzer name in stderr, got: %s", stderrStr)
	}

	// Verify JSON output contains the reason field.
	if stdout.Len() == 0 {
		t.Fatal("expected non-empty stdout")
	}
	var jsonOutput map[string]json.RawMessage
	if err := json.Unmarshal(stdout.Bytes(), &jsonOutput); err != nil {
		t.Fatalf("invalid JSON output: %v", err)
	}
	summaryRaw, ok := jsonOutput["quality_summary"]
	if !ok {
		t.Fatal("JSON output missing 'quality_summary' key")
	}
	var summaryMap map[string]any
	if err := json.Unmarshal(summaryRaw, &summaryMap); err != nil {
		t.Fatalf("invalid quality_summary JSON: %v", err)
	}
	reason, _ := summaryMap["reason"].(string)
	if reason != "test_mapping_unavailable" {
		t.Errorf("quality_summary.reason = %q, want %q", reason, "test_mapping_unavailable")
	}
}

// TestQualityWithExternalAnalyzer_NoTestMapping_WithThresholds verifies
// that when the analyzer doesn't support test_mapping and thresholds
// are set, the command returns an error.
func TestQualityWithExternalAnalyzer_NoTestMapping_WithThresholds(t *testing.T) {
	var stdout, stderr bytes.Buffer

	err := handleQualityNoTestMapping(qualityParams{
		stdout:              &stdout,
		stderr:              &stderr,
		format:              "json",
		minContractCoverage: 50,
	}, &adapter.Providers{AnalyzerName: "test-analyzer"})

	if err == nil {
		t.Fatal("expected error when thresholds are set but test_mapping unavailable")
	}
	if !strings.Contains(err.Error(), "quality thresholds cannot be evaluated") {
		t.Errorf("expected threshold evaluation error, got: %s", err.Error())
	}
}

// TestQualityWithExternalAnalyzer_TestMappingError_NoThresholds verifies
// that when test_mapping fails and no thresholds are set, the command
// succeeds with a zero-coverage report.
func TestQualityWithExternalAnalyzer_TestMappingError_NoThresholds(t *testing.T) {
	var stdout, stderr bytes.Buffer

	fetchErr := fmt.Errorf("connection refused")
	err := handleQualityTestMappingError(qualityParams{
		stdout: &stdout,
		stderr: &stderr,
		format: "json",
	}, &adapter.Providers{AnalyzerName: "test-analyzer"}, fetchErr)

	if err != nil {
		t.Fatalf("expected nil error with no thresholds, got: %v", err)
	}

	stderrStr := stderr.String()
	if !strings.Contains(stderrStr, "test_mapping failed") {
		t.Errorf("expected test_mapping failure warning in stderr, got: %s", stderrStr)
	}
	if !strings.Contains(stderrStr, "connection refused") {
		t.Errorf("expected underlying error in stderr, got: %s", stderrStr)
	}

	// Verify JSON output contains the reason field with error details.
	if stdout.Len() == 0 {
		t.Fatal("expected non-empty stdout")
	}
	var jsonOutput map[string]json.RawMessage
	if err := json.Unmarshal(stdout.Bytes(), &jsonOutput); err != nil {
		t.Fatalf("invalid JSON output: %v", err)
	}
	summaryRaw, ok := jsonOutput["quality_summary"]
	if !ok {
		t.Fatal("JSON output missing 'quality_summary' key")
	}
	var summaryMap map[string]any
	if err := json.Unmarshal(summaryRaw, &summaryMap); err != nil {
		t.Fatalf("invalid quality_summary JSON: %v", err)
	}
	reason, _ := summaryMap["reason"].(string)
	if reason != "test_mapping_error" {
		t.Errorf("quality_summary.reason = %q, want %q", reason, "test_mapping_error")
	}
}

// TestQualityWithExternalAnalyzer_TestMappingError_WithThresholds verifies
// that when test_mapping fails and thresholds are set, the command
// returns an error wrapping the original fetch error.
func TestQualityWithExternalAnalyzer_TestMappingError_WithThresholds(t *testing.T) {
	var stdout, stderr bytes.Buffer

	fetchErr := fmt.Errorf("connection refused")
	err := handleQualityTestMappingError(qualityParams{
		stdout:               &stdout,
		stderr:               &stderr,
		format:               "json",
		maxOverSpecification: 10,
	}, &adapter.Providers{AnalyzerName: "test-analyzer"}, fetchErr)

	if err == nil {
		t.Fatal("expected error when thresholds are set but test_mapping failed")
	}
	if !strings.Contains(err.Error(), "test_mapping failed") {
		t.Errorf("expected test_mapping failed error, got: %s", err.Error())
	}
	if !strings.Contains(err.Error(), "connection refused") {
		t.Errorf("expected underlying error in wrapped message, got: %s", err.Error())
	}
}

// TestQualityWithExternalAnalyzer_BinaryNotFound verifies that --analyzer
// on gaze quality attempts to run the external analyzer and fails cleanly
// when the binary does not exist.
func TestQualityWithExternalAnalyzer_BinaryNotFound(t *testing.T) {
	var stdout, stderr bytes.Buffer

	err := runQuality(qualityParams{
		patterns:     []string{"./..."},
		format:       "text",
		analyzerFlag: "some-analyzer",
		stdout:       &stdout,
		stderr:       &stderr,
	})
	if err == nil {
		t.Fatal("expected error for nonexistent analyzer binary")
	}
	// The error should be about the analyzer not being found, NOT
	// about the flag being unsupported.
	errMsg := err.Error()
	if strings.Contains(errMsg, "not yet supported") {
		t.Errorf("--analyzer should be accepted for quality now, got: %s", errMsg)
	}
	if !strings.Contains(errMsg, "not found") && !strings.Contains(errMsg, "spawning") {
		t.Errorf("expected discovery/spawn error, got: %s", errMsg)
	}
}

// TestQualityWithExternalAnalyzer_RejectsTarget verifies that --target
// is rejected when used with --analyzer or --language (Go-specific SSA feature).
func TestQualityWithExternalAnalyzer_RejectsTarget(t *testing.T) {
	var stdout, stderr bytes.Buffer

	err := runQuality(qualityParams{
		patterns:     []string{"./..."},
		format:       "text",
		analyzerFlag: "some-analyzer",
		targetFunc:   "SomeFunc",
		stdout:       &stdout,
		stderr:       &stderr,
	})
	if err == nil {
		t.Fatal("expected error for --target with --analyzer")
	}
	if !strings.Contains(err.Error(), "--target is not supported with --analyzer or --language") {
		t.Errorf("expected target rejection error, got: %s", err.Error())
	}
}

// TestQualityWithExternalAnalyzer_RejectsAIMapper verifies that
// --ai-mapper is rejected when used with --analyzer or --language.
func TestQualityWithExternalAnalyzer_RejectsAIMapper(t *testing.T) {
	var stdout, stderr bytes.Buffer

	err := runQuality(qualityParams{
		patterns:     []string{"./..."},
		format:       "text",
		analyzerFlag: "some-analyzer",
		aiMapper:     "claude",
		stdout:       &stdout,
		stderr:       &stderr,
	})
	if err == nil {
		t.Fatal("expected error for --ai-mapper with --analyzer")
	}
	if !strings.Contains(err.Error(), "--ai-mapper is not supported with --analyzer or --language") {
		t.Errorf("expected ai-mapper rejection error, got: %s", err.Error())
	}
}

// TestQualityWithExternalAnalyzer_RejectsIncludeUnexported verifies that
// --include-unexported is rejected when used with --analyzer or --language (Go-specific feature).
func TestQualityWithExternalAnalyzer_RejectsIncludeUnexported(t *testing.T) {
	var stdout, stderr bytes.Buffer

	err := runQuality(qualityParams{
		patterns:          []string{"./..."},
		format:            "text",
		analyzerFlag:      "some-analyzer",
		includeUnexported: true,
		stdout:            &stdout,
		stderr:            &stderr,
	})
	if err == nil {
		t.Fatal("expected error for --include-unexported with --analyzer")
	}
	if !strings.Contains(err.Error(), "--include-unexported is not supported with --analyzer or --language") {
		t.Errorf("expected include-unexported rejection error, got: %s", err.Error())
	}
}

// TestReportWithExternalAnalyzer_BypassesFindModuleRoot verifies that
// runReport with --analyzer set does NOT call FindModuleRoot. This is
// the regression test for issue #257: gaze report --analyzer fails
// with 'no go.mod found' for non-Go projects (same pattern as #250).
func TestReportWithExternalAnalyzer_BypassesFindModuleRoot(t *testing.T) {
	// Run from a temporary directory that has no go.mod, so
	// FindModuleRoot would fail if it were called.
	t.Chdir(t.TempDir())

	var stdout, stderr bytes.Buffer

	err := runReport(reportParams{
		patterns:     []string{"."},
		format:       "json",
		analyzerFlag: "nonexistent-analyzer",
		languageFlag: "python",
		stdout:       &stdout,
		stderr:       &stderr,
	})
	if err == nil {
		t.Fatal("expected error for nonexistent analyzer")
	}
	errMsg := err.Error()

	// The error must NOT be about FindModuleRoot — that's the bug.
	if strings.Contains(errMsg, "finding module root") {
		t.Errorf("error should not mention FindModuleRoot, got: %s", errMsg)
	}
	if strings.Contains(errMsg, "no go.mod found") {
		t.Errorf("error should not mention go.mod, got: %s", errMsg)
	}

	// The error MUST be about the analyzer binary (proving the
	// external analyzer path was reached).
	if !strings.Contains(errMsg, "discovering analyzer") && !strings.Contains(errMsg, "not found") {
		t.Errorf("error should be about analyzer discovery, got: %s", errMsg)
	}
}

// TestCrapWithLanguageOnly_TriggersExternalPath verifies that runCrap
// with only --language set (no --analyzer) dispatches to the external
// analyzer path rather than silently falling through to Go-native
// analysis. This is the regression test for the --language-only
// dispatch inconsistency fixed alongside issue #278.
func TestCrapWithLanguageOnly_TriggersExternalPath(t *testing.T) {
	t.Chdir(t.TempDir())

	var stdout, stderr bytes.Buffer
	opts := crap.DefaultOptions()
	opts.Stderr = &stderr

	err := runCrap(crapParams{
		patterns:     []string{"."},
		format:       "text",
		opts:         opts,
		moduleDir:    t.TempDir(), // no go.mod — Go-native path would fail differently
		languageFlag: "zz-nodiscover-test-language",
		stdout:       &stdout,
		stderr:       &stderr,
	})
	if err == nil {
		t.Fatal("expected error when --language resolves to no analyzer")
	}
	errMsg := err.Error()
	// The error must NOT be about FindModuleRoot — that would prove the
	// Go-native path was (incorrectly) taken.
	if strings.Contains(errMsg, "finding module root") {
		t.Errorf("error should not mention FindModuleRoot, got: %s", errMsg)
	}
	if !strings.Contains(errMsg, "no analyzer found for language") {
		t.Errorf("error should be about language discovery, got: %s", errMsg)
	}
}

// TestQualityWithLanguageOnly_TriggersExternalPath verifies that runQuality
// with only --language set (no --analyzer) dispatches to the external
// analyzer path rather than silently falling through to Go-native
// analysis. This is the runQuality equivalent of
// TestCrapWithLanguageOnly_TriggersExternalPath — runQuality is the path
// that produces classification_counts from the external analyzer.
func TestQualityWithLanguageOnly_TriggersExternalPath(t *testing.T) {
	t.Chdir(t.TempDir())

	var stdout, stderr bytes.Buffer

	err := runQuality(qualityParams{
		patterns:     []string{"."},
		format:       "text",
		languageFlag: "zz-nodiscover-test-language",
		stdout:       &stdout,
		stderr:       &stderr,
	})
	if err == nil {
		t.Fatal("expected error when --language resolves to no analyzer")
	}
	errMsg := err.Error()
	// The error must NOT be about FindModuleRoot — that would prove the
	// Go-native path was (incorrectly) taken.
	if strings.Contains(errMsg, "finding module root") {
		t.Errorf("error should not mention FindModuleRoot, got: %s", errMsg)
	}
	if !strings.Contains(errMsg, "no analyzer found for language") {
		t.Errorf("error should be about language discovery, got: %s", errMsg)
	}
}

// TestReportWithLanguageOnly_TriggersExternalPath verifies that runReport
// with only --language set (no --analyzer) dispatches to the external
// analyzer path rather than silently falling through to Go-native
// analysis. This is the runReport equivalent of
// TestCrapWithLanguageOnly_TriggersExternalPath; JSON format avoids the
// AI adapter so the analyzer-discovery gate is the only failure point.
func TestReportWithLanguageOnly_TriggersExternalPath(t *testing.T) {
	t.Chdir(t.TempDir())

	var stdout, stderr bytes.Buffer

	err := runReport(reportParams{
		patterns:     []string{"."},
		format:       "json",
		languageFlag: "zz-nodiscover-test-language",
		stdout:       &stdout,
		stderr:       &stderr,
	})
	if err == nil {
		t.Fatal("expected error when --language resolves to no analyzer")
	}
	errMsg := err.Error()
	// The error must NOT be about FindModuleRoot — that would prove the
	// Go-native path was (incorrectly) taken.
	if strings.Contains(errMsg, "finding module root") {
		t.Errorf("error should not mention FindModuleRoot, got: %s", errMsg)
	}
	if !strings.Contains(errMsg, "no analyzer found for language") {
		t.Errorf("error should be about language discovery, got: %s", errMsg)
	}
}

// TestRunReport_GoNativePath_FindModuleRootFailure verifies that
// runReport without --analyzer, called from a directory without
// go.mod, returns an error with the "finding module root" wrapping
// format. This proves FindModuleRoot runs in the Go-native path.
func TestRunReport_GoNativePath_FindModuleRootFailure(t *testing.T) {
	t.Chdir(t.TempDir())

	var stdout, stderr bytes.Buffer

	err := runReport(reportParams{
		patterns: []string{"."},
		format:   "json",
		stdout:   &stdout,
		stderr:   &stderr,
	})
	if err == nil {
		t.Fatal("expected error when cwd has no go.mod")
	}
	if !strings.Contains(err.Error(), "finding module root") {
		t.Errorf("error should contain 'finding module root', got: %s", err)
	}
}

// TestReportWithExternalAnalyzer_DocscanPopulated verifies that the external
// report path wires the analyzer session into the docscan step so the payload
// carries a populated api_coverage section.
func TestReportWithExternalAnalyzer_DocscanPopulated(t *testing.T) {
	moduleDir := t.TempDir()
	goMod := filepath.Join(moduleDir, "go.mod")
	if err := os.WriteFile(goMod, []byte("module fake\ngo 1.25\n"), 0o644); err != nil {
		t.Fatalf("writing go.mod: %v", err)
	}

	var stderr bytes.Buffer
	analyzeFunc, cleanup, err := buildExternalReportAnalyzeFunc(
		context.Background(), fakeBinaryPath, "python", moduleDir, moduleDir, []string{"./..."}, &stderr,
		aireport.AllSections().Steps())
	if err != nil {
		t.Fatalf("buildExternalReportAnalyzeFunc: %v", err)
	}
	defer cleanup()

	payload, err := analyzeFunc([]string{"./..."}, moduleDir)
	if err != nil {
		t.Fatalf("analyzeFunc: %v\nstderr: %s", err, stderr.String())
	}

	if payload.Docscan == nil {
		t.Fatal("payload.Docscan is nil, expected docscan envelope")
	}

	var env struct {
		APICoverage map[string]interface{} `json:"api_coverage"`
	}
	if err := json.Unmarshal(payload.Docscan, &env); err != nil {
		t.Fatalf("unmarshal docscan envelope: %v\nraw: %s", err, string(payload.Docscan))
	}
	if env.APICoverage == nil {
		t.Fatal("api_coverage is null, expected populated")
	}
	if env.APICoverage["source"] != "doc_coverage" {
		t.Errorf("api_coverage source = %v, want doc_coverage", env.APICoverage["source"])
	}
	if env.APICoverage["total_symbols"] != float64(3) {
		t.Errorf("api_coverage total_symbols = %v, want 3", env.APICoverage["total_symbols"])
	}
	if env.APICoverage["documented_symbols"] != float64(2) {
		t.Errorf("api_coverage documented_symbols = %v, want 2", env.APICoverage["documented_symbols"])
	}
}

// TestReportWithExternalAnalyzer_QualityPopulated verifies that the report
// pipeline builds its quality section from the analyzer's test_mapping data
// in the same JSON shape `gaze quality` emits, and that the summary values
// the renderer needs land on the payload.
func TestReportWithExternalAnalyzer_QualityPopulated(t *testing.T) {
	moduleDir := t.TempDir()
	goMod := filepath.Join(moduleDir, "go.mod")
	if err := os.WriteFile(goMod, []byte("module fake\ngo 1.25\n"), 0o644); err != nil {
		t.Fatalf("writing go.mod: %v", err)
	}

	var stderr bytes.Buffer
	analyzeFunc, cleanup, err := buildExternalReportAnalyzeFunc(
		context.Background(), fakeBinaryPath, "python", moduleDir, moduleDir, []string{"./..."}, &stderr,
		aireport.AllSections().Steps())
	if err != nil {
		t.Fatalf("buildExternalReportAnalyzeFunc: %v", err)
	}
	defer cleanup()

	payload, err := analyzeFunc([]string{"./..."}, moduleDir)
	if err != nil {
		t.Fatalf("analyzeFunc: %v\nstderr: %s", err, stderr.String())
	}

	if payload.Errors.Quality != nil {
		t.Fatalf("errors.quality = %q, want nil", *payload.Errors.Quality)
	}
	if payload.Errors.Classify != nil {
		t.Fatalf("errors.classify = %q, want nil", *payload.Errors.Classify)
	}
	if payload.Quality == nil {
		t.Fatal("payload.Quality is nil, want the external quality section")
	}

	// Same top-level shape as `gaze quality --format=json`.
	var topLevel map[string]json.RawMessage
	if err := json.Unmarshal(payload.Quality, &topLevel); err != nil {
		t.Fatalf("unmarshal quality payload: %v\nraw: %s", err, string(payload.Quality))
	}
	for _, key := range []string{"quality_reports", "quality_summary"} {
		if _, ok := topLevel[key]; !ok {
			t.Errorf("quality payload missing %q key", key)
		}
	}
	if len(topLevel) != 2 {
		t.Errorf("quality payload has %d top-level keys, want 2", len(topLevel))
	}

	var quality struct {
		Reports []json.RawMessage `json:"quality_reports"`
		Summary struct {
			TotalTests              int     `json:"total_tests"`
			AverageContractCoverage float64 `json:"average_contract_coverage"`
			ClassificationCounts    struct {
				Contractual int `json:"contractual"`
				Incidental  int `json:"incidental"`
				Ambiguous   int `json:"ambiguous"`
			} `json:"classification_counts"`
		} `json:"quality_summary"`
	}
	if err := json.Unmarshal(payload.Quality, &quality); err != nil {
		t.Fatalf("unmarshal quality summary: %v", err)
	}
	if len(quality.Reports) == 0 {
		t.Fatal("quality payload has no reports")
	}
	if quality.Summary.TotalTests != len(quality.Reports) {
		t.Errorf("total_tests = %d, want %d", quality.Summary.TotalTests, len(quality.Reports))
	}
	if quality.Summary.AverageContractCoverage <= 0 {
		t.Errorf("average_contract_coverage = %v, want > 0", quality.Summary.AverageContractCoverage)
	}

	counts := quality.Summary.ClassificationCounts
	if counts.Contractual+counts.Ambiguous+counts.Incidental == 0 {
		t.Fatal("classification_counts are empty")
	}

	// The payload summary mirrors the quality summary so the renderer never
	// re-derives coverage or classification from the raw section.
	if payload.Summary.AvgContractCoverage == nil {
		t.Fatal("summary.avg_contract_coverage is nil")
	}
	if got, want := *payload.Summary.AvgContractCoverage, int(quality.Summary.AverageContractCoverage); got != want {
		t.Errorf("summary avg contract coverage = %d, want %d", got, want)
	}
	if payload.Summary.Contractual != counts.Contractual ||
		payload.Summary.Ambiguous != counts.Ambiguous ||
		payload.Summary.Incidental != counts.Incidental {
		t.Errorf("summary classification counts = (%d, %d, %d), want (%d, %d, %d)",
			payload.Summary.Contractual, payload.Summary.Ambiguous, payload.Summary.Incidental,
			counts.Contractual, counts.Ambiguous, counts.Incidental)
	}
}

// TestReportWithExternalAnalyzer_QualityNoTestMapping verifies that a
// selected quality step records a step error when the analyzer cannot supply
// test_mapping, so the rendered report shows a warning callout instead of a
// fabricated section.
func TestReportWithExternalAnalyzer_QualityNoTestMapping(t *testing.T) {
	payload := &aireport.ReportPayload{}
	providers := &adapter.Providers{AnalyzerName: "test-analyzer"}

	applyExternalReportQuality(payload, []string{"./..."}, t.TempDir(), providers, nil,
		aireport.AllSections().Steps())

	if payload.Quality != nil {
		t.Errorf("payload.Quality = %s, want nil", string(payload.Quality))
	}
	if payload.Summary.AvgContractCoverage != nil {
		t.Errorf("summary avg contract coverage = %d, want nil", *payload.Summary.AvgContractCoverage)
	}
	if payload.Errors.Quality == nil {
		t.Fatal("errors.quality is nil, want the test_mapping warning")
	}
	if !strings.Contains(*payload.Errors.Quality, "does not support test_mapping") {
		t.Errorf("errors.quality = %q, want a test_mapping warning", *payload.Errors.Quality)
	}
	if payload.Errors.Classify == nil {
		t.Fatal("errors.classify is nil, want a skipped-step note")
	}

	report, err := aireport.RenderMarkdown(payload, aireport.AIOutcome{})
	if err != nil {
		t.Fatalf("render markdown: %v", err)
	}
	if !strings.Contains(report, "> ⚠️ Quality analysis unavailable:") {
		t.Error("report is missing the quality unavailable callout")
	}
	if !strings.Contains(report, "> ⚠️ Classification analysis unavailable:") {
		t.Error("report is missing the classification unavailable callout")
	}
}

// TestReportWithExternalAnalyzer_QualityTestMappingError verifies that a
// runtime test_mapping failure records a step error and never fabricates
// coverage, so the rendered section is a warning callout.
func TestReportWithExternalAnalyzer_QualityTestMappingError(t *testing.T) {
	moduleDir := t.TempDir()
	goMod := filepath.Join(moduleDir, "go.mod")
	if err := os.WriteFile(goMod, []byte("module fake\ngo 1.25\n"), 0o644); err != nil {
		t.Fatalf("writing go.mod: %v", err)
	}

	var stderr bytes.Buffer
	cfg := config.LoadFromDir(moduleDir, &stderr)

	// The analyzer answers analyze, then exits, so the test_mapping call
	// fails at the transport level while the capability is still advertised.
	session := adapter.NewSession(fakeBinaryPath, []string{"--stdio", "--crash-after=analyze"},
		moduleDir, []string{"./..."}, &stderr, cfg)
	providers, err := session.Initialize()
	if err != nil {
		t.Fatalf("initialize analyzer: %v\nstderr: %s", err, stderr.String())
	}
	defer func() { _ = session.Close() }()

	if !providers.Capabilities.TestMapping {
		t.Fatal("fake analyzer does not advertise test_mapping")
	}

	payload := &aireport.ReportPayload{}
	applyExternalReportQuality(payload, []string{"./..."}, moduleDir, providers, session,
		aireport.AllSections().Steps())

	if payload.Quality != nil {
		t.Errorf("payload.Quality = %s, want nil", string(payload.Quality))
	}
	if payload.Summary.AvgContractCoverage != nil {
		t.Errorf("summary avg contract coverage = %d, want nil", *payload.Summary.AvgContractCoverage)
	}
	if payload.Errors.Quality == nil {
		t.Fatal("errors.quality is nil, want the test_mapping failure")
	}
	if !strings.Contains(*payload.Errors.Quality, "test_mapping failed") {
		t.Errorf("errors.quality = %q, want a test_mapping failure", *payload.Errors.Quality)
	}

	report, err := aireport.RenderMarkdown(payload, aireport.AIOutcome{})
	if err != nil {
		t.Fatalf("render markdown: %v", err)
	}
	if !strings.Contains(report, "> ⚠️ Quality analysis unavailable:") {
		t.Error("report is missing the quality unavailable callout")
	}
}

// TestReportWithExternalAnalyzer_QualitySectionOnly verifies that a focused
// section set builds the quality section even though the CRAP step is not
// selected. Regression guard: the external path used to return an empty
// payload when CRAP was unselected, publishing a header-only report.
func TestReportWithExternalAnalyzer_QualitySectionOnly(t *testing.T) {
	moduleDir := t.TempDir()
	goMod := filepath.Join(moduleDir, "go.mod")
	if err := os.WriteFile(goMod, []byte("module fake\ngo 1.25\n"), 0o644); err != nil {
		t.Fatalf("writing go.mod: %v", err)
	}

	sections, err := aireport.ParseSections([]string{"quality"})
	if err != nil {
		t.Fatalf("ParseSections: %v", err)
	}

	var stderr bytes.Buffer
	analyzeFunc, cleanup, err := buildExternalReportAnalyzeFunc(
		context.Background(), fakeBinaryPath, "python", moduleDir, moduleDir, []string{"./..."}, &stderr,
		sections.Steps())
	if err != nil {
		t.Fatalf("buildExternalReportAnalyzeFunc: %v", err)
	}
	defer cleanup()

	payload, err := analyzeFunc([]string{"./..."}, moduleDir)
	if err != nil {
		t.Fatalf("analyzeFunc: %v\nstderr: %s", err, stderr.String())
	}

	if payload.CRAP != nil {
		t.Errorf("payload.CRAP = %s, want nil for a quality-only report", string(payload.CRAP))
	}
	if payload.Quality == nil {
		t.Fatal("payload.Quality is nil, want the quality section for --sections=quality")
	}
	if payload.Errors.Quality != nil {
		t.Fatalf("errors.quality = %q, want nil", *payload.Errors.Quality)
	}
	if payload.Summary.AvgContractCoverage == nil {
		t.Fatal("summary.avg_contract_coverage is nil")
	}
}

// TestReportWithExternalAnalyzer_ClassificationSectionOnly verifies that a
// classification-only section set derives the classification counts from
// test_mapping instead of publishing an empty report.
func TestReportWithExternalAnalyzer_ClassificationSectionOnly(t *testing.T) {
	moduleDir := t.TempDir()
	goMod := filepath.Join(moduleDir, "go.mod")
	if err := os.WriteFile(goMod, []byte("module fake\ngo 1.25\n"), 0o644); err != nil {
		t.Fatalf("writing go.mod: %v", err)
	}

	sections, err := aireport.ParseSections([]string{"classification"})
	if err != nil {
		t.Fatalf("ParseSections: %v", err)
	}

	var stderr bytes.Buffer
	analyzeFunc, cleanup, err := buildExternalReportAnalyzeFunc(
		context.Background(), fakeBinaryPath, "python", moduleDir, moduleDir, []string{"./..."}, &stderr,
		sections.Steps())
	if err != nil {
		t.Fatalf("buildExternalReportAnalyzeFunc: %v", err)
	}
	defer cleanup()

	payload, err := analyzeFunc([]string{"./..."}, moduleDir)
	if err != nil {
		t.Fatalf("analyzeFunc: %v\nstderr: %s", err, stderr.String())
	}

	if payload.Quality != nil {
		t.Errorf("payload.Quality = %s, want nil for a classification-only report", string(payload.Quality))
	}
	if payload.Errors.Classify != nil {
		t.Fatalf("errors.classify = %q, want nil when test_mapping supplies counts", *payload.Errors.Classify)
	}
	if payload.Summary.Contractual+payload.Summary.Ambiguous+payload.Summary.Incidental == 0 {
		t.Fatal("classification counts are empty, want counts derived from test_mapping")
	}

	report, err := aireport.RenderMarkdown(payload, aireport.AIOutcome{})
	if err != nil {
		t.Fatalf("render markdown: %v", err)
	}
	if !strings.Contains(report, "## 🏷️ Classification Summary") {
		t.Error("report is missing the classification section")
	}
	if strings.Contains(report, "> ⚠️ Classification analysis unavailable:") {
		t.Error("report shows the classification unavailable callout")
	}
}

// TestReportWithExternalAnalyzer_NoSSADiagnostics pins FR-010's external
// negative case (spec 041 T030, contracts/all-degraded.md): SSA degradation
// surfaces exist only for the native Go provider, so an external-analyzer
// report carries no SSA diagnostics anywhere — the payload summary, the
// embedded CRAP and quality JSON, the compact AI payload, and the rendered
// markdown all stay free of degraded packages, causes, and the all-degraded
// flag. A false positive here would frame an external run as tooling-limited
// and excuse its metrics from scrutiny.
func TestReportWithExternalAnalyzer_NoSSADiagnostics(t *testing.T) {
	moduleDir := t.TempDir()
	goMod := filepath.Join(moduleDir, "go.mod")
	if err := os.WriteFile(goMod, []byte("module fake\ngo 1.25\n"), 0o644); err != nil {
		t.Fatalf("writing go.mod: %v", err)
	}

	var stderr bytes.Buffer
	analyzeFunc, cleanup, err := buildExternalReportAnalyzeFunc(
		context.Background(), fakeBinaryPath, "python", moduleDir, moduleDir, []string{"./..."}, &stderr,
		aireport.AllSections().Steps())
	if err != nil {
		t.Fatalf("buildExternalReportAnalyzeFunc: %v", err)
	}
	defer cleanup()

	payload, err := analyzeFunc([]string{"./..."}, moduleDir)
	if err != nil {
		t.Fatalf("analyzeFunc: %v\nstderr: %s", err, stderr.String())
	}

	// Payload summary: applyExternalReportCRAP and applyExternalReportQuality
	// copy only CRAP metrics and classification counts; every SSA field must
	// stay zero.
	if payload.Summary.SSADegraded || payload.Summary.SSAAllDegraded {
		t.Errorf("external run must not set SSA degradation flags: %+v", payload.Summary)
	}
	if len(payload.Summary.SSADegradedPackages) != 0 || len(payload.Summary.SSADegradedDetails) != 0 {
		t.Errorf("external run must not carry SSA diagnostics: %+v", payload.Summary)
	}

	// Embedded CRAP JSON: crap.Summary marks all three SSA keys omitempty, so
	// a healthy summary emits none of them.
	if payload.CRAP == nil {
		t.Fatal("payload.CRAP is nil — the external CRAP step did not run")
	}
	var crapEnvelope struct {
		Summary map[string]json.RawMessage `json:"summary"`
	}
	if err := json.Unmarshal(payload.CRAP, &crapEnvelope); err != nil {
		t.Fatalf("unmarshal CRAP section: %v\nraw: %s", err, payload.CRAP)
	}
	for _, key := range []string{"ssa_all_degraded", "ssa_degraded_packages", "ssa_degraded_details"} {
		if raw, ok := crapEnvelope.Summary[key]; ok {
			t.Errorf("external CRAP summary must omit %s, got %s", key, raw)
		}
	}

	// Embedded quality JSON: taxonomy.PackageSummary always emits ssa_degraded
	// (false here) but omits its degraded companions.
	if payload.Quality == nil {
		t.Fatal("payload.Quality is nil — the external quality step did not run")
	}
	var qualityEnvelope struct {
		Summary map[string]json.RawMessage `json:"quality_summary"`
	}
	if err := json.Unmarshal(payload.Quality, &qualityEnvelope); err != nil {
		t.Fatalf("unmarshal quality section: %v\nraw: %s", err, payload.Quality)
	}
	if raw, ok := qualityEnvelope.Summary["ssa_degraded"]; !ok || string(raw) != "false" {
		t.Errorf("quality_summary.ssa_degraded = %s (present=%v), want false", raw, ok)
	}
	for _, key := range []string{"ssa_all_degraded", "ssa_degraded_packages", "ssa_degraded_details"} {
		if raw, ok := qualityEnvelope.Summary[key]; ok {
			t.Errorf("external quality summary must omit %s, got %s", key, raw)
		}
	}

	// Compact AI payload: the top-level summary keeps the same absence.
	// ssa_degraded and ssa_degraded_packages are always-present keys (false
	// and null); only the omitempty companions are probed here.
	compact, err := payload.CompactForAI()
	if err != nil {
		t.Fatalf("CompactForAI: %v", err)
	}
	var compactTop struct {
		Summary map[string]json.RawMessage `json:"summary"`
	}
	if err := json.Unmarshal(compact, &compactTop); err != nil {
		t.Fatalf("unmarshal compact payload: %v", err)
	}
	for _, key := range []string{"ssa_all_degraded", "ssa_degraded_details"} {
		if raw, ok := compactTop.Summary[key]; ok {
			t.Errorf("compact summary must omit %s, got %s", key, raw)
		}
	}

	// Rendered markdown: no SSA callout of either kind may appear. An empty
	// Sections list renders all sections, so both the CRAP and quality
	// section bodies are exercised.
	report, err := aireport.RenderMarkdown(payload, aireport.AIOutcome{})
	if err != nil {
		t.Fatalf("render markdown: %v", err)
	}
	for _, needle := range []string{"SSA analysis degraded in all packages", "SSA analysis degraded for "} {
		if strings.Contains(report, needle) {
			t.Errorf("external report must not render the %q callout", needle)
		}
	}
}
