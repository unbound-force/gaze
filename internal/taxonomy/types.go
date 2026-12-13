// Package taxonomy defines the side effect type system, core data
// structures, and stable ID generation for Gaze analysis results.
package taxonomy

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"time"
)

// SideEffectType enumerates all observable side effect categories.
type SideEffectType string

// P0 — Must Detect (zero false negatives, zero false positives).
const (
	ReturnValue        SideEffectType = "ReturnValue"
	ErrorReturn        SideEffectType = "ErrorReturn"
	SentinelError      SideEffectType = "SentinelError"
	ReceiverMutation   SideEffectType = "ReceiverMutation"
	PointerArgMutation SideEffectType = "PointerArgMutation"
)

// P1 — High Value.
const (
	SliceMutation          SideEffectType = "SliceMutation"
	MapMutation            SideEffectType = "MapMutation"
	GlobalMutation         SideEffectType = "GlobalMutation"
	WriterOutput           SideEffectType = "WriterOutput"
	HTTPResponseWrite      SideEffectType = "HTTPResponseWrite"
	ChannelSend            SideEffectType = "ChannelSend"
	ChannelClose           SideEffectType = "ChannelClose"
	DeferredReturnMutation SideEffectType = "DeferredReturnMutation"
)

// P2 — Important.
const (
	FileSystemWrite     SideEffectType = "FileSystemWrite"
	FileSystemDelete    SideEffectType = "FileSystemDelete"
	FileSystemMeta      SideEffectType = "FileSystemMeta"
	DatabaseWrite       SideEffectType = "DatabaseWrite"
	DatabaseTransaction SideEffectType = "DatabaseTransaction"
	GoroutineSpawn      SideEffectType = "GoroutineSpawn"
	Panic               SideEffectType = "Panic"
	CallbackInvocation  SideEffectType = "CallbackInvocation"
	LogWrite            SideEffectType = "LogWrite"
	ContextCancellation SideEffectType = "ContextCancellation"
)

// P3 — Nice to Have.
const (
	StdoutWrite     SideEffectType = "StdoutWrite"
	StderrWrite     SideEffectType = "StderrWrite"
	EnvVarMutation  SideEffectType = "EnvVarMutation"
	MutexOp         SideEffectType = "MutexOp"
	WaitGroupOp     SideEffectType = "WaitGroupOp"
	AtomicOp        SideEffectType = "AtomicOp"
	TimeDependency  SideEffectType = "TimeDependency"
	ProcessExit     SideEffectType = "ProcessExit"
	RecoverBehavior SideEffectType = "RecoverBehavior"
)

// P4 — Exotic.
const (
	ReflectionMutation     SideEffectType = "ReflectionMutation"
	UnsafeMutation         SideEffectType = "UnsafeMutation"
	CgoCall                SideEffectType = "CgoCall"
	FinalizerRegistration  SideEffectType = "FinalizerRegistration"
	SyncPoolOp             SideEffectType = "SyncPoolOp"
	ClosureCaptureMutation SideEffectType = "ClosureCaptureMutation"
)

// Universal types -- language-neutral.
const (
	GeneratorYield          SideEffectType = "GeneratorYield"
	AsyncGeneratorYield     SideEffectType = "AsyncGeneratorYield"
	MetaprogrammingMutation SideEffectType = "MetaprogrammingMutation"
	DescriptorEffect        SideEffectType = "DescriptorEffect"
	ResourceManagement      SideEffectType = "ResourceManagement"
	ImportSideEffect        SideEffectType = "ImportSideEffect"
	MonkeyPatch             SideEffectType = "MonkeyPatch"
	ContainerMutation       SideEffectType = "ContainerMutation"
	StreamOutput            SideEffectType = "StreamOutput"
	ErrorSignal             SideEffectType = "ErrorSignal"
)

