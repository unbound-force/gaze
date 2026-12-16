package crap

import (
	"bytes"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/unbound-force/gaze/v2/internal/report"
	"github.com/unbound-force/gaze/v2/internal/taxonomy"
)

// Spec 041 T021: the text report's SSA diagnostics section renders
// "<package>: <cause>" per degraded entry (contracts/cause-format.md,
// FR-005/FR-006). Causes arrive pre-sanitized — one line, control-char
// free, at most 200 runes — from Summary.SSADegradedDetails, index
// aligned with Summary.SSADegradedPackages by buildSummary (T020), so
// the plain-text surface performs no escaping transform. These tests
// pin that guarantee alongside the 80-column wrap that keeps the
// section inside 80-column terminals.

// renderSSADiagnostics captures writeSSADiagnostics output rendered
// with the default styles.
func renderSSADiagnostics(degradedPkgs []string, details []taxonomy.SSADegradedPackage) string {
	var buf bytes.Buffer
	writeSSADiagnostics(&buf, degradedPkgs, details, report.DefaultStyles())
	return buf.String()
}

// ssaSectionLines splits a rendered section into its physical lines,
// dropping the trailing-newline split artifact.
func ssaSectionLines(out string) []string {
	return strings.Split(strings.TrimSuffix(out, "\n"), "\n")
}

// assertSSASectionWidth fails the test when any header or row line of
// the section exceeds ssaDiagMaxCols columns. The muted footer is
// styled by lipgloss and skipped: under a forced-color profile its
// bytes carry ANSI escapes that are not display columns.
func assertSSASectionWidth(t *testing.T, out string) {
	t.Helper()
	for i, line := range ssaSectionLines(out) {
		if strings.HasPrefix(line, "  Contract coverage") {
			continue
		}
		if n := utf8.RuneCountInString(line); n > ssaDiagMaxCols {
			t.Errorf("section line %d exceeds %d columns (%d): %q",
				i+1, ssaDiagMaxCols, n, line)
		}
	}
}

// TestWriteSSADiagnostics_RendersPackageCauseRows pins the T021 row
// format: each entry lists "<package>: <cause>" in list order, and the
// section header, count, and footer bytes are unchanged from the
// pre-cause rendering.
func TestWriteSSADiagnostics_RendersPackageCauseRows(t *testing.T) {
	pkgs := []string{
		"github.com/example/proj/internal/foo",
		"example.com/baz",
	}
	details := []taxonomy.SSADegradedPackage{
		{Package: pkgs[0], Cause: "SSA build failed"},
		{Package: pkgs[1], Cause: "type error in baz.go:12"},
	}
	out := renderSSADiagnostics(pkgs, details)

	wantFoo := "    - github.com/example/proj/internal/foo: SSA build failed\n"
	wantBaz := "    - example.com/baz: type error in baz.go:12\n"
	for _, want := range []string{wantFoo, wantBaz} {
		if !strings.Contains(out, want) {
			t.Errorf("section missing cause row %q\ngot section:\n%s", want, out)
		}
	}
	if foo, baz := strings.Index(out, wantFoo), strings.Index(out, wantBaz); foo > baz {
		t.Errorf("rows out of order: foo row at %d, baz row at %d\n%s", foo, baz, out)
	}
	if want := "  ⚠ SSA construction failed for 2 package(s):\n"; !strings.Contains(out, want) {
		t.Errorf("section header changed:\n%s", out)
	}
	if !strings.Contains(out, "Contract coverage and GazeCRAP metrics are partial.") {
		t.Errorf("section footer missing:\n%s", out)
	}
	// The package-alone row format is gone when a cause is present.
	if strings.Contains(out, "    - github.com/example/proj/internal/foo\n") {
		t.Errorf("package-only row rendered despite a cause:\n%s", out)
	}
	assertSSASectionWidth(t, out)
}

// TestWriteSSADiagnostics_HealthyOmitsSection pins the healthy-path
// behavior: no degraded packages means no section — not even the
// leading blank line.
func TestWriteSSADiagnostics_HealthyOmitsSection(t *testing.T) {
	for _, pkgs := range [][]string{nil, {}} {
		out := renderSSADiagnostics(pkgs, nil)
		if out != "" {
			t.Errorf("healthy run (pkgs=%v) rendered a section:\n%q", pkgs, out)
		}
	}
}

