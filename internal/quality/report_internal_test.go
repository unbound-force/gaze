package quality

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/unbound-force/gaze/v2/internal/taxonomy"
)

// TestWriteContractCoverage_Thresholds verifies the style threshold boundaries
// for contract coverage: <50 → bad, >=50 && <80 → warn, >=80 → good.
func TestWriteContractCoverage_Thresholds(t *testing.T) {
	tests := []struct {
		name      string
		covPct    float64
		wantStyle func(s qualityStyles) lipgloss.Style
	}{
		{name: "49_bad", covPct: 49, wantStyle: func(s qualityStyles) lipgloss.Style { return s.bad }},
		{name: "50_warn", covPct: 50, wantStyle: func(s qualityStyles) lipgloss.Style { return s.warn }},
		{name: "79_warn", covPct: 79, wantStyle: func(s qualityStyles) lipgloss.Style { return s.warn }},
		{name: "80_good", covPct: 80, wantStyle: func(s qualityStyles) lipgloss.Style { return s.good }},
	}

	s := newQualityStyles()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			cc := taxonomy.ContractCoverage{
				Percentage:       tt.covPct,
				CoveredCount:     1,
				TotalContractual: 2,
			}
			writeContractCoverage(&buf, cc, s)
			out := buf.String()
			if !strings.Contains(out, "Contract Coverage:") {
				t.Errorf("expected 'Contract Coverage:' in output, got %q", out)
			}
			// Verify the correct style was applied to the percentage value.
			wantRendered := tt.wantStyle(s).Render(fmt.Sprintf("%.0f%%", tt.covPct))
			if !strings.Contains(out, wantRendered) {
				t.Errorf("expected styled rendering %q in output, got %q", wantRendered, out)
			}
		})
	}
}

// TestWriteOverSpecification_Thresholds verifies the style threshold boundaries
// for over-specification: 0 → good, >0 → warn, >3 → bad.
func TestWriteOverSpecification_Thresholds(t *testing.T) {
	tests := []struct {
		name      string
		overCount int
		wantStyle func(s qualityStyles) lipgloss.Style
	}{
		{name: "0_good", overCount: 0, wantStyle: func(s qualityStyles) lipgloss.Style { return s.good }},
		{name: "1_warn", overCount: 1, wantStyle: func(s qualityStyles) lipgloss.Style { return s.warn }},
		{name: "3_warn_boundary", overCount: 3, wantStyle: func(s qualityStyles) lipgloss.Style { return s.warn }},
		{name: "4_bad", overCount: 4, wantStyle: func(s qualityStyles) lipgloss.Style { return s.bad }},
	}

	s := newQualityStyles()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			writeOverSpecification(&buf, tt.overCount, s)
			out := buf.String()
			if !strings.Contains(out, "Over-Specified:") {
				t.Errorf("expected 'Over-Specified:' in output, got %q", out)
			}
			// Verify the correct style was applied to the count value.
			wantRendered := tt.wantStyle(s).Render(fmt.Sprintf("%d", tt.overCount))
			if !strings.Contains(out, wantRendered) {
				t.Errorf("expected styled rendering %q in output, got %q", wantRendered, out)
			}
		})
	}
}

// TestWriteDetectionConfidence_Thresholds verifies the style threshold boundaries
// for detection confidence: <50 → bad, >=50 && <70 → warn, >=70 → good.
func TestWriteDetectionConfidence_Thresholds(t *testing.T) {
	tests := []struct {
		name      string
		detConf   int
		wantStyle func(s qualityStyles) lipgloss.Style
	}{
		{name: "49_bad", detConf: 49, wantStyle: func(s qualityStyles) lipgloss.Style { return s.bad }},
		{name: "50_warn", detConf: 50, wantStyle: func(s qualityStyles) lipgloss.Style { return s.warn }},
		{name: "69_warn", detConf: 69, wantStyle: func(s qualityStyles) lipgloss.Style { return s.warn }},
		{name: "70_good", detConf: 70, wantStyle: func(s qualityStyles) lipgloss.Style { return s.good }},
	}

	s := newQualityStyles()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			writeDetectionConfidence(&buf, tt.detConf, s)
			out := buf.String()
			if !strings.Contains(out, "Detection Confidence:") {
				t.Errorf("expected 'Detection Confidence:' in output, got %q", out)
			}
			// Verify the correct style was applied to the confidence value.
			wantRendered := tt.wantStyle(s).Render(fmt.Sprintf("%d%%", tt.detConf))
			if !strings.Contains(out, wantRendered) {
				t.Errorf("expected styled rendering %q in output, got %q", wantRendered, out)
			}
		})
	}
}