// Language-neutral side effect type aliases. These map to the same
// string values as their Go-specific counterparts, providing
// familiar names for external analyzer authors targeting other
// languages. The Go-specific names remain valid — these are additive.
const (
	// AsyncTaskSpawn is a language-neutral alias for GoroutineSpawn.
	AsyncTaskSpawn SideEffectType = GoroutineSpawn

	// AsyncMessageSend is a language-neutral alias for ChannelSend.
	AsyncMessageSend SideEffectType = ChannelSend

	// AsyncChannelClose is a language-neutral alias for ChannelClose.
	AsyncChannelClose SideEffectType = ChannelClose

	// BarrierOp is a language-neutral alias for WaitGroupOp.
	BarrierOp SideEffectType = WaitGroupOp

	// PanicRecovery is a language-neutral alias for RecoverBehavior.
	PanicRecovery SideEffectType = RecoverBehavior

	// FFICall is a language-neutral alias for CgoCall.
	FFICall SideEffectType = CgoCall

	// ObjectPoolOp is a language-neutral alias for SyncPoolOp.
	ObjectPoolOp SideEffectType = SyncPoolOp

	// DeferredMutation is a language-neutral alias for DeferredReturnMutation.
	DeferredMutation SideEffectType = DeferredReturnMutation

	// ArgumentMutation is a language-neutral alias for PointerArgMutation.
	ArgumentMutation SideEffectType = PointerArgMutation

	// ProcessTermination is a language-neutral alias for Panic.
	ProcessTermination SideEffectType = Panic

	// SentinelErrorDecl is a language-neutral alias for SentinelError.
	SentinelErrorDecl SideEffectType = SentinelError
)

// Tier represents the priority tier for a side effect type.
type Tier string

// Priority tier constants for side effect classification.
const (
	TierP0 Tier = "P0"
	TierP1 Tier = "P1"
	TierP2 Tier = "P2"
	TierP3 Tier = "P3"
	TierP4 Tier = "P4"
)

// ClassificationLabel represents the contractual classification of
// a side effect.
type ClassificationLabel string

// Classification label constants.
const (
	Contractual ClassificationLabel = "contractual"
	Incidental  ClassificationLabel = "incidental"
	Ambiguous   ClassificationLabel = "ambiguous"
)

// Signal represents a single piece of evidence contributing to a
// classification confidence score.
type Signal struct {
	// Source identifies the signal type (e.g., "interface",
	// "caller", "naming", "godoc", "readme", "architecture_doc").
	Source string `json:"source"`

	// Weight is the numeric contribution to the confidence score.
	// Can be negative for contradiction penalties.
	Weight int `json:"weight"`

	// SourceFile is the file path that provided this signal.
	// Omitted from JSON when empty (non-verbose mode).
	SourceFile string `json:"source_file,omitempty"`

	// Excerpt is the relevant text from the source.
	// Omitted from JSON when empty (non-verbose mode).
	Excerpt string `json:"excerpt,omitempty"`

	// Reasoning explains why this signal was applied.
	// Omitted from JSON when empty (non-verbose mode).
	Reasoning string `json:"reasoning,omitempty"`
}

// Classification represents the contractual classification of a
// single side effect, including the confidence score and the
// signals that contributed to it.
type Classification struct {
	// Label is the classification result.
	Label ClassificationLabel `json:"label"`

	// Confidence is the numeric confidence score (0-100).
	Confidence int `json:"confidence"`

	// Signals is the list of evidence that contributed to the
	// confidence score.
	Signals []Signal `json:"signals"`

	// Reasoning is a human-readable summary of the classification.
	Reasoning string `json:"reasoning,omitempty"`
}

// SideEffect represents a single detected observable change in a
// function.
type SideEffect struct {
	// ID is a stable identifier for diffing across runs.
	// Generated from sha256(pkg+func+type+location).
	ID string `json:"id"`

	// Type is the category of side effect from the taxonomy.
	Type SideEffectType `json:"type"`

	// Tier is the priority tier (P0-P4).
	Tier Tier `json:"tier"`

	// Location is the source position (file:line:col).
	Location string `json:"location"`

	// Description is a human-readable explanation.
	Description string `json:"description"`

	// Target is the affected entity (field name, variable name,
	// channel name, return type, etc.).
	Target string `json:"target"`

	// Classification is the contractual classification of this
	// side effect. Nil when classification has not been performed.
	Classification *Classification `json:"classification,omitempty"`

	// Detail is optional language-specific metadata provided by
	// external analyzers. It is opaque to gaze's scoring,
	// classification, and CRAP computation logic — passed through
	// to JSON output and AI report pipelines without interpretation.
	// Nil or empty for Go analysis results.
	Detail map[string]any `json:"detail,omitempty"`
}

