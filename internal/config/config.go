// Package config handles loading and providing Gaze configuration
// from .gaze.yaml files with sensible defaults.
package config

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/unbound-force/gaze/v2/internal/pathglob"
)

// Thresholds defines the confidence score boundaries for
// classification labels.
type Thresholds struct {
	// Contractual is the minimum confidence for the contractual
	// label. Scores >= this value are classified as contractual.
	Contractual int `yaml:"contractual"`

	// Incidental is the upper bound for the incidental label.
	// Scores < this value are classified as incidental.
	Incidental int `yaml:"incidental"`
}

// DocScan defines document scanning configuration.
type DocScan struct {
	// Exclude is a list of glob patterns for files to exclude
	// from document scanning.
	Exclude []string `yaml:"exclude"`

	// Include is a list of glob patterns for files to include.
	// If set, only matching files are processed, overriding the
	// default full-repo scan.
	Include []string `yaml:"include"`

	// Timeout is the maximum duration for document scanning.
	Timeout time.Duration `yaml:"-"`

	// TimeoutStr is the string representation for YAML parsing.
	TimeoutStr string `yaml:"timeout"`
}

// ClassificationConfig groups all classification-related settings.
type ClassificationConfig struct {
	// Thresholds defines the confidence score boundaries.
	Thresholds Thresholds `yaml:"thresholds"`

	// DocScan defines document scanning configuration.
	DocScan DocScan `yaml:"doc_scan"`
}

// BaselineConfig defines settings for CRAP score baseline comparison.
type BaselineConfig struct {
	// File is the path to the baseline JSON file.
	// Default: ".gaze/baseline.json"
	File string `yaml:"file"`

	// Epsilon is the minimum score delta to trigger a
	// regression or improvement classification. Must be >= 0.
	// Default: 0.5
	Epsilon float64 `yaml:"epsilon"`

	// NewFunctionThreshold is the CRAP score above which a new
	// function (not in the baseline) is classified as a
	// violation. Must be > 0. Default: 30.
	NewFunctionThreshold float64 `yaml:"new_function_threshold"`

	// NewFunctionGazeCRAPThreshold is the GazeCRAP score above
	// which a new function is classified as a violation. Evaluated
	// independently from NewFunctionThreshold — either metric
	// exceeding its threshold triggers a violation. Must be > 0.
	// Default: 30.
	NewFunctionGazeCRAPThreshold float64 `yaml:"new_function_gaze_crap_threshold"`
}

// AnalyzerEntry configures an external analyzer binary for a
// specific language. Used in the analyzers section of .gaze.yaml.
type AnalyzerEntry struct {
	// Command is the analyzer binary name or path.
	Command string `yaml:"command"`

	// Args is the list of arguments to pass to the binary.
	// Typically ["--stdio"].
	Args []string `yaml:"args"`
}

// AnalyzersConfig maps language names to their analyzer
// configurations. Example:
//
//	analyzers:
//	  python:
//	    command: snake-eyes
//	    args: ["--stdio"]
type AnalyzersConfig map[string]AnalyzerEntry

// GazeConfig is the top-level configuration loaded from .gaze.yaml.
type GazeConfig struct {
	// Classification holds classification-related settings.
	Classification ClassificationConfig `yaml:"classification"`

	// Baseline holds baseline comparison settings.
	Baseline BaselineConfig `yaml:"baseline"`

	// Analyzers maps language names to external analyzer binary
	// configurations. Used by the three-tier discovery mechanism
	// (CLI flag → config → PATH convention).
	Analyzers AnalyzersConfig `yaml:"analyzers"`

	// Exclude is a list of glob patterns, relative to the project
	// root, for source files to leave out of CRAP, GazeCRAP and
	// quality scoring (e.g. ".opencode/**"). Applied on the Go-native
	// path and forwarded to external analyzers. Pattern syntax is
	// documented in package pathglob. Default: empty.
	Exclude []string `yaml:"exclude"`
}

// DefaultConfig returns a GazeConfig with sensible defaults.
// The default exclude list matches FR-009.
func DefaultConfig() *GazeConfig {
	return &GazeConfig{
		Baseline: BaselineConfig{
			File:                         ".gaze/baseline.json",
			Epsilon:                      0.5,
			NewFunctionThreshold:         30,
			NewFunctionGazeCRAPThreshold: 30,
		},
		Classification: ClassificationConfig{
			Thresholds: Thresholds{
				Contractual: 80,
				Incidental:  50,
			},
			DocScan: DocScan{
				Exclude: []string{
					"vendor/**",
					"node_modules/**",
					".git/**",
					"testdata/**",
					"CHANGELOG.md",
					"CONTRIBUTING.md",
					"CODE_OF_CONDUCT.md",
					"LICENSE",
					"LICENSE.md",
				},
				Include:    nil,
				Timeout:    30 * time.Second,
				TimeoutStr: "30s",
			},
		},
	}
}

