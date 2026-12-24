package loader_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/unbound-force/gaze/v2/internal/loader"
)

func TestLoad_ValidPackage(t *testing.T) {
	// Load the loader package itself (it's a valid Go package),
	// resolved in the gaze module root rather than the test cwd.
	root := findModuleRoot(t)
	result, err := loader.Load(root, "github.com/unbound-force/gaze/v2/internal/loader")
	if err != nil {
		t.Fatalf("Load() failed: %v", err)
	}
	if result.Pkg == nil {
		t.Fatal("expected non-nil Pkg")
	}
	if result.Fset == nil {
		t.Fatal("expected non-nil Fset")
	}
	if result.Pkg.PkgPath != "github.com/unbound-force/gaze/v2/internal/loader" {
		t.Errorf("expected pkg path 'github.com/unbound-force/gaze/v2/internal/loader', got %q",
			result.Pkg.PkgPath)
	}
}

func TestLoad_InvalidPattern(t *testing.T) {
	root := findModuleRoot(t)
	_, err := loader.Load(root, "github.com/nonexistent/package/that/does/not/exist")
	if err == nil {
		t.Error("expected error for nonexistent package")
	}
}

// findModuleRoot walks up from the current directory to find go.mod.
func findModuleRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("could not find module root (go.mod)")
		}
		dir = parent
	}
}

func TestLoadModule_ValidModule(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping slow test: loads real Go module via go/packages")
	}

	root := findModuleRoot(t)
	result, err := loader.LoadModule(root)
	if err != nil {
		t.Fatalf("LoadModule(%q) failed: %v", root, err)
	}
	if len(result.Packages) == 0 {
		t.Fatal("expected at least one package")
	}
	if result.Fset == nil {
		t.Fatal("expected non-nil Fset")
	}

	// Verify at least one package has resolved type information.
	hasTypes := false
	for _, pkg := range result.Packages {
		if pkg.Types != nil {
			hasTypes = true
			break
		}
	}
	if !hasTypes {
		t.Error("expected at least one package with resolved type information")
	}
}

func TestLoad_MultiPackagePattern_ReturnsFirst(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping slow test: loads real Go module via go/packages")
	}

	// Load with a wildcard pattern that resolves to multiple packages.
	// Load should return the first package without error. The scratch
	// cwd has no go.mod, so the wildcard can only resolve through dir.
	root := findModuleRoot(t)
	scratch := t.TempDir()
	t.Chdir(scratch)

	result, err := loader.Load(root, "./...")
	if err != nil {
		t.Fatalf("Load(%q, \"./...\") failed: %v", root, err)
	}
	if result.Pkg == nil {
		t.Fatal("expected non-nil Pkg when multiple packages resolve")
	}
	if result.Fset == nil {
		t.Fatal("expected non-nil Fset when multiple packages resolve")
	}
	if result.Pkg.PkgPath == "" {
		t.Error("expected non-empty PkgPath on first resolved package")
	}
}

