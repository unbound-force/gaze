// Package loader wraps go/packages to load Go packages with full
// type information for static analysis.
package loader

import (
	"fmt"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/log"
	"golang.org/x/tools/go/packages"

	"github.com/unbound-force/gaze/v2/internal/pathglob"
)

// LoadMode is the minimum set of flags needed for SSA-ready analysis.
const LoadMode = packages.NeedName |
	packages.NeedFiles |
	packages.NeedCompiledGoFiles |
	packages.NeedImports |
	packages.NeedDeps |
	packages.NeedTypes |
	packages.NeedSyntax |
	packages.NeedTypesInfo |
	packages.NeedTypesSizes

// Result holds the loaded package along with convenience accessors.
type Result struct {
	// Pkg is the loaded package.
	Pkg *packages.Package

	// Fset is the shared file set for position information.
	Fset *token.FileSet
}

// Load loads a Go package at the given import path or file pattern,
// resolving the pattern in dir: dir is passed to packages.Config.Dir,
// so the go tool runs inside dir and the process working directory
// never influences which source is loaded. dir must be a non-empty
// directory path — go/packages treats an empty Dir as the process
// working directory, the silent cwd-dependence this signature exists
// to remove (openspec analysis-root-argument, design D3) — so an
// empty dir fails with an error. Callers that genuinely want the
// process working directory must resolve it explicitly with os.Getwd
// and pass the result; a relative dir likewise resolves against the
// process working directory at call time, so pass an absolute path to
// keep the loaded source independent of it. It returns the loaded
// package result or an error if loading or type-checking fails.
func Load(dir, pattern string) (*Result, error) {
	if dir == "" {
		return nil, fmt.Errorf("loading package %q: dir must not be empty (an empty dir would silently resolve against the process working directory)", pattern)
	}
	cfg := &packages.Config{
		Mode:  LoadMode,
		Tests: false,
		Dir:   dir,
	}

	pkgs, err := packages.Load(cfg, pattern)
	if err != nil {
		return nil, fmt.Errorf("loading package %q: %w", pattern, err)
	}

	if len(pkgs) == 0 {
		return nil, fmt.Errorf("no packages found for pattern %q", pattern)
	}

	if len(pkgs) > 1 {
		log.Warn("pattern resolved to multiple packages, using only the first; use ResolvePackagePaths for multi-package analysis", "pattern", pattern, "count", len(pkgs))
	}

	pkg := pkgs[0]

	// Check for package-level errors (syntax, type errors, etc.).
	var errs []string
	for _, e := range pkg.Errors {
		errs = append(errs, e.Error())
	}
	if len(errs) > 0 {
		return nil, fmt.Errorf("package %q has errors:\n  %s",
			pattern, strings.Join(errs, "\n  "))
	}

	return &Result{
		Pkg:  pkg,
		Fset: pkg.Fset,
	}, nil
}

// ModuleResult holds all packages loaded from a Go module.
type ModuleResult struct {
	// Packages is the list of all loaded packages in the module.
	Packages []*packages.Package

	// Fset is the shared file set for position information.
	Fset *token.FileSet
}

// LoadModule loads all packages in the Go module using the ./...
// pattern. This provides access to sibling packages for caller
// analysis. The dir parameter specifies the module root directory;
// if empty, the current directory is used.
//
// Returns a *ModuleResult containing the valid (error-free) packages
// and their shared FileSet, or an error if package loading fails or
// all packages have errors. Packages with individual errors are
// silently excluded from the result.
func LoadModule(dir string) (*ModuleResult, error) {
	cfg := &packages.Config{
		Mode:  LoadMode,
		Tests: false,
		Dir:   dir,
	}

	pkgs, err := packages.Load(cfg, "./...")
	if err != nil {
		return nil, fmt.Errorf("loading module packages: %w", err)
	}

	if len(pkgs) == 0 {
		return nil, fmt.Errorf("no packages found in module")
	}

	// Collect only packages without errors.
	var valid []*packages.Package
	var fset *token.FileSet
	for _, pkg := range pkgs {
		if len(pkg.Errors) == 0 {
			valid = append(valid, pkg)
			if fset == nil {
				fset = pkg.Fset
			}
		}
	}

	if len(valid) == 0 {
		return nil, fmt.Errorf("all packages in module have errors")
	}

	return &ModuleResult{
		Packages: valid,
		Fset:     fset,
	}, nil
}

