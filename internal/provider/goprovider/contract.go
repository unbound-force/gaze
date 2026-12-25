// contract.go contains the contract coverage provider implementation,
// including the quality pipeline orchestration functions that build
// contract coverage data for GazeCRAP scoring.

package goprovider

import (
	"fmt"
	"io"
	"strings"

	"golang.org/x/tools/go/packages"

	"github.com/unbound-force/gaze/v2/internal/analysis"
	"github.com/unbound-force/gaze/v2/internal/classify"
	"github.com/unbound-force/gaze/v2/internal/config"
	"github.com/unbound-force/gaze/v2/internal/crap"
	"github.com/unbound-force/gaze/v2/internal/loader"
	"github.com/unbound-force/gaze/v2/internal/quality"
	"github.com/unbound-force/gaze/v2/internal/taxonomy"
)

// GoContractCoverageProvider implements crap.ContractCoverageProvider
// by orchestrating the quality pipeline (side effect analysis,
// classification, test loading, assertion mapping, contract coverage
// computation) and returning a simple lookup function.
type GoContractCoverageProvider struct {
	// Stderr receives diagnostic output from the quality pipeline.
	// If nil, diagnostics are suppressed.
	Stderr io.Writer

	// AIMapperFunc is an optional AI-assisted assertion mapping
	// callback. When non-nil, it is passed through to the quality
	// pipeline for unmapped assertion fallback.
	AIMapperFunc quality.AIMapperFunc

	// SSADegradedDetails is the cause-bearing, index-aligned companion
	// of the degraded package list Build returns: entry i pairs the
	// package at returned position i with the one-line sanitized cause
	// quality.Assess captured at degradation. The
	// crap.ContractCoverageProvider interface cannot carry the details,
	// so Build records them here as the handoff for the
	// crap.Options.SSADegradedDetails path (spec 041, R4). Populated by
	// the most recent Build call; nil when no package degraded.
	SSADegradedDetails []taxonomy.SSADegradedPackage

	// SSAAllDegraded records whether every package the most recent
	// Build attempted degraded (spec 041, T025):
	// len(degradedPkgs) > 0 && len(degradedPkgs) == len(pkgPaths).
	// It is the handoff for crap.Options.SSAAllDegraded — the
	// provider, not crap.Analyze, knows the attempted-package count.
	// False when any package stayed healthy, none degraded, or
	// package resolution failed (attempted count unknown).
	SSAAllDegraded bool

	// ConfigDir anchors discovered configuration while rootDir stays
	// the analysis anchor: Build's rootDir parameter and every package
	// load it feeds resolve in the analysis module, while the .gaze.yaml
	// the quality pipeline loads — the classification thresholds
	// classify.Options reads — comes from ConfigDir, the
	// invocation-side config dir when --analysis-root is set (openspec
	// analysis-root-config-from-invocation-dir, design D3, AR-FR-004).
	// The zero value preserves the rootDir behavior — config is read
	// from rootDir, byte-identical to before the split existed — so
	// callers that have not migrated and the
	// crap.ContractCoverageProvider interface are untouched.
	ConfigDir string
}

// Ensure GoContractCoverageProvider satisfies
// crap.ContractCoverageProvider.
var _ crap.ContractCoverageProvider = (*GoContractCoverageProvider)(nil)

// NewContractCoverageProvider creates a GoContractCoverageProvider
// with the given stderr writer for diagnostic output and an optional
// AI mapper function for assertion mapping fallback.
func NewContractCoverageProvider(
	stderr io.Writer,
	aiMapperFn ...quality.AIMapperFunc,
) *GoContractCoverageProvider {
	p := &GoContractCoverageProvider{
		Stderr: stderr,
	}
	if len(aiMapperFn) > 0 && aiMapperFn[0] != nil {
		p.AIMapperFunc = aiMapperFn[0]
	}
	return p
}

