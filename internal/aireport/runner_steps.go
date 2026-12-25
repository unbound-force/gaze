package aireport

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"

	"golang.org/x/tools/go/packages"

	"github.com/unbound-force/gaze/v2/internal/adapter"
	"github.com/unbound-force/gaze/v2/internal/analysis"
	"github.com/unbound-force/gaze/v2/internal/classify"
	"github.com/unbound-force/gaze/v2/internal/cliutil"
	"github.com/unbound-force/gaze/v2/internal/config"
	"github.com/unbound-force/gaze/v2/internal/crap"
	"github.com/unbound-force/gaze/v2/internal/docscan"
	"github.com/unbound-force/gaze/v2/internal/docscan/apidoc"
	"github.com/unbound-force/gaze/v2/internal/loader"
	"github.com/unbound-force/gaze/v2/internal/provider/goprovider"
	"github.com/unbound-force/gaze/v2/internal/quality"
	"github.com/unbound-force/gaze/v2/internal/report"
	"github.com/unbound-force/gaze/v2/internal/taxonomy"
)

// qualityPipelineDeps holds injectable function dependencies for
// runQualityStep, runQualityForPackage, and runClassifyStep. When a
// field is nil, the real implementation is used. This enables unit
// testing of the quality/classify orchestration logic without running
// real package loading or SSA analysis.
//
// The dir-aware seams (classifyResults, loadTestPkg) receive the
// module dir so every package load they trigger resolves in it, never
// the process working directory (openspec analysis-root-argument,
// design D3).
//
// Design decision: follows the pipelineStepFuncs pattern
// (runner.go:243) — variadic parameter with nil-means-default
// resolution. Chosen over interface-based DI per SOLID Interface
// Segregation: these are internal, co-located functions, not a
// public contract.
type qualityPipelineDeps struct {
	resolvePackagePaths func([]string, string) ([]string, error)
	loadAndAnalyze      func(string, analysis.Options) ([]taxonomy.AnalysisResult, error)
	classifyResults     func([]taxonomy.AnalysisResult, string, string, *config.GazeConfig, []*packages.Package) ([]taxonomy.AnalysisResult, error)
	loadTestPkg         func(dir, pkgPath string) (*packages.Package, error)
	assess              func([]taxonomy.AnalysisResult, *packages.Package, quality.Options) ([]taxonomy.QualityReport, *taxonomy.PackageSummary, error)
	resolveModulePkgs   func(string) []*packages.Package
	loadConfig          func(string, io.Writer) *config.GazeConfig
}

// resolveQualityDeps resolves nil fields to their production defaults.
// Accepts a variadic slice for ergonomic call-site usage: callers pass
// zero or one qualityPipelineDeps value.
func resolveQualityDeps(deps []qualityPipelineDeps) qualityPipelineDeps {
	var d qualityPipelineDeps
	if len(deps) > 0 {
		d = deps[0]
	}
	if d.resolvePackagePaths == nil {
		// Wrap loader.ResolvePackagePaths to match the DI function
		// type (2-param). Warnings are discarded (nil stderr) to
		// avoid cascading the io.Writer parameter through the DI
		// type and all test fakes. Direct callers in cmd/gaze and
		// goprovider pass stderr for user-facing warning output.
		d.resolvePackagePaths = func(patterns []string, moduleDir string) ([]string, error) {
			return loader.ResolvePackagePaths(patterns, moduleDir, nil)
		}
	}
	if d.loadAndAnalyze == nil {
		d.loadAndAnalyze = analysis.LoadAndAnalyze
	}
	if d.classifyResults == nil {
		d.classifyResults = runClassifyResults
	}
	if d.loadTestPkg == nil {
		d.loadTestPkg = goprovider.LoadTestPackage
	}
	if d.assess == nil {
		d.assess = quality.Assess
	}
	if d.resolveModulePkgs == nil {
		d.resolveModulePkgs = resolveModulePackages
	}
	if d.loadConfig == nil {
		d.loadConfig = config.LoadFromDir
	}
	return d
}

