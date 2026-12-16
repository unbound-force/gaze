// Package crap computes CRAP scores for Go functions.
package crap

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/unbound-force/gaze/v2/internal/pathglob"
	"github.com/unbound-force/gaze/v2/internal/taxonomy"
)

// Options configures CRAP analysis.
type Options struct {
	// CoverProfile is the path to a coverage profile file.
	// If empty, Gaze will generate one automatically.
	CoverProfile string

	// CRAPThreshold is the threshold for flagging a function as
	// "crappy". Default: 15.
	CRAPThreshold float64

	// GazeCRAPThreshold is the threshold for GazeCRAP. Default: 15.
	// Used only when contract coverage is available.
	GazeCRAPThreshold float64

	// IgnoreGenerated excludes functions in files with
	// "// Code generated" headers. Default: true.
	IgnoreGenerated bool

	// Stderr receives warnings about files that could not be parsed
	// during coverage analysis. If nil, warnings are suppressed.
	Stderr io.Writer

	// ComplexityProvider computes per-function cyclomatic complexity.
	// Required — Analyze returns an error if nil.
	ComplexityProvider ComplexityProvider

	// LineCoverageProvider produces per-function line coverage data.
	// Required — Analyze returns an error if nil.
	LineCoverageProvider LineCoverageProvider

	// ContractCoverageProvider builds a contract coverage lookup
	// function for GazeCRAP scoring. When nil, GazeCRAP fields
	// remain unavailable.
	ContractCoverageProvider ContractCoverageProvider

	// CognitiveComplexityProvider computes per-function cognitive
	// complexity. When nil, cognitive complexity fields remain
	// unavailable.
	CognitiveComplexityProvider CognitiveComplexityProvider

	// CognitiveComplexityThreshold is the threshold used to count
	// functions exceeding the cognitive complexity gate. When 0, the
	// exceeded count is not tracked. Default: 0.
	CognitiveComplexityThreshold int

	// SSADegradedDetails is the cause-bearing input destined for
	// Summary.SSADegradedDetails: each entry pairs a degraded
	// package with its underlying cause (see
	// taxonomy.SSADegradedPackage) and is index-aligned with the
	// package paths surfaced as Summary.SSADegradedPackages.
	// Populated by callers whose contract coverage pipeline observed
	// per-package SSA degradation; empty means no cause data, and
	// the summary still reports degraded package names alone.
	SSADegradedDetails []taxonomy.SSADegradedPackage

	// SSAAllDegraded is the all-degraded input flag destined for
	// Summary.SSAAllDegraded: true when SSA construction failed for
	// every analyzed package in the run, signalling a tooling
	// limitation rather than a coverage gap. Deliberately a plain
	// bool, not *bool, per the human-approved spec-review advisory
	// (single nullability contract, mirroring Summary.SSAAllDegraded):
	// the zero value false means "not all degraded or unknown", so an
	// unset Options never fabricates the flag.
	SSAAllDegraded bool

	// Exclude is a list of glob patterns (package pathglob syntax),
	// relative to the module root. Scores whose file matches any
	// pattern are dropped before the summary is built, so they count
	// toward no CRAP, GazeCRAP or cognitive metric. Default: empty.
	Exclude []string
}

// ContractCoverageInfo carries contract coverage data from the
// quality pipeline to the CRAP scoring pipeline. It includes
// diagnostic information about why coverage is what it is.
type ContractCoverageInfo struct {
	// Percentage is the contract coverage percentage (0-100).
	Percentage float64

	// Reason explains why coverage is what it is. Empty string
	// for normal coverage. Values:
	//   "all_effects_ambiguous"    — all effects classified ambiguous
	//   "all_effects_unclassified" — effects exist but none have classification data (external analyzer)
	//   "no_effects_detected"     — function has no side effects
	//   "no_test_coverage"        — effects were detected but no test targets this function
	//   "no_assertions_mapped"    — effects exist but none mapped
	Reason string

	// MinConfidence is the lowest classification confidence across
	// all side effects. Zero if no effects.
	MinConfidence int

	// MaxConfidence is the highest classification confidence across
	// all side effects. Zero if no effects.
	MaxConfidence int
}