// Build runs the quality pipeline for the given package patterns and
// returns a contract coverage lookup function, a list of degraded
// package paths, and an error. The lookup function returns
// ContractCoverageInfo for a given (pkg, function) pair, or
// (zero, false) if no quality data exists.
//
// The returned error is always nil because the pipeline handles
// errors internally via best-effort semantics.
//
// Build also records the cause-bearing degraded details on
// SSADegradedDetails and the all-degraded derivation on
// SSAAllDegraded: the interface signature cannot carry them, so
// those fields are the handoff for the crap.Options
// SSADegradedDetails / SSAAllDegraded paths (spec 041, R4/T025).
//
// Discovered configuration (.gaze.yaml) is read from ConfigDir when
// set — the zero value falls back to rootDir — while every
// analysis-side seed stays rootDir (openspec
// analysis-root-config-from-invocation-dir, design D3, AR-FR-004).
func (p *GoContractCoverageProvider) Build(
	patterns []string,
	rootDir string,
) (func(pkg, function string) (crap.ContractCoverageInfo, bool), []string, error) {
	stderr := p.Stderr
	if stderr == nil {
		stderr = io.Discard
	}

	ccFunc, degradedPkgs, degradedDetails, allDegraded := BuildContractCoverageFunc(
		patterns, rootDir, p.ConfigDir, stderr, p.AIMapperFunc,
	)

	p.SSADegradedDetails = degradedDetails
	p.SSAAllDegraded = allDegraded

	return ccFunc, degradedPkgs, nil
}

// buildContractCoverageFuncDeps holds injectable dependencies for
// buildContractCoverageFuncImpl, enabling unit testing with synthetic
// implementations instead of calling real package resolution, config
// loading, and side effect analysis.
type buildContractCoverageFuncDeps struct {
	resolvePackagePaths func([]string, string, io.Writer) ([]string, error)
	loadConfig          func(string, io.Writer) *config.GazeConfig
	buildEffectsSetFn   func([]string, string, func(string, analysis.Options) ([]taxonomy.AnalysisResult, error)) map[string]bool
	buildCoverageMapFn  func([]string, string, *config.GazeConfig, io.Writer, ...contractCoverageDeps) (map[string]crap.ContractCoverageInfo, []string, []taxonomy.SSADegradedPackage)
}

// BuildContractCoverageFunc runs the quality pipeline across the
// given package patterns and returns a contract coverage callback
// for GazeCRAP scoring. This is best-effort: if the quality pipeline
// fails for any package (no tests, config errors, etc.), those
// packages are silently skipped. Returns nil if no coverage data
// could be collected.
//
// The returned degradedPkgs list contains package paths where SSA
// construction failed during quality analysis. The returned
// degradedDetails slice is its cause-bearing, index-aligned companion
// (spec 041, R4): entry i pairs degradedPkgs[i] with the one-line
// sanitized cause quality.Assess captured at degradation; it is empty
// when no package degraded. The returned allDegraded flag is the
// spec 041 T025 derivation: true when at least one package degraded
// and the degraded count equals the attempted-package count — every
// package the pipeline tried to analyze degraded, so GazeCRAP
// coverage data is wholly unavailable. It is false when any package
// stayed healthy, none degraded, or package resolution failed (the
// attempted count is then unknown, so "all degraded" cannot be
// asserted).
//
// The optional aiMapperFn parameter enables AI-assisted assertion
// mapping when non-nil. It is propagated to each per-package
// quality.Assess call via analyzePackageCoverage.
//
// configDir anchors the .gaze.yaml read: an empty value keeps it on
// moduleDir, byte-identical to before the split existed. The
// invocation-side split — config from the invocation directory,
// analysis from the module — threads through
// GoContractCoverageProvider.ConfigDir (openspec
// analysis-root-config-from-invocation-dir, design D3, AR-FR-004).
func BuildContractCoverageFunc(
	patterns []string,
	moduleDir, configDir string,
	stderr io.Writer,
	aiMapperFn ...quality.AIMapperFunc,
) (func(pkg, function string) (crap.ContractCoverageInfo, bool), []string, []taxonomy.SSADegradedPackage, bool) {
	return buildContractCoverageFuncImpl(patterns, moduleDir, configDir, stderr, buildContractCoverageFuncDeps{}, aiMapperFn...)
}