// TestWriteSSADiagnostics_Rendering verifies that SSA diagnostics render
// correctly when degraded, and produce no output otherwise.
func TestWriteSSADiagnostics_Rendering(t *testing.T) {
	s := newQualityStyles()

	t.Run("degraded_with_packages", func(t *testing.T) {
		var buf bytes.Buffer
		summary := &taxonomy.PackageSummary{
			SSADegraded:         true,
			SSADegradedPackages: []string{"example.com/pkg/a", "example.com/pkg/b"},
		}
		writeSSADiagnostics(&buf, summary, s)
		out := buf.String()
		if !strings.Contains(out, "SSA construction failed") {
			t.Errorf("expected 'SSA construction failed' in output, got %q", out)
		}
		if !strings.Contains(out, "2 package(s)") {
			t.Errorf("expected '2 package(s)' in output, got %q", out)
		}
		if !strings.Contains(out, "example.com/pkg/a") {
			t.Errorf("expected package name in output, got %q", out)
		}
		if !strings.Contains(out, "partial (AST-only)") {
			t.Errorf("expected 'partial (AST-only)' in output, got %q", out)
		}
	})

	t.Run("nil_summary", func(t *testing.T) {
		var buf bytes.Buffer
		writeSSADiagnostics(&buf, nil, s)
		if buf.Len() != 0 {
			t.Errorf("expected no output for nil summary, got %q", buf.String())
		}
	})

	t.Run("not_degraded", func(t *testing.T) {
		var buf bytes.Buffer
		summary := &taxonomy.PackageSummary{SSADegraded: false}
		writeSSADiagnostics(&buf, summary, s)
		if buf.Len() != 0 {
			t.Errorf("expected no output for non-degraded summary, got %q", buf.String())
		}
	})

	t.Run("degraded_empty_packages", func(t *testing.T) {
		var buf bytes.Buffer
		summary := &taxonomy.PackageSummary{
			SSADegraded:         true,
			SSADegradedPackages: []string{},
		}
		writeSSADiagnostics(&buf, summary, s)
		if buf.Len() != 0 {
			t.Errorf("expected no output for degraded with empty packages, got %q", buf.String())
		}
	})
}

// TestWritePackageSummary_WorstCoverage verifies that the package summary
// renders worst coverage tests correctly.
func TestWritePackageSummary_WorstCoverage(t *testing.T) {
	s := newQualityStyles()

	t.Run("with_worst_coverage", func(t *testing.T) {
		var buf bytes.Buffer
		summary := &taxonomy.PackageSummary{
			TotalTests:                   5,
			AverageContractCoverage:      65,
			TotalOverSpecifications:      2,
			AssertionDetectionConfidence: 80,
			WorstCoverageTests: []taxonomy.QualityReport{
				{
					TestFunction: "TestFoo",
					ContractCoverage: taxonomy.ContractCoverage{
						Percentage:       25,
						CoveredCount:     1,
						TotalContractual: 4,
					},
				},
			},
		}
		writePackageSummary(&buf, summary, s)
		out := buf.String()
		if !strings.Contains(out, "Package Summary") {
			t.Errorf("expected 'Package Summary' in output, got %q", out)
		}
		if !strings.Contains(out, "Tests analyzed: 5") {
			t.Errorf("expected 'Tests analyzed: 5' in output, got %q", out)
		}
		if !strings.Contains(out, "Lowest coverage tests:") {
			t.Errorf("expected 'Lowest coverage tests:' in output, got %q", out)
		}
		if !strings.Contains(out, "TestFoo") {
			t.Errorf("expected 'TestFoo' in output, got %q", out)
		}
		if !strings.Contains(out, "25%") {
			t.Errorf("expected '25%%' in output, got %q", out)
		}
	})

	t.Run("nil_summary", func(t *testing.T) {
		var buf bytes.Buffer
		writePackageSummary(&buf, nil, s)
		if buf.Len() != 0 {
			t.Errorf("expected no output for nil summary, got %q", buf.String())
		}
	})

	t.Run("zero_tests", func(t *testing.T) {
		var buf bytes.Buffer
		summary := &taxonomy.PackageSummary{TotalTests: 0}
		writePackageSummary(&buf, summary, s)
		if buf.Len() != 0 {
			t.Errorf("expected no output for zero tests, got %q", buf.String())
		}
	})
}