// DefaultOptions returns options with sensible defaults.
func DefaultOptions() Options {
	return Options{
		CRAPThreshold:     15,
		GazeCRAPThreshold: 15,
		IgnoreGenerated:   true,
	}
}

// Analyze computes CRAP scores for all functions in the given
// package patterns. Returns a *Report containing per-function scores
// and a summary, or an error if providers are nil or analysis fails.
//
// Callers must construct and provide ComplexityProvider and
// LineCoverageProvider via Options. The crap package does not import
// any Go-specific analysis packages — providers encapsulate all
// language-specific logic (see design decision D3).
func Analyze(patterns []string, moduleDir string, opts Options) (*Report, error) {
	if opts.ComplexityProvider == nil {
		return nil, fmt.Errorf("ComplexityProvider is required")
	}
	if opts.LineCoverageProvider == nil {
		return nil, fmt.Errorf("LineCoverageProvider is required")
	}

	if opts.CRAPThreshold <= 0 {
		opts.CRAPThreshold = 15
	}

	// Step 1: Get line coverage via provider.
	funcCoverages, err := opts.LineCoverageProvider.Coverage(patterns, moduleDir, opts.CoverProfile)
	if err != nil {
		return nil, fmt.Errorf("line coverage: %w", err)
	}

	// Step 2: Compute cyclomatic complexity via provider.
	complexityStats, err := opts.ComplexityProvider.Analyze(patterns, moduleDir)
	if err != nil {
		return nil, fmt.Errorf("complexity analysis: %w", err)
	}

	// Step 3: Build coverage lookup map (file:line → coverage).
	// buildCoverMap and coverMaps stay in analyze.go (D8).
	coverMap := buildCoverMap(funcCoverages)

	// Step 4: Resolve contract coverage via provider (if set).
	var ccFunc func(pkg, function string) (ContractCoverageInfo, bool)
	var ssaDegradedPkgs []string
	if opts.ContractCoverageProvider != nil {
		fn, degradedPkgs, ccErr := opts.ContractCoverageProvider.Build(patterns, moduleDir)
		if ccErr != nil {
			// Graceful degradation: log warning, continue without
			// GazeCRAP.
			if opts.Stderr != nil {
				_, _ = fmt.Fprintf(opts.Stderr, "warning: contract coverage provider failed: %v\n", ccErr)
			}
		} else {
			ccFunc = fn
			ssaDegradedPkgs = degradedPkgs
		}
	}

	// Step 5: Join complexity with coverage and compute CRAP.
	scores := computeScores(complexityStats, coverMap, opts, ccFunc)

	// Step 5a: Compute cognitive complexity and GazeCRAP-CC if provider is set.
	applyCognitiveComplexity(scores, patterns, moduleDir, opts)

	// Step 5b: Relativize file paths for portable JSON output.
	// computeScores uses absolute paths for coverage lookups, but the
	// final report should contain paths relative to the module root.
	for i := range scores {
		if rel, err := filepath.Rel(moduleDir, scores[i].File); err == nil {
			scores[i].File = rel
		}
	}

	// Step 5c: Drop functions in excluded files before summarizing.
	scores = excludeScores(scores, moduleDir, opts.Exclude)

	// Step 6: Build summary.
	summary := buildSummary(scores, opts, ssaDegradedPkgs)

	return &Report{
		Scores:  scores,
		Summary: summary,
	}, nil
}

// excludeScores returns scores without the entries whose file matches
// any of the exclude patterns. File paths may be module-relative or
// absolute. The input slice is returned unchanged when exclude is empty.
func excludeScores(scores []Score, moduleDir string, exclude []string) []Score {
	if len(exclude) == 0 {
		return scores
	}
	kept := scores[:0]
	for _, s := range scores {
		if pathglob.MatchAny(exclude, pathglob.Rel(moduleDir, s.File)) {
			continue
		}
		kept = append(kept, s)
	}
	return kept
}