// buildContractCoverageFuncImpl is the injectable implementation of
// BuildContractCoverageFunc. When deps fields are nil, production
// implementations are used.
//
// configDir anchors the .gaze.yaml read; the empty-string sentinel
// keeps the zero value on moduleDir. Every analysis-side seed —
// package resolution, the effects set, the coverage map — stays
// anchored on moduleDir.
func buildContractCoverageFuncImpl(
	patterns []string,
	moduleDir, configDir string,
	stderr io.Writer,
	deps buildContractCoverageFuncDeps,
	aiMapperFn ...quality.AIMapperFunc,
) (func(pkg, function string) (crap.ContractCoverageInfo, bool), []string, []taxonomy.SSADegradedPackage, bool) {
	resolvePaths := deps.resolvePackagePaths
	if resolvePaths == nil {
		resolvePaths = loader.ResolvePackagePaths
	}
	loadCfg := deps.loadConfig
	if loadCfg == nil {
		loadCfg = config.LoadFromDir
	}
	buildEffects := deps.buildEffectsSetFn
	if buildEffects == nil {
		buildEffects = buildEffectsSet
	}
	buildCovMap := deps.buildCoverageMapFn
	if buildCovMap == nil {
		buildCovMap = buildCoverageMap
	}

	pkgPaths, err := resolvePaths(patterns, moduleDir, stderr)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "quality pipeline: failed to resolve packages: %v\n", err)
		return nil, nil, nil, false
	}

	if len(pkgPaths) == 0 {
		return nil, nil, nil, false
	}

	// Load config once for all packages. The .gaze.yaml read anchors on
	// configDir — the invocation-side config dir when --analysis-root is
	// set, so discovered configuration (the classification thresholds)
	// comes from the invocation side and a .gaze.yaml at the analysis
	// root is never consulted (openspec
	// analysis-root-config-from-invocation-dir, design D3, AR-FR-004).
	// The empty-string sentinel keeps the zero value on moduleDir,
	// byte-identical to before the split existed; every analysis-side
	// seed below — package resolution, the effects set, the coverage
	// map — stays anchored on moduleDir.
	configReadDir := configDir
	if configReadDir == "" {
		configReadDir = moduleDir
	}
	gazeConfig := loadCfg(configReadDir, stderr)

	// Build effects set: functions with >0 detected side effects,
	// regardless of whether they have test coverage. Used to
	// distinguish "no_test_coverage" from "no_effects_detected"
	// when a function is absent from the coverage map.
	effectsSet := buildEffects(pkgPaths, moduleDir, nil)

	// Build coverage map via quality pipeline.
	ccDeps := contractCoverageDeps{
		aiMapperFn: firstAIMapper(aiMapperFn),
	}
	coverageMap, degradedPkgs, degradedDetails := buildCovMap(pkgPaths, moduleDir, gazeConfig, stderr, ccDeps)

	// Spec 041 T025: every attempted package degraded. pkgPaths is
	// deduplicated by loader.ResolvePackagePaths and buildCoverageMap
	// appends at most one degraded entry per attempted package, so
	// count equality means the degraded set is exactly the attempted
	// set — GazeCRAP coverage data is wholly unavailable. Load
	// failures produce no degraded entry (they are not SSA
	// degradation), so a partially loaded run keeps the flag false.
	allDegraded := len(degradedPkgs) > 0 && len(degradedPkgs) == len(pkgPaths)

	if len(coverageMap) == 0 && len(effectsSet) == 0 {
		return nil, degradedPkgs, degradedDetails, allDegraded
	}

	_, _ = fmt.Fprintf(stderr, "quality pipeline complete: %d functions with coverage\n", len(coverageMap))

	return func(pkg, function string) (crap.ContractCoverageInfo, bool) {
		key := pkg + ":" + function
		info, ok := coverageMap[key]
		if ok {
			return info, true
		}
		// Function not in coverage map — distinguish between
		// "has effects but no test" and "no effects detected".
		// Return ok=false so the CRAP pipeline excludes these from
		// GazeCRAP calculations (no test = no coverage data, not
		// 0% coverage). The Reason is informational for display.
		if effectsSet[key] {
			return crap.ContractCoverageInfo{Reason: "no_test_coverage"}, false
		}
		return crap.ContractCoverageInfo{Reason: "no_effects_detected"}, false
	}, degradedPkgs, degradedDetails, allDegraded
}

