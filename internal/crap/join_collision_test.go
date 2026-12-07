package crap_test

import (
	"io"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/unbound-force/gaze/v2/internal/crap"
	"github.com/unbound-force/gaze/v2/internal/provider/mockprovider"
)

// floatClose reports whether a and b are within epsilon of each other.
func floatClose(a, b, epsilon float64) bool {
	return math.Abs(a-b) < epsilon
}

// TestAnalyze_SameLineCoverageJoinCollision reproduces the issue #473
// symptom end to end through crap.Analyze with mock providers
// (crap-coverage-join change, design D4): two functions, f and g,
// reported by both providers as starting on the same line of the same
// file, with coverage f 80.0% and g 20.0%. It pins the CCJ-FR-001
// scenario "Same-line functions receive their own coverage" at the
// Analyze level — each function's LineCoverage and derived CRAP must
// use its own percentage — and the CCJ-FR-004 scenario "Reversed entry
// order produces identical joins": both subtests assert the same
// per-function expectations against two emission orders of the same
// coverage entries. The pre-change join keyed coverage by
// (file, start_line) alone with last-write-wins, so the two orders
// pinned here gave both functions 20.0% and 80.0% respectively — wrong
// under both orders, and different from each other.
//
// This file is an external test package (package crap_test) because
// internal/provider/mockprovider imports internal/crap; an internal
// test file importing mockprovider would create an import cycle. It is
// the mocks' first consumer outside their own package — their stated
// purpose (AGENTS.md: "enable unit testing of the universal scoring
// core with synthetic data").
func TestAnalyze_SameLineCoverageJoinCollision(t *testing.T) {
	// The fixture exists only so isGeneratedFile classifies the mock
	// entries' file as a real, non-generated source file; its content
	// is irrelevant to the join because the mock providers supply all
	// per-function data. The line mirrors the issue #473 trigger shape
	// (two callbacks sharing one line, as external analyzers report
	// for TypeScript — unreachable in gofmt'd Go).
	dir := t.TempDir()
	file := filepath.Join(dir, "rows.ts")
	src := "export const ids = rows.filter((r) => r.active).map((r) => r.id);\n"
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatalf("writing fixture %s: %v", file, err)
	}

	// f and g share (file, start_line), so every positional and
	// basename key for that line is ambiguous and only the name-keyed
	// tiers can separate them. Distinct complexities keep each
	// function's expected CRAP independent of the other's coverage.
	const (
		fComplexity = 4
		gComplexity = 8
		fCoverage   = 80.0
		gCoverage   = 20.0
	)
	complexityResults := []crap.FunctionComplexity{
		{Package: "pkg", Function: "f", File: file, Line: 10, Complexity: fComplexity},
		{Package: "pkg", Function: "g", File: file, Line: 10, Complexity: gComplexity},
	}

	// Both emission orders of the same coverage entries must join the
	// same per-function percentages. Under the pre-change
	// last-write-wins join, the first order gave both functions 20.0%
	// (g was written last) and the reversed order gave both 80.0%.
	orders := []struct {
		name      string
		coverages []crap.FuncCoverage
	}{
		{
			name: "g emitted last",
			coverages: []crap.FuncCoverage{
				{File: file, FuncName: "f", StartLine: 10, EndLine: 10, Percentage: fCoverage},
				{File: file, FuncName: "g", StartLine: 10, EndLine: 10, Percentage: gCoverage},
			},
		},
		{
			name: "f emitted last (reversed)",
			coverages: []crap.FuncCoverage{
				{File: file, FuncName: "g", StartLine: 10, EndLine: 10, Percentage: gCoverage},
				{File: file, FuncName: "f", StartLine: 10, EndLine: 10, Percentage: fCoverage},
			},
		},
	}

	// Shared expectations: whichever order the provider emits, f joins
	// 80.0% and g joins 20.0%, and each CRAP derives from the
	// function's own complexity and coverage.
	expectations := []struct {
		function   string
		lineCov    float64
		complexity int
	}{
		{function: "f", lineCov: fCoverage, complexity: fComplexity},
		{function: "g", lineCov: gCoverage, complexity: gComplexity},
	}

	for _, tt := range orders {
		t.Run(tt.name, func(t *testing.T) {
			opts := crap.DefaultOptions()
			opts.ComplexityProvider = &mockprovider.MockComplexityProvider{Results: complexityResults}
			opts.LineCoverageProvider = &mockprovider.MockLineCoverageProvider{Results: tt.coverages}
			opts.Stderr = io.Discard

			rpt, err := crap.Analyze([]string{"./..."}, dir, opts)
			if err != nil {
				t.Fatalf("Analyze: %v", err)
			}
			if len(rpt.Scores) != 2 {
				t.Fatalf("expected 2 scores (f and g), got %d", len(rpt.Scores))
			}

			byName := make(map[string]crap.Score, len(rpt.Scores))
			for _, s := range rpt.Scores {
				byName[s.Function] = s
			}

			for _, want := range expectations {
				s, ok := byName[want.function]
				if !ok {
					t.Errorf("function %q missing from scores", want.function)
					continue
				}
				if s.LineCoverage != want.lineCov {
					t.Errorf("function %q: LineCoverage = %f, want %f (its own coverage, not the shared line's last-written entry)",
						want.function, s.LineCoverage, want.lineCov)
				}
				wantCRAP := crap.Formula(want.complexity, want.lineCov)
				if !floatClose(s.CRAP, wantCRAP, 0.001) {
					t.Errorf("function %q: CRAP = %f, want %f (Formula(%d, %f))",
						want.function, s.CRAP, wantCRAP, want.complexity, want.lineCov)
				}
			}
		})
	}
}