// applyCognitiveComplexity enriches scores with cognitive complexity and
// GazeCRAP-CC when a cognitive complexity provider is configured. When the
// provider fails, it logs a warning and leaves cognitive fields unset
// (graceful degradation).
func applyCognitiveComplexity(scores []Score, patterns []string, moduleDir string, opts Options) {
	if opts.CognitiveComplexityProvider == nil {
		return
	}

	ccStats, ccErr := opts.CognitiveComplexityProvider.Analyze(patterns, moduleDir)
	if ccErr != nil {
		if opts.Stderr != nil {
			_, _ = fmt.Fprintf(opts.Stderr, "warning: cognitive complexity provider failed: %v\n", ccErr)
		}
		return
	}

	ccLookup := buildCognitiveLookup(ccStats)
	for i := range scores {
		cc, ok := ccLookup[cognitiveKey{file: scores[i].File, function: scores[i].Function}]
		if !ok {
			continue
		}
		scores[i].CognitiveComplexity = &cc
		gazeCRAPCC := CognitiveFormula(cc, scores[i].LineCoverage)
		scores[i].GazeCRAPCC = &gazeCRAPCC
	}
}

// ResolvePatterns converts Go package patterns (./...) to filesystem
// paths that tools like gocyclo can walk. Exported for use by Go
// provider adapters in internal/provider/goprovider/ (see D9).
func ResolvePatterns(patterns []string, moduleDir string) ([]string, error) {
	var paths []string
	for _, p := range patterns {
		if p == "./..." {
			paths = append(paths, moduleDir)
			continue
		}
		if strings.HasPrefix(p, "./") {
			abs := filepath.Join(moduleDir, p)
			paths = append(paths, abs)
			continue
		}
		paths = append(paths, p)
	}
	return paths, nil
}

// coverKey is the positional coverage-join key: file path and line
// number. It indexes the positional (exact-path and basename) tiers
// of coverMaps; functions that share a file and start line share the
// key, so a positional tier is usable only when exactly one coverage
// entry maps to the key.
type coverKey struct {
	file string
	line int
}

// namedKey extends the positional coverKey with the function name,
// indexing the named (exact-path and basename) tiers of coverMaps.
// Like a positional key, a named key is usable only when exactly one
// coverage entry maps to it.
type namedKey struct {
	file string
	line int
	name string
}

// coverEntry records a key's coverage percentage and how many
// coverage entries mapped to it (see D2). A key whose count exceeds
// one is ambiguous, and its stored percentage is never read.
type coverEntry struct {
	percentage float64
	count      int
}

// coverMaps holds the coverage join's four lookup indexes, ordered
// from most to least specific identity evidence: named exact-path,
// positional exact-path, named basename, positional basename (see
// D3). Each index maps to a counted coverEntry; a tier is usable
// only when exactly one coverage entry mapped to its key.
type coverMaps struct {
	exactNamed map[namedKey]*coverEntry
	exact      map[coverKey]*coverEntry
	baseNamed  map[namedKey]*coverEntry
	basename   map[coverKey]*coverEntry
}

// buildCoverMap creates the coverage join's four lookup indexes from
// per-function coverage entries: named exact-path, positional
// exact-path, named basename, and positional basename (see D3). All
// four are populated in a single pass over the input; each entry is
// recorded against every index, and duplicate entries for a key
// increment its entry count (see D2) — a key whose count exceeds one
// is ambiguous and its stored percentage is never read.
func buildCoverMap(coverages []FuncCoverage) coverMaps {
	cm := coverMaps{
		exactNamed: make(map[namedKey]*coverEntry, len(coverages)),
		exact:      make(map[coverKey]*coverEntry, len(coverages)),
		baseNamed:  make(map[namedKey]*coverEntry, len(coverages)),
		basename:   make(map[coverKey]*coverEntry, len(coverages)),
	}
	for _, fc := range coverages {
		base := filepath.Base(fc.File)
		insertCoverEntry(cm.exactNamed,
			namedKey{file: fc.File, line: fc.StartLine, name: fc.FuncName}, fc.Percentage)
		insertCoverEntry(cm.exact, coverKey{file: fc.File, line: fc.StartLine}, fc.Percentage)
		insertCoverEntry(cm.baseNamed,
			namedKey{file: base, line: fc.StartLine, name: fc.FuncName}, fc.Percentage)
		insertCoverEntry(cm.basename, coverKey{file: base, line: fc.StartLine}, fc.Percentage)
	}
	return cm
}