// TestWriteGapsSection_WithoutHint verifies that a gap without a corresponding
// hint renders correctly (no hint line emitted).
func TestWriteGapsSection_WithoutHint(t *testing.T) {
	s := newQualityStyles()

	t.Run("gap_without_hint", func(t *testing.T) {
		var buf bytes.Buffer
		cc := taxonomy.ContractCoverage{
			Gaps: []taxonomy.SideEffect{
				{Type: "ReturnValue", Description: "returns int", Location: "foo.go:10"},
			},
			GapHints: []string{""}, // empty hint
		}
		writeGapsSection(&buf, cc, s)
		out := buf.String()
		if !strings.Contains(out, "ReturnValue") {
			t.Errorf("expected 'ReturnValue' in output, got %q", out)
		}
		if strings.Contains(out, "hint:") {
			t.Errorf("expected no hint line for empty hint, got %q", out)
		}
	})

	t.Run("gap_with_short_hints_slice", func(t *testing.T) {
		var buf bytes.Buffer
		cc := taxonomy.ContractCoverage{
			Gaps: []taxonomy.SideEffect{
				{Type: "ReturnValue", Description: "returns int", Location: "foo.go:10"},
				{Type: "ErrorReturn", Description: "returns error", Location: "foo.go:11"},
			},
			GapHints: []string{"check err"}, // shorter than Gaps
		}
		writeGapsSection(&buf, cc, s)
		out := buf.String()
		if !strings.Contains(out, "check err") {
			t.Errorf("expected hint 'check err' for first gap, got %q", out)
		}
		// Only one hint line should appear (for the first gap only).
		if strings.Count(out, "hint:") != 1 {
			t.Errorf("expected exactly 1 hint line, got %d in %q", strings.Count(out, "hint:"), out)
		}
	})

	t.Run("no_gaps", func(t *testing.T) {
		var buf bytes.Buffer
		cc := taxonomy.ContractCoverage{}
		writeGapsSection(&buf, cc, s)
		if buf.Len() != 0 {
			t.Errorf("expected no output for no gaps, got %q", buf.String())
		}
	})
}

// TestWriteGapsSection_OwnerPrefix pins design D3's text rule (task 3.2;
// the writeGapsSection half of task 4.3(b)): gap lines carry a bracketed
// owning-function prefix when per-gap attribution is present, and render
// the pre-attribution format when attribution is absent, zero-valued, or
// shorter than Gaps.
func TestWriteGapsSection_OwnerPrefix(t *testing.T) {
	s := newQualityStyles()

	t.Run("owner_prefix_present", func(t *testing.T) {
		var buf bytes.Buffer
		cc := taxonomy.ContractCoverage{
			Gaps: []taxonomy.SideEffect{
				{Type: "ReturnValue", Description: "returns int", Location: "foo.go:10"},
				{Type: "ErrorReturn", Description: "returns error", Location: "bar.go:20"},
			},
			GapTargets: []taxonomy.FunctionTarget{
				{Package: "example.com/pkg", Function: "classifyExpectChain"},
				{Package: "example.com/pkg", Function: "Save", Receiver: "*Store"},
			},
		}
		writeGapsSection(&buf, cc, s)
		out := buf.String()
		if want := "      - [classifyExpectChain] ReturnValue: returns int (foo.go:10)\n"; !strings.Contains(out, want) {
			t.Errorf("attributed gap must carry its owner prefix: missing %q in %q", want, out)
		}
		if want := "      - [(*Store).Save] ErrorReturn: returns error (bar.go:20)\n"; !strings.Contains(out, want) {
			t.Errorf("receiver-qualified owner must render its receiver: missing %q in %q", want, out)
		}
	})

	t.Run("nil_gap_targets_renders_unchanged", func(t *testing.T) {
		// The Go-native shape: GapTargets stays nil, so the gap line must
		// be byte-identical to the pre-attribution format.
		var buf bytes.Buffer
		cc := taxonomy.ContractCoverage{
			Gaps: []taxonomy.SideEffect{
				{Type: "ReturnValue", Description: "returns int", Location: "foo.go:10"},
			},
		}
		writeGapsSection(&buf, cc, s)
		out := buf.String()
		if want := "      - ReturnValue: returns int (foo.go:10)\n"; !strings.Contains(out, want) {
			t.Errorf("unattributed gap must render the pre-attribution format: missing %q in %q", want, out)
		}
	})

	t.Run("zero_valued_and_short_gap_targets_fall_back", func(t *testing.T) {
		var buf bytes.Buffer
		cc := taxonomy.ContractCoverage{
			Gaps: []taxonomy.SideEffect{
				{Type: "ReturnValue", Description: "returns int", Location: "foo.go:10"},
				{Type: "ErrorReturn", Description: "returns error", Location: "foo.go:11"},
				{Type: "ReceiverMutation", Description: "mutates receiver", Location: "foo.go:12"},
			},
			// Deliberately shorter than Gaps and carrying a zero-valued
			// entry: indices 1-2 exercise every fallback guard.
			GapTargets: []taxonomy.FunctionTarget{
				{Package: "example.com/pkg", Function: "owner"},
				{},
			},
		}
		writeGapsSection(&buf, cc, s)
		out := buf.String()
		if want := "      - [owner] ReturnValue: returns int (foo.go:10)\n"; !strings.Contains(out, want) {
			t.Errorf("attributed gap must carry its owner prefix: missing %q in %q", want, out)
		}
		if want := "      - ErrorReturn: returns error (foo.go:11)\n"; !strings.Contains(out, want) {
			t.Errorf("zero-valued owner must render without prefix: missing %q in %q", want, out)
		}
		if want := "      - ReceiverMutation: mutates receiver (foo.go:12)\n"; !strings.Contains(out, want) {
			t.Errorf("gap past the GapTargets slice must render without prefix: missing %q in %q", want, out)
		}
	})
}

