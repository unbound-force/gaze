// Package main implements the gaze CLI, a static analysis tool for
// Go that detects observable side effects and computes CRAP scores.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	charmlog "github.com/charmbracelet/log"
	"github.com/spf13/cobra"
	"github.com/unbound-force/gaze/v2/internal/adapter"
	"github.com/unbound-force/gaze/v2/internal/aireport"
	"github.com/unbound-force/gaze/v2/internal/analysis"
	"github.com/unbound-force/gaze/v2/internal/classify"
	"github.com/unbound-force/gaze/v2/internal/cliutil"
	"github.com/unbound-force/gaze/v2/internal/config"
	"github.com/unbound-force/gaze/v2/internal/crap"
	"github.com/unbound-force/gaze/v2/internal/diff"
	"github.com/unbound-force/gaze/v2/internal/docscan"
	"github.com/unbound-force/gaze/v2/internal/docscan/apidoc"
	"github.com/unbound-force/gaze/v2/internal/loader"
	"github.com/unbound-force/gaze/v2/internal/provider/goprovider"
	"github.com/unbound-force/gaze/v2/internal/quality"
	"github.com/unbound-force/gaze/v2/internal/report"
	"github.com/unbound-force/gaze/v2/internal/scaffold"
	"github.com/unbound-force/gaze/v2/internal/taxonomy"
	"golang.org/x/tools/go/packages"
)

// logger is the application-wide structured logger (writes to stderr).
var logger = charmlog.NewWithOptions(os.Stderr, charmlog.Options{
	ReportTimestamp: false,
})

// Set by build flags (-ldflags "-X main.version=... -X main.commit=... -X main.date=...").
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

func main() {
	root := &cobra.Command{
		Use:   "gaze",
		Short: "Gaze — test quality analysis via side effect detection",
		Long: `Gaze analyzes Go functions to detect observable side effects
and measures whether unit tests assert on all contractual changes
produced by their test targets.`,
		Version: version,
	}
	// Override the default version template to include commit and build date.
	root.SetVersionTemplate(
		fmt.Sprintf("gaze version %s (commit %s, built %s)\n", version, commit, date),
	)

	root.AddCommand(newAnalyzeCmd())
	root.AddCommand(newCrapCmd())
	root.AddCommand(newInitCmd())
	root.AddCommand(newQualityCmd())
	root.AddCommand(newReportCmd())
	root.AddCommand(newSchemaCmd())
	root.AddCommand(newDocscanCmd())
	root.AddCommand(newSelfCheckCmd())

	if err := root.Execute(); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// initParams holds the parsed flags for the init command.
type initParams struct {
	targetDir   string
	force       bool
	ci          bool
	gazeVersion string
	version     string
	stdout      io.Writer
}

// runInit is the extracted, testable body of the init command.
func runInit(p initParams) error {
	// The version override pins only the CI workflow's uses: reference;
	// without --ci it has no effect, so reject it rather than silently
	// ignoring a flag the user typed (design D4).
	if p.gazeVersion != "" && !p.ci {
		return fmt.Errorf("--gaze-version requires --ci: it pins the CI workflow scaffolding's version reference")
	}
	_, err := scaffold.Run(scaffold.Options{
		TargetDir:   p.targetDir,
		Force:       p.force,
		CI:          p.ci,
		GazeVersion: p.gazeVersion,
		Version:     p.version,
		Stdout:      p.stdout,
	})
	return err
}

// newInitCmd creates the "init" subcommand that scaffolds OpenCode
// agent and command files into the current directory. With --ci it
// additionally scaffolds the AI-report caller workflow.
func newInitCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Scaffold OpenCode agents and commands for Gaze",
		Long: `Initialize OpenCode integration in the current directory.

Creates .opencode/agents/ and .opencode/commands/ directories with
Gaze's quality reporting agent and commands. After running this,
you can use /gaze in OpenCode to generate quality reports.

With --ci, also writes .github/workflows/gaze-ai-report.yml: a
self-contained starter workflow that runs the test suite with coverage
and calls gaze's reusable AI-report workflow. CI scaffolding requires
a recognized project marker at the repository root (go.mod, package.json,
or pyproject.toml); when none is found, CI scaffolding is skipped
with a warning and the .opencode/ scaffolding proceeds.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			force, _ := cmd.Flags().GetBool("force")
			ci, _ := cmd.Flags().GetBool("ci")
			gazeVersion, _ := cmd.Flags().GetString("gaze-version")
			cwd, err := os.Getwd()
			if err != nil {
				return fmt.Errorf("getting working directory: %w", err)
			}
			return runInit(initParams{
				targetDir:   cwd,
				force:       force,
				ci:          ci,
				gazeVersion: gazeVersion,
				version:     version,
				stdout:      cmd.OutOrStdout(),
			})
		},
	}
	cmd.Flags().Bool("force", false, "Overwrite existing files")
	cmd.Flags().Bool("ci", false, "Also scaffold .github/workflows/gaze-ai-report.yml, a starter caller for gaze's reusable AI-report workflow")
	cmd.Flags().String("gaze-version", "", "Gaze release tag pinning the scaffolded CI workflow's uses: reference; validated as >= v2.3.0 for Go projects, >= v2.7.0 for Node/Python (the first release whose reusable workflow defines the analyzer inputs their templates pass); must be an existing release tag, since validation is offline and cannot prove a tag exists (requires --ci)")
	return cmd
}

// analyzeParams holds the parsed flags for the analyze command.
type analyzeParams struct {
	patterns               []string
	format                 string
	function               string
	includeUnexported      bool
	interactive            bool
	classify               bool
	verbose                bool
	configPath             string
	contractualThresh      int
	incidentalThresh       int
	maxCognitiveComplexity int
	cognitiveProvider      crap.CognitiveComplexityProvider
	stdout                 io.Writer
	stderr                 io.Writer
}

// loadConfig loads the GazeConfig from the given path, or — when path
// is empty — discovers `.gaze.yaml` starting from searchDir: the search
// walks up from searchDir to the enclosing Go module root
// (loader.FindModuleRoot) and loads `.gaze.yaml` from there, falling
// back to searchDir itself when no module root is found. searchDir is
// the directory the analysis runs in, so discovered config follows the
// analyzed tree rather than the invocation directory for these callers
// (the --analysis-root flag surface anchors its discovered config on
// the invocation directory instead — openspec
// analysis-root-config-from-invocation-dir, design D1, AR-FR-004);
// an empty searchDir degrades to the process working directory for
// callers that have not migrated. An explicit, non-empty path is opened as-is — resolved
// against the process working directory, never searchDir — so only
// discovery moves (AR-FR-005). CLI threshold overrides then apply: a
// threshold value of -1 means "not set" (use config/default). Any
// other value overrides the loaded config.
//
// Valid threshold values are in [1, 99]. The contractual threshold
// must be strictly greater than the incidental threshold to prevent
// degenerate classifications (e.g., contractual=0 would classify
// every side effect as contractual regardless of signal strength).
func loadConfig(path, searchDir string, contractualThresh, incidentalThresh int) (*config.GazeConfig, error) {
	if path == "" {
		configDir := searchDir
		if moduleRoot, findErr := loader.FindModuleRoot(searchDir); findErr == nil {
			configDir = moduleRoot
		}
		path = filepath.Join(configDir, ".gaze.yaml")
	}
	cfg, err := config.Load(path)
	if err != nil {
		return nil, err
	}
	if contractualThresh >= 0 {
		if contractualThresh < 1 || contractualThresh > 99 {
			return nil, fmt.Errorf(
				"--contractual-threshold=%d is invalid: must be in [1, 99]",
				contractualThresh,
			)
		}
		cfg.Classification.Thresholds.Contractual = contractualThresh
	}
	if incidentalThresh >= 0 {
		if incidentalThresh < 1 || incidentalThresh > 99 {
			return nil, fmt.Errorf(
				"--incidental-threshold=%d is invalid: must be in [1, 99]",
				incidentalThresh,
			)
		}
		cfg.Classification.Thresholds.Incidental = incidentalThresh
	}
	// Validate the final thresholds are coherent.
	if cfg.Classification.Thresholds.Contractual <= cfg.Classification.Thresholds.Incidental {
		// Produce an actionable error that tells the user where the bad
		// values came from: CLI flags, the config file, or both.
		source := fmt.Sprintf("config file %s", path)
		if contractualThresh >= 0 || incidentalThresh >= 0 {
			source = "--contractual-threshold / --incidental-threshold flags"
			if contractualThresh >= 0 && incidentalThresh < 0 {
				source = "--contractual-threshold flag"
			} else if incidentalThresh >= 0 && contractualThresh < 0 {
				source = "--incidental-threshold flag"
			}
		}
		return nil, fmt.Errorf(
			"contractual threshold (%d) must be greater than incidental threshold (%d); "+
				"check %s",
			cfg.Classification.Thresholds.Contractual,
			cfg.Classification.Thresholds.Incidental,
			source,
		)
	}
	return cfg, nil
}

// runAnalyze is the extracted, testable body of the analyze command.
func runAnalyze(p analyzeParams) error {
	if err := cliutil.ValidateFormat(p.format, "html"); err != nil {
		return err
	}

	// Resolve package patterns to concrete package paths.
	moduleDir, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("getting working directory: %w", err)
	}

	pkgPaths, err := loader.ResolvePackagePaths(p.patterns, moduleDir, p.stderr)
	if err != nil {
		return fmt.Errorf("resolving package patterns: %w", err)
	}
	if len(pkgPaths) == 0 {
		return fmt.Errorf("no packages found for patterns %v", p.patterns)
	}

	// --verbose implies --classify.
	if p.verbose {
		p.classify = true
	}

	// Pre-load config and module packages once (shared across all packages).
	var cfg *config.GazeConfig
	var modPkgs []*packages.Package
	if p.classify {
		contractualThresh := p.contractualThresh
		if contractualThresh == 0 {
			contractualThresh = -1
		}
		incidentalThresh := p.incidentalThresh
		if incidentalThresh == 0 {
			incidentalThresh = -1
		}
		var cfgErr error
		cfg, cfgErr = loadConfig(p.configPath, moduleDir, contractualThresh, incidentalThresh)
		if cfgErr != nil {
			return fmt.Errorf("loading config: %w", cfgErr)
		}

		// Load module once for caller/interface analysis.
		logger.Info("loading module packages for classification")
		modResult, modErr := loader.LoadModule(moduleDir)
		if modErr != nil {
			logger.Warn("module loading failed; caller/interface signals degraded", "err", modErr)
		} else {
			modPkgs = modResult.Packages
		}
	}

	var allResults []taxonomy.AnalysisResult
	for _, pkgPath := range pkgPaths {
		opts := analysis.Options{
			Dir:               moduleDir,
			IncludeUnexported: p.includeUnexported,
			FunctionFilter:    p.function,
			Version:           version,
		}
		autoDetectMainPkg(moduleDir, pkgPath, &opts.IncludeUnexported)

		logger.Info("analyzing package", "pkg", pkgPath)
		results, loadErr := analysis.LoadAndAnalyze(pkgPath, opts)
		if loadErr != nil {
			return loadErr
		}

		// Classify per package — each package needs its own target
		// package AST for accurate classification signals.
		if p.classify && len(results) > 0 {
			classified, clErr := runClassify(results, pkgPath, moduleDir, cfg, p.verbose, modPkgs)
			if clErr != nil {
				return fmt.Errorf("classification of %s: %w", pkgPath, clErr)
			}
			results = classified
		}

		allResults = append(allResults, results...)
	}

	if len(allResults) == 0 && p.function != "" {
		return fmt.Errorf("function %q not found in packages %v", p.function, p.patterns)
	}

	// Cognitive complexity gate (spec: --max-cognitive-complexity on analyze).
	// Exit 1 when any analyzed function's cognitive complexity exceeds the
	// threshold; flag absent (0) has no exit-code effect. Runs before the
	// empty-results early return so the gate cannot silently pass when no
	// functions were reported (e.g. exported-only default on an unexported
	// package).
	if p.maxCognitiveComplexity > 0 {
		moduleRoot := moduleDir
		if root, findErr := loader.FindModuleRoot(moduleDir); findErr == nil {
			moduleRoot = root
		}
		provider := p.cognitiveProvider
		if provider == nil {
			provider = goprovider.NewCognitiveComplexityProvider()
		}
		stats, ccErr := provider.Analyze(p.patterns, moduleRoot)
		if ccErr != nil {
			return fmt.Errorf("computing cognitive complexity: %w", ccErr)
		}
		if len(stats) == 0 {
			return fmt.Errorf("cognitive complexity unavailable; cannot enforce maximum %d (no functions measured)", p.maxCognitiveComplexity)
		}
		var exceeded []string
		for _, st := range stats {
			if st.CognitiveComplexity > p.maxCognitiveComplexity {
				exceeded = append(exceeded,
					fmt.Sprintf("%s.%s (%d)", st.Package, st.Function, st.CognitiveComplexity))
			}
		}
		if len(exceeded) > 0 {
			return fmt.Errorf("cognitive complexity exceeds maximum %d for %d function(s): %s",
				p.maxCognitiveComplexity, len(exceeded), strings.Join(exceeded, ", "))
		}
		_, _ = fmt.Fprintf(p.stderr, "cognitive complexity: PASS (max %d)\n", p.maxCognitiveComplexity)
	}

	if len(allResults) == 0 {
		logger.Warn("no functions found to analyze")
		return nil
	}

	logger.Info("analysis complete", "functions", len(allResults))

	if p.interactive {
		return runInteractiveAnalyze(allResults)
	}

	switch p.format {
	case "json":
		return report.WriteJSON(p.stdout, allResults, version)
	case "html":
		return report.WriteHTML(p.stdout, allResults, version)
	default:
		textOpts := report.TextOptions{
			Classify: p.classify,
			Verbose:  p.verbose,
		}
		return report.WriteTextOptions(p.stdout, allResults, textOpts)
	}
}

// runClassify runs the mechanical classification pipeline on
// analysis results and returns classified results. It adds a
// metadata warning noting that document-enhanced classification
// is not applied (the gaze-reporter agent handles that in full mode).
//
// moduleDir is the directory the target package loads in: it is
// passed to loader.Load so package resolution never depends on the
// process working directory (openspec analysis-root-argument, design
// D3).
//
// When modPkgs is non-nil, it is used directly for caller/interface
// analysis. When nil, the module is loaded from the working directory.
func runClassify(
	results []taxonomy.AnalysisResult,
	pkgPath string,
	moduleDir string,
	cfg *config.GazeConfig,
	verbose bool,
	modPkgs []*packages.Package,
) ([]taxonomy.AnalysisResult, error) {
	// Load the target package for AST access.
	targetResult, err := loader.Load(moduleDir, pkgPath)
	if err != nil {
		return nil, fmt.Errorf("loading target package: %w", err)
	}

	// Load the module for caller/interface analysis if not provided.
	if modPkgs == nil {
		logger.Info("loading module packages for classification")
		cwd, cwdErr := os.Getwd()
		if cwdErr != nil {
			logger.Debug("could not determine working directory for module load", "err", cwdErr)
			cwd = ""
		}
		moduleRoot := cwd
		if cwd != "" {
			if root, findErr := loader.FindModuleRoot(cwd); findErr == nil {
				moduleRoot = root
			} else {
				logger.Warn("could not find module root; classification signals may be degraded", "err", findErr)
			}
		}
		modResult, modErr := loader.LoadModule(moduleRoot)
		if modErr != nil {
			logger.Warn("module loading failed; caller/interface signals degraded", "err", modErr)
		} else {
			modPkgs = modResult.Packages
		}
	}

	clOpts := classify.Options{
		Config:         cfg,
		ModulePackages: modPkgs,
		TargetPkg:      targetResult.Pkg,
		Verbose:        verbose,
	}

	classified := classify.Classify(results, clOpts)

	// Add a warning to each result noting mechanical-only mode.
	for i := range classified {
		classified[i].Metadata.Warnings = append(
			classified[i].Metadata.Warnings,
			"classification: mechanical signals only; "+
				"run /gaze in full mode for document-enhanced results",
		)
	}

	return classified, nil
}

func newAnalyzeCmd() *cobra.Command {
	var (
		function               string
		format                 string
		includeUnexported      bool
		interactive            bool
		classifyFlag           bool
		verboseFlag            bool
		configPath             string
		contractualThresh      int
		incidentalThresh       int
		maxCognitiveComplexity int
	)

	cmd := &cobra.Command{
		Use:   "analyze [packages...]",
		Short: "Analyze side effects of Go functions",
		Long: `Analyze one or more Go packages and report all observable side
effects each function produces. Accepts multiple package patterns
including ./... wildcards.

Use --classify to attach contractual classification (mechanical signals).
Use /gaze in OpenCode (full mode) for document-enhanced classification.`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			return runAnalyze(analyzeParams{
				patterns:               args,
				format:                 format,
				function:               function,
				includeUnexported:      includeUnexported,
				interactive:            interactive,
				classify:               classifyFlag,
				verbose:                verboseFlag,
				configPath:             configPath,
				contractualThresh:      contractualThresh,
				incidentalThresh:       incidentalThresh,
				maxCognitiveComplexity: maxCognitiveComplexity,
				stdout:                 os.Stdout,
				stderr:                 os.Stderr,
			})
		},
	}

	cmd.Flags().StringVarP(&function, "function", "f", "",
		"analyze a specific function (default: all exported)")
	cmd.Flags().StringVar(&format, "format", "text",
		"output format: text, json, or html")
	cmd.Flags().BoolVar(&includeUnexported, "include-unexported", false,
		"include unexported functions")
	cmd.Flags().BoolVarP(&interactive, "interactive", "i", false,
		"launch interactive TUI for browsing results")
	cmd.Flags().BoolVar(&classifyFlag, "classify", false,
		"classify side effects as contractual, incidental, or ambiguous")
	cmd.Flags().BoolVarP(&verboseFlag, "verbose", "v", false,
		"print full signal breakdown (implies --classify)")
	cmd.Flags().StringVar(&configPath, "config", "",
		"path to .gaze.yaml config file (default: search CWD)")
	cmd.Flags().IntVar(&contractualThresh, "contractual-threshold", -1,
		"override contractual confidence threshold (default: from config or 80)")
	cmd.Flags().IntVar(&incidentalThresh, "incidental-threshold", -1,
		"override incidental confidence threshold (default: from config or 50)")

	cmd.Flags().IntVar(&maxCognitiveComplexity, "max-cognitive-complexity", 0,
		"fail if any function's cognitive complexity exceeds this (0 = no limit)")

	return cmd
}

// crapParams holds the parsed flags for the crap command.
type crapParams struct {
	patterns               []string
	format                 string
	opts                   crap.Options
	maxCrapload            int
	maxGazeCrapload        int
	maxCognitiveComplexity int
	moduleDir              string
	aiMapper               string
	aiMapperModel          string
	baselinePath           string
	baselineRoot           string
	analysisRoot           string
	analyzerFlag           string
	languageFlag           string
	gateOnChange           string
	stdout                 io.Writer
	stderr                 io.Writer

	// baselineRegressions is the raw --baseline-regressions value:
	// "all" (the default; empty means the same) fails a baseline
	// comparison on every regression, "over-threshold" only on a
	// regression whose worsened metric ends above its threshold.
	// runCrap validates it before any analysis runs.
	baselineRegressions string

	// analysisRootSet is true when --analysis-root was explicitly provided
	// on the command line (via cmd.Flags().Changed). An omitted flag keeps
	// the cwd-seeded moduleDir byte-identical to before the flag existed;
	// an explicitly set value — including an explicitly empty one — is
	// resolved and validated by runCrap pre-flight (AR-FR-001, design D2).
	analysisRootSet bool

	// configDir anchors discovered configuration — the exclude list, the
	// auto-detected baseline, and the baseline comparison settings — when
	// --analysis-root redirects the analysis (openspec
	// analysis-root-config-from-invocation-dir, design D3, AR-FR-004).
	// runCrap derives it from the pre-root moduleDir seed — the invocation
	// working directory — via invocationConfigDir before the resolved root
	// overwrites the seed; the Go-native path then defaults an empty value
	// to the narrowed moduleDir right before its consumers. Zero value
	// therefore means "use moduleDir exactly as today": flag-omitted runs
	// and directly constructed test params keep pre-flag behavior
	// byte-for-byte, and tests inject the invocation side through the
	// moduleDir seed instead of this field (design D1's empty-string
	// sentinel, the GitDiffer.Dir pattern).
	configDir string

	// thresholdSet is true when any threshold flag was explicitly
	// provided on the command line (via cmd.Flags().Changed). Used
	// by the zero-result gate (#116): when thresholds are set but
	// no functions were analyzed, runCrap returns an error instead
	// of silently passing.
	thresholdSet bool

	// analyzeFunc overrides crap.Analyze for testing.
	// When nil, the production crap.Analyze is called.
	analyzeFunc func([]string, string, crap.Options) (*crap.Report, error)

	// contractProvider overrides the production GoContractCoverageProvider
	// for testing. When non-nil, it is set on opts.ContractCoverageProvider
	// before calling crap.Analyze. When nil and no provider is already set,
	// the production GoContractCoverageProvider is constructed.
	contractProvider crap.ContractCoverageProvider

	// differ overrides the production git differ for testing. When nil,
	// runCrap constructs a diff.GitDiffer for change-gate evaluation.
	differ diff.Differ
}

func newSchemaCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "schema",
		Short: "Print the JSON Schema for Gaze analysis output",
		Long: `Print the JSON Schema (Draft 2020-12) that documents the
structure of gaze analyze --format=json output. Useful for
validating output or generating client types.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, err := fmt.Fprintln(cmd.OutOrStdout(), report.Schema)
			return err
		},
	}
}

