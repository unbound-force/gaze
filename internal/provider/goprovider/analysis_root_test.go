package goprovider

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/unbound-force/gaze/v2/internal/quality"
)

// writeTestedModule creates a minimal Go module under a temp directory
// whose single package has one exported function with a direct test —
// the smallest tree that exercises every dir-aware load in the
// contract-coverage pipeline (package resolution, side effect
// analysis, classification, test-package loading, and quality
// assessment). It returns the module root directory.
//
// The fixture mirrors loader_test.go's writeRootModule but adds a
// test file; goprovider's package-level tests cannot reuse that
// helper because it lives in package loader_test.
func writeTestedModule(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"go.mod":          "module example.com/rootmod\n\ngo 1.21\n",
		"pkg/add.go":      "package pkg\n\n// Add returns the sum of a and b.\nfunc Add(a, b int) int {\n\treturn a + b\n}\n",
		"pkg/add_test.go": "package pkg\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {\n\tgot := Add(2, 3)\n\tif got != 5 {\n\t\tt.Fatalf(\"Add(2, 3) = %d, want 5\", got)\n\t}\n}\n",
	}
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// TestLoadTestPackage_EmptyDirErrors pins the fail-closed rule at the
// LoadTestPackage boundary: an empty dir must error rather than
// silently resolving the package against the process working
// directory.
func TestLoadTestPackage_EmptyDirErrors(t *testing.T) {
	_, err := LoadTestPackage("", "example.com/rootmod/pkg")
	if err == nil {
		t.Fatal("LoadTestPackage with empty dir expected error, got nil")
	}
	if !strings.Contains(err.Error(), "dir must not be empty") {
		t.Errorf("error should state the empty-dir rule, got: %v", err)
	}
	if !strings.Contains(err.Error(), "example.com/rootmod/pkg") {
		t.Errorf("error should name the package path, got: %v", err)
	}
}

// TestLoadTestPackage_ResolvesInDirWhileCwdElsewhere pins the dir
// contract for test-package loading: the test package must load with
// dir while the process working directory points at a tree with no Go
// source. If LoadTestPackage resolved against the cwd, the package
// could not resolve at all from the module-free scratch directory.
// Runs in both -short and non-short modes because loading a two-file
// module is cheap.
func TestLoadTestPackage_ResolvesInDirWhileCwdElsewhere(t *testing.T) {
	root := writeTestedModule(t)

	// The scratch cwd has no go.mod: resolution can only succeed
	// through dir.
	scratch := t.TempDir()
	t.Chdir(scratch)

	pkg, err := LoadTestPackage(root, "example.com/rootmod/pkg")
	if err != nil {
		t.Fatalf("LoadTestPackage(%q, %q) failed: %v", root, "example.com/rootmod/pkg", err)
	}
	if pkg.PkgPath != "example.com/rootmod/pkg" {
		t.Errorf("expected pkg path %q, got %q", "example.com/rootmod/pkg", pkg.PkgPath)
	}
	if !quality.HasTestSyntax(pkg) {
		t.Error("expected the loaded package to carry test syntax")
	}
}

// TestGoSideEffectAnalyzer_EmptyModuleDirFails pins the fail-closed
// rule through the analyzer: an empty ModuleDir must surface the
// loader's empty-dir error rather than resolving against the process
// working directory.
func TestGoSideEffectAnalyzer_EmptyModuleDirFails(t *testing.T) {
	analyzer := NewSideEffectAnalyzer("", nil, nil, false)
	_, err := analyzer.Analyze("example.com/rootmod/pkg")
	if err == nil {
		t.Fatal("Analyze with empty ModuleDir expected error, got nil")
	}
	if !strings.Contains(err.Error(), "dir must not be empty") {
		t.Errorf("error should state the empty-dir rule, got: %v", err)
	}
}

// TestGoSideEffectAnalyzer_ResolvesInRootWhileCwdElsewhere pins the
// dir contract for side effect analysis: Analyze must resolve its
// loads in ModuleDir while the process working directory points at a
// tree with no Go source. Guarded by testing.Short because it builds
// SSA for the fixture package (full analysis pipeline).
func TestGoSideEffectAnalyzer_ResolvesInRootWhileCwdElsewhere(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping: full analysis pipeline in -short mode")
	}
	root := writeTestedModule(t)

	scratch := t.TempDir()
	t.Chdir(scratch)

	analyzer := NewSideEffectAnalyzer(root, nil, nil, false)
	results, err := analyzer.Analyze("example.com/rootmod/pkg")
	if err != nil {
		t.Fatalf("Analyze with ModuleDir %q failed: %v", root, err)
	}

	var found bool
	for _, r := range results {
		if r.Target.Function != "Add" {
			continue
		}
		found = true
		if len(r.SideEffects) == 0 {
			t.Error("expected at least one side effect on Add")
		}
	}
	if !found {
		t.Errorf("expected analysis result for Add, got %d results", len(results))
	}
}

// TestBuildContractCoverageFunc_ResolvesInRootWhileCwdElsewhere pins
// the dir contract through the full contract-coverage pipeline: with
// moduleDir pointing at a real module and the process working
// directory pointing at a tree with no Go source, the produced lookup
// reports the fixture function's contract coverage. Every dir-aware
// load participates (ResolvePackagePaths, side effect analysis,
// classification, test-package loading, quality assessment). Guarded
// by testing.Short because it builds SSA and runs the quality
// pipeline.
func TestBuildContractCoverageFunc_ResolvesInRootWhileCwdElsewhere(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping: full quality pipeline in -short mode")
	}
	root := writeTestedModule(t)

	scratch := t.TempDir()
	t.Chdir(scratch)

	var stderr bytes.Buffer
	ccFunc, degradedPkgs, degradedDetails, allDegraded := BuildContractCoverageFunc([]string{"./..."}, root, "", &stderr)

	if allDegraded {
		t.Error("expected allDegraded=false for a healthy fixture module")
	}
	if len(degradedPkgs) != 0 {
		t.Errorf("expected no degraded packages, got %v", degradedPkgs)
	}
	if len(degradedDetails) != 0 {
		t.Errorf("expected no degraded details, got %+v", degradedDetails)
	}

	info, ok := ccFunc("pkg", "Add")
	if !ok {
		t.Fatal("expected coverage info for pkg:Add, got none")
	}
	// Add has one contractual side effect (ReturnValue) and TestAdd
	// asserts on it directly, so the pipeline must report full
	// coverage.
	if info.Percentage != 100.0 {
		t.Errorf("expected 100%% contract coverage for Add (one contractual side effect, one direct assertion), got %.1f%%", info.Percentage)
	}
	if !strings.Contains(stderr.String(), "quality pipeline complete") {
		t.Errorf("expected pipeline completion summary on stderr, got: %q", stderr.String())
	}
}
