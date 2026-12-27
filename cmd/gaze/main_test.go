package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/unbound-force/gaze/v2/internal/adapter"
	"github.com/unbound-force/gaze/v2/internal/aireport"
	"github.com/unbound-force/gaze/v2/internal/analysis"
	"github.com/unbound-force/gaze/v2/internal/crap"
	"github.com/unbound-force/gaze/v2/internal/docscan/apidoc"
	"github.com/unbound-force/gaze/v2/internal/provider/goprovider"
	"github.com/unbound-force/gaze/v2/internal/quality"
	"github.com/unbound-force/gaze/v2/internal/taxonomy"
)

// ---------------------------------------------------------------------------
// runAnalyze tests
// ---------------------------------------------------------------------------

func TestRunAnalyze_InvalidFormat(t *testing.T) {
	err := runAnalyze(analyzeParams{
		patterns: []string{"./..."},
		format:   "yaml",
		stdout:   &bytes.Buffer{},
		stderr:   &bytes.Buffer{},
	})
	if err == nil {
		t.Fatal("expected error for invalid format")
	}
	if !strings.Contains(err.Error(), `invalid format "yaml"`) {
		t.Errorf("unexpected error message: %s", err)
	}
}

func TestRunAnalyze_TextFormat(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := runAnalyze(analyzeParams{
		patterns: []string{"github.com/unbound-force/gaze/v2/internal/analysis/testdata/src/returns"},
		format:   "text",
		stdout:   &stdout,
		stderr:   &stderr,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	out := stdout.String()
	if !strings.Contains(out, "SingleReturn") {
		t.Errorf("expected output to contain 'SingleReturn', got:\n%s", out)
	}
	if !strings.Contains(out, "ReturnValue") {
		t.Errorf("expected output to contain 'ReturnValue', got:\n%s", out)
	}
}

func TestRunAnalyze_CognitiveComplexityPass(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := runAnalyze(analyzeParams{
		patterns:               []string{"github.com/unbound-force/gaze/v2/internal/analysis/testdata/src/returns"},
		format:                 "text",
		maxCognitiveComplexity: 100,
		stdout:                 &stdout,
		stderr:                 &stderr,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(stderr.String(), "cognitive complexity: PASS") {
		t.Errorf("expected 'cognitive complexity: PASS' on stderr, got:\n%s", stderr.String())
	}
}

type stubCognitiveProvider struct {
	stats []crap.FunctionCognitiveComplexity
	err   error
}

func (p *stubCognitiveProvider) Analyze(_ []string, _ string) ([]crap.FunctionCognitiveComplexity, error) {
	return p.stats, p.err
}

func TestRunAnalyze_CognitiveComplexityExceeded(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := runAnalyze(analyzeParams{
		patterns:               []string{"github.com/unbound-force/gaze/v2/internal/analysis/testdata/src/returns"},
		format:                 "text",
		maxCognitiveComplexity: 1,
		cognitiveProvider: &stubCognitiveProvider{
			stats: []crap.FunctionCognitiveComplexity{
				{Package: "pkg", Function: "Foo", File: "a.go", Line: 1, CognitiveComplexity: 5},
			},
		},
		stdout: &stdout,
		stderr: &stderr,
	})
	if err == nil {
		t.Fatal("expected error when cognitive complexity exceeds max")
	}
	if !strings.Contains(err.Error(), "cognitive complexity exceeds maximum 1 for 1 function(s)") {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestRunAnalyze_CognitiveComplexityNoFunctions(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := runAnalyze(analyzeParams{
		patterns:               []string{"github.com/unbound-force/gaze/v2/internal/analysis/testdata/src/returns"},
		format:                 "text",
		maxCognitiveComplexity: 1,
		cognitiveProvider:      &stubCognitiveProvider{},
		stdout:                 &stdout,
		stderr:                 &stderr,
	})
	if err == nil {
		t.Fatal("expected error when no functions measured")
	}
	if !strings.Contains(err.Error(), "cognitive complexity unavailable; cannot enforce maximum 1") {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestRunAnalyze_CognitiveComplexityProviderError(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := runAnalyze(analyzeParams{
		patterns:               []string{"github.com/unbound-force/gaze/v2/internal/analysis/testdata/src/returns"},
		format:                 "text",
		maxCognitiveComplexity: 1,
		cognitiveProvider:      &stubCognitiveProvider{err: fmt.Errorf("boom")},
		stdout:                 &stdout,
		stderr:                 &stderr,
	})
	if err == nil {
		t.Fatal("expected error when provider fails")
	}
	if !strings.Contains(err.Error(), "computing cognitive complexity: boom") {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestRunAnalyze_JSONFormat(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := runAnalyze(analyzeParams{
		patterns: []string{"github.com/unbound-force/gaze/v2/internal/analysis/testdata/src/returns"},
		format:   "json",
		stdout:   &stdout,
		stderr:   &stderr,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Verify output is valid JSON.
	var parsed map[string]interface{}
	if err := json.Unmarshal(stdout.Bytes(), &parsed); err != nil {
		t.Errorf("output is not valid JSON: %v\noutput:\n%s", err, stdout.String())
	}
	if _, ok := parsed["results"]; !ok {
		t.Errorf("JSON output missing 'results' key")
	}
}

func TestRunAnalyze_FunctionFilter(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := runAnalyze(analyzeParams{
		patterns: []string{"github.com/unbound-force/gaze/v2/internal/analysis/testdata/src/returns"},
		format:   "text",
		function: "SingleReturn",
		stdout:   &stdout,
		stderr:   &stderr,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	out := stdout.String()
	if !strings.Contains(out, "SingleReturn") {
		t.Errorf("expected output to contain 'SingleReturn', got:\n%s", out)
	}
	// Should contain exactly 1 function analyzed.
	if !strings.Contains(out, "1 function(s) analyzed") {
		t.Errorf("expected exactly 1 function analyzed, got:\n%s", out)
	}
}

func TestRunAnalyze_FunctionNotFound(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := runAnalyze(analyzeParams{
		patterns: []string{"github.com/unbound-force/gaze/v2/internal/analysis/testdata/src/returns"},
		format:   "text",
		function: "NonExistentFunc",
		stdout:   &stdout,
		stderr:   &stderr,
	})
	if err == nil {
		t.Fatal("expected error for non-existent function")
	}
	if !strings.Contains(err.Error(), "not found") {
		t.Errorf("expected 'not found' error, got: %s", err)
	}
}

func TestRunAnalyze_IncludeUnexported(t *testing.T) {
	// The returns testdata package only has exported functions,
	// so this just verifies the flag passes through without error.
	var stdout, stderr bytes.Buffer
	err := runAnalyze(analyzeParams{
		patterns:          []string{"github.com/unbound-force/gaze/v2/internal/analysis/testdata/src/returns"},
		format:            "text",
		includeUnexported: true,
		stdout:            &stdout,
		stderr:            &stderr,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRunAnalyze_BadPackage(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := runAnalyze(analyzeParams{
		patterns: []string{"github.com/unbound-force/gaze/v2/nonexistent/package"},
		format:   "text",
		stdout:   &stdout,
		stderr:   &stderr,
	})
	if err == nil {
		t.Fatal("expected error for non-existent package")
	}
}

func TestRunAnalyze_MultiPackage(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping: loads multiple real packages")
	}
	var stdout, stderr bytes.Buffer
	err := runAnalyze(analyzeParams{
		patterns: []string{
			"github.com/unbound-force/gaze/v2/internal/analysis/testdata/src/returns",
			"github.com/unbound-force/gaze/v2/internal/analysis/testdata/src/mutation",
		},
		format: "text",
		stdout: &stdout,
		stderr: &stderr,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	out := stdout.String()
	// Verify results from both packages appear.
	if !strings.Contains(out, "SingleReturn") {
		t.Error("expected SingleReturn from returns package in output")
	}
	if !strings.Contains(out, "Increment") {
		t.Error("expected Increment from mutation package in output")
	}
}

// ---------------------------------------------------------------------------
// writeCrapReport tests
// ---------------------------------------------------------------------------

func TestWriteCrapReport_JSON(t *testing.T) {
	rpt := &crap.Report{
		Scores: []crap.Score{
			{
				Package:      "pkg",
				Function:     "Foo",
				File:         "foo.go",
				Line:         10,
				Complexity:   5,
				LineCoverage: 80.0,
				CRAP:         5.04,
			},
		},
		Summary: crap.Summary{
			TotalFunctions:  1,
			AvgComplexity:   5.0,
			AvgLineCoverage: 80.0,
			AvgCRAP:         5.04,
			CRAPload:        0,
			CRAPThreshold:   15,
		},
	}

	var buf bytes.Buffer
	err := writeCrapReport(&buf, "json", rpt, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var parsed map[string]interface{}
	if err := json.Unmarshal(buf.Bytes(), &parsed); err != nil {
		t.Errorf("output is not valid JSON: %v", err)
	}
}

func TestWriteCrapReport_Text(t *testing.T) {
	rpt := &crap.Report{
		Scores: []crap.Score{
			{
				Package:      "pkg",
				Function:     "Foo",
				File:         "foo.go",
				Line:         10,
				Complexity:   5,
				LineCoverage: 80.0,
				CRAP:         5.04,
			},
		},
		Summary: crap.Summary{
			TotalFunctions:  1,
			AvgComplexity:   5.0,
			AvgLineCoverage: 80.0,
			AvgCRAP:         5.04,
			CRAPload:        0,
			CRAPThreshold:   15,
		},
	}

	var buf bytes.Buffer
	err := writeCrapReport(&buf, "text", rpt, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	out := buf.String()
	if !strings.Contains(out, "Foo") {
		t.Errorf("expected text output to contain function name 'Foo', got:\n%s", out)
	}
}

// ---------------------------------------------------------------------------
// printCISummary tests
// ---------------------------------------------------------------------------

func TestPrintCISummary_NoThresholds(t *testing.T) {
	rpt := &crap.Report{
		Summary: crap.Summary{CRAPload: 5},
	}
	var buf bytes.Buffer
	printCISummary(&buf, rpt, 0, 0, 0)
	if buf.Len() != 0 {
		t.Errorf("expected no output when thresholds are 0, got: %q", buf.String())
	}
}

func TestPrintCISummary_CRAPloadPass(t *testing.T) {
	rpt := &crap.Report{
		Summary: crap.Summary{CRAPload: 3},
	}
	var buf bytes.Buffer
	printCISummary(&buf, rpt, 5, 0, 0)
	out := buf.String()
	if !strings.Contains(out, "CRAPload: 3/5 (PASS)") {
		t.Errorf("expected PASS summary, got: %q", out)
	}
}

func TestPrintCISummary_CRAPloadFail(t *testing.T) {
	rpt := &crap.Report{
		Summary: crap.Summary{CRAPload: 10},
	}
	var buf bytes.Buffer
	printCISummary(&buf, rpt, 5, 0, 0)
	out := buf.String()
	if !strings.Contains(out, "CRAPload: 10/5 (FAIL)") {
		t.Errorf("expected FAIL summary, got: %q", out)
	}
}

func TestPrintCISummary_GazeCRAPloadPass(t *testing.T) {
	gc := 2
	rpt := &crap.Report{
		Summary: crap.Summary{GazeCRAPload: &gc},
	}
	var buf bytes.Buffer
	printCISummary(&buf, rpt, 0, 5, 0)
	out := buf.String()
	if !strings.Contains(out, "GazeCRAPload: 2/5 (PASS)") {
		t.Errorf("expected GazeCRAPload PASS, got: %q", out)
	}
}

func TestPrintCISummary_GazeCRAPloadFail(t *testing.T) {
	gc := 10
	rpt := &crap.Report{
		Summary: crap.Summary{GazeCRAPload: &gc},
	}
	var buf bytes.Buffer
	printCISummary(&buf, rpt, 0, 5, 0)
	out := buf.String()
	if !strings.Contains(out, "GazeCRAPload: 10/5 (FAIL)") {
		t.Errorf("expected GazeCRAPload FAIL, got: %q", out)
	}
}

func TestPrintCISummary_BothThresholds(t *testing.T) {
	gc := 2
	rpt := &crap.Report{
		Summary: crap.Summary{
			CRAPload:     3,
			GazeCRAPload: &gc,
		},
	}
	var buf bytes.Buffer
	printCISummary(&buf, rpt, 5, 5, 0)
	out := buf.String()
	if !strings.Contains(out, "CRAPload: 3/5 (PASS)") {
		t.Errorf("expected CRAPload PASS in combined output, got: %q", out)
	}
	if !strings.Contains(out, "GazeCRAPload: 2/5 (PASS)") {
		t.Errorf("expected GazeCRAPload PASS in combined output, got: %q", out)
	}
	if !strings.Contains(out, " | ") {
		t.Errorf("expected pipe separator in combined output, got: %q", out)
	}
}

func TestPrintCISummary_GazeCRAPloadNil(t *testing.T) {
	// When GazeCRAPload is nil but maxGazeCrapload > 0, should
	// not print a GazeCRAPload line.
	rpt := &crap.Report{
		Summary: crap.Summary{
			CRAPload:     3,
			GazeCRAPload: nil,
		},
	}
	var buf bytes.Buffer
	printCISummary(&buf, rpt, 5, 5, 0)
	out := buf.String()
	if strings.Contains(out, "GazeCRAPload") {
		t.Errorf("should not print GazeCRAPload when nil, got: %q", out)
	}
}

func TestPrintCISummary_CognitiveComplexityPass(t *testing.T) {
	exceeded := 0
	rpt := &crap.Report{
		Summary: crap.Summary{CognitiveComplexityExceeded: &exceeded},
	}
	var buf bytes.Buffer
	printCISummary(&buf, rpt, 0, 0, 30)
	out := buf.String()
	if !strings.Contains(out, "CognitiveComplexity: 0 function(s) exceed 30 (PASS)") {
		t.Errorf("expected cognitive PASS summary, got: %q", out)
	}
}

func TestPrintCISummary_CognitiveComplexityFail(t *testing.T) {
	exceeded := 3
	rpt := &crap.Report{
		Summary: crap.Summary{CognitiveComplexityExceeded: &exceeded},
	}
	var buf bytes.Buffer
	printCISummary(&buf, rpt, 0, 0, 30)
	out := buf.String()
	if !strings.Contains(out, "CognitiveComplexity: 3 function(s) exceed 30 (FAIL)") {
		t.Errorf("expected cognitive FAIL summary, got: %q", out)
	}
}

func TestPrintCISummary_CognitiveComplexityUnavailable(t *testing.T) {
	rpt := &crap.Report{
		Summary: crap.Summary{CognitiveComplexityExceeded: nil},
	}
	var buf bytes.Buffer
	printCISummary(&buf, rpt, 0, 0, 30)
	out := buf.String()
	if !strings.Contains(out, "CognitiveComplexity: unavailable (max 30)") {
		t.Errorf("expected cognitive unavailable summary, got: %q", out)
	}
}

// ---------------------------------------------------------------------------
// checkCIThresholds tests
// ---------------------------------------------------------------------------

func TestCheckCIThresholds_AllPass(t *testing.T) {
	rpt := &crap.Report{
		Summary: crap.Summary{CRAPload: 3},
	}
	err := checkCIThresholds(rpt, 5, 0, 0)
	if err != nil {
		t.Errorf("expected no error, got: %v", err)
	}
}

func TestCheckCIThresholds_NoLimits(t *testing.T) {
	rpt := &crap.Report{
		Summary: crap.Summary{CRAPload: 100},
	}
	err := checkCIThresholds(rpt, 0, 0, 0)
	if err != nil {
		t.Errorf("expected no error with no limits, got: %v", err)
	}
}

func TestCheckCIThresholds_CRAPloadExceeded(t *testing.T) {
	rpt := &crap.Report{
		Summary: crap.Summary{CRAPload: 10},
	}
	err := checkCIThresholds(rpt, 5, 0, 0)
	if err == nil {
		t.Fatal("expected error when CRAPload exceeds max")
	}
	if !strings.Contains(err.Error(), "CRAPload 10 exceeds maximum 5") {
		t.Errorf("unexpected error: %s", err)
	}
}

func TestCheckCIThresholds_GazeCRAPloadExceeded(t *testing.T) {
	gc := 10
	rpt := &crap.Report{
		Summary: crap.Summary{GazeCRAPload: &gc},
	}
	err := checkCIThresholds(rpt, 0, 5, 0)
	if err == nil {
		t.Fatal("expected error when GazeCRAPload exceeds max")
	}
	if !strings.Contains(err.Error(), "GazeCRAPload 10 exceeds maximum 5") {
		t.Errorf("unexpected error: %s", err)
	}
}

func TestCheckCIThresholds_GazeCRAPloadNil(t *testing.T) {
	rpt := &crap.Report{
		Summary: crap.Summary{GazeCRAPload: nil},
	}
	// Should not error even with maxGazeCrapload set, because
	// GazeCRAPload is nil (not computed).
	err := checkCIThresholds(rpt, 0, 5, 0)
	if err != nil {
		t.Errorf("expected no error when GazeCRAPload is nil, got: %v", err)
	}
}

func TestCheckCIThresholds_CRAPloadAtBoundary(t *testing.T) {
	// CRAPload == maxCrapload should NOT trigger an error
	// (the check is strictly greater than).
	rpt := &crap.Report{
		Summary: crap.Summary{CRAPload: 5},
	}
	err := checkCIThresholds(rpt, 5, 0, 0)
	if err != nil {
		t.Errorf("expected no error when CRAPload equals max, got: %v", err)
	}
}

func TestCheckCIThresholds_BothExceeded(t *testing.T) {
	gc := 10
	rpt := &crap.Report{
		Summary: crap.Summary{
			CRAPload:     10,
			GazeCRAPload: &gc,
		},
	}
	err := checkCIThresholds(rpt, 5, 5, 0)
	if err == nil {
		t.Fatal("expected error when both thresholds exceeded")
	}
	// CRAPload check runs first, so the error should mention CRAPload.
	if !strings.Contains(err.Error(), "CRAPload") {
		t.Errorf("expected CRAPload error (checked first), got: %s", err)
	}
}

func TestCheckCIThresholds_CognitiveComplexityExceeded(t *testing.T) {
	exceeded := 1
	rpt := &crap.Report{
		Summary: crap.Summary{CognitiveComplexityExceeded: &exceeded},
	}
	err := checkCIThresholds(rpt, 0, 0, 30)
	if err == nil {
		t.Fatal("expected error when cognitive complexity exceeds max")
	}
	if !strings.Contains(err.Error(), "cognitive complexity exceeds maximum 30 for 1 function") {
		t.Errorf("unexpected error: %s", err)
	}
}

func TestCheckCIThresholds_CognitiveComplexityUnavailable(t *testing.T) {
	rpt := &crap.Report{
		Summary: crap.Summary{CognitiveComplexityExceeded: nil},
	}
	err := checkCIThresholds(rpt, 0, 0, 30)
	if err == nil {
		t.Fatal("expected error when cognitive complexity is unavailable")
	}
	if !strings.Contains(err.Error(), "cognitive complexity unavailable") {
		t.Errorf("unexpected error: %s", err)
	}
}

func TestCheckCIThresholds_CognitiveComplexityAtBoundary(t *testing.T) {
	exceeded := 0
	rpt := &crap.Report{
		Summary: crap.Summary{CognitiveComplexityExceeded: &exceeded},
	}
	err := checkCIThresholds(rpt, 0, 0, 30)
	if err != nil {
		t.Errorf("expected no error when cognitive complexity equals max, got: %v", err)
	}
}

// ---------------------------------------------------------------------------
// schema command tests
// ---------------------------------------------------------------------------

func TestSchemaCmd_OutputsValidJSON(t *testing.T) {
	cmd := newSchemaCmd()
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("schema command failed: %v", err)
	}

	var parsed map[string]interface{}
	if err := json.Unmarshal(buf.Bytes(), &parsed); err != nil {
		t.Errorf("schema output is not valid JSON: %v", err)
	}
}

func TestSchemaCmd_ContainsSchemaFields(t *testing.T) {
	cmd := newSchemaCmd()
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}

	output := buf.String()
	for _, field := range []string{
		`"$schema"`, `"title"`, `"AnalysisResult"`,
		`"FunctionTarget"`, `"SideEffect"`, `"Metadata"`,
	} {
		if !strings.Contains(output, field) {
			t.Errorf("schema output missing %s", field)
		}
	}
}

// ---------------------------------------------------------------------------
// runDocscan tests
// ---------------------------------------------------------------------------

func TestRunDocscan_OutputsJSON(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := runDocscan(docscanParams{
		pkgPath: ".",
		stdout:  &stdout,
		stderr:  &stderr,
	})
	if err != nil {
		t.Fatalf("runDocscan() error: %v", err)
	}

	// Output should be a JSON object with "documents" and
	// "api_coverage" keys (DocscanEnvelope envelope).
	var output apidoc.DocscanEnvelope
	if jsonErr := json.Unmarshal(stdout.Bytes(), &output); jsonErr != nil {
		t.Fatalf("docscan output is not valid DocscanEnvelope JSON: %v\noutput:\n%s",
			jsonErr, stdout.String())
	}

	// Without --analyzer, api_coverage must be nil (null in JSON).
	if output.APICoverage != nil {
		t.Errorf("expected nil APICoverage without analyzer, got %+v", output.APICoverage)
	}

	// Documents should be populated (the gaze repo has Markdown files).
	if len(output.Documents) == 0 {
		t.Error("expected non-empty Documents array")
	}
}

func TestRunDocscan_EmptyPkg(t *testing.T) {
	// An empty/non-existent package path should not cause a crash;
	// docscan uses CWD for the repo root.
	var stdout, stderr bytes.Buffer
	err := runDocscan(docscanParams{
		pkgPath: ".",
		stdout:  &stdout,
		stderr:  &stderr,
	})
	if err != nil {
		t.Fatalf("runDocscan() error: %v", err)
	}
}

func TestRunDocscan_JSONStructure_NoAnalyzer(t *testing.T) {
	// Verify the JSON output has the correct top-level structure:
	// {"documents": [...], "api_coverage": null}
	var stdout, stderr bytes.Buffer
	err := runDocscan(docscanParams{
		pkgPath: ".",
		stdout:  &stdout,
		stderr:  &stderr,
	})
	if err != nil {
		t.Fatalf("runDocscan() error: %v", err)
	}

	// Parse as raw JSON to verify key presence.
	var raw map[string]json.RawMessage
	if jsonErr := json.Unmarshal(stdout.Bytes(), &raw); jsonErr != nil {
		t.Fatalf("output is not valid JSON object: %v", jsonErr)
	}

	// "documents" key must be present.
	if _, ok := raw["documents"]; !ok {
		t.Error("missing 'documents' key in JSON output")
	}

	// "api_coverage" key must be present (as null).
	apiCov, ok := raw["api_coverage"]
	if !ok {
		t.Error("missing 'api_coverage' key in JSON output")
	} else if string(apiCov) != "null" {
		t.Errorf("expected api_coverage to be null, got %s", string(apiCov))
	}
}

func TestRunDocscan_AnalyzerFlag_InvalidBinary(t *testing.T) {
	// When --analyzer points to a non-existent binary, runDocscan
	// should still succeed (non-fatal warning) and produce valid
	// JSON output with api_coverage: null.
	var stdout, stderr bytes.Buffer
	err := runDocscan(docscanParams{
		pkgPath:      ".",
		analyzerFlag: "/nonexistent/binary/gaze-analyzer-fake",
		stdout:       &stdout,
		stderr:       &stderr,
	})
	if err != nil {
		t.Fatalf("runDocscan() error: %v", err)
	}

	// Should have a warning on stderr about the analyzer failure.
	if !strings.Contains(stderr.String(), "Warning") {
		t.Errorf("expected warning on stderr, got: %s", stderr.String())
	}

	// Output should still be valid DocscanEnvelope JSON.
	var output apidoc.DocscanEnvelope
	if jsonErr := json.Unmarshal(stdout.Bytes(), &output); jsonErr != nil {
		t.Fatalf("output is not valid DocscanEnvelope JSON: %v\noutput:\n%s",
			jsonErr, stdout.String())
	}

	// api_coverage should be nil since the analyzer failed.
	if output.APICoverage != nil {
		t.Errorf("expected nil APICoverage with failed analyzer, got %+v", output.APICoverage)
	}
}

// ---------------------------------------------------------------------------
// runAnalyze --classify tests
// ---------------------------------------------------------------------------

func TestRunAnalyze_ClassifyFlag_TextFormat(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := runAnalyze(analyzeParams{
		patterns: []string{"github.com/unbound-force/gaze/v2/internal/analysis/testdata/src/returns"},
		format:   "text",
		classify: true,
		stdout:   &stdout,
		stderr:   &stderr,
	})
	if err != nil {
		t.Fatalf("runAnalyze --classify error: %v", err)
	}

	output := stdout.String()
	if !strings.Contains(output, "CLASSIFICATION") {
		t.Errorf("expected CLASSIFICATION column in text output, got:\n%s", output)
	}
}

func TestRunAnalyze_ClassifyFlag_JSONFormat(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := runAnalyze(analyzeParams{
		patterns: []string{"github.com/unbound-force/gaze/v2/internal/analysis/testdata/src/returns"},
		format:   "json",
		classify: true,
		stdout:   &stdout,
		stderr:   &stderr,
	})
	if err != nil {
		t.Fatalf("runAnalyze --classify --format=json error: %v", err)
	}

	// Output should be valid JSON with classification fields.
	var parsed map[string]interface{}
	if err := json.Unmarshal(stdout.Bytes(), &parsed); err != nil {
		t.Errorf("output is not valid JSON: %v\noutput:\n%s", err, stdout.String())
	}
}

func TestRunAnalyze_VerboseImpliesClassify(t *testing.T) {
	// --verbose without --classify should still produce classification output.
	var stdout, stderr bytes.Buffer
	err := runAnalyze(analyzeParams{
		patterns: []string{"github.com/unbound-force/gaze/v2/internal/analysis/testdata/src/returns"},
		format:   "text",
		verbose:  true,
		stdout:   &stdout,
		stderr:   &stderr,
	})
	if err != nil {
		t.Fatalf("runAnalyze --verbose error: %v", err)
	}

	output := stdout.String()
	if !strings.Contains(output, "CLASSIFICATION") {
		t.Errorf("--verbose should imply --classify, expected CLASSIFICATION column, got:\n%s", output)
	}
}

// ---------------------------------------------------------------------------
// loadConfig threshold override tests (REQUIRED 6 / RECOMMENDED 10)
// ---------------------------------------------------------------------------

// TestLoadConfig_ContractualThresholdOverride verifies that a positive
// contractual threshold value is applied to the config.
func TestLoadConfig_ContractualThresholdOverride(t *testing.T) {
	// Search from a temp dir without go.mod or .gaze.yaml so
	// DefaultConfig applies and only the CLI override is asserted.
	cfg, err := loadConfig("", t.TempDir(), 90, -1)
	if err != nil {
		t.Fatalf("loadConfig error: %v", err)
	}
	if cfg.Classification.Thresholds.Contractual != 90 {
		t.Errorf("contractual threshold = %d, want 90",
			cfg.Classification.Thresholds.Contractual)
	}
	// Incidental should remain at the default (50) since we passed -1.
	if cfg.Classification.Thresholds.Incidental != 50 {
		t.Errorf("incidental threshold = %d, want 50 (default)",
			cfg.Classification.Thresholds.Incidental)
	}
}

// TestLoadConfig_IncidentalThresholdOverride verifies that a positive
// incidental threshold value is applied to the config.
func TestLoadConfig_IncidentalThresholdOverride(t *testing.T) {
	// Search from a temp dir without go.mod or .gaze.yaml so
	// DefaultConfig applies, isolating the test from the project's .gaze.yaml.
	cfg, err := loadConfig("", t.TempDir(), -1, 30)
	if err != nil {
		t.Fatalf("loadConfig error: %v", err)
	}
	// Contractual should remain at the default (80) since we passed -1.
	if cfg.Classification.Thresholds.Contractual != 80 {
		t.Errorf("contractual threshold = %d, want 80 (default)",
			cfg.Classification.Thresholds.Contractual)
	}
	if cfg.Classification.Thresholds.Incidental != 30 {
		t.Errorf("incidental threshold = %d, want 30",
			cfg.Classification.Thresholds.Incidental)
	}
}

// TestLoadConfig_BothThresholdsOverride verifies that both thresholds
// can be overridden simultaneously.
func TestLoadConfig_BothThresholdsOverride(t *testing.T) {
	cfg, err := loadConfig("", t.TempDir(), 95, 35)
	if err != nil {
		t.Fatalf("loadConfig error: %v", err)
	}
	if cfg.Classification.Thresholds.Contractual != 95 {
		t.Errorf("contractual threshold = %d, want 95",
			cfg.Classification.Thresholds.Contractual)
	}
	if cfg.Classification.Thresholds.Incidental != 35 {
		t.Errorf("incidental threshold = %d, want 35",
			cfg.Classification.Thresholds.Incidental)
	}
}

// TestLoadConfig_NoOverride verifies that -1 sentinel leaves
// thresholds at their config/default values.
func TestLoadConfig_NoOverride(t *testing.T) {
	// Search from a temp dir without go.mod or .gaze.yaml so
	// DefaultConfig applies, isolating the test from the project's .gaze.yaml.
	cfg, err := loadConfig("", t.TempDir(), -1, -1)
	if err != nil {
		t.Fatalf("loadConfig error: %v", err)
	}
	// Should be the defaults from DefaultConfig().
	if cfg.Classification.Thresholds.Contractual != 80 {
		t.Errorf("contractual threshold = %d, want 80 (default)",
			cfg.Classification.Thresholds.Contractual)
	}
	if cfg.Classification.Thresholds.Incidental != 50 {
		t.Errorf("incidental threshold = %d, want 50 (default)",
			cfg.Classification.Thresholds.Incidental)
	}
}

// TestLoadConfig_YAMLInvertedThresholdsRejected verifies that a .gaze.yaml
// file with inverted thresholds (contractual <= incidental) is rejected
// even when no CLI flags are provided. This distinguishes the YAML-source
// error from the CLI-source error tested below.
func TestLoadConfig_YAMLInvertedThresholdsRejected(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, ".gaze.yaml")
	content := []byte(`classification:
  thresholds:
    contractual: 50
    incidental: 60
`)
	if err := os.WriteFile(cfgPath, content, 0o600); err != nil {
		t.Fatalf("writing temp config: %v", err)
	}

	_, err := loadConfig(cfgPath, dir, -1, -1)
	if err == nil {
		t.Fatal("expected error for inverted YAML thresholds, got nil")
	}
	// Error now comes from config.Load (threshold validation) rather
	// than loadConfig's own coherence check, so it uses YAML field
	// paths instead of "config file" source attribution.
	if !strings.Contains(err.Error(), "classification.thresholds.contractual") {
		t.Errorf("error should mention 'classification.thresholds.contractual', got: %s", err)
	}
}

// TestLoadConfig_ZeroThresholdRejected verifies that a threshold of 0
// is rejected with an error (prevents degenerate all-contractual state).
func TestLoadConfig_ZeroThresholdRejected(t *testing.T) {
	_, err := loadConfig("", t.TempDir(), 0, -1)
	if err == nil {
		t.Fatal("expected error for contractual-threshold=0, got nil")
	}
	if !strings.Contains(err.Error(), "invalid") && !strings.Contains(err.Error(), "[1, 99]") {
		t.Errorf("unexpected error message: %s", err)
	}
}

// TestLoadConfig_InvertedThresholdsRejected verifies that contractual <= incidental
// is rejected with an error.
func TestLoadConfig_InvertedThresholdsRejected(t *testing.T) {
	// contractual=40 < incidental=60 — invalid.
	_, err := loadConfig("", t.TempDir(), 40, 60)
	if err == nil {
		t.Fatal("expected error for contractual=40 < incidental=60, got nil")
	}
}

// ---------------------------------------------------------------------------
// loadConfig search-dir tests (design D4, AR-FR-004/005)
// ---------------------------------------------------------------------------

// TestLoadConfig_SearchDirDiscoversModuleRootConfig verifies the design
// D4 discovery contract: an empty path searches from searchDir, walking
// up to the enclosing module root and loading its .gaze.yaml, even when
// the process working directory holds a different .gaze.yaml
// (AR-FR-004).
func TestLoadConfig_SearchDirDiscoversModuleRootConfig(t *testing.T) {
	// Module tree: go.mod and .gaze.yaml at the root; the search
	// starts in a subdirectory so FindModuleRoot must walk up.
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/rooted\n"), 0o600); err != nil {
		t.Fatalf("writing go.mod: %v", err)
	}
	rootCfg := []byte("classification:\n  thresholds:\n    contractual: 65\n    incidental: 40\n")
	if err := os.WriteFile(filepath.Join(root, ".gaze.yaml"), rootCfg, 0o600); err != nil {
		t.Fatalf("writing root config: %v", err)
	}
	sub := filepath.Join(root, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatalf("creating subdirectory: %v", err)
	}

	// Decoy config in the process working directory with distinct
	// values, so the assertions can tell which file was loaded.
	cwd := t.TempDir()
	cwdCfg := []byte("classification:\n  thresholds:\n    contractual: 90\n    incidental: 55\n")
	if err := os.WriteFile(filepath.Join(cwd, ".gaze.yaml"), cwdCfg, 0o600); err != nil {
		t.Fatalf("writing cwd config: %v", err)
	}
	t.Chdir(cwd)

	cfg, err := loadConfig("", sub, -1, -1)
	if err != nil {
		t.Fatalf("loadConfig error: %v", err)
	}
	if cfg.Classification.Thresholds.Contractual != 65 {
		t.Errorf("contractual threshold = %d, want 65 (module-root config via searchDir)",
			cfg.Classification.Thresholds.Contractual)
	}
	if cfg.Classification.Thresholds.Incidental != 40 {
		t.Errorf("incidental threshold = %d, want 40 (module-root config via searchDir)",
			cfg.Classification.Thresholds.Incidental)
	}
}

// TestLoadConfig_SearchDirWithoutModuleRootLoadsSearchDirConfig pins
// the pre-change fallback: when no go.mod sits above searchDir,
// .gaze.yaml loads from searchDir itself — the failed module-root walk
// must not skip a config sitting in the search dir.
func TestLoadConfig_SearchDirWithoutModuleRootLoadsSearchDirConfig(t *testing.T) {
	dir := t.TempDir()
	cfgContent := []byte("classification:\n  thresholds:\n    incidental: 35\n")
	if err := os.WriteFile(filepath.Join(dir, ".gaze.yaml"), cfgContent, 0o600); err != nil {
		t.Fatalf("writing config: %v", err)
	}

	cfg, err := loadConfig("", dir, -1, -1)
	if err != nil {
		t.Fatalf("loadConfig error: %v", err)
	}
	if cfg.Classification.Thresholds.Incidental != 35 {
		t.Errorf("incidental threshold = %d, want 35 (search-dir config)",
			cfg.Classification.Thresholds.Incidental)
	}
	if cfg.Classification.Thresholds.Contractual != 80 {
		t.Errorf("contractual threshold = %d, want 80 (default)",
			cfg.Classification.Thresholds.Contractual)
	}
}

// TestLoadConfig_ExplicitPathUnaffectedBySearchDir verifies AR-FR-005:
// an explicit path is opened as-is — absolute paths from the
// filesystem, relative paths from the process working directory — and
// searchDir never redirects it.
func TestLoadConfig_ExplicitPathUnaffectedBySearchDir(t *testing.T) {
	explicitDir := t.TempDir()
	explicitCfg := []byte("classification:\n  thresholds:\n    contractual: 75\n    incidental: 45\n")
	explicitPath := filepath.Join(explicitDir, "custom.yaml")
	if err := os.WriteFile(explicitPath, explicitCfg, 0o600); err != nil {
		t.Fatalf("writing explicit config: %v", err)
	}

	// A discoverable config with distinct values that must be ignored.
	searchDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(searchDir, "go.mod"), []byte("module example.com/searched\n"), 0o600); err != nil {
		t.Fatalf("writing go.mod: %v", err)
	}
	searchCfg := []byte("classification:\n  thresholds:\n    contractual: 91\n    incidental: 61\n")
	if err := os.WriteFile(filepath.Join(searchDir, ".gaze.yaml"), searchCfg, 0o600); err != nil {
		t.Fatalf("writing search-dir config: %v", err)
	}

	cfg, err := loadConfig(explicitPath, searchDir, -1, -1)
	if err != nil {
		t.Fatalf("loadConfig error: %v", err)
	}
	if cfg.Classification.Thresholds.Contractual != 75 {
		t.Errorf("contractual threshold = %d, want 75 (explicit config)",
			cfg.Classification.Thresholds.Contractual)
	}
	if cfg.Classification.Thresholds.Incidental != 45 {
		t.Errorf("incidental threshold = %d, want 45 (explicit config)",
			cfg.Classification.Thresholds.Incidental)
	}

	// A relative explicit path resolves from the process working
	// directory, not searchDir (AR-FR-005).
	t.Chdir(explicitDir)
	cfg, err = loadConfig("custom.yaml", searchDir, -1, -1)
	if err != nil {
		t.Fatalf("loadConfig error: %v", err)
	}
	if cfg.Classification.Thresholds.Contractual != 75 {
		t.Errorf("contractual threshold = %d, want 75 (relative explicit config from cwd)",
			cfg.Classification.Thresholds.Contractual)
	}
}

// TestLoadConfig_MissingExplicitPathFallsBackToDefault verifies the
// explicit-path contract: a missing file is not an error (config.Load
// returns DefaultConfig, its documented missing-file behavior), while a
// malformed file at an explicit path fails loudly.
func TestLoadConfig_MissingExplicitPathFallsBackToDefault(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "absent.yaml")

	cfg, err := loadConfig(missing, dir, -1, -1)
	if err != nil {
		t.Fatalf("missing explicit path should fall back to defaults, got error: %v", err)
	}
	if cfg.Classification.Thresholds.Contractual != 80 {
		t.Errorf("contractual threshold = %d, want 80 (default)",
			cfg.Classification.Thresholds.Contractual)
	}

	badPath := filepath.Join(dir, "bad.yaml")
	if err := os.WriteFile(badPath, []byte("classification:\n  thresholds:\n    contractual: [oops\n"), 0o600); err != nil {
		t.Fatalf("writing malformed config: %v", err)
	}
	if _, err := loadConfig(badPath, dir, -1, -1); err == nil {
		t.Fatal("expected error for malformed YAML at explicit path, got nil")
	}
}

// TestLoadConfig_InvalidDiscoveredConfigErrors verifies that a
// .gaze.yaml discovered via searchDir is validated: an out-of-range
// threshold fails the load instead of silently falling back to
// defaults.
func TestLoadConfig_InvalidDiscoveredConfigErrors(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/rooted\n"), 0o600); err != nil {
		t.Fatalf("writing go.mod: %v", err)
	}
	// contractual: 500 is out of [1, 99] — config.Load validation error.
	badCfg := []byte("classification:\n  thresholds:\n    contractual: 500\n")
	if err := os.WriteFile(filepath.Join(root, ".gaze.yaml"), badCfg, 0o600); err != nil {
		t.Fatalf("writing config: %v", err)
	}

	_, err := loadConfig("", root, -1, -1)
	if err == nil {
		t.Fatal("expected error for invalid discovered config, got nil")
	}
	if !strings.Contains(err.Error(), "classification.thresholds.contractual") {
		t.Errorf("error should mention 'classification.thresholds.contractual', got: %s", err)
	}
}

// TestResolveBaselinePath_PropagatesConfigWarning verifies that when
// .gaze.yaml exists but contains an invalid value, resolveBaselinePath
// writes a warning to the provided stderr writer.
func TestResolveBaselinePath_PropagatesConfigWarning(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, ".gaze.yaml")
	// contractual: 500 is out of [1, 99] range — triggers validation error.
	content := []byte("classification:\n  thresholds:\n    contractual: 500\n")
	if err := os.WriteFile(cfgPath, content, 0o600); err != nil {
		t.Fatalf("writing temp config: %v", err)
	}

	var buf bytes.Buffer
	path, explicit := resolveBaselinePath("", dir, &buf)

	// Should fall through to default path check (no baseline.json exists).
	if explicit {
		t.Error("expected explicit=false for config-based resolution")
	}
	if path != "" {
		t.Errorf("expected empty path (no baseline.json), got %q", path)
	}

	// Warning must be emitted to stderr.
	warning := buf.String()
	if !strings.Contains(warning, "warning:") {
		t.Errorf("expected warning in stderr, got %q", warning)
	}
	if !strings.Contains(warning, ".gaze.yaml") {
		t.Errorf("expected warning to mention .gaze.yaml, got %q", warning)
	}
}

// TestResolveBaselinePath_NilStderr verifies that a nil stderr does not panic.
func TestResolveBaselinePath_NilStderr(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, ".gaze.yaml")
	// contractual: 500 is out of [1, 99] range — triggers validation error.
	content := []byte("classification:\n  thresholds:\n    contractual: 500\n")
	if err := os.WriteFile(cfgPath, content, 0o600); err != nil {
		t.Fatalf("writing temp config: %v", err)
	}

	// Must not panic with nil stderr.
	path, explicit := resolveBaselinePath("", dir, nil)
	if explicit {
		t.Error("expected explicit=false")
	}
	if path != "" {
		t.Errorf("expected empty path, got %q", path)
	}
}

func TestRunCrap_InvalidFormat(t *testing.T) {
	err := runCrap(crapParams{
		patterns: []string{"./..."},
		format:   "xml",
		stdout:   &bytes.Buffer{},
		stderr:   &bytes.Buffer{},
	})
	if err == nil {
		t.Fatal("expected error for invalid format")
	}
	if !strings.Contains(err.Error(), `invalid format "xml"`) {
		t.Errorf("unexpected error message: %s", err)
	}
}

// ---------------------------------------------------------------------------
// runCrap fast unit tests (US3 — T016)
// ---------------------------------------------------------------------------

// stubReport returns a minimal canned crap.Report for testing.
func stubReport() *crap.Report {
	return &crap.Report{
		Scores: []crap.Score{
			{
				Package:      "example.com/pkg",
				Function:     "Foo",
				File:         "foo.go",
				Line:         10,
				Complexity:   5,
				LineCoverage: 90.0,
				CRAP:         5.5,
			},
		},
		Summary: crap.Summary{
			TotalFunctions:  1,
			AvgComplexity:   5.0,
			AvgLineCoverage: 90.0,
			AvgCRAP:         5.5,
			CRAPload:        0,
			CRAPThreshold:   15,
			WorstCRAP:       nil,
		},
	}
}

func stubAnalyze(_ []string, _ string, _ crap.Options) (*crap.Report, error) {
	return stubReport(), nil
}

func TestRunCrap_TextOutput(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := runCrap(crapParams{
		patterns:    []string{"./..."},
		format:      "text",
		opts:        crap.DefaultOptions(),
		moduleDir:   ".",
		stdout:      &stdout,
		stderr:      &stderr,
		analyzeFunc: stubAnalyze,
	})
	if err != nil {
		t.Fatalf("runCrap returned error: %v", err)
	}
	if stdout.Len() == 0 {
		t.Error("expected non-empty text output")
	}
	if !strings.Contains(stdout.String(), "Foo") {
		t.Errorf("expected output to contain 'Foo', got: %s", stdout.String())
	}
}

func TestRunCrap_JSONOutput(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := runCrap(crapParams{
		patterns:    []string{"./..."},
		format:      "json",
		opts:        crap.DefaultOptions(),
		moduleDir:   ".",
		stdout:      &stdout,
		stderr:      &stderr,
		analyzeFunc: stubAnalyze,
	})
	if err != nil {
		t.Fatalf("runCrap returned error: %v", err)
	}
	// Verify JSON output is valid.
	var result map[string]interface{}
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Errorf("output is not valid JSON: %v", err)
	}
}

func TestRunCrap_NoCoverageWarning(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := runCrap(crapParams{
		patterns:    []string{"./..."},
		format:      "text",
		opts:        crap.DefaultOptions(),
		moduleDir:   ".",
		stdout:      &stdout,
		stderr:      &stderr,
		analyzeFunc: stubAnalyze,
	})
	if err != nil {
		t.Fatalf("runCrap returned error: %v", err)
	}
	if !strings.Contains(stderr.String(), "GazeCRAP unavailable") {
		t.Errorf("expected GazeCRAP unavailability warning in stderr, got: %s", stderr.String())
	}
}

func TestRunCrap_ThresholdPass(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := runCrap(crapParams{
		patterns:    []string{"./..."},
		format:      "text",
		opts:        crap.DefaultOptions(),
		maxCrapload: 10, // report has CRAPload=0, well under 10
		moduleDir:   ".",
		stdout:      &stdout,
		stderr:      &stderr,
		analyzeFunc: stubAnalyze,
	})
	if err != nil {
		t.Fatalf("expected no error when under threshold, got: %v", err)
	}
}

func TestRunCrap_ThresholdBreach(t *testing.T) {
	// Create a report with CRAPload > 0 to trigger threshold breach.
	overThreshold := func(_ []string, _ string, _ crap.Options) (*crap.Report, error) {
		rpt := stubReport()
		rpt.Summary.CRAPload = 5
		return rpt, nil
	}

	var stdout, stderr bytes.Buffer
	err := runCrap(crapParams{
		patterns:    []string{"./..."},
		format:      "text",
		opts:        crap.DefaultOptions(),
		maxCrapload: 2, // CRAPload=5 exceeds max=2
		moduleDir:   ".",
		stdout:      &stdout,
		stderr:      &stderr,
		analyzeFunc: overThreshold,
	})
	if err == nil {
		t.Fatal("expected error when CRAPload exceeds threshold")
	}
	if !strings.Contains(err.Error(), "CRAPload") {
		t.Errorf("expected error about CRAPload, got: %s", err)
	}
}

func TestRunCrap_EmptyPatterns(t *testing.T) {
	var capturedPatterns []string
	capturingAnalyze := func(patterns []string, _ string, _ crap.Options) (*crap.Report, error) {
		capturedPatterns = patterns
		return stubReport(), nil
	}

	var stdout, stderr bytes.Buffer
	err := runCrap(crapParams{
		patterns:    []string{},
		format:      "text",
		opts:        crap.DefaultOptions(),
		moduleDir:   ".",
		stdout:      &stdout,
		stderr:      &stderr,
		analyzeFunc: capturingAnalyze,
	})
	if err != nil {
		t.Fatalf("runCrap with empty patterns returned error: %v", err)
	}
	if len(capturedPatterns) != 0 {
		t.Errorf("expected empty patterns to be forwarded as-is, got %v", capturedPatterns)
	}
}

// ---------------------------------------------------------------------------
// runCrap zero-result gate tests (#116)
// ---------------------------------------------------------------------------

// stubEmptyReport returns a crap.Report with zero scores.
func stubEmptyReport() *crap.Report {
	return &crap.Report{
		Scores:  []crap.Score{},
		Summary: crap.Summary{},
	}
}

func stubEmptyAnalyze(_ []string, _ string, _ crap.Options) (*crap.Report, error) {
	return stubEmptyReport(), nil
}

// TestRunCrap_ZeroResults_ThresholdSet_ReturnsError verifies that when
// crap.Analyze returns zero scores and a threshold flag was explicitly
// set, runCrap returns a non-nil error (#116 zero-result gate).
func TestRunCrap_ZeroResults_ThresholdSet_ReturnsError(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := runCrap(crapParams{
		patterns:     []string{"./..."},
		format:       "text",
		opts:         crap.DefaultOptions(),
		maxCrapload:  5,
		moduleDir:    ".",
		thresholdSet: true,
		stdout:       &stdout,
		stderr:       &stderr,
		analyzeFunc:  stubEmptyAnalyze,
	})
	if err == nil {
		t.Fatal("expected error when zero results and threshold set")
	}
	if !strings.Contains(err.Error(), "no functions analyzed") {
		t.Errorf("expected 'no functions analyzed' in error, got: %s", err)
	}
	if !strings.Contains(err.Error(), "cannot evaluate thresholds") {
		t.Errorf("expected 'cannot evaluate thresholds' in error, got: %s", err)
	}
}

// TestRunCrap_ZeroResults_NoThreshold_ExitZero verifies that when
// crap.Analyze returns zero scores and no threshold flag was set,
// runCrap returns nil (exit 0) with a warning on stderr.
func TestRunCrap_ZeroResults_NoThreshold_ExitZero(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := runCrap(crapParams{
		patterns:     []string{"./..."},
		format:       "text",
		opts:         crap.DefaultOptions(),
		moduleDir:    ".",
		thresholdSet: false,
		stdout:       &stdout,
		stderr:       &stderr,
		analyzeFunc:  stubEmptyAnalyze,
	})
	if err != nil {
		t.Fatalf("expected nil error when zero results and no threshold, got: %v", err)
	}
	if !strings.Contains(stderr.String(), "warning: no functions analyzed") {
		t.Errorf("expected 'warning: no functions analyzed' on stderr, got: %q", stderr.String())
	}
}

// ---------------------------------------------------------------------------
// resolveBaselineAndCompare helper tests (Task 3.2)
// ---------------------------------------------------------------------------

func TestResolveBaselineAndCompare_NoBaseline(t *testing.T) {
	// Empty baseline path, no default file — returns nil, nil.
	rpt := stubReport()
	dir := t.TempDir() // no .gaze/baseline.json here
	var stderr bytes.Buffer

	cr, err := resolveBaselineAndCompare("", "", dir, dir, &stderr, rpt, crap.RegressionScopeAll)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cr != nil {
		t.Errorf("expected nil ComparisonResult, got %+v", cr)
	}
}

func TestResolveBaselineAndCompare_BaselinePresent(t *testing.T) {
	// Valid baseline file → non-nil ComparisonResult.
	rpt := stubReport()
	dir := t.TempDir()

	// Write a valid baseline JSON file.
	gazeDir := filepath.Join(dir, ".gaze")
	if err := os.MkdirAll(gazeDir, 0o755); err != nil {
		t.Fatalf("creating .gaze dir: %v", err)
	}
	baselineData, err := json.Marshal(rpt)
	if err != nil {
		t.Fatalf("marshaling baseline: %v", err)
	}
	baselinePath := filepath.Join(gazeDir, "baseline.json")
	if err := os.WriteFile(baselinePath, baselineData, 0o600); err != nil {
		t.Fatalf("writing baseline: %v", err)
	}

	var stderr bytes.Buffer
	cr, baselineErr := resolveBaselineAndCompare("", "", dir, dir, &stderr, rpt, crap.RegressionScopeAll)
	if baselineErr != nil {
		t.Fatalf("unexpected error: %v", baselineErr)
	}
	if cr == nil {
		t.Fatal("expected non-nil ComparisonResult")
	}
}

func TestResolveBaselineAndCompare_LoadError(t *testing.T) {
	// Explicit path to corrupt file → error returned.
	rpt := stubReport()
	dir := t.TempDir()
	corruptPath := filepath.Join(dir, "corrupt.json")
	if err := os.WriteFile(corruptPath, []byte("{not valid json"), 0o600); err != nil {
		t.Fatalf("writing corrupt file: %v", err)
	}

	var stderr bytes.Buffer
	cr, err := resolveBaselineAndCompare(corruptPath, "", dir, dir, &stderr, rpt, crap.RegressionScopeAll)
	if err == nil {
		t.Fatal("expected error for corrupt baseline")
	}
	if cr != nil {
		t.Errorf("expected nil ComparisonResult on error, got %+v", cr)
	}
}

// TestResolveBaselineAndCompare_InvocationConfigDirSplit pins the
// configDir/moduleDir split (openspec
// analysis-root-config-from-invocation-dir, design D4, AR-FR-004):
// with distinct module and config directories, the baseline.file key
// and the comparison settings (epsilon) are read from configDir while
// historical absolute paths in the loaded baseline reconcile against
// moduleDir. The reconciliation is the sharp discriminator: the
// baseline's paths are absolute under moduleDir, so reconciling
// against configDir would reject them as escaping the base
// (BaselinePathError) — the call's success itself proves the module
// anchor held. The epsilon discriminates the settings anchor: the
// current CRAP exceeds the baseline by 1.0, unchanged only under
// configDir's epsilon 2.0 (the module dir carries no .gaze.yaml, so
// its default 0.5 would classify the same delta a regression).
func TestResolveBaselineAndCompare_InvocationConfigDirSplit(t *testing.T) {
	moduleDir := t.TempDir()
	configDir := t.TempDir()

	// Historical baseline: paths absolute under the module dir.
	baseline := stubReport()
	baseline.Scores[0].File = filepath.Join(moduleDir, "foo.go")
	writeBaselineFile(t, filepath.Join(configDir, "hist-baseline.json"), baseline)

	// Invocation-side config: baseline.file plus a comparison epsilon
	// that could never come from the module dir's (absent) .gaze.yaml.
	if err := os.WriteFile(filepath.Join(configDir, ".gaze.yaml"),
		[]byte("baseline:\n  file: hist-baseline.json\n  epsilon: 2.0\n"), 0o600); err != nil {
		t.Fatalf("writing config .gaze.yaml: %v", err)
	}

	// Current report: same function, module-relative, CRAP +1.0.
	current := stubReport()
	current.Scores[0].CRAP = 6.5

	var stderr bytes.Buffer
	cr, err := resolveBaselineAndCompare("", "", moduleDir, configDir, &stderr, current, crap.RegressionScopeAll)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cr == nil {
		t.Fatal("expected non-nil ComparisonResult: baseline.file must resolve against configDir")
	}
	if cr.Summary.Epsilon != 2.0 {
		t.Errorf("Epsilon = %v, want 2.0 (comparison settings must come from configDir's .gaze.yaml)", cr.Summary.Epsilon)
	}
	if cr.Summary.Unchanged != 1 || cr.Summary.Regressions != 0 {
		t.Errorf("Unchanged = %d, Regressions = %d; want 1, 0 (CRAP delta 1.0 within configDir's epsilon 2.0)",
			cr.Summary.Unchanged, cr.Summary.Regressions)
	}
	if len(cr.Deltas) != 1 {
		t.Fatalf("len(Deltas) = %d, want 1", len(cr.Deltas))
	}
	if cr.Deltas[0].Status != crap.StatusUnchanged {
		t.Errorf("delta status = %q, want %q", cr.Deltas[0].Status, crap.StatusUnchanged)
	}
	if !cr.Summary.Passed {
		t.Error("Summary.Passed = false, want true")
	}
	if !strings.Contains(stderr.String(), "normalized 1 absolute path") {
		t.Errorf("expected absolute-path normalization notice on stderr, got: %q", stderr.String())
	}
}

// ---------------------------------------------------------------------------
// Baseline path compatibility tests (issue #330, task 3.3)
// ---------------------------------------------------------------------------

// writeBaselineFile marshals rpt as baseline JSON at path, failing the
// test on any error.
func writeBaselineFile(t *testing.T, path string, rpt *crap.Report) {
	t.Helper()
	data, err := json.Marshal(rpt)
	if err != nil {
		t.Fatalf("marshaling baseline: %v", err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("writing baseline %s: %v", path, err)
	}
}

// absoluteBaselineReport returns a stub-report clone whose single
// score's File is absolute under root, simulating a historical
// baseline saved before path relativization (issue #330).
func absoluteBaselineReport(root string) *crap.Report {
	rpt := stubReport()
	rpt.Scores[0].File = filepath.Join(root, "foo.go")
	return rpt
}

// writeDefaultBaseline places rpt at dir/.gaze/baseline.json so the
// auto-detection path in resolveBaselinePath picks it up.
func writeDefaultBaseline(t *testing.T, dir string, rpt *crap.Report) string {
	t.Helper()
	gazeDir := filepath.Join(dir, ".gaze")
	if err := os.MkdirAll(gazeDir, 0o755); err != nil {
		t.Fatalf("creating .gaze dir: %v", err)
	}
	path := filepath.Join(gazeDir, "baseline.json")
	writeBaselineFile(t, path, rpt)
	return path
}

func TestRunCrap_BaselineRootThreading(t *testing.T) {
	// A baseline saved under a different checkout root is reconciled
	// when --baseline-root names that root (design D4): the run
	// succeeds and the normalization notice is emitted.
	dir := t.TempDir()     // current module directory
	oldRoot := t.TempDir() // historical module root
	writeDefaultBaseline(t, dir, absoluteBaselineReport(oldRoot))

	var stdout, stderr bytes.Buffer
	err := runCrap(crapParams{
		patterns:     []string{"./..."},
		format:       "text",
		opts:         crap.DefaultOptions(),
		moduleDir:    dir,
		baselineRoot: oldRoot,
		stdout:       &stdout,
		stderr:       &stderr,
		analyzeFunc:  stubAnalyze,
	})
	if err != nil {
		t.Fatalf("expected reconciliation via baselineRoot to succeed, got: %v", err)
	}
	if !strings.Contains(stderr.String(), "normalized 1 absolute path") {
		t.Errorf("expected normalization notice in stderr, got: %s", stderr.String())
	}
	// Match signal: the reconciled baseline must actually match the
	// current report — the notice alone cannot distinguish a correct
	// rewrite from a plausible-but-wrong one (a wrong rewrite would
	// leave every stub score unmatched, print the zero-match warning,
	// and still exit 0 below the new-function threshold).
	if !strings.Contains(stdout.String(), "Foo") {
		t.Error("expected report output containing the matched function 'Foo'")
	}
	if strings.Contains(stderr.String(), "matched zero functions") {
		t.Errorf("reconciled baseline matched zero functions; rewrite produced wrong paths. stderr: %s", stderr.String())
	}
}

func TestRunCrap_AutoDetectedIncompatibleBaseline(t *testing.T) {
	// An auto-detected baseline that parses but cannot be reconciled
	// is a hard error carrying the actionable diagnostic (design D3):
	// the baseline file path, the unreconcilable count, one example
	// path, and both remediations. The error must wrap
	// *crap.BaselinePathError so callers can inspect it.
	dir := t.TempDir()
	other := t.TempDir() // unrelated root: paths under neither moduleDir nor any baselineRoot
	baselinePath := writeDefaultBaseline(t, dir, absoluteBaselineReport(other))

	var stdout, stderr bytes.Buffer
	err := runCrap(crapParams{
		patterns:    []string{"./..."},
		format:      "text",
		opts:        crap.DefaultOptions(),
		moduleDir:   dir,
		stdout:      &stdout,
		stderr:      &stderr,
		analyzeFunc: stubAnalyze,
	})
	if err == nil {
		t.Fatal("expected error for incompatible auto-detected baseline")
	}
	msg := err.Error()
	for _, substr := range []string{
		baselinePath,
		"1 baseline entries",
		"--baseline-root",
		"Regenerate the baseline",
	} {
		if !strings.Contains(msg, substr) {
			t.Errorf("expected diagnostic to contain %q, got: %s", substr, msg)
		}
	}
	var pathErr *crap.BaselinePathError
	if !errors.As(err, &pathErr) {
		t.Errorf("expected error to wrap *crap.BaselinePathError, got %T", err)
	}
}

func TestRunCrap_ExplicitIncompatibleBaseline(t *testing.T) {
	// Spec scenario "Relocated checkout without --baseline-root"
	// (explicit mode): an explicitly passed baseline that parses but
	// cannot be reconciled is fatal with the actionable diagnostic —
	// the same contract as auto-detected mode (requirement
	// "Incompatibility Error Scope"). The normalization notice is
	// suppressed on the error path (design D6): a partially
	// normalized baseline is discarded, so reporting its count would
	// be misleading.
	dir := t.TempDir()
	other := t.TempDir() // unrelated root: paths under neither moduleDir nor any baselineRoot
	baselinePath := writeDefaultBaseline(t, dir, absoluteBaselineReport(other))

	var stdout, stderr bytes.Buffer
	err := runCrap(crapParams{
		patterns:     []string{"./..."},
		format:       "text",
		opts:         crap.DefaultOptions(),
		moduleDir:    dir,
		baselinePath: baselinePath,
		stdout:       &stdout,
		stderr:       &stderr,
		analyzeFunc:  stubAnalyze,
	})
	if err == nil {
		t.Fatal("expected error for incompatible explicit baseline")
	}
	var pathErr *crap.BaselinePathError
	if !errors.As(err, &pathErr) {
		t.Fatalf("expected error to wrap *crap.BaselinePathError, got %T", err)
	}
	if !strings.Contains(err.Error(), baselinePath) {
		t.Errorf("expected diagnostic to name the baseline path %q, got: %s", baselinePath, err)
	}
	if out := stderr.String(); strings.Contains(out, "normalized") {
		t.Errorf("normalization notice must be suppressed on the error path, got stderr: %s", out)
	}
}

func TestRunCrap_ModuleRelativeBaselineNoNotice(t *testing.T) {
	// A module-relative baseline (the normal case) is untouched: no
	// normalization notice, no zero-match warning, and the comparison
	// matches the current report without error.
	dir := t.TempDir()
	writeDefaultBaseline(t, dir, stubReport())

	var stdout, stderr bytes.Buffer
	err := runCrap(crapParams{
		patterns:    []string{"./..."},
		format:      "text",
		opts:        crap.DefaultOptions(),
		moduleDir:   dir,
		stdout:      &stdout,
		stderr:      &stderr,
		analyzeFunc: stubAnalyze,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out := stderr.String(); strings.Contains(out, "normalized") || strings.Contains(out, "matched zero functions") {
		t.Errorf("expected no reconciliation notices for module-relative baseline, got stderr: %s", out)
	}
	if !strings.Contains(stdout.String(), "Foo") {
		t.Error("expected unchanged report output containing 'Foo'")
	}
}

func TestRunCrap_BaselineRootInertWithModuleRelativeBaseline(t *testing.T) {
	// Spec scenario "Flag inert without absolute-path baseline": the
	// WHEN clause runs gaze crap with --baseline-root set while the
	// baseline contains no absolute paths. The flag MUST be inert —
	// no error, no notice, comparison output unchanged. This executes
	// the inert path with the flag actually set (the
	// ModuleRelativeBaselineNoNotice test above leaves it empty).
	dir := t.TempDir()
	writeDefaultBaseline(t, dir, stubReport())

	var stdout, stderr bytes.Buffer
	err := runCrap(crapParams{
		patterns:     []string{"./..."},
		format:       "text",
		opts:         crap.DefaultOptions(),
		moduleDir:    dir,
		baselineRoot: t.TempDir(), // set but unused: baseline is module-relative
		stdout:       &stdout,
		stderr:       &stderr,
		analyzeFunc:  stubAnalyze,
	})
	if err != nil {
		t.Fatalf("expected --baseline-root to be inert for module-relative baseline, got: %v", err)
	}
	if out := stderr.String(); strings.Contains(out, "normalized") || strings.Contains(out, "matched zero functions") {
		t.Errorf("expected no reconciliation notices when flag is set but unused, got stderr: %s", out)
	}
	if !strings.Contains(stdout.String(), "Foo") {
		t.Error("expected unchanged report output containing 'Foo'")
	}
}

func TestRunCrap_UnparseableAutoDetectedBaselineSkipped(t *testing.T) {
	// Parse errors on auto-detected baselines keep their silent-skip
	// semantics (the shell-redirect race on empty files): no error
	// and normal report output.
	dir := t.TempDir()
	gazeDir := filepath.Join(dir, ".gaze")
	if err := os.MkdirAll(gazeDir, 0o755); err != nil {
		t.Fatalf("creating .gaze dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(gazeDir, "baseline.json"), []byte("{not valid json"), 0o600); err != nil {
		t.Fatalf("writing corrupt baseline: %v", err)
	}

	var stdout, stderr bytes.Buffer
	err := runCrap(crapParams{
		patterns:    []string{"./..."},
		format:      "text",
		opts:        crap.DefaultOptions(),
		moduleDir:   dir,
		stdout:      &stdout,
		stderr:      &stderr,
		analyzeFunc: stubAnalyze,
	})
	if err != nil {
		t.Fatalf("expected auto-detected unparseable baseline to be silently skipped, got: %v", err)
	}
	if !strings.Contains(stdout.String(), "Foo") {
		t.Error("expected normal report output after silent skip")
	}
}

func TestRunCrap_UnparseableExplicitBaselineFatal(t *testing.T) {
	// Parse errors on explicit baselines stay fatal (unchanged
	// semantics).
	dir := t.TempDir()
	corruptPath := filepath.Join(dir, "corrupt.json")
	if err := os.WriteFile(corruptPath, []byte("{not valid json"), 0o600); err != nil {
		t.Fatalf("writing corrupt baseline: %v", err)
	}

	var stdout, stderr bytes.Buffer
	err := runCrap(crapParams{
		patterns:     []string{"./..."},
		format:       "text",
		opts:         crap.DefaultOptions(),
		moduleDir:    dir,
		baselinePath: corruptPath,
		stdout:       &stdout,
		stderr:       &stderr,
		analyzeFunc:  stubAnalyze,
	})
	if err == nil {
		t.Fatal("expected explicit unparseable baseline to be fatal")
	}
	if !strings.Contains(err.Error(), "loading baseline") {
		t.Errorf("expected load error, got: %s", err)
	}
}

func TestRunCrap_BaselineNoticesStderrOnlyJSON(t *testing.T) {
	// Reconciliation notices never pollute --format=json stdout
	// (design D6): the normalization notice lands on stderr while
	// stdout remains parseable JSON without it.
	dir := t.TempDir()
	writeDefaultBaseline(t, dir, absoluteBaselineReport(dir))

	var stdout, stderr bytes.Buffer
	err := runCrap(crapParams{
		patterns:    []string{"./..."},
		format:      "json",
		opts:        crap.DefaultOptions(),
		moduleDir:   dir,
		stdout:      &stdout,
		stderr:      &stderr,
		analyzeFunc: stubAnalyze,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(stderr.String(), "normalized 1 absolute path") {
		t.Errorf("expected normalization notice in stderr, got: %s", stderr.String())
	}
	var result map[string]interface{}
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatalf("stdout is not valid JSON: %v\nstdout: %s", err, stdout.String())
	}
	if strings.Contains(stdout.String(), "normalized") {
		t.Errorf("normalization notice leaked into JSON stdout: %s", stdout.String())
	}
}

func TestRunCrap_ZeroMatchWarning(t *testing.T) {
	// Zero matched functions with non-empty sides warns on stderr
	// naming the likely causes (design D6) without changing the exit
	// code: the comparison itself passes because every CRAP score is
	// below the default new-function threshold of 30.
	dir := t.TempDir()
	disjoint := stubReport()
	disjoint.Scores[0].Function = "Bar"
	disjoint.Scores[0].File = "bar.go"
	writeDefaultBaseline(t, dir, disjoint)

	var stdout, stderr bytes.Buffer
	err := runCrap(crapParams{
		patterns:    []string{"./..."},
		format:      "json",
		opts:        crap.DefaultOptions(),
		moduleDir:   dir,
		stdout:      &stdout,
		stderr:      &stderr,
		analyzeFunc: stubAnalyze,
	})
	if err != nil {
		t.Fatalf("zero-match warning must not change the exit code, got: %v", err)
	}
	warned := stderr.String()
	for _, substr := range []string{
		"matched zero functions",
		"--baseline-root",
		"another OS",
		"rewritten codebase",
	} {
		if !strings.Contains(warned, substr) {
			t.Errorf("expected zero-match warning to contain %q, got stderr: %s", substr, warned)
		}
	}
	var result map[string]interface{}
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatalf("stdout is not valid JSON: %v\nstdout: %s", err, stdout.String())
	}
	if strings.Contains(stdout.String(), "matched zero functions") {
		t.Errorf("zero-match warning leaked into JSON stdout: %s", stdout.String())
	}
}

func TestRunCrap_ZeroMatchWarningSuppressedOnEmptySide(t *testing.T) {
	// The warning fires only when BOTH sides are non-empty (design
	// D6 guard clauses): an empty current report or an empty
	// baseline is not a reconciliation failure, so the warning must
	// stay silent — dropping either guard clause would produce a
	// spurious stderr warning in these edge cases.
	tests := []struct {
		name        string
		empty       string // "current" or "baseline"
		analyzeFunc func([]string, string, crap.Options) (*crap.Report, error)
		baseline    *crap.Report
	}{
		{
			name:  "empty current report",
			empty: "current",
			analyzeFunc: func(_ []string, _ string, _ crap.Options) (*crap.Report, error) {
				return &crap.Report{}, nil
			},
			baseline: stubReport(),
		},
		{
			name:        "empty baseline",
			empty:       "baseline",
			analyzeFunc: stubAnalyze,
			baseline:    &crap.Report{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			writeDefaultBaseline(t, dir, tt.baseline)

			var stdout, stderr bytes.Buffer
			err := runCrap(crapParams{
				patterns:    []string{"./..."},
				format:      "text",
				opts:        crap.DefaultOptions(),
				moduleDir:   dir,
				stdout:      &stdout,
				stderr:      &stderr,
				analyzeFunc: tt.analyzeFunc,
			})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if strings.Contains(stderr.String(), "matched zero functions") {
				t.Errorf("zero-match warning must stay silent when the %s side is empty, got stderr: %s", tt.empty, stderr.String())
			}
		})
	}
}

// ---------------------------------------------------------------------------
// evaluateCrapGates helper tests (Task 3.2)
// ---------------------------------------------------------------------------

func TestEvaluateCrapGates_BaselineRegression(t *testing.T) {
	// Comparison with Passed=false → error before thresholds.
	rpt := stubReport()
	cr := &crap.ComparisonResult{
		Summary: crap.ComparisonSummary{
			Passed:        false,
			Regressions:   2,
			NewViolations: 1,
		},
	}
	var stderr bytes.Buffer
	err := evaluateCrapGates(rpt, cr, &stderr, 100, 100, 0)
	if err == nil {
		t.Fatal("expected error for baseline regression")
	}
	if !strings.Contains(err.Error(), "baseline comparison failed") {
		t.Errorf("expected 'baseline comparison failed' in error, got: %s", err)
	}
	if !strings.Contains(err.Error(), "2 regressions") {
		t.Errorf("expected '2 regressions' in error, got: %s", err)
	}
}

func TestEvaluateCrapGates_BaselinePassThenThresholds(t *testing.T) {
	// Comparison with Passed=true + thresholds pass → nil.
	rpt := stubReport() // CRAPload=0
	cr := &crap.ComparisonResult{
		Summary: crap.ComparisonSummary{
			Passed: true,
		},
	}
	var stderr bytes.Buffer
	err := evaluateCrapGates(rpt, cr, &stderr, 100, 0, 0)
	if err != nil {
		t.Fatalf("expected nil error, got: %v", err)
	}
}

func TestEvaluateCrapGates_ThresholdViolation(t *testing.T) {
	// No baseline, threshold exceeded → threshold error.
	rpt := stubReport()
	rpt.Summary.CRAPload = 10 // exceeds max of 5
	var stderr bytes.Buffer
	err := evaluateCrapGates(rpt, nil, &stderr, 5, 0, 0)
	if err == nil {
		t.Fatal("expected error for threshold violation")
	}
	if !strings.Contains(err.Error(), "CRAPload") {
		t.Errorf("expected 'CRAPload' in error, got: %s", err)
	}
}

func TestEvaluateCrapGates_AllPass(t *testing.T) {
	// Nil comparison, no threshold violation → nil.
	rpt := stubReport() // CRAPload=0
	var stderr bytes.Buffer
	err := evaluateCrapGates(rpt, nil, &stderr, 100, 0, 0)
	if err != nil {
		t.Fatalf("expected nil error, got: %v", err)
	}
}

// ---------------------------------------------------------------------------
// writeCrapOutputAndSummary helper tests (Task 3.2)
// ---------------------------------------------------------------------------

func TestWriteCrapOutputAndSummary_WithComparison(t *testing.T) {
	rpt := stubReport()
	cr := &crap.ComparisonResult{
		Report:  rpt,
		Summary: crap.ComparisonSummary{Passed: true},
	}
	var stdout, stderr bytes.Buffer
	err := writeCrapOutputAndSummary(&stdout, &stderr, "text", rpt, cr, nil, 0, 0, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Comparison report should be written (includes "Baseline Comparison").
	out := stdout.String()
	if out == "" {
		t.Error("expected non-empty output")
	}
	if !strings.Contains(out, "Baseline Comparison") {
		t.Errorf("expected 'Baseline Comparison' in output, got: %s", out)
	}
}

func TestWriteCrapOutputAndSummary_WithoutComparison(t *testing.T) {
	rpt := stubReport()
	var stdout, stderr bytes.Buffer
	err := writeCrapOutputAndSummary(&stdout, &stderr, "text", rpt, nil, nil, 0, 0, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	out := stdout.String()
	if out == "" {
		t.Error("expected non-empty output")
	}
	// Normal report should contain function data.
	if !strings.Contains(out, "Foo") {
		t.Errorf("expected output to contain 'Foo', got: %s", out)
	}
}

func TestWriteCrapOutputAndSummary_HTMLComparison(t *testing.T) {
	rpt := stubReport()
	comparison := &crap.ComparisonResult{
		Report:  rpt,
		Summary: crap.ComparisonSummary{Passed: true},
	}
	var stdout, stderr bytes.Buffer

	err := writeCrapOutputAndSummary(&stdout, &stderr, "html", rpt, comparison, nil, 0, 0, 0)
	if err != nil {
		t.Fatalf("writeCrapOutputAndSummary: %v", err)
	}
	out := stdout.String()
	if !strings.Contains(out, "<!DOCTYPE html>") || !strings.Contains(out, "Baseline Comparison") {
		t.Fatalf("expected HTML comparison report, got: %s", out)
	}
}

// ---------------------------------------------------------------------------
// runSelfCheck fast unit tests (US3 — T017)
// ---------------------------------------------------------------------------

func TestRunSelfCheck_HappyPath(t *testing.T) {
	var delegatedParams crapParams
	var stdout, stderr bytes.Buffer
	err := runSelfCheck(selfCheckParams{
		format:          "text",
		maxCrapload:     100,
		maxGazeCrapload: 100,
		stdout:          &stdout,
		stderr:          &stderr,
		moduleRootFunc: func() (string, error) {
			return "/fake/module/root", nil
		},
		runCrapFunc: func(p crapParams) error {
			delegatedParams = p
			return nil
		},
	})
	if err != nil {
		t.Fatalf("runSelfCheck returned error: %v", err)
	}
	if delegatedParams.moduleDir != "/fake/module/root" {
		t.Errorf("expected moduleDir=/fake/module/root, got %q", delegatedParams.moduleDir)
	}
	if len(delegatedParams.patterns) != 1 || delegatedParams.patterns[0] != "./..." {
		t.Errorf("expected patterns=[./...], got %v", delegatedParams.patterns)
	}
	if delegatedParams.format != "text" {
		t.Errorf("expected format=text, got %q", delegatedParams.format)
	}
	if delegatedParams.maxCrapload != 100 {
		t.Errorf("expected maxCrapload=100, got %d", delegatedParams.maxCrapload)
	}
	if delegatedParams.maxGazeCrapload != 100 {
		t.Errorf("expected maxGazeCrapload=100, got %d", delegatedParams.maxGazeCrapload)
	}
	if delegatedParams.stdout != &stdout {
		t.Error("expected stdout to be forwarded")
	}
	if delegatedParams.stderr != &stderr {
		t.Error("expected stderr to be forwarded")
	}
}

func TestRunSelfCheck_ModuleRootError(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := runSelfCheck(selfCheckParams{
		format: "text",
		stdout: &stdout,
		stderr: &stderr,
		moduleRootFunc: func() (string, error) {
			return "", fmt.Errorf("no go.mod found")
		},
	})
	if err == nil {
		t.Fatal("expected error when moduleRootFunc fails")
	}
	if !strings.Contains(err.Error(), "module root") {
		t.Errorf("expected error about module root, got: %s", err)
	}
}

// ---------------------------------------------------------------------------
// runQuality tests (T052)
// ---------------------------------------------------------------------------

func TestRunQuality_InvalidFormat(t *testing.T) {
	err := runQuality(qualityParams{
		patterns: []string{"github.com/unbound-force/gaze/v2/internal/quality/testdata/src/welltested"},
		format:   "yaml",
		stdout:   &bytes.Buffer{},
		stderr:   &bytes.Buffer{},
	})
	if err == nil {
		t.Fatal("expected error for invalid format")
	}
	if !strings.Contains(err.Error(), `invalid format "yaml"`) {
		t.Errorf("unexpected error message: %s", err)
	}
}

func TestRunQuality_TextFormat(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := runQuality(qualityParams{
		patterns: []string{"github.com/unbound-force/gaze/v2/internal/quality/testdata/src/welltested"},
		format:   "text",
		stdout:   &stdout,
		stderr:   &stderr,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	out := stdout.String()
	if out == "" {
		t.Error("expected non-empty text output")
	}
}

func TestRunQuality_JSONFormat(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := runQuality(qualityParams{
		patterns: []string{"github.com/unbound-force/gaze/v2/internal/quality/testdata/src/welltested"},
		format:   "json",
		stdout:   &stdout,
		stderr:   &stderr,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Verify valid JSON.
	var output map[string]interface{}
	if err := json.Unmarshal(stdout.Bytes(), &output); err != nil {
		t.Fatalf("invalid JSON output: %v", err)
	}
	if _, ok := output["quality_reports"]; !ok {
		t.Error("expected 'quality_reports' key in JSON output")
	}
	if _, ok := output["quality_summary"]; !ok {
		t.Error("expected 'quality_summary' key in JSON output")
	}
}

func TestRunQuality_TargetFlag(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := runQuality(qualityParams{
		patterns:   []string{"github.com/unbound-force/gaze/v2/internal/quality/testdata/src/welltested"},
		format:     "text",
		targetFunc: "Add",
		stdout:     &stdout,
		stderr:     &stderr,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRunQuality_ThresholdPass(t *testing.T) {
	var stdout, stderr bytes.Buffer
	// Use maxOverSpecification threshold only — set high enough
	// to always pass. Contract coverage is non-zero but varies
	// with mapping improvements (TODO #6), so coverage thresholds
	// are not yet stable enough for CI enforcement.
	err := runQuality(qualityParams{
		patterns:             []string{"github.com/unbound-force/gaze/v2/internal/quality/testdata/src/welltested"},
		format:               "text",
		maxOverSpecification: 100, // very high — should pass
		stdout:               &stdout,
		stderr:               &stderr,
	})
	if err != nil {
		t.Fatalf("expected threshold to pass, got: %v", err)
	}
}

func TestRunQuality_ThresholdFail(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := runQuality(qualityParams{
		patterns:            []string{"github.com/unbound-force/gaze/v2/internal/quality/testdata/src/welltested"},
		format:              "text",
		minContractCoverage: 100, // strict — contract coverage is below 100%
		stdout:              &stdout,
		stderr:              &stderr,
	})
	// With minContractCoverage=100%, the threshold should fail
	// because current SSA mapping produces <100% contract coverage.
	// If all tests somehow achieve 100% in the future, this test
	// should be updated to use a stricter fixture.
	if err == nil {
		t.Error("expected threshold failure with minContractCoverage=100%%")
	}
}

func TestRunQuality_BadPackage(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := runQuality(qualityParams{
		patterns: []string{"github.com/nonexistent/package"},
		format:   "text",
		stdout:   &stdout,
		stderr:   &stderr,
	})
	if err == nil {
		t.Fatal("expected error for non-existent package")
	}
}

func TestRunQuality_MultiPackage(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping: loads multiple real packages with test suites")
	}
	var stdout, stderr bytes.Buffer
	err := runQuality(qualityParams{
		patterns: []string{
			"github.com/unbound-force/gaze/v2/internal/quality/testdata/src/welltested",
			"github.com/unbound-force/gaze/v2/internal/quality/testdata/src/helpers",
		},
		format: "text",
		stdout: &stdout,
		stderr: &stderr,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	out := stdout.String()
	// Verify the merged summary reflects tests from multiple packages.
	if !strings.Contains(out, "Tests analyzed:") {
		t.Error("expected 'Tests analyzed:' summary line in output")
	}
}

func TestRunQuality_MultiPackage_SkipsNoTests(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping: loads real packages")
	}
	var stdout, stderr bytes.Buffer
	// returns has no test files — should be skipped with a warning.
	err := runQuality(qualityParams{
		patterns: []string{
			"github.com/unbound-force/gaze/v2/internal/quality/testdata/src/welltested",
			"github.com/unbound-force/gaze/v2/internal/analysis/testdata/src/returns",
		},
		format: "text",
		stdout: &stdout,
		stderr: &stderr,
	})
	if err != nil {
		t.Fatalf("unexpected error (should skip no-test package): %v", err)
	}
	out := stdout.String()
	if !strings.Contains(out, "Tests analyzed:") {
		t.Error("expected quality output from welltested package")
	}
}

// ---------------------------------------------------------------------------
// mergeSummaries tests
// ---------------------------------------------------------------------------

func TestMergeSummaries_Empty(t *testing.T) {
	got := mergeSummaries(nil)
	if got == nil {
		t.Fatal("expected non-nil summary for empty input")
	}
	if got.TotalTests != 0 {
		t.Errorf("TotalTests = %d, want 0", got.TotalTests)
	}
}

func TestMergeSummaries_Single(t *testing.T) {
	s := &taxonomy.PackageSummary{
		TotalTests:                   5,
		AverageContractCoverage:      80.0,
		TotalOverSpecifications:      2,
		AssertionDetectionConfidence: 90,
	}
	got := mergeSummaries([]*taxonomy.PackageSummary{s})
	if got != s {
		t.Error("expected single-element input to return the same pointer")
	}
}

func TestMergeSummaries_Multiple(t *testing.T) {
	s1 := &taxonomy.PackageSummary{
		TotalTests:                   3,
		AverageContractCoverage:      60.0,
		TotalOverSpecifications:      1,
		AssertionDetectionConfidence: 80,
		WorstCoverageTests: []taxonomy.QualityReport{
			{TestFunction: "TestA", ContractCoverage: taxonomy.ContractCoverage{Percentage: 20}},
		},
	}
	s2 := &taxonomy.PackageSummary{
		TotalTests:                   7,
		AverageContractCoverage:      40.0,
		TotalOverSpecifications:      3,
		AssertionDetectionConfidence: 60,
		WorstCoverageTests: []taxonomy.QualityReport{
			{TestFunction: "TestB", ContractCoverage: taxonomy.ContractCoverage{Percentage: 10}},
		},
	}
	got := mergeSummaries([]*taxonomy.PackageSummary{s1, s2})

	if got.TotalTests != 10 {
		t.Errorf("TotalTests = %d, want 10", got.TotalTests)
	}
	if got.TotalOverSpecifications != 4 {
		t.Errorf("TotalOverSpecifications = %d, want 4", got.TotalOverSpecifications)
	}
	// Average of 60 and 40 = 50.
	if got.AverageContractCoverage != 50.0 {
		t.Errorf("AverageContractCoverage = %f, want 50.0", got.AverageContractCoverage)
	}
	// Average of 80 and 60 = 70.
	if got.AssertionDetectionConfidence != 70 {
		t.Errorf("AssertionDetectionConfidence = %d, want 70", got.AssertionDetectionConfidence)
	}
	// Worst tests sorted ascending: TestB(10%), TestA(20%).
	if len(got.WorstCoverageTests) != 2 {
		t.Fatalf("WorstCoverageTests len = %d, want 2", len(got.WorstCoverageTests))
	}
	if got.WorstCoverageTests[0].TestFunction != "TestB" {
		t.Errorf("first worst = %s, want TestB", got.WorstCoverageTests[0].TestFunction)
	}
}

func TestMergeSummaries_TruncatesWorstTo5(t *testing.T) {
	var summaries []*taxonomy.PackageSummary
	for i := 0; i < 3; i++ {
		s := &taxonomy.PackageSummary{
			TotalTests: 1,
			WorstCoverageTests: []taxonomy.QualityReport{
				{TestFunction: fmt.Sprintf("Test%d_A", i), ContractCoverage: taxonomy.ContractCoverage{Percentage: float64(i * 10)}},
				{TestFunction: fmt.Sprintf("Test%d_B", i), ContractCoverage: taxonomy.ContractCoverage{Percentage: float64(i*10 + 5)}},
			},
		}
		summaries = append(summaries, s)
	}
	got := mergeSummaries(summaries)
	if len(got.WorstCoverageTests) != 5 {
		t.Errorf("WorstCoverageTests len = %d, want 5 (truncated from 6)", len(got.WorstCoverageTests))
	}
}

func TestMergeSummaries_SSADegraded(t *testing.T) {
	s1 := &taxonomy.PackageSummary{TotalTests: 1, SSADegraded: false}
	s2 := &taxonomy.PackageSummary{
		TotalTests:          2,
		SSADegraded:         true,
		SSADegradedPackages: []string{"pkg/broken"},
	}
	got := mergeSummaries([]*taxonomy.PackageSummary{s1, s2})
	if !got.SSADegraded {
		t.Error("SSADegraded should be true when any summary is degraded")
	}
	if len(got.SSADegradedPackages) != 1 || got.SSADegradedPackages[0] != "pkg/broken" {
		t.Errorf("SSADegradedPackages = %v, want [pkg/broken]", got.SSADegradedPackages)
	}
}

func TestMergeSummaries_SkippedTests(t *testing.T) {
	s1 := &taxonomy.PackageSummary{
		TotalTests:       3,
		SkippedTests:     2,
		SkippedTestNames: []string{"TestA", "TestB"},
	}
	s2 := &taxonomy.PackageSummary{
		TotalTests:       1,
		SkippedTests:     1,
		SkippedTestNames: []string{"TestC"},
	}
	got := mergeSummaries([]*taxonomy.PackageSummary{s1, s2})
	if got.SkippedTests != 3 {
		t.Errorf("SkippedTests = %d, want 3", got.SkippedTests)
	}
	if len(got.SkippedTestNames) != 3 {
		t.Errorf("SkippedTestNames len = %d, want 3", len(got.SkippedTestNames))
	}
	// Verify content, not just length.
	wantNames := []string{"TestA", "TestB", "TestC"}
	for _, want := range wantNames {
		found := false
		for _, name := range got.SkippedTestNames {
			if name == want {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("SkippedTestNames missing %q, got %v", want, got.SkippedTestNames)
		}
	}
}

// ---------------------------------------------------------------------------
// Empty-result gate tests
// ---------------------------------------------------------------------------

func TestRunQuality_EmptyResults_NoThreshold_ExitsZero(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := runQuality(qualityParams{
		patterns: []string{"github.com/unbound-force/gaze/v2/internal/quality/testdata/src/bddstyle"},
		format:   "text",
		stdout:   &stdout,
		stderr:   &stderr,
	})
	if err != nil {
		t.Fatalf("expected nil error without thresholds, got: %v", err)
	}
	out := stdout.String()
	if !strings.Contains(out, "0 of") {
		t.Errorf("expected '0 of' summary in stdout, got: %q", out)
	}
	if !strings.Contains(out, "mapped to a target") {
		t.Errorf("expected 'mapped to a target' in stdout, got: %q", out)
	}
}

func TestRunQuality_EmptyResults_MinCoverageThreshold_ExitsNonZero(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := runQuality(qualityParams{
		patterns:            []string{"github.com/unbound-force/gaze/v2/internal/quality/testdata/src/bddstyle"},
		format:              "text",
		minContractCoverage: 10,
		stdout:              &stdout,
		stderr:              &stderr,
	})
	if err == nil {
		t.Fatal("expected error when minContractCoverage is set with zero results")
	}
	if !strings.Contains(err.Error(), "cannot evaluate thresholds") {
		t.Errorf("expected 'cannot evaluate thresholds' in error, got: %v", err)
	}
}

func TestRunQuality_EmptyResults_MaxOverSpecThreshold_ExitsNonZero(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := runQuality(qualityParams{
		patterns:             []string{"github.com/unbound-force/gaze/v2/internal/quality/testdata/src/bddstyle"},
		format:               "text",
		maxOverSpecification: 5,
		stdout:               &stdout,
		stderr:               &stderr,
	})
	if err == nil {
		t.Fatal("expected error when maxOverSpecification is set with zero results")
	}
	if !strings.Contains(err.Error(), "cannot evaluate thresholds") {
		t.Errorf("expected 'cannot evaluate thresholds' in error, got: %v", err)
	}
}

func TestRunQuality_EmptyResults_BothThresholds_ExitsNonZero(t *testing.T) {
	// When both --min-contract-coverage and --max-over-specification are set
	// and results are empty, the || gate at line 1210 must trigger.
	var stdout, stderr bytes.Buffer
	err := runQuality(qualityParams{
		patterns:             []string{"github.com/unbound-force/gaze/v2/internal/quality/testdata/src/bddstyle"},
		format:               "text",
		minContractCoverage:  10,
		maxOverSpecification: 5,
		stdout:               &stdout,
		stderr:               &stderr,
	})
	if err == nil {
		t.Fatal("expected error when both threshold flags are set with zero results")
	}
	errMsg := err.Error()
	if !strings.Contains(errMsg, "cannot evaluate thresholds") {
		t.Errorf("expected 'cannot evaluate thresholds' in error, got: %v", err)
	}
	if !strings.Contains(errMsg, "--min-contract-coverage=10") {
		t.Errorf("expected '--min-contract-coverage=10' in error message, got: %v", err)
	}
	if !strings.Contains(errMsg, "--max-over-specification=5") {
		t.Errorf("expected '--max-over-specification=5' in error message, got: %v", err)
	}
}

func TestRunQuality_EmptyResults_ZeroThreshold_ExitsZero(t *testing.T) {
	// --min-contract-coverage=0 is semantically "disabled" —
	// zero-means-disabled per the > 0 check.
	var stdout, stderr bytes.Buffer
	err := runQuality(qualityParams{
		patterns:            []string{"github.com/unbound-force/gaze/v2/internal/quality/testdata/src/bddstyle"},
		format:              "text",
		minContractCoverage: 0,
		stdout:              &stdout,
		stderr:              &stderr,
	})
	if err != nil {
		t.Fatalf("expected nil error with minContractCoverage=0, got: %v", err)
	}
}

func TestRunQuality_EmptyResults_JSON_ProducesValidJSON(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := runQuality(qualityParams{
		patterns: []string{"github.com/unbound-force/gaze/v2/internal/quality/testdata/src/bddstyle"},
		format:   "json",
		stdout:   &stdout,
		stderr:   &stderr,
	})
	if err != nil {
		t.Fatalf("expected nil error for JSON format, got: %v", err)
	}
	// Verify the output is valid JSON.
	var parsed map[string]interface{}
	if jsonErr := json.Unmarshal(stdout.Bytes(), &parsed); jsonErr != nil {
		t.Fatalf("stdout is not valid JSON: %v\noutput: %s", jsonErr, stdout.String())
	}
	// Verify quality_reports is present and empty.
	reports, ok := parsed["quality_reports"]
	if !ok {
		t.Fatal("expected 'quality_reports' key in JSON output")
	}
	arr, ok := reports.([]interface{})
	if !ok {
		t.Fatalf("expected quality_reports to be an array, got %T", reports)
	}
	if len(arr) != 0 {
		t.Errorf("expected empty quality_reports array, got %d elements", len(arr))
	}
	// Verify quality_summary contains skipped test data.
	summary, ok := parsed["quality_summary"]
	if !ok {
		t.Fatal("expected 'quality_summary' key in JSON output")
	}
	summaryMap, ok := summary.(map[string]interface{})
	if !ok {
		t.Fatalf("expected quality_summary to be an object, got %T", summary)
	}
	skipped, ok := summaryMap["skipped_tests"]
	if !ok {
		t.Error("expected 'skipped_tests' in quality_summary")
	} else if skippedCount, ok := skipped.(float64); !ok || skippedCount == 0 {
		t.Errorf("expected skipped_tests > 0, got %v", skipped)
	}
	if names, ok := summaryMap["skipped_test_names"]; ok {
		namesArr, ok := names.([]interface{})
		if !ok {
			t.Errorf("expected skipped_test_names to be an array, got %T", names)
		} else if len(namesArr) == 0 {
			t.Error("expected non-empty skipped_test_names array")
		}
	}
}

func TestRunQuality_EmptyResults_StdoutListsSkippedTests(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := runQuality(qualityParams{
		patterns: []string{"github.com/unbound-force/gaze/v2/internal/quality/testdata/src/bddstyle"},
		format:   "text",
		stdout:   &stdout,
		stderr:   &stderr,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	out := stdout.String()
	// Should list skipped test names.
	if !strings.Contains(out, "TestCalculatorSuite") {
		t.Errorf("expected skipped test name 'TestCalculatorSuite' in stdout, got: %q", out)
	}
	if !strings.Contains(out, "TestFormatSuite") {
		t.Errorf("expected skipped test name 'TestFormatSuite' in stdout, got: %q", out)
	}
	// Should contain the --target hint.
	if !strings.Contains(out, "--target") {
		t.Errorf("expected '--target' hint in stdout, got: %q", out)
	}
}

func TestRunQuality_MixedBDDAndNormalPackages(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping: loads multiple real packages")
	}
	// Mix a BDD-style package (all tests skipped, zero reports) with a
	// normal package (produces reports). The merged output must include
	// both the analyzed tests and the skipped test names.
	var stdout, stderr bytes.Buffer
	err := runQuality(qualityParams{
		patterns: []string{
			"github.com/unbound-force/gaze/v2/internal/quality/testdata/src/welltested",
			"github.com/unbound-force/gaze/v2/internal/quality/testdata/src/bddstyle",
		},
		format: "text",
		stdout: &stdout,
		stderr: &stderr,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	out := stdout.String()

	// Should have analyzed tests from the welltested package.
	if !strings.Contains(out, "Tests analyzed:") {
		t.Error("expected 'Tests analyzed:' from welltested package")
	}

	// Should also report skipped tests from the bddstyle package.
	if !strings.Contains(out, "skipped") {
		t.Error("expected skipped test info from bddstyle package")
	}
}

// ---------------------------------------------------------------------------
// runQualityPerPackage helper tests (Task 4.2)
// ---------------------------------------------------------------------------

func TestRunQualityPerPackage_Success(t *testing.T) {
	// Valid package with tests → non-empty reports, non-nil summary.
	p := qualityParams{
		stdout: &bytes.Buffer{},
		stderr: &bytes.Buffer{},
	}
	dir, dirErr := os.Getwd()
	if dirErr != nil {
		t.Fatalf("getting working directory: %v", dirErr)
	}
	opts := analysis.Options{Dir: dir, Version: version}
	cfg, _ := loadConfig("", dir, -1, -1)
	reports, summary, err := runQualityPerPackage(
		"github.com/unbound-force/gaze/v2/internal/quality/testdata/src/welltested",
		dir, p, opts, cfg, nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(reports) == 0 {
		t.Error("expected non-empty reports for welltested package")
	}
	if summary == nil {
		t.Fatal("expected non-nil summary")
	}
}

func TestRunQualityPerPackage_NoTests(t *testing.T) {
	// Package where loadTestPackage fails → nil, nil, nil (graceful skip).
	p := qualityParams{
		stdout: &bytes.Buffer{},
		stderr: &bytes.Buffer{},
	}
	dir, dirErr := os.Getwd()
	if dirErr != nil {
		t.Fatalf("getting working directory: %v", dirErr)
	}
	opts := analysis.Options{Dir: dir, Version: version}
	cfg, _ := loadConfig("", dir, -1, -1)
	// The "returns" package has no *_test.go files.
	reports, summary, err := runQualityPerPackage(
		"github.com/unbound-force/gaze/v2/internal/analysis/testdata/src/returns",
		dir, p, opts, cfg, nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if reports != nil {
		t.Errorf("expected nil reports for no-test package, got %d", len(reports))
	}
	if summary != nil {
		t.Errorf("expected nil summary for no-test package, got %+v", summary)
	}
}

func TestRunQualityPerPackage_ClassifyError(t *testing.T) {
	// Classification failure → non-nil error.
	// Use a non-existent config path to cause a classification error.
	p := qualityParams{
		stdout: &bytes.Buffer{},
		stderr: &bytes.Buffer{},
	}
	dir, dirErr := os.Getwd()
	if dirErr != nil {
		t.Fatalf("getting working directory: %v", dirErr)
	}
	opts := analysis.Options{Dir: dir, Version: version}
	// Load a config with extreme thresholds that cause classification
	// to still work. Instead, we trigger a classify error by passing
	// a nil config which runClassify handles gracefully. We need a
	// package that has results to get past the analysis step.
	// Actually, runClassify handles nil config gracefully. Let's test
	// with a bad package path instead.
	reports, summary, err := runQualityPerPackage(
		"github.com/nonexistent/totally-fake-package",
		dir, p, opts, nil, nil, nil)
	if err == nil {
		t.Fatal("expected error for nonexistent package")
	}
	if reports != nil {
		t.Errorf("expected nil reports on error, got %d", len(reports))
	}
	if summary != nil {
		t.Errorf("expected nil summary on error, got %+v", summary)
	}
}

// ---------------------------------------------------------------------------
// writeQualityEmptyResults helper tests (Task 4.2)
// ---------------------------------------------------------------------------

func TestWriteQualityEmptyResults_TextFormat(t *testing.T) {
	// Text format with skipped tests → writes summary, names, hint.
	merged := &taxonomy.PackageSummary{
		TotalTests:       0,
		SkippedTests:     3,
		SkippedTestNames: []string{"TestAlpha", "TestBeta", "TestGamma"},
	}
	var buf bytes.Buffer
	err := writeQualityEmptyResults(&buf, "text", merged)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "0 of 3") {
		t.Errorf("expected '0 of 3' in output, got: %q", out)
	}
	if !strings.Contains(out, "TestAlpha") {
		t.Errorf("expected 'TestAlpha' in output, got: %q", out)
	}
	if !strings.Contains(out, "TestBeta") {
		t.Errorf("expected 'TestBeta' in output, got: %q", out)
	}
	if !strings.Contains(out, "--target") {
		t.Errorf("expected '--target' hint in output, got: %q", out)
	}
}

func TestWriteQualityEmptyResults_JSONFormat(t *testing.T) {
	// JSON format → writes valid JSON with empty array.
	merged := &taxonomy.PackageSummary{
		TotalTests:       0,
		SkippedTests:     2,
		SkippedTestNames: []string{"TestFoo", "TestBar"},
	}
	var buf bytes.Buffer
	err := writeQualityEmptyResults(&buf, "json", merged)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var parsed map[string]interface{}
	if jsonErr := json.Unmarshal(buf.Bytes(), &parsed); jsonErr != nil {
		t.Fatalf("output is not valid JSON: %v\noutput: %s", jsonErr, buf.String())
	}
	reports, ok := parsed["quality_reports"]
	if !ok {
		t.Fatal("expected 'quality_reports' key in JSON")
	}
	arr, ok := reports.([]interface{})
	if !ok {
		t.Fatalf("expected quality_reports to be array, got %T", reports)
	}
	if len(arr) != 0 {
		t.Errorf("expected empty quality_reports, got %d elements", len(arr))
	}
}

func TestWriteQualityEmptyResults_HTMLDegradedFormat(t *testing.T) {
	merged := &taxonomy.PackageSummary{
		SSADegraded:         true,
		SSADegradedPackages: []string{"example.com/degraded"},
		SkippedTests:        1,
		SkippedTestNames:    []string{"TestDynamicSuite"},
	}
	var buf bytes.Buffer

	err := writeQualityEmptyResults(&buf, "html", merged)
	if err != nil {
		t.Fatalf("writeQualityEmptyResults: %v", err)
	}
	out := buf.String()
	for _, want := range []string{
		"<!DOCTYPE html>",
		"No test-target pairs were resolved.",
		"SSA analysis degraded.",
		"example.com/degraded",
		"TestDynamicSuite",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("expected degraded HTML output to contain %q", want)
		}
	}
}

func TestWriteQualityEmptyResults_TextNoSkipped(t *testing.T) {
	// Text format with 0 skipped → summary only, no names or hint.
	merged := &taxonomy.PackageSummary{
		TotalTests:   0,
		SkippedTests: 0,
	}
	var buf bytes.Buffer
	err := writeQualityEmptyResults(&buf, "text", merged)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "0 of 0") {
		t.Errorf("expected '0 of 0' in output, got: %q", out)
	}
	// Should NOT contain skipped section or hint.
	if strings.Contains(out, "Skipped test functions") {
		t.Errorf("expected no skipped section with 0 skipped, got: %q", out)
	}
	if strings.Contains(out, "--target") {
		t.Errorf("expected no --target hint with 0 skipped, got: %q", out)
	}
}

func TestWriteQualityEmptyResults_TextTruncation(t *testing.T) {
	// >MaxSkippedTestDisplay skipped → truncated with "and N more".
	maxDisplay := quality.MaxSkippedTestDisplay
	totalSkipped := maxDisplay + 5
	names := make([]string, totalSkipped)
	for i := range names {
		names[i] = fmt.Sprintf("TestFunc%d", i+1)
	}
	merged := &taxonomy.PackageSummary{
		TotalTests:       0,
		SkippedTests:     totalSkipped,
		SkippedTestNames: names,
	}
	var buf bytes.Buffer
	err := writeQualityEmptyResults(&buf, "text", merged)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	out := buf.String()
	// Should show the truncation message.
	expected := fmt.Sprintf("... and %d more", 5)
	if !strings.Contains(out, expected) {
		t.Errorf("expected truncation message %q in output, got: %q", expected, out)
	}
	// The last name beyond truncation should NOT appear.
	lastFunc := fmt.Sprintf("TestFunc%d", totalSkipped)
	if strings.Contains(out, lastFunc) {
		t.Errorf("expected %q to be truncated out, but found it in output", lastFunc)
	}
}

// ---------------------------------------------------------------------------
// mergeSummaries tests
// ---------------------------------------------------------------------------

func TestMergeSummaries_SkippedTestsDivergence(t *testing.T) {
	// Exercises the defensive guard at runQuality where
	// SkippedTests > len(SkippedTestNames). This should never happen
	// in production, but the guard prevents an index-out-of-range panic.
	summaries := []*taxonomy.PackageSummary{
		{
			TotalTests:   0,
			SkippedTests: 5,
			// Intentionally fewer names than count — simulates a bug
			// or data corruption in a caller.
			SkippedTestNames: []string{"TestA", "TestB"},
		},
	}
	merged := mergeSummaries(summaries)

	// With a single summary, mergeSummaries returns it directly.
	if merged.SkippedTests != 5 {
		t.Errorf("expected SkippedTests=5, got %d", merged.SkippedTests)
	}
	if len(merged.SkippedTestNames) != 2 {
		t.Errorf("expected 2 SkippedTestNames, got %d", len(merged.SkippedTestNames))
	}

	// Now exercise the text output path with this divergent summary
	// to verify the defensive guard prevents a panic.
	var stdout bytes.Buffer
	// Simulate the empty-results text path from runQuality.
	_, _ = fmt.Fprintf(&stdout, "Quality: 0 of %d test functions mapped to a target\n",
		merged.TotalTests+merged.SkippedTests)
	if merged.SkippedTests > 0 {
		_, _ = fmt.Fprintf(&stdout, "\nSkipped test functions (%d):\n", merged.SkippedTests)
		limit := merged.SkippedTests
		if limit > 20 {
			limit = 20
		}
		// This is the critical guard — without it, limit=5 would
		// cause an index-out-of-range on a 2-element slice.
		if limit > len(merged.SkippedTestNames) {
			limit = len(merged.SkippedTestNames)
		}
		for _, name := range merged.SkippedTestNames[:limit] {
			_, _ = fmt.Fprintf(&stdout, "  - %s\n", name)
		}
	}
	out := stdout.String()
	if !strings.Contains(out, "TestA") {
		t.Errorf("expected TestA in output, got: %q", out)
	}
	if !strings.Contains(out, "TestB") {
		t.Errorf("expected TestB in output, got: %q", out)
	}
	// Verify only 2 names were printed, not 5.
	if strings.Count(out, "  - ") != 2 {
		t.Errorf("expected exactly 2 skipped test entries, got output: %q", out)
	}
}

func TestMergeSummaries_MultiPackage_AggregatesSkipped(t *testing.T) {
	summaries := []*taxonomy.PackageSummary{
		{
			TotalTests:                   3,
			AverageContractCoverage:      80.0,
			AssertionDetectionConfidence: 90,
			SkippedTests:                 2,
			SkippedTestNames:             []string{"TestSuiteA", "TestSuiteB"},
		},
		{
			TotalTests:                   5,
			AverageContractCoverage:      60.0,
			AssertionDetectionConfidence: 70,
			SkippedTests:                 1,
			SkippedTestNames:             []string{"TestSuiteC"},
		},
	}
	merged := mergeSummaries(summaries)
	if merged.TotalTests != 8 {
		t.Errorf("expected TotalTests=8, got %d", merged.TotalTests)
	}
	if merged.SkippedTests != 3 {
		t.Errorf("expected SkippedTests=3, got %d", merged.SkippedTests)
	}
	if len(merged.SkippedTestNames) != 3 {
		t.Errorf("expected 3 SkippedTestNames, got %d", len(merged.SkippedTestNames))
	}
	// Coverage should be averaged.
	expectedCov := 70.0
	if merged.AverageContractCoverage != expectedCov {
		t.Errorf("expected AverageContractCoverage=%.1f, got %.1f",
			expectedCov, merged.AverageContractCoverage)
	}
}

// ---------------------------------------------------------------------------
// checkQualityThresholds tests (SC-005)
// ---------------------------------------------------------------------------

func TestSC005_CIThresholds(t *testing.T) {
	// SC-005: CI threshold enforcement correctly exits non-zero
	// when violated, across 10+ scenarios.

	reports := []taxonomy.QualityReport{
		{
			TestFunction:      "TestA",
			ContractCoverage:  taxonomy.ContractCoverage{Percentage: 80, CoveredCount: 4, TotalContractual: 5},
			OverSpecification: taxonomy.OverSpecificationScore{Count: 1},
		},
		{
			TestFunction:      "TestB",
			ContractCoverage:  taxonomy.ContractCoverage{Percentage: 60, CoveredCount: 3, TotalContractual: 5},
			OverSpecification: taxonomy.OverSpecificationScore{Count: 3},
		},
		{
			TestFunction:      "TestC",
			ContractCoverage:  taxonomy.ContractCoverage{Percentage: 100, CoveredCount: 5, TotalContractual: 5},
			OverSpecification: taxonomy.OverSpecificationScore{Count: 0},
		},
	}
	summary := &taxonomy.PackageSummary{
		TotalTests:              3,
		AverageContractCoverage: 80,
		TotalOverSpecifications: 4,
	}

	tests := []struct {
		name                 string
		minContractCoverage  int
		maxOverSpecification int
		wantErr              bool
		errContains          string
	}{
		{name: "no_thresholds", wantErr: false},
		{name: "coverage_all_pass", minContractCoverage: 50, wantErr: false},
		{name: "coverage_one_fail", minContractCoverage: 70, wantErr: true, errContains: "TestB"},
		{name: "coverage_two_fail", minContractCoverage: 90, wantErr: true, errContains: "TestA"},
		{name: "coverage_strict", minContractCoverage: 100, wantErr: true, errContains: "TestA"},
		{name: "overspec_all_pass", maxOverSpecification: 5, wantErr: false},
		{name: "overspec_one_fail", maxOverSpecification: 2, wantErr: true, errContains: "TestB"},
		{name: "both_pass", minContractCoverage: 50, maxOverSpecification: 5, wantErr: false},
		{name: "coverage_pass_overspec_fail", minContractCoverage: 50, maxOverSpecification: 2, wantErr: true, errContains: "over-specification"},
		{name: "coverage_fail_overspec_pass", minContractCoverage: 90, maxOverSpecification: 5, wantErr: true, errContains: "contract coverage"},
		{name: "both_fail", minContractCoverage: 90, maxOverSpecification: 2, wantErr: true},
		{name: "zero_coverage_disabled", minContractCoverage: 0, maxOverSpecification: 2, wantErr: true, errContains: "over-specification"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stderr bytes.Buffer
			p := qualityParams{
				minContractCoverage:  tt.minContractCoverage,
				maxOverSpecification: tt.maxOverSpecification,
				stderr:               &stderr,
			}
			err := checkQualityThresholds(p, reports, summary)

			if tt.wantErr && err == nil {
				t.Errorf("expected error, got nil")
			}
			if !tt.wantErr && err != nil {
				t.Errorf("expected no error, got: %v", err)
			}
			if tt.wantErr && err != nil && tt.errContains != "" {
				if !strings.Contains(err.Error(), tt.errContains) {
					t.Errorf("expected error containing %q, got: %v", tt.errContains, err)
				}
			}
		})
	}
}

// TestCheckQualityThresholds_SSADegraded verifies that threshold
// enforcement is skipped when SSA degradation is detected, preventing
// false-positive CI failures from zero-valued coverage metrics.
func TestCheckQualityThresholds_SSADegraded(t *testing.T) {
	// Degraded reports have zero coverage — thresholds would fail
	// without the SSADegraded guard.
	reports := []taxonomy.QualityReport{
		{
			TestFunction:     "TestFoo",
			ContractCoverage: taxonomy.ContractCoverage{Percentage: 0},
		},
	}
	summary := &taxonomy.PackageSummary{
		TotalTests:  1,
		SSADegraded: true,
	}

	var stderr bytes.Buffer
	p := qualityParams{
		minContractCoverage:  100, // would fail without guard
		maxOverSpecification: 0,
		stderr:               &stderr,
	}
	err := checkQualityThresholds(p, reports, summary)

	if err != nil {
		t.Fatalf("expected nil error when SSADegraded, got: %v", err)
	}
	if !strings.Contains(stderr.String(), "CI thresholds skipped") {
		t.Errorf("expected skip warning on stderr, got: %q", stderr.String())
	}
}

// ---------------------------------------------------------------------------
// runSelfCheck tests (T055)
// ---------------------------------------------------------------------------

func TestRunSelfCheck_InvalidFormat(t *testing.T) {
	err := runSelfCheck(selfCheckParams{
		format: "xml",
		stdout: &bytes.Buffer{},
		stderr: &bytes.Buffer{},
	})
	if err == nil {
		t.Fatal("expected error for invalid format")
	}
	if !strings.Contains(err.Error(), `invalid format "xml"`) {
		t.Errorf("unexpected error message: %s", err)
	}
}

func TestRunSelfCheck_TextFormat(t *testing.T) {
	if os.Getenv("GAZE_COVERAGE_RUN") != "" {
		t.Skip("skipping: GAZE_COVERAGE_RUN set (recursion guard)")
	}
	if testing.Short() {
		t.Skip("skipping self-check in short mode")
	}
	var stdout, stderr bytes.Buffer
	err := runSelfCheck(selfCheckParams{
		format:    "text",
		testShort: true, // match CLI default for self-check
		stdout:    &stdout,
		stderr:    &stderr,
	})
	if err != nil {
		t.Fatalf("self-check text failed: %v", err)
	}
	if stdout.Len() == 0 {
		t.Error("expected non-empty text output")
	}
}

func TestRunSelfCheck_JSONFormat(t *testing.T) {
	if os.Getenv("GAZE_COVERAGE_RUN") != "" {
		t.Skip("skipping: GAZE_COVERAGE_RUN set (recursion guard)")
	}
	if testing.Short() {
		t.Skip("skipping self-check in short mode")
	}
	var stdout, stderr bytes.Buffer
	err := runSelfCheck(selfCheckParams{
		format:    "json",
		testShort: true, // match CLI default for self-check
		stdout:    &stdout,
		stderr:    &stderr,
	})
	if err != nil {
		t.Fatalf("self-check json failed: %v", err)
	}

	// Verify valid JSON with expected structure.
	var output map[string]interface{}
	if err := json.Unmarshal(stdout.Bytes(), &output); err != nil {
		t.Fatalf("invalid JSON output: %v", err)
	}
	if _, ok := output["scores"]; !ok {
		t.Error("expected 'scores' key in JSON output")
	}
	if _, ok := output["summary"]; !ok {
		t.Error("expected 'summary' key in JSON output")
	}

	// Verify it analyzed functions.
	summary, ok := output["summary"].(map[string]interface{})
	if !ok {
		t.Fatal("expected 'summary' to be an object")
	}
	totalFunctions, ok := summary["total_functions"].(float64)
	if !ok || totalFunctions == 0 {
		t.Errorf("expected non-zero total_functions, got %v", summary["total_functions"])
	}
}

// ---------------------------------------------------------------------------
// runInit tests
// ---------------------------------------------------------------------------

func TestRunInit_CreatesFiles(t *testing.T) {
	dir := t.TempDir()

	// Create go.mod to avoid warning.
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module test\n"), 0o644); err != nil {
		t.Fatalf("creating go.mod: %v", err)
	}

	var stdout bytes.Buffer
	err := runInit(initParams{
		targetDir: dir,
		force:     false,
		version:   "test",
		stdout:    &stdout,
	})
	if err != nil {
		t.Fatalf("runInit() returned error: %v", err)
	}

	output := stdout.String()
	if !strings.Contains(output, "created:") {
		t.Errorf("expected 'created:' in output, got:\n%s", output)
	}
	if !strings.Contains(output, "Run /gaze") {
		t.Errorf("expected hint in output, got:\n%s", output)
	}

	// Verify files exist.
	expected := []string{
		".opencode/agents/gaze-reporter.md",
		".opencode/agents/divisor-gaze-testing.md",
		".opencode/commands/gaze.md",
		".opencode/commands/speckit.testreview.md",
		".opencode/references/doc-scoring-model.md",
		".opencode/references/example-report.md",
	}
	for _, rel := range expected {
		path := filepath.Join(dir, rel)
		if _, err := os.Stat(path); os.IsNotExist(err) {
			t.Errorf("expected file %s to exist", rel)
		}
	}
}

func TestRunInit_ForceFlag(t *testing.T) {
	dir := t.TempDir()

	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module test\n"), 0o644); err != nil {
		t.Fatalf("creating go.mod: %v", err)
	}

	// First run: create files.
	var buf1 bytes.Buffer
	if err := runInit(initParams{
		targetDir: dir,
		force:     false,
		version:   "v1.0.0",
		stdout:    &buf1,
	}); err != nil {
		t.Fatalf("first runInit() returned error: %v", err)
	}

	// Second run without force: should skip.
	var buf2 bytes.Buffer
	if err := runInit(initParams{
		targetDir: dir,
		force:     false,
		version:   "v1.0.0",
		stdout:    &buf2,
	}); err != nil {
		t.Fatalf("second runInit() returned error: %v", err)
	}
	if !strings.Contains(buf2.String(), "skipped:") {
		t.Errorf("expected 'skipped:' in output, got:\n%s", buf2.String())
	}

	// Third run with force: should overwrite.
	var buf3 bytes.Buffer
	if err := runInit(initParams{
		targetDir: dir,
		force:     true,
		version:   "v2.0.0",
		stdout:    &buf3,
	}); err != nil {
		t.Fatalf("third runInit() with force returned error: %v", err)
	}
	if !strings.Contains(buf3.String(), "overwritten:") {
		t.Errorf("expected 'overwritten:' in output, got:\n%s", buf3.String())
	}
}

func TestRunInit_GazeVersionRequiresCI(t *testing.T) {
	dir := t.TempDir()

	var stdout bytes.Buffer
	err := runInit(initParams{
		targetDir:   dir,
		force:       false,
		ci:          false,
		gazeVersion: "v2.4.0",
		version:     "v2.4.0",
		stdout:      &stdout,
	})
	if err == nil {
		t.Fatal("runInit() with --gaze-version but no --ci succeeded, want rejection")
	}
	if !strings.Contains(err.Error(), "--gaze-version requires --ci") {
		t.Errorf("error should explain the --ci requirement, got: %v", err)
	}

	// Rejected before any scaffolding work: nothing written.
	if _, statErr := os.Stat(filepath.Join(dir, ".opencode")); !os.IsNotExist(statErr) {
		t.Error("rejected --gaze-version run must not scaffold .opencode/")
	}
}

func TestRunInit_CIFlagsThreadIntoScaffold(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module test\n\ngo 1.24\n"), 0o644); err != nil {
		t.Fatalf("creating go.mod: %v", err)
	}

	// A dev build-time version plus a valid override proves both the
	// ci flag and the gazeVersion flag thread through runInit into
	// scaffold.Options: without CI threading, the dev version would
	// fail closed; without gazeVersion threading, the override could
	// not rescue it.
	var stdout bytes.Buffer
	err := runInit(initParams{
		targetDir:   dir,
		force:       false,
		ci:          true,
		gazeVersion: "v2.4.0",
		version:     "dev",
		stdout:      &stdout,
	})
	if err != nil {
		t.Fatalf("runInit() returned error: %v", err)
	}

	workflow, err := os.ReadFile(filepath.Join(dir, ".github", "workflows", "gaze-ai-report.yml"))
	if err != nil {
		t.Fatalf("reading scaffolded CI workflow: %v", err)
	}
	content := string(workflow)
	if !strings.Contains(content, "reusable_gaze_ai_report.yml@v2.4.0") {
		t.Errorf("CI workflow uses: pin should carry the --gaze-version override v2.4.0:\n%s", content)
	}
	if !strings.Contains(content, "gaze-version: v2.4.0") {
		t.Errorf("CI workflow gaze-version input should carry the override v2.4.0:\n%s", content)
	}
	if !strings.Contains(stdout.String(), "CI next steps") {
		t.Errorf("expected CI next-steps section in output, got:\n%s", stdout.String())
	}
}

// ---------------------------------------------------------------------------
// extractShortPkgName tests
// ---------------------------------------------------------------------------

// Tests for extractShortPkgName, resolvePackagePaths,
// analyzePackageCoverage, and BuildContractCoverageFunc have been
// moved to internal/crap/contract_test.go (spec 022).

// ---------------------------------------------------------------------------
// gaze report tests (T-008, T-027 through T-035, SC-001 through SC-006)
// ---------------------------------------------------------------------------

// fakeRunnerFunc is a helper that creates a runnerFunc stub returning the
// given payload and error for use in reportParams tests.
// It writes response to Stdout and honours StepSummaryPath.
func fakeRunnerFunc(response string, runErr error) func(aireport.RunnerOptions) error {
	return func(opts aireport.RunnerOptions) error {
		if runErr != nil {
			return runErr
		}
		if opts.Format == "json" {
			enc := json.NewEncoder(opts.Stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(&aireport.ReportPayload{})
		}
		_, _ = fmt.Fprint(opts.Stdout, response)
		// Honour StepSummaryPath so integration tests can verify the write.
		if opts.StepSummaryPath != "" {
			aireport.WriteStepSummary(opts.StepSummaryPath, response, opts.Stderr)
		}
		return nil
	}
}

// TestSC001_GithubActionsReport verifies that the formatted report is written
// to GITHUB_STEP_SUMMARY when the env var is set (SC-001).
func TestSC001_GithubActionsReport(t *testing.T) {
	tmpFile := filepath.Join(t.TempDir(), "summary.md")
	t.Setenv("GITHUB_STEP_SUMMARY", tmpFile)

	report := "🔍 CRAP Analysis\n\n📊 Quality\n\n🧪 Classification\n\n🏥 Health\n"

	var stdout, stderr bytes.Buffer
	err := runReport(reportParams{
		patterns:    []string{"./..."},
		format:      "text",
		adapterName: "claude",
		stdout:      &stdout,
		stderr:      &stderr,
		runnerFunc:  fakeRunnerFunc(report, nil),
	})
	if err != nil {
		t.Fatalf("runReport: %v", err)
	}

	data, readErr := os.ReadFile(tmpFile)
	if readErr != nil {
		t.Fatalf("reading step summary file: %v", readErr)
	}
	for _, marker := range []string{"🔍", "📊", "🧪", "🏥"} {
		if !strings.Contains(string(data), marker) {
			t.Errorf("expected %q in step summary, got: %s", marker, data)
		}
	}
}

// TestSC002_ReportStructure verifies that the formatted report contains all
// four required emoji section markers in order (SC-002).
func TestSC002_ReportStructure(t *testing.T) {
	// Clear GITHUB_STEP_SUMMARY to prevent fakeRunnerFunc from
	// writing fake section headers to the real CI step summary
	// file (#172).
	t.Setenv("GITHUB_STEP_SUMMARY", "")

	report := "🔍 CRAP Analysis\n\n📊 Quality\n\n🧪 Classification\n\n🏥 Health\n"
	var stdout, stderr bytes.Buffer
	err := runReport(reportParams{
		patterns:    []string{"./..."},
		format:      "text",
		adapterName: "claude",
		stdout:      &stdout,
		stderr:      &stderr,
		runnerFunc:  fakeRunnerFunc(report, nil),
	})
	if err != nil {
		t.Fatalf("runReport: %v", err)
	}

	out := stdout.String()
	markers := []string{"🔍", "📊", "🧪", "🏥"}
	lastIdx := -1
	for _, marker := range markers {
		idx := strings.Index(out, marker)
		if idx < 0 {
			t.Errorf("expected %q in report output", marker)
			continue
		}
		if idx <= lastIdx {
			t.Errorf("expected %q after previous marker (idx %d), got idx %d", marker, lastIdx, idx)
		}
		lastIdx = idx
	}
}

// TestSC003_ThresholdEvaluation_Correctness verifies that EvaluateThresholds
// correctly classifies pass/fail results for a known payload (SC-003).
// Timing is not measured here; EvaluateThresholds is a pure in-memory function
// with no I/O — its performance is validated by the BenchmarkEvaluateThresholds
// benchmark in threshold_test.go.
func TestSC003_ThresholdEvaluation_Correctness(t *testing.T) {
	intPtr := func(v int) *int { return &v }
	payload := &aireport.ReportPayload{
		Summary: aireport.ReportSummary{CRAPload: intPtr(3)},
	}
	maxCrapload := 10
	cfg := aireport.ThresholdConfig{MaxCrapload: &maxCrapload}
	results, passed := aireport.EvaluateThresholds(cfg, payload)
	if !passed {
		t.Errorf("expected passed=true for CRAPload 3 <= max 10")
	}
	if len(results) != 1 {
		t.Errorf("expected 1 threshold result, got %d", len(results))
	}
	if results[0].Name != "CRAPload" {
		t.Errorf("expected result name 'CRAPload', got %q", results[0].Name)
	}
	if results[0].Actual == nil || *results[0].Actual != 3 {
		t.Errorf("expected Actual=3, got %v", results[0].Actual)
	}
	if results[0].Limit != 10 {
		t.Errorf("expected Limit=10, got %d", results[0].Limit)
	}
}

// TestSC004_PartialFailure verifies that a failing analysis step produces a
// partial report with a warning, and that the command exits 0 (SC-004).
func TestSC004_PartialFailure(t *testing.T) {
	errMsg := "CRAP step failed"
	payload := &aireport.ReportPayload{
		Errors: aireport.PayloadErrors{CRAP: &errMsg},
	}
	report := "> ⚠️ CRAP analysis unavailable: CRAP step failed\n\n📊 Quality\n"

	var stdout, stderr bytes.Buffer
	// Use a runnerFunc that simulates partial failure (still returns nil).
	err := runReport(reportParams{
		patterns:    []string{"./..."},
		format:      "text",
		adapterName: "claude",
		stdout:      &stdout,
		stderr:      &stderr,
		runnerFunc: func(opts aireport.RunnerOptions) error {
			_ = payload // payload available but we simulate the formatted text
			_, _ = fmt.Fprint(opts.Stdout, report)
			return nil
		},
	})
	if err != nil {
		t.Fatalf("runReport returned error on partial failure: %v", err)
	}
	if !strings.Contains(stdout.String(), "⚠️") {
		t.Errorf("expected warning marker in output, got: %s", stdout.String())
	}
}

// TestSC006_CrossAdapterStructure verifies that all four adapter names are
// correctly wired through the pipeline: runReport → aireport.Run → adapter.Format
// is called exactly once per invocation, and produces structurally equivalent
// output (same four emoji markers in order) regardless of adapter name (SC-006).
func TestSC006_CrossAdapterStructure(t *testing.T) {
	reportBody := `{"summary":"The project needs attention.","recommendations":["Add tests for ` + "`run`" + `."]}`
	payload := &aireport.ReportPayload{}

	for _, adapterName := range []string{"claude", "gemini", "ollama", "opencode"} {
		t.Run(adapterName, func(t *testing.T) {
			fa := &reportTestAdapter{Response: reportBody}

			var stdout, stderr bytes.Buffer
			// Use runnerFunc that delegates to real aireport.Run with FakeAdapter
			// and AnalyzeFunc override — exercises the full Run code path including
			// adapter wiring, while keeping the test fast (no real analysis).
			err := runReport(reportParams{
				patterns:    []string{"./..."},
				format:      "text",
				adapterName: adapterName,
				modelName:   "test-model", // needed for ollama validation
				stdout:      &stdout,
				stderr:      &stderr,
				runnerFunc: func(opts aireport.RunnerOptions) error {
					return aireport.Run(aireport.RunnerOptions{
						Patterns: opts.Patterns,
						Format:   opts.Format,
						Adapter:  fa,
						Stdout:   opts.Stdout,
						Stderr:   opts.Stderr,
						AnalyzeFunc: func([]string, string) (*aireport.ReportPayload, error) {
							return payload, nil
						},
					})
				},
			})
			if err != nil {
				t.Fatalf("runReport(%s): %v", adapterName, err)
			}

			// Verify the adapter was called exactly once (pipeline wiring check).
			if len(fa.Calls) != 1 {
				t.Errorf("[%s] expected adapter.Format called once, got %d calls", adapterName, len(fa.Calls))
			}

			// Verify structural output: four emoji markers in order.
			out := stdout.String()
			markers := []string{"🔍", "📊", "🧪", "🏥"}
			lastIdx := -1
			for _, marker := range markers {
				idx := strings.Index(out, marker)
				if idx < 0 {
					t.Errorf("[%s] expected %q in report output", adapterName, marker)
					continue
				}
				if idx <= lastIdx {
					t.Errorf("[%s] expected %q after previous marker", adapterName, marker)
				}
				lastIdx = idx
			}
		})
	}
}

// TestRunReport_JSONFormat_NoAIRequired verifies that --format=json works
// without --ai flag (FR-015).
func TestRunReport_JSONFormat_NoAIRequired(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := runReport(reportParams{
		patterns: []string{"./..."},
		format:   "json",
		stdout:   &stdout,
		stderr:   &stderr,
		runnerFunc: func(opts aireport.RunnerOptions) error {
			enc := json.NewEncoder(opts.Stdout)
			return enc.Encode(&aireport.ReportPayload{})
		},
	})
	if err != nil {
		t.Fatalf("expected json mode to succeed without --ai: %v", err)
	}
}

// TestRunReport_JSONFormat_ValidOutput verifies that --format=json produces
// parseable ReportPayload JSON (T-030).
func TestRunReport_JSONFormat_ValidOutput(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := runReport(reportParams{
		patterns: []string{"./..."},
		format:   "json",
		stdout:   &stdout,
		stderr:   &stderr,
		runnerFunc: func(opts aireport.RunnerOptions) error {
			enc := json.NewEncoder(opts.Stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(&aireport.ReportPayload{
				Errors: aireport.PayloadErrors{},
			})
		},
	})
	if err != nil {
		t.Fatalf("runReport json: %v", err)
	}
	var decoded aireport.ReportPayload
	if err := json.Unmarshal(stdout.Bytes(), &decoded); err != nil {
		t.Fatalf("stdout is not valid ReportPayload JSON: %v\noutput: %s", err, stdout.String())
	}
}

func TestRunReport_HTMLFormat_NoAIRequired(t *testing.T) {
	var stdout bytes.Buffer
	err := runReport(reportParams{
		patterns: []string{"./..."},
		format:   "html",
		stdout:   &stdout,
		stderr:   &bytes.Buffer{},
		runnerFunc: func(opts aireport.RunnerOptions) error {
			if opts.Adapter != nil {
				t.Error("HTML report unexpectedly configured an AI adapter")
			}
			if opts.Format != "html" {
				t.Errorf("runner format = %q, want html", opts.Format)
			}
			return aireport.WriteHTML(opts.Stdout, &aireport.ReportPayload{})
		},
	})
	if err != nil {
		t.Fatalf("runReport html without --ai: %v", err)
	}
	if !strings.Contains(stdout.String(), "<title>Gaze Combined Report</title>") {
		t.Fatalf("expected combined HTML output, got: %s", stdout.String())
	}
}

func TestRunReport_InvalidFormat(t *testing.T) {
	runnerCalled := false
	err := runReport(reportParams{
		patterns: []string{"./..."},
		format:   "yaml",
		stdout:   &bytes.Buffer{},
		stderr:   &bytes.Buffer{},
		runnerFunc: func(aireport.RunnerOptions) error {
			runnerCalled = true
			return nil
		},
	})
	if err == nil || !strings.Contains(err.Error(), `invalid format "yaml"`) {
		t.Fatalf("expected invalid-format error, got: %v", err)
	}
	if runnerCalled {
		t.Error("runner called after invalid format")
	}
}

// TestRunReport_MissingAI_TextMode_ReturnsError verifies that --ai is
// required in text mode (FR-002) and that the error lists valid adapters.
func TestRunReport_MissingAI_TextMode_ReturnsError(t *testing.T) {
	var analyzeCallCount int
	err := runReport(reportParams{
		patterns:    []string{"./..."},
		format:      "text",
		adapterName: "",
		stdout:      &bytes.Buffer{},
		stderr:      &bytes.Buffer{},
		runnerFunc: func(_ aireport.RunnerOptions) error {
			analyzeCallCount++
			return nil
		},
	})
	if err == nil {
		t.Fatal("expected error for missing --ai in text mode")
	}
	for _, valid := range []string{"claude", "gemini", "ollama", "opencode"} {
		if !strings.Contains(err.Error(), valid) {
			t.Errorf("expected error to list valid adapter %q, got: %v", valid, err)
		}
	}
	if analyzeCallCount > 0 {
		t.Error("expected no analysis to run before --ai validation")
	}
}

// TestRunReport_UnknownAI_ReturnsError verifies that an unknown --ai value
// returns a descriptive error (T-033).
func TestRunReport_UnknownAI_ReturnsError(t *testing.T) {
	err := runReport(reportParams{
		patterns:    []string{"./..."},
		format:      "text",
		adapterName: "badai",
		stdout:      &bytes.Buffer{},
		stderr:      &bytes.Buffer{},
	})
	if err == nil {
		t.Fatal("expected error for unknown adapter")
	}
	if !strings.Contains(err.Error(), "badai") {
		t.Errorf("expected error to mention adapter name, got: %v", err)
	}
}

// TestRunReport_OllamaMissingModel_ReturnsError verifies that --ai=ollama
// without --model returns an immediate error (T-034).
func TestRunReport_OllamaMissingModel_ReturnsError(t *testing.T) {
	var analyzeCallCount int
	err := runReport(reportParams{
		patterns:    []string{"./..."},
		format:      "text",
		adapterName: "ollama",
		modelName:   "",
		stdout:      &bytes.Buffer{},
		stderr:      &bytes.Buffer{},
		runnerFunc: func(_ aireport.RunnerOptions) error {
			analyzeCallCount++
			return nil
		},
	})
	if err == nil {
		t.Fatal("expected error for ollama without --model")
	}
	if !strings.Contains(err.Error(), "FR-003") {
		t.Errorf("expected FR-003 in error, got: %v", err)
	}
	if analyzeCallCount > 0 {
		t.Error("expected no analysis to run before model validation")
	}
}

// TestRunReport_StepSummaryUnwritable_Succeeds verifies FR-008: unwritable
// GITHUB_STEP_SUMMARY path emits a warning but command exits 0 (T-035).
func TestRunReport_StepSummaryUnwritable_Succeeds(t *testing.T) {
	t.Setenv("GITHUB_STEP_SUMMARY", "/nonexistent/dir/summary.md")
	report := "🔍 CRAP\n\n📊 Quality\n\n🧪 Classification\n\n🏥 Health\n"

	var stdout, stderr bytes.Buffer
	err := runReport(reportParams{
		patterns:    []string{"./..."},
		format:      "text",
		adapterName: "claude",
		stdout:      &stdout,
		stderr:      &stderr,
		runnerFunc:  fakeRunnerFunc(report, nil),
	})
	if err != nil {
		t.Fatalf("expected success despite unwritable GITHUB_STEP_SUMMARY: %v", err)
	}
	if stdout.String() != report {
		t.Errorf("expected stdout to contain report, got: %q", stdout.String())
	}
}

// TestRunReport_ThresholdEnforcement verifies US2 threshold scenarios 1–5
// (T-031, scenarios 1–5). Uses runReport → aireport.Run to verify the end-to-end
// threshold format contract: the output on stderr must match "N/M (FAIL)" or
// "N/M (PASS)" as emitted by evaluateAndPrintThresholds.
func TestRunReport_ThresholdEnforcement(t *testing.T) {
	intPtr := func(v int) *int { return &v }

	cases := []struct {
		name       string
		payload    *aireport.ReportPayload
		thresholds aireport.ThresholdConfig
		expectFail bool
	}{
		{
			name:       "SC1: CRAPload exceeds max → fail",
			payload:    &aireport.ReportPayload{Summary: aireport.ReportSummary{TotalFunctions: 20, CRAPload: intPtr(13)}},
			thresholds: aireport.ThresholdConfig{MaxCrapload: intPtr(10)},
			expectFail: true,
		},
		{
			name:       "SC2: CRAPload within max → pass",
			payload:    &aireport.ReportPayload{Summary: aireport.ReportSummary{TotalFunctions: 20, CRAPload: intPtr(8)}},
			thresholds: aireport.ThresholdConfig{MaxCrapload: intPtr(10)},
			expectFail: false,
		},
		{
			name:       "SC3: avg coverage below min → fail",
			payload:    &aireport.ReportPayload{Summary: aireport.ReportSummary{TotalFunctions: 20, AvgContractCoverage: intPtr(40)}},
			thresholds: aireport.ThresholdConfig{MinContractCoverage: intPtr(60)},
			expectFail: true,
		},
		{
			name:       "SC4: no thresholds → pass",
			payload:    &aireport.ReportPayload{Summary: aireport.ReportSummary{TotalFunctions: 20, CRAPload: intPtr(999)}},
			thresholds: aireport.ThresholdConfig{},
			expectFail: false,
		},
		{
			name:       "SC5: max-crapload=0 with positive actual → fail",
			payload:    &aireport.ReportPayload{Summary: aireport.ReportSummary{TotalFunctions: 20, CRAPload: intPtr(1)}},
			thresholds: aireport.ThresholdConfig{MaxCrapload: intPtr(0)},
			expectFail: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			capturedPayload := tc.payload // capture for closure
			var stderr bytes.Buffer

			// Drive through runReport → aireport.Run to exercise the real
			// evaluateAndPrintThresholds format contract ("N/M (FAIL)").
			err := runReport(reportParams{
				patterns:            []string{"./..."},
				format:              "json",
				stdout:              io.Discard,
				stderr:              &stderr,
				maxCrapload:         tc.thresholds.MaxCrapload,
				maxGazeCrapload:     tc.thresholds.MaxGazeCrapload,
				minContractCoverage: tc.thresholds.MinContractCoverage,
				runnerFunc: func(opts aireport.RunnerOptions) error {
					return aireport.Run(aireport.RunnerOptions{
						Patterns:   opts.Patterns,
						Format:     opts.Format,
						Stdout:     opts.Stdout,
						Stderr:     opts.Stderr,
						Thresholds: opts.Thresholds,
						AnalyzeFunc: func([]string, string) (*aireport.ReportPayload, error) {
							return capturedPayload, nil
						},
					})
				},
			})

			gotFail := err != nil
			if tc.expectFail && !gotFail {
				t.Errorf("expected threshold failure, but runReport returned nil")
			}
			if !tc.expectFail && gotFail {
				t.Errorf("expected threshold pass, but runReport returned error: %v\nstderr: %s", err, stderr.String())
			}
			if tc.expectFail && !strings.Contains(stderr.String(), "(FAIL)") {
				t.Errorf("expected '(FAIL)' in stderr output, got: %q", stderr.String())
			}
			hasThreshold := tc.thresholds.MaxCrapload != nil ||
				tc.thresholds.MaxGazeCrapload != nil ||
				tc.thresholds.MinContractCoverage != nil
			if !tc.expectFail && hasThreshold && !strings.Contains(stderr.String(), "(PASS)") {
				t.Errorf("expected '(PASS)' in stderr output, got: %q", stderr.String())
			}
		})
	}
}

// TestRunReport_GazeCRAPloadThresholds verifies US2 scenarios 6 & 7 for
// GazeCRAPload threshold (T-031, scenarios 6–7).
// Drives through runReport → aireport.Run → evaluateAndPrintThresholds to
// verify the end-to-end format contract: "(FAIL)" must appear on stderr.
func TestRunReport_GazeCRAPloadThresholds(t *testing.T) {
	intPtr := func(v int) *int { return &v }

	cases := []struct {
		name            string
		payload         *aireport.ReportPayload
		maxGazeCrapload *int
		expectFail      bool
	}{
		{
			name:            "SC6: GazeCRAPload > max → fail",
			payload:         &aireport.ReportPayload{Summary: aireport.ReportSummary{TotalFunctions: 20, GazeCRAPload: intPtr(5)}},
			maxGazeCrapload: intPtr(3),
			expectFail:      true,
		},
		{
			name:            "SC7: max-gaze-crapload=0 with positive actual → fail",
			payload:         &aireport.ReportPayload{Summary: aireport.ReportSummary{TotalFunctions: 20, GazeCRAPload: intPtr(1)}},
			maxGazeCrapload: intPtr(0),
			expectFail:      true,
		},
		{
			name:            "SC-003 PASS: GazeCRAPload=0 below threshold=5 → pass",
			payload:         &aireport.ReportPayload{Summary: aireport.ReportSummary{TotalFunctions: 20, GazeCRAPload: intPtr(0)}},
			maxGazeCrapload: intPtr(5),
			expectFail:      false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			capturedPayload := tc.payload
			var stderr bytes.Buffer

			// Drive through runReport → aireport.Run to exercise the real
			// evaluateAndPrintThresholds format contract ("N/M (FAIL)").
			err := runReport(reportParams{
				patterns:        []string{"./..."},
				format:          "json",
				stdout:          io.Discard,
				stderr:          &stderr,
				maxGazeCrapload: tc.maxGazeCrapload,
				runnerFunc: func(opts aireport.RunnerOptions) error {
					return aireport.Run(aireport.RunnerOptions{
						Patterns:   opts.Patterns,
						Format:     opts.Format,
						Stdout:     opts.Stdout,
						Stderr:     opts.Stderr,
						Thresholds: opts.Thresholds,
						AnalyzeFunc: func([]string, string) (*aireport.ReportPayload, error) {
							return capturedPayload, nil
						},
					})
				},
			})

			gotFail := err != nil
			if tc.expectFail && !gotFail {
				t.Errorf("expected threshold failure, but runReport returned nil")
			}
			if !tc.expectFail && gotFail {
				t.Errorf("expected threshold pass, but runReport returned error: %v\nstderr: %s", err, stderr.String())
			}
			if tc.expectFail && !strings.Contains(stderr.String(), "(FAIL)") {
				t.Errorf("expected '(FAIL)' in stderr output, got: %q", stderr.String())
			}
			if tc.expectFail && !strings.Contains(stderr.String(), "GazeCRAPload") {
				t.Errorf("expected 'GazeCRAPload' label in stderr output, got: %q", stderr.String())
			}
		})
	}
}

// TestSC002_GazeCRAPloadMatchBetweenCrapAndReport verifies SC-002: the
// gaze_crapload value from gaze report matches gaze crap standalone
// with the same coverprofile and package pattern (exact match).
// Guarded by testing.Short() — runs the full quality+CRAP pipeline.
func TestSC002_GazeCRAPloadMatchBetweenCrapAndReport(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping: runs full quality+CRAP pipeline (SC-002)")
	}

	// Use the welltested fixture — it has known contractual functions
	// that produce non-nil GazeCRAPload, ensuring SC-002 is not vacuous.
	pattern := "github.com/unbound-force/gaze/v2/internal/quality/testdata/src/welltested"
	moduleDir, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}

	// Run gaze crap standalone with GoContractCoverageProvider.
	crapOpts := crap.DefaultOptions()
	crapOpts.Stderr = io.Discard
	crapOpts.ContractCoverageProvider = goprovider.NewContractCoverageProvider(io.Discard)
	crapReport, err := crap.Analyze([]string{pattern}, moduleDir, crapOpts)
	if err != nil {
		t.Fatalf("crap.Analyze: %v", err)
	}

	// Run gaze report (JSON format, no AI adapter).
	var reportStdout, reportStderr bytes.Buffer
	reportErr := runReport(reportParams{
		patterns: []string{pattern},
		format:   "json",
		stdout:   &reportStdout,
		stderr:   &reportStderr,
	})
	if reportErr != nil {
		t.Fatalf("runReport: %v\nstderr: %s", reportErr, reportStderr.String())
	}

	// Parse the report JSON to extract gaze_crapload from CRAP summary.
	var reportJSON struct {
		CRAP json.RawMessage `json:"crap"`
	}
	if err := json.Unmarshal(reportStdout.Bytes(), &reportJSON); err != nil {
		t.Fatalf("unmarshal report JSON: %v", err)
	}
	var crapJSON struct {
		Summary struct {
			GazeCRAPload *int `json:"gaze_crapload"`
		} `json:"summary"`
	}
	if err := json.Unmarshal(reportJSON.CRAP, &crapJSON); err != nil {
		t.Fatalf("unmarshal CRAP JSON: %v", err)
	}

	// Compare GazeCRAPload values.
	var crapStandalone int
	if crapReport.Summary.GazeCRAPload != nil {
		crapStandalone = *crapReport.Summary.GazeCRAPload
	}
	var reportValue int
	if crapJSON.Summary.GazeCRAPload != nil {
		reportValue = *crapJSON.Summary.GazeCRAPload
	}

	t.Logf("SC-002: gaze crap GazeCRAPload=%d, gaze report GazeCRAPload=%d", crapStandalone, reportValue)

	// Guard against vacuous pass: if both sides produced nil GazeCRAPload,
	// the test is not verifying any real data flow (0 == 0 trivially).
	if crapReport.Summary.GazeCRAPload == nil && crapJSON.Summary.GazeCRAPload == nil {
		t.Skip("SC-002: both sides produced nil GazeCRAPload — test is vacuous; use a fixture with known contract coverage")
	}

	if crapStandalone != reportValue {
		t.Errorf("SC-002 FAIL: gaze crap GazeCRAPload=%d != gaze report GazeCRAPload=%d", crapStandalone, reportValue)
	}
}

// TestSC004_PayloadContainsQuadrantCounts verifies SC-004's data
// precondition: when the report pipeline produces GazeCRAP data, the
// JSON payload passed to the AI adapter contains quadrant_counts.
// Uses FakeAdapter to capture the payload without a real AI model.
func TestSC004_PayloadContainsQuadrantCounts(t *testing.T) {
	crapJSON := json.RawMessage(`{
		"summary": {
			"total_functions": 10,
			"crapload": 2,
			"gaze_crapload": 1,
			"quadrant_counts": {"Q1_Safe": 7, "Q2_ComplexButTested": 1, "Q3_NeedsTests": 1, "Q4_Dangerous": 1}
		},
		"scores": []
	}`)

	fakeAdapter := &reportTestAdapter{Response: `{"summary":"The payload carries quadrant counts.","recommendations":["Add tests for run."]}`}

	var stderr bytes.Buffer
	err := runReport(reportParams{
		patterns:    []string{"./..."},
		format:      "text",
		stdout:      io.Discard,
		stderr:      &stderr,
		adapterName: "claude", // triggers text path with adapter
		runnerFunc: func(opts aireport.RunnerOptions) error {
			return aireport.Run(aireport.RunnerOptions{
				Patterns: opts.Patterns,
				Format:   opts.Format,
				Stdout:   opts.Stdout,
				Stderr:   opts.Stderr,
				Adapter:  fakeAdapter,
				AnalyzeFunc: func([]string, string) (*aireport.ReportPayload, error) {
					return &aireport.ReportPayload{
						CRAP: crapJSON,
					}, nil
				},
			})
		},
	})
	if err != nil {
		t.Fatalf("runReport: %v", err)
	}

	if len(fakeAdapter.Calls) == 0 {
		t.Fatal("expected at least one FakeAdapter.Format call")
	}

	payloadStr := string(fakeAdapter.Calls[0].Payload)
	if !strings.Contains(payloadStr, "quadrant_counts") {
		t.Errorf("SC-004 FAIL: payload passed to AI adapter does not contain 'quadrant_counts'.\nPayload excerpt: %.500s", payloadStr)
	}
	if !strings.Contains(payloadStr, "gaze_crapload") {
		t.Errorf("SC-004 FAIL: payload passed to AI adapter does not contain 'gaze_crapload'.\nPayload excerpt: %.500s", payloadStr)
	}
}

// TestSC005_AnalysisPerformance verifies that the analysis pipeline completes
// within 5 minutes on the gaze module itself (SC-005).
// Guarded by testing.Short() — only runs in the slow E2E suite.
// Uses the real four-step analysis pipeline with FakeAdapter (to exclude AI
// network latency from the timing measurement).
func TestSC005_AnalysisPerformance(t *testing.T) {
	if os.Getenv("GAZE_COVERAGE_RUN") != "" {
		t.Skip("skipping: GAZE_COVERAGE_RUN set (recursion guard)")
	}
	if testing.Short() {
		t.Skip("TestSC005_AnalysisPerformance skipped in -short mode")
	}
	t.Log("Running SC-005 analysis performance test (may take up to 5 minutes)...")

	modRoot := findModuleRootForReport(t)
	fa := &reportTestAdapter{Response: `{"summary":"The project needs attention.","recommendations":["Add tests for ` + "`run`" + `."]}`}
	var stdout, stderr bytes.Buffer

	// Run the real four-step analysis pipeline. FakeAdapter replaces the AI
	// formatting step to exclude network round-trip from the timing measurement.
	err := aireport.Run(aireport.RunnerOptions{
		Patterns:  []string{"./..."},
		ModuleDir: modRoot,
		Format:    "text",
		Adapter:   fa,
		Stdout:    &stdout,
		Stderr:    &stderr,
		// AnalyzeFunc is nil — real production pipeline runs.
	})
	if err != nil {
		t.Fatalf("SC-005 analysis pipeline failed: %v", err)
	}
	if len(fa.Calls) != 1 {
		t.Errorf("expected adapter called once, got %d calls", len(fa.Calls))
	}
	t.Log("SC-005: analysis pipeline completed within timeout")
}

// findModuleRootForReport returns the module root directory for use in report tests.
func findModuleRootForReport(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found")
		}
		dir = parent
	}
}

// ---------------------------------------------------------------------------
// --coverprofile flag tests (spec 020)

// TestRunReport_CoverProfile_ValidPath verifies that a valid --coverprofile
// path is threaded from reportParams through to RunnerOptions.CoverProfile
// (FR-001, FR-002). Uses a runnerFunc spy — no subprocess is spawned.
// SC-001 regression: spy.callCount == 1 confirms no double invocation.
func TestRunReport_CoverProfile_ValidPath(t *testing.T) {
	// Write a minimal valid coverage profile so the pre-flight os.Stat passes.
	profilePath := filepath.Join(t.TempDir(), "coverage.out")
	if err := os.WriteFile(profilePath, []byte("mode: set\n"), 0600); err != nil {
		t.Fatalf("writing fixture profile: %v", err)
	}

	var (
		capturedProfile string
		callCount       int
	)
	spy := func(opts aireport.RunnerOptions) error {
		callCount++
		capturedProfile = opts.CoverProfile
		return nil
	}

	var stdout, stderr bytes.Buffer
	err := runReport(reportParams{
		patterns:     []string{"./..."},
		format:       "json",
		coverProfile: profilePath,
		stdout:       &stdout,
		stderr:       &stderr,
		runnerFunc:   spy,
	})
	if err != nil {
		t.Fatalf("runReport: %v", err)
	}
	if capturedProfile != profilePath {
		t.Errorf("opts.CoverProfile = %q, want %q", capturedProfile, profilePath)
	}
	if callCount != 1 {
		t.Errorf("spy called %d times, want 1 (SC-001: no double invocation)", callCount)
	}
}

// TestRunReport_CoverProfile_NonexistentPath verifies that a nonexistent
// --coverprofile path causes runReport to exit non-zero with an error
// that identifies the path (FR-004, SC-003).
func TestRunReport_CoverProfile_NonexistentPath(t *testing.T) {
	profilePath := filepath.Join(t.TempDir(), "nonexistent.out")

	var stdout, stderr bytes.Buffer
	err := runReport(reportParams{
		patterns:     []string{"./..."},
		format:       "json",
		coverProfile: profilePath,
		stdout:       &stdout,
		stderr:       &stderr,
	})
	if err == nil {
		t.Fatal("expected error for nonexistent --coverprofile, got nil")
	}
	if !strings.Contains(err.Error(), profilePath) {
		t.Errorf("error %q does not contain path %q", err.Error(), profilePath)
	}
	if !strings.Contains(err.Error(), "no such file") && !strings.Contains(err.Error(), "not exist") {
		t.Errorf("error %q does not indicate file not found", err.Error())
	}
}

// TestRunReport_CoverProfile_DirectoryPath verifies that a directory path
// supplied as --coverprofile causes runReport to exit non-zero with an error
// that identifies the problem (FR-005, SC-003).
func TestRunReport_CoverProfile_DirectoryPath(t *testing.T) {
	dirPath := t.TempDir()

	var stdout, stderr bytes.Buffer
	err := runReport(reportParams{
		patterns:     []string{"./..."},
		format:       "json",
		coverProfile: dirPath,
		stdout:       &stdout,
		stderr:       &stderr,
	})
	if err == nil {
		t.Fatal("expected error for directory --coverprofile, got nil")
	}
	if !strings.Contains(err.Error(), "directory") {
		t.Errorf("error %q does not contain \"directory\"", err.Error())
	}
}

// TestRunReport_CoverProfile_UnparseableContent verifies that a file with
// invalid coverage profile content results in a CRAP error recorded in the
// JSON payload (FR-006, SC-003). The partial-failure architecture stores CRAP
// errors in payload.Errors.CRAP rather than returning a Go error from runReport.
// Guarded by testing.Short() — runs the real pipeline (quality/classify/docscan steps).
func TestRunReport_CoverProfile_UnparseableContent(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping: runs real analysis pipeline")
	}

	// Write a file that passes pre-flight (exists, is a file) but fails parsing.
	profilePath := filepath.Join(t.TempDir(), "bad.out")
	if err := os.WriteFile(profilePath, []byte("not a coverage profile\n"), 0600); err != nil {
		t.Fatalf("writing bad profile: %v", err)
	}

	var stdout, stderr bytes.Buffer
	// Use --format=json so no AI adapter is required.
	// The real production pipeline runs; CRAP step fails with parse error,
	// which is stored in payload.Errors.CRAP (partial-failure mode).
	err := runReport(reportParams{
		patterns:     []string{"github.com/unbound-force/gaze/v2/internal/config"},
		format:       "json",
		coverProfile: profilePath,
		stdout:       &stdout,
		stderr:       &stderr,
	})
	// Under partial-failure mode, runReport returns nil even when CRAP fails.
	if err != nil {
		t.Logf("runReport returned error (unexpected under partial-failure): %v", err)
	}

	// Unmarshal JSON output and assert the CRAP error references the parse failure.
	var payload aireport.ReportPayload
	if decErr := json.NewDecoder(&stdout).Decode(&payload); decErr != nil {
		t.Fatalf("decoding JSON output: %v", decErr)
	}
	if payload.Errors.CRAP == nil {
		t.Fatal("expected payload.Errors.CRAP to be non-nil for unparseable profile")
	}
	if !strings.Contains(*payload.Errors.CRAP, "parsing coverage profile") {
		t.Errorf("payload.Errors.CRAP = %q, want to contain \"parsing coverage profile\"", *payload.Errors.CRAP)
	}
}

// TestReportCmd_CoverprofileInHelp verifies that --coverprofile appears in
// gaze report --help output with a description mentioning "pre-generated"
// (FR-007, US3 acceptance scenario 1).
func TestReportCmd_CoverprofileInHelp(t *testing.T) {
	cmd := newReportCmd()
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs([]string{"--help"})
	// Execute returns an error for --help but the output is already written.
	_ = cmd.Execute()
	output := buf.String()
	if !strings.Contains(output, "--coverprofile") {
		t.Errorf("help output does not contain \"--coverprofile\":\n%s", output)
	}
	if !strings.Contains(output, "pre-generated") {
		t.Errorf("help output does not contain \"pre-generated\":\n%s", output)
	}
}

// ---------------------------------------------------------------------------
// quality --include-unexported tests (issue #70)
// ---------------------------------------------------------------------------

// TestRunQuality_IncludeUnexported_PackageMain verifies that runQuality
// auto-detects package main and includes unexported functions without
// requiring --include-unexported. Both unexported functions (add, greet)
// should appear in the quality output.
func TestRunQuality_IncludeUnexported_PackageMain(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := runQuality(qualityParams{
		patterns:          []string{"github.com/unbound-force/gaze/v2/internal/quality/testdata/src/mainpkg"},
		format:            "json",
		includeUnexported: false, // NOT set — auto-detect should kick in
		contractualThresh: -1,
		incidentalThresh:  -1,
		stdout:            &stdout,
		stderr:            &stderr,
	})
	if err != nil {
		t.Fatalf("runQuality returned error: %v\nstderr: %s", err, stderr.String())
	}

	output := stdout.String()
	if output == "" {
		t.Fatal("expected non-empty quality output for package main (auto-detect should include unexported functions)")
	}

	// Both unexported functions must appear — verifies auto-detect
	// fired and included unexported functions.
	if !strings.Contains(output, "add") {
		t.Errorf("expected 'add' in quality output (unexported function in mainpkg)")
	}
	if !strings.Contains(output, "greet") {
		t.Errorf("expected 'greet' in quality output (unexported function in mainpkg)")
	}
}

// TestRunQuality_IncludeUnexported_LibraryPackage verifies that a non-main
// library package without --include-unexported only reports exported
// functions. Uses the welltested fixture which has known exported
// functions (Add, Greet) and unexported helpers.
func TestRunQuality_IncludeUnexported_LibraryPackage(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := runQuality(qualityParams{
		patterns:          []string{"github.com/unbound-force/gaze/v2/internal/quality/testdata/src/welltested"},
		format:            "json",
		includeUnexported: false,
		contractualThresh: -1,
		incidentalThresh:  -1,
		stdout:            &stdout,
		stderr:            &stderr,
	})
	if err != nil {
		t.Fatalf("runQuality returned error: %v\nstderr: %s", err, stderr.String())
	}

	output := stdout.String()
	if output == "" {
		t.Fatal("expected non-empty quality output for welltested fixture")
	}

	// Exported functions should appear in the output.
	if !strings.Contains(output, "Add") {
		t.Errorf("expected exported function 'Add' in quality output")
	}
}

// ---------------------------------------------------------------------------
// buildAIMapperFunc tests
// ---------------------------------------------------------------------------

func TestBuildAIMapperFunc_InvalidBackend(t *testing.T) {
	_, err := buildAIMapperFunc("invalid", "")
	if err == nil {
		t.Fatal("expected error for invalid backend name")
	}
	if !strings.Contains(err.Error(), "invalid --ai-mapper value") {
		t.Errorf("unexpected error message: %s", err)
	}
}

func TestBuildAIMapperFunc_ValidBackend(t *testing.T) {
	fn, err := buildAIMapperFunc("claude", "")
	if err != nil {
		t.Fatalf("unexpected error for valid backend: %v", err)
	}
	if fn == nil {
		t.Fatal("expected non-nil AIMapperFunc for valid backend")
	}
}

func TestBuildAIMapperFunc_OllamaRequiresModel(t *testing.T) {
	_, err := buildAIMapperFunc("ollama", "")
	if err == nil {
		t.Fatal("expected error for ollama without model")
	}
	if !strings.Contains(err.Error(), "--ai-mapper-model") {
		t.Errorf("expected error to mention --ai-mapper-model, got: %s", err)
	}
}

func TestBuildAIMapperFunc_OllamaWithModel(t *testing.T) {
	fn, err := buildAIMapperFunc("ollama", "llama3")
	if err != nil {
		t.Fatalf("unexpected error for ollama with model: %v", err)
	}
	if fn == nil {
		t.Fatal("expected non-nil AIMapperFunc for ollama with model")
	}
}

// ---------------------------------------------------------------------------
// --test-short flag wiring tests (fix-hardcoded-short-flag Phase 2)
// ---------------------------------------------------------------------------

// TestCrapCmd_TestShortFlag verifies that the --test-short flag is
// recognized by the crap command and sets Short on the
// GoLineCoverageProvider. Uses cobra flag parsing to exercise the
// full newCrapCmd wiring.
func TestCrapCmd_TestShortFlag(t *testing.T) {
	cmd := newCrapCmd()
	// Verify the flag exists and has the expected default.
	f := cmd.Flags().Lookup("test-short")
	if f == nil {
		t.Fatal("expected --test-short flag on crap command")
	}
	if f.DefValue != "false" {
		t.Errorf("expected default value 'false', got %q", f.DefValue)
	}
	if f.Usage == "" {
		t.Error("expected non-empty usage string for --test-short")
	}
}

func TestCrapCmd_BaselineRootFlag(t *testing.T) {
	// The user-facing migration affordance must be registered on the
	// cobra command (spec: "The gaze crap command MUST accept a
	// --baseline-root <dir> flag") — the runCrap params-struct tests
	// bypass flag registration entirely, so removing the registration
	// or the usage text would otherwise keep the suite green.
	cmd := newCrapCmd()
	f := cmd.Flags().Lookup("baseline-root")
	if f == nil {
		t.Fatal("expected --baseline-root flag on crap command")
	}
	if f.DefValue != "" {
		t.Errorf("expected default value '', got %q", f.DefValue)
	}
	if f.Usage == "" {
		t.Error("expected non-empty usage string for --baseline-root")
	}
	if !strings.Contains(f.Usage, "relocat") {
		t.Errorf("expected usage to describe relocated-checkout reconciliation, got %q", f.Usage)
	}
}

func TestFormatFlagHelp_AdvertisesHTMLForCrapAndQuality(t *testing.T) {
	crapFlag := newCrapCmd().Flags().Lookup("format")
	if crapFlag == nil {
		t.Fatal("expected --format flag on crap command")
	}
	if crapFlag.Usage != "output format: text, json, or html" {
		t.Errorf("unexpected crap --format help: %q", crapFlag.Usage)
	}

	qualityFlag := newQualityCmd().Flags().Lookup("format")
	if qualityFlag == nil {
		t.Fatal("expected --format flag on quality command")
	}
	if qualityFlag.Usage != "output format: text, json, or html" {
		t.Errorf("unexpected quality --format help: %q", qualityFlag.Usage)
	}
}

// TestRunCrap_TestShortThreadsToAnalyze verifies that when
// crapParams.opts.LineCoverageProvider is a *GoLineCoverageProvider
// with Short=true, the value reaches the analyzeFunc unchanged.
func TestRunCrap_TestShortThreadsToAnalyze(t *testing.T) {
	var capturedOpts crap.Options
	lineProv := goprovider.NewLineCoverageProvider(&bytes.Buffer{})
	lineProv.Short = true

	opts := crap.DefaultOptions()
	opts.LineCoverageProvider = lineProv

	var stdout, stderr bytes.Buffer
	err := runCrap(crapParams{
		patterns:  []string{"./..."},
		format:    "text",
		opts:      opts,
		moduleDir: ".",
		stdout:    &stdout,
		stderr:    &stderr,
		analyzeFunc: func(_ []string, _ string, o crap.Options) (*crap.Report, error) {
			capturedOpts = o
			return &crap.Report{
				Scores: []crap.Score{{Function: "Foo", Complexity: 1, LineCoverage: 100, CRAP: 1}},
			}, nil
		},
	})
	if err != nil {
		t.Fatalf("runCrap returned error: %v", err)
	}

	prov, ok := capturedOpts.LineCoverageProvider.(*goprovider.GoLineCoverageProvider)
	if !ok {
		t.Fatalf("expected *GoLineCoverageProvider, got %T", capturedOpts.LineCoverageProvider)
	}
	if !prov.Short {
		t.Error("expected GoLineCoverageProvider.Short=true to thread through to analyzeFunc")
	}
}

// TestRunSelfCheck_TestShortThreadsToProvider verifies that when
// selfCheckParams.testShort is true, the GoLineCoverageProvider
// constructed in runSelfCheck has Short=true. Uses the runCrapFunc
// injection to capture the constructed crapParams.
func TestRunSelfCheck_TestShortThreadsToProvider(t *testing.T) {
	var capturedOpts crap.Options
	var stdout, stderr bytes.Buffer
	err := runSelfCheck(selfCheckParams{
		format:    "text",
		testShort: true,
		stdout:    &stdout,
		stderr:    &stderr,
		moduleRootFunc: func() (string, error) {
			return "/fake/module/root", nil
		},
		runCrapFunc: func(p crapParams) error {
			capturedOpts = p.opts
			return nil
		},
	})
	if err != nil {
		t.Fatalf("runSelfCheck returned error: %v", err)
	}

	// The LineCoverageProvider should be a *GoLineCoverageProvider
	// with Short=true.
	prov, ok := capturedOpts.LineCoverageProvider.(*goprovider.GoLineCoverageProvider)
	if !ok {
		t.Fatalf("expected *GoLineCoverageProvider, got %T", capturedOpts.LineCoverageProvider)
	}
	if !prov.Short {
		t.Error("expected GoLineCoverageProvider.Short=true when testShort=true")
	}
}

// TestRunSelfCheck_TestShortFalseWhenExplicit verifies that when
// selfCheckParams.testShort is explicitly false, the
// GoLineCoverageProvider has Short=false.
func TestRunSelfCheck_TestShortFalseWhenExplicit(t *testing.T) {
	var capturedOpts crap.Options
	var stdout, stderr bytes.Buffer
	err := runSelfCheck(selfCheckParams{
		format: "text",
		// testShort not set — defaults to false
		stdout: &stdout,
		stderr: &stderr,
		moduleRootFunc: func() (string, error) {
			return "/fake/module/root", nil
		},
		runCrapFunc: func(p crapParams) error {
			capturedOpts = p.opts
			return nil
		},
	})
	if err != nil {
		t.Fatalf("runSelfCheck returned error: %v", err)
	}

	prov, ok := capturedOpts.LineCoverageProvider.(*goprovider.GoLineCoverageProvider)
	if !ok {
		t.Fatalf("expected *GoLineCoverageProvider, got %T", capturedOpts.LineCoverageProvider)
	}
	if prov.Short {
		t.Error("expected GoLineCoverageProvider.Short=false when testShort not set")
	}
}

// TestSelfCheckCmd_TestShortFlag verifies that the --test-short flag
// is recognized by the self-check command.
func TestSelfCheckCmd_TestShortFlag(t *testing.T) {
	cmd := newSelfCheckCmd()
	f := cmd.Flags().Lookup("test-short")
	if f == nil {
		t.Fatal("expected --test-short flag on self-check command")
	}
	if f.DefValue != "true" {
		t.Errorf("expected default value 'true' for self-check, got %q", f.DefValue)
	}
}

// TestRunReport_TestShortThreadsToRunnerOptions verifies that
// reportParams.testShort threads to RunnerOptions.TestShort when
// runReport calls the runner function.
func TestRunReport_TestShortThreadsToRunnerOptions(t *testing.T) {
	var capturedTestShort bool
	err := runReport(reportParams{
		patterns:  []string{"./..."},
		format:    "json",
		testShort: true,
		stdout:    &bytes.Buffer{},
		stderr:    &bytes.Buffer{},
		runnerFunc: func(opts aireport.RunnerOptions) error {
			capturedTestShort = opts.TestShort
			return nil
		},
	})
	if err != nil {
		t.Fatalf("runReport returned error: %v", err)
	}
	if !capturedTestShort {
		t.Error("expected RunnerOptions.TestShort=true when reportParams.testShort=true")
	}
}

// TestReportCmd_TestShortFlag verifies that the --test-short flag
// is recognized by the report command.
func TestReportCmd_TestShortFlag(t *testing.T) {
	cmd := newReportCmd()
	f := cmd.Flags().Lookup("test-short")
	if f == nil {
		t.Fatal("expected --test-short flag on report command")
	}
	if f.DefValue != "false" {
		t.Errorf("expected default value 'false', got %q", f.DefValue)
	}
}

// ---------------------------------------------------------------------------
// autoDetectMainPkg tests
// ---------------------------------------------------------------------------

func TestAutoDetectMainPkg_MainPackage(t *testing.T) {
	// "." resolves to cmd/gaze (package main) when tests run from this directory.
	dir, dirErr := os.Getwd()
	if dirErr != nil {
		t.Fatalf("getting working directory: %v", dirErr)
	}
	enabled := false
	autoDetectMainPkg(dir, ".", &enabled)
	if !enabled {
		t.Error("autoDetectMainPkg did not enable includeUnexported for main package")
	}
}

func TestAutoDetectMainPkg_LibraryPackage(t *testing.T) {
	// A library package path — should leave includeUnexported unchanged.
	dir, dirErr := os.Getwd()
	if dirErr != nil {
		t.Fatalf("getting working directory: %v", dirErr)
	}
	enabled := false
	autoDetectMainPkg(dir, "github.com/unbound-force/gaze/v2/internal/cliutil", &enabled)
	if enabled {
		t.Error("autoDetectMainPkg incorrectly enabled includeUnexported for library package")
	}
}

func TestAutoDetectMainPkg_AlreadyEnabled(t *testing.T) {
	// When includeUnexported is already true, autoDetectMainPkg is a no-op.
	dir, dirErr := os.Getwd()
	if dirErr != nil {
		t.Fatalf("getting working directory: %v", dirErr)
	}
	enabled := true
	autoDetectMainPkg(dir, ".", &enabled)
	if !enabled {
		t.Error("autoDetectMainPkg unexpectedly disabled includeUnexported")
	}
}

// ---------------------------------------------------------------------------
// runAnalyze --format=html CLI integration tests (task 2.3)
// ---------------------------------------------------------------------------

// TestRunAnalyze_HTMLFormat_CompleteReport verifies that runAnalyze with
// format=html emits a complete HTML document for an existing lightweight
// fixture. This covers the spec scenario "User selects HTML output" at
// the CLI integration layer.
func TestRunAnalyze_HTMLFormat_CompleteReport(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := runAnalyze(analyzeParams{
		patterns: []string{"github.com/unbound-force/gaze/v2/internal/analysis/testdata/src/returns"},
		format:   "html",
		stdout:   &stdout,
		stderr:   &stderr,
	})
	if err != nil {
		t.Fatalf("runAnalyze --format=html returned error: %v", err)
	}

	out := stdout.String()

	// Must be a complete HTML document with doctype and root element.
	if !strings.Contains(out, "<!DOCTYPE html>") {
		t.Error("expected <!DOCTYPE html> in HTML output")
	}
	if !strings.Contains(out, "<html") {
		t.Error("expected <html element in HTML output")
	}
	if !strings.Contains(out, "</html>") {
		t.Error("expected closing </html> tag in HTML output")
	}

	// Must contain the analyzed function from the returns fixture.
	if !strings.Contains(out, "SingleReturn") {
		t.Errorf("expected 'SingleReturn' function in HTML output, got:\n%s", out)
	}

	// Must contain side effect type from the returns fixture.
	if !strings.Contains(out, "ReturnValue") {
		t.Errorf("expected 'ReturnValue' effect type in HTML output, got:\n%s", out)
	}

	// Must contain a version identifier (defaults to the build-time version
	// or "dev" when unset).
	if !strings.Contains(out, "Gaze") {
		t.Error("expected 'Gaze' version identifier in HTML output")
	}

	// Must use native collapsible sections (spec: Native Collapsible Navigation).
	if !strings.Contains(out, "<details") {
		t.Error("expected <details> element for collapsible sections in HTML output")
	}
	if !strings.Contains(out, "<summary") {
		t.Error("expected <summary> element for collapsible sections in HTML output")
	}

	// Must be self-contained: no external resource references (spec: Self-Contained Output).
	if strings.Contains(out, "<script src") {
		t.Error("HTML output must not contain external <script src> elements")
	}
	if strings.Contains(out, "<link rel=\"stylesheet\"") {
		t.Error("HTML output must not contain external <link rel=\"stylesheet\"> elements")
	}
}

// TestRunAnalyze_HTMLFormat_WithClassify verifies that the HTML path works
// when --classify is also set, ensuring the format dispatch does not
// interfere with classification.
func TestRunAnalyze_HTMLFormat_WithClassify(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := runAnalyze(analyzeParams{
		patterns: []string{"github.com/unbound-force/gaze/v2/internal/analysis/testdata/src/returns"},
		format:   "html",
		classify: true,
		stdout:   &stdout,
		stderr:   &stderr,
	})
	if err != nil {
		t.Fatalf("runAnalyze --format=html --classify returned error: %v", err)
	}

	out := stdout.String()
	if !strings.Contains(out, "<!DOCTYPE html>") {
		t.Error("expected complete HTML document with --classify")
	}
	if !strings.Contains(out, "SingleReturn") {
		t.Errorf("expected 'SingleReturn' in classified HTML output")
	}
}

// TestRunAnalyze_HTMLFormat_FunctionFilter verifies that the --function
// filter works correctly with HTML output.
func TestRunAnalyze_HTMLFormat_FunctionFilter(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := runAnalyze(analyzeParams{
		patterns: []string{"github.com/unbound-force/gaze/v2/internal/analysis/testdata/src/returns"},
		format:   "html",
		function: "SingleReturn",
		stdout:   &stdout,
		stderr:   &stderr,
	})
	if err != nil {
		t.Fatalf("runAnalyze --format=html --function=SingleReturn returned error: %v", err)
	}

	out := stdout.String()
	if !strings.Contains(out, "SingleReturn") {
		t.Errorf("expected 'SingleReturn' in filtered HTML output")
	}
	if !strings.Contains(out, "</html>") {
		t.Error("expected complete HTML document with --function filter")
	}
}

// TestRunAnalyze_HTMLFormat_Deterministic verifies that identical inputs
// produce byte-identical HTML output across two independent calls
// (spec: Deterministic Rendering).
func TestRunAnalyze_HTMLFormat_Deterministic(t *testing.T) {
	run := func() string {
		var stdout, stderr bytes.Buffer
		err := runAnalyze(analyzeParams{
			patterns: []string{"github.com/unbound-force/gaze/v2/internal/analysis/testdata/src/returns"},
			format:   "html",
			stdout:   &stdout,
			stderr:   &stderr,
		})
		if err != nil {
			t.Fatalf("runAnalyze --format=html returned error: %v", err)
		}
		return stdout.String()
	}

	first := run()
	second := run()
	if first != second {
		t.Errorf("HTML output is not deterministic: first call produced %d bytes, second produced %d bytes",
			len(first), len(second))
	}
}

func TestRunQuality_HTMLFormat(t *testing.T) {
	var stdout bytes.Buffer
	err := runQuality(qualityParams{
		patterns: []string{"github.com/unbound-force/gaze/v2/internal/quality/testdata/src/welltested"},
		format:   "html",
		stdout:   &stdout,
		stderr:   &bytes.Buffer{},
	})
	if err != nil {
		t.Fatalf("runQuality html: %v", err)
	}
	out := stdout.String()
	if !strings.Contains(out, "<title>Gaze Quality Report</title>") || !strings.Contains(out, "Test Results") {
		t.Fatalf("expected quality HTML report, got: %s", out)
	}
	if strings.Contains(out, "Tests analyzed:") {
		t.Error("HTML request fell through to the text writer")
	}
}

func TestRunCrap_HTMLFormat(t *testing.T) {
	var stdout bytes.Buffer
	err := runCrap(crapParams{
		patterns:    []string{"./..."},
		format:      "html",
		opts:        crap.DefaultOptions(),
		moduleDir:   ".",
		stdout:      &stdout,
		stderr:      &bytes.Buffer{},
		analyzeFunc: stubAnalyze,
	})
	if err != nil {
		t.Fatalf("runCrap html: %v", err)
	}
	out := stdout.String()
	if !strings.Contains(out, "<title>Gaze CRAP Report</title>") || !strings.Contains(out, "Foo") {
		t.Fatalf("expected CRAP HTML report, got: %s", out)
	}
	if strings.Contains(out, "CRAP Analysis") {
		t.Error("HTML request fell through to the text writer")
	}
}

// fakeDiffer implements diff.Differ for tests, returning canned diff output.
type fakeDiffer struct {
	output string
	err    error
}

func (f *fakeDiffer) Diff(ref string) (string, error) {
	return f.output, f.err
}

// TestWriteChangeGateText_NoChangedFunctions verifies the zero-changed
// branch prints the "No changed functions detected." message.
func TestWriteChangeGateText_NoChangedFunctions(t *testing.T) {
	var buf bytes.Buffer
	writeChangeGateText(&buf, &crap.ChangeGateResult{Summary: crap.ChangedFunctionsSummary{}})
	out := buf.String()
	if !strings.Contains(out, "No changed functions detected.") {
		t.Errorf("output = %q, want it to contain %q", out, "No changed functions detected.")
	}
}

// TestWriteChangeGateText_PassAndFail verifies the populated branch prints
// the FAIL status and marks failing functions with "* ".
func TestWriteChangeGateText_PassAndFail(t *testing.T) {
	cgr := &crap.ChangeGateResult{
		Passed:  false,
		Summary: crap.ChangedFunctionsSummary{Total: 2, Passed: 1, Failed: 1},
		ChangedFunctions: []crap.ChangedFunction{
			{Score: crap.Score{Function: "Good", CRAP: 5}, Passed: true},
			{Score: crap.Score{Function: "Bad", CRAP: 25}, Passed: false},
		},
	}
	var buf bytes.Buffer
	writeChangeGateText(&buf, cgr)
	out := buf.String()
	if !strings.Contains(out, "FAIL") {
		t.Errorf("output = %q, want it to contain FAIL", out)
	}
	if !strings.Contains(out, "* ") {
		t.Errorf("output = %q, want failing-function marker '* '", out)
	}
}

// TestRunCrapWithExternalAnalyzer_RejectsGateOnChange verifies the
// --gate-on-change + --analyzer flag combination is rejected.
func TestRunCrapWithExternalAnalyzer_RejectsGateOnChange(t *testing.T) {
	err := runCrapWithExternalAnalyzer(crapParams{
		analyzerFlag: "snake-eyes",
		gateOnChange: "origin/main",
	})
	if err == nil {
		t.Fatal("expected error for --gate-on-change with --analyzer")
	}
	if !strings.Contains(err.Error(), "--gate-on-change is not supported") {
		t.Errorf("error = %q, want it to mention --gate-on-change unsupported", err.Error())
	}
}

// TestRunCrap_GateOnChange_Fail verifies the change gate exits with an
// error when a changed function exceeds the CRAP threshold.
func TestRunCrap_GateOnChange_Fail(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := runCrap(crapParams{
		patterns:     []string{"./..."},
		format:       "text",
		opts:         crap.DefaultOptions(),
		moduleDir:    t.TempDir(),
		gateOnChange: "HEAD",
		stdout:       &stdout,
		stderr:       &stderr,
		analyzeFunc: func(_ []string, _ string, _ crap.Options) (*crap.Report, error) {
			return &crap.Report{
				Scores:  []crap.Score{{Function: "Foo", File: "pkg/foo.go", Line: 10, EndLine: 25, CRAP: 25}},
				Summary: crap.Summary{CRAPThreshold: 15, TotalFunctions: 1},
			}, nil
		},
		differ: &fakeDiffer{output: "diff --git a/pkg/foo.go b/pkg/foo.go\n--- a/pkg/foo.go\n+++ b/pkg/foo.go\n@@ -10,6 +10,6 @@ func Foo() {\n"},
	})
	if err == nil {
		t.Fatal("expected error when changed function exceeds CRAP threshold")
	}
	if !strings.Contains(err.Error(), "change gate failed") {
		t.Errorf("expected 'change gate failed' in error, got: %s", err)
	}
}

// TestRunCrap_GateOnChange_Pass verifies the change gate does not error
// when the changed function is below the CRAP threshold.
func TestRunCrap_GateOnChange_Pass(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := runCrap(crapParams{
		patterns:     []string{"./..."},
		format:       "text",
		opts:         crap.DefaultOptions(),
		moduleDir:    t.TempDir(),
		gateOnChange: "HEAD",
		stdout:       &stdout,
		stderr:       &stderr,
		analyzeFunc: func(_ []string, _ string, _ crap.Options) (*crap.Report, error) {
			return &crap.Report{
				Scores:  []crap.Score{{Function: "Foo", File: "pkg/foo.go", Line: 10, EndLine: 25, CRAP: 5}},
				Summary: crap.Summary{CRAPThreshold: 15, TotalFunctions: 1},
			}, nil
		},
		differ: &fakeDiffer{output: "diff --git a/pkg/foo.go b/pkg/foo.go\n--- a/pkg/foo.go\n+++ b/pkg/foo.go\n@@ -10,6 +10,6 @@ func Foo() {\n"},
	})
	if err != nil {
		t.Fatalf("expected nil error when changed function passes gate, got: %v", err)
	}
}

// ---------------------------------------------------------------------------
// report command: sections, markdown format, and assessment
// ---------------------------------------------------------------------------

// loadReportFixture decodes a golden report payload fixture, including the
// top-level summary block that ReportPayload itself keeps out of its JSON.
func loadReportFixture(t *testing.T, name string) *aireport.ReportPayload {
	t.Helper()

	data, err := os.ReadFile(aireportGoldenPath(name))
	if err != nil {
		t.Fatalf("reading fixture %s: %v", name, err)
	}

	var payload aireport.ReportPayload
	if err := json.Unmarshal(data, &payload); err != nil {
		t.Fatalf("decoding fixture %s: %v", name, err)
	}

	var fixture struct {
		Summary reportFixtureSummary `json:"summary"`
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatalf("decoding fixture summary %s: %v", name, err)
	}

	payload.Summary = aireport.ReportSummary(fixture.Summary)

	return &payload
}

// reportFixtureSummary mirrors the fixture's top-level summary block, which
// ReportPayload keeps out of its own JSON. The conversion to
// aireport.ReportSummary is a compile-time drift guard: adding, removing,
// retyping, or reordering a field on either side breaks the build.
type reportFixtureSummary struct {
	TotalFunctions      int                           `json:"total_functions"`
	CRAPload            *int                          `json:"crapload"`
	GazeCRAPload        *int                          `json:"gaze_crapload"`
	AvgContractCoverage *int                          `json:"avg_contract_coverage"`
	SSADegraded         bool                          `json:"ssa_degraded"`
	SSADegradedPackages []string                      `json:"ssa_degraded_packages"`
	SSADegradedDetails  []taxonomy.SSADegradedPackage `json:"ssa_degraded_details"`
	SSAAllDegraded      bool                          `json:"ssa_all_degraded"`
	Contractual         int                           `json:"contractual"`
	Ambiguous           int                           `json:"ambiguous"`
	Incidental          int                           `json:"incidental"`
	SkippedTests        int                           `json:"skipped_tests"`
	SkippedTestNames    []string                      `json:"skipped_test_names"`
}

var _ = aireport.ReportSummary(reportFixtureSummary{})

// reportGoldenMetadata pins the header values the goldens record.
func reportGoldenMetadata() aireport.ReportMetadata {
	return aireport.ReportMetadata{
		ModulePath:  "github.com/example/project",
		Branch:      "main",
		GazeVersion: "v2.4.0",
		Date:        "2026-11-01",
	}
}

// runGoldenReport runs the report command against a fixture and returns
// what it wrote to stdout.
func runGoldenReport(t *testing.T, payload *aireport.ReportPayload, format string, sections []string) string {
	t.Helper()

	metadata := reportGoldenMetadata()
	var stdout, stderr bytes.Buffer

	err := runReport(reportParams{
		patterns: []string{"./..."},
		format:   format,
		sections: sections,
		metadata: &metadata,
		analyzeFunc: func([]string, string) (*aireport.ReportPayload, error) {
			return payload, nil
		},
		stdout: &stdout,
		stderr: &stderr,
	})
	if err != nil {
		t.Fatalf("runReport(%s): %v (stderr: %s)", format, err, stderr.String())
	}

	return stdout.String()
}

// TestNewReportCmd_FlagsRegistered verifies the report command exposes the
// section selector and advertises the deterministic markdown format.
func TestNewReportCmd_FlagsRegistered(t *testing.T) {
	cmd := newReportCmd()

	sections := cmd.Flags().Lookup("sections")
	if sections == nil {
		t.Fatal("--sections flag is not registered")
	}

	got, err := cmd.Flags().GetStringSlice("sections")
	if err != nil {
		t.Fatalf("reading --sections: %v", err)
	}
	want := []string{"crap", "quality", "classification", "health"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("--sections default = %v, want %v", got, want)
	}
	if !strings.Contains(sections.Usage, "report sections") {
		t.Errorf("--sections usage = %q, want it to mention report sections", sections.Usage)
	}

	format := cmd.Flags().Lookup("format")
	if format == nil {
		t.Fatal("--format flag is not registered")
	}
	if !strings.Contains(format.Usage, "markdown") {
		t.Errorf("--format usage = %q, want it to mention markdown", format.Usage)
	}
}

// TestValidateReportParams_FormatMarkdown verifies markdown needs no AI
// adapter, unknown formats are rejected, and sections gate thresholds.
func TestValidateReportParams_FormatMarkdown(t *testing.T) {
	if _, err := validateReportParams(reportParams{format: "markdown"}); err != nil {
		t.Fatalf("markdown without --ai: %v", err)
	}

	_, err := validateReportParams(reportParams{format: "yaml"})
	wantFormat := `invalid format "yaml": must be 'text', 'json', 'html', or 'markdown'`
	if err == nil || err.Error() != wantFormat {
		t.Fatalf("unknown format error = %v, want %q", err, wantFormat)
	}

	threshold := 8
	_, err = validateReportParams(reportParams{
		format:              "json",
		sections:            []string{"crap"},
		minContractCoverage: &threshold,
	})
	wantSections := "--min-contract-coverage requires the quality analysis, which --sections=crap does not run"
	if err == nil || err.Error() != wantSections {
		t.Fatalf("threshold without its section error = %v, want %q", err, wantSections)
	}
}

// TestRunReport_Golden verifies the CLI renders byte-identical reports to
// the renderer goldens for the full, crap-only, quality-only, and partial
// payloads (SC-003).
func TestRunReport_Golden(t *testing.T) {
	t.Setenv("GITHUB_STEP_SUMMARY", "")

	cases := []struct {
		name     string
		fixture  string
		sections []string
		want     string
	}{
		{name: "all sections", fixture: "payload-full.json", want: "report-full.md"},
		{name: "crap only", fixture: "payload-full.json", sections: []string{"crap"}, want: "report-crap.md"},
		{name: "quality only", fixture: "payload-full.json", sections: []string{"quality"}, want: "report-quality.md"},
		{name: "partial payload", fixture: "payload-partial.json", want: "report-partial.md"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			payload := loadReportFixture(t, tc.fixture)
			got := runGoldenReport(t, payload, "markdown", tc.sections)

			want, err := os.ReadFile(aireportGoldenPath(tc.want))
			if err != nil {
				t.Fatalf("reading golden %s: %v", tc.want, err)
			}

			if got != string(want) {
				t.Errorf("report differs from %s:\n%s", tc.want, reportGoldenDiff(string(want), got))
			}
		})
	}

	aiCases := []struct {
		name     string
		stream   string
		want     string
		wantRule string
	}{
		{name: "valid AI answer", stream: "answer_only.jsonl", want: "report-full-ai.md"},
		{name: "rejected AI answer", stream: "summary_too_long.jsonl", want: "report-full-rejected.md", wantRule: "summary_length"},
	}

	for _, tc := range aiCases {
		t.Run(tc.name, func(t *testing.T) {
			payload := loadReportFixture(t, "payload-full.json")
			got, err := runGoldenAIReport(t, payload, tc.stream)

			if tc.wantRule == "" {
				if err != nil {
					t.Fatalf("runReport(--ai=opencode): %v", err)
				}
			} else {
				if err == nil {
					t.Fatal("expected the rejected answer to fail the command")
				}
				if !strings.Contains(err.Error(), tc.wantRule) {
					t.Errorf("error does not name rule %s: %v", tc.wantRule, err)
				}
			}

			want, readErr := os.ReadFile(aireportGoldenPath(tc.want))
			if readErr != nil {
				t.Fatalf("reading golden %s: %v", tc.want, readErr)
			}

			if got != string(want) {
				t.Errorf("report differs from %s:\n%s", tc.want, reportGoldenDiff(string(want), got))
			}
		})
	}
}

// runGoldenAIReport runs the report command in text mode through the real
// OpenCode adapter, replaying a recorded event stream from the fake binary.
func runGoldenAIReport(t *testing.T, payload *aireport.ReportPayload, stream string) (string, error) {
	t.Helper()

	root := findModuleRootForReport(t)
	bin := buildFakeOpenCodeForReport(t)
	t.Setenv("PATH", filepath.Dir(bin)+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_OPENCODE_STREAM", filepath.Join(root, "internal", "aireport", "testdata", "opencode_streams", stream))
	t.Setenv("GITHUB_STEP_SUMMARY", "")

	metadata := reportGoldenMetadata()
	var stdout, stderr bytes.Buffer

	err := runReport(reportParams{
		patterns:    []string{"./..."},
		format:      "text",
		adapterName: "opencode",
		metadata:    &metadata,
		analyzeFunc: func([]string, string) (*aireport.ReportPayload, error) {
			return payload, nil
		},
		stdout: &stdout,
		stderr: &stderr,
	})

	return stdout.String(), err
}

// reportGoldenDiff reports the first line where two reports differ.
func reportGoldenDiff(want, got string) string {
	wantLines := strings.Split(want, "\n")
	gotLines := strings.Split(got, "\n")

	for i := 0; i < len(wantLines) && i < len(gotLines); i++ {
		if wantLines[i] != gotLines[i] {
			return fmt.Sprintf("line %d:\n  want %q\n  got  %q", i+1, wantLines[i], gotLines[i])
		}
	}

	return fmt.Sprintf("want %d lines, got %d", len(wantLines), len(gotLines))
}

// TestRunReport_AssessmentRoundTrip verifies the JSON assessment and the
// rendered scorecard and recommendations carry identical content (SC-005).
func TestRunReport_AssessmentRoundTrip(t *testing.T) {
	t.Setenv("GITHUB_STEP_SUMMARY", "")

	payload := loadReportFixture(t, "payload-full.json")

	var decoded aireport.ReportPayload
	if err := json.Unmarshal([]byte(runGoldenReport(t, payload, "json", nil)), &decoded); err != nil {
		t.Fatalf("decoding JSON report: %v", err)
	}
	if decoded.Assessment == nil {
		t.Fatal("JSON payload has no assessment")
	}
	assessment := *decoded.Assessment

	report := runGoldenReport(t, payload, "markdown", nil)

	rows := parseScorecardRows(t, report)
	if len(rows) != len(assessment.Scorecard) {
		t.Fatalf("scorecard rows = %d, want %d", len(rows), len(assessment.Scorecard))
	}
	for i := range assessment.Scorecard {
		row := &assessment.Scorecard[i]
		wantGrade := "⚪ N/A"
		if row.Grade != nil {
			wantGrade = row.Marker + " " + string(*row.Grade)
		}
		if rows[i][0] != row.Label {
			t.Errorf("row %d dimension = %q, want %q", i+1, rows[i][0], row.Label)
		}
		if rows[i][1] != wantGrade {
			t.Errorf("row %d grade = %q, want %q", i+1, rows[i][1], wantGrade)
		}
		if rows[i][2] != row.Detail {
			t.Errorf("row %d details = %q, want %q", i+1, rows[i][2], row.Detail)
		}
	}

	lines := parseRecommendationLines(t, report)
	if len(lines) != len(assessment.Recommendations) {
		t.Fatalf("recommendation lines = %d, want %d", len(lines), len(assessment.Recommendations))
	}
	for i := range assessment.Recommendations {
		rec := &assessment.Recommendations[i]
		want := fmt.Sprintf("%d. %s %s", i+1, rec.Marker, rec.Text)
		if lines[i] != want {
			t.Errorf("recommendation %d = %q, want %q", i+1, lines[i], want)
		}
	}
}

// parseScorecardRows extracts the scorecard table rows from a report.
func parseScorecardRows(t *testing.T, report string) [][3]string {
	t.Helper()

	lines := strings.Split(report, "\n")
	start := indexOfReportLine(lines, "### Summary Scorecard")
	if start < 0 {
		t.Fatal("scorecard heading not found")
	}

	var rows [][3]string
	for _, line := range lines[start+1:] {
		cells, ok := scorecardCells(line)
		if !ok {
			if len(rows) > 0 {
				break
			}
			continue
		}
		rows = append(rows, cells)
	}

	return rows
}

// scorecardCells splits a scorecard table row, reporting false for
// headings, separators, and non-table lines.
func scorecardCells(line string) ([3]string, bool) {
	var cells [3]string
	if !strings.HasPrefix(line, "|") {
		return cells, false
	}

	parts := strings.Split(strings.Trim(line, "|"), "|")
	if len(parts) != 3 {
		return cells, false
	}
	for i := range parts {
		cells[i] = strings.TrimSpace(parts[i])
	}
	if cells[0] == "Dimension" || strings.HasPrefix(cells[0], "---") {
		return cells, false
	}

	return cells, true
}

// parseRecommendationLines extracts the numbered recommendation lines.
func parseRecommendationLines(t *testing.T, report string) []string {
	t.Helper()

	lines := strings.Split(report, "\n")
	start := indexOfReportLine(lines, "### Recommendations")
	if start < 0 {
		t.Fatal("recommendations heading not found")
	}

	var out []string
	for _, line := range lines[start+1:] {
		if line == "" {
			if len(out) > 0 {
				break
			}
			continue
		}
		out = append(out, line)
	}

	return out
}

// indexOfReportLine returns the index of an exact line, or -1.
func indexOfReportLine(lines []string, want string) int {
	for i, line := range lines {
		if line == want {
			return i
		}
	}
	return -1
}

// buildFakeOpenCodeForReport builds the fake opencode binary used by the
// report replay tests and returns its path.
func buildFakeOpenCodeForReport(t *testing.T) string {
	t.Helper()

	bin := filepath.Join(t.TempDir(), "opencode")
	cmd := exec.Command("go", "build", "-o", bin, "./internal/aireport/testdata/fake_opencode")
	cmd.Dir = findModuleRootForReport(t)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("building fake opencode: %v\n%s", err, out)
	}

	return bin
}

// TestRunReport_IncidentReplay_ExitsNonZero is the CLI-level incident
// regression (FR-036, SC-001): a narrated stream must fail the command with
// rule not_json while the deterministic report still reaches stdout.
//
// No testing.Short() guard: this is the required incident regression gate, so
// it must run in the standard short suite even though it builds and starts the
// fake opencode binary.
func TestRunReport_IncidentReplay_ExitsNonZero(t *testing.T) {
	root := findModuleRootForReport(t)
	bin := buildFakeOpenCodeForReport(t)
	t.Setenv("PATH", filepath.Dir(bin)+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_OPENCODE_STREAM", filepath.Join(root, "internal", "aireport", "testdata", "opencode_streams", "incident.jsonl"))
	t.Setenv("GITHUB_STEP_SUMMARY", "")

	payload := loadReportFixture(t, "payload-full.json")
	metadata := reportGoldenMetadata()

	var stdout, stderr bytes.Buffer
	err := runReport(reportParams{
		patterns:    []string{"./..."},
		format:      "text",
		adapterName: "opencode",
		analyzeFunc: func([]string, string) (*aireport.ReportPayload, error) { return payload, nil },
		metadata:    &metadata,
		stdout:      &stdout,
		stderr:      &stderr,
	})
	if err == nil {
		t.Fatal("expected a non-nil error for the incident replay")
	}
	if !strings.Contains(err.Error(), "not_json") {
		t.Errorf("error does not name rule not_json: %v", err)
	}
	if !strings.Contains(stdout.String(), "## 📊 CRAP Summary") {
		t.Errorf("stdout missing the deterministic CRAP section, got: %q", stdout.String())
	}
	if !strings.Contains(stdout.String(), "> ⚠️ AI narrative rejected:") {
		t.Errorf("stdout missing the rejection callout")
	}
}

// reportIntPtr returns a pointer to v for report option structs.
func reportIntPtr(v int) *int { return &v }

// TestRunReport_SectionsForwarded verifies that --sections reaches the runner
// and the payload metadata (FR-038).
func TestRunReport_SectionsForwarded(t *testing.T) {
	var gotOpts aireport.RunnerOptions
	var stdout, stderr bytes.Buffer
	payload := loadReportFixture(t, "payload-full.json")

	err := runReport(reportParams{
		patterns:    []string{"./..."},
		format:      "json",
		sections:    []string{"crap", "quality"},
		analyzeFunc: func([]string, string) (*aireport.ReportPayload, error) { return payload, nil },
		stdout:      &stdout,
		stderr:      &stderr,
		runnerFunc: func(opts aireport.RunnerOptions) error {
			gotOpts = opts
			return nil
		},
	})
	if err != nil {
		t.Fatalf("runReport: %v", err)
	}

	want := []aireport.Section{aireport.SectionCRAP, aireport.SectionQuality}
	if got := gotOpts.Sections.List(); len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("RunnerOptions.Sections = %v, want %v", got, want)
	}
	if got := gotOpts.Metadata.Sections; len(got) != 0 {
		t.Errorf("expected metadata sections unset before the runner applies them, got %v", got)
	}
}

// TestRunReport_SectionsInvalidRejectedBeforeAnalysis verifies section parsing
// failures stop the command before any analysis runs.
func TestRunReport_SectionsInvalidRejectedBeforeAnalysis(t *testing.T) {
	cases := []struct {
		name     string
		sections []string
		want     string
	}{
		{
			name:     "unknown section",
			sections: []string{"bogus"},
			want:     `invalid --sections value "bogus": valid sections are crap, quality, classification, health`,
		},
		{
			name:     "empty value",
			sections: []string{""},
			want:     `invalid --sections value "": valid sections are crap, quality, classification, health`,
		},
		{
			name:     "empty element",
			sections: []string{"crap,,quality"},
			want:     `invalid --sections value "": valid sections are crap, quality, classification, health`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			analyzed := false
			var stdout, stderr bytes.Buffer
			err := runReport(reportParams{
				patterns: []string{"./..."},
				format:   "json",
				sections: tc.sections,
				analyzeFunc: func([]string, string) (*aireport.ReportPayload, error) {
					analyzed = true
					return &aireport.ReportPayload{}, nil
				},
				stdout: &stdout,
				stderr: &stderr,
			})
			if err == nil {
				t.Fatal("expected an error")
			}
			if err.Error() != tc.want {
				t.Errorf("error = %q, want %q", err.Error(), tc.want)
			}
			if analyzed {
				t.Error("analysis ran despite an invalid --sections value")
			}
		})
	}
}

// TestRunReport_IncompatibleThresholdRejected verifies FR-028: a threshold that
// needs an unselected analysis is rejected before analysis runs.
func TestRunReport_IncompatibleThresholdRejected(t *testing.T) {
	analyzed := false
	var stdout, stderr bytes.Buffer
	err := runReport(reportParams{
		patterns:            []string{"./..."},
		format:              "markdown",
		sections:            []string{"crap"},
		minContractCoverage: reportIntPtr(50),
		analyzeFunc: func([]string, string) (*aireport.ReportPayload, error) {
			analyzed = true
			return &aireport.ReportPayload{}, nil
		},
		stdout: &stdout,
		stderr: &stderr,
	})

	want := "--min-contract-coverage requires the quality analysis, which --sections=crap does not run"
	if err == nil || err.Error() != want {
		t.Fatalf("error = %v, want %q", err, want)
	}
	if analyzed {
		t.Error("analysis ran despite an incompatible threshold")
	}
}

// TestRunReport_MarkdownThresholdFailureStillPrintsReport verifies US3 AS-2: the
// deterministic report is published even when a threshold fails.
func TestRunReport_MarkdownThresholdFailureStillPrintsReport(t *testing.T) {
	t.Setenv("GITHUB_STEP_SUMMARY", "")

	payload := loadReportFixture(t, "payload-full.json")
	metadata := reportGoldenMetadata()

	var stdout, stderr bytes.Buffer
	err := runReport(reportParams{
		patterns:    []string{"./..."},
		format:      "markdown",
		maxCrapload: reportIntPtr(0),
		metadata:    &metadata,
		analyzeFunc: func([]string, string) (*aireport.ReportPayload, error) { return payload, nil },
		now:         func() time.Time { return time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC) },
		stdout:      &stdout,
		stderr:      &stderr,
	})

	if err == nil {
		t.Fatal("expected a threshold error")
	}
	if !strings.Contains(stdout.String(), "# 🔍 Gaze Full Quality Report") {
		t.Error("expected the deterministic report on stdout")
	}
}

// TestRunReport_MarkdownAppendsStepSummary verifies US3 AS-3.
func TestRunReport_MarkdownAppendsStepSummary(t *testing.T) {
	summaryPath := filepath.Join(t.TempDir(), "summary.md")
	t.Setenv("GITHUB_STEP_SUMMARY", summaryPath)

	payload := loadReportFixture(t, "payload-full.json")
	metadata := reportGoldenMetadata()

	var stdout, stderr bytes.Buffer
	err := runReport(reportParams{
		patterns:    []string{"./..."},
		format:      "markdown",
		sections:    []string{"crap"},
		metadata:    &metadata,
		analyzeFunc: func([]string, string) (*aireport.ReportPayload, error) { return payload, nil },
		now:         func() time.Time { return time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC) },
		stdout:      &stdout,
		stderr:      &stderr,
	})
	if err != nil {
		t.Fatalf("runReport: %v", err)
	}

	written, readErr := os.ReadFile(summaryPath)
	if readErr != nil {
		t.Fatalf("read step summary: %v", readErr)
	}
	if string(written) != stdout.String() {
		t.Error("step summary does not match stdout")
	}
	if !strings.Contains(string(written), "# 🔍 Gaze CRAP Report") {
		t.Errorf("step summary missing the rendered report:\n%s", written)
	}
}

// TestRunReport_MarkdownIgnoresAI verifies that a native format never builds an
// adapter even when --ai is supplied.
func TestRunReport_MarkdownIgnoresAI(t *testing.T) {
	t.Setenv("GITHUB_STEP_SUMMARY", "")

	payload := loadReportFixture(t, "payload-partial.json")
	metadata := reportGoldenMetadata()

	var stdout, stderr bytes.Buffer
	err := runReport(reportParams{
		patterns:    []string{"./..."},
		format:      "markdown",
		adapterName: "opencode",
		metadata:    &metadata,
		analyzeFunc: func([]string, string) (*aireport.ReportPayload, error) { return payload, nil },
		now:         func() time.Time { return time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC) },
		stdout:      &stdout,
		stderr:      &stderr,
	})
	if err != nil {
		t.Fatalf("runReport: %v", err)
	}
	if strings.Contains(stdout.String(), "gaze:ai-summary") {
		t.Error("native markdown must not contain AI slots")
	}
}

// TestRunReport_JSONSectionsNullForUnselected verifies that a CRAP-only report
// serialises unselected sections and their errors as null.
func TestRunReport_JSONSectionsNullForUnselected(t *testing.T) {
	t.Setenv("GITHUB_STEP_SUMMARY", "")

	payload := &aireport.ReportPayload{
		CRAP:   loadReportFixture(t, "payload-full.json").CRAP,
		Errors: aireport.PayloadErrors{},
	}

	var stdout, stderr bytes.Buffer
	err := runReport(reportParams{
		patterns:    []string{"./..."},
		format:      "json",
		sections:    []string{"crap"},
		analyzeFunc: func([]string, string) (*aireport.ReportPayload, error) { return payload, nil },
		stdout:      &stdout,
		stderr:      &stderr,
	})
	if err != nil {
		t.Fatalf("runReport: %v", err)
	}

	var decoded map[string]json.RawMessage
	if decErr := json.Unmarshal(stdout.Bytes(), &decoded); decErr != nil {
		t.Fatalf("unmarshal stdout: %v", decErr)
	}
	for _, key := range []string{"quality", "classify", "docscan"} {
		if got := string(decoded[key]); got != "null" {
			t.Errorf("%s = %s, want null", key, got)
		}
	}
	var errs aireport.PayloadErrors
	if decErr := json.Unmarshal(decoded["errors"], &errs); decErr != nil {
		t.Fatalf("unmarshal errors: %v", decErr)
	}
	if errs.CRAP != nil || errs.Quality != nil || errs.Classify != nil || errs.Docscan != nil {
		t.Errorf("unselected steps must carry no step error, got %+v", errs)
	}
}

// ---------------------------------------------------------------------------
// US5: gaze report ignores the project's interactive /gaze prompt (FR-025, R17)

// reportIgnoreNoticeLine is the single stderr notice gaze report prints when
// the project carries an interactive /gaze reporter prompt.
const reportIgnoreNoticeLine = "notice: ignoring .opencode/agents/gaze-reporter.md for gaze report (it is the interactive /gaze agent; gaze report uses built-in report-mode instructions)"

// setupReportNoticeModuleDir creates a temporary module directory, writes an
// optional .opencode/agents/gaze-reporter.md, and chdirs into it so the report
// command resolves it as the module root.
func setupReportNoticeModuleDir(t *testing.T, reporterContent string) string {
	t.Helper()

	dir := t.TempDir()

	goMod := "module example.com/ignorenotice\n\ngo 1.24\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(goMod), 0o600); err != nil {
		t.Fatalf("writing go.mod: %v", err)
	}

	if reporterContent != "" {
		agentDir := filepath.Join(dir, ".opencode", "agents")
		if err := os.MkdirAll(agentDir, 0o700); err != nil {
			t.Fatalf("creating agent dir: %v", err)
		}
		if err := os.WriteFile(filepath.Join(agentDir, "gaze-reporter.md"), []byte(reporterContent), 0o600); err != nil {
			t.Fatalf("writing reporter prompt: %v", err)
		}
	}

	t.Chdir(dir)

	return dir
}

// reportIgnoreNoticeLines returns the stderr lines carrying the ignore notice.
func reportIgnoreNoticeLines(stderr string) []string {
	var found []string

	for _, line := range strings.Split(stderr, "\n") {
		if strings.Contains(line, "ignoring .opencode/agents/gaze-reporter.md") {
			found = append(found, line)
		}
	}

	return found
}

// TestRunReport_IgnoreNotice_TextFormat verifies that text mode prints exactly
// one notice and that the local interactive prompt never reaches the adapter.
func TestRunReport_IgnoreNotice_TextFormat(t *testing.T) {
	const sentinel = "SENTINEL-INTERACTIVE-PROMPT-MUST-NOT-REACH-REPORT"

	repoRoot := findModuleRootForReport(t)
	bin := buildFakeOpenCodeForReport(t)
	capture := filepath.Join(t.TempDir(), "captured-agent.md")
	stream := filepath.Join(repoRoot, "internal", "aireport", "testdata", "opencode_streams", "answer_only.jsonl")
	payload := loadReportFixture(t, "payload-full.json")

	setupReportNoticeModuleDir(t, "# Interactive gaze reporter\n\n"+sentinel+"\n")

	t.Setenv("PATH", filepath.Dir(bin)+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_OPENCODE_STREAM", stream)
	t.Setenv("FAKE_OPENCODE_CAPTURE_AGENT", capture)
	t.Setenv("GITHUB_STEP_SUMMARY", "")

	var stdout, stderr bytes.Buffer

	err := runReport(reportParams{
		patterns:    []string{"./..."},
		format:      "text",
		adapterName: "opencode",
		analyzeFunc: func([]string, string) (*aireport.ReportPayload, error) { return payload, nil },
		stdout:      &stdout,
		stderr:      &stderr,
	})
	if err != nil {
		t.Fatalf("runReport() error = %v, want nil", err)
	}

	lines := reportIgnoreNoticeLines(stderr.String())
	if len(lines) != 1 {
		t.Fatalf("ignore notice lines = %d (%q), want exactly 1", len(lines), lines)
	}
	if lines[0] != reportIgnoreNoticeLine {
		t.Errorf("notice line = %q, want %q", lines[0], reportIgnoreNoticeLine)
	}

	agent, readErr := os.ReadFile(capture)
	if readErr != nil {
		t.Fatalf("reading captured agent file: %v", readErr)
	}
	if strings.Contains(string(agent), sentinel) {
		t.Error("captured agent instructions contain the local interactive prompt")
	}
	if !strings.Contains(string(agent), "Do not use tools, read files, or run commands.") {
		t.Error("captured agent instructions do not contain the report-mode prompt")
	}
}

// TestRunReport_IgnoreNotice_NoNoticeForJSONHTMLMarkdown verifies that the
// native formats never print the notice.
func TestRunReport_IgnoreNotice_NoNoticeForJSONHTMLMarkdown(t *testing.T) {
	payload := loadReportFixture(t, "payload-full.json")

	setupReportNoticeModuleDir(t, "# Interactive gaze reporter\n")

	t.Setenv("GITHUB_STEP_SUMMARY", "")

	for _, format := range []string{"json", "html", "markdown"} {
		t.Run(format, func(t *testing.T) {
			var stdout, stderr bytes.Buffer

			err := runReport(reportParams{
				patterns:    []string{"./..."},
				format:      format,
				analyzeFunc: func([]string, string) (*aireport.ReportPayload, error) { return payload, nil },
				stdout:      &stdout,
				stderr:      &stderr,
			})
			if err != nil {
				t.Fatalf("runReport(%s) error = %v, want nil", format, err)
			}
			if lines := reportIgnoreNoticeLines(stderr.String()); len(lines) != 0 {
				t.Errorf("%s printed %d ignore notice lines (%q), want 0", format, len(lines), lines)
			}
		})
	}
}

// TestRunReport_IgnoreNotice_NoNoticeWhenAbsent verifies that text mode stays
// quiet when the project has no interactive reporter prompt.
func TestRunReport_IgnoreNotice_NoNoticeWhenAbsent(t *testing.T) {
	repoRoot := findModuleRootForReport(t)
	bin := buildFakeOpenCodeForReport(t)
	stream := filepath.Join(repoRoot, "internal", "aireport", "testdata", "opencode_streams", "answer_only.jsonl")
	payload := loadReportFixture(t, "payload-full.json")

	setupReportNoticeModuleDir(t, "")

	t.Setenv("PATH", filepath.Dir(bin)+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_OPENCODE_STREAM", stream)
	t.Setenv("GITHUB_STEP_SUMMARY", "")

	var stdout, stderr bytes.Buffer

	err := runReport(reportParams{
		patterns:    []string{"./..."},
		format:      "text",
		adapterName: "opencode",
		analyzeFunc: func([]string, string) (*aireport.ReportPayload, error) { return payload, nil },
		stdout:      &stdout,
		stderr:      &stderr,
	})
	if err != nil {
		t.Fatalf("runReport() error = %v, want nil", err)
	}
	if lines := reportIgnoreNoticeLines(stderr.String()); len(lines) != 0 {
		t.Errorf("printed %d ignore notice lines (%q), want 0", len(lines), lines)
	}
}

// ---------------------------------------------------------------------------
// report metadata helpers
// ---------------------------------------------------------------------------

func TestReportNow_UsesInjectedClock(t *testing.T) {
	want := time.Date(2026, 11, 1, 12, 30, 0, 0, time.UTC)
	got := reportNow(reportParams{now: func() time.Time { return want }})
	if !got.Equal(want) {
		t.Errorf("reportNow() = %v, want %v", got, want)
	}
}

func TestReportNow_DefaultsToWallClock(t *testing.T) {
	before := time.Now().Add(-time.Second)
	got := reportNow(reportParams{})
	after := time.Now().Add(time.Second)
	if got.Before(before) || got.After(after) {
		t.Errorf("reportNow() = %v, want a value between %v and %v", got, before, after)
	}
}

func TestReportMetadata_UsesOverride(t *testing.T) {
	want := aireport.ReportMetadata{
		ModulePath:  "github.com/override/project",
		Branch:      "override-branch",
		GazeVersion: "v9.9.9",
		Date:        "2026-01-02",
	}
	p := reportParams{metadata: &want}

	got := reportMetadata(p, t.TempDir())
	if got.ModulePath != want.ModulePath || got.Branch != want.Branch ||
		got.GazeVersion != want.GazeVersion || got.Date != want.Date {
		t.Errorf("reportMetadata() = %+v, want %+v", got, want)
	}
}

func TestBuildReportMetadata_ModulePathFromGoMod(t *testing.T) {
	dir := t.TempDir()
	goMod := "module example.com/metadata\n\ngo 1.24\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(goMod), 0o600); err != nil {
		t.Fatalf("writing go.mod: %v", err)
	}
	t.Setenv("GITHUB_HEAD_REF", "")
	t.Setenv("GITHUB_REF_NAME", "")

	now := time.Date(2026, 3, 4, 23, 59, 0, 0, time.UTC)
	got := buildReportMetadata(dir, "v1.2.3", now)

	if got.ModulePath != "example.com/metadata" {
		t.Errorf("ModulePath = %q, want %q", got.ModulePath, "example.com/metadata")
	}
	if got.GazeVersion != "v1.2.3" {
		t.Errorf("GazeVersion = %q, want %q", got.GazeVersion, "v1.2.3")
	}
	if got.Date != "2026-03-04" {
		t.Errorf("Date = %q, want %q", got.Date, "2026-03-04")
	}
	if got.Branch != "" {
		t.Errorf("Branch = %q, want empty outside CI", got.Branch)
	}
}

func TestBuildReportMetadata_ModulePathFallback(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "no-gomod-here")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("creating dir: %v", err)
	}
	t.Setenv("GITHUB_HEAD_REF", "")
	t.Setenv("GITHUB_REF_NAME", "")

	got := buildReportMetadata(dir, "", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))

	if got.ModulePath != filepath.Base(dir) {
		t.Errorf("ModulePath = %q, want directory base %q", got.ModulePath, filepath.Base(dir))
	}
	if got.GazeVersion != version {
		t.Errorf("GazeVersion = %q, want package version %q", got.GazeVersion, version)
	}
}

func TestBuildReportMetadata_DateIsUTC(t *testing.T) {
	// 2026-03-04 23:30 at UTC-5 is 2026-03-05 04:30 UTC.
	loc := time.FixedZone("UTC-5", -5*60*60)
	now := time.Date(2026, 3, 4, 23, 30, 0, 0, loc)

	got := buildReportMetadata(t.TempDir(), "v1.0.0", now)

	if got.Date != "2026-03-05" {
		t.Errorf("Date = %q, want %q (UTC date)", got.Date, "2026-03-05")
	}
}

func TestReportBranch_Precedence(t *testing.T) {
	tests := []struct {
		name    string
		headRef string
		refName string
		want    string
	}{
		{name: "head ref wins", headRef: "feature/x", refName: "main", want: "feature/x"},
		{name: "falls back to ref name", headRef: "", refName: "main", want: "main"},
		{name: "empty outside CI", headRef: "", refName: "", want: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("GITHUB_HEAD_REF", tc.headRef)
			t.Setenv("GITHUB_REF_NAME", tc.refName)

			if got := reportBranch(); got != tc.want {
				t.Errorf("reportBranch() = %q, want %q", got, tc.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// reportTestAdapter — local AIAdapter test double
// ---------------------------------------------------------------------------

// reportTestAdapterCall records one invocation of reportTestAdapter.Format.
type reportTestAdapterCall struct {
	// SystemPrompt is the system prompt passed to Format.
	SystemPrompt string
	// Payload is the full payload read from the io.Reader argument.
	Payload []byte
}

// reportTestAdapter is a minimal aireport.AIAdapter test double local to the
// cmd/gaze package. aireport's own FakeAdapter lives in a test file and is
// therefore not importable from here.
type reportTestAdapter struct {
	// Response is the string returned by Format.
	Response string
	// Err is the error returned by Format. When non-nil, Response is ignored.
	Err error
	// Calls records each invocation of Format.
	Calls []reportTestAdapterCall
}

// Format implements aireport.AIAdapter. It records the call and returns the
// configured Response or Err.
func (a *reportTestAdapter) Format(_ context.Context, systemPrompt string, payload io.Reader) (string, error) {
	var payloadBytes []byte
	if payload != nil {
		payloadBytes, _ = io.ReadAll(payload)
	}
	a.Calls = append(a.Calls, reportTestAdapterCall{
		SystemPrompt: systemPrompt,
		Payload:      payloadBytes,
	})
	if a.Err != nil {
		return "", a.Err
	}
	return a.Response, nil
}

// TestRunCrap_ExcludeFromConfig verifies that runCrap reads the
// analyzer-wide exclude list from .gaze.yaml in the module directory
// and passes it to crap.Analyze.
func TestRunCrap_ExcludeFromConfig(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".gaze.yaml"),
		[]byte("exclude:\n  - \".opencode/**\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var capturedOpts crap.Options
	var stdout, stderr bytes.Buffer
	err := runCrap(crapParams{
		patterns:  []string{"./..."},
		format:    "text",
		opts:      crap.DefaultOptions(),
		moduleDir: dir,
		stdout:    &stdout,
		stderr:    &stderr,
		analyzeFunc: func(_ []string, _ string, o crap.Options) (*crap.Report, error) {
			capturedOpts = o
			return &crap.Report{
				Scores: []crap.Score{{Function: "Foo", Complexity: 1, LineCoverage: 100, CRAP: 1}},
			}, nil
		},
	})
	if err != nil {
		t.Fatalf("runCrap returned error: %v", err)
	}
	if got := capturedOpts.Exclude; len(got) != 1 || got[0] != ".opencode/**" {
		t.Errorf("opts.Exclude = %v, want [.opencode/**]", got)
	}
}

// fakeDegradedDetailer is a crap.ContractCoverageProvider test fake that
// implements goprovider.DegradedDetailer, letting runCrap tests pin the
// spec 041 T019 Options threading without running the real quality
// pipeline.
type fakeDegradedDetailer struct {
	buildCalls   int
	degradedPkgs []string
	details      []taxonomy.SSADegradedPackage
	allDegraded  bool
}

func (f *fakeDegradedDetailer) Build(_ []string, _ string) (func(pkg, function string) (crap.ContractCoverageInfo, bool), []string, error) {
	f.buildCalls++
	return nil, f.degradedPkgs, nil
}

func (f *fakeDegradedDetailer) DegradedDetails() []taxonomy.SSADegradedPackage {
	return f.details
}

func (f *fakeDegradedDetailer) AllDegraded() bool {
	return f.allDegraded
}

// Compile-time interface checks for the fake.
var (
	_ crap.ContractCoverageProvider = (*fakeDegradedDetailer)(nil)
	_ goprovider.DegradedDetailer   = (*fakeDegradedDetailer)(nil)
)

// TestRunCrap_ThreadsSSADegradedDetailsIntoOptions pins the T019 consumer
// wiring: an injected provider's stashed SSA-degradation details land on
// opts.SSADegradedDetails and its all-degraded derivation lands on
// opts.SSAAllDegraded (T025) before crap.Analyze is called, the original
// provider's Build runs exactly once (prebuild), and Analyze receives the
// replay provider.
func TestRunCrap_ThreadsSSADegradedDetailsIntoOptions(t *testing.T) {
	wantDetails := []taxonomy.SSADegradedPackage{
		{Package: "example.com/a", Cause: "ssa build failed: unsupported Go version"},
		{Package: "example.com/b", Cause: "cannot import \"C\""},
	}
	provider := &fakeDegradedDetailer{
		degradedPkgs: []string{"example.com/a", "example.com/b"},
		details:      wantDetails,
		allDegraded:  true,
	}
	var capturedOpts crap.Options
	var stdout, stderr bytes.Buffer
	err := runCrap(crapParams{
		patterns:  []string{"./..."},
		format:    "text",
		opts:      crap.DefaultOptions(),
		moduleDir: ".",
		stdout:    &stdout,
		stderr:    &stderr,
		analyzeFunc: func(_ []string, _ string, o crap.Options) (*crap.Report, error) {
			capturedOpts = o
			return stubReport(), nil
		},
		contractProvider: provider,
	})
	if err != nil {
		t.Fatalf("runCrap returned error: %v", err)
	}
	if len(capturedOpts.SSADegradedDetails) != len(wantDetails) {
		t.Fatalf("opts.SSADegradedDetails = %+v, want %+v", capturedOpts.SSADegradedDetails, wantDetails)
	}
	for i, want := range wantDetails {
		if capturedOpts.SSADegradedDetails[i] != want {
			t.Errorf("opts.SSADegradedDetails[%d] = %+v, want %+v", i, capturedOpts.SSADegradedDetails[i], want)
		}
	}
	if provider.buildCalls != 1 {
		t.Errorf("provider Build calls = %d, want exactly 1 (prebuild; Analyze consumes the replay)", provider.buildCalls)
	}
	if !capturedOpts.SSAAllDegraded {
		t.Error("opts.SSAAllDegraded = false, want true (the flag the provider stashed)")
	}
	if _, ok := capturedOpts.ContractCoverageProvider.(*goprovider.PrebuiltContractCoverageProvider); !ok {
		t.Errorf("opts.ContractCoverageProvider type = %T, want *goprovider.PrebuiltContractCoverageProvider (replay)", capturedOpts.ContractCoverageProvider)
	}
}

// TestRunCrap_HealthyProviderNilDetails pins the healthy half of the T019
// wiring: a provider whose Build stashes no details leaves
// opts.SSADegradedDetails nil and opts.SSAAllDegraded false.
func TestRunCrap_HealthyProviderNilDetails(t *testing.T) {
	provider := &fakeDegradedDetailer{}
	var capturedOpts crap.Options
	var stdout, stderr bytes.Buffer
	err := runCrap(crapParams{
		patterns:  []string{"./..."},
		format:    "text",
		opts:      crap.DefaultOptions(),
		moduleDir: ".",
		stdout:    &stdout,
		stderr:    &stderr,
		analyzeFunc: func(_ []string, _ string, o crap.Options) (*crap.Report, error) {
			capturedOpts = o
			return stubReport(), nil
		},
		contractProvider: provider,
	})
	if err != nil {
		t.Fatalf("runCrap returned error: %v", err)
	}
	if capturedOpts.SSADegradedDetails != nil {
		t.Errorf("opts.SSADegradedDetails = %+v, want nil on healthy build", capturedOpts.SSADegradedDetails)
	}
	if capturedOpts.SSAAllDegraded {
		t.Error("opts.SSAAllDegraded = true, want false on healthy build")
	}
	if provider.buildCalls != 1 {
		t.Errorf("provider Build calls = %d, want 1", provider.buildCalls)
	}
}

// TestRunCrap_StubAnalyzeSkipsProviderPrebuild pins the stub-analyzeFunc
// gate: when a stub analyzeFunc is paired with the production provider
// (no injection), prebuild is skipped so stub tests never pay for a real
// quality-pipeline Build — the provider handed to Analyze is the
// production GoContractCoverageProvider, not a replay.
func TestRunCrap_StubAnalyzeSkipsProviderPrebuild(t *testing.T) {
	var capturedOpts crap.Options
	var stdout, stderr bytes.Buffer
	err := runCrap(crapParams{
		patterns:  []string{"./..."},
		format:    "text",
		opts:      crap.DefaultOptions(),
		moduleDir: ".",
		stdout:    &stdout,
		stderr:    &stderr,
		analyzeFunc: func(_ []string, _ string, o crap.Options) (*crap.Report, error) {
			capturedOpts = o
			return stubReport(), nil
		},
	})
	if err != nil {
		t.Fatalf("runCrap returned error: %v", err)
	}
	if capturedOpts.SSADegradedDetails != nil {
		t.Errorf("opts.SSADegradedDetails = %+v, want nil (prebuild skipped on stub path)", capturedOpts.SSADegradedDetails)
	}
	if capturedOpts.SSAAllDegraded {
		t.Error("opts.SSAAllDegraded = true, want false (prebuild skipped on stub path)")
	}
	if _, ok := capturedOpts.ContractCoverageProvider.(*goprovider.GoContractCoverageProvider); !ok {
		t.Errorf("opts.ContractCoverageProvider type = %T, want *goprovider.GoContractCoverageProvider (not prebuilt)", capturedOpts.ContractCoverageProvider)
	}
}

// TestWireExternalProviders_SetsExclude verifies that the external
// analyzer path carries the session's exclude list into crap.Options.
func TestWireExternalProviders_SetsExclude(t *testing.T) {
	opts := crap.DefaultOptions()
	wireExternalProviders(&opts, &adapter.Providers{Exclude: []string{"vendor/**"}})
	if len(opts.Exclude) != 1 || opts.Exclude[0] != "vendor/**" {
		t.Errorf("opts.Exclude = %v, want [vendor/**]", opts.Exclude)
	}
}