// validateCrapParams runs runCrap's pre-flight flag validation: the
// output format, and the --baseline-regressions scope, which is
// canonicalized into p before any analysis runs so the Go-native and
// external-analyzer comparison paths read the same scope. The
// validation branches live in a helper rather than inline in runCrap
// so runCrap's complexity, and with it its CRAP score, stays flat as
// flag validation grows.
func validateCrapParams(p *crapParams) error {
	if err := cliutil.ValidateFormat(p.format, "html"); err != nil {
		return err
	}
	scope, err := crap.ParseRegressionScope(p.baselineRegressions)
	if err != nil {
		return fmt.Errorf("--baseline-regressions: %w", err)
	}
	p.baselineRegressions = string(scope)
	return nil
}

// runCrap is the extracted, testable body of the crap command.
func runCrap(p crapParams) error {
	if err := validateCrapParams(&p); err != nil {
		return err
	}

	// Resolve the analysis root (design D2, AR-FR-001/002): an explicitly
	// set --analysis-root is validated and canonicalized pre-flight and
	// replaces the working-directory seed p.moduleDir carries from
	// newCrapCmd, so the module-root narrowing below, contract-coverage
	// prebuild, and crap.Analyze all start from the root — and the
	// external-analyzer session receives it in place of the working
	// directory. Discovered configuration anchors the other way (openspec
	// analysis-root-config-from-invocation-dir, design D3, AR-FR-004):
	// the config dir is derived from the pre-root seed — the invocation
	// directory — before the root overwrites it, so the exclude load,
	// baseline auto-detect, and the baseline comparison settings are read
	// from the invocation side and a .gaze.yaml at the root is never
	// consulted. An omitted flag runs none of this code: the cwd seed
	// flows on byte-identically to before the flag existed, and moduleDir
	// stays the injection seam for directly constructed test params.
	if p.analysisRootSet {
		root, err := resolveAnalysisRoot(p.analysisRoot, p.analysisRootSet, p.stderr)
		if err != nil {
			return err
		}
		p.configDir, err = invocationConfigDir(p.moduleDir, p.analyzerFlag != "" || p.languageFlag != "")
		if err != nil {
			return err
		}
		p.moduleDir = root
	}

	// External analyzer path: when --analyzer or --language is set,
	// use the external protocol adapter instead of Go providers.
	// --language alone triggers tier-3 PATH-convention discovery
	// (gaze-analyzer-<language>), matching runDocscan.
	// Design decision D12: deferred for `gaze analyze`.
	if p.analyzerFlag != "" || p.languageFlag != "" {
		return runCrapWithExternalAnalyzer(p)
	}

	// Resolve Go module root for Go-native analysis.
	// Skip when analyzeFunc is overridden (test stubs control their own paths).
	if p.analyzeFunc == nil {
		moduleDir, err := loader.FindModuleRoot(p.moduleDir)
		if err != nil {
			return fmt.Errorf("finding module root: %w", err)
		}
		p.moduleDir = moduleDir
	}

	// Resolve the effective config dir once (design D1's empty-string
	// sentinel): a flag-set run holds the invocation-side derivation in
	// p.configDir; an omitted run left it empty and defaults to the
	// narrowed moduleDir, keeping config discovery byte-identical to
	// today. Every Go-native config consumer below reads p.configDir;
	// only where config is read from moves — the exclude patterns still
	// match analysis-root-relative paths.
	if p.configDir == "" {
		p.configDir = p.moduleDir
	}

	// Apply the analyzer-wide exclude list from .gaze.yaml unless the
	// caller already set one.
	if p.opts.Exclude == nil {
		p.opts.Exclude = config.LoadFromDir(p.configDir, p.stderr).Exclude
	}

	// Wire the quality pipeline to provide contract coverage for
	// GazeCRAP scoring via ContractCoverageProvider. This is
	// best-effort: if quality analysis fails for any package,
	// GazeCRAP falls back to unavailable.
	if err := p.wireContractCoverage(); err != nil {
		return err
	}

	// Wire the Go cognitive complexity provider (Go-native path only).
	// The external-analyzer path wires its own provider (or leaves it
	// nil for graceful degradation) in wireExternalProviders.
	if p.opts.CognitiveComplexityProvider == nil {
		p.opts.CognitiveComplexityProvider = goprovider.NewCognitiveComplexityProvider()
	}

	p.opts.CognitiveComplexityThreshold = p.maxCognitiveComplexity

	logger.Info("computing CRAP scores", "patterns", p.patterns)

	analyze := p.analyzeFunc
	if analyze == nil {
		analyze = crap.Analyze
	}
	rpt, err := analyze(p.patterns, p.moduleDir, p.opts)
	if err != nil {
		return err
	}

	logger.Info("analysis complete", "functions", len(rpt.Scores))

	// Zero-result gate (#116): when threshold flags are set but no
	// functions were analyzed, return an error. A CI gate that passes
	// when nothing was measured provides false assurance — the user
	// likely misconfigured the package pattern. Without thresholds,
	// warn and continue (exploratory/interactive use).
	if len(rpt.Scores) == 0 {
		if p.thresholdSet {
			return fmt.Errorf("no functions analyzed — cannot evaluate thresholds (check package patterns)")
		}
		_, _ = fmt.Fprintln(p.stderr, "warning: no functions analyzed")
	}

	// FR-015: Warn when GazeCRAP is unavailable. GazeCRAP requires
	// contract coverage data from `gaze quality`. If no
	// ContractCoverageFunc was provided, GazeCRAP fields are nil.
	if rpt.Summary.GazeCRAPload == nil {
		_, _ = fmt.Fprintln(p.stderr,
			"note: GazeCRAP unavailable — run 'gaze quality' to compute contract coverage")
	}

	// Resolve baseline path and run comparison (D4). baselineRoot
	// carries the --baseline-root migration affordance for relocated
	// checkouts (issue #330, design D4). The baseline resolves from the
	// invocation-side config dir (design D4 of
	// analysis-root-config-from-invocation-dir) while reconciliation
	// stays anchored to the analysis moduleDir.
	comparisonResult, baselineErr := resolveBaselineAndCompare(
		p.baselinePath, p.baselineRoot, p.moduleDir, p.configDir, p.stderr, rpt,
		crap.RegressionScope(p.baselineRegressions))
	if baselineErr != nil {
		return baselineErr
	}

	// Compute change gate if --gate-on-change is set.
	var changeGateResult *crap.ChangeGateResult
	if p.gateOnChange != "" {
		differ := p.differ
		if differ == nil {
			// Design D6: when --analysis-root was explicitly set, run the
			// gate's git diff inside the analysis root (p.moduleDir holds
			// the module root resolved from it), so the gate compares the
			// analyzed tree — a cwd-bound diff would compare the invocation
			// tree's paths against score paths relativized against the
			// analysis root, silently wrong gate results. Flag-omitted runs
			// keep the empty Dir (process working directory), byte-identical
			// to before the flag existed.
			if p.analysisRootSet {
				differ = &diff.GitDiffer{Dir: p.moduleDir}
			} else {
				differ = &diff.GitDiffer{}
			}
		}
		diffOutput, err := differ.Diff(p.gateOnChange)
		if err != nil {
			return err
		}
		fileChanges := diff.Parse(diffOutput)
		changeGateResult = crap.EvaluateChangeGate(
			rpt.Scores, fileChanges,
			p.opts.CRAPThreshold, p.opts.GazeCRAPThreshold)
	}

	// Write output and CI summary.
	if err := writeCrapOutputAndSummary(
		p.stdout, p.stderr, p.format, rpt, comparisonResult,
		changeGateResult,
		p.maxCrapload, p.maxGazeCrapload, p.maxCognitiveComplexity); err != nil {
		return err
	}

	// Evaluate gates: baseline regression then CI thresholds (D7).
	if err := evaluateCrapGates(rpt, comparisonResult, p.stderr,
		p.maxCrapload, p.maxGazeCrapload, p.maxCognitiveComplexity); err != nil {
		return err
	}

	// Change gate: evaluate after other gates.
	if changeGateResult != nil && !changeGateResult.Passed {
		_, _ = fmt.Fprintf(p.stderr, "change gate: FAIL (%d/%d changed functions exceed CRAP or GazeCRAP threshold)\n",
			changeGateResult.Summary.Failed, changeGateResult.Summary.Total)
		return fmt.Errorf("change gate failed: %d/%d changed functions exceed CRAP or GazeCRAP threshold",
			changeGateResult.Summary.Failed, changeGateResult.Summary.Total)
	}

	return nil
}

// wireContractCoverage installs the contract-coverage provider on p.opts
// for GazeCRAP scoring, then prebuilds it via
// goprovider.PrebuildContractCoverage so the SSA-degradation details its
// Build stashed reach p.opts.SSADegradedDetails and its all-degraded
// derivation reaches p.opts.SSAAllDegraded before crap.Analyze reads
// them (spec 041, R4 Options path; T025). Analyze consumes the replay
// provider, so the quality pipeline still runs exactly once.
//
// Prebuild runs on the production path (analyzeFunc nil, where
// crap.Analyze will call Build) and for injected providers, but is
// skipped when a stub analyzeFunc is paired with the production
// provider: stub tests never reach Analyze and must not pay for a real
// quality-pipeline Build.
func (p *crapParams) wireContractCoverage() error {
	if p.opts.ContractCoverageProvider == nil {
		if p.contractProvider != nil {
			// Test override — use the injected provider.
			p.opts.ContractCoverageProvider = p.contractProvider
		} else {
			// Production path — construct GoContractCoverageProvider.
			var aiMapperFn quality.AIMapperFunc
			if p.aiMapper != "" {
				var aiErr error
				aiMapperFn, aiErr = buildAIMapperFunc(p.aiMapper, p.aiMapperModel)
				if aiErr != nil {
					return aiErr
				}
			}
			provider := goprovider.NewContractCoverageProvider(
				p.stderr, aiMapperFn,
			)
			// Discovered configuration anchors on the invocation side
			// (openspec analysis-root-config-from-invocation-dir, design
			// D3, AR-FR-004): the quality pipeline the provider runs
			// reads .gaze.yaml from p.configDir — the invocation-derived
			// config dir when --analysis-root is set, the narrowed
			// moduleDir otherwise (runCrap's sentinel above) — while
			// PrebuildContractCoverage below keeps passing p.moduleDir
			// as the analysis root, so every package load stays
			// root-anchored.
			provider.ConfigDir = p.configDir
			p.opts.ContractCoverageProvider = provider
		}
	}
	if p.analyzeFunc == nil || p.contractProvider != nil {
		p.opts.ContractCoverageProvider, p.opts.SSADegradedDetails, p.opts.SSAAllDegraded = goprovider.PrebuildContractCoverage(
			p.opts.ContractCoverageProvider, p.patterns, p.moduleDir)
	}
	return nil
}

