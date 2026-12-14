package crap

import (
	"bytes"
	"strings"
	"testing"

	"github.com/unbound-force/gaze/v2/internal/taxonomy"
)

// Spec 041 T023: the HTML report's SSA-degraded packages list renders
// "<package>: <cause>" per entry (contracts/cause-format.md, FR-005).
// Composition happens in the view builder (degradedHTMLEntries) with the
// same fallback contract as the text (writeSSADiagnostics) and markdown
// (ssaCalloutEntry) surfaces; entries reach the template as plain
// strings, and html/template's contextual escaper is the single escaping
// boundary (binding advisory #1: the sanitizer passes <, >, &, and
// quotes through untouched — no template.HTML, no pre-escaping).

// TestWriteHTML_SSADegradedRendersCauses pins the end-to-end row format:
// each degraded package lists "<package>: <cause>" in list order inside
// the existing diagnostic section, whose chrome is unchanged.
func TestWriteHTML_SSADegradedRendersCauses(t *testing.T) {
	pkgs := []string{
		"github.com/example/proj/internal/foo",
		"example.com/baz",
	}
	report := &Report{
		Scores: []Score{{
			Package: "pkg", Function: "Foo", File: "foo.go", Line: 10,
			Complexity: 1, LineCoverage: 100, CRAP: 1,
		}},
		Summary: Summary{
			TotalFunctions:      1,
			CRAPThreshold:       15,
			SSADegradedPackages: pkgs,
			SSADegradedDetails: []taxonomy.SSADegradedPackage{
				{Package: pkgs[0], Cause: "SSA build failed"},
				{Package: pkgs[1], Cause: "type error in baz.go:12"},
			},
		},
	}

	var output bytes.Buffer
	if err := WriteHTML(&output, report); err != nil {
		t.Fatalf("WriteHTML failed: %v", err)
	}

	html := output.String()
	for _, want := range []string{
		`<li>github.com/example/proj/internal/foo: SSA build failed</li>`,
		`<li>example.com/baz: type error in baz.go:12</li>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("expected degraded row %q\nHTML:\n%s", want, html)
		}
	}
	// The package-alone row format is gone when a cause is present.
	if strings.Contains(html, `<li>github.com/example/proj/internal/foo</li>`) {
		t.Errorf("package-only row rendered despite a cause:\n%s", html)
	}
	// Rows keep the packages-list order (index-aligned by contract).
	if foo, baz := strings.Index(html, "foo: SSA build failed"), strings.Index(html, "baz: type error"); foo > baz {
		t.Errorf("degraded rows out of order: foo row at %d, baz row at %d\n%s", foo, baz, html)
	}
	// Section structure and classes are unchanged from the pre-cause
	// rendering.
	for _, want := range []string{
		`<section class="diagnostic" aria-label="SSA degradation">`,
		"<strong>SSA analysis degraded.</strong>",
		"Contract coverage and GazeCRAP metrics are partial.",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("degraded section chrome missing %q\nHTML:\n%s", want, html)
		}
	}
}

// TestWriteHTML_SSADegradedCauseIsHTMLEscaped pins the binding
// constraint (human-approved advisory #1): a markup-shaped cause is
// escaped by html/template's contextual escaper, never rendered as
// active HTML and never pre-escaped or double-escaped.
func TestWriteHTML_SSADegradedCauseIsHTMLEscaped(t *testing.T) {
	cause := `<script>alert(1)</script> & "quoted"`
	pkg := "pkg/x"
	report := &Report{
		Scores: []Score{{
			Package: "pkg", Function: "X", File: "x.go", Line: 1,
			Complexity: 1, LineCoverage: 100, CRAP: 1,
		}},
		Summary: Summary{
			TotalFunctions:      1,
			CRAPThreshold:       15,
			SSADegradedPackages: []string{pkg},
			SSADegradedDetails: []taxonomy.SSADegradedPackage{{
				Package: pkg, Cause: cause,
			}},
		},
	}

	var output bytes.Buffer
	if err := WriteHTML(&output, report); err != nil {
		t.Fatalf("WriteHTML failed: %v", err)
	}

	html := output.String()
	// Pin the escaped form: <, >, &, and " become entities in body
	// context (the same replacement table the existing adversarial test
	// pins for other fields).
	want := `<li>pkg/x: &lt;script&gt;alert(1)&lt;/script&gt; &amp; &#34;quoted&#34;</li>`
	if !strings.Contains(html, want) {
		t.Errorf("expected escaped degraded row %q\nHTML:\n%s", want, html)
	}
	for _, raw := range []string{cause, "<script>alert", `</script> &`} {
		if strings.Contains(html, raw) {
			t.Errorf("raw cause bytes %q rendered as active HTML", raw)
		}
	}
}

// TestWriteHTML_SSADegradedFallbackRows pins the defensive fallback
// (mirroring the text and markdown surfaces): an absent, misaligned, or
// empty cause renders the package name alone — never a dangling ": ".
func TestWriteHTML_SSADegradedFallbackRows(t *testing.T) {
	tests := []struct {
		name    string
		pkgs    []string
		details []taxonomy.SSADegradedPackage
		want    []string
		ban     []string
	}{
		{
			name: "details absent",
			pkgs: []string{"pkg/a"},
			want: []string{`<li>pkg/a</li>`},
			ban:  []string{"pkg/a: "},
		},
		{
			name:    "details shorter than packages",
			pkgs:    []string{"pkg/a", "pkg/b"},
			details: []taxonomy.SSADegradedPackage{{Package: "pkg/a", Cause: "boom"}},
			want:    []string{`<li>pkg/a: boom</li>`, `<li>pkg/b</li>`},
			ban:     []string{"pkg/b: "},
		},
		{
			name:    "empty cause",
			pkgs:    []string{"pkg/a"},
			details: []taxonomy.SSADegradedPackage{{Package: "pkg/a", Cause: ""}},
			want:    []string{`<li>pkg/a</li>`},
			ban:     []string{"pkg/a: "},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			report := &Report{
				Scores: []Score{{
					Package: "pkg", Function: "F", File: "f.go", Line: 1,
					Complexity: 1, LineCoverage: 100, CRAP: 1,
				}},
				Summary: Summary{
					TotalFunctions:      1,
					CRAPThreshold:       15,
					SSADegradedPackages: tc.pkgs,
					SSADegradedDetails:  tc.details,
				},
			}

			var output bytes.Buffer
			if err := WriteHTML(&output, report); err != nil {
				t.Fatalf("WriteHTML failed: %v", err)
			}

			html := output.String()
			for _, want := range tc.want {
				if !strings.Contains(html, want) {
					t.Errorf("expected degraded row %q\nHTML:\n%s", want, html)
				}
			}
			for _, banned := range tc.ban {
				if strings.Contains(html, banned) {
					t.Errorf("dangling cause separator %q rendered:\n%s", banned, html)
				}
			}
		})
	}
}

// TestWriteHTML_SSADegradedHealthyOmitsSection pins the healthy-path
// behavior: a summary without degraded packages renders no degraded
// section at all.
func TestWriteHTML_SSADegradedHealthyOmitsSection(t *testing.T) {
	report := &Report{
		Scores: []Score{{
			Package: "pkg", Function: "F", File: "f.go", Line: 1,
			Complexity: 1, LineCoverage: 100, CRAP: 1,
		}},
		Summary: Summary{TotalFunctions: 1, CRAPThreshold: 15},
	}

	var output bytes.Buffer
	if err := WriteHTML(&output, report); err != nil {
		t.Fatalf("WriteHTML failed: %v", err)
	}

	html := output.String()
	for _, absent := range []string{
		"SSA analysis degraded",
		`class="diagnostic"`,
		"Contract coverage and GazeCRAP metrics are partial",
	} {
		if strings.Contains(html, absent) {
			t.Errorf("healthy report rendered degraded markup %q:\n%s", absent, html)
		}
	}
}