// TestWriteGapsSection_ExactBytes pins task 4.3(b) (design D3/D5;
// QEX-FR-002's "Text and HTML gap rows name the owning function" and
// "Go-native gap rows fall back to the report target" scenarios): the
// entire gaps-section output is byte-compared — attribution present
// renders the bracketed owning-function prefix on every gap line, and
// attribution absent renders the section byte-identical to the
// pre-attribution format. Where TestWriteGapsSection_OwnerPrefix above
// probes individual lines, this test compares the full section bytes,
// so an extra line, a missing line, or a changed separator fails. The
// styled header is computed through the same muted style the section
// uses, so the comparison holds under any detected color profile.
func TestWriteGapsSection_ExactBytes(t *testing.T) {
	s := newQualityStyles()
	header := s.muted.Render("    Gaps (untested contractual effects):") + "\n"

	attributionGaps := func() []taxonomy.SideEffect {
		return []taxonomy.SideEffect{
			{Type: "ReturnValue", Description: "returns int", Location: "foo.go:10"},
			{Type: "ErrorReturn", Description: "returns error", Location: "bar.go:20"},
		}
	}

	t.Run("attribution_present_exact_bytes", func(t *testing.T) {
		var buf bytes.Buffer
		writeGapsSection(&buf, taxonomy.ContractCoverage{
			Gaps: attributionGaps(),
			GapTargets: []taxonomy.FunctionTarget{
				{Package: "example.com/pkg", Function: "classifyExpectChain"},
				{Package: "example.com/pkg", Function: "Save", Receiver: "*Store"},
			},
		}, s)
		want := header +
			"      - [classifyExpectChain] ReturnValue: returns int (foo.go:10)\n" +
			"      - [(*Store).Save] ErrorReturn: returns error (bar.go:20)\n"
		if got := buf.String(); got != want {
			t.Errorf("writeGapsSection() =\n%q\nwant:\n%q", got, want)
		}
	})

	t.Run("attribution_absent_exact_bytes", func(t *testing.T) {
		// The Go-native shape: GapTargets stays nil, so the whole
		// section must be byte-identical to the pre-attribution format.
		var buf bytes.Buffer
		writeGapsSection(&buf, taxonomy.ContractCoverage{
			Gaps: attributionGaps(),
		}, s)
		want := header +
			"      - ReturnValue: returns int (foo.go:10)\n" +
			"      - ErrorReturn: returns error (bar.go:20)\n"
		if got := buf.String(); got != want {
			t.Errorf("writeGapsSection() =\n%q\nwant:\n%q", got, want)
		}
	})
}

