package crap

import (
	"bytes"
	"strings"
	"testing"

	"github.com/unbound-force/gaze/v2/internal/taxonomy"
)

// Spec 041 T029 (specs/041-ssa-go127-degradation/contracts/
// all-degraded.md, FR-008/FR-010): the HTML report renders a prominent
// header-level banner when every analyzable package is SSA-degraded,
// stating the tooling-limitation framing so a 0%-contract-coverage-
// everywhere report reads as a tooling problem rather than a coverage
// problem. The banner is keyed on Summary.SSAAllDegraded alone — the
// same gate the text (writeAllDegradedHeader) and markdown
// (writeAllDegradedCallout) surfaces use — and renders in the document
// header area above the summary section, distinct from the per-package
// diagnostic list that keeps its existing position after the summary.
// Suppressed runs keep byte-identical HTML.

// allDegradedBanner is the exact banner markup the template renders:
// the contract wording (all-degraded.md Wording section — three
// required points, exact phrasing) inside the red tooling-failure
// banner. The wording is the contract, so the byte pin is deliberate:
// any phrasing or markup change fails here first.
const allDegradedBanner = `<div class="banner" role="alert"><strong>⚠ SSA analysis degraded in all packages — contract coverage and GazeCRAP are unavailable due to a tooling limitation, not a coverage gap.</strong></div>`

// TestWriteHTML_AllDegradedBannerRendersContractNotice pins the
// end-to-end rendering (SC-004): an all-degraded run emits the banner
// with the exact contract wording, positioned in the header area —
// after the document title, before the summary section — and both
// blocks appear: the banner is distinct from the per-package list,
// which keeps its existing position after the summary.
func TestWriteHTML_AllDegradedBannerRendersContractNotice(t *testing.T) {
	report := &Report{
		Scores: []Score{{
			Package: "pkg", Function: "Foo", File: "foo.go", Line: 10,
			Complexity: 1, LineCoverage: 100, CRAP: 1,
		}},
		Summary: Summary{
			TotalFunctions:      1,
			CRAPThreshold:       15,
			SSAAllDegraded:      true,
			SSADegradedPackages: []string{"github.com/example/proj/internal/foo"},
			SSADegradedDetails: []taxonomy.SSADegradedPackage{{
				Package: "github.com/example/proj/internal/foo",
				Cause:   "SSA build failed",
			}},
		},
	}

	var output bytes.Buffer
	if err := WriteHTML(&output, report); err != nil {
		t.Fatalf("WriteHTML failed: %v", err)
	}
	html := output.String()

	if !strings.Contains(html, allDegradedBanner) {
		t.Errorf("all-degraded banner missing or malformed\nwant %q\nHTML:\n%s", allDegradedBanner, html)
	}

	// Position (SC-004 header area): after the document title, before
	// the summary section, and before the per-package diagnostic list.
	titleAt := strings.Index(html, "<h1>Gaze CRAP Report</h1>")
	bannerAt := strings.Index(html, allDegradedBanner)
	summaryAt := strings.Index(html, `<section aria-labelledby="summary">`)
	perPkgAt := strings.Index(html, `<section class="diagnostic" aria-label="SSA degradation">`)
	if titleAt < 0 || bannerAt < 0 || summaryAt < 0 || perPkgAt < 0 {
		t.Fatalf("expected anchors missing (title %d, banner %d, summary %d, per-package %d)\nHTML:\n%s",
			titleAt, bannerAt, summaryAt, perPkgAt, html)
	}
	if bannerAt < titleAt {
		t.Errorf("banner at %d renders before the title at %d:\n%s", bannerAt, titleAt, html)
	}
	if bannerAt > summaryAt {
		t.Errorf("banner at %d renders after the summary section at %d:\n%s", bannerAt, summaryAt, html)
	}
	if bannerAt > perPkgAt {
		t.Errorf("banner at %d renders after the per-package list at %d:\n%s", bannerAt, perPkgAt, html)
	}

	// Both blocks appear in an all-degraded run: the per-package list
	// with causes keeps its existing position after the summary.
	if perPkgAt < summaryAt {
		t.Errorf("per-package list at %d moved before the summary at %d:\n%s", perPkgAt, summaryAt, html)
	}
	if !strings.Contains(html, `<li>github.com/example/proj/internal/foo: SSA build failed</li>`) {
		t.Errorf("per-package cause row missing from all-degraded output:\n%s", html)
	}
}