// insertCoverEntry records one coverage entry against one of
// coverMaps' indexes. The first write for a key stores the entry's
// percentage and sets its count to one; every later write only
// increments the count, marking the key ambiguous (see D2). The
// stored percentage of an ambiguous key is never read, so which
// duplicate's percentage survives is immaterial.
func insertCoverEntry[T comparable](m map[T]*coverEntry, key T, pct float64) {
	if entry, ok := m[key]; ok {
		entry.count++
		return
	}
	m[key] = &coverEntry{percentage: pct, count: 1}
}

// cognitiveKey is the lookup key for cognitive complexity data.
type cognitiveKey struct {
	file     string
	function string
}

// buildCognitiveLookup creates a map from (file, function) to
// cognitive complexity value.
func buildCognitiveLookup(stats []FunctionCognitiveComplexity) map[cognitiveKey]int {
	m := make(map[cognitiveKey]int, len(stats))
	for _, s := range stats {
		m[cognitiveKey{file: s.File, function: s.Function}] = s.CognitiveComplexity
	}
	return m
}

// lookupCoverage finds the line coverage for a FunctionComplexity
// entry by walking the coverage join's four-tier ladder (see D1),
// ordered from most to least specific identity evidence:
//
//  1. exactNamed — exact file path, start line, and function name
//  2. exact — exact file path and start line, positional
//  3. baseNamed — file basename, start line, and function name
//  4. basename — file basename and start line, positional
//
// Exact-path tiers precede basename tiers, and within each path tier
// the named lookup precedes the positional one, so a name hit and an
// unambiguous positional hit can never disagree. Every tier is gated
// on uniqueness: a key that two or more coverage entries mapped to
// is ambiguous (see D2) and is skipped in favor of the next tier.
// Names are compared by exact string equality only — no
// normalization or fuzzy matching — so analyzers whose coverage and
// complexity function names disagree rely on the unambiguous
// positional tiers (see D5). When no tier yields a usable key, the
// joined coverage is 0: the conservative, deterministic signal that
// no per-function measurement can be attributed (see D6).
func lookupCoverage(fc FunctionComplexity, maps coverMaps) float64 {
	// Tier 1: named exact-path — path, line, and name all agree.
	if pct, ok := usableCoverage(maps.exactNamed,
		namedKey{file: fc.File, line: fc.Line, name: fc.Function}); ok {
		return pct
	}

	// Tier 2: positional exact-path — the name-agnostic fallback for
	// analyzers whose coverage and complexity names disagree (D5).
	if pct, ok := usableCoverage(maps.exact,
		coverKey{file: fc.File, line: fc.Line}); ok {
		return pct
	}

	base := filepath.Base(fc.File)

	// Tier 3: named basename — tolerates path differences between
	// providers when the name pins the identity.
	if pct, ok := usableCoverage(maps.baseNamed,
		namedKey{file: base, line: fc.Line, name: fc.Function}); ok {
		return pct
	}

	// Tier 4: positional basename — the historical path-difference
	// fallback, now uniqueness-gated so same-basename files cannot
	// cross-contaminate.
	if pct, ok := usableCoverage(maps.basename,
		coverKey{file: base, line: fc.Line}); ok {
		return pct
	}

	// No usable coverage data — the function was never executed, or
	// every candidate key was ambiguous.
	return 0
}

// usableCoverage returns the percentage recorded for key when
// exactly one coverage entry mapped to it, and reports whether the
// key is usable at all. A key with two or more entries is ambiguous
// (see D2); the helper reports false so lookupCoverage falls through
// to the next tier of its ladder.
func usableCoverage[T comparable](m map[T]*coverEntry, key T) (float64, bool) {
	entry, ok := m[key]
	if !ok || entry.count != 1 {
		return 0, false
	}
	return entry.percentage, true
}