// TestWriteDiscardedReturns_WithoutHint verifies that a discarded return
// without a corresponding hint renders correctly (no hint line emitted).
func TestWriteDiscardedReturns_WithoutHint(t *testing.T) {
	s := newQualityStyles()

	t.Run("discarded_without_hint", func(t *testing.T) {
		var buf bytes.Buffer
		cc := taxonomy.ContractCoverage{
			DiscardedReturns: []taxonomy.SideEffect{
				{Type: "ReturnValue", Description: "returns int", Location: "foo.go:10"},
			},
			DiscardedReturnHints: []string{""}, // empty hint
		}
		writeDiscardedReturns(&buf, cc, s)
		out := buf.String()
		if !strings.Contains(out, "ReturnValue") {
			t.Errorf("expected 'ReturnValue' in output, got %q", out)
		}
		if strings.Contains(out, "hint:") {
			t.Errorf("expected no hint line for empty hint, got %q", out)
		}
	})

	t.Run("no_discarded", func(t *testing.T) {
		var buf bytes.Buffer
		cc := taxonomy.ContractCoverage{}
		writeDiscardedReturns(&buf, cc, s)
		if buf.Len() != 0 {
			t.Errorf("expected no output for no discarded returns, got %q", buf.String())
		}
	})
}

// TestWriteUnmappedAssertions_WithoutReason verifies that an unmapped assertion
// without a reason renders correctly (no reason suffix).
func TestWriteUnmappedAssertions_WithoutReason(t *testing.T) {
	t.Run("without_reason", func(t *testing.T) {
		var buf bytes.Buffer
		assertions := []taxonomy.AssertionMapping{
			{
				AssertionLocation: "foo_test.go:10",
				AssertionType:     "equality",
				UnmappedReason:    "",
			},
		}
		writeUnmappedAssertions(&buf, assertions)
		out := buf.String()
		if !strings.Contains(out, "foo_test.go:10") {
			t.Errorf("expected location in output, got %q", out)
		}
		if strings.Contains(out, "[") {
			t.Errorf("expected no reason bracket for empty reason, got %q", out)
		}
	})

	t.Run("with_reason", func(t *testing.T) {
		var buf bytes.Buffer
		assertions := []taxonomy.AssertionMapping{
			{
				AssertionLocation: "foo_test.go:10",
				AssertionType:     "equality",
				UnmappedReason:    "no matching effect",
			},
		}
		writeUnmappedAssertions(&buf, assertions)
		out := buf.String()
		if !strings.Contains(out, "[no matching effect]") {
			t.Errorf("expected '[no matching effect]' in output, got %q", out)
		}
	})

	t.Run("no_assertions", func(t *testing.T) {
		var buf bytes.Buffer
		writeUnmappedAssertions(&buf, nil)
		if buf.Len() != 0 {
			t.Errorf("expected no output for nil assertions, got %q", buf.String())
		}
	})
}

