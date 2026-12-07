package adapter

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"time"

	"github.com/unbound-force/gaze/v2/internal/config"
	"github.com/unbound-force/gaze/v2/internal/crap"
	"github.com/unbound-force/gaze/v2/internal/pathglob"
	"github.com/unbound-force/gaze/v2/internal/protocol"
	"github.com/unbound-force/gaze/v2/internal/taxonomy"
)

// Providers holds the constructed provider adapters ready to be
// passed to crap.Options.
type Providers struct {
	// Complexity is the external complexity provider.
	Complexity crap.ComplexityProvider

	// LineCoverage is the external line coverage provider.
	LineCoverage crap.LineCoverageProvider

	// ContractCoverage is the external contract coverage provider.
	// Nil when test_mapping capability is false.
	ContractCoverage crap.ContractCoverageProvider

	// CognitiveComplexity is the external cognitive complexity
	// provider. Nil when the cognitive_complexity capability is false.
	CognitiveComplexity crap.CognitiveComplexityProvider

	// SideEffects provides access to the side effect analyzer for
	// commands (like gaze quality) that need direct access to
	// per-function analysis results beyond what the contract
	// coverage provider exposes.
	SideEffects *ExternalSideEffectAnalyzer

	// Capabilities is the analyzer's declared capabilities from
	// the initialize handshake.
	Capabilities protocol.Capabilities

	// AnalyzerName is the human-readable analyzer name.
	AnalyzerName string

	// Language is the primary language the analyzer targets.
	Language string

	// LanguageVersion is the runtime/compiler version for the
	// target language.
	LanguageVersion string

	// Exclude is the analyzer-wide exclude list from .gaze.yaml,
	// forwarded to the analyzer at initialize and applied again by
	// gaze to the results (crap.Options.Exclude). Nil when unset.
	Exclude []string
}

// Session manages the full protocol lifecycle with an external
// analyzer: spawn binary, initialize (get capabilities), construct
// provider adapters, and shutdown.
//
// Design decision D2: Protocol lifecycle matches Issue #95.
type Session struct {
	client   *protocol.Client
	binary   string
	args     []string
	rootDir  string
	patterns []string
	stderr   io.Writer
	config   *config.GazeConfig

	// caps is populated after Initialize.
	caps     protocol.Capabilities
	language string
	initDone bool

	// testFiles holds the analyzer-reported test file paths (cleaned,
	// relative to rootDir) discovered during Initialize. Nil when the
	// analyzer does not advertise the discover capability or the discover
	// call failed. Used to filter test files out of CRAP scoring and to
	// gate the quality "no contract expected" sentinel.
	testFiles map[string]bool

	// discoverTimeout bounds the discover call during Initialize. Defaults
	// to protocol.ShortTimeout; overridable in tests so the timeout
	// fail-fast path can be exercised without waiting the full 30s.
	discoverTimeout time.Duration
}

// NewSession creates a new session for the given analyzer binary.
// The binary is not spawned until Initialize is called. The cfg
// parameter provides classification thresholds for ComputeScore;
// when nil, DefaultConfig is used.
func NewSession(binary string, args []string, rootDir string, patterns []string, stderr io.Writer, cfg *config.GazeConfig) *Session {
	return &Session{
		binary:          binary,
		args:            args,
		rootDir:         rootDir,
		patterns:        patterns,
		stderr:          stderr,
		config:          cfg,
		discoverTimeout: protocol.ShortTimeout,
	}
}

