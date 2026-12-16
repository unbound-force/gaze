package report_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/unbound-force/gaze/v2/internal/crap"
	"github.com/unbound-force/gaze/v2/internal/report"
	"github.com/unbound-force/gaze/v2/internal/taxonomy"
)

// This file extends the schema-validation coverage pinned in report_test.go
// (TestCrapSchema_ValidatesDegradedDetailFields,
// TestQualitySchema_ValidatesDegradedOutput): those tests feed hand-built
// maps through the schemas, while the tests here feed documents whose
// summary section is the JSON produced by the REAL structs — crap.Summary
// and taxonomy.PackageSummary. A JSON-tag typo on a struct would fail here
// even though the hand-built fixtures keep passing.
//
// It is an external test package (package report_test) because internal/crap
// imports internal/report; an in-package test file importing crap would
// create an import cycle.

// TestCrapSchema_ValidatesDegradedSummaryStructOutput verifies that the CRAP
// JSON Schema accepts the output of the real crap.Report/crap.Summary types:
// a degraded summary carrying index-aligned ssa_degraded_details and
// ssa_all_degraded true validates, and a healthy summary emitting neither
// new field still validates (specs/041-ssa-go127-degradation/contracts/
// degraded-json.md, "Schema validation").
func TestCrapSchema_ValidatesDegradedSummaryStructOutput(t *testing.T) {
	sch, err := jsonschema.UnmarshalJSON(strings.NewReader(report.CrapSchema))
	if err != nil {
		t.Fatalf("failed to parse CrapSchema JSON: %v", err)
	}
	compiler := jsonschema.NewCompiler()
	if err := compiler.AddResource("crap-schema.json", sch); err != nil {
		t.Fatalf("failed to add crap schema resource: %v", err)
	}
	compiled, err := compiler.Compile("crap-schema.json")
	if err != nil {
		t.Fatalf("failed to compile CrapSchema: %v", err)
	}

	score := crap.Score{
		Package:      "pkg",
		Function:     "Foo",
		File:         "pkg/foo.go",
		Line:         10,
		EndLine:      25,
		Complexity:   5,
		LineCoverage: 80.0,
		CRAP:         5.0,
	}
	gazeLoad := 42

	validate := func(t *testing.T, summary crap.Summary) {
		t.Helper()
		rpt := crap.Report{Scores: []crap.Score{score}, Summary: summary}
		data, err := json.Marshal(rpt)
		if err != nil {
			t.Fatalf("failed to marshal crap.Report: %v", err)
		}
		inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
		if err != nil {
			t.Fatalf("failed to parse marshaled crap.Report JSON: %v\nJSON: %s", err, data)
		}
		if err := compiled.Validate(inst); err != nil {
			t.Errorf("marshaled crap.Report does not conform to CrapSchema:\n%v\nJSON: %s", err, data)
		}
	}

	t.Run("degraded summary with aligned details validates", func(t *testing.T) {
		summary := crap.Summary{
			TotalFunctions:      1,
			AvgComplexity:       5.0,
			AvgLineCoverage:     80.0,
			AvgCRAP:             5.0,
			CRAPload:            0,
			CRAPThreshold:       15.0,
			GazeCRAPload:        &gazeLoad,
			QuadrantCounts:      map[crap.Quadrant]int{crap.Q1Safe: 1},
			WorstCRAP:           []crap.Score{score},
			SSADegradedPackages: []string{"pkg/chrome"},
			SSADegradedDetails: []taxonomy.SSADegradedPackage{{
				Package: "pkg/chrome",
				Cause:   "SSA build failed: type error in chrome.go:12",
			}},
			SSAAllDegraded: true,
		}

		// Fixture wiring: the struct must actually emit the new fields, or
		// the validation below would vacuously pass.
		wiringJSON, err := json.Marshal(summary)
		if err != nil {
			t.Fatalf("failed to marshal summary for wiring check: %v", err)
		}
		if !strings.Contains(string(wiringJSON), `"ssa_degraded_details"`) {
			t.Fatalf("fixture wiring: marshaled summary does not contain ssa_degraded_details:\n%s", wiringJSON)
		}
		if !strings.Contains(string(wiringJSON), `"ssa_all_degraded":true`) {
			t.Fatalf("fixture wiring: marshaled summary does not contain ssa_all_degraded:true:\n%s", wiringJSON)
		}

		validate(t, summary)
	})

	t.Run("healthy summary without new fields validates", func(t *testing.T) {
		summary := crap.Summary{
			TotalFunctions:      1,
			AvgComplexity:       5.0,
			AvgLineCoverage:     80.0,
			AvgCRAP:             5.0,
			CRAPload:            0,
			CRAPThreshold:       15.0,
			GazeCRAPload:        &gazeLoad,
			QuadrantCounts:      map[crap.Quadrant]int{crap.Q1Safe: 1},
			WorstCRAP:           []crap.Score{score},
			SSADegradedPackages: nil,
		}

		// Fixture wiring: the healthy variant must carry neither new field
		// nor the degraded package list, or the premise of this subtest is
		// void.
		wiringJSON, err := json.Marshal(summary)
		if err != nil {
			t.Fatalf("failed to marshal summary for wiring check: %v", err)
		}
		for _, key := range []string{`"ssa_degraded_packages"`, `"ssa_degraded_details"`, `"ssa_all_degraded"`} {
			if strings.Contains(string(wiringJSON), key) {
				t.Fatalf("fixture wiring: healthy summary must not contain %s:\n%s", key, wiringJSON)
			}
		}

		validate(t, summary)
	})
}