// TestWriteSkippedTests_Rendering verifies the skipped tests section
// in the text report.
func TestWriteSkippedTests_Rendering(t *testing.T) {
	s := newQualityStyles()

	t.Run("nil_summary", func(t *testing.T) {
		var buf bytes.Buffer
		writeSkippedTests(&buf, nil, s)
		if buf.Len() != 0 {
			t.Errorf("expected no output for nil summary, got %q", buf.String())
		}
	})

	t.Run("zero_skipped", func(t *testing.T) {
		var buf bytes.Buffer
		summary := &taxonomy.PackageSummary{SkippedTests: 0}
		writeSkippedTests(&buf, summary, s)
		if buf.Len() != 0 {
			t.Errorf("expected no output for zero skipped, got %q", buf.String())
		}
	})

	t.Run("some_skipped", func(t *testing.T) {
		var buf bytes.Buffer
		summary := &taxonomy.PackageSummary{
			SkippedTests:     3,
			SkippedTestNames: []string{"TestAlpha", "TestBeta", "TestGamma"},
		}
		writeSkippedTests(&buf, summary, s)
		out := buf.String()
		if !strings.Contains(out, "3 test function(s) skipped") {
			t.Errorf("expected '3 test function(s) skipped' in output, got %q", out)
		}
		if !strings.Contains(out, "TestAlpha") {
			t.Errorf("expected 'TestAlpha' in output, got %q", out)
		}
		if !strings.Contains(out, "TestGamma") {
			t.Errorf("expected 'TestGamma' in output, got %q", out)
		}
		if !strings.Contains(out, "--target") {
			t.Errorf("expected '--target' hint in output, got %q", out)
		}
	})

	t.Run("count_exceeds_names_length", func(t *testing.T) {
		// Invariant violation: SkippedTests > len(SkippedTestNames).
		// The defensive guard (i < len(summary.SkippedTestNames)) must
		// prevent out-of-bounds access.
		var buf bytes.Buffer
		summary := &taxonomy.PackageSummary{
			SkippedTests:     5,
			SkippedTestNames: []string{"TestAlpha", "TestBeta"},
		}
		writeSkippedTests(&buf, summary, s)
		out := buf.String()
		// Header should show the count from SkippedTests (5), not len(names).
		if !strings.Contains(out, "5 test function(s) skipped") {
			t.Errorf("expected '5 test function(s) skipped' in header, got %q", out)
		}
		// Available names should appear.
		if !strings.Contains(out, "TestAlpha") {
			t.Errorf("expected 'TestAlpha' in output, got %q", out)
		}
		if !strings.Contains(out, "TestBeta") {
			t.Errorf("expected 'TestBeta' in output, got %q", out)
		}
		// No panic or out-of-bounds — the function should complete normally.
	})

	t.Run("truncation_at_20", func(t *testing.T) {
		var buf bytes.Buffer
		names := make([]string, 25)
		for i := range names {
			names[i] = fmt.Sprintf("TestFunc%02d", i)
		}
		summary := &taxonomy.PackageSummary{
			SkippedTests:     25,
			SkippedTestNames: names,
		}
		writeSkippedTests(&buf, summary, s)
		out := buf.String()
		// First 20 should appear.
		if !strings.Contains(out, "TestFunc00") {
			t.Errorf("expected 'TestFunc00' in output, got %q", out)
		}
		if !strings.Contains(out, "TestFunc19") {
			t.Errorf("expected 'TestFunc19' in output, got %q", out)
		}
		// 21st should NOT appear as a list item.
		if strings.Contains(out, "TestFunc20") {
			t.Errorf("expected 'TestFunc20' to be truncated, got %q", out)
		}
		// Header should show the full count (25), not truncated count.
		if !strings.Contains(out, "25 test function(s) skipped") {
			t.Errorf("expected '25 test function(s) skipped' in header, got %q", out)
		}
		// Truncation message.
		if !strings.Contains(out, "... and 5 more") {
			t.Errorf("expected '... and 5 more' in output, got %q", out)
		}
	})
}

// TestWriteText_MultiReportSeparator verifies that a blank line separator
// appears between multiple reports.
func TestWriteText_MultiReportSeparator(t *testing.T) {
	reports := []taxonomy.QualityReport{
		{
			TestFunction: "TestA",
			TargetFunction: taxonomy.FunctionTarget{
				Function: "A",
				Package:  "pkg",
			},
			ContractCoverage: taxonomy.ContractCoverage{Percentage: 100},
		},
		{
			TestFunction: "TestB",
			TargetFunction: taxonomy.FunctionTarget{
				Function: "B",
				Package:  "pkg",
			},
			ContractCoverage: taxonomy.ContractCoverage{Percentage: 100},
		},
	}

	var buf bytes.Buffer
	if err := WriteText(&buf, reports, nil); err != nil {
		t.Fatalf("WriteText() error = %v", err)
	}
	out := buf.String()

	// The separator between reports is a blank line (two consecutive newlines
	// with only whitespace between them).
	testAIdx := strings.Index(out, "TestA")
	testBIdx := strings.Index(out, "TestB")
	if testAIdx < 0 || testBIdx < 0 {
		t.Fatalf("expected both TestA and TestB in output, got %q", out)
	}
	between := out[testAIdx:testBIdx]
	if !strings.Contains(between, "\n\n") {
		t.Errorf("expected blank line separator between reports, got %q", between)
	}
}

