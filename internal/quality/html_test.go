package quality

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/unbound-force/gaze/v2/internal/taxonomy"
)

func TestWriteHTML_CompleteStructureAndAvailableFields(t *testing.T) {
	report := taxonomy.QualityReport{
		TestFunction: "TestStore_Save",
		TestLocation: "store_test.go:21:1",
		TargetFunction: taxonomy.FunctionTarget{
			Package:   "example.com/store",
			Function:  "Save",
			Receiver:  "*Store",
			Signature: "func (s *Store) Save(item Item) (int64, error)",
			Location:  "store.go:42:1",
		},
		ContractCoverage: taxonomy.ContractCoverage{
			Percentage:       50,
			CoveredCount:     1,
			TotalContractual: 2,
			Gaps: []taxonomy.SideEffect{{
				Type:        taxonomy.ReturnValue,
				Description: "returns the saved item ID",
				Location:    "store.go:49:2",
			}},
			GapHints: []string{"compare the returned ID"},
			DiscardedReturns: []taxonomy.SideEffect{{
				Type:        taxonomy.ErrorReturn,
				Description: "returns a persistence error",
				Location:    "store.go:49:9",
			}},
			DiscardedReturnHints: []string{"capture and check the error"},
		},
		OverSpecification: taxonomy.OverSpecificationScore{
			Count:       1,
			Ratio:       0.25,
			Suggestions: []string{"assert on the public result instead"},
		},
		AmbiguousEffects: []taxonomy.SideEffect{{
			Type:        taxonomy.LogWrite,
			Description: "writes an audit message",
			Location:    "store.go:45:2",
		}},
		UnmappedAssertions: []taxonomy.AssertionMapping{{
			AssertionLocation: "store_test.go:28:2",
			AssertionType:     taxonomy.AssertionEquality,
			UnmappedReason:    taxonomy.UnmappedReasonNoEffectMatch,
		}},
		AssertionCount:               4,
		AssertionDetectionConfidence: 75,
	}
	summary := &taxonomy.PackageSummary{
		TotalTests:                   2,
		AverageContractCoverage:      60,
		TotalOverSpecifications:      1,
		AssertionDetectionConfidence: 85,
		WorstCoverageTests:           []taxonomy.QualityReport{report},
		ClassificationCounts: &taxonomy.ClassificationCounts{
			Contractual: 3,
			Incidental:  1,
			Ambiguous:   2,
		},
	}

	var output bytes.Buffer
	if err := WriteHTML(&output, []taxonomy.QualityReport{report}, summary); err != nil {
		t.Fatalf("WriteHTML failed: %v", err)
	}

	html := output.String()
	required := []string{
		"<!DOCTYPE html>", `<html lang="en">`, "<head>", "</head>", "<body>", "</body>", "</html>",
		`<meta charset="utf-8">`, `<meta name="viewport"`, "<title>Gaze Quality Report</title>", "<style>",
		"1 test-target pair(s) resolved", "Package Summary", "Tests analyzed</span><strong>2",
		"Average contract coverage</span><strong>60%", "Total over-specifications</span><strong>1",
		"Assertion detection confidence</span><strong>85%", "Classification Counts", "Contractual</span><strong>3",
		"Incidental</span><strong>1", "Ambiguous</span><strong>2", "Lowest Coverage Tests", "50% (1/2)",
		"Test Results", "TestStore_Save", "store_test.go:21:1", "(*Store).Save", "store.go:42:1",
		"func (s *Store) Save(item Item) (int64, error)", "Contract coverage</span><strong>50% (1/2)",
		"Over-specification</span><strong>1 (25%)", "Assertions detected</span><strong>4",
		"Assertion detection confidence</span><strong>75%", "Gaps", "returns the saved item ID",
		"store.go:49:2", "compare the returned ID", "Discarded Returns", "returns a persistence error",
		"store.go:49:9", "capture and check the error", "Remediation Suggestions",
		"assert on the public result instead", "Ambiguous Effects", "writes an audit message",
		"Unmapped Assertions", "store_test.go:28:2", "equality", "no_effect_match",
	}
	for _, value := range required {
		if !strings.Contains(html, value) {
			t.Errorf("expected HTML to contain %q", value)
		}
	}
}

