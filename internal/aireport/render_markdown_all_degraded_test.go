package aireport

import (
	"strings"
	"testing"

	"github.com/unbound-force/gaze/v2/internal/taxonomy"
)

// Spec 041 T028 (specs/041-ssa-go127-degradation/contracts/
// all-degraded.md, FR-008/FR-010): when SSA construction failed for
// every analyzable package, the markdown report opens with a
// document-top tooling-limitation callout after the metadata header
// and before the AI summary slot and the first section, so the
// tooling-limited framing precedes any AI narrative about the
// 0%-everywhere numbers it explains. The run-level flag is distinct
// from the per-package list writeSSACallout keeps rendering in the
// quality section, and nothing is emitted when the flag is false —
// partial, healthy, and external-analyzer runs keep byte-identical
// output.

// allDegradedCalloutLine is the full document-top callout line: the ⚠️
// blockquote prefix plus the contractually fixed notice body. Built
// from the production constant so the test and renderer cannot drift.
const allDegradedCalloutLine = "> ⚠️ " + allDegradedNotice

// TestWriteAllDegradedCallout_RendersContractNotice pins the exact
// callout bytes: the ⚠️ blockquote prefix, the contract wording, and
// the blank line that separates the callout from the content after it.
func TestWriteAllDegradedCallout_RendersContractNotice(t *testing.T) {
	var b strings.Builder
	writeAllDegradedCallout(&b, true)
	if got, want := b.String(), allDegradedCalloutLine+"\n\n"; got != want {
		t.Errorf("writeAllDegradedCallout(true) =\n%q\nwant\n%q", got, want)
	}
}

// TestWriteAllDegradedCallout_SuppressedWhenNotAllDegraded pins the
// FR-010 suppression: a false flag emits nothing at all — not even a
// blank line — so healthy and partial runs keep byte-identical output.
func TestWriteAllDegradedCallout_SuppressedWhenNotAllDegraded(t *testing.T) {
	var b strings.Builder
	writeAllDegradedCallout(&b, false)
	if got := b.String(); got != "" {
		t.Errorf("writeAllDegradedCallout(false) = %q, want empty output", got)
	}
}

// TestRenderMarkdown_AllDegradedCalloutAtDocumentTop pins the callout's
// position in the rendered document: after the metadata header, before
// the AI summary slot, and before the first section heading.
func TestRenderMarkdown_AllDegradedCalloutAtDocumentTop(t *testing.T) {
	p := loadPayloadFixture(t, "payload-full.json")
	p.Summary.SSAAllDegraded = true
	out, err := RenderMarkdown(p, AIOutcome{Answer: validAnswer()})
	if err != nil {
		t.Fatalf("RenderMarkdown: %v", err)
	}

	calloutAt := strings.Index(out, allDegradedCalloutLine)
	if calloutAt < 0 {
		t.Fatal("all-degraded callout missing from rendered report")
	}
	metaAt := strings.Index(out, "Gaze Version: ")
	slotAt := strings.Index(out, "<!-- gaze:ai-summary -->")
	crapAt := strings.Index(out, "## 📊 CRAP Summary")
	if metaAt < 0 || calloutAt < metaAt {
		t.Errorf("callout at %d must follow the metadata header (Gaze Version line at %d)", calloutAt, metaAt)
	}
	if slotAt < 0 || calloutAt > slotAt {
		t.Errorf("callout at %d must precede the AI summary slot (slot at %d)", calloutAt, slotAt)
	}
	if crapAt < 0 || calloutAt > crapAt {
		t.Errorf("callout at %d must precede the first section heading (CRAP heading at %d)", calloutAt, crapAt)
	}
}

// TestRenderMarkdown_AllDegradedBothBlocksRender pins the contract's
// both-blocks case: an all-degraded run renders the document-top
// callout and the per-package list with causes, and the document-top
// callout comes first.
func TestRenderMarkdown_AllDegradedBothBlocksRender(t *testing.T) {
	pkgs := []string{
		"github.com/example/project/internal/legacy",
		"github.com/example/project/internal/baz",
	}
	details := []taxonomy.SSADegradedPackage{
		{Package: pkgs[0], Cause: "cannot parse file internal/legacy/old.go: unexpected token"},
		{Package: pkgs[1], Cause: "SSA build failed: type error in baz.go:12"},
	}
	p := ssaFixture(t, pkgs, details)
	p.Summary.SSAAllDegraded = true
	out := renderSSA(t, p)

	calloutAt := strings.Index(out, allDegradedCalloutLine)
	perPkgAt := strings.Index(out, calloutPrefix)
	if calloutAt < 0 {
		t.Fatal("document-top all-degraded callout missing from all-degraded report")
	}
	if perPkgAt < 0 {
		t.Fatal("per-package SSA callout missing from the quality section of an all-degraded report")
	}
	if calloutAt > perPkgAt {
		t.Errorf("document-top callout at %d must precede the per-package callout at %d", calloutAt, perPkgAt)
	}
}

// TestRenderMarkdown_AllDegradedCalloutSectionIndependent pins the
// callout's independence from section selection: the all-degraded flag
// is a run-level property, so a CRAP-only report still opens with the
// callout, while the per-package list stays bound to the quality
// section and does not render.
func TestRenderMarkdown_AllDegradedCalloutSectionIndependent(t *testing.T) {
	p := loadPayloadFixture(t, "payload-full.json")
	p.Summary.SSAAllDegraded = true
	p.Metadata.Sections = sectionSetOf(SectionCRAP).List()
	out, err := RenderMarkdown(p, AIOutcome{})
	if err != nil {
		t.Fatalf("RenderMarkdown: %v", err)
	}

	if !strings.Contains(out, allDegradedCalloutLine) {
		t.Error("all-degraded callout missing from a CRAP-only report")
	}
	if strings.Contains(out, calloutPrefix) {
		t.Error("per-package SSA callout rendered although the quality section is not selected")
	}
}

// TestRenderMarkdown_AllDegradedCalloutSuppressedWhenFlagAbsent pins
// the FR-010 negative cases: partial degradation renders the
// per-package callout but never the all-degraded callout, and a
// healthy report renders neither.
func TestRenderMarkdown_AllDegradedCalloutSuppressedWhenFlagAbsent(t *testing.T) {
	t.Run("partial degradation renders the per-package callout only", func(t *testing.T) {
		pkgs := []string{"github.com/example/project/internal/legacy"}
		details := []taxonomy.SSADegradedPackage{{Package: pkgs[0], Cause: "type error in old.go:12"}}
		out := renderSSA(t, ssaFixture(t, pkgs, details))
		if strings.Contains(out, allDegradedCalloutLine) {
			t.Error("all-degraded callout rendered although only some packages are degraded")
		}
		if !strings.Contains(out, calloutPrefix) {
			t.Error("per-package SSA callout missing from the partially degraded report")
		}
	})
	t.Run("healthy report renders no SSA callout", func(t *testing.T) {
		out := renderSSA(t, ssaFixture(t, nil, nil))
		if strings.Contains(out, allDegradedCalloutLine) {
			t.Error("all-degraded callout rendered although no package is degraded")
		}
		if strings.Contains(out, calloutPrefix) {
			t.Error("per-package SSA callout rendered although no package is degraded")
		}
	})
}
