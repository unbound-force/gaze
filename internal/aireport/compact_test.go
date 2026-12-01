package aireport

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/unbound-force/gaze/v2/internal/taxonomy"
)

// buildFullPayload constructs a fully-populated ReportPayload for testing.
// Each section contains realistic data with known field values.
func buildFullPayload(t *testing.T) *ReportPayload {
	t.Helper()

	// CRAP section with worst offender lists and recommended actions.
	crapJSON := mustMarshal(t, map[string]interface{}{
		"scores": []map[string]interface{}{
			{
				"package": "github.com/example/pkg", "function": "DoWork",
				"file": "pkg/work.go", "line": 10, "complexity": 8,
				"line_coverage": 75.0, "crap": 12.5,
			},
		},
		"summary": map[string]interface{}{
			"total_functions": 1, "avg_complexity": 8.0,
			"avg_line_coverage": 75.0, "avg_crap": 12.5,
			"crapload": 1, "crap_threshold": 15.0,
			"worst_crap": []map[string]interface{}{
				{"package": "github.com/example/pkg", "function": "DoWork",
					"file": "pkg/work.go", "line": 10, "complexity": 8,
					"line_coverage": 75.0, "crap": 12.5},
			},
			"worst_gaze_crap": []map[string]interface{}{
				{"package": "github.com/example/pkg", "function": "DoWork",
					"file": "pkg/work.go", "line": 10, "complexity": 8,
					"line_coverage": 75.0, "crap": 12.5},
			},
			"recommended_actions": []map[string]interface{}{
				{"function": "DoWork", "package": "github.com/example/pkg",
					"file": "pkg/work.go", "line": 10,
					"fix_strategy": "add_tests", "crap": 12.5, "complexity": 8},
			},
		},
	})

	// Quality section with full SideEffect objects in gaps and ambiguous effects.
	qualityJSON := mustMarshal(t, map[string]interface{}{
		"quality_reports": []map[string]interface{}{
			{
				"test_function": "TestDoWork",
				"test_location": "pkg/work_test.go:15",
				"target_function": map[string]interface{}{
					"package": "github.com/example/pkg", "function": "DoWork",
					"signature": "func DoWork() error", "location": "pkg/work.go:10",
				},
				"contract_coverage": map[string]interface{}{
					"percentage": 50.0, "covered_count": 1, "total_contractual": 2,
					"gaps": []map[string]interface{}{
						{"id": "se-aabbccdd", "type": "ErrorReturn", "tier": "P0",
							"location": "pkg/work.go:20", "description": "returns error",
							"target": "error"},
					},
					"gap_hints": []string{"assert err != nil"},
					"discarded_returns": []map[string]interface{}{
						{"id": "se-11223344", "type": "ReturnValue", "tier": "P0",
							"location": "pkg/work.go:25", "description": "returns int",
							"target": "int"},
					},
					"discarded_return_hints": []string{"capture return value"},
				},
				"over_specification": map[string]interface{}{
					"count": 0, "ratio": 0.0,
					"incidental_assertions": []interface{}{},
					"suggestions":           []interface{}{},
				},
				"ambiguous_effects": []map[string]interface{}{
					{"id": "se-55667788", "type": "LogWrite", "tier": "P2",
						"location": "pkg/work.go:30", "description": "writes to log",
						"target": "logger",
						"classification": map[string]interface{}{
							"label": "ambiguous", "confidence": 55,
							"signals": []map[string]interface{}{
								{"source": "naming", "weight": 10},
							},
							"reasoning": "unclear intent",
						}},
				},
				"unmapped_assertions":            []interface{}{},
				"assertion_count":                3,
				"assertion_detection_confidence": 85,
				"metadata": map[string]interface{}{
					"gaze_version": "dev", "language": "go", "language_version": "go1.24",
					"duration_ms": 100, "warnings": []interface{}{},
				},
			},
		},
		"quality_summary": map[string]interface{}{
			"total_tests": 1, "average_contract_coverage": 50.0,
			"total_over_specifications":      0,
			"assertion_detection_confidence": 85,
			"ssa_degraded":                   false,
			"worst_coverage_tests": []map[string]interface{}{
				{
					"test_function": "TestDoWork",
					"test_location": "pkg/work_test.go:15",
					"target_function": map[string]interface{}{
						"package": "github.com/example/pkg", "function": "DoWork",
						"signature": "func DoWork() error", "location": "pkg/work.go:10",
					},
					"contract_coverage": map[string]interface{}{
						"percentage": 50.0, "covered_count": 1, "total_contractual": 2,
						"gaps": []interface{}{}, "discarded_returns": []interface{}{},
					},
					"over_specification": map[string]interface{}{
						"count": 0, "ratio": 0.0,
						"incidental_assertions": []interface{}{},
						"suggestions":           []interface{}{},
					},
					"ambiguous_effects":              []interface{}{},
					"unmapped_assertions":            []interface{}{},
					"assertion_count":                3,
					"assertion_detection_confidence": 85,
					"metadata": map[string]interface{}{
						"gaze_version": "dev", "language": "go", "language_version": "go1.24",
						"duration_ms": 100, "warnings": []interface{}{},
					},
				},
			},
		},
	})

	// Classify section with signals on side effects.
	classifyJSON := mustMarshal(t, map[string]interface{}{
		"version": "dev",
		"results": []map[string]interface{}{
			{
				"target": map[string]interface{}{
					"package": "github.com/example/pkg", "function": "DoWork",
					"signature": "func DoWork() error", "location": "pkg/work.go:10",
				},
				"side_effects": []map[string]interface{}{
					{
						"id": "se-aabbccdd", "type": "ErrorReturn", "tier": "P0",
						"location": "pkg/work.go:20", "description": "returns error",
						"target": "error",
						"classification": map[string]interface{}{
							"label": "contractual", "confidence": 90,
							"signals": []map[string]interface{}{
								{"source": "interface", "weight": 25},
								{"source": "naming", "weight": 15},
								{"source": "godoc", "weight": 20,
									"source_file": "pkg/work.go",
									"excerpt":     "DoWork returns an error",
									"reasoning":   "GoDoc mentions error return"},
							},
							"reasoning": "error return is contractual",
						},
					},
				},
				"metadata": map[string]interface{}{
					"gaze_version": "dev", "language": "go", "language_version": "go1.24",
					"duration_ms": 50, "warnings": []interface{}{},
				},
			},
		},
	})

	// Docscan section with content (envelope format).
	docscanJSON := mustMarshal(t, map[string]interface{}{
		"documents": []map[string]interface{}{
			{"path": "README.md", "content": "# Project\nSome content here.", "priority": 2},
			{"path": "CONTRIBUTING.md", "content": "# Contributing\nGuidelines.", "priority": 3},
		},
		"api_coverage": nil,
	})

	return &ReportPayload{
		Summary: ReportSummary{
			CRAPload:            intPtr(1),
			GazeCRAPload:        intPtr(0),
			AvgContractCoverage: intPtr(50),
			SSADegraded:         false,
			Contractual:         1,
			Ambiguous:           1,
			Incidental:          0,
		},
		CRAP:     crapJSON,
		Quality:  qualityJSON,
		Classify: classifyJSON,
		Docscan:  docscanJSON,
		Errors:   PayloadErrors{},
	}
}

// mustMarshal marshals v to json.RawMessage, failing the test on error.
func mustMarshal(t *testing.T, v interface{}) json.RawMessage {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("mustMarshal: %v", err)
	}
	return json.RawMessage(data)
}