// Initialize spawns the analyzer binary and performs the initialize
// handshake. Returns the Providers struct with all adapters ready
// for use with crap.Options.
//
// The caller must call Close when done to shut down the analyzer.
func (s *Session) Initialize() (*Providers, error) {
	client, err := protocol.NewClient(s.binary, s.args...)
	if err != nil {
		return nil, fmt.Errorf("spawning analyzer %s: %w", s.binary, err)
	}
	s.client = client

	// Initialize handshake with short timeout (D10).
	ctx, cancel := context.WithTimeout(context.Background(), protocol.ShortTimeout)
	defer cancel()

	resp, err := s.client.Call(ctx, protocol.MethodInitialize, protocol.InitializeParams{
		RootPath: s.rootDir,
		Exclude:  s.exclude(),
	})
	if err != nil {
		_ = s.client.Close()
		return nil, fmt.Errorf("initialize handshake: %w", err)
	}
	if resp.Error != nil {
		_ = s.client.Close()
		return nil, fmt.Errorf("initialize error: %s (code %d)", resp.Error.Message, resp.Error.Code)
	}

	var initResult protocol.InitializeResult
	if err := json.Unmarshal(resp.Result, &initResult); err != nil {
		_ = s.client.Close()
		return nil, fmt.Errorf("parsing initialize result: %w", err)
	}

	s.caps = initResult.Capabilities
	s.language = initResult.Language
	s.initDone = true

	// Discover source/test files once (before provider construction) so the
	// complexity provider can filter test files out of CRAP scoring and the
	// quality path can gate the "no contract expected" sentinel (D2).
	if err := s.discoverTestFiles(); err != nil {
		_ = s.client.Close()
		return nil, fmt.Errorf("discover: %w", err)
	}

	// Construct provider adapters.
	complexityProvider := NewExternalComplexityProvider(s.client, s.testFiles)
	coverageProvider := NewExternalLineCoverageProvider(s.client)

	sideEffectAnalyzer := NewExternalSideEffectAnalyzer(
		s.client, s.caps, s.rootDir, s.patterns, s.stderr, s.config,
	)

	var contractProvider crap.ContractCoverageProvider
	if s.caps.TestMapping {
		contractProvider = NewExternalContractCoverageProvider(
			s.client, s.caps, sideEffectAnalyzer,
			s.rootDir, s.patterns, s.stderr,
		)
	}

	var cognitiveProvider crap.CognitiveComplexityProvider
	if s.caps.CognitiveComplexity {
		cognitiveProvider = NewExternalCognitiveComplexityProvider(s.client)
	}

	return &Providers{
		Complexity:          complexityProvider,
		LineCoverage:        coverageProvider,
		ContractCoverage:    contractProvider,
		CognitiveComplexity: cognitiveProvider,
		SideEffects:         sideEffectAnalyzer,
		Capabilities:        initResult.Capabilities,
		AnalyzerName:        initResult.AnalyzerName,
		Language:            initResult.Language,
		LanguageVersion:     initResult.LanguageVersion,
		Exclude:             s.exclude(),
	}, nil
}

// exclude returns the analyzer-wide exclude list from the session config,
// or nil when no config is set.
func (s *Session) exclude() []string {
	if s.config == nil {
		return nil
	}
	return s.config.Exclude
}

// ExcludeQualityInputs drops test mappings whose test file matches the
// analyzer-wide exclude list and analysis results whose target location
// matches it, so excluded code contributes nothing to quality reports.
// Analyzers older than protocol 1.3.0 do not prune excluded files
// themselves; this keeps the result correct for them. The inputs are
// returned unchanged when the list is empty.
func (s *Session) ExcludeQualityInputs(
	mappings []protocol.AssertionMappingData,
	results []taxonomy.AnalysisResult,
) ([]protocol.AssertionMappingData, []taxonomy.AnalysisResult) {
	exclude := s.exclude()
	if len(exclude) == 0 {
		return mappings, results
	}
	isExcluded := func(p string) bool {
		return p != "" && pathglob.MatchAny(exclude, pathglob.Rel(s.rootDir, p))
	}

	keptMappings := make([]protocol.AssertionMappingData, 0, len(mappings))
	for _, m := range mappings {
		if !isExcluded(m.TestFile) {
			keptMappings = append(keptMappings, m)
		}
	}
	keptResults := make([]taxonomy.AnalysisResult, 0, len(results))
	for _, r := range results {
		if !isExcluded(r.Target.Location) {
			keptResults = append(keptResults, r)
		}
	}
	return keptMappings, keptResults
}

// DiscoverTestFiles returns the analyzer-reported test file paths discovered
// during Initialize, or nil when discovery is unavailable. The returned map is
// a defensive copy — mutating it does not affect session state.
func (s *Session) DiscoverTestFiles() map[string]bool {
	if s.testFiles == nil {
		return nil
	}
	out := make(map[string]bool, len(s.testFiles))
	for k, v := range s.testFiles {
		out[k] = v
	}
	return out
}

// discoverTestFiles performs the discover call (gated on the discover
// capability) and populates s.testFiles. Failure handling splits on whether
// the analyzer subprocess survived the call:
//
//   - A timeout kills the shared analyzer subprocess (the transport kills on
//     context deadline), leaving the client unusable for every subsequent
//     provider call. This is returned as an error so Initialize fails fast
//     instead of continuing with a poisoned client.
//   - Protocol errors and result-unmarshal errors leave the subprocess alive,
//     so they degrade gracefully: a warning is logged to stderr and testFiles
//     stays nil (no filtering, no data loss).
func (s *Session) discoverTestFiles() error {
	if !s.caps.Discover {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), s.discoverTimeout)
	defer cancel()

	result, err := callAndUnmarshal[protocol.DiscoverResult](ctx, s.client, protocol.MethodDiscover, protocol.DiscoverParams{RootPath: s.rootDir})
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return fmt.Errorf("discover timed out: %w", err)
		}
		if s.stderr != nil {
			_, _ = fmt.Fprintf(s.stderr, "warning: discover failed: %v\n", err)
		}
		return nil
	}

	s.testFiles = make(map[string]bool, len(result.TestFiles))
	for _, tf := range result.TestFiles {
		s.testFiles[filepath.Clean(tf)] = true
	}
	return nil
}