// buildEffectsSet runs side effect analysis on each package path and
// returns a set of "shortPkg:qualifiedName" keys for functions that
// have at least one detected side effect. Analysis errors for
// individual packages are silently skipped (best-effort).
//
// Every per-package load resolves in moduleDir — it feeds
// analysis.Options.Dir and loader.IsMainPkg — never the process
// working directory (openspec analysis-root-argument, design D3).
func buildEffectsSet(
	pkgPaths []string,
	moduleDir string,
	loadAndAnalyzeFn func(string, analysis.Options) ([]taxonomy.AnalysisResult, error),
) map[string]bool {
	if loadAndAnalyzeFn == nil {
		loadAndAnalyzeFn = analysis.LoadAndAnalyze
	}
	effectsSet := make(map[string]bool)
	for _, pkgPath := range pkgPaths {
		analysisOpts := analysis.Options{
			Dir:               moduleDir,
			IncludeUnexported: loader.IsMainPkg(moduleDir, pkgPath),
		}
		results, err := loadAndAnalyzeFn(pkgPath, analysisOpts)
		if err != nil {
			continue
		}
		for _, result := range results {
			if len(result.SideEffects) > 0 {
				shortPkg := extractShortPkgName(result.Target.Package)
				key := shortPkg + ":" + result.Target.QualifiedName()
				effectsSet[key] = true
			}
		}
	}
	return effectsSet
}

// computeCoverageReason constructs a ContractCoverageInfo from a
// quality report. It sets the Percentage from contract coverage data
// and computes the Reason field when no contractual effects exist.
func computeCoverageReason(report taxonomy.QualityReport) crap.ContractCoverageInfo {
	info := crap.ContractCoverageInfo{
		Percentage: report.ContractCoverage.Percentage,
	}
	if report.ContractCoverage.TotalContractual == 0 {
		minConf, maxConf := 100, 0
		effectCount := 0
		for _, e := range report.AmbiguousEffects {
			if e.Classification != nil {
				effectCount++
				if e.Classification.Confidence < minConf {
					minConf = e.Classification.Confidence
				}
				if e.Classification.Confidence > maxConf {
					maxConf = e.Classification.Confidence
				}
			}
		}
		if effectCount > 0 {
			info.Reason = "all_effects_ambiguous"
			info.MinConfidence = minConf
			info.MaxConfidence = maxConf
		} else {
			info.Reason = "no_effects_detected"
		}
	}
	return info
}