// crapStepResult holds the outputs of runCRAPStep.
type crapStepResult struct {
	JSON                json.RawMessage
	CRAPload            *int
	GazeCRAPload        *int
	TotalFunctions      int
	SSADegradedPackages []string

	// SSADegradedDetails is the cause-bearing, index-aligned companion of
	// SSADegradedPackages: entry i pairs the package at SSADegradedPackages[i]
	// with its degradation cause (taxonomy.SSADegradedPackage, FR-007).
	// Copied verbatim from crap.Summary.SSADegradedDetails; empty until
	// Phase 4 (T019/T020) threads per-package causes from the
	// contract-coverage provider through crap.Options into Summary.
	SSADegradedDetails []taxonomy.SSADegradedPackage

	// SSAAllDegraded mirrors crap.Summary.SSAAllDegraded (FR-009): true when
	// every analyzable package degraded. Plain bool per the single
	// nullability contract (spec-review advisory); false until Phase 5
	// (T025) derives the flag in crap.Analyze against the attempted-package
	// count.
	SSAAllDegraded bool
}

// buildCRAPStepOptions assembles the crap.Options consumed by the CRAP step.
// When a contract-coverage provider is supplied, it is prebuilt once via
// goprovider.PrebuildContractCoverage so the SSA-degradation details its
// Build stashed land on opts.SSADegradedDetails and its all-degraded
// derivation lands on opts.SSAAllDegraded before crap.Analyze reads them
// (spec 041, R4 Options path; T025); Analyze then consumes the replay
// provider instead of re-running the quality pipeline.
//
// configDir anchors the exclude-list load (the .gaze.yaml read) while the
// exclude-relativization base inside crap.Analyze stays moduleDir (openspec
// analysis-root-config-from-invocation-dir, design D3, AR-FR-004).
func buildCRAPStepOptions(
	patterns []string,
	moduleDir, configDir string,
	coverProfile string,
	stderr io.Writer,
	ccProvider crap.ContractCoverageProvider,
	short bool,
) crap.Options {
	opts := crap.DefaultOptions()
	opts.CoverProfile = coverProfile
	opts.Stderr = stderr
	// The exclude patterns come from the config dir (openspec
	// analysis-root-config-from-invocation-dir, design D3, AR-FR-004)
	// while their relativization base stays moduleDir — the analysis
	// root — inside crap.Analyze's excludeScores.
	opts.Exclude = config.LoadFromDir(configDir, stderr).Exclude
	opts.ComplexityProvider = goprovider.NewComplexityProvider()
	opts.LineCoverageProvider = &goprovider.GoLineCoverageProvider{Stderr: stderr, Short: short}
	if ccProvider != nil {
		opts.ContractCoverageProvider, opts.SSADegradedDetails, opts.SSAAllDegraded = goprovider.PrebuildContractCoverage(
			ccProvider, patterns, moduleDir)
	}
	return opts
}

// runCRAPStep runs the CRAP analysis pipeline and returns the JSON output
// alongside the typed CRAPload and GazeCRAPload values for threshold
// evaluation (avoiding a second JSON unmarshal in EvaluateThresholds).
//
// coverProfile is the path to a pre-generated Go coverage profile. When
// non-empty, it is forwarded to crap.Options.CoverProfile so that crap.Analyze
// reads the supplied file directly instead of spawning go test internally
// (FR-001, FR-002). An empty string uses the default internal generation path.
//
// ccProvider is an optional ContractCoverageProvider for GazeCRAP scoring.
// When non-nil, it is prebuilt once (see buildCRAPStepOptions) so its stashed
// SSA-degradation details reach crap.Options.SSADegradedDetails, and the
// replay provider enables GazeCRAP scores, quadrant classification, and
// GazeCRAPload computation. When nil, only line-coverage-based CRAP scores
// are produced (spec 022).
//
// configDir anchors the exclude-list load; the analysis stays moduleDir
// (openspec analysis-root-config-from-invocation-dir, design D3,
// AR-FR-004).
func runCRAPStep(patterns []string, moduleDir, configDir, coverProfile string, stderr io.Writer, ccProvider crap.ContractCoverageProvider, short bool) (*crapStepResult, error) {
	opts := buildCRAPStepOptions(patterns, moduleDir, configDir, coverProfile, stderr, ccProvider, short)

	rpt, err := crap.Analyze(patterns, moduleDir, opts)
	if err != nil {
		return nil, fmt.Errorf("CRAP analysis: %w", err)
	}

	raw, err := cliutil.CaptureJSON(func(w io.Writer) error {
		return crap.WriteJSON(w, rpt)
	})
	if err != nil {
		return nil, err
	}

	res := &crapStepResult{
		JSON:                raw,
		CRAPload:            intPtr(rpt.Summary.CRAPload),
		GazeCRAPload:        rpt.Summary.GazeCRAPload,
		TotalFunctions:      rpt.Summary.TotalFunctions,
		SSADegradedPackages: rpt.Summary.SSADegradedPackages,
		SSADegradedDetails:  rpt.Summary.SSADegradedDetails,
		SSAAllDegraded:      rpt.Summary.SSAAllDegraded,
	}
	return res, nil
}