// TestQualitySchema_ValidatesDegradedPackageSummaryStructOutput verifies
// that the quality JSON Schema accepts a document whose quality_summary is
// the JSON produced by the real taxonomy.PackageSummary type: a degraded
// summary carrying index-aligned ssa_degraded_details and ssa_all_degraded
// true validates, and a healthy summary emitting neither new field still
// validates (specs/041-ssa-go127-degradation/contracts/degraded-json.md,
// "Schema validation").
func TestQualitySchema_ValidatesDegradedPackageSummaryStructOutput(t *testing.T) {
	sch, err := jsonschema.UnmarshalJSON(strings.NewReader(report.QualitySchema))
	if err != nil {
		t.Fatalf("failed to parse QualitySchema JSON: %v", err)
	}
	compiler := jsonschema.NewCompiler()
	if err := compiler.AddResource("quality-schema.json", sch); err != nil {
		t.Fatalf("failed to add quality schema resource: %v", err)
	}
	compiled, err := compiler.Compile("quality-schema.json")
	if err != nil {
		t.Fatalf("failed to compile QualitySchema: %v", err)
	}

	// qualityReportItem is the minimal schema-conformant document context
	// every quality payload needs around quality_summary; the summary
	// itself is the subject under test and comes from the real struct.
	qualityReportItem := map[string]interface{}{
		"test_function": "TestFoo",
		"test_location": "foo_test.go:10",
		"target_function": map[string]interface{}{
			"package":   "",
			"function":  "",
			"signature": "",
			"location":  "",
		},
		"contract_coverage": map[string]interface{}{
			"percentage":        0.0,
			"covered_count":     0,
			"total_contractual": 0,
		},
		"over_specification": map[string]interface{}{
			"count": 0,
			"ratio": 0.0,
		},
		"assertion_detection_confidence": 80,
		"metadata": map[string]interface{}{
			"gaze_version":     "0.1.0",
			"language":         "go",
			"language_version": "go1.25",
			"duration_ms":      5,
		},
	}

	validate := func(t *testing.T, summary taxonomy.PackageSummary) {
		t.Helper()
		summaryJSON, err := json.Marshal(summary)
		if err != nil {
			t.Fatalf("failed to marshal PackageSummary: %v", err)
		}
		// Embed the struct-produced summary verbatim: unmarshal into a
		// generic map so the document carries exactly the keys the struct
		// emitted — nothing hand-built.
		var summaryMap map[string]interface{}
		if err := json.Unmarshal(summaryJSON, &summaryMap); err != nil {
			t.Fatalf("failed to unmarshal PackageSummary JSON: %v", err)
		}
		doc := map[string]interface{}{
			"quality_reports": []interface{}{qualityReportItem},
			"quality_summary": summaryMap,
		}
		docJSON, err := json.Marshal(doc)
		if err != nil {
			t.Fatalf("failed to marshal quality document: %v", err)
		}
		inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(docJSON))
		if err != nil {
			t.Fatalf("failed to parse quality document JSON: %v", err)
		}
		if err := compiled.Validate(inst); err != nil {
			t.Errorf("quality document with real PackageSummary does not conform to QualitySchema:\n%v\nsummary JSON: %s", err, summaryJSON)
		}
	}

	t.Run("degraded summary with aligned details validates", func(t *testing.T) {
		summary := taxonomy.PackageSummary{
			TotalTests:                   1,
			AverageContractCoverage:      0.0,
			TotalOverSpecifications:      0,
			AssertionDetectionConfidence: 80,
			SSADegraded:                  true,
			SSADegradedPackages:          []string{"github.com/example/pkg/chrome"},
			SSADegradedDetails: []taxonomy.SSADegradedPackage{{
				Package: "github.com/example/pkg/chrome",
				Cause:   "SSA build failed: type error in chrome.go:12",
			}},
			SSAAllDegraded:     true,
			WorstCoverageTests: []taxonomy.QualityReport{},
		}

		// Fixture wiring: the struct must actually emit the new fields, or
		// the validation below would vacuously pass.
		wiringJSON, err := json.Marshal(summary)
		if err != nil {
			t.Fatalf("failed to marshal summary for wiring check: %v", err)
		}
		if !strings.Contains(string(wiringJSON), `"ssa_degraded_details"`) {
			t.Fatalf("fixture wiring: marshaled summary does not contain ssa_degraded_details:\n%s", wiringJSON)
		}
		if !strings.Contains(string(wiringJSON), `"ssa_all_degraded":true`) {
			t.Fatalf("fixture wiring: marshaled summary does not contain ssa_all_degraded:true:\n%s", wiringJSON)
		}

		validate(t, summary)
	})

	t.Run("healthy summary without new fields validates", func(t *testing.T) {
		summary := taxonomy.PackageSummary{
			TotalTests:                   1,
			AverageContractCoverage:      100.0,
			TotalOverSpecifications:      0,
			AssertionDetectionConfidence: 100,
			SSADegraded:                  false,
			WorstCoverageTests:           []taxonomy.QualityReport{},
		}

		// Fixture wiring: the healthy variant must carry neither new field
		// nor the degraded package list, or the premise of this subtest is
		// void.
		wiringJSON, err := json.Marshal(summary)
		if err != nil {
			t.Fatalf("failed to marshal summary for wiring check: %v", err)
		}
		for _, key := range []string{`"ssa_degraded_packages"`, `"ssa_degraded_details"`, `"ssa_all_degraded"`} {
			if strings.Contains(string(wiringJSON), key) {
				t.Fatalf("fixture wiring: healthy summary must not contain %s:\n%s", key, wiringJSON)
			}
		}

		validate(t, summary)
	})
}
