## Why

Issue #448 (epic #449, Tier 2). In external-analyzer mode
(`--analyzer` / `--language`), `internal/adapter/quality.go`
`BuildQualityFromMappings` builds one `QualityReport` per test
function. When a test's mappings reference more than one target
function, two defects corrupt that report's contract-coverage gaps:

1. **Gap order is nondeterministic.** The test's unioned effect list
   is assembled by iterating a Go map (`for fk := range targetSet`),
   and `quality.ComputeContractCoverage` emits `Gaps` (and the
   parallel `GapHints`) in effects order. Go randomizes map iteration
   per iteration, so identical input produces different JSON and
   markdown run-to-run — including the "Coverage Gaps in Worst
   Tests" table, with or without `--ai`. Observed on
   zero-dot-force/reading-stone with Gaze v2.7.0: three runs of
   `gaze report ./src/... --analyzer gaze-analyzer-typescript
   --format=markdown` produced two different orders for the top worst
   test's gaps.
2. **Gaps are labeled with the first target.** The report's
   `TargetFunction` is `testMappings[0]`'s target ("display purposes
   only"), but `Gaps` is the union across all referenced targets.
   Renderers print every gap row under that one name. In the
   observation above, all four gap rows showed `classifyAssertCall`,
   even though `matchers.ts:207` and `:209` belong to
   `classifyExpectChain`.

The report-level sorts have the same class of defect: `reports` is
sorted by `TestFunction` only (two same-named tests in different
files can swap, since the pre-sort order comes from map iteration
and `sort.Slice` is unstable), and `WorstCoverageTests` is sorted by
percentage only (ties can permute). Both feed the gaps table order.

Determinism of machine-readable output is a constitutional mandate
(Principle III: metrics MUST be comparable across runs). A report
that re-orders itself between runs is unusable as a CI gate and as
an AI-report input.

The Go-native path (`internal/quality/quality.go`) is a different
code path and is not affected; this change must not touch it.

## What Changes

- Make `BuildQualityFromMappings` assemble the unioned effect list in
  a deterministic order: iterate the test's distinct targets sorted
  by (package, function) instead of map order, preserving
  analysis-result order within each target. This makes `Gaps`,
  `GapHints`, `AmbiguousEffects`, and the JSON report byte-stable
  across runs on identical input.
- Make the report-level orders total: sort `reports` by
  (TestFunction, TestLocation) and `WorstCoverageTests` by
  (Percentage, TestFunction, TestLocation), closing the unstable-tie
  holes that also feed the rendered gaps table.
