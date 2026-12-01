package adapter

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/unbound-force/gaze/v2/internal/protocol"
	"github.com/unbound-force/gaze/v2/internal/taxonomy"
)

// ---------------------------------------------------------------------------
// BuildQualityFromMappings tests (table-driven)
// ---------------------------------------------------------------------------

func TestBuildQualityFromMappings(t *testing.T) {
	// Helper to create classified side effects.
	contractual := func(id, typ string) taxonomy.SideEffect {
		return taxonomy.SideEffect{
			ID:   id,
			Type: taxonomy.SideEffectType(typ),
			Classification: &taxonomy.Classification{
				Label:      taxonomy.Contractual,
				Confidence: 90,
			},
		}
	}
	incidental := func(id, typ string) taxonomy.SideEffect {
		return taxonomy.SideEffect{
			ID:   id,
			Type: taxonomy.SideEffectType(typ),
			Classification: &taxonomy.Classification{
				Label:      taxonomy.Incidental,
				Confidence: 90,
			},
		}
	}
	ambiguous := func(id, typ string) taxonomy.SideEffect {
		return taxonomy.SideEffect{
			ID:   id,
			Type: taxonomy.SideEffectType(typ),
			Classification: &taxonomy.Classification{
				Label:      taxonomy.Ambiguous,
				Confidence: 55,
			},
		}
	}
	unclassified := func(id, typ string) taxonomy.SideEffect {
		return taxonomy.SideEffect{
			ID:   id,
			Type: taxonomy.SideEffectType(typ),
		}
	}

	t.Run("full classification with contract coverage and over-specification", func(t *testing.T) {
		results := []taxonomy.AnalysisResult{
			{
				Target: taxonomy.FunctionTarget{
					Package:  "math_utils",
					Function: "multiply",
					Location: "math_utils.py:10",
				},
				SideEffects: []taxonomy.SideEffect{
					contractual("se-001", "ReturnValue"),
					contractual("se-002", "ErrorReturn"),
					incidental("se-003", "LogOutput"),
				},
			},
		}
		mappings := []protocol.AssertionMappingData{
			{
				TestFunction:      "test_multiply",
				TestFile:          "tests/test_math.py",
				AssertionLocation: "tests/test_math.py:15",
				AssertionType:     "equality",
				TargetFunction:    "multiply",
				TargetPackage:     "math_utils",
				SideEffectType:    "ReturnValue",
				Confidence:        80,
			},
			{
				TestFunction:      "test_multiply",
				TestFile:          "tests/test_math.py",
				AssertionLocation: "tests/test_math.py:16",
				AssertionType:     "equality",
				TargetFunction:    "multiply",
				TargetPackage:     "math_utils",
				SideEffectType:    "LogOutput",
				Confidence:        70,
			},
		}

		reports, summary := BuildQualityFromMappings(mappings, results, nil)

		if len(reports) != 1 {
			t.Fatalf("got %d reports, want 1", len(reports))
		}
		r := reports[0]
		if r.TestFunction != "test_multiply" {
			t.Errorf("TestFunction = %q, want %q", r.TestFunction, "test_multiply")
		}
		// Contract coverage: 1 of 2 contractual effects covered (ReturnValue asserted, ErrorReturn not)
		if r.ContractCoverage.Percentage != 50 {
			t.Errorf("ContractCoverage.Percentage = %v, want 50", r.ContractCoverage.Percentage)
		}
		if r.ContractCoverage.CoveredCount != 1 {
			t.Errorf("CoveredCount = %d, want 1", r.ContractCoverage.CoveredCount)
		}
		if r.ContractCoverage.TotalContractual != 2 {
			t.Errorf("TotalContractual = %d, want 2", r.ContractCoverage.TotalContractual)
		}
		// Over-specification: 1 assertion on incidental effect (LogOutput)
		if r.OverSpecification.Count != 1 {
			t.Errorf("OverSpecification.Count = %d, want 1", r.OverSpecification.Count)
		}
		if r.AssertionCount != 2 {
			t.Errorf("AssertionCount = %d, want 2", r.AssertionCount)
		}
		if r.AssertionDetectionConfidence != 100 {
			t.Errorf("AssertionDetectionConfidence = %d, want 100", r.AssertionDetectionConfidence)
		}

		// Summary
		if summary.TotalTests != 1 {
			t.Errorf("summary.TotalTests = %d, want 1", summary.TotalTests)
		}
		if summary.AverageContractCoverage != 50 {
			t.Errorf("summary.AverageContractCoverage = %v, want 50", summary.AverageContractCoverage)
		}
		if summary.TotalOverSpecifications != 1 {
			t.Errorf("summary.TotalOverSpecifications = %d, want 1", summary.TotalOverSpecifications)
		}
		if summary.ClassificationCounts == nil {
			t.Fatal("summary.ClassificationCounts = nil, want non-nil")
		}
		if summary.ClassificationCounts.Contractual != 2 ||
			summary.ClassificationCounts.Incidental != 1 ||
			summary.ClassificationCounts.Ambiguous != 0 {
			t.Errorf("summary.ClassificationCounts = %+v, want 2/1/0", summary.ClassificationCounts)
		}
	})

	t.Run("no mappings produces empty report", func(t *testing.T) {
		results := []taxonomy.AnalysisResult{
			{
				Target: taxonomy.FunctionTarget{Package: "pkg", Function: "fn"},
				SideEffects: []taxonomy.SideEffect{
					contractual("se-001", "ReturnValue"),
				},
			},
		}

		reports, summary := BuildQualityFromMappings(nil, results, nil)

		if len(reports) != 0 {
			t.Fatalf("got %d reports, want 0", len(reports))
		}
		if summary.TotalTests != 0 {
			t.Errorf("summary.TotalTests = %d, want 0", summary.TotalTests)
		}
	})

	t.Run("empty mappings slice produces empty report", func(t *testing.T) {
		results := []taxonomy.AnalysisResult{
			{
				Target: taxonomy.FunctionTarget{Package: "pkg", Function: "fn"},
				SideEffects: []taxonomy.SideEffect{
					contractual("se-001", "ReturnValue"),
				},
			},
		}

		reports, summary := BuildQualityFromMappings([]protocol.AssertionMappingData{}, results, nil)

		if len(reports) != 0 {
			t.Fatalf("got %d reports, want 0", len(reports))
		}
		if summary.TotalTests != 0 {
			t.Errorf("summary.TotalTests = %d, want 0", summary.TotalTests)
		}
	})

	t.Run("unclassified effects treated as contractual", func(t *testing.T) {
		results := []taxonomy.AnalysisResult{
			{
				Target: taxonomy.FunctionTarget{Package: "pkg", Function: "fn"},
				SideEffects: []taxonomy.SideEffect{
					unclassified("se-001", "ReturnValue"),
					unclassified("se-002", "ErrorReturn"),
				},
			},
		}
		mappings := []protocol.AssertionMappingData{
			{
				TestFunction:   "test_fn",
				TestFile:       "test.py",
				TargetFunction: "fn",
				TargetPackage:  "pkg",
				SideEffectType: "ReturnValue",
				Confidence:     80,
			},
		}

		reports, _ := BuildQualityFromMappings(mappings, results, nil)

		if len(reports) != 1 {
			t.Fatalf("got %d reports, want 1", len(reports))
		}
		// 1 of 2 unclassified (= contractual) effects covered
		if reports[0].ContractCoverage.Percentage != 50 {
			t.Errorf("ContractCoverage.Percentage = %v, want 50", reports[0].ContractCoverage.Percentage)
		}
		if reports[0].ContractCoverage.TotalContractual != 2 {
			t.Errorf("TotalContractual = %d, want 2", reports[0].ContractCoverage.TotalContractual)
		}
	})

	t.Run("multiple test functions produce separate reports", func(t *testing.T) {
		results := []taxonomy.AnalysisResult{
			{
				Target: taxonomy.FunctionTarget{Package: "pkg", Function: "fn"},
				SideEffects: []taxonomy.SideEffect{
					contractual("se-001", "ReturnValue"),
				},
			},
		}
		mappings := []protocol.AssertionMappingData{
			{
				TestFunction:   "test_fn_basic",
				TestFile:       "test.py",
				TargetFunction: "fn",
				TargetPackage:  "pkg",
				SideEffectType: "ReturnValue",
				Confidence:     90,
			},
			{
				TestFunction:   "test_fn_edge",
				TestFile:       "test.py",
				TargetFunction: "fn",
				TargetPackage:  "pkg",
				SideEffectType: "ReturnValue",
				Confidence:     85,
			},
		}

		reports, summary := BuildQualityFromMappings(mappings, results, nil)

		if len(reports) != 2 {
			t.Fatalf("got %d reports, want 2", len(reports))
		}
		// Reports sorted by test function name
		if reports[0].TestFunction != "test_fn_basic" {
			t.Errorf("reports[0].TestFunction = %q, want %q", reports[0].TestFunction, "test_fn_basic")
		}
		if reports[1].TestFunction != "test_fn_edge" {
			t.Errorf("reports[1].TestFunction = %q, want %q", reports[1].TestFunction, "test_fn_edge")
		}
		if summary.TotalTests != 2 {
			t.Errorf("summary.TotalTests = %d, want 2", summary.TotalTests)
		}
		// Both tests cover the same function's effect → 100% each
		if summary.AverageContractCoverage != 100 {
			t.Errorf("summary.AverageContractCoverage = %v, want 100", summary.AverageContractCoverage)
		}
	})

	t.Run("ambiguous effects excluded from contract coverage", func(t *testing.T) {
		results := []taxonomy.AnalysisResult{
			{
				Target: taxonomy.FunctionTarget{Package: "pkg", Function: "fn"},
				SideEffects: []taxonomy.SideEffect{
					contractual("se-001", "ReturnValue"),
					ambiguous("se-002", "MapMutation"),
				},
			},
		}
		mappings := []protocol.AssertionMappingData{
			{
				TestFunction:   "test_fn",
				TestFile:       "test.py",
				TargetFunction: "fn",
				TargetPackage:  "pkg",
				SideEffectType: "ReturnValue",
				Confidence:     80,
			},
		}

		reports, _ := BuildQualityFromMappings(mappings, results, nil)

		if len(reports) != 1 {
			t.Fatalf("got %d reports, want 1", len(reports))
		}
		// Ambiguous effect excluded → 1 contractual, 1 covered = 100%
		if reports[0].ContractCoverage.Percentage != 100 {
			t.Errorf("ContractCoverage.Percentage = %v, want 100", reports[0].ContractCoverage.Percentage)
		}
		if len(reports[0].AmbiguousEffects) != 1 {
			t.Errorf("AmbiguousEffects = %d, want 1", len(reports[0].AmbiguousEffects))
		}
	})

	t.Run("worst coverage tests in summary", func(t *testing.T) {
		results := []taxonomy.AnalysisResult{
			{
				Target: taxonomy.FunctionTarget{Package: "pkg", Function: "fn"},
				SideEffects: []taxonomy.SideEffect{
					contractual("se-001", "ReturnValue"),
					contractual("se-002", "ErrorReturn"),
				},
			},
		}
		// Two tests: one covers both effects (100%), one covers none (0%)
		mappings := []protocol.AssertionMappingData{
			{
				TestFunction:   "test_fn_full",
				TestFile:       "test.py",
				TargetFunction: "fn",
				TargetPackage:  "pkg",
				SideEffectType: "ReturnValue",
				Confidence:     90,
			},
			{
				TestFunction:   "test_fn_full",
				TestFile:       "test.py",
				TargetFunction: "fn",
				TargetPackage:  "pkg",
				SideEffectType: "ErrorReturn",
				Confidence:     90,
			},
			{
				TestFunction:      "test_fn_partial",
				TestFile:          "test.py",
				AssertionLocation: "test.py:30",
				AssertionType:     "equality",
				TargetFunction:    "fn",
				TargetPackage:     "pkg",
				SideEffectType:    "UnknownType", // won't match any effect
				Confidence:        50,
			},
		}

		_, summary := BuildQualityFromMappings(mappings, results, nil)

		if len(summary.WorstCoverageTests) != 2 {
			t.Fatalf("WorstCoverageTests = %d, want 2", len(summary.WorstCoverageTests))
		}
		// Worst first
		if summary.WorstCoverageTests[0].ContractCoverage.Percentage != 0 {
			t.Errorf("worst[0].Percentage = %v, want 0", summary.WorstCoverageTests[0].ContractCoverage.Percentage)
		}
		if summary.WorstCoverageTests[1].ContractCoverage.Percentage != 100 {
			t.Errorf("worst[1].Percentage = %v, want 100", summary.WorstCoverageTests[1].ContractCoverage.Percentage)
		}
	})

	t.Run("worst coverage truncated to 5 with 6+ test functions", func(t *testing.T) {
		results := []taxonomy.AnalysisResult{
			{
				Target: taxonomy.FunctionTarget{Package: "pkg", Function: "fn"},
				SideEffects: []taxonomy.SideEffect{
					contractual("se-001", "ReturnValue"),
					contractual("se-002", "ErrorReturn"),
					contractual("se-003", "PointerArgMutation"),
				},
			},
		}
		// 6 test functions with varying coverage:
		// test_a covers 0/3, test_b covers 1/3, test_c covers 2/3,
		// test_d covers 3/3, test_e covers 0/3, test_f covers 1/3
		types := []string{"ReturnValue", "ErrorReturn", "PointerArgMutation"}
		testCoverages := []struct {
			name   string
			covers []string // which effect types this test covers
		}{
			{"test_a", nil},
			{"test_b", types[:1]},
			{"test_c", types[:2]},
			{"test_d", types[:3]},
			{"test_e", nil},
			{"test_f", types[:1]},
		}
		var mappings []protocol.AssertionMappingData
		for _, tc := range testCoverages {
			if len(tc.covers) == 0 {
				// Need at least one mapping to create a report for this test.
				mappings = append(mappings, protocol.AssertionMappingData{
					TestFunction:   tc.name,
					TestFile:       "test.py",
					TargetFunction: "fn",
					TargetPackage:  "pkg",
					SideEffectType: "UnknownType", // won't match
					Confidence:     50,
				})
			}
			for _, typ := range tc.covers {
				mappings = append(mappings, protocol.AssertionMappingData{
					TestFunction:   tc.name,
					TestFile:       "test.py",
					TargetFunction: "fn",
					TargetPackage:  "pkg",
					SideEffectType: typ,
					Confidence:     80,
				})
			}
		}

		_, summary := BuildQualityFromMappings(mappings, results, nil)

		if len(summary.WorstCoverageTests) != 5 {
			t.Fatalf("WorstCoverageTests = %d, want 5 (truncated from 6)",
				len(summary.WorstCoverageTests))
		}
		// Worst coverage first (ascending order by percentage)
		if summary.WorstCoverageTests[0].ContractCoverage.Percentage != 0 {
			t.Errorf("worst[0].Percentage = %v, want 0",
				summary.WorstCoverageTests[0].ContractCoverage.Percentage)
		}
		// Best coverage last (100% should not appear — it's the 6th)
		last := summary.WorstCoverageTests[4]
		if last.ContractCoverage.Percentage >= 100 {
			t.Errorf("worst[4].Percentage = %v, should be < 100 (100%% test should be truncated)",
				last.ContractCoverage.Percentage)
		}
		if summary.TotalTests != 6 {
			t.Errorf("TotalTests = %d, want 6", summary.TotalTests)
		}
	})

	t.Run("nil results with mappings still produces reports", func(t *testing.T) {
		mappings := []protocol.AssertionMappingData{
			{
				TestFunction:   "test_fn",
				TestFile:       "test.py",
				TargetFunction: "fn",
				TargetPackage:  "pkg",
				SideEffectType: "ReturnValue",
				Confidence:     80,
			},
		}

		reports, summary := BuildQualityFromMappings(mappings, nil, nil)

		if len(reports) != 1 {
			t.Fatalf("got %d reports, want 1", len(reports))
		}
		// No effects → zero coverage
		if reports[0].ContractCoverage.Percentage != 0 {
			t.Errorf("ContractCoverage.Percentage = %v, want 0", reports[0].ContractCoverage.Percentage)
		}
		if summary.TotalTests != 1 {
			t.Errorf("summary.TotalTests = %d, want 1", summary.TotalTests)
		}
	})

	t.Run("multi-target deduplicates shared effects across targets", func(t *testing.T) {
		// Both targets share an ErrorReturn effect with the same ID.
		// The union must count it only once.
		results := []taxonomy.AnalysisResult{
			{
				Target: taxonomy.FunctionTarget{
					Package:  "db",
					Function: "Save",
					Location: "db.go:10",
				},
				SideEffects: []taxonomy.SideEffect{
					contractual("se-001", "DatabaseWrite"),
					contractual("se-shared", "ErrorReturn"),
				},
			},
			{
				Target: taxonomy.FunctionTarget{
					Package:  "cache",
					Function: "Invalidate",
					Location: "cache.go:20",
				},
				SideEffects: []taxonomy.SideEffect{
					contractual("se-shared", "ErrorReturn"), // same ID as db.Save
					contractual("se-003", "MapMutation"),
				},
			},
		}

		mappings := []protocol.AssertionMappingData{
			{
				TestFunction:   "test_save_and_invalidate",
				TestFile:       "integration_test.py",
				TargetFunction: "Save",
				TargetPackage:  "db",
				SideEffectType: "DatabaseWrite",
				Confidence:     85,
			},
			{
				TestFunction:   "test_save_and_invalidate",
				TestFile:       "integration_test.py",
				TargetFunction: "Save",
				TargetPackage:  "db",
				SideEffectType: "ErrorReturn",
				Confidence:     80,
			},
			{
				TestFunction:   "test_save_and_invalidate",
				TestFile:       "integration_test.py",
				TargetFunction: "Invalidate",
				TargetPackage:  "cache",
				SideEffectType: "MapMutation",
				Confidence:     75,
			},
		}

		reports, summary := BuildQualityFromMappings(mappings, results, nil)

		if len(reports) != 1 {
			t.Fatalf("got %d reports, want 1", len(reports))
		}
		r := reports[0]
		// Shared ErrorReturn (se-shared) must be counted only once in the
		// union. Total distinct effects: DatabaseWrite + ErrorReturn +
		// MapMutation = 3 (not 4).
		if r.ContractCoverage.TotalContractual != 3 {
			t.Errorf("TotalContractual = %d, want 3 (shared effect deduplicated)",
				r.ContractCoverage.TotalContractual)
		}
		if r.ContractCoverage.CoveredCount != 3 {
			t.Errorf("CoveredCount = %d, want 3", r.ContractCoverage.CoveredCount)
		}
		if r.ContractCoverage.Percentage != 100 {
			t.Errorf("ContractCoverage.Percentage = %v, want 100", r.ContractCoverage.Percentage)
		}
		if summary.TotalTests != 1 {
			t.Errorf("summary.TotalTests = %d, want 1", summary.TotalTests)
		}
	})

	t.Run("multi-target test unions effects across targets", func(t *testing.T) {
		// Two distinct target functions with different side effects.
		results := []taxonomy.AnalysisResult{
			{
				Target: taxonomy.FunctionTarget{
					Package:  "db",
					Function: "Save",
					Location: "db.go:10",
				},
				SideEffects: []taxonomy.SideEffect{
					contractual("se-001", "DatabaseWrite"),
					contractual("se-002", "ErrorReturn"),
				},
			},
			{
				Target: taxonomy.FunctionTarget{
					Package:  "cache",
					Function: "Invalidate",
					Location: "cache.go:20",
				},
				SideEffects: []taxonomy.SideEffect{
					contractual("se-003", "MapMutation"),
				},
			},
		}

		// One integration test exercises both targets.
		mappings := []protocol.AssertionMappingData{
			{
				TestFunction:   "test_save_and_invalidate",
				TestFile:       "integration_test.py",
				TargetFunction: "Save",
				TargetPackage:  "db",
				SideEffectType: "DatabaseWrite",
				Confidence:     85,
			},
			{
				TestFunction:   "test_save_and_invalidate",
				TestFile:       "integration_test.py",
				TargetFunction: "Save",
				TargetPackage:  "db",
				SideEffectType: "ErrorReturn",
				Confidence:     80,
			},
			{
				TestFunction:   "test_save_and_invalidate",
				TestFile:       "integration_test.py",
				TargetFunction: "Invalidate",
				TargetPackage:  "cache",
				SideEffectType: "MapMutation",
				Confidence:     75,
			},
		}

		reports, summary := BuildQualityFromMappings(mappings, results, nil)

		if len(reports) != 1 {
			t.Fatalf("got %d reports, want 1", len(reports))
		}
		r := reports[0]
		if r.TestFunction != "test_save_and_invalidate" {
			t.Errorf("TestFunction = %q, want %q", r.TestFunction, "test_save_and_invalidate")
		}
		// All 3 contractual effects from both targets should be in the
		// union: DatabaseWrite, ErrorReturn, MapMutation.
		// All 3 are asserted → 100% contract coverage.
		if r.ContractCoverage.TotalContractual != 3 {
			t.Errorf("TotalContractual = %d, want 3 (union of both targets' effects)",
				r.ContractCoverage.TotalContractual)
		}
		if r.ContractCoverage.CoveredCount != 3 {
			t.Errorf("CoveredCount = %d, want 3", r.ContractCoverage.CoveredCount)
		}
		if r.ContractCoverage.Percentage != 100 {
			t.Errorf("ContractCoverage.Percentage = %v, want 100", r.ContractCoverage.Percentage)
		}
		if r.AssertionCount != 3 {
			t.Errorf("AssertionCount = %d, want 3", r.AssertionCount)
		}
		if summary.TotalTests != 1 {
			t.Errorf("summary.TotalTests = %d, want 1", summary.TotalTests)
		}
		if summary.AverageContractCoverage != 100 {
			t.Errorf("summary.AverageContractCoverage = %v, want 100", summary.AverageContractCoverage)
		}
	})
}