// TestCompactForAI_ValidJSON verifies that a fully populated payload
// produces valid JSON from CompactForAI.
func TestCompactForAI_ValidJSON(t *testing.T) {
	payload := buildFullPayload(t)
	data, err := payload.CompactForAI()
	if err != nil {
		t.Fatalf("CompactForAI: %v", err)
	}

	if !json.Valid(data) {
		t.Fatalf("CompactForAI produced invalid JSON: %s", data)
	}

	// Verify it can be unmarshalled into a generic map.
	var m map[string]interface{}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("Unmarshal compact JSON: %v", err)
	}

	// Verify all top-level keys are present.
	for _, key := range []string{"metadata", "summary", "crap", "quality", "classify", "docscan", "errors", "assessment"} {
		if _, ok := m[key]; !ok {
			t.Errorf("missing top-level key %q in compact JSON", key)
		}
	}
}

// TestCompactForAI_Summary verifies that summary fields appear with
// correct JSON keys in the compact output.
func TestCompactForAI_Summary(t *testing.T) {
	payload := buildFullPayload(t)
	data, err := payload.CompactForAI()
	if err != nil {
		t.Fatalf("CompactForAI: %v", err)
	}

	var m map[string]json.RawMessage
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}

	var summary map[string]interface{}
	if err := json.Unmarshal(m["summary"], &summary); err != nil {
		t.Fatalf("Unmarshal summary: %v", err)
	}

	expectedKeys := []string{
		"crapload", "gaze_crapload", "avg_contract_coverage",
		"ssa_degraded", "ssa_degraded_packages",
		"contractual", "ambiguous", "incidental",
	}
	for _, key := range expectedKeys {
		if _, ok := summary[key]; !ok {
			t.Errorf("missing summary key %q", key)
		}
	}

	// Verify values.
	v, ok := summary["crapload"].(float64)
	if !ok {
		t.Fatal("crapload is not a number")
	}
	if int(v) != 1 {
		t.Errorf("crapload = %v, want 1", v)
	}
	v, ok = summary["avg_contract_coverage"].(float64)
	if !ok {
		t.Fatal("avg_contract_coverage is not a number")
	}
	if int(v) != 50 {
		t.Errorf("avg_contract_coverage = %v, want 50", v)
	}
	v, ok = summary["contractual"].(float64)
	if !ok {
		t.Fatal("contractual is not a number")
	}
	if int(v) != 1 {
		t.Errorf("contractual = %v, want 1", v)
	}
}

// TestCompactForAI_DocscanContentStripped verifies that docscan entries
// have their Content field stripped, keeping only Path and Priority.
func TestCompactForAI_DocscanContentStripped(t *testing.T) {
	// Build payload with 3 docs, each with 10KB content (envelope format).
	bigContent := strings.Repeat("x", 10*1024)
	docscanJSON := mustMarshal(t, map[string]interface{}{
		"documents": []map[string]interface{}{
			{"path": "README.md", "content": bigContent, "priority": 2},
			{"path": "CONTRIBUTING.md", "content": bigContent, "priority": 3},
			{"path": "docs/ARCH.md", "content": bigContent, "priority": 3},
		},
		"api_coverage": nil,
	})

	payload := &ReportPayload{
		Docscan: docscanJSON,
		Errors:  PayloadErrors{},
	}

	data, err := payload.CompactForAI()
	if err != nil {
		t.Fatalf("CompactForAI: %v", err)
	}

	// Content must not appear in compact output.
	if strings.Contains(string(data), bigContent[:100]) {
		t.Error("compact output still contains docscan content")
	}

	// Parse docscan envelope.
	var m map[string]json.RawMessage
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}

	var docscanEnv map[string]json.RawMessage
	if err := json.Unmarshal(m["docscan"], &docscanEnv); err != nil {
		t.Fatalf("Unmarshal docscan envelope: %v", err)
	}

	var docs []map[string]interface{}
	if err := json.Unmarshal(docscanEnv["documents"], &docs); err != nil {
		t.Fatalf("Unmarshal docscan documents: %v", err)
	}

	if len(docs) != 3 {
		t.Fatalf("docscan documents length = %d, want 3", len(docs))
	}

	for i, doc := range docs {
		if _, ok := doc["content"]; ok {
			t.Errorf("doc[%d] still has content field", i)
		}
		if _, ok := doc["path"]; !ok {
			t.Errorf("doc[%d] missing path field", i)
		}
		if _, ok := doc["priority"]; !ok {
			t.Errorf("doc[%d] missing priority field", i)
		}
	}
}

func TestCompactForAI_DocscanAPICoveragePassthrough(t *testing.T) {
	bigContent := strings.Repeat("x", 10*1024)
	docscanJSON := mustMarshal(t, map[string]interface{}{
		"documents": []map[string]interface{}{
			{"path": "README.md", "content": bigContent, "priority": 2},
		},
		"api_coverage": map[string]interface{}{
			"total_symbols":      3,
			"documented_symbols": 2,
			"coverage_percent":   66.67,
			"source":             "doc_coverage",
			"undocumented": []map[string]interface{}{
				{"name": "add", "package": "math_utils"},
			},
			"stale_references":  []interface{}{},
			"code_block_issues": []interface{}{},
		},
	})

	payload := &ReportPayload{
		Docscan: docscanJSON,
		Errors:  PayloadErrors{},
	}

	data, err := payload.CompactForAI()
	if err != nil {
		t.Fatalf("CompactForAI: %v", err)
	}

	var m map[string]json.RawMessage
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}

	var docscanEnv map[string]json.RawMessage
	if err := json.Unmarshal(m["docscan"], &docscanEnv); err != nil {
		t.Fatalf("Unmarshal docscan envelope: %v", err)
	}

	if _, ok := docscanEnv["api_coverage"]; !ok {
		t.Fatal("api_coverage field missing from compact docscan envelope")
	}

	// api_coverage must round-trip unchanged (raw passthrough).
	var cov map[string]interface{}
	if err := json.Unmarshal(docscanEnv["api_coverage"], &cov); err != nil {
		t.Fatalf("Unmarshal api_coverage: %v", err)
	}
	if cov["total_symbols"] != float64(3) {
		t.Errorf("api_coverage total_symbols = %v, want 3", cov["total_symbols"])
	}
	if cov["source"] != "doc_coverage" {
		t.Errorf("api_coverage source = %v, want doc_coverage", cov["source"])
	}

	// documents content must still be stripped.
	if strings.Contains(string(docscanEnv["documents"]), bigContent[:100]) {
		t.Error("compact output still contains docscan content")
	}
}

// TestCompactForAI_DocscanEmpty verifies that an empty docscan array
// stays [] (not null) in compact output.
func TestCompactForAI_DocscanEmpty(t *testing.T) {
	payload := &ReportPayload{
		Docscan: json.RawMessage(`{"documents":[],"api_coverage":null}`),
		Errors:  PayloadErrors{},
	}

	data, err := payload.CompactForAI()
	if err != nil {
		t.Fatalf("CompactForAI: %v", err)
	}

	var m map[string]json.RawMessage
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}

	// Docscan should be an envelope with empty documents.
	var docscanEnv map[string]json.RawMessage
	if err := json.Unmarshal(m["docscan"], &docscanEnv); err != nil {
		t.Fatalf("Unmarshal docscan envelope: %v", err)
	}
	if string(docscanEnv["documents"]) != "[]" {
		t.Errorf("docscan.documents = %s, want []", docscanEnv["documents"])
	}
}

// TestCompactForAI_DocscanNil verifies that nil docscan stays null
// in compact output.
func TestCompactForAI_DocscanNil(t *testing.T) {
	payload := &ReportPayload{
		Docscan: nil,
		Errors:  PayloadErrors{},
	}

	data, err := payload.CompactForAI()
	if err != nil {
		t.Fatalf("CompactForAI: %v", err)
	}

	var m map[string]json.RawMessage
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}

	if string(m["docscan"]) != "null" {
		t.Errorf("docscan = %s, want null", m["docscan"])
	}
}