// buildCoverageMap runs the quality pipeline on each package path and
// returns a coverage map, a list of SSA-degraded package paths, and
// the cause-bearing degraded details index-aligned with that list
// (entry i pairs degradedPkgs[i] with its sanitized cause; spec 041,
// R4). The map keys are "shortPkg:qualifiedName" and values are
// ContractCoverageInfo computed via computeCoverageReason. When
// multiple reports exist for the same function, the entry with the
// higher Percentage wins. Reports with empty TargetFunction.Function
// (degraded) are skipped.
func buildCoverageMap(
	pkgPaths []string,
	moduleDir string,
	gazeConfig *config.GazeConfig,
	stderr io.Writer,
	deps ...contractCoverageDeps,
) (map[string]crap.ContractCoverageInfo, []string, []taxonomy.SSADegradedPackage) {
	coverageMap := make(map[string]crap.ContractCoverageInfo)
	var degradedPkgs []string
	var degradedDetails []taxonomy.SSADegradedPackage

	for _, pkgPath := range pkgPaths {
		var ccDeps contractCoverageDeps
		if len(deps) > 0 {
			ccDeps = deps[0]
		}
		reports, degradedPkg, detail := analyzePackageCoverage(pkgPath, moduleDir, gazeConfig, stderr, ccDeps)
		if degradedPkg != "" {
			degradedPkgs = append(degradedPkgs, degradedPkg)
			degradedDetails = append(degradedDetails, detail)
		}
		for _, report := range reports {
			if report.TargetFunction.Function == "" {
				continue
			}
			shortPkg := extractShortPkgName(report.TargetFunction.Package)
			key := shortPkg + ":" + report.TargetFunction.QualifiedName()

			info := computeCoverageReason(report)
			if existing, ok := coverageMap[key]; !ok || info.Percentage > existing.Percentage {
				coverageMap[key] = info
			}
		}
	}
	return coverageMap, degradedPkgs, degradedDetails
}

// contractCoverageDeps holds injectable dependencies for
// analyzePackageCoverage, enabling unit testing with synthetic
// implementations instead of loading real Go packages.
type contractCoverageDeps struct {
	loadAndAnalyze  func(string, analysis.Options) ([]taxonomy.AnalysisResult, error)
	classifyResults func([]taxonomy.AnalysisResult, string, string, *config.GazeConfig) []taxonomy.AnalysisResult
	loadTestPkg     func(dir, pkgPath string) (*packages.Package, error)
	assess          func([]taxonomy.AnalysisResult, *packages.Package, quality.Options) ([]taxonomy.QualityReport, *taxonomy.PackageSummary, error)
	aiMapperFn      quality.AIMapperFunc
}