// qualityStepResult holds the outputs of runQualityStep.
type qualityStepResult struct {
	JSON                json.RawMessage
	AvgContractCoverage *int
	SSADegraded         bool
	SSADegradedPackages []string

	// SSADegradedDetails is the cause-bearing, index-aligned companion of
	// SSADegradedPackages: entry i pairs the package at
	// SSADegradedPackages[i] with its degradation cause
	// (taxonomy.SSADegradedPackage, FR-007). Copied verbatim from the
	// step-level taxonomy.PackageSummary — the same object serialized into
	// the quality JSON. The per-package loop aggregates one entry per
	// degraded package, mirroring goprovider's buildCoverageMap (T018);
	// the causes were captured and sanitized by quality.Assess (T017).
	SSADegradedDetails []taxonomy.SSADegradedPackage

	// SSAAllDegraded is true when every analyzable package degraded
	// (FR-009) — a tooling limitation rather than a coverage gap. Plain
	// bool per the single nullability contract (spec-review advisory);
	// copied verbatim from the step-level taxonomy.PackageSummary, which
	// derives it from the degraded and attempted package counts (T026,
	// mirroring the crap.Summary derivation in T025).
	SSAAllDegraded bool

	SkippedTests     int
	SkippedTestNames []string
}

// runQualityStep runs the quality pipeline across all matched packages and
// returns the aggregated JSON output alongside the typed AvgContractCoverage
// value for threshold evaluation.
//
// configDir anchors the .gaze.yaml load (classification thresholds, exclude
// list) while the exclude-relativization base and quality.Options.ModuleDir
// stay moduleDir (openspec analysis-root-config-from-invocation-dir, design
// D3, AR-FR-004).
func runQualityStep(patterns []string, moduleDir, configDir string, stderr io.Writer, deps ...qualityPipelineDeps) (*qualityStepResult, error) {
	d := resolveQualityDeps(deps)

	pkgPaths, err := d.resolvePackagePaths(patterns, moduleDir)
	if err != nil {
		return nil, fmt.Errorf("resolving packages for quality: %w", err)
	}
	if len(pkgPaths) == 0 {
		return nil, fmt.Errorf("no packages matched patterns %v", patterns)
	}

	gazeConfig := d.loadConfig(configDir, stderr)

	pkgPaths, err = loader.ExcludePackages(pkgPaths, moduleDir, gazeConfig.Exclude)
	if err != nil {
		return nil, err
	}
	if len(pkgPaths) == 0 {
		return nil, fmt.Errorf("no packages left for patterns %v after applying exclude", patterns)
	}

	// Hoist LoadModule out of the per-package loop — O(1) instead of O(n).
	modPkgs := d.resolveModulePkgs(moduleDir)

	var allReports []taxonomy.QualityReport
	var degradedPkgs []string
	var degradedDetails []taxonomy.SSADegradedPackage
	totalSkipped := 0
	var allSkippedNames []string
	for _, pkgPath := range pkgPaths {
		reports, degradedPkg, detail, skipped, skippedNames := runQualityForPackage(pkgPath, moduleDir, gazeConfig, modPkgs, stderr, deps...)
		if degradedPkg != "" {
			degradedPkgs = append(degradedPkgs, degradedPkg)
			degradedDetails = append(degradedDetails, detail)
		}
		allReports = append(allReports, reports...)
		totalSkipped += skipped
		allSkippedNames = append(allSkippedNames, skippedNames...)
	}

	// BuildPackageSummary aggregates report-level data only; skipped test
	// data and SSA degradation must be set post-hoc since skipped tests
	// don't produce QualityReport entries.
	summary := quality.BuildPackageSummary(allReports)
	summary.SkippedTests = totalSkipped
	summary.SkippedTestNames = allSkippedNames
	if len(degradedPkgs) > 0 {
		summary.SSADegraded = true
		summary.SSADegradedPackages = degradedPkgs
		summary.SSADegradedDetails = degradedDetails
		// Spec 041 T026: every attempted package degraded — count
		// equality against the post-exclude pkgPaths mirrors the
		// crap.Summary derivation (T025). Load failures produce no
		// degraded entry, so a partially loaded run keeps the flag
		// false; excluded or empty packages are not counted
		// (contracts/all-degraded.md).
		summary.SSAAllDegraded = len(degradedPkgs) == len(pkgPaths)
	}
	raw, err := cliutil.CaptureJSON(func(w io.Writer) error {
		return quality.WriteJSON(w, allReports, summary)
	})
	if err != nil {
		return nil, err
	}

	avgCov := 0
	if summary != nil {
		avgCov = int(summary.AverageContractCoverage)
	}
	return &qualityStepResult{
		JSON:                raw,
		AvgContractCoverage: intPtr(avgCov),
		SSADegraded:         len(degradedPkgs) > 0,
		SSADegradedPackages: degradedPkgs,
		SSADegradedDetails:  summary.SSADegradedDetails,
		SSAAllDegraded:      summary.SSAAllDegraded,
		SkippedTests:        totalSkipped,
		SkippedTestNames:    allSkippedNames,
	}, nil
}