// TestCompactForAI_QualityGapsProjected verifies that contract coverage
// gaps are projected to self-contained objects (id/type/description) with
// no classification.
func TestCompactForAI_QualityGapsProjected(t *testing.T) {
	payload := buildFullPayload(t)
	data, err := payload.CompactForAI()
	if err != nil {
		t.Fatalf("CompactForAI: %v", err)
	}

	// Parse quality reports.
	reports := extractQualityReports(t, data)
	if len(reports) == 0 {
		t.Fatal("no quality reports in compact output")
	}

	cc, ok := reports[0]["contract_coverage"].(map[string]interface{})
	if !ok {
		t.Fatal("contract_coverage is not an object")
	}

	// Must have gaps (self-contained objects), not gap_ids.
	if _, ok := cc["gap_ids"]; ok {
		t.Error("compact quality still has 'gap_ids' field (should be 'gaps')")
	}
	gaps, ok := cc["gaps"].([]interface{})
	if !ok {
		t.Fatal("compact quality missing 'gaps' field")
	}
	if len(gaps) != 1 {
		t.Fatalf("gaps length = %d, want 1", len(gaps))
	}
	gap, ok := gaps[0].(map[string]interface{})
	if !ok {
		t.Fatal("gaps[0] is not an object")
	}
	if gap["id"] != "se-aabbccdd" {
		t.Errorf("gaps[0].id = %v, want se-aabbccdd", gap["id"])
	}
	if gap["type"] != "ErrorReturn" {
		t.Errorf("gaps[0].type = %v, want ErrorReturn", gap["type"])
	}
	if gap["description"] != "returns error" {
		t.Errorf("gaps[0].description = %v, want 'returns error'", gap["description"])
	}
	if _, ok := gap["classification"]; ok {
		t.Error("gap still has 'classification' field")
	}
}

// TestCompactForAI_QualityDiscardedReturnsProjected verifies that
// discarded returns are projected to self-contained objects.
func TestCompactForAI_QualityDiscardedReturnsProjected(t *testing.T) {
	payload := buildFullPayload(t)
	data, err := payload.CompactForAI()
	if err != nil {
		t.Fatalf("CompactForAI: %v", err)
	}

	reports := extractQualityReports(t, data)
	if len(reports) == 0 {
		t.Fatal("no quality reports in compact output")
	}

	cc, ok := reports[0]["contract_coverage"].(map[string]interface{})
	if !ok {
		t.Fatal("contract_coverage is not an object")
	}

	if _, ok := cc["discarded_return_ids"]; ok {
		t.Error("compact quality still has 'discarded_return_ids' field (should be 'discarded_returns')")
	}
	drs, ok := cc["discarded_returns"].([]interface{})
	if !ok {
		t.Fatal("compact quality missing 'discarded_returns' field")
	}
	if len(drs) != 1 {
		t.Fatalf("discarded_returns length = %d, want 1", len(drs))
	}
	dr, ok := drs[0].(map[string]interface{})
	if !ok {
		t.Fatal("discarded_returns[0] is not an object")
	}
	if dr["id"] != "se-11223344" {
		t.Errorf("discarded_returns[0].id = %v, want se-11223344", dr["id"])
	}
	if dr["type"] != "ReturnValue" {
		t.Errorf("discarded_returns[0].type = %v, want ReturnValue", dr["type"])
	}
	if _, ok := dr["classification"]; ok {
		t.Error("discarded return still has 'classification' field")
	}
}

// TestCompactForAI_QualityAmbiguousEffectsProjected verifies that
// ambiguous effects are projected to self-contained objects.
func TestCompactForAI_QualityAmbiguousEffectsProjected(t *testing.T) {
	payload := buildFullPayload(t)
	data, err := payload.CompactForAI()
	if err != nil {
		t.Fatalf("CompactForAI: %v", err)
	}

	reports := extractQualityReports(t, data)
	if len(reports) == 0 {
		t.Fatal("no quality reports in compact output")
	}

	if _, ok := reports[0]["ambiguous_effect_ids"]; ok {
		t.Error("compact quality still has 'ambiguous_effect_ids' field (should be 'ambiguous_effects')")
	}
	aes, ok := reports[0]["ambiguous_effects"].([]interface{})
	if !ok {
		t.Fatal("compact quality missing 'ambiguous_effects' field")
	}
	if len(aes) != 1 {
		t.Fatalf("ambiguous_effects length = %d, want 1", len(aes))
	}
	ae, ok := aes[0].(map[string]interface{})
	if !ok {
		t.Fatal("ambiguous_effects[0] is not an object")
	}
	if ae["id"] != "se-55667788" {
		t.Errorf("ambiguous_effects[0].id = %v, want se-55667788", ae["id"])
	}
	if ae["type"] != "LogWrite" {
		t.Errorf("ambiguous_effects[0].type = %v, want LogWrite", ae["type"])
	}
	if _, ok := ae["classification"]; ok {
		t.Error("ambiguous effect still has 'classification' field")
	}
}

// TestCompactForAI_QualityHintsPreserved verifies that gap_hints and
// discarded_return_hints are preserved in compact output.
func TestCompactForAI_QualityHintsPreserved(t *testing.T) {
	payload := buildFullPayload(t)
	data, err := payload.CompactForAI()
	if err != nil {
		t.Fatalf("CompactForAI: %v", err)
	}

	reports := extractQualityReports(t, data)
	if len(reports) == 0 {
		t.Fatal("no quality reports in compact output")
	}

	cc, ok := reports[0]["contract_coverage"].(map[string]interface{})
	if !ok {
		t.Fatal("contract_coverage is not an object")
	}

	gapHints, ok := cc["gap_hints"].([]interface{})
	if !ok {
		t.Fatal("compact quality missing 'gap_hints' field")
	}
	if len(gapHints) != 1 {
		t.Fatalf("gap_hints length = %d, want 1", len(gapHints))
	}
	hint, ok := gapHints[0].(string)
	if !ok || hint != "assert err != nil" {
		t.Errorf("gap_hints = %v, want [\"assert err != nil\"]", gapHints)
	}

	drHints, ok := cc["discarded_return_hints"].([]interface{})
	if !ok {
		t.Fatal("compact quality missing 'discarded_return_hints' field")
	}
	if len(drHints) != 1 {
		t.Fatalf("discarded_return_hints length = %d, want 1", len(drHints))
	}
	drHint, ok := drHints[0].(string)
	if !ok || drHint != "capture return value" {
		t.Errorf("discarded_return_hints = %v, want [\"capture return value\"]", drHints)
	}
}