// runCrapWithExternalAnalyzer runs the CRAP pipeline using an
// external analyzer binary via the JSON-RPC protocol. The analyzer
// provides complexity, coverage, and optionally contract coverage
// data instead of the Go-specific providers.
//
// Design decision D5: Three-tier discovery (CLI flag → config → PATH).
// Design decision D12: Only crap/quality/report use this path.
func runCrapWithExternalAnalyzer(p crapParams) error {
	// Validate flag combinations: --gate-on-change is a Go-specific
	// feature (it parses git diff of Go source files) and is
	// incompatible with external analyzers.
	if p.gateOnChange != "" {
		return fmt.Errorf("--gate-on-change is not supported with --analyzer or --language; " +
			"the change gate requires a git diff of Go source files")
	}
	// Resolve the config dir from the empty-string sentinel (design D1
	// of analysis-root-config-from-invocation-dir): a flag-set run
	// holds the invocation-side derivation in p.configDir — runCrap
	// derived it from the pre-root moduleDir seed, the raw invocation
	// directory (external paths read <invocation dir>/.gaze.yaml
	// directly, design D2), before overwriting that seed with the
	// root. An omitted run left it empty and defaults to p.moduleDir —
	// the un-narrowed working-directory seed, since the external path
	// never runs the Go module-root narrowing — keeping config
	// discovery byte-identical to before the flag existed. The session
	// root stays p.moduleDir, the resolved analysis root, so the
	// root_path forwarding is untouched (AR-FR-006).
	configDir := p.configDir
	if configDir == "" {
		configDir = p.moduleDir
	}
	p.configDir = configDir
	session, providers, err := initExternalSession(
		p.analyzerFlag, p.languageFlag, p.moduleDir, configDir, p.patterns, p.stderr)
	if err != nil {
		return err
	}
	defer func() { _ = session.Close() }()

	wireExternalProviders(&p.opts, providers)
	p.opts.CognitiveComplexityThreshold = p.maxCognitiveComplexity

	analyze := p.analyzeFunc
	if analyze == nil {
		analyze = crap.Analyze
	}
	rpt, err := analyze(p.patterns, p.moduleDir, p.opts)
	if err != nil {
		return err
	}

	return finishExternalCrapReport(p, rpt)
}

// finishExternalCrapReport handles post-analysis output, baseline
// comparison, and threshold checking for external analyzer CRAP
// results.
//
// Only an explicit --baseline is compared here: the Go-native path also
// auto-detects .gaze/baseline.json, but external-analyzer runs never
// did, and starting to would silently turn a passing run into a
// failing one for any project that happens to carry that file. The
// comparison then goes through the same writers and gate ordering as
// the Go-native path (baseline gate before thresholds, D7), so the PR
// gate workflow judges Python and TypeScript repositories by the same
// rule. p.configDir holds the config dir runCrapWithExternalAnalyzer
// resolved, so the comparison settings come from the same .gaze.yaml
// as the analyzer discovery.
func finishExternalCrapReport(p crapParams, rpt *crap.Report) error {
	if len(rpt.Scores) == 0 && p.thresholdSet {
		return fmt.Errorf("no functions analyzed — cannot evaluate thresholds (check package patterns)")
	}
	emitExternalCrapNotes(p.stderr, rpt)

	var comparison *crap.ComparisonResult
	if p.baselinePath != "" {
		var err error
		comparison, err = loadAndCompare(p.baselinePath, true, p.baselineRoot, rpt,
			p.moduleDir, p.configDir, p.stderr, crap.RegressionScope(p.baselineRegressions))
		if err != nil {
			return err
		}
	}

	if err := writeCrapOutputAndSummary(p.stdout, p.stderr, p.format, rpt, comparison, nil,
		p.maxCrapload, p.maxGazeCrapload, p.maxCognitiveComplexity); err != nil {
		return err
	}
	return evaluateCrapGates(rpt, comparison, p.stderr,
		p.maxCrapload, p.maxGazeCrapload, p.maxCognitiveComplexity)
}

// initExternalSession discovers, spawns, and initializes an external
// analyzer session. Returns the session (caller must Close) and
// the constructed providers.
//
// The two directory parameters split what a single moduleDir used to
// anchor (openspec/changes/analysis-root-config-from-invocation-dir,
// design D3): moduleDir roots the session — it is forwarded as the
// analyzer's root_path and the test_mapping root argument (AR-FR-006) —
// while configDir anchors discovered configuration: the .gaze.yaml in
// configDir supplies the analyzer command (tier-2 discovery) and the
// exclude list (AR-FR-004). Callers following the invocation directory
// pass its derivation here; callers outside the --analysis-root flag
// surface pass the same dir twice, preserving the pre-split behavior.
func initExternalSession(
	analyzerFlag, languageFlag, moduleDir, configDir string,
	patterns []string, stderr io.Writer,
) (*adapter.Session, *adapter.Providers, error) {
	cfg := config.LoadFromDir(configDir, stderr)
	binary, args, err := adapter.Discover(analyzerFlag, languageFlag, cfg)
	if err != nil {
		return nil, nil, fmt.Errorf("discovering analyzer: %w", err)
	}
	if binary == "" {
		if analyzerFlag != "" {
			return nil, nil, fmt.Errorf("analyzer %q not found", analyzerFlag)
		}
		return nil, nil, fmt.Errorf("no analyzer found for language %q", languageFlag)
	}

	session := adapter.NewSession(binary, args, moduleDir, patterns, stderr, cfg)
	providers, err := session.Initialize()
	if err != nil {
		_ = session.Close()
		return nil, nil, fmt.Errorf("initializing analyzer: %w", err)
	}

	_, _ = fmt.Fprintf(stderr, "Using external analyzer: %s (language: %s)\n",
		providers.AnalyzerName, providers.Language)
	return session, providers, nil
}

// wireExternalProviders sets external provider adapters on crap.Options.
func wireExternalProviders(opts *crap.Options, providers *adapter.Providers) {
	opts.ComplexityProvider = providers.Complexity
	opts.LineCoverageProvider = providers.LineCoverage
	if providers.ContractCoverage != nil {
		opts.ContractCoverageProvider = providers.ContractCoverage
	}
	if providers.CognitiveComplexity != nil {
		opts.CognitiveComplexityProvider = providers.CognitiveComplexity
	}
	opts.Exclude = providers.Exclude
}

// emitExternalCrapNotes writes informational notes about external
// analyzer CRAP results to stderr.
func emitExternalCrapNotes(stderr io.Writer, rpt *crap.Report) {
	if len(rpt.Scores) == 0 {
		_, _ = fmt.Fprintln(stderr, "warning: no functions analyzed")
	}
	if rpt.Summary.GazeCRAPload == nil {
		_, _ = fmt.Fprintln(stderr,
			"note: GazeCRAP unavailable — analyzer does not support test_mapping")
	}
}

// writeCrapReport outputs the CRAP report in the requested format.
func writeCrapReport(w io.Writer, format string, rpt *crap.Report, cgr *crap.ChangeGateResult) error {
	switch format {
	case "json":
		if cgr != nil {
			return crap.WriteJSONWithChangeGate(w, rpt, cgr)
		}
		return crap.WriteJSON(w, rpt)
	case "html":
		return crap.WriteHTML(w, rpt)
	default:
		return crap.WriteText(w, rpt)
	}
}

func writeChangeGateText(w io.Writer, cgr *crap.ChangeGateResult) {
	if cgr.Summary.Total == 0 {
		_, _ = fmt.Fprintln(w, "\n--- Changed Functions ---")
		_, _ = fmt.Fprintln(w, "  No changed functions detected.")
		return
	}
	_, _ = fmt.Fprintln(w)
	_, _ = fmt.Fprintln(w, "--- Changed Functions ---")
	status := "PASS"
	if !cgr.Passed {
		status = "FAIL"
	}
	_, _ = fmt.Fprintf(w, "  %d total, %d passed, %d failed [%s]\n",
		cgr.Summary.Total, cgr.Summary.Passed, cgr.Summary.Failed, status)
	for _, cf := range cgr.ChangedFunctions {
		marker := "  "
		if !cf.Passed {
			marker = "* "
		}
		_, _ = fmt.Fprintf(w, "  %s%-40s  CRAP: %.1f",
			marker, cf.Function, cf.CRAP)
		if cf.GazeCRAP != nil {
			_, _ = fmt.Fprintf(w, "  GazeCRAP: %.1f", *cf.GazeCRAP)
		}
		if !cf.Passed {
			_, _ = fmt.Fprintf(w, "  [FAIL]")
		}
		_, _ = fmt.Fprintln(w)
	}
}

// writeCrapComparisonReport outputs the comparison report in the
// requested format.
func writeCrapComparisonReport(w io.Writer, format string, result *crap.ComparisonResult, cgr *crap.ChangeGateResult) error {
	switch format {
	case "json":
		return crap.WriteComparisonJSON(w, result, cgr)
	case "html":
		return crap.WriteComparisonHTML(w, result)
	default:
		return crap.WriteComparisonText(w, result)
	}
}

// resolveBaselinePath determines the baseline file path using the
// D4 detection order: explicit flag → config file → default path.
// configDir anchors the last two (openspec
// analysis-root-config-from-invocation-dir, design D4, AR-FR-004): the
// baseline.file key is looked up in <configDir>/.gaze.yaml and the
// default candidate is <configDir>/.gaze/baseline.json — the
// invocation-side config dir when --analysis-root is set, the analysis
// moduleDir when the flag is omitted (runCrap passes the same value
// both steps consumed before the config dir existed). Returns the path
// and whether it was explicitly specified (via --baseline flag). Empty
// path means no baseline available.
func resolveBaselinePath(flagPath, configDir string, stderr io.Writer) (string, bool) {
	if flagPath != "" {
		return flagPath, true
	}

	// Config file baseline.file setting (non-default only).
	cfg := config.LoadFromDir(configDir, stderr)
	if cfg.Baseline.File != "" && cfg.Baseline.File != ".gaze/baseline.json" {
		return resolveConfigBaselinePath(cfg.Baseline.File, configDir), false
	}

	// Default .gaze/baseline.json.
	defaultPath := filepath.Join(configDir, ".gaze", "baseline.json")
	if isNonEmptyFile(defaultPath) {
		return defaultPath, false
	}
	return "", false
}

// resolveConfigBaselinePath resolves a non-default baseline path from
// .gaze.yaml's baseline.file key against the config dir — the config's
// home (design D4 of analysis-root-config-from-invocation-dir): a
// relative value joins the directory the .gaze.yaml lookup anchored on,
// whether or not a .gaze.yaml was found there. Returns empty string if
// the file doesn't exist or is empty.
func resolveConfigBaselinePath(cfgFile, configDir string) string {
	p := cfgFile
	if !filepath.IsAbs(p) {
		p = filepath.Join(configDir, p)
	}
	if isNonEmptyFile(p) {
		return p
	}
	return ""
}

// isNonEmptyFile returns true if the path exists and has size > 0.
// Empty files are skipped to handle the shell redirect race where
// the output file is truncated before gaze writes to it.
func isNonEmptyFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Size() > 0
}

// loadAndCompare loads a baseline file and runs comparison against
// the current report. If baselineExplicit is true (--baseline flag),
// parse and IO errors are fatal. Otherwise, they are silently
// skipped (the shell-redirect race on empty files).
//
// moduleDir and configDir split the baseline's two anchors (design D4
// of openspec/changes/analysis-root-config-from-invocation-dir): the
// comparison settings — epsilon and the new-function thresholds — are
// read from <configDir>/.gaze.yaml (the invocation-side config dir
// when --analysis-root is set), while historical absolute-path
// baselines are reconciled to module-relative form against moduleDir,
// the analysis module directory (issue #330, design D1/D4): the
// baseline file's location and the module its function paths refer to
// are separate concerns — only the former follows the config dir. A
// parsed but unreconcilable baseline is a hard error in both explicit
// and auto-detected modes — silently skipping it would convert a false
// failure into a silent false pass of a governance gate (design D3).
func loadAndCompare(
	baselinePath string,
	baselineExplicit bool,
	baselineRoot string,
	current *crap.Report,
	moduleDir string,
	configDir string,
	stderr io.Writer,
	scope crap.RegressionScope,
) (*crap.ComparisonResult, error) {
	baseline, err := openAndLoadBaseline(baselinePath)
	if err != nil {
		if baselineExplicit {
			return nil, fmt.Errorf("loading baseline %q: %w", baselinePath, err)
		}
		return nil, nil
	}

	// Reconcile historical absolute-path baselines to the
	// module-relative representation used by current reports
	// (design D1), then surface the normalization count on stderr
	// (design D6). The notice fires only on success: a partially
	// normalized baseline is discarded by the error path below, so
	// reporting its count would be misleading.
	stats, reconcileErr := crap.ReconcileBaselinePaths(baseline, moduleDir, baselineRoot)
	if reconcileErr != nil {
		var pathErr *crap.BaselinePathError
		if errors.As(reconcileErr, &pathErr) {
			return nil, baselineIncompatibilityError(baselinePath, pathErr)
		}
		return nil, fmt.Errorf("reconciling baseline %q: %w", baselinePath, reconcileErr)
	}
	if stats.Normalized > 0 {
		_, _ = fmt.Fprintf(stderr,
			"baseline: normalized %d absolute paths to module-relative (historical baseline format; consider regenerating)\n",
			stats.Normalized)
	}

	cfg := config.LoadFromDir(configDir, stderr)
	opts := crap.CompareOptions{
		Epsilon:                      cfg.Baseline.Epsilon,
		NewFunctionThreshold:         cfg.Baseline.NewFunctionThreshold,
		NewFunctionGazeCRAPThreshold: cfg.Baseline.NewFunctionGazeCRAPThreshold,
		RegressionScope:              scope,
	}
	result := crap.Compare(baseline, current, opts)
	warnZeroMatch(result, baseline, current, stderr)
	return result, nil
}

// baselineIncompatibilityError composes the actionable diagnostic for
// a baseline whose absolute paths could be reconciled against neither
// the module directory nor --baseline-root (design D3). The CLI layer
// alone knows the baseline file path, so the remediation text lives
// here rather than in the typed error. The %w wrap preserves
// *crap.BaselinePathError for errors.As inspection by callers.
func baselineIncompatibilityError(baselinePath string, pathErr *crap.BaselinePathError) error {
	return fmt.Errorf(
		"baseline %s: %w. "+
			"Regenerate the baseline with the current gaze version:\n"+
			"  gaze crap --format=json --coverprofile=coverage.out ./... > %s\n"+
			"or re-run with --baseline-root <old-module-root> "+
			"(the module root the baseline was generated under)",
		baselinePath, pathErr, baselinePath)
}

// warnZeroMatch prints a stderr warning when a comparison matched zero
// functions while both baseline and current carried scores (design
// D6). Zero matches make `regressions: 0` meaningless: every current
// function reads as new and every baseline function as removed. The
// likely causes are an incorrect --baseline-root, a baseline generated
// on another OS (whose paths are not absolute per filepath.IsAbs on
// this host), or an entirely rewritten codebase. Observability only —
// the warning never changes the exit code; promoting it to a gate
// requires a new spec.
func warnZeroMatch(result *crap.ComparisonResult, baseline, current *crap.Report, stderr io.Writer) {
	if len(result.Deltas) == 0 && len(baseline.Scores) > 0 && len(current.Scores) > 0 {
		_, _ = fmt.Fprintf(stderr,
			"warning: baseline comparison matched zero functions (%d baseline entries, %d current functions); "+
				"likely causes: incorrect --baseline-root, baseline generated on another OS, "+
				"or an entirely rewritten codebase\n",
			len(baseline.Scores), len(current.Scores))
	}
}

// openAndLoadBaseline opens a baseline file and deserializes it.
func openAndLoadBaseline(path string) (*crap.Report, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return crap.LoadBaseline(f)
}

// autoDetectMainPkg enables unexported function inclusion when the
// package path identifies a main package. This avoids requiring users
// to pass --include-unexported explicitly for package main targets.
// moduleDir is the directory the package resolves in: it is passed to
// loader.IsMainPkg so the check never depends on the process working
// directory (openspec analysis-root-argument, design D3).
func autoDetectMainPkg(moduleDir, pkgPath string, includeUnexported *bool) {
	if !*includeUnexported && loader.IsMainPkg(moduleDir, pkgPath) {
		*includeUnexported = true
		logger.Info("package main detected, including unexported functions", "pkg", pkgPath)
	}
}