// runQualityForPackage runs the quality pipeline on a single package.
// modPkgs should be pre-resolved by the caller (hoist LoadModule out of loops).
// Returns (nil, "", taxonomy.SSADegradedPackage{}, 0, nil) if the package
// has no tests or analysis fails.
// The second return value is the degraded package path (empty string
// if not degraded, package path if SSA construction failed).
// The third return value is the cause-bearing degraded entry (zero value
// when the package is not degraded), index-aligned with the second by
// construction (spec 041 R4, mirroring goprovider.analyzePackageCoverage).
// The fourth return value is the number of skipped test functions
// (tests where no target function could be resolved).
// The fifth return value is the names of skipped test functions.
func runQualityForPackage(
	pkgPath string,
	moduleDir string,
	gazeConfig *config.GazeConfig,
	modPkgs []*packages.Package,
	stderr io.Writer,
	deps ...qualityPipelineDeps,
) ([]taxonomy.QualityReport, string, taxonomy.SSADegradedPackage, int, []string) {
	d := resolveQualityDeps(deps)

	includeUnexported := loader.IsMainPkg(moduleDir, pkgPath)
	if includeUnexported {
		_, _ = fmt.Fprintf(stderr, "package main detected for %s, including unexported functions\n", pkgPath)
	}
	analysisOpts := analysis.Options{Dir: moduleDir, IncludeUnexported: includeUnexported}
	results, err := d.loadAndAnalyze(pkgPath, analysisOpts)
	if err != nil || len(results) == 0 {
		return nil, "", taxonomy.SSADegradedPackage{}, 0, nil
	}

	cfg := gazeConfig
	classified, err := d.classifyResults(results, pkgPath, moduleDir, cfg, modPkgs)
	if err != nil || len(classified) == 0 {
		return nil, "", taxonomy.SSADegradedPackage{}, 0, nil
	}

	testPkg, err := d.loadTestPkg(moduleDir, pkgPath)
	if err != nil {
		return nil, "", taxonomy.SSADegradedPackage{}, 0, nil
	}

	// ModuleDir lets Assess relativize absolute paths inside the sanitized
	// SSA-degradation cause (quality.SanitizeCause, spec 041 T017) — the
	// same wiring as goprovider.analyzePackageCoverage, so causes on this
	// path stay module-relative (contracts/cause-format.md).
	qualOpts := quality.Options{
		Stderr:    stderr,
		ModuleDir: moduleDir,
	}
	reports, summary, err := d.assess(classified, testPkg, qualOpts)
	if err != nil {
		return nil, "", taxonomy.SSADegradedPackage{}, 0, nil
	}

	skipped := 0
	var skippedNames []string
	if summary != nil {
		skipped = summary.SkippedTests
		skippedNames = summary.SkippedTestNames
	}
	if summary != nil && summary.SSADegraded {
		return reports, pkgPath, degradedDetail(pkgPath, summary), skipped, skippedNames
	}
	return reports, "", taxonomy.SSADegradedPackage{}, skipped, skippedNames
}