// FunctionTarget identifies the function under analysis.
type FunctionTarget struct {
	// Package is the full import path.
	Package string `json:"package"`

	// Function is the function or method name.
	Function string `json:"function"`

	// Receiver is the receiver type for methods (e.g., "*Store"),
	// empty for package-level functions.
	Receiver string `json:"receiver,omitempty"`

	// Signature is the full function signature string.
	Signature string `json:"signature"`

	// Location is the source position of the function declaration.
	Location string `json:"location"`
}

// QualifiedName returns the fully qualified function name including
// receiver if present. E.g., "(*Store).Save" or "ParseConfig".
func (ft FunctionTarget) QualifiedName() string {
	if ft.Receiver != "" {
		return fmt.Sprintf("(%s).%s", ft.Receiver, ft.Function)
	}
	return ft.Function
}

// Metadata holds analysis run metadata.
type Metadata struct {
	GazeVersion     string        `json:"gaze_version"`
	Language        string        `json:"language"`
	LanguageVersion string        `json:"language_version"`
	Timestamp       time.Time     `json:"-"`
	Duration        time.Duration `json:"-"`
	Warnings        []string      `json:"warnings"`
}

// MarshalJSON customizes JSON encoding to use duration_ms and
// ISO 8601 timestamp.
func (m Metadata) MarshalJSON() ([]byte, error) {
	type Alias Metadata
	ts := ""
	if !m.Timestamp.IsZero() {
		ts = m.Timestamp.UTC().Format(time.RFC3339)
	}
	return json.Marshal(&struct {
		Alias
		DurationMS int64  `json:"duration_ms"`
		Timestamp  string `json:"timestamp,omitempty"`
	}{
		Alias:      Alias(m),
		DurationMS: m.Duration.Milliseconds(),
		Timestamp:  ts,
	})
}

// AnalysisResult is the complete output for one function.
type AnalysisResult struct {
	// Target identifies the analyzed function.
	Target FunctionTarget `json:"target"`

	// SideEffects is the list of detected side effects.
	SideEffects []SideEffect `json:"side_effects"`

	// Metadata contains run information.
	Metadata Metadata `json:"metadata"`
}

// AssertionType enumerates the kinds of test assertions Gaze can detect.
type AssertionType string

// Assertion type constants.
const (
	AssertionEquality   AssertionType = "equality"
	AssertionErrorCheck AssertionType = "error_check"
	AssertionNilCheck   AssertionType = "nil_check"
	AssertionDiffCheck  AssertionType = "diff_check"
	AssertionCustom     AssertionType = "custom"
)

// UnmappedReasonType enumerates the reasons why an assertion could not
// be linked to a detected side effect.
type UnmappedReasonType string

// Unmapped reason constants.
const (
	// UnmappedReasonHelperParam indicates the assertion is inside a
	// helper function body (depth > 0). The helper's parameter objects
	// cannot be traced back to the test's variable assignments without
	// param-substitution support.
	UnmappedReasonHelperParam UnmappedReasonType = "helper_param"

	// UnmappedReasonInlineCall indicates the target function was called
	// inline without assigning its return value (e.g., "if f() != x").
	// Gaze only traces return values that appear on the LHS of an
	// assignment statement.
	UnmappedReasonInlineCall UnmappedReasonType = "inline_call"

	// UnmappedReasonNoEffectMatch indicates the assertion is in the
	// test body and return values were traced, but no identifier in
	// the assertion expression matched a traced side effect object.
	// Typically a cross-target assertion or an unsupported pattern.
	UnmappedReasonNoEffectMatch UnmappedReasonType = "no_effect_match"
)

// AssertionMapping links a test assertion to the side effect it verifies.
type AssertionMapping struct {
	// AssertionLocation is the source position (file:line) of the assertion.
	AssertionLocation string `json:"assertion_location"`

	// AssertionType is the kind of assertion (equality, error_check, etc.).
	AssertionType AssertionType `json:"assertion_type"`

	// SideEffectID is the stable ID of the mapped side effect.
	SideEffectID string `json:"side_effect_id"`

	// Confidence is the mapping confidence (0-100).
	Confidence int `json:"confidence"`

	// UnmappedReason explains why this assertion could not be linked to
	// a side effect. Only populated for unmapped assertions (Confidence 0,
	// SideEffectID empty). Omitted from JSON for mapped assertions.
	UnmappedReason UnmappedReasonType `json:"unmapped_reason,omitempty"`
}