// computeScores joins cyclomatic complexity data with coverage data
// and computes CRAP scores for each non-skipped function. Test files
// and generated files (when opts.IgnoreGenerated is true) are
// excluded. If ccFunc is non-nil, GazeCRAP scores, contract coverage
// percentages, and quadrant classifications are computed for each
// function where the callback returns data.
//
// Accepts []FunctionComplexity (language-neutral) instead of
// []gocyclo.Stat — the conversion happens inside the
// ComplexityProvider (see design decision D4).
func computeScores(stats []FunctionComplexity, coverMap coverMaps, opts Options, ccFunc func(pkg, function string) (ContractCoverageInfo, bool)) []Score {
	generatedCache := make(map[string]bool)
	var scores []Score

	for _, stat := range stats {
		// Skip test files (already excluded by ignore pattern but
		// belt-and-suspenders).
		if strings.HasSuffix(stat.File, "_test.go") {
			continue
		}

		// Skip generated files when configured.
		if opts.IgnoreGenerated {
			gen, ok := generatedCache[stat.File]
			if !ok {
				gen = isGeneratedFile(stat.File)
				generatedCache[stat.File] = gen
			}
			if gen {
				continue
			}
		}

		covPct := lookupCoverage(stat, coverMap)
		crapScore := Formula(stat.Complexity, covPct)

		score := Score{
			Package:      stat.Package,
			Function:     stat.Function,
			File:         stat.File,
			Line:         stat.Line,
			EndLine:      stat.EndLine,
			Complexity:   stat.Complexity,
			LineCoverage: covPct,
			CRAP:         crapScore,
		}

		// Compute GazeCRAP if contract coverage is available.
		if ccFunc != nil {
			ccInfo, ok := ccFunc(stat.Package, stat.Function)
			if ok {
				gazeCRAP := Formula(stat.Complexity, ccInfo.Percentage)
				quadrant := ClassifyQuadrant(
					crapScore, gazeCRAP,
					opts.CRAPThreshold, opts.GazeCRAPThreshold,
				)
				pct := ccInfo.Percentage
				score.ContractCoverage = &pct
				score.GazeCRAP = &gazeCRAP
				score.Quadrant = &quadrant

				if ccInfo.Reason != "" {
					score.ContractCoverageReason = &ccInfo.Reason
				}
				if ccInfo.Reason == "all_effects_ambiguous" {
					r := [2]int{ccInfo.MinConfidence, ccInfo.MaxConfidence}
					score.EffectConfidenceRange = &r
				}
			}
		}

		score.FixStrategy = assignFixStrategy(score, opts.CRAPThreshold)
		scores = append(scores, score)
	}

	return scores
}

// assignFixStrategy determines the recommended remediation action
// for a function based on its CRAP score, complexity, coverage, and
// quadrant. Returns nil for functions below the CRAP threshold.
func assignFixStrategy(s Score, crapThreshold float64) *FixStrategy {
	if s.CRAP < crapThreshold {
		return nil
	}

	// High complexity: even 100% coverage can't bring CRAP below
	// threshold (since CRAP at 100% coverage = complexity).
	if float64(s.Complexity) >= crapThreshold {
		if s.LineCoverage == 0 {
			fs := FixDecomposeAndTest
			return &fs
		}
		fs := FixDecompose
		return &fs
	}

	// Q3 (SimpleButUnderspecified): has line coverage but lacks
	// contract-level assertions. Tests execute code but don't
	// verify observable behavior.
	if s.Quadrant != nil && *s.Quadrant == Q3SimpleButUnderspecified {
		fs := FixAddAssertions
		return &fs
	}

	// Default: needs tests (0% or insufficient coverage).
	fs := FixAddTests
	return &fs
}

// generatedRegexp matches the Go convention for generated file headers:
// "^// Code generated .* DO NOT EDIT\.$"
var generatedRegexp = regexp.MustCompile(`^// Code generated .* DO NOT EDIT\.$`)

// isGeneratedFile checks whether a Go source file was auto-generated
// by looking for a "// Code generated ... DO NOT EDIT." comment line
// before the package clause, per the Go convention.
func isGeneratedFile(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)
		// Stop scanning once we reach the package clause.
		if strings.HasPrefix(trimmed, "package ") {
			return false
		}
		if generatedRegexp.MatchString(trimmed) {
			return true
		}
	}
	return false
}

// unknownDegradedCause is the synthesized cause for a degraded package
// whose cause was never captured — a ContractCoverageProvider
// implementing only the base interface reports degraded package names
// without cause-bearing details. It mirrors goprovider's
// unknownDegradedCause and quality's sanitize fallback
// (contracts/cause-format.md rule 5): the cause segment is always
// present, at least "unknown".
const unknownDegradedCause = "unknown"