// unknownDegradedCause is the fallback cause when a degraded summary
// carries no sanitized cause. It mirrors quality.SanitizeCause's rule-5
// fallback (contracts/cause-format.md) and goprovider's identically named
// constant: the cause segment is always present, at least "unknown".
const unknownDegradedCause = "unknown"

// degradedDetail builds the index-aligned degraded entry for pkgPath from
// the cause quality.Assess captured and sanitized at degradation (T017):
// the entry's Package is always pkgPath — the same string appended to the
// step-level degraded package list — and its Cause comes from
// summary.SSADegradedDetails[0]. The cause is already sanitized at capture
// and is not re-sanitized here (single sanitization per
// contracts/cause-format.md); a degraded summary carrying no cause falls
// back to unknownDegradedCause so the entry stays non-empty by contract.
// Mirrors goprovider.degradedDetail (T018). summary MUST be non-nil.
func degradedDetail(pkgPath string, summary *taxonomy.PackageSummary) taxonomy.SSADegradedPackage {
	cause := unknownDegradedCause
	if len(summary.SSADegradedDetails) > 0 && summary.SSADegradedDetails[0].Cause != "" {
		cause = summary.SSADegradedDetails[0].Cause
	}
	return taxonomy.SSADegradedPackage{Package: pkgPath, Cause: cause}
}

// classifyStepResult holds the outputs of runClassifyStep.
type classifyStepResult struct {
	JSON        json.RawMessage
	Contractual int
	Ambiguous   int
	Incidental  int
}

// runClassifyStep runs classification on all matched packages and returns the JSON output
// alongside typed classification label counts.
//
// configDir anchors the .gaze.yaml load (classification thresholds) while
// every package load stays moduleDir (openspec
// analysis-root-config-from-invocation-dir, design D3, AR-FR-004).
func runClassifyStep(patterns []string, moduleDir, configDir string, stderr io.Writer, deps ...qualityPipelineDeps) (*classifyStepResult, error) {
	d := resolveQualityDeps(deps)

	// Use the first resolved package path for analysis + classify.
	pkgPaths, err := d.resolvePackagePaths(patterns, moduleDir)
	if err != nil {
		return nil, fmt.Errorf("resolving packages for classification: %w", err)
	}
	if len(pkgPaths) == 0 {
		return nil, fmt.Errorf("no packages matched patterns %v", patterns)
	}

	// Hoist LoadModule out of the per-package loop — O(1) instead of O(n).
	modPkgs := d.resolveModulePkgs(moduleDir)

	gazeConfig := d.loadConfig(configDir, stderr)
	var allResults []taxonomy.AnalysisResult

	for _, pkgPath := range pkgPaths {
		analysisOpts := analysis.Options{Dir: moduleDir, IncludeUnexported: loader.IsMainPkg(moduleDir, pkgPath)}
		results, err := d.loadAndAnalyze(pkgPath, analysisOpts)
		if err != nil || len(results) == 0 {
			continue
		}
		classified, err := d.classifyResults(results, pkgPath, moduleDir, gazeConfig, modPkgs)
		if err != nil {
			continue
		}
		allResults = append(allResults, classified...)
	}

	raw, err := cliutil.CaptureJSON(func(w io.Writer) error {
		return report.WriteJSON(w, allResults, "")
	})
	if err != nil {
		return nil, err
	}

	contractual, ambiguous, incidental := classify.CountLabels(allResults)
	return &classifyStepResult{
		JSON:        raw,
		Contractual: contractual,
		Ambiguous:   ambiguous,
		Incidental:  incidental,
	}, nil
}