// TestWriteSSADiagnostics_EmptyCauseFallsBackToPackageAlone pins the
// defensive fallback: a zero-valued or empty cause renders the package
// name alone — never a dangling ": ".
func TestWriteSSADiagnostics_EmptyCauseFallsBackToPackageAlone(t *testing.T) {
	pkgs := []string{"pkg/a", "pkg/b"}
	details := []taxonomy.SSADegradedPackage{
		{Package: "pkg/a"}, // Cause zero-valued: ""
		{Package: "pkg/b", Cause: ""},
	}
	out := renderSSADiagnostics(pkgs, details)
	for _, want := range []string{"    - pkg/a\n", "    - pkg/b\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing package-alone row %q\ngot section:\n%s", want, out)
		}
	}
	if strings.Contains(out, ": \n") {
		t.Errorf("dangling \": \" rendered:\n%s", out)
	}
}

// TestWriteSSADiagnostics_DetailsShorterThanPackages pins the
// misaligned-input fallback: details missing for trailing packages
// degrade to package-alone rows rather than indexing out of range.
func TestWriteSSADiagnostics_DetailsShorterThanPackages(t *testing.T) {
	pkgs := []string{"pkg/a", "pkg/b"}
	details := []taxonomy.SSADegradedPackage{
		{Package: "pkg/a", Cause: "boom"},
	}
	out := renderSSADiagnostics(pkgs, details)
	if !strings.Contains(out, "    - pkg/a: boom\n") {
		t.Errorf("row with a detail lost its cause:\n%s", out)
	}
	if !strings.Contains(out, "    - pkg/b\n") {
		t.Errorf("row without a detail missing the package-alone fallback:\n%s", out)
	}
}

// TestWriteSSADiagnostics_WrapMaxLengthCauseFits80Columns pins the
// binding width constraint (human-approved advisory #1): a max-length
// 200-rune cause (cause-format.md rule 4) wraps onto indented
// continuation lines, no header or row line exceeds 80 columns, and no
// information is dropped — stripping the row prefixes and rejoining
// with single spaces reconstructs the exact row text, because every
// break consumed exactly one space.
func TestWriteSSADiagnostics_WrapMaxLengthCauseFits80Columns(t *testing.T) {
	cause := strings.Repeat("word ", 38) + "123456789A"
	if got := utf8.RuneCountInString(cause); got != 200 {
		t.Fatalf("fixture cause is %d runes, want 200", got)
	}
	pkg := "github.com/example/proj/internal/foopkg"
	out := renderSSADiagnostics(
		[]string{pkg},
		[]taxonomy.SSADegradedPackage{{Package: pkg, Cause: cause}},
	)

	lines := ssaSectionLines(out)
	// blank line, header, wrapped rows, footer — at least two row lines.
	if len(lines) < 5 {
		t.Fatalf("expected a wrapped multi-line row, got %d lines:\n%s", len(lines), out)
	}
	rows := lines[2 : len(lines)-1]
	if len(rows) < 2 {
		t.Fatalf("expected at least 2 physical row lines, got %d:\n%s", len(rows), out)
	}
	assertSSASectionWidth(t, out)

	var rebuilt strings.Builder
	for i, row := range rows {
		if i == 0 && !strings.HasPrefix(row, ssaDiagRowPrefix) {
			t.Fatalf("first row line lacks the row prefix: %q", row)
		}
		if i > 0 && !strings.HasPrefix(row, ssaDiagRowIndent) {
			t.Errorf("continuation row %d lacks the indent: %q", i, row)
		}
		if i > 0 {
			rebuilt.WriteString(" ")
		}
		rebuilt.WriteString(row[len(ssaDiagRowPrefix):])
	}
	if want := pkg + ": " + cause; rebuilt.String() != want {
		t.Errorf("wrapped row lost or altered information\ngot:  %q\nwant: %q",
			rebuilt.String(), want)
	}
}