// alignDegradedDetails returns the cause-bearing companion of
// ssaDegradedPkgs, derived from details and index-aligned to the
// packages list (specs/041-ssa-go127-degradation/data-model.md §6):
// the result carries the same package at position i and the same
// cardinality as ssaDegradedPkgs.
//
// The packages list is the alignment authority — the deterministic
// repair rules for every input shape:
//
//   - the cause is taken from details[i] verbatim — causes were
//     sanitized once at capture (T017/T018) and are never re-sanitized
//     here (single-sanitization rule, contracts/cause-format.md) —
//     while the package always comes from ssaDegradedPkgs[i]: a
//     details[i] whose Package disagrees with the authority list can
//     never reach the result.
//   - details entries past len(ssaDegradedPkgs) (malformed input:
//     details longer than packages) are dropped, truncating details to
//     the packages length.
//   - packages without a details entry (details shorter than packages,
//     or empty — a provider implementing only the base
//     ContractCoverageProvider interface) get a synthesized entry
//     carrying the package name and Cause unknownDegradedCause, so the
//     dual-field contract never breaks.
//
// The result is nil when ssaDegradedPkgs is empty: a healthy run never
// reports degraded details, regardless of what details carries.
func alignDegradedDetails(ssaDegradedPkgs []string, details []taxonomy.SSADegradedPackage) []taxonomy.SSADegradedPackage {
	if len(ssaDegradedPkgs) == 0 {
		return nil
	}
	aligned := make([]taxonomy.SSADegradedPackage, len(ssaDegradedPkgs))
	for i, pkg := range ssaDegradedPkgs {
		if i < len(details) {
			// The packages list is the alignment authority
			// (data-model.md §6): the cause is taken from
			// details[i], but the package always comes from
			// ssaDegradedPkgs[i] — every renderer composes
			// "<package>: <cause>" from pkgs[i] + details[i].Cause,
			// so a details[i].Package that disagrees with the
			// authority list must never reach the result.
			aligned[i] = taxonomy.SSADegradedPackage{Package: pkg, Cause: details[i].Cause}
			continue
		}
		aligned[i] = taxonomy.SSADegradedPackage{Package: pkg, Cause: unknownDegradedCause}
	}
	return aligned
}