// writeRootModule creates a small Go module under a temp directory: a
// library package pkg with one exported function and a main package
// cmd/tool. It returns the module root directory.
func writeRootModule(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"go.mod":           "module example.com/rootmod\n\ngo 1.21\n",
		"pkg/greet.go":     "package pkg\n\n// Greet returns a greeting.\nfunc Greet() string { return \"hello\" }\n",
		"cmd/tool/main.go": "package main\n\nfunc main() { println(\"hello\") }\n",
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

// TestLoad_ResolvesInDirWhileCwdElsewhere pins the dir contract
// (AR-FR-002 at the loader level): a package must load with dir while
// the process working directory points at a tree with no Go source.
// If Load resolved against the cwd, the pattern could not resolve at
// all from the module-free scratch directory.
func TestLoad_ResolvesInDirWhileCwdElsewhere(t *testing.T) {
	root := writeRootModule(t)

	// The scratch cwd has no go.mod: resolution can only succeed
	// through dir.
	scratch := t.TempDir()
	t.Chdir(scratch)

	result, err := loader.Load(root, "example.com/rootmod/pkg")
	if err != nil {
		t.Fatalf("Load(%q, %q) failed: %v", root, "example.com/rootmod/pkg", err)
	}
	if result.Pkg == nil {
		t.Fatal("expected non-nil Pkg")
	}
	if result.Pkg.PkgPath != "example.com/rootmod/pkg" {
		t.Errorf("expected pkg path %q, got %q", "example.com/rootmod/pkg", result.Pkg.PkgPath)
	}
	if got := result.Pkg.Name; got != "pkg" {
		t.Errorf("expected package name %q, got %q", "pkg", got)
	}
	// Full type information must come from the module in dir.
	if result.Pkg.Types == nil || result.Pkg.Types.Scope().Lookup("Greet") == nil {
		t.Error("expected exported function Greet in the loaded package scope")
	}
	if result.Fset == nil {
		t.Error("expected non-nil Fset")
	}
}

// TestLoad_EmptyDirErrors pins the fail-closed rule: an empty dir must
// error rather than silently resolving against the process working
// directory.
func TestLoad_EmptyDirErrors(t *testing.T) {
	for _, pattern := range []string{"./...", "example.com/rootmod/pkg"} {
		_, err := loader.Load("", pattern)
		if err == nil {
			t.Fatalf("Load(\"\", %q) expected error for empty dir, got nil", pattern)
		}
		if !strings.Contains(err.Error(), "dir must not be empty") {
			t.Errorf("error should state the empty-dir rule for pattern %q, got: %v", pattern, err)
		}
		if !strings.Contains(err.Error(), pattern) {
			t.Errorf("error should name pattern %q, got: %v", pattern, err)
		}
	}
}

// TestLoad_DirWithoutModuleFails proves a dir with no go.mod fails
// load with an error naming the missing module, rather than silently
// succeeding or returning a zero-package result.
func TestLoad_DirWithoutModuleFails(t *testing.T) {
	noModule := t.TempDir()
	scratch := t.TempDir()
	t.Chdir(scratch)

	_, err := loader.Load(noModule, "./...")
	if err == nil {
		t.Fatal("expected error loading ./... in a directory without go.mod")
	}
	if !strings.Contains(err.Error(), "main module") {
		t.Errorf("error should name the missing module, got: %v", err)
	}
}

func TestResolvePackagePaths_Wildcard(t *testing.T) {
	root := findModuleRoot(t)
	paths, err := loader.ResolvePackagePaths([]string{"./..."}, root, nil)
	if err != nil {
		t.Fatalf("ResolvePackagePaths failed: %v", err)
	}
	if len(paths) < 2 {
		t.Fatalf("expected multiple packages from ./..., got %d", len(paths))
	}

	// Verify no test-variant packages.
	for _, p := range paths {
		if strings.HasSuffix(p, "_test") {
			t.Errorf("expected no _test packages, got %q", p)
		}
	}

	// Verify deduplication: no path should appear twice.
	seen := make(map[string]bool)
	for _, p := range paths {
		if seen[p] {
			t.Errorf("duplicate package path: %q", p)
		}
		seen[p] = true
	}
}

func TestResolvePackagePaths_SinglePackage(t *testing.T) {
	root := findModuleRoot(t)
	paths, err := loader.ResolvePackagePaths(
		[]string{"github.com/unbound-force/gaze/v2/internal/loader"}, root, nil,
	)
	if err != nil {
		t.Fatalf("ResolvePackagePaths failed: %v", err)
	}
	if len(paths) != 1 {
		t.Fatalf("expected 1 package, got %d: %v", len(paths), paths)
	}
	if paths[0] != "github.com/unbound-force/gaze/v2/internal/loader" {
		t.Errorf("unexpected path: %q", paths[0])
	}
}

func TestResolvePackagePaths_EmptyPatterns(t *testing.T) {
	root := findModuleRoot(t)
	paths, err := loader.ResolvePackagePaths([]string{}, root, nil)
	if err != nil {
		t.Fatalf("ResolvePackagePaths failed: %v", err)
	}
	if len(paths) != 0 {
		t.Errorf("expected 0 paths for empty patterns, got %d: %v", len(paths), paths)
	}
}

func TestResolvePackagePaths_InvalidPattern(t *testing.T) {
	root := findModuleRoot(t)
	var buf bytes.Buffer
	paths, err := loader.ResolvePackagePaths(
		[]string{"github.com/nonexistent/does/not/exist"}, root, &buf,
	)
	if err != nil {
		t.Fatalf("ResolvePackagePaths returned unexpected error: %v", err)
	}
	if len(paths) != 0 {
		t.Errorf("expected empty paths for nonexistent pattern, got %v", paths)
	}

	// Verify warning was written to stderr.
	stderr := buf.String()
	if !strings.Contains(stderr, "warning: skipping") {
		t.Errorf("expected warning prefix in stderr, got %q", stderr)
	}
	if !strings.Contains(stderr, "github.com/nonexistent/does/not/exist") {
		t.Errorf("expected package path in stderr warning, got %q", stderr)
	}
}

func TestResolvePackagePaths_MixedValidAndInvalid(t *testing.T) {
	root := findModuleRoot(t)
	var buf bytes.Buffer
	paths, err := loader.ResolvePackagePaths(
		[]string{
			"github.com/unbound-force/gaze/v2/internal/loader",
			"github.com/nonexistent/does/not/exist",
		}, root, &buf,
	)
	if err != nil {
		t.Fatalf("ResolvePackagePaths returned unexpected error: %v", err)
	}
	if len(paths) != 1 {
		t.Fatalf("expected 1 valid path, got %d: %v", len(paths), paths)
	}
	if paths[0] != "github.com/unbound-force/gaze/v2/internal/loader" {
		t.Errorf("expected valid path %q, got %q",
			"github.com/unbound-force/gaze/v2/internal/loader", paths[0])
	}

	// Verify warning was emitted for the invalid pattern only.
	stderr := buf.String()
	if !strings.Contains(stderr, "warning: skipping") {
		t.Errorf("expected warning prefix in stderr, got %q", stderr)
	}
	if !strings.Contains(stderr, "github.com/nonexistent/does/not/exist") {
		t.Errorf("expected invalid package path in stderr warning, got %q", stderr)
	}
	// The valid package should not appear in warnings.
	if strings.Contains(stderr, "github.com/unbound-force/gaze/v2/internal/loader") {
		t.Errorf("valid package should not appear in warnings, got %q", stderr)
	}
}

func TestResolvePackagePaths_NilStderrWithErrors(t *testing.T) {
	root := findModuleRoot(t)
	// Pass nil stderr with a mix of valid and invalid patterns.
	// The invalid pattern produces pkg.Errors inside packages.Load;
	// ResolvePackagePaths must not panic when stderr is nil.
	paths, err := loader.ResolvePackagePaths(
		[]string{
			"github.com/unbound-force/gaze/v2/internal/loader",
			"nonexistent/invalid/pkg",
		}, root, nil,
	)
	if err != nil {
		t.Fatalf("ResolvePackagePaths returned unexpected error: %v", err)
	}

	// The invalid package must be excluded from results.
	for _, p := range paths {
		if strings.Contains(p, "nonexistent") {
			t.Errorf("invalid package should be excluded, got %q", p)
		}
	}
}

func TestResolvePackagePaths_DuplicatePatterns(t *testing.T) {
	root := findModuleRoot(t)
	paths, err := loader.ResolvePackagePaths(
		[]string{
			"github.com/unbound-force/gaze/v2/internal/loader",
			"github.com/unbound-force/gaze/v2/internal/loader",
		}, root, nil,
	)
	if err != nil {
		t.Fatalf("ResolvePackagePaths returned unexpected error: %v", err)
	}
	if len(paths) != 1 {
		t.Fatalf("expected exactly 1 deduplicated path, got %d: %v", len(paths), paths)
	}
	if paths[0] != "github.com/unbound-force/gaze/v2/internal/loader" {
		t.Errorf("unexpected path: %q", paths[0])
	}
}

func TestIsMainPkg_Library(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping slow test: loads package via go/packages")
	}
	root := findModuleRoot(t)
	if loader.IsMainPkg(root, "github.com/unbound-force/gaze/v2/internal/loader") {
		t.Error("expected library package to return false")
	}
}