// TestWriteSSADiagnostics_HardBreaksUnbreakableCause pins the
// hard-break fallback: a cause with no space inside a full window
// still renders every rune and keeps every line within 80 columns.
// The break after the ": " separator consumes the space (standard
// word-wrap semantics), so the first physical line ends at the colon.
func TestWriteSSADiagnostics_HardBreaksUnbreakableCause(t *testing.T) {
	pkg := "pkg/hard"
	cause := strings.Repeat("x", 150)
	out := renderSSADiagnostics(
		[]string{pkg},
		[]taxonomy.SSADegradedPackage{{Package: pkg, Cause: cause}},
	)

	lines := ssaSectionLines(out)
	rows := lines[2 : len(lines)-1]
	// "pkg/hard:" then three hard-broken x segments (74+74+2).
	if len(rows) != 4 {
		t.Fatalf("expected 4 physical row lines, got %d:\n%s", len(rows), out)
	}
	if !strings.Contains(out, "    - pkg/hard:\n") {
		t.Errorf("first row line should carry the package and colon:\n%s", out)
	}
	if got := strings.Count(out, "x"); got != 150 {
		t.Errorf("hard-break dropped information: %d of 150 runes rendered", got)
	}
	assertSSASectionWidth(t, out)
	for i, row := range rows[1:] {
		if !strings.HasPrefix(row, ssaDiagRowIndent) {
			t.Errorf("continuation row %d lacks the indent: %q", i+1, row)
		}
	}
}

// TestWriteSSADiagnostics_MetacharactersRenderVerbatim pins the
// plain-text surface contract (binding advisory #1): the sanitizer
// guarantees one-line, control-char-free causes, so "<", ">", and "|"
// pass through UNESCAPED on a single line — the text report does not
// interpret them.
func TestWriteSSADiagnostics_MetacharactersRenderVerbatim(t *testing.T) {
	pkg := "pkg/meta"
	cause := `<script>alert(1)</script> | pipe`
	out := renderSSADiagnostics(
		[]string{pkg},
		[]taxonomy.SSADegradedPackage{{Package: pkg, Cause: cause}},
	)

	want := "    - pkg/meta: <script>alert(1)</script> | pipe\n"
	if !strings.Contains(out, want) {
		t.Errorf("cause not rendered verbatim on one line\ngot:  %q\nwant: %q", out, want)
	}
	assertSSASectionWidth(t, out)
}

// TestWriteWrappedRow_Boundaries exercises the wrap primitive
// directly: an empty text still emits the prefix line (so the visible
// row count matches the header's package count), and a maxCols no
// wider than the prefix clamps to one column and still makes progress
// without dropping content.
func TestWriteWrappedRow_Boundaries(t *testing.T) {
	tests := []struct {
		name    string
		text    string
		maxCols int
		want    string
	}{
		{
			name:    "empty text emits prefix-only line",
			text:    "",
			maxCols: ssaDiagMaxCols,
			want:    "    - \n",
		},
		{
			name:    "maxCols at prefix width clamps to one column",
			text:    "abc",
			maxCols: len(ssaDiagRowPrefix),
			want:    "    - a\n      b\n      c\n",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			writeWrappedRow(&buf, ssaDiagRowPrefix, ssaDiagRowIndent, tc.text, tc.maxCols)
			if buf.String() != tc.want {
				t.Errorf("writeWrappedRow = %q, want %q", buf.String(), tc.want)
			}
		})
	}
}

// TestWriteText_SSADiagnosticsRendersCauses wires the summary fields
// through WriteText end to end: the degraded section renders causes,
// nothing dangles, and a healthy report omits the section entirely.
func TestWriteText_SSADiagnosticsRendersCauses(t *testing.T) {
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
	if !strings.Contains(out, "  ⚠ SSA construction failed for 1 package(s):\n") {
		t.Errorf("degraded header missing from WriteText output:\n%s", out)
	}
	if !strings.Contains(out, "    - github.com/example/proj/internal/foo: SSA build failed\n") {
		t.Errorf("cause row missing from WriteText output:\n%s", out)
	}
	if !strings.Contains(out, "Contract coverage and GazeCRAP metrics are partial.") {
		t.Errorf("degraded footer missing from WriteText output:\n%s", out)
	}
	if strings.Contains(out, ": \n") {
		t.Errorf("dangling \": \" in WriteText output:\n%s", out)
	}

	healthy := &Report{
		Scores:  rpt.Scores,
		Summary: Summary{TotalFunctions: 1, CRAPThreshold: 15},
	}
	buf.Reset()
	if err := WriteText(&buf, healthy); err != nil {
		t.Fatalf("WriteText (healthy): %v", err)
	}
	if strings.Contains(buf.String(), "SSA construction failed") {
		t.Errorf("healthy report rendered a degraded section:\n%s", buf.String())
	}
}