// TestWriteText_GapRowsMalformedGapTargets pins task 4.6(a)+(b) end-to-end
// through WriteText (design D3/D5; spec.md:116-126 "Malformed analyzer input
// degrades deterministically" and spec.md:169-180 "Length-mismatched gap
// targets fall back safely"): when GapTargets is not index-parallel to Gaps
// — shorter, longer, or carrying a zero-valued entry — each gap line must
// use a per-gap owner only where the gap index is within len(GapTargets)
// and the entry's function name is non-empty, and every other gap must
// render exactly the pre-attribution format (no owner prefix), without
// panicking.
//
// The zero-valued mid-slice entry is the shape a defensive ownerByEffectID
// miss leaves in the adapter join, and an entry with an empty function name
// is the scenario's third malformed shape; both are unreachable through
// BuildQualityFromMappings (the join is total by construction — see
// TestBuildQualityFromMappings_DuplicateEffectIDFirstWins in
// internal/adapter) but reach this renderer from truncated or hand-edited
// persisted payloads, so the contract is pinned here directly. On the text
// surface the report-level target label lives in the report header, which
// must keep naming the report target.
func TestWriteText_GapRowsMalformedGapTargets(t *testing.T) {
	s := newQualityStyles()

	base := taxonomy.QualityReport{
		TestFunction: "TestMalformed",
		TestLocation: "src/malformed_test.ts:5:1",
		TargetFunction: taxonomy.FunctionTarget{
			Package:  "example.com/pkg",
			Function: "primary",
			Location: "src/primary.ts:1:1",
		},
		ContractCoverage: taxonomy.ContractCoverage{
			Percentage:       25,
			CoveredCount:     1,
			TotalContractual: 4,
			Gaps: []taxonomy.SideEffect{
				{Type: taxonomy.ReturnValue, Description: "gap zero", Location: "src/a.ts:1"},
				{Type: taxonomy.ErrorReturn, Description: "gap one", Location: "src/b.ts:2"},
				{Type: taxonomy.ReceiverMutation, Description: "gap two", Location: "src/c.ts:3"},
			},
		},
	}

	cases := []struct {
		name       string
		gapTargets []taxonomy.FunctionTarget
		wantLines  []string
	}{
		{
			// Truncated: gaps 1-2 render the pre-attribution format.
			name:       "shorter_than_gaps",
			gapTargets: []taxonomy.FunctionTarget{{Function: "ownerZero"}},
			wantLines: []string{
				"      - [ownerZero] ReturnValue: gap zero (src/a.ts:1)",
				"      - ErrorReturn: gap one (src/b.ts:2)",
				"      - ReceiverMutation: gap two (src/c.ts:3)",
			},
		},
		{
			// The adapter join-miss landing shape: entry 1 is zero-valued
			// (empty function name), so gap one renders the pre-attribution
			// format while its neighbors stay attributed.
			name: "zero_valued_mid_slice",
			gapTargets: []taxonomy.FunctionTarget{
				{Function: "ownerZero"},
				{},
				{Function: "ownerTwo"},
			},
			wantLines: []string{
				"      - [ownerZero] ReturnValue: gap zero (src/a.ts:1)",
				"      - ErrorReturn: gap one (src/b.ts:2)",
				"      - [ownerTwo] ReceiverMutation: gap two (src/c.ts:3)",
			},
		},
		{
			// Longer: all three gaps own their entries; the surplus entries
			// are ignored, never read out of bounds.
			name: "longer_than_gaps",
			gapTargets: []taxonomy.FunctionTarget{
				{Function: "ownerZero"},
				{Function: "ownerOne"},
				{Function: "ownerTwo"},
				{Function: "ownerThree"},
				{Function: "ownerFour"},
			},
			wantLines: []string{
				"      - [ownerZero] ReturnValue: gap zero (src/a.ts:1)",
				"      - [ownerOne] ErrorReturn: gap one (src/b.ts:2)",
				"      - [ownerTwo] ReceiverMutation: gap two (src/c.ts:3)",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			report := base
			report.ContractCoverage.GapTargets = tc.gapTargets

			var buf bytes.Buffer
			if err := WriteText(&buf, []taxonomy.QualityReport{report}, nil); err != nil {
				t.Fatalf("WriteText: %v", err)
			}
			out := buf.String()

			// The exact contiguous gaps block: the styled header (computed
			// through the same expression writeGapsSection uses, so the
			// expectation holds under any lipgloss profile) followed by the
			// plain gap lines. A test reaching this assertion already proves
			// the malformed slice did not panic.
			wantBlock := s.muted.Render("    Gaps (untested contractual effects):") + "\n"
			for _, line := range tc.wantLines {
				wantBlock += line + "\n"
			}
			if !strings.Contains(out, wantBlock) {
				t.Errorf("malformed GapTargets must degrade per-gap to the pre-attribution format; missing gaps block:\n%s\ngot:\n%s",
					wantBlock, out)
			}

			// The text surface's report-level label: the report header must
			// still name the report target (writeReportHeader renders
			// exactly this expression).
			wantHeader := s.header.Render("=== TestMalformed -> primary ===") + "\n"
			if !strings.Contains(out, wantHeader) {
				t.Errorf("report header must still name the report-level target; missing %q in:\n%s", wantHeader, out)
			}
		})
	}
}