func TestBuildQualityFromMappingsNoContractExpected(t *testing.T) {
	mapping := func(testFn, testFile string) protocol.AssertionMappingData {
		return protocol.AssertionMappingData{
			TestFunction:   testFn,
			TestFile:       testFile,
			TargetFunction: "add",
			TargetPackage:  "math_utils",
			SideEffectType: "",
			Confidence:     0,
		}
	}

	t.Run("empty effects with test_files membership fires sentinel", func(t *testing.T) {
		mappings := []protocol.AssertionMappingData{mapping("test_add", "tests/test_ops.py")}
		reports, _ := BuildQualityFromMappings(mappings, nil, map[string]bool{"tests/test_ops.py": true})

		if len(reports) != 1 {
			t.Fatalf("got %d reports, want 1", len(reports))
		}
		r := reports[0]
		if !r.ContractCoverage.NoContractExpected {
			t.Error("NoContractExpected = false, want true")
		}
		if r.ContractCoverage.Reason != "test_function_no_target_effects" {
			t.Errorf("Reason = %q, want %q", r.ContractCoverage.Reason, "test_function_no_target_effects")
		}
		if r.ContractCoverage.Percentage != 0 {
			t.Errorf("Percentage = %v, want 0", r.ContractCoverage.Percentage)
		}
	})

	t.Run("empty effects without test_files membership stays normal", func(t *testing.T) {
		mappings := []protocol.AssertionMappingData{mapping("test_add", "tests/test_ops.py")}
		reports, _ := BuildQualityFromMappings(mappings, nil, map[string]bool{"tests/other.py": true})

		if len(reports) != 1 {
			t.Fatalf("got %d reports, want 1", len(reports))
		}
		if reports[0].ContractCoverage.NoContractExpected {
			t.Error("NoContractExpected = true, want false for non-test file")
		}
	})

	t.Run("nil test_files stays normal", func(t *testing.T) {
		mappings := []protocol.AssertionMappingData{mapping("test_add", "tests/test_ops.py")}
		reports, _ := BuildQualityFromMappings(mappings, nil, nil)

		if len(reports) != 1 {
			t.Fatalf("got %d reports, want 1", len(reports))
		}
		if reports[0].ContractCoverage.NoContractExpected {
			t.Error("NoContractExpected = true, want false when discover unavailable")
		}
	})

	t.Run("dot-prefixed test file normalizes to match", func(t *testing.T) {
		mappings := []protocol.AssertionMappingData{mapping("test_add", "./tests/test_ops.py")}
		reports, _ := BuildQualityFromMappings(mappings, nil, map[string]bool{"tests/test_ops.py": true})

		if len(reports) != 1 {
			t.Fatalf("got %d reports, want 1", len(reports))
		}
		if !reports[0].ContractCoverage.NoContractExpected {
			t.Error("NoContractExpected = false, want true for cleaned dot-prefixed path")
		}
	})

	t.Run("all-sentinel summary has zero coverage and counts sentinels", func(t *testing.T) {
		mappings := []protocol.AssertionMappingData{
			mapping("test_add", "tests/test_ops.py"),
			mapping("test_sub", "tests/test_ops.py"),
		}
		reports, summary := BuildQualityFromMappings(mappings, nil, map[string]bool{"tests/test_ops.py": true})

		if len(reports) != 2 {
			t.Fatalf("got %d reports, want 2", len(reports))
		}
		if summary.TotalTests != 2 {
			t.Errorf("TotalTests = %d, want 2 (sentinels still counted)", summary.TotalTests)
		}
		if summary.AverageContractCoverage != 0 {
			t.Errorf("AverageContractCoverage = %v, want 0 (all-sentinel, no division by zero)", summary.AverageContractCoverage)
		}
		if len(summary.WorstCoverageTests) != 0 {
			t.Errorf("WorstCoverageTests = %d, want 0 (sentinels excluded)", len(summary.WorstCoverageTests))
		}
	})
}