func TestIsMainPkg_Main(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping slow test: loads package via go/packages")
	}
	root := findModuleRoot(t)
	if !loader.IsMainPkg(root, "github.com/unbound-force/gaze/v2/cmd/gaze") {
		t.Error("expected main package to return true")
	}
}

// TestIsMainPkg_ResolvesInDirWhileCwdElsewhere pins the dir contract
// for IsMainPkg: the check must resolve pkgPath in dir while the
// process working directory points at a tree with no Go source.
func TestIsMainPkg_ResolvesInDirWhileCwdElsewhere(t *testing.T) {
	root := writeRootModule(t)
	scratch := t.TempDir()
	t.Chdir(scratch)

	cases := []struct {
		name    string
		pkgPath string
		want    bool
	}{
		{"main package in dir", "example.com/rootmod/cmd/tool", true},
		{"library package in dir", "example.com/rootmod/pkg", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := loader.IsMainPkg(root, tc.pkgPath); got != tc.want {
				t.Errorf("IsMainPkg(%q, %q) = %v, want %v", root, tc.pkgPath, got, tc.want)
			}
		})
	}
}

// TestIsMainPkg_EmptyDirReturnsFalse pins the fail-closed rule: an
// empty dir must never silently resolve against the process working
// directory; the answer is deterministically false.
func TestIsMainPkg_EmptyDirReturnsFalse(t *testing.T) {
	if loader.IsMainPkg("", "example.com/rootmod/cmd/tool") {
		t.Error("expected IsMainPkg with empty dir to return false")
	}
}

