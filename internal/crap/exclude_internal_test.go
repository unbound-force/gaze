package crap

import (
	"path/filepath"
	"testing"
)

type stubComplexity struct{ stats []FunctionComplexity }

func (s stubComplexity) Analyze([]string, string) ([]FunctionComplexity, error) {
	return s.stats, nil
}

type stubCoverage struct{}

func (stubCoverage) Coverage([]string, string, string) ([]FuncCoverage, error) {
	return nil, nil
}

// stubContractCoverage reports 0% contract coverage for every function,
// so each scored function's GazeCRAP is complexity + complexity^2 —
// above the default threshold of 15 for any complexity >= 4.
type stubContractCoverage struct{}

func (stubContractCoverage) Build([]string, string) (func(pkg, function string) (ContractCoverageInfo, bool), []string, error) {
	return func(_, _ string) (ContractCoverageInfo, bool) {
		return ContractCoverageInfo{Percentage: 0}, true
	}, nil, nil
}

// TestAnalyze_ExcludeDropsMatchingFunctions verifies that functions in
// excluded files leave both the scores and the summary counts.
func TestAnalyze_ExcludeDropsMatchingFunctions(t *testing.T) {
	root := t.TempDir()
	opts := DefaultOptions()
	opts.IgnoreGenerated = false
	opts.ComplexityProvider = stubComplexity{stats: []FunctionComplexity{
		{Package: "src", Function: "Kept", File: filepath.Join(root, "src", "a.ts"), Line: 1, Complexity: 10},
		{Package: "scaffold", Function: "DroppedAbs", File: filepath.Join(root, ".opencode", "b.ts"), Line: 1, Complexity: 10},
		{Package: "scaffold", Function: "DroppedRel", File: ".opencode/lib/c.ts", Line: 1, Complexity: 10},
	}}
	opts.LineCoverageProvider = stubCoverage{}
	opts.Exclude = []string{".opencode/**"}
	opts.ContractCoverageProvider = stubContractCoverage{}

	rpt, err := Analyze([]string{"./..."}, root, opts)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if len(rpt.Scores) != 1 || rpt.Scores[0].Function != "Kept" {
		t.Fatalf("Scores = %+v, want only Kept", rpt.Scores)
	}
	if rpt.Scores[0].File != filepath.Join("src", "a.ts") {
		t.Errorf("File = %q, want module-relative src/a.ts", rpt.Scores[0].File)
	}
	if rpt.Summary.TotalFunctions != 1 {
		t.Errorf("TotalFunctions = %d, want 1", rpt.Summary.TotalFunctions)
	}
	// Complexity 10 at 0% coverage gives CRAP 110, above threshold 15.
	if rpt.Summary.CRAPload != 1 {
		t.Errorf("CRAPload = %d, want 1", rpt.Summary.CRAPload)
	}
	// Complexity 10 at 0% contract coverage gives GazeCRAP 110, above
	// threshold 15 — excluded functions count toward no GazeCRAPload.
	if rpt.Summary.GazeCRAPload == nil {
		t.Fatal("GazeCRAPload = nil, want 1")
	}
	if *rpt.Summary.GazeCRAPload != 1 {
		t.Errorf("GazeCRAPload = %d, want 1", *rpt.Summary.GazeCRAPload)
	}
}

// TestAnalyze_NoExcludeKeepsAll verifies the default empty list changes
// nothing.
func TestAnalyze_NoExcludeKeepsAll(t *testing.T) {
	root := t.TempDir()
	opts := DefaultOptions()
	opts.IgnoreGenerated = false
	opts.ComplexityProvider = stubComplexity{stats: []FunctionComplexity{
		{Package: "src", Function: "A", File: filepath.Join(root, "src", "a.ts"), Line: 1, Complexity: 1},
		{Package: "scaffold", Function: "B", File: filepath.Join(root, ".opencode", "b.ts"), Line: 1, Complexity: 1},
	}}
	opts.LineCoverageProvider = stubCoverage{}

	rpt, err := Analyze([]string{"./..."}, root, opts)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if rpt.Summary.TotalFunctions != 2 {
		t.Errorf("TotalFunctions = %d, want 2", rpt.Summary.TotalFunctions)
	}
}