// ---------------------------------------------------------------------------
// computeOverSpecification tests (table-driven)
// ---------------------------------------------------------------------------

func TestComputeOverSpecification(t *testing.T) {
	t.Run("no incidental effects", func(t *testing.T) {
		effects := []taxonomy.SideEffect{
			{
				ID:   "se-001",
				Type: "ReturnValue",
				Classification: &taxonomy.Classification{
					Label:      taxonomy.Contractual,
					Confidence: 90,
				},
			},
		}
		mappings := []taxonomy.AssertionMapping{
			{SideEffectID: "se-001", Confidence: 80},
		}

		os := computeOverSpecification(effects, mappings)

		if os.Count != 0 {
			t.Errorf("Count = %d, want 0", os.Count)
		}
		if os.Ratio != 0 {
			t.Errorf("Ratio = %v, want 0", os.Ratio)
		}
	})

	t.Run("all incidental assertions", func(t *testing.T) {
		effects := []taxonomy.SideEffect{
			{
				ID:   "se-001",
				Type: "LogOutput",
				Classification: &taxonomy.Classification{
					Label:      taxonomy.Incidental,
					Confidence: 90,
				},
			},
		}
		mappings := []taxonomy.AssertionMapping{
			{SideEffectID: "se-001", Confidence: 80},
		}

		os := computeOverSpecification(effects, mappings)

		if os.Count != 1 {
			t.Errorf("Count = %d, want 1", os.Count)
		}
		if os.Ratio != 1.0 {
			t.Errorf("Ratio = %v, want 1.0", os.Ratio)
		}
		if len(os.Suggestions) != 1 {
			t.Errorf("Suggestions = %d, want 1", len(os.Suggestions))
		}
	})

	t.Run("empty mappings", func(t *testing.T) {
		os := computeOverSpecification(nil, nil)

		if os.Count != 0 {
			t.Errorf("Count = %d, want 0", os.Count)
		}
		if os.Ratio != 0 {
			t.Errorf("Ratio = %v, want 0", os.Ratio)
		}
	})

	t.Run("unmapped assertions not counted as over-specification", func(t *testing.T) {
		effects := []taxonomy.SideEffect{
			{
				ID:   "se-001",
				Type: "LogOutput",
				Classification: &taxonomy.Classification{
					Label:      taxonomy.Incidental,
					Confidence: 90,
				},
			},
		}
		// Mapping with empty SideEffectID (unmapped — findSideEffectID
		// returned "" because the type didn't match any effect).
		mappings := []taxonomy.AssertionMapping{
			{SideEffectID: "", Confidence: 80},
		}

		os := computeOverSpecification(effects, mappings)

		// Empty SideEffectID should be skipped — not counted as
		// over-specification even though an incidental effect exists.
		if os.Count != 0 {
			t.Errorf("Count = %d, want 0 (empty SideEffectID should be skipped)", os.Count)
		}
	})
}