// TestCompactForAI_QualityGapTargetsCarried pins task 4.3(d) (design
// D3/D5; QEX-FR-002's "Compact AI payload carries gap targets"
// scenario): projectContractCoverage copies per-gap attribution into the
// compact contract coverage as gap_targets — index-parallel to gaps,
// riding alongside gap_hints — in both quality_reports and the summary's
// worst_coverage_tests, and omits the key entirely when the source
// carries none (the Go-native shape) or an empty array.
func TestCompactForAI_QualityGapTargetsCarried(t *testing.T) {
	// buildQuality marshals a one-report quality output whose contract
	// coverage carries two gaps. gapTargets nil omits gap_targets; an
	// empty slice emits "gap_targets": []; a populated slice carries
	// index-parallel owners.
	buildQuality := func(gapTargets []map[string]interface{}) json.RawMessage {
		contractCoverage := map[string]interface{}{
			"percentage":        50.0,
			"covered_count":     1,
			"total_contractual": 2,
			"gaps": []map[string]interface{}{
				{"id": "se-aabbccdd", "type": "ErrorReturn", "tier": "P0",
					"location": "pkg/config.go:20", "description": "returns error",
					"target": "error"},
				{"id": "se-11223344", "type": "ReceiverMutation", "tier": "P0",
					"location": "pkg/store.go:25", "description": "mutates receiver",
					"target": "s"},
			},
			"gap_hints": []string{"assert err != nil", "assert s.saved"},
		}
		if gapTargets != nil {
			contractCoverage["gap_targets"] = gapTargets
		}
		report := map[string]interface{}{
			"test_function": "TestDoWork",
			"test_location": "pkg/work_test.go:15",
			"target_function": map[string]interface{}{
				"package": "github.com/example/pkg", "function": "DoWork",
				"signature": "func DoWork() error", "location": "pkg/work.go:10",
			},
			"contract_coverage": contractCoverage,
			"over_specification": map[string]interface{}{
				"count": 0, "ratio": 0.0,
				"incidental_assertions": []interface{}{},
				"suggestions":           []interface{}{},
			},
			"unmapped_assertions":            []interface{}{},
			"assertion_count":                3,
			"assertion_detection_confidence": 85,
		}
		return mustMarshal(t, map[string]interface{}{
			"quality_reports": []map[string]interface{}{report},
			"quality_summary": map[string]interface{}{
				"total_tests": 1, "average_contract_coverage": 50.0,
				"assertion_detection_confidence": 85,
				"worst_coverage_tests":           []map[string]interface{}{report},
			},
		})
	}

	gapTargets := []map[string]interface{}{
		{"package": "github.com/example/pkg", "function": "loadConfig",
			"signature": "func loadConfig() (*Config, error)", "location": "pkg/config.go:10"},
		{"package": "github.com/example/pkg", "function": "Save", "receiver": "*Store",
			"signature": "func (s *Store) Save() error", "location": "pkg/store.go:40"},
	}

	payload := &ReportPayload{Quality: buildQuality(gapTargets), Errors: PayloadErrors{}}
	data, err := payload.CompactForAI()
	if err != nil {
		t.Fatalf("CompactForAI: %v", err)
	}

	// quality_reports: gap_targets rides alongside gaps and gap_hints,
	// index-parallel, with each entry's identifying fields intact (the
	// data-model scenario's minimum: package, function, location).
	reports := extractQualityReports(t, data)
	if len(reports) == 0 {
		t.Fatal("no quality reports in compact output")
	}
	cc, ok := reports[0]["contract_coverage"].(map[string]interface{})
	if !ok {
		t.Fatal("contract_coverage is not an object")
	}
	gaps, ok := cc["gaps"].([]interface{})
	if !ok || len(gaps) != 2 {
		t.Fatalf("gaps = %v, want 2 projected gaps", cc["gaps"])
	}
	if _, ok := cc["gap_hints"]; !ok {
		t.Error("compact contract_coverage missing 'gap_hints' (gap_targets must ride alongside it)")
	}
	targets, ok := cc["gap_targets"].([]interface{})
	if !ok {
		t.Fatal("compact contract_coverage missing 'gap_targets'")
	}
	if len(targets) != len(gaps) {
		t.Fatalf("gap_targets length = %d, want %d (index-parallel to gaps)", len(targets), len(gaps))
	}
	first, ok := targets[0].(map[string]interface{})
	if !ok {
		t.Fatal("gap_targets[0] is not an object")
	}
	if first["package"] != "github.com/example/pkg" || first["function"] != "loadConfig" ||
		first["location"] != "pkg/config.go:10" {
		t.Errorf("gap_targets[0] = %v, want loadConfig at pkg/config.go:10", first)
	}
	second, ok := targets[1].(map[string]interface{})
	if !ok {
		t.Fatal("gap_targets[1] is not an object")
	}
	if second["function"] != "Save" || second["receiver"] != "*Store" ||
		second["location"] != "pkg/store.go:40" {
		t.Errorf("gap_targets[1] = %v, want (*Store).Save at pkg/store.go:40", second)
	}

	// The summary's worst_coverage_tests project through the same
	// projectContractCoverage, so they carry gap_targets too.
	var envelope struct {
		Quality struct {
			Summary struct {
				Worst []map[string]interface{} `json:"worst_coverage_tests"`
			} `json:"quality_summary"`
		} `json:"quality"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		t.Fatalf("unmarshal compact quality summary: %v", err)
	}
	if len(envelope.Quality.Summary.Worst) != 1 {
		t.Fatalf("worst_coverage_tests length = %d, want 1", len(envelope.Quality.Summary.Worst))
	}
	worstCC, ok := envelope.Quality.Summary.Worst[0]["contract_coverage"].(map[string]interface{})
	if !ok {
		t.Fatal("worst_coverage_tests[0].contract_coverage is not an object")
	}
	worstTargets, ok := worstCC["gap_targets"].([]interface{})
	if !ok {
		t.Fatal("compact worst_coverage_tests entry missing 'gap_targets'")
	}
	if len(worstTargets) != 2 {
		t.Errorf("worst gap_targets length = %d, want 2", len(worstTargets))
	}

	// Omitempty: no gap_targets (the Go-native shape) or an empty array
	// must omit the key from the compact output entirely.
	for name, quality := range map[string]json.RawMessage{
		"absent go-native shape": buildQuality(nil),
		"empty array":            buildQuality([]map[string]interface{}{}),
	} {
		payload := &ReportPayload{Quality: quality, Errors: PayloadErrors{}}
		data, err := payload.CompactForAI()
		if err != nil {
			t.Fatalf("%s: CompactForAI: %v", name, err)
		}
		reports := extractQualityReports(t, data)
		if len(reports) == 0 {
			t.Fatalf("%s: no quality reports in compact output", name)
		}
		cc, ok := reports[0]["contract_coverage"].(map[string]interface{})
		if !ok {
			t.Fatalf("%s: contract_coverage is not an object", name)
		}
		if _, ok := cc["gap_targets"]; ok {
			t.Errorf("%s: compact contract_coverage must omit 'gap_targets'", name)
		}
	}
}

// TestCompactForAI_QualitySameNameEqualCoverageLocationTieBreak pins
// the compact report sort's final tie-break arm (task 6.5 coverage
// ratchet): two quality reports with EQUAL contract coverage and the
// SAME test function name — the same-named-tests-in-different-files
// shape — must order by test location, so the compact payload stays
// deterministic and each report's projected gap content follows its own
// report through the sort.
func TestCompactForAI_QualitySameNameEqualCoverageLocationTieBreak(t *testing.T) {
	// buildQualityReport marshals one report: the same test function and
	// coverage percentage as its sibling, distinguished by test location
	// and gap ID.
	buildQualityReport := func(testLocation, gapID string) map[string]interface{} {
		return map[string]interface{}{
			"test_function": "TestShared",
			"test_location": testLocation,
			"target_function": map[string]interface{}{
				"package": "github.com/example/pkg", "function": "DoWork",
				"signature": "func DoWork() error", "location": "pkg/work.go:10",
			},
			"contract_coverage": map[string]interface{}{
				"percentage": 50.0, "covered_count": 1, "total_contractual": 2,
				"gaps": []map[string]interface{}{
					{"id": gapID, "type": "ErrorReturn", "tier": "P0",
						"location": "pkg/work.go:20", "description": "returns error",
						"target": "error"},
				},
				"gap_hints": []string{"assert err != nil"},
			},
			"over_specification": map[string]interface{}{
				"count": 0, "ratio": 0.0,
				"incidental_assertions": []interface{}{},
				"suggestions":           []interface{}{},
			},
			"unmapped_assertions":            []interface{}{},
			"assertion_count":                3,
			"assertion_detection_confidence": 85,
		}
	}

	// Input order is the REVERSE of the expected output order (the zzz
	// file before the aaa file), and the gap IDs are chosen so
	// ID-lexicographic order also disagrees — only the test-location
	// tie-break produces the pinned order.
	qualityJSON := mustMarshal(t, map[string]interface{}{
		"quality_reports": []map[string]interface{}{
			buildQualityReport("pkg/zzz_test.go:15", "se-11111111"),
			buildQualityReport("pkg/aaa_test.go:20", "se-99999999"),
		},
		"quality_summary": map[string]interface{}{
			"total_tests": 2, "average_contract_coverage": 50.0,
			"assertion_detection_confidence": 85,
		},
	})

	payload := &ReportPayload{Quality: qualityJSON, Errors: PayloadErrors{}}
	data, err := payload.CompactForAI()
	if err != nil {
		t.Fatalf("CompactForAI: %v", err)
	}

	reports := extractQualityReports(t, data)
	if len(reports) != 2 {
		t.Fatalf("compact quality reports = %d, want 2 (both carry gaps, so both are actionable)", len(reports))
	}

	// The pinned order: aaa before zzz — equal percentage and equal test
	// function fall through to the test-location tie-break.
	wantOrder := []struct{ location, gapID string }{
		{"pkg/aaa_test.go:20", "se-99999999"},
		{"pkg/zzz_test.go:15", "se-11111111"},
	}
	for i, want := range wantOrder {
		if reports[i]["test_location"] != want.location {
			t.Errorf("reports[%d].test_location = %v, want %v — equal-coverage same-named reports must order by test location",
				i, reports[i]["test_location"], want.location)
		}
		cc, ok := reports[i]["contract_coverage"].(map[string]interface{})
		if !ok {
			t.Fatalf("reports[%d].contract_coverage is not an object", i)
		}
		gaps, ok := cc["gaps"].([]interface{})
		if !ok || len(gaps) != 1 {
			t.Fatalf("reports[%d].gaps = %v, want 1 projected gap", i, cc["gaps"])
		}
		gap, _ := gaps[0].(map[string]interface{})
		if gap["id"] != want.gapID {
			t.Errorf("reports[%d].gaps[0].id = %v, want %v — each report's gap content must follow its own report through the sort",
				i, gap["id"], want.gapID)
		}
	}
}

// TestCompactForAI_QualityCrossRefResilience verifies that when
// classify is nil, quality gaps still produce IDs from the quality
// data alone (no cross-reference dependency).
func TestCompactForAI_QualityCrossRefResilience(t *testing.T) {
	payload := buildFullPayload(t)
	payload.Classify = nil // Simulate classify step failure.

	data, err := payload.CompactForAI()
	if err != nil {
		t.Fatalf("CompactForAI: %v", err)
	}

	reports := extractQualityReports(t, data)
	if len(reports) == 0 {
		t.Fatal("no quality reports in compact output")
	}

	cc, ok := reports[0]["contract_coverage"].(map[string]interface{})
	if !ok {
		t.Fatal("contract_coverage is not an object")
	}
	gaps, ok := cc["gaps"].([]interface{})
	if !ok {
		t.Fatal("compact quality missing 'gaps' when classify is nil")
	}
	if len(gaps) != 1 {
		t.Errorf("gaps length = %d, want 1 (resilient to nil classify)", len(gaps))
	}
}

// TestCompactForAI_ClassifyCountsOnly verifies that the compact classify
// output is a counts-only object (no results array), with the counts sourced
// from the top-level summary.
func TestCompactForAI_ClassifyCountsOnly(t *testing.T) {
	payload := buildFullPayload(t)
	data, err := payload.CompactForAI()
	if err != nil {
		t.Fatalf("CompactForAI: %v", err)
	}

	var m map[string]json.RawMessage
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}

	var classify map[string]interface{}
	if err := json.Unmarshal(m["classify"], &classify); err != nil {
		t.Fatalf("Unmarshal classify: %v", err)
	}

	// Results array must be absent.
	if _, ok := classify["results"]; ok {
		t.Error("compact classify still has 'results' field")
	}

	// Counts must be present and sourced from the top-level summary.
	contractual, ok := classify["contractual"].(float64)
	if !ok || int(contractual) != 1 {
		t.Errorf("classify contractual = %v, want 1", classify["contractual"])
	}
	ambiguous, ok := classify["ambiguous"].(float64)
	if !ok || int(ambiguous) != 1 {
		t.Errorf("classify ambiguous = %v, want 1", classify["ambiguous"])
	}
	incidental, ok := classify["incidental"].(float64)
	if !ok || int(incidental) != 0 {
		t.Errorf("classify incidental = %v, want 0", classify["incidental"])
	}
	version, ok := classify["version"].(string)
	if !ok || version != "dev" {
		t.Errorf("classify version = %v, want 'dev'", classify["version"])
	}
}

// TestCompactForAI_CRAPWorstOffendersPreserved verifies that worst_crap,
// worst_gaze_crap, and recommended_actions are preserved in the compact
// CRAP summary, while the full scores array is omitted.
func TestCompactForAI_CRAPWorstOffendersPreserved(t *testing.T) {
	payload := buildFullPayload(t)
	data, err := payload.CompactForAI()
	if err != nil {
		t.Fatalf("CompactForAI: %v", err)
	}

	s := string(data)
	if !strings.Contains(s, "worst_crap") {
		t.Error("compact CRAP missing 'worst_crap'")
	}
	if !strings.Contains(s, "worst_gaze_crap") {
		t.Error("compact CRAP missing 'worst_gaze_crap'")
	}
	if !strings.Contains(s, "recommended_actions") {
		t.Error("compact CRAP missing 'recommended_actions'")
	}

	// Verify other summary fields are preserved and scores is absent.
	var m map[string]json.RawMessage
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	var crapData map[string]json.RawMessage
	if err := json.Unmarshal(m["crap"], &crapData); err != nil {
		t.Fatalf("Unmarshal crap: %v", err)
	}
	if _, ok := crapData["scores"]; ok {
		t.Error("compact CRAP still contains 'scores' field")
	}
	var summary map[string]interface{}
	if err := json.Unmarshal(crapData["summary"], &summary); err != nil {
		t.Fatalf("Unmarshal crap summary: %v", err)
	}
	craploadVal, ok := summary["crapload"].(float64)
	if !ok || int(craploadVal) != 1 {
		t.Errorf("crap summary crapload = %v, want 1", summary["crapload"])
	}
}

// TestCompactForAI_QualitySummaryPreserved verifies that worst_coverage_tests
// is preserved in the compact quality summary.
func TestCompactForAI_QualitySummaryPreserved(t *testing.T) {
	payload := buildFullPayload(t)
	data, err := payload.CompactForAI()
	if err != nil {
		t.Fatalf("CompactForAI: %v", err)
	}

	if !strings.Contains(string(data), "worst_coverage_tests") {
		t.Error("compact quality missing 'worst_coverage_tests'")
	}

	// Verify quality summary scalar fields are preserved.
	var m map[string]json.RawMessage
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	var quality map[string]json.RawMessage
	if err := json.Unmarshal(m["quality"], &quality); err != nil {
		t.Fatalf("Unmarshal quality: %v", err)
	}
	var summary map[string]interface{}
	if err := json.Unmarshal(quality["quality_summary"], &summary); err != nil {
		t.Fatalf("Unmarshal quality summary: %v", err)
	}
	totalTests, ok := summary["total_tests"].(float64)
	if !ok || int(totalTests) != 1 {
		t.Errorf("quality summary total_tests = %v, want 1", summary["total_tests"])
	}
}

// TestCompactForAI_AllStepsFailed verifies that when all steps failed
// (all data fields nil, all error fields populated), CompactForAI
// produces valid JSON.
func TestCompactForAI_AllStepsFailed(t *testing.T) {
	crapErr := "crap failed"
	qualErr := "quality failed"
	classErr := "classify failed"
	docErr := "docscan failed"

	payload := &ReportPayload{
		CRAP:     nil,
		Quality:  nil,
		Classify: nil,
		Docscan:  nil,
		Errors: PayloadErrors{
			CRAP:     &crapErr,
			Quality:  &qualErr,
			Classify: &classErr,
			Docscan:  &docErr,
		},
	}

	data, err := payload.CompactForAI()
	if err != nil {
		t.Fatalf("CompactForAI: %v", err)
	}

	if !json.Valid(data) {
		t.Fatalf("invalid JSON from all-failed payload: %s", data)
	}

	var m map[string]json.RawMessage
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}

	// Data fields must be null.
	for _, key := range []string{"crap", "quality", "classify", "docscan"} {
		if string(m[key]) != "null" {
			t.Errorf("%s = %s, want null", key, m[key])
		}
	}

	// Errors must be populated.
	var errs map[string]interface{}
	if err := json.Unmarshal(m["errors"], &errs); err != nil {
		t.Fatalf("Unmarshal errors: %v", err)
	}
	for _, key := range []string{"crap", "quality", "classify", "docscan"} {
		if errs[key] == nil {
			t.Errorf("errors.%s should be non-null", key)
		}
	}
}

// TestCompactForAI_StepFailurePreserved verifies that when a single
// step fails (Quality nil with error), the quality field is null and
// the error is present, while other fields are compacted normally.
func TestCompactForAI_StepFailurePreserved(t *testing.T) {
	qualErr := "SSA construction failed"
	payload := buildFullPayload(t)
	payload.Quality = nil
	payload.Errors.Quality = &qualErr

	data, err := payload.CompactForAI()
	if err != nil {
		t.Fatalf("CompactForAI: %v", err)
	}

	var m map[string]json.RawMessage
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}

	if string(m["quality"]) != "null" {
		t.Errorf("quality = %s, want null", m["quality"])
	}

	// CRAP should still be compacted (not null).
	if string(m["crap"]) == "null" {
		t.Error("crap should not be null when only quality failed")
	}

	// Error should be present.
	var errs map[string]interface{}
	if err := json.Unmarshal(m["errors"], &errs); err != nil {
		t.Fatalf("Unmarshal errors: %v", err)
	}
	qualErrVal, ok := errs["quality"].(string)
	if !ok {
		t.Fatal("errors.quality should be a non-null string")
	}
	if qualErrVal != qualErr {
		t.Errorf("errors.quality = %v, want %q", qualErrVal, qualErr)
	}
}

// TestCompactForAI_SizeBudget verifies that a synthetic payload with
// ~2000 functions, ~1500 test-target pairs, and ~5000 side effects
// compacts under 300KB.
func TestCompactForAI_SizeBudget(t *testing.T) {
	// Build a large CRAP section with 2000 scores.
	scores := make([]map[string]interface{}, 2000)
	for i := range scores {
		scores[i] = map[string]interface{}{
			"package":  fmt.Sprintf("github.com/example/pkg%d", i),
			"function": fmt.Sprintf("Func%d", i),
			"file":     fmt.Sprintf("pkg%d/file.go", i),
			"line":     i + 1, "complexity": 5 + (i % 20),
			"line_coverage": 50.0 + float64(i%50),
			"crap":          10.0 + float64(i%30),
		}
	}
	crapJSON := mustMarshal(t, map[string]interface{}{
		"scores": scores,
		"summary": map[string]interface{}{
			"total_functions": 2000, "avg_complexity": 15.0,
			"avg_line_coverage": 75.0, "avg_crap": 20.0,
			"crapload": 50, "crap_threshold": 15.0,
			"worst_crap":          scores[:10],
			"worst_gaze_crap":     scores[:10],
			"recommended_actions": scores[:20],
		},
	})

	// Build quality with 1500 test-target pairs, each with gaps.
	qualReports := make([]map[string]interface{}, 1500)
	for i := range qualReports {
		qualReports[i] = map[string]interface{}{
			"test_function": fmt.Sprintf("TestFunc%d", i),
			"test_location": fmt.Sprintf("pkg/file_test.go:%d", i+1),
			"target_function": map[string]interface{}{
				"package":   fmt.Sprintf("github.com/example/pkg%d", i),
				"function":  fmt.Sprintf("Func%d", i),
				"signature": fmt.Sprintf("func Func%d() error", i),
				"location":  fmt.Sprintf("pkg/file.go:%d", i+1),
			},
			"contract_coverage": map[string]interface{}{
				"percentage": 50.0, "covered_count": 1, "total_contractual": 2,
				"gaps": []map[string]interface{}{
					{"id": fmt.Sprintf("se-%08x", i), "type": "ErrorReturn",
						"tier": "P0", "location": fmt.Sprintf("pkg/file.go:%d", i+10),
						"description": "returns error", "target": "error"},
				},
				"gap_hints":         []string{"assert err"},
				"discarded_returns": []interface{}{},
			},
			"over_specification": map[string]interface{}{
				"count": 0, "ratio": 0.0,
				"incidental_assertions": []interface{}{},
				"suggestions":           []interface{}{},
			},
			"ambiguous_effects":              []interface{}{},
			"unmapped_assertions":            []interface{}{},
			"assertion_count":                2,
			"assertion_detection_confidence": 90,
			"metadata": map[string]interface{}{
				"gaze_version": "dev", "language": "go", "language_version": "go1.24",
				"duration_ms": 10, "warnings": []interface{}{},
			},
		}
	}
	qualityJSON := mustMarshal(t, map[string]interface{}{
		"quality_reports": qualReports,
		"quality_summary": map[string]interface{}{
			"total_tests": 1500, "average_contract_coverage": 50.0,
			"total_over_specifications":      0,
			"assertion_detection_confidence": 90,
			"ssa_degraded":                   false,
			"worst_coverage_tests":           qualReports[:5],
		},
	})

	// Build docscan with 30 docs, each with 10KB content (envelope format).
	docs := make([]map[string]interface{}, 30)
	bigContent := strings.Repeat("Documentation content. ", 500) // ~11KB
	for i := range docs {
		docs[i] = map[string]interface{}{
			"path":     fmt.Sprintf("docs/doc%d.md", i),
			"content":  bigContent,
			"priority": 3,
		}
	}
	docscanJSON := mustMarshal(t, map[string]interface{}{
		"documents":    docs,
		"api_coverage": nil,
	})

	// Classify with 5000 results, each with 3 signals.
	classifyResults := make([]map[string]interface{}, 5000)
	for i := range classifyResults {
		classifyResults[i] = map[string]interface{}{
			"target": map[string]interface{}{
				"package":   fmt.Sprintf("github.com/example/pkg%d", i),
				"function":  fmt.Sprintf("Func%d", i),
				"signature": fmt.Sprintf("func Func%d() error", i),
				"location":  fmt.Sprintf("pkg/file.go:%d", i+1),
			},
			"side_effects": []map[string]interface{}{
				{
					"id": fmt.Sprintf("se-%08x", i), "type": "ErrorReturn",
					"tier": "P0", "location": fmt.Sprintf("pkg/file.go:%d", i+10),
					"description": "returns error", "target": "error",
					"classification": map[string]interface{}{
						"label": "contractual", "confidence": 90,
						"signals": []map[string]interface{}{
							{"source": "interface", "weight": 25},
							{"source": "naming", "weight": 15},
							{"source": "godoc", "weight": 20,
								"source_file": "pkg/file.go",
								"excerpt":     "Returns an error when the operation fails",
								"reasoning":   "GoDoc explicitly documents error return"},
						},
						"reasoning": "error return is contractual",
					},
				},
			},
			"metadata": map[string]interface{}{
				"gaze_version": "dev", "language": "go", "language_version": "go1.24",
				"duration_ms": 10, "warnings": []interface{}{},
			},
		}
	}
	classifyJSON := mustMarshal(t, map[string]interface{}{
		"version": "dev",
		"results": classifyResults,
	})

	payload := &ReportPayload{
		Summary:  ReportSummary{CRAPload: intPtr(50), GazeCRAPload: intPtr(10), AvgContractCoverage: intPtr(50)},
		CRAP:     crapJSON,
		Quality:  qualityJSON,
		Classify: classifyJSON,
		Docscan:  docscanJSON,
		Errors:   PayloadErrors{},
	}

	// Verify full marshal is large.
	fullData, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	t.Logf("Full payload size: %d bytes", len(fullData))

	// Compact must be under 300KB.
	compactData, err := payload.CompactForAI()
	if err != nil {
		t.Fatalf("CompactForAI: %v", err)
	}
	t.Logf("Compact payload size: %d bytes", len(compactData))

	if len(compactData) > 300*1024 {
		t.Errorf("compact payload = %d bytes, want <= %d bytes (300KB)",
			len(compactData), 300*1024)
	}

	// Compact must be significantly smaller than full.
	if len(compactData) >= len(fullData) {
		t.Errorf("compact (%d) should be smaller than full (%d)",
			len(compactData), len(fullData))
	}
}

// TestCompactForAI_QualityReportsBounded verifies that the compact quality
// output caps quality_reports at qualityReportCap and includes only
// actionable reports (those with gaps, discarded returns, ambiguous
// effects, or unmapped assertions).
func TestCompactForAI_QualityReportsBounded(t *testing.T) {
	const total = qualityReportCap + 10 // 60 reports: 55 actionable, 5 non-actionable.

	reports := make([]map[string]interface{}, total)
	for i := 0; i < total; i++ {
		contractCoverage := map[string]interface{}{
			"percentage": 100.0 - float64(i), "covered_count": 1, "total_contractual": 2,
			"gaps":              []interface{}{},
			"discarded_returns": []interface{}{},
		}
		report := map[string]interface{}{
			"test_function": fmt.Sprintf("TestFunc%d", i),
			"test_location": fmt.Sprintf("pkg/file_test.go:%d", i+1),
			"target_function": map[string]interface{}{
				"package": "pkg", "function": fmt.Sprintf("Func%d", i),
				"signature": "func()", "location": fmt.Sprintf("pkg/file.go:%d", i+1),
			},
			"contract_coverage":              contractCoverage,
			"over_specification":             map[string]interface{}{"count": 0, "ratio": 0.0},
			"ambiguous_effects":              []interface{}{},
			"unmapped_assertions":            []interface{}{},
			"assertion_count":                0,
			"assertion_detection_confidence": 0,
			"metadata":                       map[string]interface{}{"gaze_version": "dev", "language": "go"},
		}
		// Make the first (total-5) actionable by giving them a coverage gap.
		if i < total-5 {
			contractCoverage["gaps"] = []map[string]interface{}{
				{"id": fmt.Sprintf("se-%08x", i), "type": "ErrorReturn", "tier": "P0", "location": "pkg/file.go:10", "description": "returns error", "target": "error"},
			}
		}
		reports[i] = report
	}

	qualityJSON := mustMarshal(t, map[string]interface{}{
		"quality_reports": reports,
		"quality_summary": map[string]interface{}{
			"total_tests": total, "average_contract_coverage": 50.0,
			"total_over_specifications":      0,
			"assertion_detection_confidence": 0,
			"ssa_degraded":                   false,
		},
	})

	payload := &ReportPayload{Quality: qualityJSON, Errors: PayloadErrors{}}
	data, err := payload.CompactForAI()
	if err != nil {
		t.Fatalf("CompactForAI: %v", err)
	}

	compacted := extractQualityReports(t, data)
	if len(compacted) != qualityReportCap {
		t.Fatalf("quality_reports length = %d, want %d", len(compacted), qualityReportCap)
	}
	for i, r := range compacted {
		cc, ok := r["contract_coverage"].(map[string]interface{})
		if !ok {
			t.Fatalf("report %d: contract_coverage missing", i)
		}
		gaps, _ := cc["gaps"].([]interface{})
		if len(gaps) == 0 {
			t.Errorf("report %d: non-actionable report included (no gaps)", i)
		}
	}
}

// TestCompactForAI_FullMarshalUnchanged verifies that json.Marshal on
// the same payload still produces the full output with content, signals,
// and worst offender lists — CompactForAI does not mutate the payload.
func TestCompactForAI_FullMarshalUnchanged(t *testing.T) {
	payload := buildFullPayload(t)

	// Capture full marshal before compact.
	fullBefore, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("json.Marshal (before): %v", err)
	}

	// Run compact.
	_, err = payload.CompactForAI()
	if err != nil {
		t.Fatalf("CompactForAI: %v", err)
	}

	// Full marshal after compact must be identical.
	fullAfter, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("json.Marshal (after): %v", err)
	}

	if string(fullBefore) != string(fullAfter) {
		t.Error("json.Marshal output changed after CompactForAI — payload was mutated")
	}

	// Verify full output still contains content, signals, worst lists.
	s := string(fullAfter)
	if !strings.Contains(s, "content") {
		t.Error("full marshal missing 'content' (docscan)")
	}
	if !strings.Contains(s, "signals") {
		t.Error("full marshal missing 'signals' (classify)")
	}
	if !strings.Contains(s, "worst_crap") {
		t.Error("full marshal missing 'worst_crap' (CRAP)")
	}
}

// TestProjectSideEffects verifies the nil/empty/populated behavior of
// projectSideEffects, which must preserve the distinction between nil
// (JSON null) and empty (JSON []) slices and project id/type/tier/
// location/description/target while omitting classification.
func TestProjectSideEffects(t *testing.T) {
	tests := []struct {
		name   string
		input  []taxonomy.SideEffect
		wantNl bool // true = expect nil result (vs non-nil empty)
	}{
		{
			name:   "nil input returns nil output",
			input:  nil,
			wantNl: true,
		},
		{
			name:   "empty slice returns empty non-nil slice",
			input:  []taxonomy.SideEffect{},
			wantNl: false,
		},
		{
			name: "populated slice projects fields",
			input: []taxonomy.SideEffect{
				{
					ID:          "se-aabbccdd",
					Type:        taxonomy.ErrorReturn,
					Tier:        taxonomy.TierP0,
					Location:    "file.go:42",
					Description: "returns error",
					Target:      "DoThing",
				},
			},
			wantNl: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := projectSideEffects(tt.input)

			// Check nil vs non-nil distinction.
			if tt.wantNl {
				if got != nil {
					t.Fatalf("projectSideEffects(%v) = %v, want nil", tt.input, got)
				}
				return
			}
			if got == nil {
				t.Fatalf("projectSideEffects(%v) = nil, want non-nil empty slice", tt.input)
			}

			// Check length.
			if len(got) != len(tt.input) {
				t.Fatalf("projectSideEffects length = %d, want %d", len(got), len(tt.input))
			}

			if len(tt.input) == 0 {
				return
			}

			// Check field projection for the populated element.
			want := tt.input[0]
			if got[0].ID != want.ID {
				t.Errorf("got[0].ID = %q, want %q", got[0].ID, want.ID)
			}
			if got[0].Type != want.Type {
				t.Errorf("got[0].Type = %q, want %q", got[0].Type, want.Type)
			}
			if got[0].Tier != want.Tier {
				t.Errorf("got[0].Tier = %q, want %q", got[0].Tier, want.Tier)
			}
			if got[0].Location != want.Location {
				t.Errorf("got[0].Location = %q, want %q", got[0].Location, want.Location)
			}
			if got[0].Description != want.Description {
				t.Errorf("got[0].Description = %q, want %q", got[0].Description, want.Description)
			}
			if got[0].Target != want.Target {
				t.Errorf("got[0].Target = %q, want %q", got[0].Target, want.Target)
			}
		})
	}
}

// TestRunTextPath_CompactPayloadReceived verifies that the compact payload
// produced by CompactForAI is what the AI adapter actually receives when
// runTextPath is called. This is an integration test between the compact
// encoding and the text path plumbing.
func TestRunTextPath_CompactPayloadReceived(t *testing.T) {
	payload := buildFullPayload(t)

	fa := &FakeAdapter{Response: validAnswerJSON}
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	opts := RunnerOptions{
		Format:  "text",
		Adapter: fa,
		Stdout:  &stdout,
		Stderr:  &stderr,
	}

	err := runTextPath(payload, opts)
	if err != nil {
		t.Fatalf("runTextPath: %v", err)
	}

	// FakeAdapter must have been called exactly once.
	if len(fa.Calls) != 1 {
		t.Fatalf("expected 1 adapter call, got %d", len(fa.Calls))
	}

	adapterPayload := fa.Calls[0].Payload

	// The adapter payload must be valid JSON.
	if !json.Valid(adapterPayload) {
		t.Fatalf("adapter received invalid JSON: %s", adapterPayload)
	}

	// Parse into a generic map for field assertions.
	var m map[string]json.RawMessage
	if err := json.Unmarshal(adapterPayload, &m); err != nil {
		t.Fatalf("Unmarshal adapter payload: %v", err)
	}

	// Assertion 1: no "content" in docscan document entries.
	var docscanEnv map[string]json.RawMessage
	if err := json.Unmarshal(m["docscan"], &docscanEnv); err != nil {
		t.Fatalf("Unmarshal docscan envelope: %v", err)
	}
	var docs []map[string]interface{}
	if err := json.Unmarshal(docscanEnv["documents"], &docs); err != nil {
		t.Fatalf("Unmarshal docscan documents: %v", err)
	}
	for i, doc := range docs {
		if _, ok := doc["content"]; ok {
			t.Errorf("docscan[%d] still has 'content' field in adapter payload", i)
		}
	}

	// Assertion 2: classify is counts-only (no "results" array).
	var classify map[string]interface{}
	if err := json.Unmarshal(m["classify"], &classify); err != nil {
		t.Fatalf("Unmarshal classify: %v", err)
	}
	if _, ok := classify["results"]; ok {
		t.Error("classify still has 'results' in adapter payload")
	}
	if _, ok := classify["contractual"]; !ok {
		t.Error("classify missing 'contractual' count in adapter payload")
	}

	// Assertion 3: "worst_crap" present and "scores" absent in CRAP summary.
	if !strings.Contains(string(m["crap"]), `"worst_crap"`) {
		t.Error("CRAP section missing 'worst_crap' in adapter payload")
	}
	if strings.Contains(string(m["crap"]), `"scores"`) {
		t.Error("CRAP section still contains 'scores' in adapter payload")
	}

	// Assertion 4: "summary" key present at top level.
	if _, ok := m["summary"]; !ok {
		t.Error("adapter payload missing top-level 'summary' key")
	}
}

// TestCompactForAI_MalformedInput verifies that CompactForAI returns a
// descriptive error when a section contains malformed JSON, and that the
// error message identifies which section failed.
func TestCompactForAI_MalformedInput(t *testing.T) {
	malformed := json.RawMessage(`{not valid json}`)

	tests := []struct {
		name    string
		payload *ReportPayload
		wantSub string // substring expected in error message
	}{
		{
			name: "malformed CRAP",
			payload: &ReportPayload{
				CRAP:   malformed,
				Errors: PayloadErrors{},
			},
			wantSub: "CRAP",
		},
		{
			name: "malformed quality",
			payload: &ReportPayload{
				Quality: malformed,
				Errors:  PayloadErrors{},
			},
			wantSub: "quality",
		},
		{
			name: "malformed classify",
			payload: &ReportPayload{
				Classify: malformed,
				Errors:   PayloadErrors{},
			},
			wantSub: "classify",
		},
		{
			name: "malformed docscan",
			payload: &ReportPayload{
				Docscan: malformed,
				Errors:  PayloadErrors{},
			},
			wantSub: "docscan",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := tt.payload.CompactForAI()
			if err == nil {
				t.Fatalf("CompactForAI with malformed %s: expected error, got nil", tt.name)
			}
			errMsg := err.Error()
			// Error message must identify the section that failed.
			// The compact.go wraps errors with section context like
			// "compacting CRAP:", "compacting quality:", etc.
			if !strings.Contains(strings.ToLower(errMsg), strings.ToLower(tt.wantSub)) {
				t.Errorf("error %q does not contain section name %q", errMsg, tt.wantSub)
			}
		})
	}
}

// extractQualityReports parses the compact JSON and returns the
// quality_reports array as generic maps.
func extractQualityReports(t *testing.T, data []byte) []map[string]interface{} {
	t.Helper()

	var m map[string]json.RawMessage
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("Unmarshal top-level: %v", err)
	}

	var quality map[string]json.RawMessage
	if err := json.Unmarshal(m["quality"], &quality); err != nil {
		t.Fatalf("Unmarshal quality: %v", err)
	}

	var reports []map[string]interface{}
	if err := json.Unmarshal(quality["quality_reports"], &reports); err != nil {
		t.Fatalf("Unmarshal quality_reports: %v", err)
	}

	return reports
}

func TestCompactForAI_MetadataAndAssessment(t *testing.T) {
	payload := buildFullPayload(t)
	payload.Metadata = ReportMetadata{
		ModulePath:  "github.com/example/project",
		Branch:      "main",
		GazeVersion: "v2.4.0",
		Date:        "2026-11-01",
		Sections:    AllSections().List(),
	}
	assessment := Assess(payload)
	payload.Assessment = &assessment

	data, err := payload.CompactForAI()
	if err != nil {
		t.Fatalf("CompactForAI: %v", err)
	}

	var compact struct {
		Metadata   ReportMetadata `json:"metadata"`
		Assessment *Assessment    `json:"assessment"`
	}
	if err := json.Unmarshal(data, &compact); err != nil {
		t.Fatalf("Unmarshal compact payload: %v", err)
	}

	if compact.Metadata.ModulePath != payload.Metadata.ModulePath {
		t.Errorf("metadata.module_path = %q, want %q", compact.Metadata.ModulePath, payload.Metadata.ModulePath)
	}
	if compact.Metadata.GazeVersion != payload.Metadata.GazeVersion {
		t.Errorf("metadata.gaze_version = %q, want %q", compact.Metadata.GazeVersion, payload.Metadata.GazeVersion)
	}
	if compact.Assessment == nil {
		t.Fatal("assessment is missing from the compact payload")
	}
	if compact.Assessment.RubricVersion != rubricVersion {
		t.Errorf("assessment.rubric_version = %q, want %q", compact.Assessment.RubricVersion, rubricVersion)
	}
	if got := len(compact.Assessment.Scorecard); got != 5 {
		t.Errorf("assessment.scorecard has %d rows, want 5", got)
	}
	if got := len(compact.Assessment.Recommendations); got > maxRecommendations {
		t.Errorf("assessment.recommendations has %d items, want at most %d", got, maxRecommendations)
	}
}