func TestWriteHTML_AbsentOptionalSections(t *testing.T) {
	report := taxonomy.QualityReport{
		TestFunction: "TestParse",
		TestLocation: "parse_test.go:10:1",
		TargetFunction: taxonomy.FunctionTarget{
			Function:  "Parse",
			Signature: "func Parse(string) error",
			Location:  "parse.go:7:1",
		},
		ContractCoverage: taxonomy.ContractCoverage{
			Percentage:       100,
			CoveredCount:     1,
			TotalContractual: 1,
		},
		AssertionCount:               1,
		AssertionDetectionConfidence: 100,
	}
	summary := &taxonomy.PackageSummary{
		TotalTests:                   1,
		AverageContractCoverage:      100,
		AssertionDetectionConfidence: 100,
	}

	var output bytes.Buffer
	if err := WriteHTML(&output, []taxonomy.QualityReport{report}, summary); err != nil {
		t.Fatalf("WriteHTML failed: %v", err)
	}

	html := output.String()
	for _, heading := range []string{
		"Gaps", "Discarded Returns", "Remediation Suggestions", "Ambiguous Effects",
		"Unmapped Assertions", "Classification Counts", "Lowest Coverage Tests",
		"Unavailable analysis", "SSA degradation", "Skipped tests",
	} {
		if strings.Contains(html, heading) {
			t.Errorf("optional section %q should be absent", heading)
		}
	}
	if !strings.Contains(html, "Contract coverage</span><strong>100% (1/1)") {
		t.Error("required available contract coverage is missing")
	}
}

func TestWriteHTML_EmptyDegradedDiagnostics(t *testing.T) {
	names := make([]string, 22)
	for index := range names {
		names[index] = "TestSkipped" + string(rune('A'+index))
	}
	summary := &taxonomy.PackageSummary{
		Reason:                       "test_mapping_unavailable",
		TotalTests:                   22,
		AssertionDetectionConfidence: 40,
		SSADegraded:                  true,
		SSADegradedPackages:          []string{"example.com/store", "example.com/payments"},
		SkippedTests:                 22,
		SkippedTestNames:             names,
	}

	var output bytes.Buffer
	if err := WriteHTML(&output, nil, summary); err != nil {
		t.Fatalf("WriteHTML failed: %v", err)
	}

	html := output.String()
	for _, value := range []string{
		"No test-target pairs were resolved.", "Quality metrics are unavailable.", "test_mapping_unavailable",
		"SSA analysis degraded.", "example.com/store", "example.com/payments",
		"22 test function(s) skipped", "TestSkippedA", "TestSkippedT", "… and 2 more", "--target=FuncName",
		"Tests analyzed</span><strong>22",
	} {
		if !strings.Contains(html, value) {
			t.Errorf("expected diagnostic HTML to contain %q", value)
		}
	}
	for _, unavailableMetric := range []string{"Average contract coverage", "Total over-specifications"} {
		if strings.Contains(html, unavailableMetric) {
			t.Errorf("degraded HTML must not fabricate %q", unavailableMetric)
		}
	}
	if strings.Contains(html, "TestSkippedU") {
		t.Error("skipped test names beyond the display limit must be omitted")
	}
}

func TestWriteHTML_MixedDegradedAndHealthyReportsPreserveAvailableMetrics(t *testing.T) {
	reports := []taxonomy.QualityReport{
		{
			TestFunction: "TestHealthy",
			TargetFunction: taxonomy.FunctionTarget{
				Function: "Healthy",
			},
			ContractCoverage: taxonomy.ContractCoverage{
				Percentage:       75,
				CoveredCount:     3,
				TotalContractual: 4,
			},
			OverSpecification: taxonomy.OverSpecificationScore{Count: 1, Ratio: 0.25},
		},
		{TestFunction: "TestDegraded"},
	}
	summary := &taxonomy.PackageSummary{
		SSADegraded:         true,
		SSADegradedPackages: []string{"example.com/degraded"},
	}

	var output bytes.Buffer
	if err := WriteHTML(&output, reports, summary); err != nil {
		t.Fatalf("WriteHTML failed: %v", err)
	}

	html := output.String()
	if !strings.Contains(html, "Contract coverage</span><strong>75% (3/4)") {
		t.Error("healthy report metrics must remain visible when another package is degraded")
	}
	if !strings.Contains(html, "Target unavailable.") {
		t.Error("degraded report without a target must retain unavailable behavior")
	}
	if strings.Contains(html, "Contract coverage</span><strong>0% (0/0)") {
		t.Error("report without a target must not render unavailable metrics as zero")
	}
}