// ContractCoverageReasonType enumerates the machine-readable reasons a report
// may be marked "no contract expected".
type ContractCoverageReasonType string

// Contract coverage reason constants.
const (
	// ContractCoverageReasonNoTargetEffects indicates the test function
	// targets a confirmed test file (via discover test_files) whose unioned
	// target effects are empty, so there is no production contract to
	// assert on.
	ContractCoverageReasonNoTargetEffects ContractCoverageReasonType = "test_function_no_target_effects"
)

// ContractCoverage is the primary test quality metric: the ratio of
// contractual side effects that the test asserts on.
type ContractCoverage struct {
	// Percentage is the coverage ratio (0-100).
	Percentage float64 `json:"percentage"`

	// CoveredCount is the number of contractual effects asserted on.
	CoveredCount int `json:"covered_count"`

	// TotalContractual is the total number of contractual effects.
	TotalContractual int `json:"total_contractual"`

	// Gaps lists contractual effects that are NOT asserted on.
	Gaps []SideEffect `json:"gaps"`

	// GapHints contains a Go code snippet for each gap, suggesting how
	// to write the missing assertion. Parallel to Gaps: len(GapHints)
	// always equals len(Gaps). Omitted from JSON when there are no gaps.
	GapHints []string `json:"gap_hints,omitempty"`

	// GapTargets identifies the function that owns each gap, for test
	// functions whose mappings reference more than one target. Parallel
	// to Gaps: len(GapTargets) == len(Gaps) when populated. Populated
	// only by the external-analyzer quality path, which unions the
	// effects of every mapped target into one report; the Go-native
	// path builds one report per test-target pair, where the report
	// target already names the owner. Omitted from JSON when there are
	// no gaps or on the Go-native path.
	GapTargets []FunctionTarget `json:"gap_targets,omitempty"`

	// DiscardedReturns lists contractual return/error effects whose
	// values were explicitly discarded (e.g., _ = target()),
	// making them definitively unasserted.
	DiscardedReturns []SideEffect `json:"discarded_returns"`

	// DiscardedReturnHints contains a Go code snippet for each
	// discarded return, suggesting how to assert on it. Parallel to
	// DiscardedReturns: len(DiscardedReturnHints) == len(DiscardedReturns).
	// Omitted from JSON when there are no discarded returns.
	DiscardedReturnHints []string `json:"discarded_return_hints,omitempty"`

	// NoContractExpected is true when this report's test function targets
	// a confirmed test file (via discover test_files) whose unioned target
	// effects are empty — there is no production contract to assert on.
	// Omitted from JSON when false (production functions and normal test
	// functions).
	NoContractExpected bool `json:"no_contract_expected,omitempty"`

	// Reason carries a machine-readable explanation for an unusual
	// ContractCoverage state (see ContractCoverageReasonType constants).
	// Omitted from JSON when empty.
	Reason ContractCoverageReasonType `json:"reason,omitempty"`
}

// OverSpecificationScore measures how many incidental side effects
// the test asserts on, indicating refactoring fragility.
type OverSpecificationScore struct {
	// Count is the number of incidental side effects asserted on.
	Count int `json:"count"`

	// Ratio is incidental assertions / total assertions (0.0-1.0).
	Ratio float64 `json:"ratio"`

	// IncidentalAssertions lists mappings to incidental effects.
	IncidentalAssertions []AssertionMapping `json:"incidental_assertions"`

	// Suggestions provides actionable advice per incidental assertion.
	Suggestions []string `json:"suggestions"`
}