// LoadFromDir loads the GazeConfig from the given module directory by
// looking for .gaze.yaml. This is a best-effort loader: if the config
// file is missing, it returns DefaultConfig() with no warning.
// If the file exists but is malformed or fails validation, it writes
// a warning to stderr and returns DefaultConfig().
//
// If stderr is nil, warnings are silently discarded.
// Use this when callers treat config as an optimization hint rather
// than a hard requirement.
func LoadFromDir(moduleDir string, stderr io.Writer) *GazeConfig {
	cfgPath := filepath.Join(moduleDir, ".gaze.yaml")
	cfg, err := Load(cfgPath)
	if err != nil {
		if stderr != nil {
			_, _ = fmt.Fprintf(stderr, "warning: config %q rejected, using defaults: %v\n", cfgPath, err)
		}
		return DefaultConfig()
	}
	return cfg
}

// Load reads a .gaze.yaml configuration file from the given path.
// If the file does not exist, it returns DefaultConfig without error.
// If the file exists but is invalid, it returns an error.
func Load(path string) (*GazeConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return DefaultConfig(), nil
		}
		return nil, fmt.Errorf("reading config %q: %w", path, err)
	}

	cfg := DefaultConfig()
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parsing config %q: %w", path, err)
	}

	// Validate baseline configuration.
	if cfg.Baseline.Epsilon < 0 {
		return nil, fmt.Errorf("baseline.epsilon must be >= 0, got %g", cfg.Baseline.Epsilon)
	}
	if cfg.Baseline.NewFunctionThreshold <= 0 {
		return nil, fmt.Errorf("baseline.new_function_threshold must be > 0, got %g",
			cfg.Baseline.NewFunctionThreshold)
	}
	if cfg.Baseline.NewFunctionGazeCRAPThreshold <= 0 {
		return nil, fmt.Errorf("baseline.new_function_gaze_crap_threshold must be > 0, got %g",
			cfg.Baseline.NewFunctionGazeCRAPThreshold)
	}

	// Validate classification thresholds.
	ct := cfg.Classification.Thresholds.Contractual
	it := cfg.Classification.Thresholds.Incidental
	if ct < 1 || ct > 99 {
		return nil, fmt.Errorf(
			"classification.thresholds.contractual must be in [1, 99], got %d", ct)
	}
	if it < 1 || it > 99 {
		return nil, fmt.Errorf(
			"classification.thresholds.incidental must be in [1, 99], got %d", it)
	}
	if ct <= it {
		return nil, fmt.Errorf(
			"classification.thresholds.contractual (%d) must be greater than incidental (%d)",
			ct, it)
	}

	// Validate analyzer-wide exclude patterns.
	if err := validateExclude(cfg.Exclude); err != nil {
		return nil, err
	}

	// Parse timeout string if provided.
	if err := applyDocScanTimeout(cfg); err != nil {
		return nil, err
	}

	return cfg, nil
}

// validateExclude rejects analyzer-wide exclude patterns that are not
// valid globs relative to the project root. It is extracted from Load so
// Load's cyclomatic complexity stays well below the GazeCRAP threshold —
// complexity alone floors GazeCRAP, so no amount of coverage can
// compensate for a Load that grows past it.
func validateExclude(patterns []string) error {
	for i, pattern := range patterns {
		if err := pathglob.Validate(pattern); err != nil {
			return fmt.Errorf("exclude[%d]: %w", i, err)
		}
	}
	return nil
}

// applyDocScanTimeout parses cfg.Classification.DocScan.TimeoutStr, when
// set, into cfg.Classification.DocScan.Timeout. It is a no-op when the
// string is empty. Like validateExclude, it is extracted from Load so
// Load's cyclomatic complexity stays well below the GazeCRAP threshold.
func applyDocScanTimeout(cfg *GazeConfig) error {
	if cfg.Classification.DocScan.TimeoutStr == "" {
		return nil
	}
	d, err := time.ParseDuration(cfg.Classification.DocScan.TimeoutStr)
	if err != nil {
		return fmt.Errorf("parsing doc_scan.timeout %q: %w",
			cfg.Classification.DocScan.TimeoutStr, err)
	}
	cfg.Classification.DocScan.Timeout = d
	return nil
}