func TestWriteHTML_AdversarialEscapingAndSelfContainment(t *testing.T) {
	adversarial := `<script>alert("quality")</script>&<img src=x onerror=alert(1)>`
	report := taxonomy.QualityReport{
		TestFunction: adversarial,
		TestLocation: adversarial,
		TargetFunction: taxonomy.FunctionTarget{
			Function:  adversarial,
			Receiver:  adversarial,
			Signature: adversarial,
			Location:  adversarial,
		},
		ContractCoverage: taxonomy.ContractCoverage{
			Gaps: []taxonomy.SideEffect{{
				Type:        taxonomy.SideEffectType(adversarial),
				Description: adversarial,
				Location:    adversarial,
			}},
			GapHints: []string{adversarial},
		},
		OverSpecification: taxonomy.OverSpecificationScore{Suggestions: []string{adversarial}},
		AmbiguousEffects: []taxonomy.SideEffect{{
			Type:        taxonomy.SideEffectType(adversarial),
			Description: adversarial,
			Location:    adversarial,
		}},
		UnmappedAssertions: []taxonomy.AssertionMapping{{
			AssertionLocation: adversarial,
			AssertionType:     taxonomy.AssertionType(adversarial),
			UnmappedReason:    taxonomy.UnmappedReasonType(adversarial),
		}},
	}
	summary := &taxonomy.PackageSummary{
		TotalTests:          1,
		SSADegraded:         true,
		SSADegradedPackages: []string{adversarial},
		SkippedTests:        1,
		SkippedTestNames:    []string{adversarial},
		WorstCoverageTests:  []taxonomy.QualityReport{{TestFunction: adversarial}},
	}

	var output bytes.Buffer
	if err := WriteHTML(&output, []taxonomy.QualityReport{report}, summary); err != nil {
		t.Fatalf("WriteHTML failed: %v", err)
	}

	html := output.String()
	if strings.Contains(html, adversarial) || strings.Contains(html, `<script>alert`) || strings.Contains(html, `<img src=x`) {
		t.Error("source-derived markup was rendered as active HTML")
	}
	if !strings.Contains(html, `&lt;script&gt;alert(&#34;quality&#34;)&lt;/script&gt;&amp;&lt;img`) {
		t.Error("expected adversarial content to appear as escaped text")
	}
	for _, forbidden := range []string{"<link ", "<script", "<img", "@import", "http://", "https://"} {
		if strings.Contains(html, forbidden) {
			t.Errorf("self-contained HTML must not contain %q", forbidden)
		}
	}
	if !strings.Contains(html, "<style>") {
		t.Error("self-contained HTML must include inline styling")
	}
}

func TestWriteHTML_DeterministicBytes(t *testing.T) {
	reports := []taxonomy.QualityReport{{
		TestFunction: "TestDeterministic",
		TargetFunction: taxonomy.FunctionTarget{
			Function: "Deterministic",
		},
		AssertionCount: 1,
	}}
	summary := &taxonomy.PackageSummary{TotalTests: 1}

	var first bytes.Buffer
	if err := WriteHTML(&first, reports, summary); err != nil {
		t.Fatalf("first WriteHTML call failed: %v", err)
	}
	var second bytes.Buffer
	if err := WriteHTML(&second, reports, summary); err != nil {
		t.Fatalf("second WriteHTML call failed: %v", err)
	}

	if !bytes.Equal(first.Bytes(), second.Bytes()) {
		t.Error("identical ordered input produced different HTML bytes")
	}
}