// printCISummary prints a one-line CI summary to stderr when
// threshold flags are set.
func printCISummary(w io.Writer, rpt *crap.Report, maxCrapload, maxGazeCrapload, maxCognitiveComplexity int) {
	if maxCrapload <= 0 && maxGazeCrapload <= 0 && maxCognitiveComplexity <= 0 {
		return
	}

	var parts []string
	if maxCrapload > 0 {
		status := "PASS"
		if rpt.Summary.CRAPload > maxCrapload {
			status = "FAIL"
		}
		parts = append(parts, fmt.Sprintf("CRAPload: %d/%d (%s)",
			rpt.Summary.CRAPload, maxCrapload, status))
	}
	if maxGazeCrapload > 0 && rpt.Summary.GazeCRAPload != nil {
		status := "PASS"
		if *rpt.Summary.GazeCRAPload > maxGazeCrapload {
			status = "FAIL"
		}
		parts = append(parts, fmt.Sprintf("GazeCRAPload: %d/%d (%s)",
			*rpt.Summary.GazeCRAPload, maxGazeCrapload, status))
	}
	if maxCognitiveComplexity > 0 {
		if rpt.Summary.CognitiveComplexityExceeded == nil {
			parts = append(parts, fmt.Sprintf("CognitiveComplexity: unavailable (max %d)", maxCognitiveComplexity))
		} else {
			status := "PASS"
			if *rpt.Summary.CognitiveComplexityExceeded > 0 {
				status = "FAIL"
			}
			parts = append(parts, fmt.Sprintf("CognitiveComplexity: %d function(s) exceed %d (%s)",
				*rpt.Summary.CognitiveComplexityExceeded, maxCognitiveComplexity, status))
		}
	}
	_, _ = fmt.Fprintln(w, strings.Join(parts, " | "))
}

// checkCIThresholds returns an error if any CI thresholds are exceeded.
func checkCIThresholds(rpt *crap.Report, maxCrapload, maxGazeCrapload, maxCognitiveComplexity int) error {
	if maxCrapload > 0 && rpt.Summary.CRAPload > maxCrapload {
		return fmt.Errorf("CRAPload %d exceeds maximum %d",
			rpt.Summary.CRAPload, maxCrapload)
	}
	if maxGazeCrapload > 0 && rpt.Summary.GazeCRAPload != nil &&
		*rpt.Summary.GazeCRAPload > maxGazeCrapload {
		return fmt.Errorf("GazeCRAPload %d exceeds maximum %d",
			*rpt.Summary.GazeCRAPload, maxGazeCrapload)
	}
	if maxCognitiveComplexity > 0 {
		if rpt.Summary.CognitiveComplexityExceeded == nil {
			return fmt.Errorf("cognitive complexity unavailable; cannot enforce maximum %d",
				maxCognitiveComplexity)
		}
		if *rpt.Summary.CognitiveComplexityExceeded > 0 {
			return fmt.Errorf("cognitive complexity exceeds maximum %d for %d function(s)",
				maxCognitiveComplexity, *rpt.Summary.CognitiveComplexityExceeded)
		}
	}
	return nil
}

// resolveBaselineAndCompare resolves the baseline file path using
// resolveBaselinePath (D4 detection order: flag → config → default)
// anchored on configDir, then loads the baseline, reconciles historical
// absolute paths against moduleDir and baselineRoot (design D4), and
// compares it against the current report with the comparison settings
// read from configDir (design D4 of
// analysis-root-config-from-invocation-dir: the invocation-side config
// dir when --analysis-root is set, the analysis moduleDir when
// omitted). Returns nil, nil if no baseline is configured.
func resolveBaselineAndCompare(
	baselinePath, baselineRoot, moduleDir, configDir string,
	stderr io.Writer,
	rpt *crap.Report,
	scope crap.RegressionScope,
) (*crap.ComparisonResult, error) {
	resolved, explicit := resolveBaselinePath(baselinePath, configDir, stderr)
	if resolved == "" {
		return nil, nil
	}
	return loadAndCompare(resolved, explicit, baselineRoot, rpt, moduleDir, configDir, stderr, scope)
}

// writeCrapOutputAndSummary writes the CRAP report (comparison path or
// normal path) to stdout, then prints the CI summary line to stderr.
// The maxCrapload, maxGazeCrapload, and maxCognitiveComplexity params
// are forwarded to printCISummary for display.
func writeCrapOutputAndSummary(
	stdout, stderr io.Writer,
	format string,
	rpt *crap.Report,
	cr *crap.ComparisonResult,
	cgr *crap.ChangeGateResult,
	maxCrapload, maxGazeCrapload, maxCognitiveComplexity int,
) error {
	if cr != nil {
		if err := writeCrapComparisonReport(stdout, format, cr, cgr); err != nil {
			return err
		}
	} else {
		if err := writeCrapReport(stdout, format, rpt, cgr); err != nil {
			return err
		}
	}
	if cgr != nil {
		writeChangeGateText(stderr, cgr)
	}
	printCISummary(stderr, rpt, maxCrapload, maxGazeCrapload, maxCognitiveComplexity)
	return nil
}

// evaluateCrapGates evaluates CI gates in order: baseline regression
// gate first, then CI threshold gate (D7 ordering). This ensures
// comparison output is always visible before a threshold failure.
// If the baseline comparison exists and failed, the error is returned
// immediately — the threshold gate is not reached.
func evaluateCrapGates(
	rpt *crap.Report,
	cr *crap.ComparisonResult,
	stderr io.Writer,
	maxCrapload, maxGazeCrapload, maxCognitiveComplexity int,
) error {
	// Baseline gate: evaluate first so comparison output is visible (D7).
	if cr != nil && !cr.Summary.Passed {
		// Under the over-threshold scope only some regressions fail;
		// name those, so the count matches what blocks the gate.
		regressions, label := cr.Summary.Regressions, "regressions"
		if cr.Summary.RegressionViolations != nil {
			regressions, label = *cr.Summary.RegressionViolations, "regressions over threshold"
		}
		_, _ = fmt.Fprintf(stderr, "baseline comparison: FAIL (%d %s, %d new violations)\n",
			regressions, label,
			cr.Summary.NewViolations)
		return fmt.Errorf("baseline comparison failed: %d %s, %d new-function violations",
			regressions, label,
			cr.Summary.NewViolations)
	}

	// Threshold gate: evaluate only if baseline gate passed.
	return checkCIThresholds(rpt, maxCrapload, maxGazeCrapload, maxCognitiveComplexity)
}

func newCrapCmd() *cobra.Command {
	var (
		format                 string
		coverProfile           string
		crapThreshold          float64
		gazeCrapThreshold      float64
		maxCrapload            int
		maxGazeCrapload        int
		maxCognitiveComplexity int
		aiMapper               string
		aiMapperModel          string
		baselinePath           string
		baselineRoot           string
		baselineRegressions    string
		analysisRoot           string
		gateOnChange           string
		analyzerFlag           string
		languageFlag           string
		testShort              bool
	)

	cmd := &cobra.Command{
		Use:   "crap [packages...]",
		Short: "Compute CRAP scores for Go functions",
		Long: `Compute CRAP (Change Risk Anti-Patterns) scores by combining
cyclomatic complexity with test coverage. Reports per-function
CRAP scores and the project's CRAPload (count of functions above
the threshold).

If no coverage profile is provided, runs 'go test -coverprofile'
automatically.`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cwd, err := os.Getwd()
			if err != nil {
				return fmt.Errorf("getting working directory: %w", err)
			}
			opts := crap.DefaultOptions()
			opts.CoverProfile = coverProfile
			opts.CRAPThreshold = crapThreshold
			opts.GazeCRAPThreshold = gazeCrapThreshold
			opts.Stderr = os.Stderr
			opts.ComplexityProvider = goprovider.NewComplexityProvider()
			lineProv := goprovider.NewLineCoverageProvider(os.Stderr)
			lineProv.Short = testShort
			opts.LineCoverageProvider = lineProv
			return runCrap(crapParams{
				patterns:               args,
				format:                 format,
				opts:                   opts,
				maxCrapload:            maxCrapload,
				maxGazeCrapload:        maxGazeCrapload,
				maxCognitiveComplexity: maxCognitiveComplexity,
				moduleDir:              cwd,
				aiMapper:               aiMapper,
				aiMapperModel:          aiMapperModel,
				baselinePath:           baselinePath,
				baselineRoot:           baselineRoot,
				baselineRegressions:    baselineRegressions,
				analysisRoot:           analysisRoot,
				analysisRootSet:        cmd.Flags().Changed("analysis-root"),
				gateOnChange:           gateOnChange,
				analyzerFlag:           analyzerFlag,
				languageFlag:           languageFlag,
				stdout:                 os.Stdout,
				stderr:                 os.Stderr,
				thresholdSet:           cmd.Flags().Changed("max-crapload") || cmd.Flags().Changed("max-gaze-crapload") || cmd.Flags().Changed("max-cognitive-complexity") || cmd.Flags().Changed("gate-on-change"),
			})
		},
	}

	cmd.Flags().StringVar(&format, "format", "text",
		"output format: text, json, or html")
	cmd.Flags().StringVar(&coverProfile, "coverprofile", "",
		"path to coverage profile (default: generate via go test)")
	cmd.Flags().Float64Var(&crapThreshold, "crap-threshold", 15,
		"CRAP score threshold for flagging functions")
	cmd.Flags().Float64Var(&gazeCrapThreshold, "gaze-crap-threshold", 15,
		"GazeCRAP score threshold (used when contract coverage available)")
	cmd.Flags().IntVar(&maxCrapload, "max-crapload", 0,
		"fail if CRAPload exceeds this (0 = no limit)")
	cmd.Flags().IntVar(&maxGazeCrapload, "max-gaze-crapload", 0,
		"fail if GazeCRAPload exceeds this (0 = no limit)")
	cmd.Flags().IntVar(&maxCognitiveComplexity, "max-cognitive-complexity", 0,
		"fail if any function's cognitive complexity exceeds this (0 = no limit)")
	cmd.Flags().StringVar(&aiMapper, "ai-mapper", "",
		"AI backend for assertion mapping fallback: claude, gemini, ollama, or opencode")
	cmd.Flags().StringVar(&aiMapperModel, "ai-mapper-model", "",
		"model name for AI mapper (required for ollama)")
	cmd.Flags().StringVar(&baselinePath, "baseline", "",
		"path to baseline file for comparison")
	cmd.Flags().StringVar(&baselineRoot, "baseline-root", "",
		"module root the baseline was generated under (reconciles historical absolute-path baselines from relocated checkouts)")
	cmd.Flags().StringVar(&baselineRegressions, "baseline-regressions", string(crap.RegressionScopeAll),
		"which baseline regressions fail: all, or over-threshold (only a function that got worse on a metric now above the baseline new-function threshold)")
	cmd.Flags().StringVar(&analysisRoot, "analysis-root", "",
		"analyze this directory as if gaze was started there; module/package/coverage discovery follows it, while .gaze.yaml discovery, the auto-detected .gaze/baseline.json, explicit file-path flags (--coverprofile, --baseline, --baseline-root, --config), and outputs still resolve from the invocation directory")
	cmd.Flags().StringVar(&gateOnChange, "gate-on-change", "",
		"fail if changed functions exceed CRAP or GazeCRAP threshold (git ref or 'staged')")
	cmd.Flags().StringVar(&analyzerFlag, "analyzer", "",
		"external analyzer binary (e.g., snake-eyes)")
	cmd.Flags().StringVar(&languageFlag, "language", "",
		"target language for analyzer discovery (e.g., python)")
	cmd.Flags().BoolVar(&testShort, "test-short", false,
		"pass -short to internal go test invocation (faster, less accurate coverage)")

	return cmd
}

// docscanParams holds the parsed flags for the docscan command.
type docscanParams struct {
	pkgPath      string
	configPath   string
	analyzerFlag string
	languageFlag string
	ctx          context.Context
	stdout       io.Writer
	stderr       io.Writer
}

// runDocscan is the extracted, testable body of the docscan command.
func runDocscan(p docscanParams) error {
	ctx := p.ctx
	if ctx == nil {
		ctx = context.Background()
	}

	// Determine the working directory the config search and
	// module-root walk start from. docscan is outside the
	// --analysis-root flag surface (design D5), so both keep their
	// cwd-derived dir verbatim.
	cwd, err := os.Getwd()
	if err != nil {
		cwd = "."
	}

	cfg, err := loadConfig(p.configPath, cwd, -1, -1)
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}

	// Determine the repo root: walk up from the package directory
	// to find the go.mod file, defaulting to cwd.
	repoRoot := cwd
	if root, findErr := loader.FindModuleRoot(cwd); findErr == nil {
		repoRoot = root
	}

	// Resolve PackageDir from the import path if it corresponds
	// to a local path pattern, otherwise use the repo root.
	pkgDir := ""
	if strings.HasPrefix(p.pkgPath, "./") || strings.HasPrefix(p.pkgPath, "../") {
		abs, absErr := filepath.Abs(p.pkgPath)
		if absErr == nil {
			pkgDir = abs
		}
	}

	scanOpts := docscan.ScanOptions{
		Config:     cfg,
		PackageDir: pkgDir,
	}

	docs, err := docscan.Scan(repoRoot, scanOpts)
	if err != nil {
		return fmt.Errorf("scanning documents: %w", err)
	}

	output := apidoc.DocscanEnvelope{Documents: docs}

	// External analyzer path: when --analyzer or --language is set,
	// compute API documentation coverage via the external analyzer.
	if p.analyzerFlag != "" || p.languageFlag != "" {
		report, analyzerErr := runDocscanAnalyzer(ctx, p, repoRoot, docs)
		if analyzerErr != nil {
			// Non-fatal: warn and continue without API coverage.
			_, _ = fmt.Fprintf(p.stderr, "Warning: analyzer integration failed: %v\n", analyzerErr)
		} else {
			output.APICoverage = report
		}
	}

	enc := json.NewEncoder(p.stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(output)
}

// runDocscanAnalyzer initializes an external analyzer session and
// computes API documentation coverage. It calls doc_coverage (when
// supported) and analyze (for heuristic fallback), then delegates
// to apidoc.Analyze for the final report.
func runDocscanAnalyzer(
	ctx context.Context, p docscanParams, moduleDir string, docs []docscan.DocumentFile,
) (*apidoc.APICoverageReport, error) {
	patterns := []string{p.pkgPath}

	// Docscan sits outside the --analysis-root flag surface (prior
	// design D5): the cwd-derived moduleDir stays both the session
	// root and the config dir.
	session, _, err := initExternalSession(
		p.analyzerFlag, p.languageFlag, moduleDir, moduleDir, patterns, p.stderr)
	if err != nil {
		return nil, fmt.Errorf("initializing analyzer: %w", err)
	}
	defer func() { _ = session.Close() }()

	// FetchDocscanData consolidates the DocCoverage + Analyze call
	// pattern shared with the report pipeline (runner_steps.go).
	// Analyze failure is non-fatal here — continue with partial data.
	data, fetchErr := session.FetchDocscanData(ctx, moduleDir, patterns, p.stderr)
	if fetchErr != nil {
		_, _ = fmt.Fprintf(p.stderr, "Warning: %v\n", fetchErr)
	}

	analyzerData := &apidoc.AnalyzerData{
		Functions:   data.Functions,
		DocCoverage: data.DocCoverage,
		Language:    session.Language(),
	}

	report, err := apidoc.Analyze(docs, analyzerData)
	if err != nil {
		return nil, fmt.Errorf("API coverage analysis: %w", err)
	}

	return report, nil
}

func newDocscanCmd() *cobra.Command {
	var configPath string
	var analyzerFlag, languageFlag string

	cmd := &cobra.Command{
		Use:   "docscan [package]",
		Short: "Scan project documentation for classification signals",
		Long: `Scan the repository for Markdown documentation files and
output a prioritized list of documents as JSON. Useful as input
to the gaze-reporter agent's full mode for document-enhanced
classification.

When --analyzer or --language is provided, gaze also computes API
documentation coverage by cross-referencing analyzer output against
the discovered documentation files.

Priority:
  1 = same directory as the target package (highest relevance)
  2 = module root
  3 = other locations`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			pkgPath := "."
			if len(args) > 0 {
				pkgPath = args[0]
			}
			return runDocscan(docscanParams{
				pkgPath:      pkgPath,
				configPath:   configPath,
				analyzerFlag: analyzerFlag,
				languageFlag: languageFlag,
				ctx:          cmd.Context(),
				stdout:       os.Stdout,
				stderr:       os.Stderr,
			})
		},
	}

	cmd.Flags().StringVar(&configPath, "config", "",
		"path to .gaze.yaml config file (default: search CWD)")
	cmd.Flags().StringVar(&analyzerFlag, "analyzer", "",
		"external analyzer binary (e.g., snake-eyes)")
	cmd.Flags().StringVar(&languageFlag, "language", "",
		"target language for analyzer discovery (e.g., python)")

	return cmd
}