- Carry each gap's owning function: add a `GapTargets
  []FunctionTarget` field to `taxonomy.ContractCoverage`, parallel to
  `Gaps` (the same pattern `GapHints` already uses), populated only
  by the external-analyzer path via a join from each gap effect's ID
  back to the function whose `effectsByFunc` entry produced it.
- Render per-gap owners: the markdown gaps table (`gaze report
  --format=markdown`), the quality text report's gaps section, the
  quality HTML report, and the compact AI payload all name the
  function each gap belongs to, falling back to the report-level
  `TargetFunction` when no per-gap owner is present (Go-native
  output is unchanged).
- Update the quality JSON schema (`internal/report/schema.go`) and
  schema documentation with the additive, optional `gap_targets`
  property.
- Add regression tests: a multi-target test invoked repeatedly must
  produce byte-identical reports with gaps ordered by owning target
  and labeled with the correct per-gap function.

Quality scores are not touched: `Percentage`, `CoveredCount`,
`TotalContractual`, over-specification, and confidence values are
computed from the same sets — only ordering and additive gap
attribution change.

Gap-owner strings are analyzer-controlled untrusted input. They are
bounded by the same structures as every other analyzer-provided
string (one `gap_targets` entry per existing gap; omitted entirely
when there are no gaps; the compact AI payload keeps its existing
50-report cap), rendered through the same escaping as existing
target-function labels, and never interpreted as markup — a
malformed analyzer cannot inflate or inject beyond the surfaces that
already carry its strings today.

## Out of Scope

- Any other epic #449 piece (determinism or labeling issues outside
  this quality path).
- Per-gap owners in the Go-native path (its reports are per
  test-target pair; the report-level label is already correct
  there).
- Changes to the external analyzer protocol (`test_mapping` shape,
  `internal/protocol/`).
- Reordering single-target reports' gaps beyond what determinism
  requires (their order is already stable given identical analyzer
  input).
- Editing epic #449's body (automation owns progress reporting).

## Capabilities

### New Capabilities
- None

### Modified Capabilities
- `quality-external-analyzer`: external-analyzer quality reports
  become deterministic across runs (byte-identical JSON on identical
  input) and their coverage gaps carry and render the function each
  gap belongs to, instead of the first target of a multi-target test.

### Removed Capabilities
- None

## Impact

### Files Modified
- `internal/adapter/quality.go`: deterministic target iteration;
  total-order sorts; per-gap target join; `locationByFunc` generalized
  to a `funcKey → FunctionTarget` map.
- `internal/taxonomy/types.go`: `ContractCoverage.GapTargets` field
  (`json:"gap_targets,omitempty"`), GoDoc-documented as parallel to
  `Gaps` and external-analyzer-only.
- `internal/aireport/render_markdown.go`: `writeGapRows` uses the
  per-gap owner when present.
- `internal/aireport/compact.go`: `compactContractCoverage` carries
  `GapTargets`; compact report sort gains a total-order tie-break.
- `internal/quality/report.go`: `writeGapsSection` names the owning
  function per gap line when present.
- `internal/quality/html.go` + `internal/quality/quality.html.tmpl`:
  gap list items show the owning function when present.
- `internal/report/schema.go`: `gap_targets` property on
  `ContractCoverage`.
- `internal/protocol/testdata/fake_analyzer/main.go`: flag-gated
  multi-target `test_mapping` fixture for end-to-end coverage.
- Tests: `internal/adapter/quality_internal_test.go` (or sibling),
  renderer tests in `aireport` and `quality`, schema validation test.
- Docs: `docs/reference/json-schemas.md`,
  `docs/reference/cli/quality.md`, `AGENTS.md` (Recent Changes).

### Behavioral Changes
- `gaze quality --analyzer` / `gaze report --analyzer` produce
  byte-identical JSON across runs on identical input.
- Gap rows in markdown, text, and HTML name the owning function for
  multi-target tests instead of the first target.
- Quality JSON gains an optional `gap_targets` array (absent for
  Go-native output and for gap-free reports — `omitempty`).
- Gap order for multi-target tests changes from random to canonical
  (grouped by target sorted by package then function, effects in
  analysis-result order within each target). Single-target reports
  keep their current ordering.
- `WorstCoverageTests` and report ordering under ties become
  deterministic (previously random).

### Adjacent Module Impact
- Spec 003 (`specs/003-test-quality-metrics/`) edge cases mandate a
  1:1 test-to-target mapping and require reporting an error when a
  test calls multiple targets. This change deliberately supersedes
  that rule for the external-analyzer path only — a test whose
  mappings reference multiple targets produces one report with a
  unioned effect set and per-gap owners, as issue #448 requires. The
  Go-native 1:1 rule is unchanged.
- Go-native quality path (`internal/quality/quality.go`,
  `quality.Assess`): untouched. `ComputeContractCoverage`
  (`internal/quality/coverage.go`) is also untouched — the adapter
  populates `GapTargets` after computation, so no caller of the
  shared metric function changes.
- `gaze report` Go-native path: JSON unchanged (`GapTargets` stays
  nil, renderers fall back to existing labels).
- External analyzer protocol (`internal/protocol/`): no changes —
  `test_mapping` data shape is unchanged.
- AI report pipeline: compact payload gains `gap_targets` so the AI
  narrative can name the correct function per gap; deterministic
  rendering was already in place (spec 040) and now receives
  deterministic input.

## Constitution Alignment

Assessed against the Gaze project constitution
(`.specify/memory/constitution.md`, v1.4.0).

### I. Accuracy

**Assessment**: PASS

The change removes a correctness defect in what the reports
assert: gap order now reflects a canonical assembly (targets
sorted by (package, function), each target's effects in
analysis-result order) instead of Go map iteration order, so the
reported gaps are identical — in the same order — on every run.
The regression is pinned by automated tests: a multi-target
fixture asserts byte-identical output across repeated builds,
with golden expectations captured from the pre-change build so
the scores-unchanged claim cannot false-pass, and duplicate
effect IDs resolve to a derivable first-wins winner (the
lexicographically-first (package, function) key), pinned by
test.

### II. Minimal Assumptions

**Assessment**: PASS

No new assumptions about the analyzed project. The
`test_mapping` protocol payload shape is unchanged; the quality
JSON contract grows one optional field (`gap_targets`, omitted
when unpopulated); external analyzers need no changes. Nothing
about the host project's language, test framework, or coding
style is assumed beyond what the existing external-analyzer
protocol already requires. The Go-native path is untouched —
its output bytes are unchanged.

### III. Actionable Output

**Assessment**: PASS

Every gap row now names the function that owns the gap — the
specific target and unasserted change — instead of the report's
first mapped target, on every surface (text, HTML, JSON, and
the markdown report), with a fallback to the report-level label
when attribution is absent. Output is comparable across runs:
two runs on identical input produce byte-identical JSON, making
quality output usable as a CI gate and a diffable artifact. The
additive `gap_targets` field is machine-parseable,
provenance-preserving (package + function per gap), and
documented in the JSON schema. Scores are unchanged, so
historical comparisons remain valid.

### IV. Testability

**Assessment**: PASS

The fix is exercised by pure unit tests: `BuildQualityFromMappings`
is a deterministic pure function over synthetic mappings and
analysis results, so the regression test can invoke it repeatedly
with a multi-target fixture and assert byte-identical output and
correct per-gap labels without any subprocess. Renderer changes are
tested with in-memory buffers. An end-to-end path is covered through
the existing fake-analyzer pattern with a flag-gated multi-target
mapping. No external services are required.