// TestWriteHTML_AllDegradedBannerSuppressed pins FR-010's negative
// cases: a partially degraded run keeps the per-package diagnostic
// section but never the banner, and a healthy run renders neither. The
// external-analyzer path is indistinguishable from a healthy run at
// this layer — it never sets the SSA summary fields — and the upstream
// derivation gate (T025, TestAnalyze_MiswiredAllDegradedFlagWithout-
// DegradedPkgs) guarantees the flag cannot be set without degraded
// packages.
func TestWriteHTML_AllDegradedBannerSuppressed(t *testing.T) {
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
		wantBanner bool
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
			name:    "healthy run (and external-analyzer path) renders neither block",
			summary: base,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rpt := &Report{Scores: []Score{score}, Summary: tc.summary}
			var output bytes.Buffer
			if err := WriteHTML(&output, rpt); err != nil {
				t.Fatalf("WriteHTML failed: %v", err)
			}
			html := output.String()
			if got := strings.Contains(html, allDegradedBanner); got != tc.wantBanner {
				t.Errorf("banner presence = %v, want %v:\n%s", got, tc.wantBanner, html)
			}
			if got := strings.Contains(html, `<section class="diagnostic"`); got != tc.wantPerPkg {
				t.Errorf("per-package section presence = %v, want %v:\n%s", got, tc.wantPerPkg, html)
			}
			// The banner wording must never leak into a suppressed run —
			// the per-package section's wording is distinct.
			if !tc.wantBanner && strings.Contains(html, "SSA analysis degraded in all packages") {
				t.Errorf("banner wording rendered on a suppressed run:\n%s", html)
			}
		})
	}
}

// TestWriteComparisonHTML_AllDegradedBanner pins the baseline-comparison
// entry point: WriteComparisonHTML builds its view through the same
// buildCRAPHTMLSummary, so an all-degraded comparison report carries
// the banner above the summary section.
func TestWriteComparisonHTML_AllDegradedBanner(t *testing.T) {
	report := &Report{
		Scores: []Score{{
			Package: "pkg", Function: "Foo", File: "foo.go", Line: 10,
			Complexity: 1, LineCoverage: 100, CRAP: 1,
		}},
		Summary: Summary{
			TotalFunctions:      1,
			CRAPThreshold:       15,
			SSAAllDegraded:      true,
			SSADegradedPackages: []string{"pkg/a"},
			SSADegradedDetails:  []taxonomy.SSADegradedPackage{{Package: "pkg/a", Cause: "boom"}},
		},
	}
	result := &ComparisonResult{
		Report:  report,
		Summary: ComparisonSummary{Passed: true},
	}

	var output bytes.Buffer
	if err := WriteComparisonHTML(&output, result); err != nil {
		t.Fatalf("WriteComparisonHTML failed: %v", err)
	}
	html := output.String()

	if !strings.Contains(html, allDegradedBanner) {
		t.Errorf("all-degraded banner missing from comparison HTML\nwant %q\nHTML:\n%s", allDegradedBanner, html)
	}
	bannerAt := strings.Index(html, allDegradedBanner)
	summaryAt := strings.Index(html, `<section aria-labelledby="summary">`)
	if bannerAt < 0 || summaryAt < 0 || bannerAt > summaryAt {
		t.Errorf("banner at %d must render before the summary section at %d:\n%s", bannerAt, summaryAt, html)
	}
}