// ---------------------------------------------------------------------------
// classificationConfidence tests (table-driven)
// ---------------------------------------------------------------------------

func TestClassificationConfidence(t *testing.T) {
	tests := []struct {
		name     string
		mappings []protocol.AssertionMappingData
		want     int
	}{
		{
			name:     "nil mappings",
			mappings: nil,
			want:     0,
		},
		{
			name:     "empty mappings",
			mappings: []protocol.AssertionMappingData{},
			want:     0,
		},
		{
			name: "all recognized",
			mappings: []protocol.AssertionMappingData{
				{AssertionType: "equality"},
				{AssertionType: "error"},
			},
			want: 100,
		},
		{
			name: "none recognized",
			mappings: []protocol.AssertionMappingData{
				{AssertionType: ""},
				{AssertionType: ""},
			},
			want: 0,
		},
		{
			name: "mixed recognized and unrecognized",
			mappings: []protocol.AssertionMappingData{
				{AssertionType: "equality"},
				{AssertionType: ""},
			},
			want: 50,
		},
		{
			name: "integer truncation one of three",
			mappings: []protocol.AssertionMappingData{
				{AssertionType: "equality"},
				{AssertionType: ""},
				{AssertionType: ""},
			},
			want: 33,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := classificationConfidence(tt.mappings); got != tt.want {
				t.Errorf("classificationConfidence() = %d, want %d", got, tt.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// countClassifications tests (table-driven)
// ---------------------------------------------------------------------------

func TestCountClassifications(t *testing.T) {
	mk := func(label taxonomy.ClassificationLabel) *taxonomy.Classification {
		return &taxonomy.Classification{Label: label}
	}

	t.Run("counts each label and dedupes by ID", func(t *testing.T) {
		results := []taxonomy.AnalysisResult{
			{
				SideEffects: []taxonomy.SideEffect{
					{ID: "a", Classification: mk(taxonomy.Contractual)},
					{ID: "b", Classification: mk(taxonomy.Incidental)},
					{ID: "c", Classification: mk(taxonomy.Ambiguous)},
					{ID: "a", Classification: mk(taxonomy.Contractual)}, // duplicate
				},
			},
		}
		got := countClassifications(results)
		if got == nil {
			t.Fatal("got nil, want non-nil")
		}
		if got.Contractual != 1 || got.Incidental != 1 || got.Ambiguous != 1 {
			t.Errorf("got %+v, want 1/1/1", got)
		}
	})

	t.Run("unclassified effects are not counted", func(t *testing.T) {
		results := []taxonomy.AnalysisResult{
			{
				SideEffects: []taxonomy.SideEffect{
					{ID: "a"},
					{ID: "b", Classification: mk(taxonomy.Contractual)},
				},
			},
		}
		got := countClassifications(results)
		if got == nil {
			t.Fatal("got nil, want non-nil")
		}
		if got.Contractual != 1 || got.Incidental != 0 || got.Ambiguous != 0 {
			t.Errorf("got %+v, want 1/0/0", got)
		}
	})

	t.Run("nil when nothing classified", func(t *testing.T) {
		results := []taxonomy.AnalysisResult{
			{SideEffects: []taxonomy.SideEffect{{ID: "a"}}},
		}
		if got := countClassifications(results); got != nil {
			t.Errorf("got %+v, want nil", got)
		}
		if got := countClassifications(nil); got != nil {
			t.Errorf("got %+v, want nil", got)
		}
	})

	t.Run("unknown label is not bucketed", func(t *testing.T) {
		results := []taxonomy.AnalysisResult{
			{SideEffects: []taxonomy.SideEffect{
				{ID: "a", Classification: mk(taxonomy.ClassificationLabel("unrecognized"))},
			}},
		}
		got := countClassifications(results)
		if got == nil {
			t.Fatal("got nil, want non-nil all-zeros (label present but not bucketed)")
		}
		if got.Contractual != 0 || got.Incidental != 0 || got.Ambiguous != 0 {
			t.Errorf("got %+v, want 0/0/0", got)
		}
	})
}

// ---------------------------------------------------------------------------
// Report ordering (design D4: total order on the reports slice)
// ---------------------------------------------------------------------------

// TestBuildQualityFromMappings_ReportsTotalOrder verifies the final
// reports sort is a total order on (TestFunction, TestLocation). The
// pre-sort order comes from mappingsByTest map iteration and
// sort.Slice is unstable, so without the location tie-break two
// same-named tests in different files can swap between runs. The
// fixture deliberately makes name order and location order disagree
// (test_alpha name-sorts first but lives in the middle file), so a
// location-major sort fails too, and the build is repeated so
// map-iteration randomization supplies a fresh pre-sort order every
// iteration. This covers the reports half of task 4.2; the
// WorstCoverageTests tie-break is task 1.3 / 4.2(b).
func TestBuildQualityFromMappings_ReportsTotalOrder(t *testing.T) {
	contractual := func(id, typ string) taxonomy.SideEffect {
		return taxonomy.SideEffect{
			ID:   id,
			Type: taxonomy.SideEffectType(typ),
			Classification: &taxonomy.Classification{
				Label:      taxonomy.Contractual,
				Confidence: 90,
			},
		}
	}
	incidental := func(id, typ string) taxonomy.SideEffect {
		return taxonomy.SideEffect{
			ID:   id,
			Type: taxonomy.SideEffectType(typ),
			Classification: &taxonomy.Classification{
				Label:      taxonomy.Incidental,
				Confidence: 90,
			},
		}
	}

	// One shared target so every test's mappings resolve to real
	// effects. Each test carries a distinct coverage mix so its
	// marshaled report is distinguishable from the others.
	results := []taxonomy.AnalysisResult{
		{
			Target: taxonomy.FunctionTarget{
				Package:  "app",
				Function: "parse",
				Location: "src/parse.ts:10",
			},
			SideEffects: []taxonomy.SideEffect{
				contractual("se-001", "ReturnValue"),
				contractual("se-002", "ErrorReturn"),
				incidental("se-003", "LogOutput"),
			},
		},
	}

	mapping := func(testFn, testFile, effectType string) protocol.AssertionMappingData {
		return protocol.AssertionMappingData{
			TestFunction:      testFn,
			TestFile:          testFile,
			AssertionLocation: testFile + ":5",
			AssertionType:     "equality",
			TargetFunction:    "parse",
			TargetPackage:     "app",
			SideEffectType:    effectType,
			Confidence:        80,
		}
	}
	mappings := []protocol.AssertionMappingData{
		// Name-sorts before test_shared but lives in the middle file:
		// pins TestFunction as the primary sort key.
		mapping("test_alpha", "tests/mmm_test.ts", "ReturnValue"),
		// Same-named tests in different files — the tie TestLocation
		// must break. aaa asserts only an incidental effect (0%
		// contract coverage); zzz asserts both contractual effects
		// (100%).
		mapping("test_shared", "tests/aaa_test.ts", "LogOutput"),
		mapping("test_shared", "tests/zzz_test.ts", "ReturnValue"),
		mapping("test_shared", "tests/zzz_test.ts", "ErrorReturn"),
	}

	wantOrder := [][2]string{
		{"test_alpha", "tests/mmm_test.ts"},
		{"test_shared", "tests/aaa_test.ts"},
		{"test_shared", "tests/zzz_test.ts"},
	}

	var firstJSON []byte
	for iteration := 0; iteration < 25; iteration++ {
		reports, _ := BuildQualityFromMappings(mappings, results, nil)
		if len(reports) != len(wantOrder) {
			t.Fatalf("iteration %d: got %d reports, want %d", iteration, len(reports), len(wantOrder))
		}
		for i, want := range wantOrder {
			if reports[i].TestFunction != want[0] || reports[i].TestLocation != want[1] {
				t.Fatalf("iteration %d: reports[%d] = (%q, %q), want (%q, %q)",
					iteration, i, reports[i].TestFunction, reports[i].TestLocation, want[0], want[1])
			}
		}
		got, err := json.Marshal(reports)
		if err != nil {
			t.Fatalf("iteration %d: marshal reports: %v", iteration, err)
		}
		if firstJSON == nil {
			firstJSON = got
			continue
		}
		if !bytes.Equal(got, firstJSON) {
			t.Fatalf("iteration %d: reports JSON differs from first iteration\nfirst: %s\ngot:   %s",
				iteration, firstJSON, got)
		}
	}
}

// ---------------------------------------------------------------------------
// Per-gap function attribution (task 2.2, design D2)
// ---------------------------------------------------------------------------

// TestBuildQualityFromMappings_GapTargets verifies the GapTargets
// contract: the slice is index-parallel to Gaps, entry i names the
// target function that owns Gaps[i]'s effect (with that target's
// analysis-result location), first-seen wins for duplicate function
// keys, and the slice stays nil when a report has no gaps. Ownership
// is asserted per index against the gap's effect ID, so it pins
// attribution without duplicating task 4.1's canonical-order and
// byte-identity determinism regression.
func TestBuildQualityFromMappings_GapTargets(t *testing.T) {
	contractual := func(id, typ string) taxonomy.SideEffect {
		return taxonomy.SideEffect{
			ID:   id,
			Type: taxonomy.SideEffectType(typ),
			Classification: &taxonomy.Classification{
				Label:      taxonomy.Contractual,
				Confidence: 90,
			},
		}
	}

	t.Run("multi-target gaps carry per-gap owners", func(t *testing.T) {
		// Two targets, each with one asserted and one unasserted
		// contractual effect. The mappings list store.save first, so
		// the report-level TargetFunction is store.save while the gaps
		// span both targets — the misattribution GapTargets fixes.
		results := []taxonomy.AnalysisResult{
			{
				Target: taxonomy.FunctionTarget{
					Package:  "app",
					Function: "parse",
					Location: "src/parse.ts:10",
				},
				SideEffects: []taxonomy.SideEffect{
					contractual("se-parse-ret", "ReturnValue"),
					contractual("se-parse-err", "ErrorReturn"),
				},
			},
			{
				Target: taxonomy.FunctionTarget{
					Package:  "store",
					Function: "save",
					Location: "src/store.ts:20",
				},
				SideEffects: []taxonomy.SideEffect{
					contractual("se-save-write", "DatabaseWrite"),
					contractual("se-save-mut", "PointerArgMutation"),
				},
			},
		}
		mappings := []protocol.AssertionMappingData{
			{
				TestFunction:      "test_parse_and_save",
				TestFile:          "src/integration_test.ts",
				AssertionLocation: "src/integration_test.ts:5",
				AssertionType:     "equality",
				TargetFunction:    "save",
				TargetPackage:     "store",
				SideEffectType:    "DatabaseWrite",
				Confidence:        85,
			},
			{
				TestFunction:      "test_parse_and_save",
				TestFile:          "src/integration_test.ts",
				AssertionLocation: "src/integration_test.ts:6",
				AssertionType:     "equality",
				TargetFunction:    "parse",
				TargetPackage:     "app",
				SideEffectType:    "ReturnValue",
				Confidence:        80,
			},
		}

		reports, _ := BuildQualityFromMappings(mappings, results, nil)
		if len(reports) != 1 {
			t.Fatalf("got %d reports, want 1", len(reports))
		}
		r := reports[0]

		// Report-level target unchanged: the first mapping's target,
		// with its location borrowed from the analysis result via the
		// generalized targetByFunc lookup.
		if r.TargetFunction.Package != "store" || r.TargetFunction.Function != "save" {
			t.Errorf("TargetFunction = %q/%q, want store/save",
				r.TargetFunction.Package, r.TargetFunction.Function)
		}
		if r.TargetFunction.Location != "src/store.ts:20" {
			t.Errorf("TargetFunction.Location = %q, want %q",
				r.TargetFunction.Location, "src/store.ts:20")
		}

		cc := r.ContractCoverage
		if cc.Percentage != 50 {
			t.Errorf("Percentage = %v, want 50 (2 of 4 contractual effects asserted)",
				cc.Percentage)
		}
		if len(cc.Gaps) != 2 {
			t.Fatalf("len(Gaps) = %d, want 2 (one unasserted effect per target)", len(cc.Gaps))
		}
		if len(cc.GapTargets) != len(cc.Gaps) {
			t.Fatalf("len(GapTargets) = %d, want %d (index-parallel to Gaps)",
				len(cc.GapTargets), len(cc.Gaps))
		}

		// Per-index ownership: whichever gap sits at index i, its
		// GapTargets entry must name that gap's owning function with
		// the target's analysis-result location.
		ownerByEffectID := map[string]taxonomy.FunctionTarget{
			"se-parse-err": {Package: "app", Function: "parse", Location: "src/parse.ts:10"},
			"se-save-mut":  {Package: "store", Function: "save", Location: "src/store.ts:20"},
		}
		for i, gap := range cc.Gaps {
			want, ok := ownerByEffectID[gap.ID]
			if !ok {
				t.Fatalf("Gaps[%d].ID = %q, want one of the two unasserted effect IDs", i, gap.ID)
			}
			got := cc.GapTargets[i]
			if got.Package != want.Package || got.Function != want.Function {
				t.Errorf("GapTargets[%d] = %q/%q, want %q/%q for gap effect %q",
					i, got.Package, got.Function, want.Package, want.Function, gap.ID)
			}
			if got.Location != want.Location {
				t.Errorf("GapTargets[%d].Location = %q, want %q", i, got.Location, want.Location)
			}
		}
	})

	t.Run("no gaps leaves GapTargets nil", func(t *testing.T) {
		results := []taxonomy.AnalysisResult{
			{
				Target: taxonomy.FunctionTarget{
					Package:  "app",
					Function: "parse",
					Location: "src/parse.ts:10",
				},
				SideEffects: []taxonomy.SideEffect{
					contractual("se-1", "ReturnValue"),
					contractual("se-2", "ErrorReturn"),
				},
			},
		}
		mappings := []protocol.AssertionMappingData{
			{
				TestFunction:   "test_parse",
				TestFile:       "src/parse_test.ts",
				TargetFunction: "parse",
				TargetPackage:  "app",
				SideEffectType: "ReturnValue",
				Confidence:     80,
			},
			{
				TestFunction:   "test_parse",
				TestFile:       "src/parse_test.ts",
				TargetFunction: "parse",
				TargetPackage:  "app",
				SideEffectType: "ErrorReturn",
				Confidence:     80,
			},
		}

		reports, _ := BuildQualityFromMappings(mappings, results, nil)
		if len(reports) != 1 {
			t.Fatalf("got %d reports, want 1", len(reports))
		}
		cc := reports[0].ContractCoverage
		if cc.Percentage != 100 {
			t.Errorf("Percentage = %v, want 100 (both effects asserted)", cc.Percentage)
		}
		if len(cc.Gaps) != 0 {
			t.Fatalf("len(Gaps) = %d, want 0", len(cc.Gaps))
		}
		if cc.GapTargets != nil {
			t.Errorf("GapTargets = %+v, want nil when there are no gaps (omitempty)", cc.GapTargets)
		}
	})

	t.Run("duplicate function keys keep the first result's target", func(t *testing.T) {
		// Two results for the same (package, function) — e.g. an
		// analyzer emitting a function twice. The first result's
		// FunctionTarget wins for both the report's TargetFunction
		// location and gap attribution; the effects union in
		// analysis-result order.
		results := []taxonomy.AnalysisResult{
			{
				Target: taxonomy.FunctionTarget{
					Package:  "app",
					Function: "parse",
					Location: "src/parse_v1.ts:10",
				},
				SideEffects: []taxonomy.SideEffect{
					contractual("se-1", "ReturnValue"),
				},
			},
			{
				Target: taxonomy.FunctionTarget{
					Package:  "app",
					Function: "parse",
					Location: "src/parse_v2.ts:99",
				},
				SideEffects: []taxonomy.SideEffect{
					contractual("se-2", "ErrorReturn"),
				},
			},
		}
		mappings := []protocol.AssertionMappingData{
			{
				TestFunction:   "test_parse",
				TestFile:       "src/parse_test.ts",
				TargetFunction: "parse",
				TargetPackage:  "app",
				SideEffectType: "ReturnValue",
				Confidence:     80,
			},
		}

		reports, _ := BuildQualityFromMappings(mappings, results, nil)
		if len(reports) != 1 {
			t.Fatalf("got %d reports, want 1", len(reports))
		}
		r := reports[0]
		if r.TargetFunction.Location != "src/parse_v1.ts:10" {
			t.Errorf("TargetFunction.Location = %q, want %q (first result's target)",
				r.TargetFunction.Location, "src/parse_v1.ts:10")
		}
		cc := r.ContractCoverage
		if len(cc.Gaps) != 1 || cc.Gaps[0].ID != "se-2" {
			t.Fatalf("Gaps = %+v, want exactly [se-2] (se-1 is asserted)", cc.Gaps)
		}
		if len(cc.GapTargets) != 1 {
			t.Fatalf("len(GapTargets) = %d, want 1", len(cc.GapTargets))
		}
		got := cc.GapTargets[0]
		if got.Package != "app" || got.Function != "parse" || got.Location != "src/parse_v1.ts:10" {
			t.Errorf("GapTargets[0] = %q/%q (%q), want app/parse (%q)",
				got.Package, got.Function, got.Location, "src/parse_v1.ts:10")
		}
	})
}