// analyzePackageCoverage runs the 4-step quality pipeline on a single
// package (analysis -> classify -> test-load -> quality assess) and
// returns the quality reports. The second return value is the degraded
// package path (empty if SSA succeeded); the third is the
// cause-bearing degraded entry (zero value when the package is not
// degraded), index-aligned with the second by construction (spec 041,
// R4). Returns nil reports if any step fails.
//
// Failure visibility (FR-005): a load failure (steps 1 or 3 — the two
// packages.Load sources) emits a cause-bearing warning sanitized via
// quality.SanitizeCause, but the package is NOT marked SSA-degraded
// (data-model.md §5: load failure ≠ SSA degradation; no SSA was
// attempted). Only an SSA build failure in quality.Assess (step 4)
// produces a degraded entry.
//
// The optional deps parameter enables dependency injection for
// testing. When omitted (or when individual fields are nil),
// production implementations are used as defaults.
//
// Every load the pipeline makes resolves in moduleDir — it feeds
// analysis.Options.Dir, loader.IsMainPkg, and LoadTestPackage — never
// the process working directory (openspec analysis-root-argument,
// design D3).
func analyzePackageCoverage(
	pkgPath string,
	moduleDir string,
	gazeConfig *config.GazeConfig,
	stderr io.Writer,
	deps ...contractCoverageDeps,
) ([]taxonomy.QualityReport, string, taxonomy.SSADegradedPackage) {
	// Resolve deps with nil-means-default pattern.
	var d contractCoverageDeps
	if len(deps) > 0 {
		d = deps[0]
	}
	if d.loadAndAnalyze == nil {
		d.loadAndAnalyze = analysis.LoadAndAnalyze
	}
	if d.classifyResults == nil {
		d.classifyResults = classifyResults
	}
	if d.loadTestPkg == nil {
		d.loadTestPkg = LoadTestPackage
	}
	if d.assess == nil {
		d.assess = quality.Assess
	}

	analysisOpts := analysis.Options{
		Dir:               moduleDir,
		IncludeUnexported: loader.IsMainPkg(moduleDir, pkgPath),
	}

	// Step 1: Analyze (Spec 001).
	results, err := d.loadAndAnalyze(pkgPath, analysisOpts)
	if err != nil {
		// Load/analysis failure: surface the sanitized cause on the same
		// warning channel (FR-005) but keep the package out of the
		// degraded list — load failure is not SSA degradation; no SSA
		// was attempted (data-model.md §5).
		if stderr != nil {
			_, _ = fmt.Fprintf(stderr,
				"warning: package %s could not be analyzed: %s, contract coverage unavailable\n",
				pkgPath, quality.SanitizeCause(err.Error(), moduleDir))
		}
		return nil, "", taxonomy.SSADegradedPackage{}
	}
	if len(results) == 0 {
		return nil, "", taxonomy.SSADegradedPackage{}
	}

	// Step 2: Classify (Spec 002).
	classified := d.classifyResults(results, pkgPath, moduleDir, gazeConfig)
	if classified == nil {
		return nil, "", taxonomy.SSADegradedPackage{}
	}

	// Step 3: Load test package.
	testPkg, err := d.loadTestPkg(moduleDir, pkgPath)
	if err != nil {
		// Test-package load failure: same cause-bearing warning channel
		// (FR-005), still not SSA degradation (data-model.md §5).
		if stderr != nil {
			_, _ = fmt.Fprintf(stderr,
				"warning: test package %s could not be loaded: %s, contract coverage unavailable\n",
				pkgPath, quality.SanitizeCause(err.Error(), moduleDir))
		}
		return nil, "", taxonomy.SSADegradedPackage{}
	}

	// Step 4: Assess quality (Spec 003).
	// ModuleDir lets Assess relativize absolute paths inside the sanitized
	// SSA-degradation cause (quality.SanitizeCause, T017).
	qualOpts := quality.Options{
		Stderr:    stderr,
		ModuleDir: moduleDir,
	}
	if d.aiMapperFn != nil {
		qualOpts.AIMapperFunc = d.aiMapperFn
	}
	reports, summary, err := d.assess(classified, testPkg, qualOpts)
	if err != nil {
		return nil, "", taxonomy.SSADegradedPackage{}
	}
	if summary != nil && summary.SSADegraded {
		// The cause was captured and sanitized by quality.Assess (T017);
		// read — do not re-sanitize — the first entry per R4.
		detail := degradedDetail(pkgPath, summary)
		_, _ = fmt.Fprintf(stderr, "warning: SSA degraded for %s: %s, contract coverage unavailable\n", pkgPath, detail.Cause)
		return reports, pkgPath, detail
	}
	return reports, "", taxonomy.SSADegradedPackage{}
}

// unknownDegradedCause is the fallback cause when a degraded summary
// carries no sanitized cause. It mirrors quality.SanitizeCause's
// rule-5 fallback (contracts/cause-format.md): the cause segment is
// always present, at least "unknown".
const unknownDegradedCause = "unknown"

// degradedDetail builds the index-aligned degraded entry for pkgPath
// from the cause quality.Assess captured and sanitized at degradation
// (T017): the entry's Package is always pkgPath — the same string
// appended to the degraded package list — and its Cause comes from
// summary.SSADegradedDetails[0]. The cause is already sanitized at
// capture and is not re-sanitized here (single sanitization per
// contracts/cause-format.md); a degraded summary carrying no cause
// falls back to unknownDegradedCause so the entry and its warning
// stay non-empty by contract. summary MUST be non-nil.
func degradedDetail(pkgPath string, summary *taxonomy.PackageSummary) taxonomy.SSADegradedPackage {
	cause := unknownDegradedCause
	if len(summary.SSADegradedDetails) > 0 && summary.SSADegradedDetails[0].Cause != "" {
		cause = summary.SSADegradedDetails[0].Cause
	}
	return taxonomy.SSADegradedPackage{Package: pkgPath, Cause: cause}
}