// FindModuleRoot walks up from startDir to find the nearest directory
// containing a go.mod file (the module root). Returns the directory
// path or an error if no go.mod is found in startDir or any parent
// directory up to the filesystem root.
func FindModuleRoot(startDir string) (string, error) {
	dir := startDir
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("no go.mod found in %q or any parent directory", startDir)
		}
		dir = parent
	}
}

// ResolvePackagePaths resolves package patterns (including ./...
// wildcards) to individual fully-qualified package paths. It uses a
// lightweight NeedName load mode, deduplicates results, and filters
// out test-variant packages (those with a "_test" suffix).
//
// Packages with load errors (e.g., nonexistent patterns that produce
// synthetic packages from go/packages) are skipped and a warning is
// written to stderr for each error. If stderr is nil, warnings are
// silently discarded.
func ResolvePackagePaths(patterns []string, moduleDir string, stderr io.Writer) ([]string, error) {
	if len(patterns) == 0 {
		return nil, nil
	}
	cfg := &packages.Config{
		Mode: packages.NeedName,
		Dir:  moduleDir,
	}
	pkgs, err := packages.Load(cfg, patterns...)
	if err != nil {
		return nil, fmt.Errorf("resolving package patterns: %w", err)
	}

	pkgPaths := make([]string, 0, len(pkgs))
	seen := make(map[string]bool)
	for _, pkg := range pkgs {
		if pkg.PkgPath == "" || seen[pkg.PkgPath] || strings.HasSuffix(pkg.PkgPath, "_test") {
			continue
		}
		// Skip packages that failed to load (phantom paths from
		// unresolvable patterns). go/packages returns err == nil
		// at the call level but populates pkg.Errors.
		if len(pkg.Errors) > 0 {
			if stderr != nil {
				for _, e := range pkg.Errors {
					_, _ = fmt.Fprintf(stderr, "warning: skipping %s: %s\n", pkg.PkgPath, e)
				}
			}
			continue
		}
		seen[pkg.PkgPath] = true
		pkgPaths = append(pkgPaths, pkg.PkgPath)
	}
	return pkgPaths, nil
}

// ExcludePackages returns pkgPaths without the packages whose Go source
// files (relative to moduleDir) all match an exclude pattern (package
// pathglob syntax). A package with no Go files, or one with at least one
// file outside the exclude list, is kept. When exclude is empty, pkgPaths
// is returned unchanged and no packages are loaded.
func ExcludePackages(pkgPaths []string, moduleDir string, exclude []string) ([]string, error) {
	if len(exclude) == 0 || len(pkgPaths) == 0 {
		return pkgPaths, nil
	}
	cfg := &packages.Config{
		Mode: packages.NeedName | packages.NeedFiles,
		Dir:  moduleDir,
	}
	pkgs, err := packages.Load(cfg, pkgPaths...)
	if err != nil {
		return nil, fmt.Errorf("loading packages for exclude filter: %w", err)
	}
	excluded := make(map[string]bool)
	for _, pkg := range pkgs {
		if allFilesExcluded(pkg.GoFiles, moduleDir, exclude) {
			excluded[pkg.PkgPath] = true
		}
	}
	kept := make([]string, 0, len(pkgPaths))
	for _, p := range pkgPaths {
		if !excluded[p] {
			kept = append(kept, p)
		}
	}
	return kept, nil
}

// allFilesExcluded reports whether files is non-empty and every file
// matches an exclude pattern.
func allFilesExcluded(files []string, moduleDir string, exclude []string) bool {
	if len(files) == 0 {
		return false
	}
	for _, f := range files {
		if !pathglob.MatchAny(exclude, pathglob.Rel(moduleDir, f)) {
			return false
		}
	}
	return true
}

// IsMainPkg checks if a package path resolves to package main in dir,
// which is passed to packages.Config.Dir so the check never depends on
// the process working directory. Uses a lightweight NeedName load mode
// for efficiency. An empty dir returns false without consulting the go
// tool: go/packages would treat an empty Dir as the process working
// directory, the silent cwd-dependence this signature removes (openspec
// analysis-root-argument, design D3), so the answer for an unset
// directory is deterministically "not main". Callers that genuinely
// want the process working directory must resolve it explicitly with
// os.Getwd.
func IsMainPkg(dir, pkgPath string) bool {
	if dir == "" {
		return false
	}
	cfg := &packages.Config{Mode: packages.NeedName, Dir: dir}
	pkgs, err := packages.Load(cfg, pkgPath)
	if err != nil || len(pkgs) == 0 {
		return false
	}
	return pkgs[0].Name == "main"
}