func TestLoadModule_NonExistentDir(t *testing.T) {
	_, err := loader.LoadModule("/nonexistent/path/that/does/not/exist")
	if err == nil {
		t.Error("expected error for non-existent directory")
	}
}

func TestLoadModule_ExcludesBrokenPackages(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping slow test: creates temp module and invokes Go toolchain")
	}

	// Create a temporary directory with a go.mod and two packages:
	// one valid and one broken.
	tmpDir := t.TempDir()

	// Write go.mod.
	goMod := "module example.com/testmod\n\ngo 1.21\n"
	if err := os.WriteFile(filepath.Join(tmpDir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatalf("writing go.mod: %v", err)
	}

	// Create valid package.
	validDir := filepath.Join(tmpDir, "valid")
	if err := os.MkdirAll(validDir, 0o755); err != nil {
		t.Fatalf("creating valid dir: %v", err)
	}
	validSrc := "package valid\n\nfunc Hello() string { return \"hello\" }\n"
	if err := os.WriteFile(filepath.Join(validDir, "valid.go"), []byte(validSrc), 0o644); err != nil {
		t.Fatalf("writing valid.go: %v", err)
	}

	// Create broken package (syntax error).
	brokenDir := filepath.Join(tmpDir, "broken")
	if err := os.MkdirAll(brokenDir, 0o755); err != nil {
		t.Fatalf("creating broken dir: %v", err)
	}
	brokenSrc := "package broken\n\nfunc Oops() { this is not valid go }\n"
	if err := os.WriteFile(filepath.Join(brokenDir, "broken.go"), []byte(brokenSrc), 0o644); err != nil {
		t.Fatalf("writing broken.go: %v", err)
	}

	result, err := loader.LoadModule(tmpDir)
	if err != nil {
		t.Fatalf("LoadModule(%q) failed: %v", tmpDir, err)
	}

	// Should have at least the valid package.
	if len(result.Packages) == 0 {
		t.Fatal("expected at least one valid package")
	}

	// Verify the valid package is present.
	foundValid := false
	for _, pkg := range result.Packages {
		if pkg.PkgPath == "example.com/testmod/valid" {
			foundValid = true
		}
		// Verify broken package is excluded.
		if pkg.PkgPath == "example.com/testmod/broken" {
			t.Errorf("broken package should have been excluded, but found %q", pkg.PkgPath)
		}
	}
	if !foundValid {
		t.Error("expected valid package 'example.com/testmod/valid' in result")
	}
}

func TestFindModuleRoot_AtRoot(t *testing.T) {
	dir := t.TempDir()
	goMod := filepath.Join(dir, "go.mod")
	if err := os.WriteFile(goMod, []byte("module example.com/test\n\ngo 1.21\n"), 0o644); err != nil {
		t.Fatalf("writing go.mod: %v", err)
	}

	got, err := loader.FindModuleRoot(dir)
	if err != nil {
		t.Fatalf("FindModuleRoot(%q) returned error: %v", dir, err)
	}
	if got != dir {
		t.Errorf("FindModuleRoot(%q) = %q, want %q", dir, got, dir)
	}
}