// qualityParams holds the parsed flags for the quality command.
type qualityParams struct {
	patterns             []string
	format               string
	targetFunc           string
	verbose              bool
	includeUnexported    bool
	configPath           string
	analysisRoot         string
	contractualThresh    int
	incidentalThresh     int
	minContractCoverage  int
	maxOverSpecification int
	aiMapper             string
	aiMapperModel        string
	analyzerFlag         string
	languageFlag         string
	stdout               io.Writer
	stderr               io.Writer

	// analysisRootSet is true when --analysis-root was explicitly provided
	// on the command line (via cmd.Flags().Changed). An omitted flag keeps
	// runQuality seeding moduleDir from the working directory,
	// byte-identical to before the flag existed; an explicitly set value —
	// including an explicitly empty one — is resolved and validated
	// pre-flight on both the native and external paths (AR-FR-002,
	// design D2).
	analysisRootSet bool
}

// runQuality is the extracted, testable body of the quality command.
func runQuality(p qualityParams) error {
	if err := cliutil.ValidateFormat(p.format, "html"); err != nil {
		return err
	}

	// External analyzer path: delegate to the external analyzer pipeline
	// which bypasses Go-specific test loading and assertion mapping.
	// --language alone triggers tier-3 PATH-convention discovery
	// (gaze-analyzer-<language>), matching runDocscan.
	if p.analyzerFlag != "" || p.languageFlag != "" {
		return runQualityWithExternalAnalyzer(p)
	}

	// Resolve the analysis root (design D2, AR-FR-002): an omitted flag
	// keeps today's behavior byte-for-byte — resolveAnalysisRoot returns
	// the process working directory with the same error wrapping — while
	// an explicitly set --analysis-root is validated and canonicalized
	// pre-flight and seeds every analysis-side path below: pattern
	// resolution, exclude matching (patterns still match
	// analysis-root-relative paths), module loading, and the per-package
	// quality pipeline. Discovered configuration anchors the other way
	// (openspec/changes/analysis-root-config-from-invocation-dir, design
	// D3, AR-FR-004): the config dir derived below starts .gaze.yaml
	// discovery at the invocation directory when the flag is set, so the
	// classification thresholds and the exclude list come from the
	// invocation side and a .gaze.yaml at the root is never consulted.
	moduleDir, err := resolveAnalysisRoot(p.analysisRoot, p.analysisRootSet, p.stderr)
	if err != nil {
		return err
	}

	// Derive the invocation-side config dir (design D3, AR-FR-004): a
	// flag-set run anchors .gaze.yaml discovery on the invocation
	// directory via invocationConfigDir — exactly where an unredirected
	// run looks, module-root narrowing and graceful fallback included,
	// and loadConfig's own walk-up is unchanged either way. An omitted
	// run keeps the resolveAnalysisRoot seed, so config discovery stays
	// byte-identical to before the flag existed.
	configDir := moduleDir
	if p.analysisRootSet {
		configDir, err = invocationConfigDir("", false)
		if err != nil {
			return err
		}
	}

	// Resolve package patterns to concrete package paths.
	pkgPaths, err := loader.ResolvePackagePaths(p.patterns, moduleDir, p.stderr)
	if err != nil {
		return fmt.Errorf("resolving package patterns: %w", err)
	}
	if len(pkgPaths) == 0 {
		return fmt.Errorf("no packages found for patterns %v", p.patterns)
	}

	cfg, cfgErr := loadQualityConfig(p, configDir)
	if cfgErr != nil {
		return cfgErr
	}

	pkgPaths, err = loader.ExcludePackages(pkgPaths, moduleDir, cfg.Exclude)
	if err != nil {
		return err
	}
	if len(pkgPaths) == 0 {
		return fmt.Errorf("no packages left for patterns %v after applying exclude", p.patterns)
	}

	modPkgs, aiMapperFn, setupErr := setupQualityDeps(p, moduleDir)
	if setupErr != nil {
		return setupErr
	}

	var allReports []taxonomy.QualityReport
	var allSummaries []*taxonomy.PackageSummary

	for _, pkgPath := range pkgPaths {
		opts := analysis.Options{
			Dir:               moduleDir,
			IncludeUnexported: p.includeUnexported,
			Version:           version,
		}

		autoDetectMainPkg(moduleDir, pkgPath, &opts.IncludeUnexported)

		reports, summary, perPkgErr := runQualityPerPackage(
			pkgPath, moduleDir, p, opts, cfg, modPkgs, aiMapperFn)
		if perPkgErr != nil {
			return perPkgErr
		}
		if reports == nil && summary == nil {
			// Graceful skip: no tests or no analyzable functions.
			continue
		}

		allReports = append(allReports, reports...)
		if summary != nil {
			allSummaries = append(allSummaries, summary)
		}
	}

	// Merge summaries into a single aggregate summary.
	// This must happen before the empty-result check so that
	// skipped test data is available for the summary output.
	merged := mergeSummaries(allSummaries)

	if len(allReports) == 0 {
		return handleQualityEmptyResults(p, merged)
	}

	// Write report and check CI thresholds.
	return writeQualityReport(p, allReports, merged)
}

// runQualityWithExternalAnalyzer runs the quality pipeline using an
// external analyzer binary via the JSON-RPC protocol. The analyzer
// provides side effect analysis and test_mapping data instead of the
// Go-specific quality.Assess pipeline.
//
// Design decisions D6/D7: --target, --ai-mapper, and --include-unexported
// are rejected because they depend on Go-specific SSA target inference,
// AST assertion detection, and go/packages visibility filtering that
// external analyzers cannot provide.
func runQualityWithExternalAnalyzer(p qualityParams) error {
	// Validate flag combinations: --target, --ai-mapper, and
	// --include-unexported are Go-specific features incompatible
	// with external analyzers.
	if p.targetFunc != "" {
		return fmt.Errorf("--target is not supported with --analyzer or --language; " +
			"the external analyzer provides its own test-to-target mapping")
	}
	if p.aiMapper != "" {
		return fmt.Errorf("--ai-mapper is not supported with --analyzer or --language; " +
			"assertion mapping is provided by the external analyzer")
	}
	if p.includeUnexported {
		return fmt.Errorf("--include-unexported is not supported with --analyzer or --language; " +
			"the external analyzer controls its own function visibility")
	}

	// Resolve the analysis root (design D2, AR-FR-006): an omitted flag
	// keeps the working-directory behavior byte-for-byte; an explicitly
	// set --analysis-root is validated pre-flight and reaches the
	// external session in place of the working directory — as the
	// session's root_path and the test_mapping root argument. The
	// session's discovered configuration anchors the other way (openspec
	// analysis-root-config-from-invocation-dir, design D3, AR-FR-004):
	// a flag-set run derives the config dir from the raw invocation
	// directory — external paths read the invocation directory's
	// .gaze.yaml directly, mirroring the omitted flag's
	// working-directory read — so the analyzer command and exclude list
	// come from the invocation side and the root's .gaze.yaml is never
	// consulted.
	moduleDir, err := resolveAnalysisRoot(p.analysisRoot, p.analysisRootSet, p.stderr)
	if err != nil {
		return err
	}
	configDir := moduleDir
	if p.analysisRootSet {
		configDir, err = invocationConfigDir("", true)
		if err != nil {
			return err
		}
	}

	session, providers, err := initExternalSession(
		p.analyzerFlag, p.languageFlag, moduleDir, configDir, p.patterns, p.stderr)
	if err != nil {
		return err
	}
	defer func() { _ = session.Close() }()

	// Graceful degradation: when test_mapping is not supported,
	// produce a zero-coverage report with a warning instead of failing.
	if !providers.Capabilities.TestMapping {
		return handleQualityNoTestMapping(p, providers)
	}

	// Fetch side effect analysis results.
	results, resultsErr := providers.SideEffects.AllResults()
	if resultsErr != nil {
		return fmt.Errorf("fetching side effect analysis: %w", resultsErr)
	}

	// Fetch test mapping data.
	mappings, fetchErr := adapter.FetchTestMappings(
		session.Client(), p.patterns, moduleDir)
	if fetchErr != nil {
		// Graceful degradation on test_mapping method failure:
		// produce a zero-coverage report with reason.
		return handleQualityTestMappingError(p, providers, fetchErr)
	}

	// Build quality reports from external data, minus excluded code.
	mappings, results = session.ExcludeQualityInputs(mappings, results)
	reports, summary := adapter.BuildQualityFromMappings(mappings, results, session.DiscoverTestFiles())

	if len(reports) == 0 {
		return handleQualityEmptyResults(p, summary)
	}

	return writeQualityReport(p, reports, summary)
}

// handleQualityNoTestMapping produces output when the external analyzer
// does not support the test_mapping capability. Prints a warning and
// either exits 0 (no thresholds) or returns an error (thresholds set).
func handleQualityNoTestMapping(p qualityParams, providers *adapter.Providers) error {
	_, _ = fmt.Fprintf(p.stderr,
		"warning: analyzer %q does not support test_mapping — "+
			"contract coverage and over-specification metrics are unavailable\n",
		providers.AnalyzerName)
	summary := &taxonomy.PackageSummary{
		Reason: "test_mapping_unavailable",
	}
	if err := writeQualityEmptyOutput(p, summary); err != nil {
		return err
	}
	if p.minContractCoverage > 0 || p.maxOverSpecification > 0 {
		return fmt.Errorf("quality thresholds cannot be evaluated — " +
			"analyzer does not support test_mapping")
	}
	return nil
}

// handleQualityTestMappingError produces output when the test_mapping
// protocol method fails at runtime. The capability was declared but the
// method returned an error.
func handleQualityTestMappingError(p qualityParams, providers *adapter.Providers, fetchErr error) error {
	_, _ = fmt.Fprintf(p.stderr,
		"warning: test_mapping failed for analyzer %q: %v\n",
		providers.AnalyzerName, fetchErr)

	summary := &taxonomy.PackageSummary{
		Reason: "test_mapping_error",
	}
	if err := writeQualityEmptyOutput(p, summary); err != nil {
		return err
	}

	if p.minContractCoverage > 0 || p.maxOverSpecification > 0 {
		return fmt.Errorf("quality thresholds cannot be evaluated — "+
			"test_mapping failed: %w", fetchErr)
	}
	return nil
}

// writeQualityEmptyOutput writes an empty quality report in the
// requested format. Used by degraded/error paths.
func writeQualityEmptyOutput(p qualityParams, summary *taxonomy.PackageSummary) error {
	return writeQualityEmptyResults(p.stdout, p.format, summary)
}

// mergeSummaries combines multiple PackageSummary values into one.
// Coverage is averaged, counts are summed.
//
// ClassificationCounts is intentionally not merged: the external-analyzer
// path builds a single summary from all module results and never merges,
// and the Go-native path never populates the field. If multi-package
// external quality is ever added, sum the three counts here.
func mergeSummaries(summaries []*taxonomy.PackageSummary) *taxonomy.PackageSummary {
	if len(summaries) == 0 {
		return &taxonomy.PackageSummary{}
	}
	if len(summaries) == 1 {
		return summaries[0]
	}

	merged := &taxonomy.PackageSummary{}
	var totalCoverage float64
	var totalDetectionConf int
	var allWorst []taxonomy.QualityReport
	for _, s := range summaries {
		merged.TotalTests += s.TotalTests
		merged.TotalOverSpecifications += s.TotalOverSpecifications
		totalCoverage += s.AverageContractCoverage
		totalDetectionConf += s.AssertionDetectionConfidence
		allWorst = append(allWorst, s.WorstCoverageTests...)
		merged.SSADegraded = merged.SSADegraded || s.SSADegraded
		merged.SSADegradedPackages = append(merged.SSADegradedPackages, s.SSADegradedPackages...)
		merged.SkippedTests += s.SkippedTests
		merged.SkippedTestNames = append(merged.SkippedTestNames, s.SkippedTestNames...)
	}
	n := float64(len(summaries))
	merged.AverageContractCoverage = totalCoverage / n
	merged.AssertionDetectionConfidence = int(float64(totalDetectionConf)/n + 0.5)

	// Re-sort combined worst tests by coverage ascending, truncate to 5.
	sort.SliceStable(allWorst, func(i, j int) bool {
		if allWorst[i].ContractCoverage.Percentage != allWorst[j].ContractCoverage.Percentage {
			return allWorst[i].ContractCoverage.Percentage < allWorst[j].ContractCoverage.Percentage
		}
		return allWorst[i].TestFunction < allWorst[j].TestFunction
	})
	if len(allWorst) > 5 {
		allWorst = allWorst[:5]
	}
	merged.WorstCoverageTests = allWorst

	return merged
}

// loadTestPackage loads a Go package with test files included,
// resolving pkgPath in dir: dir is passed to packages.Config.Dir
// alongside Tests: true, so the go tool runs inside dir and the
// process working directory never influences which source is loaded
// (openspec analysis-root-argument, design D3).
//
// dir must be a non-empty directory path and the call fails closed on
// an empty dir: go/packages would treat an empty Dir as the process
// working directory, the silent cwd-dependence this signature exists
// to remove. Callers that genuinely want the process working directory
// must resolve it explicitly with os.Getwd and pass the result.
func loadTestPackage(dir, pkgPath string) (*packages.Package, error) {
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
	// silently returning a non-test package that would produce
	// empty quality results.
	return nil, fmt.Errorf("no test package found for %q — does the package have *_test.go files?", pkgPath)
}

// loadQualityConfig normalizes threshold values (0 → -1 for "unset")
// and loads the classify config from the config file or defaults.
// searchDir is the config dir (openspec/changes/
// analysis-root-config-from-invocation-dir, design D3, AR-FR-004): with
// --analysis-root set it is derived from the invocation directory, so
// discovered config follows the invocation side and a .gaze.yaml at the
// analysis root is never consulted; with the flag omitted it is the
// resolveAnalysisRoot result, byte-identical to before the flag
// existed. Empty-path `.gaze.yaml` discovery starts there and walks up
// to the enclosing module root inside loadConfig; an explicit --config
// path bypasses the search entirely (AR-FR-005).
func loadQualityConfig(p qualityParams, searchDir string) (*config.GazeConfig, error) {
	contractualThresh := p.contractualThresh
	if contractualThresh == 0 {
		contractualThresh = -1
	}
	incidentalThresh := p.incidentalThresh
	if incidentalThresh == 0 {
		incidentalThresh = -1
	}
	cfg, err := loadConfig(p.configPath, searchDir, contractualThresh, incidentalThresh)
	if err != nil {
		return nil, fmt.Errorf("loading config: %w", err)
	}
	return cfg, nil
}

// setupQualityDeps loads module packages for classification and wires
// the AI-assisted assertion mapping callback. Module loading failure
// is non-fatal (degraded mode). Returns the module packages (may be
// nil on failure), the AI mapper function (nil when --ai-mapper is
// not set), and an error only when AI mapper setup fails.
func setupQualityDeps(p qualityParams, moduleDir string) ([]*packages.Package, quality.AIMapperFunc, error) {
	logger.Info("loading module packages for classification")
	modResult, modErr := loader.LoadModule(moduleDir)
	var modPkgs []*packages.Package
	if modErr != nil {
		logger.Warn("module loading failed; caller/interface signals degraded", "err", modErr)
	} else {
		modPkgs = modResult.Packages
	}

	var aiMapperFn quality.AIMapperFunc
	if p.aiMapper != "" {
		var aiErr error
		aiMapperFn, aiErr = buildAIMapperFunc(p.aiMapper, p.aiMapperModel)
		if aiErr != nil {
			return nil, nil, aiErr
		}
	}

	return modPkgs, aiMapperFn, nil
}

// handleQualityEmptyResults writes the empty-result output and
// enforces the zero-result threshold gate. Returns an error when
// thresholds are set but no test-target pairs were resolved.
func handleQualityEmptyResults(p qualityParams, merged *taxonomy.PackageSummary) error {
	if err := writeQualityEmptyResults(p.stdout, p.format, merged); err != nil {
		return err
	}
	if p.minContractCoverage > 0 || p.maxOverSpecification > 0 {
		return fmt.Errorf("no test-target pairs resolved — cannot evaluate thresholds "+
			"(--min-contract-coverage=%d, --max-over-specification=%d)",
			p.minContractCoverage, p.maxOverSpecification)
	}
	return nil
}

// writeQualityReport writes the quality report output
// and then checks CI thresholds. Returns an error if writing fails
// or if a threshold is violated.
func writeQualityReport(p qualityParams, reports []taxonomy.QualityReport, summary *taxonomy.PackageSummary) error {
	switch p.format {
	case "json":
		if err := quality.WriteJSON(p.stdout, reports, summary); err != nil {
			return fmt.Errorf("writing quality JSON: %w", err)
		}
	case "html":
		if err := quality.WriteHTML(p.stdout, reports, summary); err != nil {
			return fmt.Errorf("writing quality HTML: %w", err)
		}
	default:
		if err := quality.WriteText(p.stdout, reports, summary); err != nil {
			return fmt.Errorf("writing quality text report: %w", err)
		}
	}
	return checkQualityThresholds(p, reports, summary)
}