// classifyResults runs classification on analysis results for a single
// package. This is a simplified version of the cmd/gaze runClassify
// that doesn't require the package-main logger or verbose mode. The
// target-package load resolves in moduleDir, never the process working
// directory (openspec analysis-root-argument, design D3).
func classifyResults(
	results []taxonomy.AnalysisResult,
	pkgPath string,
	moduleDir string,
	cfg *config.GazeConfig,
) []taxonomy.AnalysisResult {
	// Load the target package for AST access.
	targetResult, err := loader.Load(moduleDir, pkgPath)
	if err != nil {
		return nil
	}

	// Load the module for caller/interface analysis.
	modResult, modErr := loader.LoadModule(moduleDir)
	var modPkgs []*packages.Package
	if modErr == nil {
		modPkgs = modResult.Packages
	}

	clOpts := classify.Options{
		Config:         cfg,
		ModulePackages: modPkgs,
		TargetPkg:      targetResult.Pkg,
	}

	return classify.Classify(results, clOpts)
}

// LoadTestPackage loads a Go package with test files for quality
// assessment, resolving pkgPath in dir: dir is passed to
// packages.Config.Dir alongside Tests: true, so the go tool runs
// inside dir and the process working directory never influences which
// source is loaded (openspec analysis-root-argument, design D3).
//
// dir must be a non-empty directory path and the call fails closed on
// an empty dir: go/packages would treat an empty Dir as the process
// working directory, the silent cwd-dependence this signature exists
// to remove. Callers that genuinely want the process working directory
// must resolve it explicitly with os.Getwd and pass the result; a
// relative dir likewise resolves against the process working directory
// at call time, so pass an absolute path to keep the loaded source
// independent of it.
func LoadTestPackage(dir, pkgPath string) (*packages.Package, error) {
	if dir == "" {
		return nil, fmt.Errorf("loading test package %q: dir must not be empty (an empty dir would silently resolve against the process working directory)", pkgPath)
	}
	cfg := &packages.Config{
		Mode: packages.NeedName |
			packages.NeedFiles |
			packages.NeedCompiledGoFiles |
			packages.NeedImports |
			packages.NeedDeps |
			packages.NeedTypes |
			packages.NeedSyntax |
			packages.NeedTypesInfo |
			packages.NeedTypesSizes,
		Tests: true,
		Dir:   dir,
	}
	pkgs, err := packages.Load(cfg, pkgPath)
	if err != nil {
		return nil, fmt.Errorf("loading test package: %w", err)
	}
	if len(pkgs) == 0 {
		return nil, fmt.Errorf("no packages found for %q", pkgPath)
	}

	// Check for package load errors.
	for _, pkg := range pkgs {
		if len(pkg.Errors) > 0 {
			msgs := make([]string, len(pkg.Errors))
			for i, e := range pkg.Errors {
				msgs[i] = e.Error()
			}
			return nil, fmt.Errorf("package %s has errors: %s",
				pkg.PkgPath, strings.Join(msgs, "; "))
		}
	}

	// When Tests=true, packages.Load returns multiple packages:
	// the base package, the internal test package (same name, with
	// test files merged), and possibly an external test package
	// (with _test suffix). Prefer the package that contains test
	// function declarations in its syntax.
	for _, pkg := range pkgs {
		if quality.HasTestSyntax(pkg) {
			return pkg, nil
		}
	}

	// No package has test syntax — return an error rather than
	// silently skipping the package.
	return nil, fmt.Errorf("no test files found for %q", pkgPath)
}

// firstAIMapper extracts the first non-nil AIMapperFunc from a
// variadic slice, returning nil if none is provided.
func firstAIMapper(fns []quality.AIMapperFunc) quality.AIMapperFunc {
	if len(fns) > 0 && fns[0] != nil {
		return fns[0]
	}
	return nil
}

// extractShortPkgName returns the short package name from a full
// import path. For "github.com/unbound-force/gaze/v2/internal/crap", it
// returns "crap".
func extractShortPkgName(importPath string) string {
	if idx := strings.LastIndex(importPath, "/"); idx >= 0 {
		return importPath[idx+1:]
	}
	return importPath
}