// TestWriteHTML_GapOwnerAttribution pins task 4.3(c) (design D3/D5;
// QEX-FR-002's "Text and HTML gap rows name the owning function" and
// "Go-native gap rows fall back to the report target" scenarios): gap
// list items render the owner as a muted span before the effect type
// when per-gap attribution is present, and byte-identical
// pre-attribution markup — no owner span, no stray colon — when it is
// absent, zero-valued, or shorter than Gaps.
func TestWriteHTML_GapOwnerAttribution(t *testing.T) {
	report := taxonomy.QualityReport{
		TestFunction: "TestProcessOrder",
		TestLocation: "order_test.go:12:1",
		TargetFunction: taxonomy.FunctionTarget{
			Package:  "example.com/order",
			Function: "Process",
			Location: "order.go:30:1",
		},
		ContractCoverage: taxonomy.ContractCoverage{
			Percentage:       33,
			CoveredCount:     1,
			TotalContractual: 3,
			Gaps: []taxonomy.SideEffect{
				{Type: taxonomy.ReturnValue, Description: "returns order ID", Location: "config.go:10:2"},
				{Type: taxonomy.ReceiverMutation, Description: "mutates receiver field saved", Location: "store.go:20:2"},
			},
			GapTargets: []taxonomy.FunctionTarget{
				{Package: "example.com/config", Function: "loadConfig"},
				{Package: "example.com/store", Function: "Save", Receiver: "*Store"},
			},
		},
	}
	summary := &taxonomy.PackageSummary{
		TotalTests:                   1,
		AverageContractCoverage:      33,
		AssertionDetectionConfidence: 100,
	}

	render := func(t *testing.T) string {
		t.Helper()
		var output bytes.Buffer
		if err := WriteHTML(&output, []taxonomy.QualityReport{report}, summary); err != nil {
			t.Fatalf("WriteHTML failed: %v", err)
		}
		return output.String()
	}

	// Attribution present: the exact list-item markup names each gap's
	// owner in a muted span before the effect type.
	html := render(t)
	for _, want := range []string{
		`<li><span class="muted">loadConfig:</span> <strong>ReturnValue</strong>: returns order ID <span class="muted">(config.go:10:2)</span></li>`,
		`<li><span class="muted">(*Store).Save:</span> <strong>ReceiverMutation</strong>: mutates receiver field saved <span class="muted">(store.go:20:2)</span></li>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("attributed gap item missing exact markup %q", want)
		}
	}

	// Attribution absent — the Go-native shape: the same gaps render
	// the pre-attribution markup with no owner span and no stray colon.
	report.ContractCoverage.GapTargets = nil
	html = render(t)
	for _, want := range []string{
		`<li><strong>ReturnValue</strong>: returns order ID <span class="muted">(config.go:10:2)</span></li>`,
		`<li><strong>ReceiverMutation</strong>: mutates receiver field saved <span class="muted">(store.go:20:2)</span></li>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("unattributed gap item must render pre-attribution markup: missing %q", want)
		}
	}
	if strings.Contains(html, `<span class="muted">:</span>`) {
		t.Error("no-owner render must not emit an empty owner span with a stray colon")
	}
	for _, owner := range []string{"loadConfig", "(*Store).Save"} {
		if strings.Contains(html, owner) {
			t.Errorf("no-owner render must not name owner %q", owner)
		}
	}

	// Degraded attribution — a zero-valued entry and a slice shorter
	// than Gaps — renders owners only at usable indices (design D3's
	// fallback guards).
	report.ContractCoverage.Gaps = append(report.ContractCoverage.Gaps,
		taxonomy.SideEffect{Type: taxonomy.ErrorReturn, Description: "returns error", Location: "order.go:35:2"})
	report.ContractCoverage.GapTargets = []taxonomy.FunctionTarget{
		{Package: "example.com/config", Function: "loadConfig"},
		{}, // zero-valued entry: falls back
	}
	html = render(t)
	if want := `<li><span class="muted">loadConfig:</span> <strong>ReturnValue</strong>: returns order ID <span class="muted">(config.go:10:2)</span></li>`; !strings.Contains(html, want) {
		t.Errorf("attributed gap 0 must keep its owner markup: missing %q", want)
	}
	for _, want := range []string{
		`<li><strong>ReceiverMutation</strong>: mutates receiver field saved <span class="muted">(store.go:20:2)</span></li>`,
		`<li><strong>ErrorReturn</strong>: returns error <span class="muted">(order.go:35:2)</span></li>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("gap without a usable owner must render pre-attribution markup: missing %q", want)
		}
	}
}

// TestWriteHTML_GapRowsMalformedGapTargets pins task 4.6(a)+(b) (design
// D3/D5; spec.md:116-126 "Malformed analyzer input degrades
// deterministically" and spec.md:169-180 "Length-mismatched gap targets
// fall back safely") on the malformed shapes TestWriteHTML_GapOwnerAttribution
// above does not reach: a zero-valued entry MID-SLICE (an owner follows the
// fallback position, proving the fallback is per-gap, not
// "everything after the first bad entry") and a GapTargets slice LONGER
// than Gaps (surplus entries ignored, never read out of bounds). Every
// unowned gap must render the pre-attribution markup, the report-level
// target label must stay present, and the render must not panic.
//
// The zero-valued mid-slice entry is the shape a defensive ownerByEffectID
// miss leaves in the adapter join; that miss is unreachable through
// BuildQualityFromMappings (the join is total by construction — see
// TestBuildQualityFromMappings_DuplicateEffectIDFirstWins in
// internal/adapter) but reaches this renderer from truncated or hand-edited
// persisted payloads, so the contract is pinned here directly.
func TestWriteHTML_GapRowsMalformedGapTargets(t *testing.T) {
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
		wantItems  []string
	}{
		{
			// Truncated: gaps 1-2 render the pre-attribution markup.
			name:       "shorter_than_gaps",
			gapTargets: []taxonomy.FunctionTarget{{Function: "ownerZero"}},
			wantItems: []string{
				`<li><span class="muted">ownerZero:</span> <strong>ReturnValue</strong>: gap zero <span class="muted">(src/a.ts:1)</span></li>`,
				`<li><strong>ErrorReturn</strong>: gap one <span class="muted">(src/b.ts:2)</span></li>`,
				`<li><strong>ReceiverMutation</strong>: gap two <span class="muted">(src/c.ts:3)</span></li>`,
			},
		},
		{
			// The adapter join-miss landing shape: entry 1 is zero-valued
			// (empty function name), so gap one falls back while gap two —
			// AFTER the fallback position — keeps its owner.
			name: "zero_valued_mid_slice",
			gapTargets: []taxonomy.FunctionTarget{
				{Function: "ownerZero"},
				{},
				{Function: "ownerTwo"},
			},
			wantItems: []string{
				`<li><span class="muted">ownerZero:</span> <strong>ReturnValue</strong>: gap zero <span class="muted">(src/a.ts:1)</span></li>`,
				`<li><strong>ErrorReturn</strong>: gap one <span class="muted">(src/b.ts:2)</span></li>`,
				`<li><span class="muted">ownerTwo:</span> <strong>ReceiverMutation</strong>: gap two <span class="muted">(src/c.ts:3)</span></li>`,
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
			wantItems: []string{
				`<li><span class="muted">ownerZero:</span> <strong>ReturnValue</strong>: gap zero <span class="muted">(src/a.ts:1)</span></li>`,
				`<li><span class="muted">ownerOne:</span> <strong>ErrorReturn</strong>: gap one <span class="muted">(src/b.ts:2)</span></li>`,
				`<li><span class="muted">ownerTwo:</span> <strong>ReceiverMutation</strong>: gap two <span class="muted">(src/c.ts:3)</span></li>`,
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			report := base
			report.ContractCoverage.GapTargets = tc.gapTargets

			var buf bytes.Buffer
			if err := WriteHTML(&buf, []taxonomy.QualityReport{report}, nil); err != nil {
				t.Fatalf("WriteHTML: %v", err)
			}
			html := buf.String()
			for _, want := range tc.wantItems {
				if !strings.Contains(html, want) {
					t.Errorf("malformed GapTargets must degrade per-gap without panicking; missing %q", want)
				}
			}
			// The fallback's anchor on this surface: the report-level target
			// label must stay present.
			if want := "Target: <code>primary</code>"; !strings.Contains(html, want) {
				t.Errorf("report-level target label must stay present; missing %q", want)
			}
		})
	}
}

// TestWriteHTML_GapOwnerEscapingMatchesTargetLabel pins task 4.6(c)
// (design D3/D5; spec.md:140-152, "Analyzer-controlled owner strings are
// escaped"): a hostile analyzer-supplied gap-owner name — carrying pipes, a
// newline, and HTML-significant markup — must pass through the same
// Go html/template contextual auto-escaping as the report-level target
// label on this surface, so it cannot inject markup into the document.
//
// The equality is pinned twice: the hostile owner's muted span and the
// hostile report-target's <code> element must embed the identical escaped
// sequence, AND that sequence must equal the hand-written entity-escaped
// literal, so a regression in either the owner path or the template's
// auto-escaping fails independently.
func TestWriteHTML_GapOwnerEscapingMatchesTargetLabel(t *testing.T) {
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

	// Report B: the same hostile name arrives as the report-level target —
	// the pre-existing label path this scenario holds the owner to.
	reportTarget := base
	reportTarget.TargetFunction = taxonomy.FunctionTarget{
		Package:  "example.com/pkg",
		Function: hostile,
		Location: "src/hostile.ts:1:1",
	}
	reportTarget.ContractCoverage.GapTargets = nil

	render := func(report taxonomy.QualityReport) string {
		var buf bytes.Buffer
		if err := WriteHTML(&buf, []taxonomy.QualityReport{report}, nil); err != nil {
			t.Fatalf("WriteHTML: %v", err)
		}
		return buf.String()
	}
	htmlA := render(attributed)
	htmlB := render(reportTarget)

	// html/template text-context auto-escaping maps < and > to entities and
	// leaves the pipe and newline literal — the same transform the
	// report-target label receives on this surface.
	const escaped = "Evil|Owner\n&lt;script&gt;alert(1)&lt;/script&gt;"

	// The owner renders inside the muted owner span, escaped identically.
	wantOwnerItem := "<li><span class=\"muted\">" + escaped + ":</span> <strong>ReturnValue</strong>: gap zero <span class=\"muted\">(src/a.ts:1)</span></li>"
	if !strings.Contains(htmlA, wantOwnerItem) {
		t.Errorf("hostile owner must render through html/template auto-escaping; missing %q", wantOwnerItem)
	}

	// The report-target label renders inside its <code> element, escaped
	// identically.
	wantTargetLabel := "Target: <code>" + escaped + "</code>"
	if !strings.Contains(htmlB, wantTargetLabel) {
		t.Errorf("hostile report target must render through html/template auto-escaping; missing %q", wantTargetLabel)
	}

	// The equality the scenario mandates: both label paths embed the
	// identical escaped sequence.
	if !strings.Contains(htmlA, escaped) {
		t.Errorf("attributed owner: output must embed the escaped hostile name %q", escaped)
	}
	if !strings.Contains(htmlB, escaped) {
		t.Errorf("report target: output must embed the escaped hostile name %q", escaped)
	}

	// And the raw markup must never reach the document: the escaped owner
	// cannot inject a script element.
	if strings.Contains(htmlA, "<script>") {
		t.Error("attributed owner: raw <script> must not reach the HTML document")
	}
	if strings.Contains(htmlB, "<script>") {
		t.Error("report target: raw <script> must not reach the HTML document")
	}
}

func TestWriteHTML_WriterFailure(t *testing.T) {
	err := WriteHTML(qualityErrorWriter{}, nil, nil)
	if err == nil {
		t.Fatal("expected WriteHTML to return the writer failure")
	}
	if !errors.Is(err, errQualityWrite) {
		t.Errorf("expected wrapped writer error, got %v", err)
	}
	if !strings.Contains(err.Error(), "executing quality HTML template") {
		t.Errorf("expected operation-specific context, got %v", err)
	}
}

var errQualityWrite = errors.New("quality writer failed")

type qualityErrorWriter struct{}

func (qualityErrorWriter) Write([]byte) (int, error) {
	return 0, errQualityWrite
}