// runQualityPerPackage runs the quality analysis pipeline for a single
// package: analyze side effects, classify, load test package, and
// assess quality. Returns nil, nil, nil when the package has no tests
// or no analyzable functions (graceful skip). Returns a non-nil error
// only for genuine failures (analysis errors, classification errors,
// assessment errors).
//
// moduleDir is the directory the pipeline's package loads resolve in:
// it is passed to runClassify and loadTestPackage, and opts.Dir
// governs the analysis load, so resolution never depends on the
// process working directory (openspec analysis-root-argument, design
// D3).
func runQualityPerPackage(
	pkgPath string,
	moduleDir string,
	p qualityParams,
	opts analysis.Options,
	cfg *config.GazeConfig,
	modPkgs []*packages.Package,
	aiMapperFn quality.AIMapperFunc,
) ([]taxonomy.QualityReport, *taxonomy.PackageSummary, error) {
	logger.Info("analyzing package", "pkg", pkgPath)
	results, loadErr := analysis.LoadAndAnalyze(pkgPath, opts)
	if loadErr != nil {
		return nil, nil, loadErr
	}
	if len(results) == 0 {
		logger.Warn("no functions found to analyze", "pkg", pkgPath)
		return nil, nil, nil
	}

	// Classify side effects.
	var err error
	results, err = runClassify(results, pkgPath, moduleDir, cfg, p.verbose, modPkgs)
	if err != nil {
		return nil, nil, fmt.Errorf("classification of %s: %w", pkgPath, err)
	}

	// Load the test package with test files.
	testPkg, testErr := loadTestPackage(moduleDir, pkgPath)
	if testErr != nil {
		// Skip packages without tests gracefully.
		logger.Warn("skipping package without tests", "pkg", pkgPath, "err", testErr)
		return nil, nil, nil
	}

	// Assess test quality.
	// ModuleDir scopes quality.SanitizeCause's path relativization in the
	// SSA-degradation diagnostics — the same wiring as the report
	// pipeline's runQualityForPackage — so causes render module-relative
	// instead of the <path> scrub. It also holds for an omitted
	// --analysis-root (moduleDir is the working directory then): a strict
	// improvement over the empty value the CLI path carried before
	// (openspec analysis-root-argument, design D4).
	qualOpts := quality.Options{
		TargetFunc: p.targetFunc,
		Verbose:    p.verbose,
		Version:    version,
		Stderr:     p.stderr,
		ModuleDir:  moduleDir,
	}
	if aiMapperFn != nil {
		qualOpts.AIMapperFunc = aiMapperFn
	}

	reports, summary, assessErr := quality.Assess(results, testPkg, qualOpts)
	if assessErr != nil {
		return nil, nil, fmt.Errorf("quality assessment of %s: %w", pkgPath, assessErr)
	}

	return reports, summary, nil
}

// writeQualityEmptyResults writes the empty-result output when no
// test-target pairs were resolved. For JSON format, it writes a valid
// JSON object with an empty quality_reports array. HTML uses the native
// formatter so degraded diagnostics remain available. Text prints a
// summary line, skipped test names (truncated at
// MaxSkippedTestDisplay), and a --target hint.
// This function does NOT evaluate thresholds — that is the caller's
// responsibility.
func writeQualityEmptyResults(w io.Writer, format string, merged *taxonomy.PackageSummary) error {
	maxSkippedTestDisplay := quality.MaxSkippedTestDisplay

	switch format {
	case "json":
		// Produce valid JSON even when no reports exist.
		// Use a non-nil empty slice so JSON encodes as [] not null.
		emptyReports := make([]taxonomy.QualityReport, 0)
		if err := quality.WriteJSON(w, emptyReports, merged); err != nil {
			return fmt.Errorf("writing empty quality JSON: %w", err)
		}
	case "html":
		if err := quality.WriteHTML(w, nil, merged); err != nil {
			return fmt.Errorf("writing empty quality HTML: %w", err)
		}
	default:
		totalTestFuncs := merged.TotalTests + merged.SkippedTests
		_, _ = fmt.Fprintf(w, "Quality: 0 of %d test functions mapped to a target\n", totalTestFuncs)
		if merged.SkippedTests > 0 {
			_, _ = fmt.Fprintf(w, "\nSkipped test functions (%d):\n", merged.SkippedTests)
			limit := merged.SkippedTests
			if limit > maxSkippedTestDisplay {
				limit = maxSkippedTestDisplay
			}
			if limit > len(merged.SkippedTestNames) {
				limit = len(merged.SkippedTestNames)
			}
			for _, name := range merged.SkippedTestNames[:limit] {
				_, _ = fmt.Fprintf(w, "  - %s\n", name)
			}
			if merged.SkippedTests > maxSkippedTestDisplay {
				_, _ = fmt.Fprintf(w, "  ... and %d more\n", merged.SkippedTests-maxSkippedTestDisplay)
			}
			_, _ = fmt.Fprintf(w, "\nHint: use --target=FuncName to specify the target explicitly\n")
		}
	}
	return nil
}

// checkQualityThresholds enforces CI threshold flags on quality
// metrics. Per the spec (FR-006), thresholds apply to individual
// test-target pairs, not the package average.
func checkQualityThresholds(
	p qualityParams,
	reports []taxonomy.QualityReport,
	summary *taxonomy.PackageSummary,
) error {
	if p.minContractCoverage <= 0 && p.maxOverSpecification <= 0 {
		return nil
	}

	// Skip threshold enforcement on degraded results — SSA failure
	// produces zero-valued coverage and over-specification metrics
	// that would trigger false-positive CI failures.
	if summary != nil && summary.SSADegraded {
		if p.stderr != nil {
			_, _ = fmt.Fprintln(p.stderr,
				"warning: CI thresholds skipped — SSA construction failed, quality metrics are partial")
		}
		return nil
	}

	// Print CI summary to stderr.
	var parts []string
	var failures []string

	// Per-test contract coverage check.
	if p.minContractCoverage > 0 {
		allPass := true
		for _, r := range reports {
			if r.ContractCoverage.Percentage < float64(p.minContractCoverage) {
				allPass = false
				failures = append(failures, fmt.Sprintf(
					"%s: contract coverage %.0f%% is below minimum %d%%",
					r.TestFunction, r.ContractCoverage.Percentage, p.minContractCoverage))
			}
		}
		status := "PASS"
		if !allPass {
			status = "FAIL"
		}
		avg := 0.0
		if summary != nil {
			avg = summary.AverageContractCoverage
		}
		parts = append(parts, fmt.Sprintf("Contract Coverage: %.0f%% avg, min %d%% (%s)",
			avg, p.minContractCoverage, status))
	}

	// Per-test over-specification check (consistent with per-test
	// contract coverage check above; FR-006).
	if p.maxOverSpecification > 0 {
		allPass := true
		for _, r := range reports {
			if r.OverSpecification.Count > p.maxOverSpecification {
				allPass = false
				failures = append(failures, fmt.Sprintf(
					"%s: over-specification count %d exceeds maximum %d",
					r.TestFunction, r.OverSpecification.Count, p.maxOverSpecification))
			}
		}
		status := "PASS"
		if !allPass {
			status = "FAIL"
		}
		total := 0
		if summary != nil {
			total = summary.TotalOverSpecifications
		}
		parts = append(parts, fmt.Sprintf("Over-Specifications: %d total, max %d per test (%s)",
			total, p.maxOverSpecification, status))
	}

	if len(parts) > 0 {
		_, _ = fmt.Fprintln(p.stderr, strings.Join(parts, " | "))
	}

	// Return all failures so users see every violation at once,
	// rather than fixing one at a time (Actionable Output principle).
	if len(failures) > 0 {
		return errors.New(strings.Join(failures, "\n"))
	}

	return nil
}

func newQualityCmd() *cobra.Command {
	var (
		format               string
		targetFunc           string
		verbose              bool
		includeUnexported    bool
		configPath           string
		analysisRoot         string
		contractualThresh    int
		incidentalThresh     int
		minContractCoverage  int
		maxOverSpecification int
		aiMapper             string
		aiMapperModel        string
		analyzerFlag         string
		languageFlag         string
	)

	cmd := &cobra.Command{
		Use:   "quality [packages...]",
		Short: "Assess test quality via side effect mapping",
		Long: `Analyze how well one or more packages' tests assert on the
contractual side effects of the functions they test. Reports
Contract Coverage (ratio of contractual effects that are asserted
on) and Over-Specification Score (assertions on incidental
implementation details). Accepts multiple package patterns
including ./... wildcards.

Packages without test files are skipped with a warning.`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runQuality(qualityParams{
				patterns:             args,
				format:               format,
				targetFunc:           targetFunc,
				verbose:              verbose,
				includeUnexported:    includeUnexported,
				configPath:           configPath,
				analysisRoot:         analysisRoot,
				analysisRootSet:      cmd.Flags().Changed("analysis-root"),
				contractualThresh:    contractualThresh,
				incidentalThresh:     incidentalThresh,
				minContractCoverage:  minContractCoverage,
				maxOverSpecification: maxOverSpecification,
				aiMapper:             aiMapper,
				aiMapperModel:        aiMapperModel,
				analyzerFlag:         analyzerFlag,
				languageFlag:         languageFlag,
				stdout:               os.Stdout,
				stderr:               os.Stderr,
			})
		},
	}

	cmd.Flags().StringVar(&format, "format", "text",
		"output format: text, json, or html")
	cmd.Flags().StringVar(&targetFunc, "target", "",
		"restrict analysis to tests that exercise this function")
	cmd.Flags().BoolVarP(&verbose, "verbose", "v", false,
		"show detailed assertion and mapping information")
	cmd.Flags().BoolVar(&includeUnexported, "include-unexported", false,
		"include unexported functions")
	cmd.Flags().StringVar(&configPath, "config", "",
		"path to .gaze.yaml config file (default: search CWD)")
	cmd.Flags().StringVar(&analysisRoot, "analysis-root", "",
		"analyze this directory as if gaze was started there; module/package/coverage discovery follows it, while .gaze.yaml discovery, the auto-detected .gaze/baseline.json, explicit file-path flags (--coverprofile, --baseline, --baseline-root, --config), and outputs still resolve from the invocation directory")
	cmd.Flags().IntVar(&contractualThresh, "contractual-threshold", -1,
		"override contractual confidence threshold (default: from config or 80)")
	cmd.Flags().IntVar(&incidentalThresh, "incidental-threshold", -1,
		"override incidental confidence threshold (default: from config or 50)")
	cmd.Flags().IntVar(&minContractCoverage, "min-contract-coverage", 0,
		"fail if contract coverage is below this percentage (0 = no limit)")
	cmd.Flags().IntVar(&maxOverSpecification, "max-over-specification", 0,
		"fail if over-specification count exceeds this (0 = no limit)")
	cmd.Flags().StringVar(&aiMapper, "ai-mapper", "",
		"AI backend for assertion mapping fallback: claude, gemini, ollama, or opencode")
	cmd.Flags().StringVar(&aiMapperModel, "ai-mapper-model", "",
		"model name for AI mapper (required for ollama)")
	cmd.Flags().StringVar(&analyzerFlag, "analyzer", "",
		"external analyzer binary (e.g., snake-eyes)")
	cmd.Flags().StringVar(&languageFlag, "language", "",
		"target language for analyzer discovery (e.g., python)")
	// Analyzer flags are now visible — D12 deferral lifted.

	return cmd
}

// selfCheckParams holds the parsed flags for the self-check command.
type selfCheckParams struct {
	format          string
	maxCrapload     int
	maxGazeCrapload int
	// testShort passes -short to the internal go test invocation when true.
	testShort bool
	stdout    io.Writer
	stderr    io.Writer

	// thresholdSet is true when any threshold flag was explicitly
	// provided on the command line (via cmd.Flags().Changed). Passed
	// through to crapParams for the zero-result gate (#116).
	thresholdSet bool

	// moduleRootFunc overrides findModuleRoot for testing.
	// When nil, the production findModuleRoot is called.
	moduleRootFunc func() (string, error)

	// runCrapFunc overrides the internal call to runCrap for testing.
	// When nil, runCrap is called directly with the constructed params.
	runCrapFunc func(crapParams) error
}

// runSelfCheck runs the CRAP pipeline on Gaze's own source code.
// It reports CRAPload and worst offenders by CRAP score. GazeCRAP
// is included when contract coverage data is available from the
// quality pipeline. This serves as both a dogfooding exercise and
// a code quality gate.
func runSelfCheck(p selfCheckParams) error {
	if err := cliutil.ValidateFormat(p.format); err != nil {
		return err
	}

	findRoot := p.moduleRootFunc
	if findRoot == nil {
		findRoot = func() (string, error) {
			cwd, err := os.Getwd()
			if err != nil {
				return "", fmt.Errorf("getting working directory: %w", err)
			}
			return loader.FindModuleRoot(cwd)
		}
	}
	moduleDir, err := findRoot()
	if err != nil {
		return fmt.Errorf("finding module root: %w", err)
	}

	selfOpts := crap.DefaultOptions()
	selfOpts.Stderr = p.stderr
	selfOpts.ComplexityProvider = goprovider.NewComplexityProvider()
	lineProv := goprovider.NewLineCoverageProvider(p.stderr)
	lineProv.Short = p.testShort
	selfOpts.LineCoverageProvider = lineProv

	cp := crapParams{
		patterns:        []string{"./..."},
		format:          p.format,
		opts:            selfOpts,
		maxCrapload:     p.maxCrapload,
		maxGazeCrapload: p.maxGazeCrapload,
		moduleDir:       moduleDir,
		stdout:          p.stdout,
		stderr:          p.stderr,
		thresholdSet:    p.thresholdSet,
	}

	doCrap := p.runCrapFunc
	if doCrap == nil {
		doCrap = runCrap
	}
	return doCrap(cp)
}

func newSelfCheckCmd() *cobra.Command {
	var (
		format          string
		maxCrapload     int
		maxGazeCrapload int
		testShort       bool
	)

	cmd := &cobra.Command{
		Use:   "self-check",
		Short: "Run CRAP analysis on Gaze's own source code",
		Long: `Analyze Gaze's own source code for CRAP scores, serving as
both a dogfooding exercise and a code quality gate. Reports
CRAPload and the worst offenders by CRAP score. GazeCRAP
scores are included when contract coverage data is available
(requires integration with the quality pipeline).`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runSelfCheck(selfCheckParams{
				format:          format,
				maxCrapload:     maxCrapload,
				maxGazeCrapload: maxGazeCrapload,
				testShort:       testShort,
				stdout:          os.Stdout,
				stderr:          os.Stderr,
				thresholdSet:    cmd.Flags().Changed("max-crapload") || cmd.Flags().Changed("max-gaze-crapload"),
			})
		},
	}

	cmd.Flags().StringVar(&format, "format", "text",
		"output format: text or json")
	cmd.Flags().IntVar(&maxCrapload, "max-crapload", 0,
		"fail if CRAPload exceeds this count (0 = no limit)")
	cmd.Flags().IntVar(&maxGazeCrapload, "max-gaze-crapload", 0,
		"fail if GazeCRAPload exceeds this count (0 = no limit)")
	cmd.Flags().BoolVar(&testShort, "test-short", true,
		"pass -short to internal go test invocation (default true for self-check to avoid timeouts)")

	return cmd
}

// reportParams holds the parsed flags for the report command.
// Follows the existing testable CLI pattern (see crapParams, qualityParams).
type reportParams struct {
	patterns    []string
	format      string
	adapterName string
	modelName   string
	aiTimeout   time.Duration
	// Threshold flags use *int: nil = not provided, non-nil (including *0) = active threshold.
	maxCrapload         *int
	maxGazeCrapload     *int
	minContractCoverage *int
	coverProfile        string
	analyzerFlag        string
	languageFlag        string
	analysisRoot        string
	// analysisRootSet is true when --analysis-root was explicitly provided
	// on the command line (via cmd.Flags().Changed). An omitted flag keeps
	// resolveReportModuleDir seeding from the working directory,
	// byte-identical to before the flag existed; an explicitly set value —
	// including an explicitly empty one — is resolved and validated
	// pre-flight and substitutes for that seed on both the native and
	// external paths (AR-FR-002/006, design D2).
	analysisRootSet bool
	// testShort passes -short to internal go test invocations when true.
	testShort bool
	// sections lists the report sections to analyze and render. An empty
	// slice means every section.
	sections []string
	// now stamps the report metadata clock. Nil means time.Now.
	now func() time.Time
	// gazeVersion overrides the version recorded in the report metadata.
	gazeVersion string
	// analyzeFunc overrides the analysis pipeline for testing. When nil the
	// production pipeline (or the external-analyzer pipeline) runs.
	analyzeFunc func([]string, string) (*aireport.ReportPayload, error)
	// metadata overrides the derived report metadata when set. Tests use it
	// to pin values the environment would otherwise supply.
	metadata *aireport.ReportMetadata
	ctx      context.Context
	stdout   io.Writer
	stderr   io.Writer

	// runnerFunc overrides aireport.Run for testing. When nil, aireport.Run is called.
	runnerFunc func(aireport.RunnerOptions) error
}