// RunDocscanStep runs the documentation scanner and returns the JSON output.
// When sess is non-nil and initialized, it uses the external analyzer for
// language-aware documentation coverage analysis. When sess is nil, only
// the document scan is performed (no API coverage). ctx enables cancellation
// and timeout control for the analyzer invocation.
//
// configDir anchors the .gaze.yaml load (docscan settings) while the scan
// tree stays moduleDir (openspec
// analysis-root-config-from-invocation-dir, design D3, AR-FR-004).
func RunDocscanStep(ctx context.Context, moduleDir, configDir string, sess *adapter.Session, stderr io.Writer) (json.RawMessage, error) {
	cfg := config.LoadFromDir(configDir, stderr)
	scanOpts := docscan.ScanOptions{Config: cfg}

	docs, err := docscan.Scan(moduleDir, scanOpts)
	if err != nil {
		return nil, fmt.Errorf("docscan: %w", err)
	}

	var apiCoverage *apidoc.APICoverageReport
	if sess != nil {
		apiCoverage = runDocscanAnalyzer(ctx, moduleDir, sess, docs, stderr)
	}

	envelope := apidoc.DocscanEnvelope{
		Documents:   docs,
		APICoverage: apiCoverage,
	}
	return cliutil.CaptureJSON(func(w io.Writer) error {
		enc := json.NewEncoder(w)
		return enc.Encode(envelope)
	})
}

// runDocscanAnalyzer calls the external analyzer for doc_coverage and
// analyze data, then runs apidoc.Analyze. The caller-provided context
// enables cancellation and timeout control. Returns nil on any failure
// (graceful degradation with warning to stderr).
func runDocscanAnalyzer(ctx context.Context, moduleDir string, sess *adapter.Session, docs []docscan.DocumentFile, stderr io.Writer) *apidoc.APICoverageReport {
	// FetchDocscanData consolidates the DocCoverage + Analyze call
	// pattern shared with the CLI layer (cmd/gaze/main.go).
	//
	// The "./..." pattern is intentional: documentation coverage is
	// computed over the whole module's API surface (matching the CLI
	// docscan's module-scoped scan), not just the caller's package
	// pattern. CRAP/quality analyze the requested pattern; docscan
	// always reflects the full documented surface.
	data, err := sess.FetchDocscanData(ctx, moduleDir, []string{"./..."}, stderr)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "warning: %v for docscan, skipping API coverage\n", err)
		return nil
	}

	analyzerData := &apidoc.AnalyzerData{
		Functions:   data.Functions,
		DocCoverage: data.DocCoverage,
		Language:    sess.Language(),
	}

	report, err := apidoc.Analyze(docs, analyzerData)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "warning: apidoc.Analyze failed: %v\n", err)
		return nil
	}
	return report
}

// runClassifyResults runs the mechanical classification pipeline.
// moduleDir is the directory the target package loads in: it is passed
// to loader.Load so package resolution never depends on the process
// working directory (openspec analysis-root-argument, design D3).
// modPkgs must be pre-resolved by the caller via resolveModulePackages to
// avoid calling loader.LoadModule inside a per-package loop (O(n) → O(1)).
func runClassifyResults(
	results []taxonomy.AnalysisResult,
	pkgPath string,
	moduleDir string,
	cfg *config.GazeConfig,
	modPkgs []*packages.Package,
) ([]taxonomy.AnalysisResult, error) {
	targetResult, err := loader.Load(moduleDir, pkgPath)
	if err != nil {
		return nil, fmt.Errorf("loading target package for classification: %w", err)
	}

	clOpts := classify.Options{
		Config:         cfg,
		ModulePackages: modPkgs,
		TargetPkg:      targetResult.Pkg,
	}
	return classify.Classify(results, clOpts), nil
}

// resolveModulePackages loads all module packages from moduleDir for use in
// classification. Returns nil (not an error) if loading fails, so callers can
// degrade gracefully.
func resolveModulePackages(moduleDir string) []*packages.Package {
	if moduleDir == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return nil
		}
		root, findErr := loader.FindModuleRoot(cwd)
		if findErr != nil {
			return nil
		}
		moduleDir = root
	}
	modResult, err := loader.LoadModule(moduleDir)
	if err != nil {
		return nil
	}
	return modResult.Packages
}
