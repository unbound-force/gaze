package crap

import (
	"bytes"
	"strings"
	"testing"

	"github.com/unbound-force/gaze/v2/internal/taxonomy"
)

// Spec 041 T027 (specs/041-ssa-go127-degradation/contracts/
// all-degraded.md, FR-008/FR-010): when every analyzable package is
// SSA-degraded, the text report carries a header-level
// tooling-limitation notice immediately before "--- Summary ---",
// distinct from the per-package list that writeSSADiagnostics keeps
// rendering after the summary. These tests pin the contractual
// wording, the 80-column wrap, the position, and the suppression on
// partial and healthy runs.

// TestWriteAllDegradedHeader_RendersContractNotice pins the exact
// rendering: a leading blank line (sibling-section convention), the ⚠
// prefix at the per-package section's indent, and the contractual
// wording wrapped at ssaDiagMaxCols columns with continuations
// indented under the notice text. The wording is the contract
// (all-degraded.md), so the byte pin is deliberate: any phrasing
// change fails here first.
func TestWriteAllDegradedHeader_RendersContractNotice(t *testing.T) {
	var buf bytes.Buffer
	writeAllDegradedHeader(&buf, true)
	want := "\n" +
		"  ⚠ SSA analysis degraded in all packages — contract coverage and GazeCRAP are\n" +
		"    unavailable due to a tooling limitation, not a coverage gap.\n"
	if got := buf.String(); got != want {
		t.Errorf("writeAllDegradedHeader =\n%q\nwant\n%q", got, want)
	}
	assertSSASectionWidth(t, buf.String())
}

// TestWriteAllDegradedHeader_SuppressedWhenNotAllDegraded pins the
// FR-010 rendering side: a false flag emits nothing — not even the
// leading blank line — so partial, healthy, and external-analyzer
// runs keep byte-identical output.
func TestWriteAllDegradedHeader_SuppressedWhenNotAllDegraded(t *testing.T) {
	var buf bytes.Buffer
	writeAllDegradedHeader(&buf, false)
	if got := buf.String(); got != "" {
		t.Errorf("writeAllDegradedHeader(false) = %q, want empty output", got)
	}
}

// TestWriteText_AllDegradedHeaderBeforeSummary wires the flag through
// WriteText end to end (SC-004): the notice lands before
// "--- Summary ---", and both blocks appear in an all-degraded run —
// the header notice is distinct from the per-package list, which keeps
// its existing position after the summary.
func TestWriteText_AllDegradedHeaderBeforeSummary(t *testing.T) {
	rpt := &Report{
		Scores: []Score{
			{Package: "pkg", Function: "Foo", File: "foo.go", Line: 10, Complexity: 1, LineCoverage: 100, CRAP: 1.0},
		},
		Summary: Summary{
			TotalFunctions:      1,
			AvgComplexity:       1,
			AvgLineCoverage:     100,
			AvgCRAP:             1.0,
			CRAPThreshold:       15,
			SSAAllDegraded:      true,
			SSADegradedPackages: []string{"github.com/example/proj/internal/foo"},
			SSADegradedDetails: []taxonomy.SSADegradedPackage{{
				Package: "github.com/example/proj/internal/foo",
				Cause:   "SSA build failed",
			}},
		},
	}
	var buf bytes.Buffer
	if err := WriteText(&buf, rpt); err != nil {
		t.Fatalf("WriteText: %v", err)
	}
	out := buf.String()

	noticeAt := strings.Index(out, "SSA analysis degraded in all packages")
	if noticeAt < 0 {
		t.Fatalf("all-degraded notice missing from WriteText output:\n%s", out)
	}
	summaryAt := strings.Index(out, "--- Summary ---")
	if summaryAt < 0 {
		t.Fatalf("summary section missing from WriteText output:\n%s", out)
	}
	if noticeAt > summaryAt {
		t.Errorf("all-degraded notice at %d renders after --- Summary --- at %d:\n%s",
			noticeAt, summaryAt, out)
	}
	if !strings.Contains(out, "tooling limitation, not a coverage gap") {
		t.Errorf("notice wording incomplete in WriteText output:\n%s", out)
	}

	// The per-package section still renders in its existing position:
	// when all-degraded, both blocks appear.
	perPkgAt := strings.Index(out, "SSA construction failed for 1 package(s):")
	if perPkgAt < 0 {
		t.Errorf("per-package degraded section missing from all-degraded output:\n%s", out)
	} else if perPkgAt < summaryAt {
		t.Errorf("per-package section at %d moved before the summary at %d (writeSSADiagnostics position must not change):\n%s",
			perPkgAt, summaryAt, out)
	}
	if !strings.Contains(out, "    - github.com/example/proj/internal/foo: SSA build failed\n") {
		t.Errorf("per-package cause row missing from all-degraded output:\n%s", out)
	}
}

// TestWriteText_AllDegradedHeaderSuppression pins FR-010's negative
// cases: a partially degraded run keeps the per-package section but
// never the header notice, and a healthy run renders neither.
func TestWriteText_AllDegradedHeaderSuppression(t *testing.T) {
	score := Score{Package: "pkg", Function: "Foo", File: "foo.go", Line: 10,
		Complexity: 1, LineCoverage: 100, CRAP: 1.0}
	base := Summary{
		TotalFunctions:  1,
		AvgComplexity:   1,
		AvgLineCoverage: 100,
		AvgCRAP:         1.0,
		CRAPThreshold:   15,
	}
	tests := []struct {
		name       string
		summary    Summary
		wantNotice bool
		wantPerPkg bool
	}{
		{
			name: "partial degradation keeps per-package section only",
			summary: func() Summary {
				s := base
				s.SSADegradedPackages = []string{"pkg/a"}
				s.SSADegradedDetails = []taxonomy.SSADegradedPackage{{Package: "pkg/a", Cause: "boom"}}
				return s
			}(),
			wantPerPkg: true,
		},
		{
			name:    "healthy run renders neither block",
			summary: base,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rpt := &Report{Scores: []Score{score}, Summary: tc.summary}
			var buf bytes.Buffer
			if err := WriteText(&buf, rpt); err != nil {
				t.Fatalf("WriteText: %v", err)
			}
			out := buf.String()
			if got := strings.Contains(out, "SSA analysis degraded in all packages"); got != tc.wantNotice {
				t.Errorf("all-degraded notice presence = %v, want %v:\n%s", got, tc.wantNotice, out)
			}
			if got := strings.Contains(out, "SSA construction failed"); got != tc.wantPerPkg {
				t.Errorf("per-package section presence = %v, want %v:\n%s", got, tc.wantPerPkg, out)
			}
		})
	}
}