func TestFindModuleRoot_FromSubdirectory(t *testing.T) {
	root := t.TempDir()
	goMod := filepath.Join(root, "go.mod")
	if err := os.WriteFile(goMod, []byte("module example.com/test\n\ngo 1.21\n"), 0o644); err != nil {
		t.Fatalf("writing go.mod: %v", err)
	}

	deepDir := filepath.Join(root, "a", "b", "c")
	if err := os.MkdirAll(deepDir, 0o755); err != nil {
		t.Fatalf("creating subdirectories: %v", err)
	}

	got, err := loader.FindModuleRoot(deepDir)
	if err != nil {
		t.Fatalf("FindModuleRoot(%q) returned error: %v", deepDir, err)
	}
	if got != root {
		t.Errorf("FindModuleRoot(%q) = %q, want %q", deepDir, got, root)
	}
}

func TestFindModuleRoot_NoGoMod(t *testing.T) {
	dir := t.TempDir()

	_, err := loader.FindModuleRoot(dir)
	if err == nil {
		t.Fatal("FindModuleRoot() expected error for directory without go.mod, got nil")
	}
	if !strings.Contains(err.Error(), "go.mod") {
		t.Errorf("error message should contain 'go.mod', got: %v", err)
	}
}

func TestFindModuleRoot_NestedModules(t *testing.T) {
	root := t.TempDir()

	// Write go.mod at root level.
	rootGoMod := filepath.Join(root, "go.mod")
	if err := os.WriteFile(rootGoMod, []byte("module example.com/root\n\ngo 1.21\n"), 0o644); err != nil {
		t.Fatalf("writing root go.mod: %v", err)
	}

	// Write go.mod in sub/ (nested module).
	subDir := filepath.Join(root, "sub")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatalf("creating sub dir: %v", err)
	}
	subGoMod := filepath.Join(subDir, "go.mod")
	if err := os.WriteFile(subGoMod, []byte("module example.com/root/sub\n\ngo 1.21\n"), 0o644); err != nil {
		t.Fatalf("writing sub go.mod: %v", err)
	}

	// Create sub/deep/ directory (no go.mod here).
	deepDir := filepath.Join(subDir, "deep")
	if err := os.MkdirAll(deepDir, 0o755); err != nil {
		t.Fatalf("creating deep dir: %v", err)
	}

	// FindModuleRoot from sub/deep should find sub/ (nearest ancestor), not root.
	got, err := loader.FindModuleRoot(deepDir)
	if err != nil {
		t.Fatalf("FindModuleRoot(%q) returned error: %v", deepDir, err)
	}
	if got != subDir {
		t.Errorf("FindModuleRoot(%q) = %q, want %q (nearest ancestor with go.mod)", deepDir, got, subDir)
	}
}

// writeExcludeModule creates a temp module with packages kept/ and gen/.
func writeExcludeModule(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"go.mod":       "module example.com/excl\n\ngo 1.21\n",
		"kept/a.go":    "package kept\n\nfunc A() int { return 1 }\n",
		"gen/b.go":     "package gen\n\nfunc B() int { return 2 }\n",
		"mixed/c.go":   "package mixed\n\nfunc C() int { return 3 }\n",
		"mixed/c_x.go": "package mixed\n\nfunc D() int { return 4 }\n",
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

func TestExcludePackages_DropsFullyExcludedPackages(t *testing.T) {
	dir := writeExcludeModule(t)
	in := []string{"example.com/excl/kept", "example.com/excl/gen", "example.com/excl/mixed"}

	got, err := loader.ExcludePackages(in, dir, []string{"gen/**", "mixed/c_x.go"})
	if err != nil {
		t.Fatalf("ExcludePackages: %v", err)
	}
	want := []string{"example.com/excl/kept", "example.com/excl/mixed"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("ExcludePackages = %v, want %v (partially excluded package kept)", got, want)
	}
}

func TestExcludePackages_EmptyExcludeReturnsInput(t *testing.T) {
	in := []string{"does/not/exist"}
	got, err := loader.ExcludePackages(in, t.TempDir(), nil)
	if err != nil {
		t.Fatalf("ExcludePackages: %v", err)
	}
	if len(got) != 1 || got[0] != in[0] {
		t.Errorf("ExcludePackages = %v, want input unchanged", got)
	}
}
