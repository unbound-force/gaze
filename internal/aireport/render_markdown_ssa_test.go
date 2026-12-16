package aireport

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/unbound-force/gaze/v2/internal/taxonomy"
)

// Spec 041 T022: the markdown SSA callout pairs each degraded package
// with its sanitized degradation cause as "<package>: <cause>", falling
// back to the package name alone when the cause is absent, misaligned,
// or empty (contracts/cause-format.md). These tests render the shared
// payload fixture with a rewired quality summary; with only the quality
// section selected the callout is the report's last line, so the exact
// callout bytes — including the single-line property — are pinned with
// HasSuffix.

// ssaFixture loads payload-full.json and rewires its quality summary's
// SSA-degradation fields. SSADegraded is derived from the package list
// so the healthy case cannot drift from the degraded cases.
func ssaFixture(t *testing.T, pkgs []string, details []taxonomy.SSADegradedPackage) *ReportPayload {
	t.Helper()
	p := loadPayloadFixture(t, "payload-full.json")

	var out qualityOutput
	if err := json.Unmarshal(p.Quality, &out); err != nil {
		t.Fatalf("decoding quality fixture: %v", err)
	}
	if out.Summary == nil {
		t.Fatal("payload-full.json has no quality summary")
	}
	out.Summary.SSADegraded = len(pkgs) > 0
	out.Summary.SSADegradedPackages = pkgs
	out.Summary.SSADegradedDetails = details
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatalf("marshalling quality fixture: %v", err)
	}
	p.Quality = raw
	p.Metadata.Sections = sectionSetOf(SectionQuality).List()
	return p
}

// renderSSA renders p with no AI outcome, failing the test on error.
func renderSSA(t *testing.T, p *ReportPayload) string {
	t.Helper()
	out, err := RenderMarkdown(p, AIOutcome{})
	if err != nil {
		t.Fatalf("RenderMarkdown: %v", err)
	}
	return out
}

// calloutPrefix is the callout's fixed head, byte-identical before and
// after spec 041 T022.
const calloutPrefix = "> ⚠️ SSA analysis degraded for "

// TestRenderMarkdown_SSACalloutCarriesCausesInOrder pins the
// cause-bearing callout: entries render in package order, each as
// "<package>: <cause>", on the single blockquote line.
func TestRenderMarkdown_SSACalloutCarriesCausesInOrder(t *testing.T) {
	pkgs := []string{
		"github.com/example/project/internal/legacy",
		"github.com/example/project/internal/baz",
	}
	details := []taxonomy.SSADegradedPackage{
		{Package: pkgs[0], Cause: "cannot parse file internal/legacy/old.go: unexpected token"},
		{Package: pkgs[1], Cause: "SSA build failed: type error in baz.go:12"},
	}
	out := renderSSA(t, ssaFixture(t, pkgs, details))

	want := calloutPrefix + "2 package(s): " +
		"github.com/example/project/internal/legacy: cannot parse file internal/legacy/old.go: unexpected token, " +
		"github.com/example/project/internal/baz: SSA build failed: type error in baz.go:12"
	if !strings.HasSuffix(out, want+"\n") {
		t.Errorf("callout = %q, want report ending in %q", out, want+"\n")
	}
}

// TestRenderMarkdown_SSACalloutFallsBackToPackageName pins the
// defensive fallback: a cause that is absent, misaligned with the
// packages list, or empty renders the package name alone — never a
// dangling ": ".
func TestRenderMarkdown_SSACalloutFallsBackToPackageName(t *testing.T) {
	const legacy = "github.com/example/project/internal/legacy"
	const baz = "github.com/example/project/internal/baz"
	cases := []struct {
		name    string
		pkgs    []string
		details []taxonomy.SSADegradedPackage
		want    string
	}{
		{
			name: "details absent",
			pkgs: []string{legacy},
			want: calloutPrefix + "1 package(s): " + legacy,
		},
		{
			name: "details shorter than packages",
			pkgs: []string{legacy, baz},
			details: []taxonomy.SSADegradedPackage{
				{Package: legacy, Cause: "cause for the first"},
			},
			want: calloutPrefix + "2 package(s): " + legacy + ": cause for the first, " + baz,
		},
		{
			name: "empty cause",
			pkgs: []string{legacy},
			details: []taxonomy.SSADegradedPackage{
				{Package: legacy, Cause: ""},
			},
			want: calloutPrefix + "1 package(s): " + legacy,
		},
		{
			name: "details longer than packages",
			pkgs: []string{legacy},
			details: []taxonomy.SSADegradedPackage{
				{Package: legacy, Cause: "real cause"},
				{Package: "github.com/example/project/internal/spare", Cause: "spare cause"},
			},
			want: calloutPrefix + "1 package(s): " + legacy + ": real cause",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := renderSSA(t, ssaFixture(t, tc.pkgs, tc.details))
			if !strings.HasSuffix(out, tc.want+"\n") {
				t.Errorf("callout = %q, want report ending in %q", out, tc.want+"\n")
			}
		})
	}
}