// runReport is the extracted, testable body of the report command.
//
// In text mode it validates the --ai flag, resolves the adapter, loads the
// system prompt, and calls the 4-step analysis pipeline via aireport.Run.
// JSON and HTML modes skip AI adapter validation entirely (FR-015).
// Threshold evaluation runs after the pipeline and may set exit code 1.
// validateReportParams checks pre-flight conditions for gaze report:
// adapter requirement in text mode, ollama model requirement, and
// coverprofile path validity. It returns the resolved section set so the
// run parses --sections exactly once.
func validateReportParams(p reportParams) (aireport.SectionSet, error) {
	if err := cliutil.ValidateFormat(p.format, "html", "markdown"); err != nil {
		return aireport.SectionSet{}, err
	}

	// Section selection and threshold compatibility are pre-flight
	// conditions (FR-028): an incompatible combination must fail before any
	// analysis runs.
	sections, err := reportSections(p)
	if err != nil {
		return aireport.SectionSet{}, err
	}
	if err := aireport.CheckThresholds(sections, aireport.ThresholdConfig{
		MaxCrapload:         p.maxCrapload,
		MaxGazeCrapload:     p.maxGazeCrapload,
		MinContractCoverage: p.minContractCoverage,
	}); err != nil {
		return aireport.SectionSet{}, err
	}

	// In text mode, --ai is required (FR-002).
	if p.format == "text" && p.adapterName == "" {
		return sections, fmt.Errorf(
			"--ai is required in text mode: must be one of \"claude\", \"gemini\", \"ollama\", or \"opencode\"",
		)
	}

	// In text mode, validate ollama requires --model (FR-003).
	if p.format == "text" && p.adapterName == "ollama" && p.modelName == "" {
		return sections, fmt.Errorf("--model is required when using ollama (FR-003)")
	}

	// Pre-flight validation for --coverprofile (FR-004, FR-005): check
	// existence and is-regular-file before the analysis pipeline starts so
	// that an invalid path produces a hard exit, not a silent partial failure.
	if p.coverProfile != "" {
		info, statErr := os.Stat(p.coverProfile)
		if statErr != nil {
			return sections, fmt.Errorf("--coverprofile %q: %w", p.coverProfile, statErr)
		}
		if info.IsDir() {
			return sections, fmt.Errorf("--coverprofile %q is a directory, not a file", p.coverProfile)
		}
	}

	return sections, nil
}

func runReport(p reportParams) error {
	sections, err := validateReportParams(p)
	if err != nil {
		return err
	}

	moduleDir, err := resolveReportModuleDir(p)
	if err != nil {
		return err
	}

	// Config discovery anchors on the invocation directory when
	// --analysis-root redirects the analysis (design D2/D3, AR-FR-004):
	// the pipeline steps, the external session, and the report's
	// docscan step read .gaze.yaml there — never from the root — while
	// resolveReportModuleDir keeps feeding every analysis-side seed
	// (packages, coverage, scan tree, session root_path). A flag-omitted
	// run keeps the module dir, byte-identical to before the flag
	// existed, and never calls the helper (the runCrap/runQuality
	// omitted-run precedent).
	configDir := moduleDir
	if p.analysisRootSet {
		configDir, err = invocationConfigDir("", p.analyzerFlag != "" || p.languageFlag != "")
		if err != nil {
			return err
		}
	}

	// Text mode is the only AI-assisted format, so it is the only one that
	// could be tempted to read the project's interactive prompt (FR-025).
	if p.format == "text" {
		printIgnoredPromptNotice(moduleDir, p.stderr)
	}

	adapterCfg := reportAdapterConfig(p)
	aiAdapter, err := buildReportAdapter(p, adapterCfg)
	if err != nil {
		return err
	}

	opts := aireport.RunnerOptions{
		Patterns:        p.patterns,
		ModuleDir:       moduleDir,
		ConfigDir:       configDir,
		Adapter:         aiAdapter,
		AdapterCfg:      adapterCfg,
		Format:          p.format,
		Sections:        sections,
		Metadata:        reportMetadata(p, moduleDir),
		Stdout:          p.stdout,
		Stderr:          p.stderr,
		StepSummaryPath: os.Getenv("GITHUB_STEP_SUMMARY"),
		CoverProfile:    p.coverProfile,
		Thresholds: aireport.ThresholdConfig{
			MaxCrapload:         p.maxCrapload,
			MaxGazeCrapload:     p.maxGazeCrapload,
			MinContractCoverage: p.minContractCoverage,
		},
		TestShort: p.testShort,
		Context:   p.ctx,
	}

	cleanup, err := applyReportAnalyzeFunc(&opts, p, moduleDir, configDir, sections)
	if err != nil {
		return err
	}
	defer cleanup()

	runFn := p.runnerFunc
	if runFn == nil {
		runFn = aireport.Run
	}

	return runFn(opts)
}

// ignoredPromptNotice is the single line gaze report prints when a project
// carries a locally customized interactive /gaze prompt.
const ignoredPromptNotice = "notice: ignoring .opencode/agents/gaze-reporter.md for gaze report (it is the interactive /gaze agent; gaze report uses built-in report-mode instructions)"

// printIgnoredPromptNotice warns, once, that gaze report does not read the
// project's interactive /gaze agent. The report pipeline always uses the
// embedded report-mode prompt, so a local customization cannot silently
// change CI output (FR-025, research R17).
func printIgnoredPromptNotice(moduleDir string, stderr io.Writer) {
	path := filepath.Join(moduleDir, ".opencode", "agents", "gaze-reporter.md")

	if _, err := os.Stat(path); err != nil {
		return
	}

	_, _ = fmt.Fprintln(stderr, ignoredPromptNotice)
}

// maxAnalysisRootRunes bounds a --analysis-root flag value embedded in a
// diagnostic (AR-FR-001): every error or warning that embeds the value
// truncates it to this many runes before %q quoting, mirroring the
// quality.SanitizeCause cap (the truncation marker counts inside the cap).
const maxAnalysisRootRunes = 200

// analysisRootEllipsis (U+2026) marks a truncated --analysis-root value.
const analysisRootEllipsis = "…"

// truncateForDiagnostic caps a flag value at maxAnalysisRootRunes runes for
// embedding in a --analysis-root error or warning. The value is otherwise
// unaltered: %q quoting (applied by the caller) renders any control
// characters or ANSI escape sequences harmlessly, and the rune cap bounds the
// diagnostic length so an over-long value cannot flood stderr or
// $GITHUB_STEP_SUMMARY (AR-FR-001, the quality.SanitizeCause precedent).
func truncateForDiagnostic(value string) string {
	if utf8.RuneCountInString(value) <= maxAnalysisRootRunes {
		return value
	}
	r := []rune(value)
	return string(r[:maxAnalysisRootRunes-1]) + analysisRootEllipsis
}

// resolveAnalysisRoot resolves the analysis root for the optional
// --analysis-root flag (design D2, AR-FR-001). An omitted flag (explicitlySet
// false — cobra's Changed() == false at the command layer; flagValue is then
// ignored) returns the process working directory with today's error wrapping,
// keeping flag-omitted runs byte-identical to before this change. A flag
// explicitly set to an empty value fails pre-flight — an empty expansion of an
// interpolated variable must not silently analyze the wrong tree — and a
// non-empty value is stat'd pre-flight (mirroring the --coverprofile
// FR-004/005 style): a missing path, a value that cannot be stat'd (the
// underlying os.Stat error text preserved), or a non-directory fails before
// any analysis starts. Every diagnostic embedding the value uses the
// truncateForDiagnostic rendering. A value that passes validation is
// canonicalized once here — filepath.Abs then filepath.EvalSymlinks — so every
// downstream consumer uses one canonical path; when symlink evaluation fails
// the run proceeds against the Abs path with a warning written to stderr (a
// nil stderr suppresses the warning).
func resolveAnalysisRoot(flagValue string, explicitlySet bool, stderr io.Writer) (string, error) {
	return resolveAnalysisRootWithEval(flagValue, explicitlySet, stderr, filepath.EvalSymlinks)
}

// resolveAnalysisRootWithEval is the testable core of resolveAnalysisRoot;
// evalSymlinks is injectable because the degraded fallback — symlink
// evaluation failing after a successful stat — is reachable in production only
// through a filesystem race, never deterministically.
func resolveAnalysisRootWithEval(flagValue string, explicitlySet bool, stderr io.Writer, evalSymlinks func(string) (string, error)) (string, error) {
	if !explicitlySet {
		// An omitted flag keeps today's behavior byte-for-byte: the
		// process working directory with today's error wrapping.
		cwd, err := os.Getwd()
		if err != nil {
			return "", fmt.Errorf("getting working directory: %w", err)
		}
		return cwd, nil
	}
	if flagValue == "" {
		// Fail closed (AR-FR-001): an explicitly empty value — e.g. the
		// empty expansion of an interpolated variable in a review
		// pipeline — must not silently fall back to the working
		// directory and analyze the wrong tree.
		return "", fmt.Errorf("--analysis-root was set to an empty value: pass a directory path, or omit the flag to analyze the working directory")
	}
	// Pre-flight validation mirroring the --coverprofile FR-004/005 style:
	// an invalid root produces a hard exit before any analysis starts,
	// preserving the underlying os.Stat error text alongside the quoted
	// value.
	info, statErr := os.Stat(flagValue)
	if statErr != nil {
		return "", fmt.Errorf("--analysis-root %q: %w", truncateForDiagnostic(flagValue), statErr)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("--analysis-root %q: not a directory", truncateForDiagnostic(flagValue))
	}
	// Canonicalize once at the analysis entry point (AR-FR-001) so two
	// filesystem names for the same tree produce identical reports.
	absPath, absErr := filepath.Abs(flagValue)
	if absErr != nil {
		return "", fmt.Errorf("--analysis-root %q: %w", truncateForDiagnostic(flagValue), absErr)
	}
	canonical, evalErr := evalSymlinks(absPath)
	if evalErr != nil {
		// A value whose symlink evaluation fails is a degraded path, not
		// a canonical one: proceed against the Abs path with a warning,
		// rendered with the same truncated, quoted form (AR-FR-001).
		if stderr != nil {
			_, _ = fmt.Fprintf(stderr,
				"warning: --analysis-root %q: symlink evaluation failed: %v; using the absolute path as the analysis root\n",
				truncateForDiagnostic(flagValue), evalErr)
		}
		return absPath, nil
	}
	return canonical, nil
}

// invocationConfigDir resolves the directory that discovered configuration
// (the .gaze.yaml walk and the auto-detected baseline) anchors on when
// --analysis-root redirects the analysis
// (openspec/changes/analysis-root-config-from-invocation-dir, design D2,
// AR-FR-004): the invocation directory — where gaze was started — never
// the analysis root. An empty invocationDir means the caller holds no
// pre-root seed (runQuality and runReport resolve the root without one) and
// derives from the process working directory, so a getwd failure fails the
// run pre-flight (the AR-FR-001 error style); runCrap passes its pre-root
// moduleDir seed so flag-set behavior stays testable through the params
// struct with no chdir (design D3). Go-native paths narrow to the enclosing
// module root via loader.FindModuleRoot — gaze started inside a submodule
// discovers the root .gaze.yaml exactly as an unredirected run does —
// degrading gracefully to the raw invocation directory when no module
// encloses it: an invocation directory outside any module still analyzes
// the root with default configuration. External-analyzer paths return the
// raw invocation directory verbatim, mirroring initExternalSession's direct
// config.LoadFromDir read — a Node/Python project has no go.mod to walk
// up to.
func invocationConfigDir(invocationDir string, external bool) (string, error) {
	return invocationConfigDirWith(invocationDir, external, os.Getwd)
}

// invocationConfigDirWith is the testable core of invocationConfigDir; only
// getwd is injectable because the remaining behavior — the FindModuleRoot
// walk and its graceful fallback — is deterministically exercisable through
// real temp-dir fixtures (the resolveAnalysisRootWithEval precedent).
func invocationConfigDirWith(invocationDir string, external bool, getwd func() (string, error)) (string, error) {
	if invocationDir == "" {
		cwd, err := getwd()
		if err != nil {
			return "", fmt.Errorf("getting working directory: %w", err)
		}
		invocationDir = cwd
	}
	if external {
		return invocationDir, nil
	}
	if moduleRoot, findErr := loader.FindModuleRoot(invocationDir); findErr == nil {
		return moduleRoot, nil
	}
	return invocationDir, nil
}

// resolveReportModuleDir resolves the directory the analysis runs from: the
// resolved analysis root for external analyzers (returned verbatim — the
// project may not be a Go module) and the Go module root found from the
// analysis root otherwise. The base dir comes from resolveAnalysisRoot
// (design D2, AR-FR-001/002/006): an omitted --analysis-root is the process
// working directory — byte-identical to before the flag existed — while an
// explicitly set value is validated and canonicalized pre-flight and
// substitutes for the working-directory seed. Either --analyzer or
// --language alone selects the external path; --language alone triggers
// tier-3 PATH-convention discovery (gaze-analyzer-<language>), matching
// runCrap/runQuality/runDocscan.
func resolveReportModuleDir(p reportParams) (string, error) {
	base, err := resolveAnalysisRoot(p.analysisRoot, p.analysisRootSet, p.stderr)
	if err != nil {
		return "", err
	}

	if p.analyzerFlag != "" || p.languageFlag != "" {
		return base, nil
	}

	moduleDir, findErr := loader.FindModuleRoot(base)
	if findErr != nil {
		return "", fmt.Errorf("finding module root: %w", findErr)
	}

	return moduleDir, nil
}

// reportAdapterConfig returns the single adapter configuration used for both
// NewAdapter and RunnerOptions.AdapterCfg.
func reportAdapterConfig(p reportParams) aireport.AdapterConfig {
	timeout := p.aiTimeout
	if timeout <= 0 {
		timeout = 10 * time.Minute
	}

	return aireport.AdapterConfig{
		Name:    p.adapterName,
		Model:   p.modelName,
		Timeout: timeout,
	}
}

// buildReportAdapter resolves the AI adapter and system prompt. Only text
// mode needs them (FR-015): native formats must not fail on adapter or
// prompt problems.
func buildReportAdapter(p reportParams, cfg aireport.AdapterConfig) (aireport.AIAdapter, error) {
	if p.format != "text" {
		return nil, nil
	}

	adapter, err := aireport.NewAdapter(cfg)
	if err != nil {
		return nil, fmt.Errorf("invalid --ai value: %w", err)
	}

	return adapter, nil
}

// reportSections parses --sections, defaulting to every section.
func reportSections(p reportParams) (aireport.SectionSet, error) {
	if len(p.sections) == 0 {
		return aireport.AllSections(), nil
	}

	return aireport.ParseSections(p.sections)
}

// applyReportAnalyzeFunc wires the run's analysis function: the injected test
// seam, the external-analyzer pipeline, or the production default. Either
// --analyzer or --language alone selects the external pipeline, matching
// runCrap/runQuality/runDocscan; the external gate stays ahead of the
// injected test seam. moduleDir roots the external session (its root_path,
// AR-FR-006) while configDir anchors the session's discovered configuration
// — the analyzer command and the exclude list (AR-FR-004,
// analysis-root-config-from-invocation-dir design D3): runReport passes its
// invocation-derived config dir, and a flag-omitted run passes the module
// dir. The returned cleanup closes the analyzer session; it is a no-op
// otherwise.
func applyReportAnalyzeFunc(opts *aireport.RunnerOptions, p reportParams, moduleDir, configDir string, sections aireport.SectionSet) (func(), error) {
	if p.analyzerFlag != "" || p.languageFlag != "" {
		analyzeFunc, cleanup, err := buildExternalReportAnalyzeFunc(
			p.ctx, p.analyzerFlag, p.languageFlag, moduleDir, configDir, p.patterns, p.stderr, sections.Steps(),
		)
		if err != nil {
			return nil, err
		}
		opts.AnalyzeFunc = analyzeFunc

		return cleanup, nil
	}

	if p.analyzeFunc != nil {
		opts.AnalyzeFunc = p.analyzeFunc
	}

	return func() {}, nil
}