// TestWriteText_GapOwnerEscapingMatchesTargetLabel pins task 4.6(c)
// (design D3/D5; spec.md:140-152, "Analyzer-controlled owner strings are
// escaped"): a hostile analyzer-supplied gap-owner name — carrying pipes, a
// newline, and HTML-significant markup — must receive exactly the same
// treatment as the report-level target label on the text surface. That
// treatment is the identity transform (the text report escapes neither), so
// both names must appear verbatim and no escaped variant may leak in.
func TestWriteText_GapOwnerEscapingMatchesTargetLabel(t *testing.T) {
	s := newQualityStyles()

	// Covers the escaping-relevant character classes in one name: pipes, a
	// newline, and HTML-significant markup.
	const hostile = "Evil|Owner\n<script>alert(1)</script>"

	base := taxonomy.QualityReport{
		TestFunction: "TestHostileOwner",
		TestLocation: "src/hostile_test.ts:9:1",
		ContractCoverage: taxonomy.ContractCoverage{
			Percentage:       0,
			CoveredCount:     0,
			TotalContractual: 1,
			Gaps: []taxonomy.SideEffect{
				{Type: taxonomy.ReturnValue, Description: "gap zero", Location: "src/a.ts:1"},
			},
		},
	}

	// Report A: the hostile name arrives as the gap OWNER, with a benign
	// report-level target.
	attributed := base
	attributed.TargetFunction = taxonomy.FunctionTarget{
		Package:  "example.com/pkg",
		Function: "primary",
		Location: "src/primary.ts:1:1",
	}
	attributed.ContractCoverage.GapTargets = []taxonomy.FunctionTarget{{Function: hostile}}

	var bufA bytes.Buffer
	if err := WriteText(&bufA, []taxonomy.QualityReport{attributed}, nil); err != nil {
		t.Fatalf("WriteText (attributed owner): %v", err)
	}
	outA := bufA.String()

	// The gap line embeds the owner verbatim — exact bytes of the identity
	// transform this surface applies to label names.
	wantGapLine := "      - [" + hostile + "] ReturnValue: gap zero (src/a.ts:1)\n"
	if !strings.Contains(outA, wantGapLine) {
		t.Errorf("hostile owner must render verbatim in the gap line (the text surface's label treatment); missing %q in:\n%s",
			wantGapLine, outA)
	}

	// Report B: the same hostile name arrives as the report-level target —
	// the pre-existing label path this scenario holds the owner to. The
	// header must embed it through exactly the expression writeReportHeader
	// uses, so the expectation holds under any lipgloss profile.
	reportTarget := base
	reportTarget.TargetFunction = taxonomy.FunctionTarget{
		Package:  "example.com/pkg",
		Function: hostile,
		Location: "src/hostile.ts:1:1",
	}
	reportTarget.ContractCoverage.GapTargets = nil

	var bufB bytes.Buffer
	if err := WriteText(&bufB, []taxonomy.QualityReport{reportTarget}, nil); err != nil {
		t.Fatalf("WriteText (report target): %v", err)
	}
	outB := bufB.String()

	wantHeader := s.header.Render(fmt.Sprintf("=== %s -> %s ===", "TestHostileOwner", hostile)) + "\n"
	if !strings.Contains(outB, wantHeader) {
		t.Errorf("hostile report target must render verbatim in the report header (the identical label treatment); missing %q in:\n%s",
			wantHeader, outB)
	}

	// The equality the scenario mandates: both label paths embed the
	// identical raw bytes of the hostile name.
	if !strings.Contains(outA, hostile) {
		t.Errorf("attributed owner: output must embed the hostile name verbatim:\n%s", outA)
	}
	if !strings.Contains(outB, hostile) {
		t.Errorf("report target: output must embed the hostile name verbatim:\n%s", outB)
	}

	// And neither output may carry an escaped variant — the text surface
	// must not treat owner names differently from report-target names.
	for _, escaped := range []string{"\\|", "&lt;", "&gt;", "\\<", "\\>"} {
		if strings.Contains(outA, escaped) {
			t.Errorf("attributed owner: text output must not escape owner names; found %q in:\n%s", escaped, outA)
		}
		if strings.Contains(outB, escaped) {
			t.Errorf("report target: text output must not escape target names; found %q in:\n%s", escaped, outB)
		}
	}
}