// Client returns the underlying protocol client. Callers can use this
// to make direct protocol calls (e.g., FetchTestMappings) outside the
// provider pipeline.
func (s *Session) Client() *protocol.Client {
	return s.client
}

// DocCoverage calls the doc_coverage protocol method on the external
// analyzer and returns the result. Returns nil when the analyzer does
// not support doc_coverage (capabilities check) or when the session
// has not been initialized. Uses AnalysisTimeout for the call context.
func (s *Session) DocCoverage(ctx context.Context, params protocol.DocCoverageParams) (*protocol.DocCoverageResult, error) {
	if !s.initDone {
		return nil, nil
	}
	if !s.caps.DocCoverage {
		return nil, nil
	}

	// Respect caller-provided deadline; otherwise apply AnalysisTimeout.
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, protocol.AnalysisTimeout)
		defer cancel()
	}

	result, err := callAndUnmarshal[protocol.DocCoverageResult](ctx, s.client, protocol.MethodDocCoverage, params)
	if err != nil {
		return nil, err
	}

	return &result, nil
}

// Analyze calls the analyze protocol method on the external analyzer
// and returns the result. Returns nil when the session has not been
// initialized. Uses AnalysisTimeout when the caller-provided context
// has no deadline.
func (s *Session) Analyze(ctx context.Context, params protocol.AnalyzeParams) (*protocol.AnalyzeResult, error) {
	if !s.initDone {
		return nil, nil
	}

	// Respect caller-provided deadline; otherwise apply AnalysisTimeout.
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, protocol.AnalysisTimeout)
		defer cancel()
	}

	result, err := callAndUnmarshal[protocol.AnalyzeResult](ctx, s.client, protocol.MethodAnalyze, params)
	if err != nil {
		return nil, err
	}

	return &result, nil
}

// Language returns the target language declared by the analyzer during
// initialization. Returns empty string if the session has not been
// initialized.
func (s *Session) Language() string {
	if !s.initDone {
		return ""
	}
	return s.language
}

// DocscanData holds the raw data fetched from an external analyzer
// for use with apidoc.Analyze. See [Session.FetchDocscanData].
type DocscanData struct {
	// DocCoverage is the native doc_coverage result from the analyzer.
	// Nil when the capability is unsupported or the call failed.
	DocCoverage *protocol.DocCoverageResult

	// Functions is the list of analyzed functions from the analyze call.
	Functions []protocol.AnalyzedFunction
}

// FetchDocscanData calls DocCoverage and Analyze in sequence and
// returns the combined data for API documentation coverage analysis.
// DocCoverage failure is non-fatal — the returned DocCoverage will be
// nil and a warning is logged to stderr. An error is returned only
// when the Analyze call fails. Callers that want graceful degradation
// on Analyze failure should check the error and proceed accordingly.
func (s *Session) FetchDocscanData(ctx context.Context, rootPath string, patterns []string, stderr io.Writer) (*DocscanData, error) {
	data := &DocscanData{}

	// DocCoverage is optional — failures fall back to heuristic.
	docCov, docCovErr := s.DocCoverage(ctx, protocol.DocCoverageParams{
		RootPath: rootPath,
		Patterns: patterns,
	})
	if docCovErr != nil {
		_, _ = fmt.Fprintf(stderr, "warning: doc_coverage call failed, falling back to heuristic: %v\n", docCovErr)
	} else {
		data.DocCoverage = docCov
	}

	// Analyze provides the function list for heuristic coverage.
	result, err := s.Analyze(ctx, protocol.AnalyzeParams{
		RootPath: rootPath,
		Patterns: patterns,
	})
	if err != nil {
		return data, fmt.Errorf("analyze: %w", err)
	}
	if result != nil {
		data.Functions = result.Functions
	}

	return data, nil
}

// Close sends a shutdown request to the analyzer and waits for the
// subprocess to exit. Safe to call even if Initialize was not called
// or failed.
func (s *Session) Close() error {
	if s.client == nil {
		return nil
	}
	return s.client.Close()
}