// QualityReport is the complete test quality output for one
// test-target pair.
type QualityReport struct {
	// TestFunction is the name of the test function.
	TestFunction string `json:"test_function"`

	// TestLocation is the source position of the test function.
	TestLocation string `json:"test_location"`

	// TargetFunction identifies the function under test.
	TargetFunction FunctionTarget `json:"target_function"`

	// ContractCoverage is the primary coverage metric.
	ContractCoverage ContractCoverage `json:"contract_coverage"`

	// OverSpecification is the fragility metric.
	OverSpecification OverSpecificationScore `json:"over_specification"`

	// AmbiguousEffects lists side effects excluded from metrics
	// due to ambiguous classification.
	AmbiguousEffects []SideEffect `json:"ambiguous_effects"`

	// UnmappedAssertions lists assertions that could not be linked
	// to any detected side effect.
	UnmappedAssertions []AssertionMapping `json:"unmapped_assertions"`

	// AssertionCount is the total number of detected assertion sites
	// in the test function. Helps agents distinguish "no tests"
	// (count absent) from "tests without assertions" (count 0).
	AssertionCount int `json:"assertion_count"`

	// AssertionDetectionConfidence indicates the fraction of test
	// assertions that were successfully pattern-matched (0-100).
	AssertionDetectionConfidence int `json:"assertion_detection_confidence"`

	// Metadata contains run information.
	Metadata Metadata `json:"metadata"`
}

// PackageSummary holds aggregate quality metrics for a package.
type PackageSummary struct {
	// Reason provides a stable machine-readable identifier when
	// quality metrics are unavailable or degraded. Populated by
	// the external analyzer degraded path (e.g.,
	// "test_mapping_unavailable" or "test_mapping_error"). Empty
	// when quality analysis completed normally.
	Reason string `json:"reason,omitempty"`

	// TotalTests is the number of test functions analyzed.
	TotalTests int `json:"total_tests"`

	// AverageContractCoverage is the mean coverage across tests.
	AverageContractCoverage float64 `json:"average_contract_coverage"`

	// TotalOverSpecifications is the sum of incidental assertion
	// counts across all tests.
	TotalOverSpecifications int `json:"total_over_specifications"`

	// WorstCoverageTests lists the bottom 5 tests by coverage.
	WorstCoverageTests []QualityReport `json:"worst_coverage_tests"`

	// AssertionDetectionConfidence is the aggregate detection
	// confidence across all tests.
	AssertionDetectionConfidence int `json:"assertion_detection_confidence"`

	// SSADegraded is true when SSA construction failed for the
	// package and quality results are partial. When degraded,
	// contract coverage and over-specification metrics are
	// zero-valued because target inference and assertion mapping
	// require SSA. Test function enumeration and assertion
	// detection confidence are still populated.
	SSADegraded bool `json:"ssa_degraded"`

	// SSADegradedPackages lists the package paths where SSA
	// construction failed. Populated when SSADegraded is true.
	SSADegradedPackages []string `json:"ssa_degraded_packages,omitempty"`

	// SSADegradedDetails is the cause-bearing, index-aligned companion
	// of SSADegradedPackages: both lists carry the same package at
	// position i, and the detail entry at i adds that package's
	// degradation cause (see SSADegradedPackage). Populated together
	// with SSADegradedPackages and present only when at least one
	// package degraded; omitted otherwise. Consumers that read only
	// SSADegradedPackages keep working.
	SSADegradedDetails []SSADegradedPackage `json:"ssa_degraded_details,omitempty"`

	// SSAAllDegraded is true when SSA construction failed for every
	// analyzed package in the run, signalling a tooling limitation
	// rather than a coverage gap. Present only when true; a clean run
	// or a partially degraded run omits the field entirely.
	SSAAllDegraded bool `json:"ssa_all_degraded,omitempty"`

	// SkippedTests is the number of test functions that were
	// skipped because no target function could be resolved.
	// This typically happens with BDD frameworks (e.g., Ginkgo)
	// where test registration uses dynamic dispatch invisible
	// to SSA analysis.
	SkippedTests int `json:"skipped_tests"`

	// SkippedTestNames lists the names of test functions that
	// were skipped due to unresolvable targets. The full list
	// is preserved for machine-readable consumption; display
	// layers truncate to 20 names.
	SkippedTestNames []string `json:"skipped_test_names,omitempty"`

	// ClassificationCounts tallies the module-wide distribution of
	// side effects by contractual classification, merged from the
	// external analyzer's classify_signals results. Nil for Go-native
	// analysis, which reports classification via `gaze analyze
	// --classify` instead.
	ClassificationCounts *ClassificationCounts `json:"classification_counts,omitempty"`
}