// TestRenderMarkdown_SSACalloutEscapesCauseMarkup pins advisory #1: a
// cause carrying "<script>", "|", and a backtick renders with every
// markup byte escaped — no HTML tag, no cell-breaking pipe, no code
// span — without breaking the surrounding callout structure.
func TestRenderMarkdown_SSACalloutEscapesCauseMarkup(t *testing.T) {
	const legacy = "github.com/example/project/internal/legacy"
	cause := "boom <script> | `tick`"
	out := renderSSA(t, ssaFixture(t,
		[]string{legacy},
		[]taxonomy.SSADegradedPackage{{Package: legacy, Cause: cause}}))

	want := calloutPrefix + "1 package(s): " + legacy + ": boom \\<script\\> \\| \\`tick\\`"
	if !strings.HasSuffix(out, want+"\n") {
		t.Errorf("callout = %q, want report ending in %q", out, want+"\n")
	}
}

// TestRenderMarkdown_SSACalloutFlattensCauseNewlines pins the
// renderer's half of the sanitizer's no-newline guarantee: even a
// hostile multi-line cause cannot split the callout across lines.
func TestRenderMarkdown_SSACalloutFlattensCauseNewlines(t *testing.T) {
	const legacy = "github.com/example/project/internal/legacy"
	cause := "first line\nsecond line\r\nthird"
	out := renderSSA(t, ssaFixture(t,
		[]string{legacy},
		[]taxonomy.SSADegradedPackage{{Package: legacy, Cause: cause}}))

	want := calloutPrefix + "1 package(s): " + legacy + ": first line second line third"
	if !strings.HasSuffix(out, want+"\n") {
		t.Errorf("callout = %q, want report ending in %q", out, want+"\n")
	}
}

// TestRenderMarkdown_SSACalloutMaxLengthCauseStaysOnOneLine pins the
// sanitizer's cap at the renderer: a cause at the 200-rune maximum
// (199 runes plus the "…" truncation marker, contracts/cause-format.md)
// renders whole on the single callout line — never truncated to the
// 200-byte callout detail bound, never wrapped.
func TestRenderMarkdown_SSACalloutMaxLengthCauseStaysOnOneLine(t *testing.T) {
	const legacy = "github.com/example/project/internal/legacy"
	cause := strings.Repeat("x", 199) + "…"
	if got := utf8.RuneCountInString(cause); got != 200 {
		t.Fatalf("cause length = %d runes, want 200", got)
	}
	out := renderSSA(t, ssaFixture(t,
		[]string{legacy},
		[]taxonomy.SSADegradedPackage{{Package: legacy, Cause: cause}}))

	want := calloutPrefix + "1 package(s): " + legacy + ": " + cause
	if !strings.HasSuffix(out, want+"\n") {
		t.Errorf("max-length cause must render whole on one line; callout = %q", out)
	}
	// The whole cause (200 runes, 202 bytes) is present: the renderer
	// did not cut it back to a byte bound.
	if !strings.Contains(out, cause) {
		t.Error("rendered report lost part of the 200-rune cause")
	}
}

// TestRenderMarkdown_SSACalloutDeterministicBytes pins the renderer's
// byte-determinism on a cause-bearing payload: two independent
// decode-and-render passes produce identical bytes.
func TestRenderMarkdown_SSACalloutDeterministicBytes(t *testing.T) {
	const legacy = "github.com/example/project/internal/legacy"
	pkgs := []string{legacy}
	details := []taxonomy.SSADegradedPackage{
		{Package: legacy, Cause: "boom <script> | `tick`"},
	}
	first := renderSSA(t, ssaFixture(t, pkgs, details))
	second := renderSSA(t, ssaFixture(t, pkgs, details))
	if first != second {
		t.Error("same cause-bearing payload must render byte-identical reports")
	}
}

// TestRenderMarkdown_SSACalloutAbsentWhenNotDegraded pins the negative
// case: a healthy quality summary renders its section without any SSA
// callout.
func TestRenderMarkdown_SSACalloutAbsentWhenNotDegraded(t *testing.T) {
	out := renderSSA(t, ssaFixture(t, nil, nil))
	if strings.Contains(out, "SSA analysis degraded") {
		t.Error("healthy payload must not render the SSA callout")
	}
	if !strings.Contains(out, "## 🧪 Quality Summary") {
		t.Error("quality section must still render")
	}
}