// reportNow returns the clock that stamps the report metadata.
func reportNow(p reportParams) time.Time {
	if p.now != nil {
		return p.now()
	}

	return time.Now()
}

// reportMetadata returns the metadata recorded in the report header.
func reportMetadata(p reportParams, moduleDir string) aireport.ReportMetadata {
	if p.metadata != nil {
		return *p.metadata
	}

	return buildReportMetadata(moduleDir, p.gazeVersion, reportNow(p))
}

// buildReportMetadata derives the report metadata from the environment.
// The derivation rules are fixed by research R7: the module path comes from
// go.mod, the branch only from CI environment variables (no git shelling),
// and the date is UTC.
func buildReportMetadata(moduleDir, gazeVersion string, now time.Time) aireport.ReportMetadata {
	modulePath := crap.ReadModulePath(moduleDir)
	if modulePath == "" {
		modulePath = filepath.Base(moduleDir)
	}

	if gazeVersion == "" {
		gazeVersion = version
	}

	return aireport.ReportMetadata{
		ModulePath:  modulePath,
		Branch:      reportBranch(),
		GazeVersion: gazeVersion,
		Date:        now.UTC().Format("2006-01-02"),
	}
}

// reportBranch returns the CI branch name, or an empty string outside CI.
func reportBranch() string {
	if branch := os.Getenv("GITHUB_HEAD_REF"); branch != "" {
		return branch
	}

	return os.Getenv("GITHUB_REF_NAME")
}

// buildExternalReportAnalyzeFunc creates an AnalyzeFunc that runs the
// selected report steps against an external analyzer. CRAP comes from the
// analyzer's complexity, coverage, and side-effect methods; quality and
// classification come from its optional test_mapping method; docscan uses
// the optional doc_coverage method. moduleDir roots the session (its
// root_path, AR-FR-006) while configDir anchors the session's discovered
// configuration — the analyzer command and the exclude list (AR-FR-004,
// analysis-root-config-from-invocation-dir design D3): runReport passes its
// invocation-derived config dir, and a flag-omitted run passes the module
// dir. Returns the analyze function, a cleanup function (to close the
// session), and an error.
func buildExternalReportAnalyzeFunc(
	ctx context.Context,
	analyzerFlag, languageFlag, moduleDir, configDir string,
	patterns []string,
	stderr io.Writer,
	selected aireport.StepSet,
) (func([]string, string) (*aireport.ReportPayload, error), func(), error) {
	session, providers, err := initExternalSession(
		analyzerFlag, languageFlag, moduleDir, configDir, patterns, stderr)
	if err != nil {
		return nil, nil, err
	}

	analyzeFunc := func(pats []string, modDir string) (*aireport.ReportPayload, error) {
		return runExternalReport(ctx, pats, modDir, configDir, providers, session, stderr, selected)
	}

	cleanup := func() { _ = session.Close() }
	return analyzeFunc, cleanup, nil
}

// externalQualitySection is the quality section built from an external
// analyzer, together with the summary values the report header and the
// classification section need.
type externalQualitySection struct {
	JSON     json.RawMessage
	Coverage int
	Counts   *taxonomy.ClassificationCounts
}

// runExternalReportQuality builds the report's quality section from the
// external analyzer's test_mapping data. It mirrors `gaze quality --analyzer`
// and reuses that command's degradation messages so the report warns exactly
// as the command does (research R9).
func runExternalReportQuality(pats []string, modDir string, providers *adapter.Providers, sess *adapter.Session) (*externalQualitySection, error) {
	if !providers.Capabilities.TestMapping {
		return nil, fmt.Errorf(
			"analyzer %q does not support test_mapping — "+
				"contract coverage and over-specification metrics are unavailable",
			providers.AnalyzerName)
	}
	if sess == nil {
		return nil, fmt.Errorf("external analyzer session is unavailable")
	}

	results, err := providers.SideEffects.AllResults()
	if err != nil {
		return nil, fmt.Errorf("fetching side effect analysis: %w", err)
	}

	mappings, err := adapter.FetchTestMappings(sess.Client(), pats, modDir)
	if err != nil {
		return nil, fmt.Errorf("test_mapping failed for analyzer %q: %w",
			providers.AnalyzerName, err)
	}

	mappings, results = sess.ExcludeQualityInputs(mappings, results)
	reports, summary := adapter.BuildQualityFromMappings(mappings, results, sess.DiscoverTestFiles())

	raw, err := cliutil.CaptureJSON(func(w io.Writer) error {
		return quality.WriteJSON(w, reports, summary)
	})
	if err != nil {
		return nil, err
	}

	return &externalQualitySection{
		JSON:     raw,
		Coverage: int(summary.AverageContractCoverage),
		Counts:   summary.ClassificationCounts,
	}, nil
}

// externalClassificationCounts copies the analyzer's classification tally
// onto the payload summary. A nil tally leaves the summary untouched.
func externalClassificationCounts(payload *aireport.ReportPayload, counts *taxonomy.ClassificationCounts) {
	if counts == nil {
		return
	}

	payload.Summary.Contractual = counts.Contractual
	payload.Summary.Ambiguous = counts.Ambiguous
	payload.Summary.Incidental = counts.Incidental
}

// applyExternalReportQuality fills the report's quality and classification
// data from the external analyzer. A selected step that cannot run records
// a step error so the rendered report shows a warning callout instead of a
// fabricated result.
func applyExternalReportQuality(payload *aireport.ReportPayload, pats []string, modDir string, providers *adapter.Providers, sess *adapter.Session, selected aireport.StepSet) {
	// Classification counts come from the same test_mapping data as the
	// quality section, so the fetch runs when either section needs it.
	// Selecting only classification must not leave the section empty.
	if !selected.Quality && !selected.Classify {
		return
	}

	section, err := runExternalReportQuality(pats, modDir, providers, sess)
	if err != nil {
		msg := err.Error()
		if selected.Quality {
			payload.Errors.Quality = &msg
		}
		if selected.Classify {
			payload.Errors.Classify = &msg
		}

		return
	}

	if selected.Quality {
		payload.Quality = section.JSON
		coverage := section.Coverage
		payload.Summary.AvgContractCoverage = &coverage
	}

	if selected.Classify {
		// A successful mapping reports whatever it found. An all-zero tally is
		// a real result (the renderer shows a zero-row table), not a missing
		// step, so it must not be reported as unavailable.
		externalClassificationCounts(payload, section.Counts)
	}
}

// applyExternalReportCRAP fills payload with the CRAP step computed by the
// external analyzer's providers.
func applyExternalReportCRAP(payload *aireport.ReportPayload, pats []string, modDir string, providers *adapter.Providers, stderr io.Writer) error {
	opts := crap.DefaultOptions()
	opts.Stderr = stderr
	wireExternalProviders(&opts, providers)

	rpt, err := crap.Analyze(pats, modDir, opts)
	if err != nil {
		return fmt.Errorf("CRAP analysis with external analyzer: %w", err)
	}

	crapJSON, err := cliutil.CaptureJSON(func(w io.Writer) error {
		return crap.WriteJSON(w, rpt)
	})
	if err != nil {
		return err
	}

	payload.CRAP = crapJSON
	crapload := rpt.Summary.CRAPload
	payload.Summary.CRAPload = &crapload
	payload.Summary.GazeCRAPload = rpt.Summary.GazeCRAPload
	payload.Summary.TotalFunctions = rpt.Summary.TotalFunctions

	return nil
}

// applyExternalReportDocscan fills payload with the docscan step when the
// analyzer exposes the optional doc_coverage method. modDir keeps the scan
// tree root-anchored while configDir anchors the .gaze.yaml load (AR-FR-004,
// design D3).
func applyExternalReportDocscan(ctx context.Context, payload *aireport.ReportPayload, modDir, configDir string, sess *adapter.Session, stderr io.Writer) {
	if sess == nil {
		return
	}

	docscanJSON, err := aireport.RunDocscanStep(ctx, modDir, configDir, sess, stderr)
	if err != nil {
		msg := err.Error()
		payload.Errors.Docscan = &msg

		return
	}

	payload.Docscan = docscanJSON
}

// runExternalReport builds the report payload from an external analyzer.
// Each selected step is gated independently so a focused section set —
// `--sections=quality` or `--sections=classification`, for example — runs
// exactly the steps it renders instead of publishing an empty report by
// omission. moduleDir roots every analysis-side seed (patterns, the quality
// section, the session's root_path, AR-FR-006) while configDir anchors the
// docscan step's .gaze.yaml load (AR-FR-004, design D3): an invocation-side
// config dir never redirects the analysis.
func runExternalReport(ctx context.Context, pats []string, modDir, configDir string, providers *adapter.Providers, sess *adapter.Session, stderr io.Writer, selected aireport.StepSet) (*aireport.ReportPayload, error) {
	payload := &aireport.ReportPayload{}

	if selected.CRAP {
		if err := applyExternalReportCRAP(payload, pats, modDir, providers, stderr); err != nil {
			return nil, err
		}
	}

	// The external analyzer supplies quality and classification data through
	// test_mapping. When it cannot, the step error renders a warning callout
	// rather than a fabricated result.
	applyExternalReportQuality(payload, pats, modDir, providers, sess, selected)

	// The docscan step has external-analyzer support (via the optional
	// doc_coverage protocol method), so run it when selected and a session
	// is available.
	if selected.Docscan {
		applyExternalReportDocscan(ctx, payload, modDir, configDir, sess, stderr)
	}

	return payload, nil
}

// newReportCmd creates the "report" subcommand that orchestrates gaze's four
// analysis operations and formats the result using an external AI CLI.
func newReportCmd() *cobra.Command {
	var (
		format        string
		adapterName   string
		modelName     string
		aiTimeout     time.Duration
		coverProfile  string
		analyzerFlag  string
		languageFlag  string
		analysisRoot  string
		testShortFlag bool
		sectionsFlag  []string

		// Threshold raw values and "was set" flags for *int semantics.
		maxCraploadVal     int
		maxGazeCraploadVal int
		minContractCovVal  int
	)

	cmd := &cobra.Command{
		Use:   "report [packages]",
		Short: "Generate an AI-formatted quality report",
		Long: `Orchestrate gaze's four analysis operations (CRAP, quality,
classification, docscan) and pipe the combined JSON payload to an
external AI CLI for formatting into a human-readable report.

The formatted markdown report is written to stdout and optionally
appended to $GITHUB_STEP_SUMMARY for GitHub Actions Step Summary.

Examples:
  gaze report ./... --ai=claude
  gaze report ./... --ai=gemini --model=gemini-2.5-pro
  gaze report ./... --ai=ollama --model=llama3.2
  gaze report ./... --ai=opencode
  gaze report ./... --ai=opencode --model=claude-3-5-sonnet
  gaze report ./... --format=json
  gaze report ./... --format=markdown --sections=crap,quality
  gaze report ./... --ai=claude --coverprofile=coverage.out`,
		Args: cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			// Default package pattern is ./... when none specified (FR-014).
			if len(args) == 0 {
				args = []string{"./..."}
			}

			// Build *int threshold values using cmd.Flags().Changed() to
			// distinguish absent (nil) from explicitly-set zero.
			var maxCrapload, maxGazeCrapload, minContractCoverage *int
			if cmd.Flags().Changed("max-crapload") {
				maxCrapload = &maxCraploadVal
			}
			if cmd.Flags().Changed("max-gaze-crapload") {
				maxGazeCrapload = &maxGazeCraploadVal
			}
			if cmd.Flags().Changed("min-contract-coverage") {
				minContractCoverage = &minContractCovVal
			}

			p := reportParams{
				patterns:            args,
				format:              format,
				adapterName:         adapterName,
				modelName:           modelName,
				aiTimeout:           aiTimeout,
				maxCrapload:         maxCrapload,
				maxGazeCrapload:     maxGazeCrapload,
				minContractCoverage: minContractCoverage,
				coverProfile:        coverProfile,
				analyzerFlag:        analyzerFlag,
				languageFlag:        languageFlag,
				analysisRoot:        analysisRoot,
				analysisRootSet:     cmd.Flags().Changed("analysis-root"),
				testShort:           testShortFlag,
				sections:            sectionsFlag,
				now:                 time.Now,
				ctx:                 cmd.Context(),
				stdout:              cmd.OutOrStdout(),
				stderr:              cmd.ErrOrStderr(),
			}
			// Threshold evaluation and exit code are handled inside
			// runReport via aireport.Run; a non-nil error here means
			// a threshold failed or the pipeline errored.
			return runReport(p)
		},
	}

	cmd.Flags().StringVar(&format, "format", "text", "output format: text, markdown, json, or html")
	cmd.Flags().StringSliceVar(&sectionsFlag, "sections", []string{"crap", "quality", "classification", "health"},
		"report sections to analyze and render: crap, quality, classification, health (default all)")
	cmd.Flags().StringVar(&adapterName, "ai", "", "AI adapter: claude, gemini, ollama, or opencode")
	cmd.Flags().StringVar(&modelName, "model", "", "model name (required for ollama)")
	cmd.Flags().DurationVar(&aiTimeout, "ai-timeout", 10*time.Minute, "AI adapter timeout")
	cmd.Flags().IntVar(&maxCraploadVal, "max-crapload", 0, "fail if CRAPload exceeds N")
	cmd.Flags().IntVar(&maxGazeCraploadVal, "max-gaze-crapload", 0, "fail if GazeCRAPload exceeds N")
	cmd.Flags().IntVar(&minContractCovVal, "min-contract-coverage", 0, "fail if avg contract coverage is below N%")
	cmd.Flags().StringVar(&coverProfile, "coverprofile", "", "path to a pre-generated coverage profile (skips internal go test run)")
	cmd.Flags().StringVar(&analyzerFlag, "analyzer", "", "external analyzer binary (e.g., snake-eyes)")
	cmd.Flags().StringVar(&languageFlag, "language", "", "target language for analyzer discovery (e.g., python)")
	cmd.Flags().StringVar(&analysisRoot, "analysis-root", "",
		"analyze this directory as if gaze was started there; module/package/coverage discovery follows it, while .gaze.yaml discovery, the auto-detected .gaze/baseline.json, explicit file-path flags (--coverprofile, --baseline, --baseline-root, --config), and outputs still resolve from the invocation directory")
	cmd.Flags().BoolVar(&testShortFlag, "test-short", false, "pass -short to internal go test invocation (faster, less accurate coverage)")

	return cmd
}

// buildAIMapperFunc creates a quality.AIMapperFunc that delegates to
// the specified AI adapter backend. The returned function calls
// BuildAIMapperPrompt to construct the prompt, passes it to the
// adapter's Format method, and parses the response with
// ParseAIMapperResponse.
//
// Valid backend names are "claude", "gemini", "ollama", and "opencode".
// The model parameter is required for ollama and optional for other
// backends. Returns an error if the backend name is not in the
// allowlist or if ollama is specified without a model.
// Binary availability is validated at call time (not at construction
// time), so the returned function may fail when invoked if the
// backend binary is not on PATH.
func buildAIMapperFunc(backend, model string) (quality.AIMapperFunc, error) {
	if backend == "ollama" && model == "" {
		return nil, fmt.Errorf("--ai-mapper=ollama requires --ai-mapper-model to be set")
	}

	cfg := aireport.AdapterConfig{
		Name:    backend,
		Model:   model,
		Timeout: 2 * time.Minute,
	}
	aiAdapter, err := aireport.NewAdapter(cfg)
	if err != nil {
		return nil, fmt.Errorf("invalid --ai-mapper value: %w", err)
	}

	// System prompt provides static instructions; the per-assertion
	// context goes as the payload. This matches the adapter convention
	// where system prompt = agent persona and payload = data.
	const systemPrompt = "You are an assertion-to-side-effect mapper. " +
		"Given a test assertion and a list of side effects, determine " +
		"which side effect (if any) the assertion verifies. " +
		"Respond with ONLY the effect ID, or NONE if no match."

	return func(ctx quality.AIMapperContext) (string, error) {
		prompt := quality.BuildAIMapperPrompt(ctx)

		result, formatErr := aiAdapter.Format(
			context.Background(),
			systemPrompt,
			strings.NewReader(prompt),
		)
		if formatErr != nil {
			return "", fmt.Errorf("AI mapper %s: %w", backend, formatErr)
		}

		// Build valid IDs map from the context's side effects.
		validIDs := make(map[string]bool, len(ctx.SideEffects))
		for _, se := range ctx.SideEffects {
			validIDs[se.ID] = true
		}

		return quality.ParseAIMapperResponse(result, validIDs), nil
	}, nil
}