// SSADegradedPackage pairs a degraded package with the underlying cause
// that triggered SSA degradation. It is the richer, cause-bearing form
// of the SSADegradedPackages []string list that crap.Summary and
// PackageSummary already carry: both fields are populated together and
// are index-aligned — the same package appears at position i in each.
type SSADegradedPackage struct {
	// Package is the import path of the degraded package (e.g.,
	// "github.com/unbound-force/gaze/v2/internal/crap"). Non-empty; the
	// same string already stored in the SSADegradedPackages list.
	Package string `json:"package"`

	// Cause is the one-line, sanitized summary of the underlying error:
	// first line only (no stack trace), whitespace-trimmed, absolute
	// paths relativized to the module root, and capped at 200 runes.
	// Non-empty whenever a degraded entry is produced — at least
	// "unknown" when no error is available — and already sanitized at
	// construction; renderers do no further trimming.
	Cause string `json:"cause"`
}

// ClassificationCounts tallies side effects by their contractual
// classification label across an entire package/module. This is the
// aggregate distribution surfaced by the external analyzer quality path
// (classify_signals), distinct from the Go-native `gaze analyze
// --classify` output.
type ClassificationCounts struct {
	// Contractual is the number of side effects classified contractual.
	Contractual int `json:"contractual"`
	// Incidental is the number of side effects classified incidental.
	Incidental int `json:"incidental"`
	// Ambiguous is the number of side effects whose classification
	// could not be determined with confidence.
	Ambiguous int `json:"ambiguous"`
}

// GenerateID produces a stable, deterministic ID for a side effect
// based on its context. The ID is a sha256 hash truncated to 8 hex
// characters, prefixed with "se-".
func GenerateID(pkg, function, effectType, location string) string {
	input := fmt.Sprintf("%s:%s:%s:%s", pkg, function, effectType, location)
	hash := sha256.Sum256([]byte(input))
	return fmt.Sprintf("se-%x", hash[:4])
}

// ValidTypes is the set of all 48 canonical (non-alias) side effect
// type constants. Aliases are excluded because they resolve to the
// same string value as their target constant.
var ValidTypes = map[SideEffectType]bool{
	// P0 — Must Detect.
	ReturnValue:        true,
	ErrorReturn:        true,
	SentinelError:      true,
	ReceiverMutation:   true,
	PointerArgMutation: true,

	// P1 — High Value.
	SliceMutation:          true,
	MapMutation:            true,
	GlobalMutation:         true,
	WriterOutput:           true,
	HTTPResponseWrite:      true,
	ChannelSend:            true,
	ChannelClose:           true,
	DeferredReturnMutation: true,

	// P2 — Important.
	FileSystemWrite:     true,
	FileSystemDelete:    true,
	FileSystemMeta:      true,
	DatabaseWrite:       true,
	DatabaseTransaction: true,
	GoroutineSpawn:      true,
	Panic:               true,
	CallbackInvocation:  true,
	LogWrite:            true,
	ContextCancellation: true,

	// P3 — Nice to Have.
	StdoutWrite:     true,
	StderrWrite:     true,
	EnvVarMutation:  true,
	MutexOp:         true,
	WaitGroupOp:     true,
	AtomicOp:        true,
	TimeDependency:  true,
	ProcessExit:     true,
	RecoverBehavior: true,

	// P4 — Exotic.
	ReflectionMutation:     true,
	UnsafeMutation:         true,
	CgoCall:                true,
	FinalizerRegistration:  true,
	SyncPoolOp:             true,
	ClosureCaptureMutation: true,

	// Universal — language-neutral.
	GeneratorYield:          true,
	AsyncGeneratorYield:     true,
	MetaprogrammingMutation: true,
	DescriptorEffect:        true,
	ResourceManagement:      true,
	ImportSideEffect:        true,
	MonkeyPatch:             true,
	ContainerMutation:       true,
	StreamOutput:            true,
	ErrorSignal:             true,
}

// IsKnownType reports whether t is a canonical side effect type
// defined in the taxonomy. Alias constants are not listed separately
// because they share the same string value as their target.
func IsKnownType(t SideEffectType) bool {
	return ValidTypes[t]
}