// buildSummary computes aggregate statistics from the scores.
func buildSummary(scores []Score, opts Options, ssaDegradedPkgs []string) Summary {
	if len(scores) == 0 {
		return Summary{
			CRAPThreshold: opts.CRAPThreshold,
		}
	}

	var totalComp, totalCov, totalCRAP float64
	var totalGazeCRAP, totalContractCov float64
	crapload := 0
	gazeCRAPload := 0
	gazeCRAPCount := 0
	quadrantCounts := make(map[Quadrant]int)
	fixStrategyCounts := make(map[FixStrategy]int)
	hasGazeCRAP := false
	cognitiveTotal := 0
	cognitiveExceeded := 0
	hasCognitiveComplexity := false

	for _, s := range scores {
		totalComp += float64(s.Complexity)
		totalCov += s.LineCoverage
		totalCRAP += s.CRAP
		if s.CRAP >= opts.CRAPThreshold {
			crapload++
		}
		if s.GazeCRAP != nil {
			hasGazeCRAP = true
			gazeCRAPCount++
			totalGazeCRAP += *s.GazeCRAP
			if *s.GazeCRAP >= opts.GazeCRAPThreshold {
				gazeCRAPload++
			}
			if s.ContractCoverage != nil {
				totalContractCov += *s.ContractCoverage
			}
		}
		if s.Quadrant != nil {
			quadrantCounts[*s.Quadrant]++
		}
		if s.FixStrategy != nil {
			fixStrategyCounts[*s.FixStrategy]++
		}
		if s.CognitiveComplexity != nil {
			cognitiveTotal += *s.CognitiveComplexity
			hasCognitiveComplexity = true
			if opts.CognitiveComplexityThreshold > 0 && *s.CognitiveComplexity > opts.CognitiveComplexityThreshold {
				cognitiveExceeded++
			}
		}
	}

	n := float64(len(scores))

	// Worst offenders: sort by CRAP descending, take top 5.
	sorted := make([]Score, len(scores))
	copy(sorted, scores)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].CRAP > sorted[j].CRAP
	})
	worst := sorted
	if len(worst) > 5 {
		worst = worst[:5]
	}

	summary := Summary{
		TotalFunctions:  len(scores),
		AvgComplexity:   totalComp / n,
		AvgLineCoverage: totalCov / n,
		AvgCRAP:         totalCRAP / n,
		CRAPload:        crapload,
		CRAPThreshold:   opts.CRAPThreshold,
		WorstCRAP:       worst,
	}

	if hasCognitiveComplexity {
		summary.CognitiveComplexityTotal = &cognitiveTotal
		if opts.CognitiveComplexityThreshold > 0 {
			summary.CognitiveComplexityExceeded = &cognitiveExceeded
		}
	}

	if len(fixStrategyCounts) > 0 {
		summary.FixStrategyCounts = fixStrategyCounts
	}

	// Build recommended_actions: sorted by fix strategy priority,
	// then CRAP descending. Only includes CRAPload functions
	// (those with a FixStrategy).
	var actions []RecommendedAction
	for _, s := range scores {
		if s.FixStrategy == nil {
			continue
		}
		actions = append(actions, RecommendedAction{
			Function:    s.Function,
			Package:     s.Package,
			File:        s.File,
			Line:        s.Line,
			FixStrategy: *s.FixStrategy,
			CRAP:        s.CRAP,
			GazeCRAP:    s.GazeCRAP,
			Complexity:  s.Complexity,
			Quadrant:    s.Quadrant,
		})
	}
	sort.Slice(actions, func(i, j int) bool {
		pi, pj := fixStrategyPriority(actions[i].FixStrategy), fixStrategyPriority(actions[j].FixStrategy)
		if pi != pj {
			return pi < pj
		}
		return actions[i].CRAP > actions[j].CRAP
	})
	if len(actions) > 20 {
		actions = actions[:20]
	}
	if len(actions) > 0 {
		summary.RecommendedActions = actions
	}

	if len(ssaDegradedPkgs) > 0 {
		summary.SSADegradedPackages = ssaDegradedPkgs
		summary.SSADegradedDetails = alignDegradedDetails(ssaDegradedPkgs, opts.SSADegradedDetails)
		// Spec 041 T025: propagate the all-degraded derivation the
		// provider computed (every attempted package degraded). Gated
		// on a non-empty degraded list — the formula's first clause —
		// so a miswired caller that sets Options.SSAAllDegraded
		// without any degraded package cannot fabricate the flag.
		summary.SSAAllDegraded = opts.SSAAllDegraded
	}

	if hasGazeCRAP {
		summary.GazeCRAPload = &gazeCRAPload
		summary.GazeCRAPThreshold = &opts.GazeCRAPThreshold
		summary.QuadrantCounts = quadrantCounts

		avgGazeCRAP := totalGazeCRAP / float64(gazeCRAPCount)
		summary.AvgGazeCRAP = &avgGazeCRAP

		avgContractCov := totalContractCov / float64(gazeCRAPCount)
		summary.AvgContractCoverage = &avgContractCov

		// Worst offenders by GazeCRAP: filter to non-nil only,
		// sort descending, take top 5.
		var gazeScores []Score
		for _, s := range scores {
			if s.GazeCRAP != nil {
				gazeScores = append(gazeScores, s)
			}
		}
		sort.Slice(gazeScores, func(i, j int) bool {
			return *gazeScores[i].GazeCRAP > *gazeScores[j].GazeCRAP
		})
		if len(gazeScores) > 5 {
			gazeScores = gazeScores[:5]
		}
		summary.WorstGazeCRAP = gazeScores
	}

	return summary
}

// fixStrategyPriority maps a FixStrategy to a sort priority.
// Lower priority = processed first by agents (easiest wins first).
func fixStrategyPriority(s FixStrategy) int {
	switch s {
	case FixAddTests:
		return 0
	case FixAddAssertions:
		return 1
	case FixDecomposeAndTest:
		return 2
	case FixDecompose:
		return 3
	default:
		return 4
	}
}
