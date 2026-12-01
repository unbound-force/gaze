# Quality External Analyzer Requirements

<!--
Requirement numbering allocation:
- Allocated to this change: QEX-FR-001 .. QEX-FR-002
- Reserved for future quality-external-analyzer changes: QEX-FR-003
  and above
- Sibling capabilities' requirements live in their own delta
  directories (openspec/changes/<change>/specs/<capability>/) and,
  once synced, under openspec/specs/<capability>/spec.md.
- Earlier quality-external-analyzer deltas predate FR numbering;
  their requirements are identified by name only and are not
  renumbered by this change.
-->

## ADDED Requirements

### Requirement: Deterministic External-Analyzer Quality Output

QEX-FR-001

When quality reports are built from an external analyzer's
`test_mapping` data, the output MUST be deterministic: two runs on
identical input (identical analyzer responses) MUST produce
byte-identical quality JSON. Gap ordering MUST NOT depend on Go map
iteration order.

#### Scenario: Repeated runs produce byte-identical JSON

- **GIVEN** an external analyzer that supports `test_mapping`, and a
  test function whose mappings reference two or more distinct target
  functions
- **WHEN** `BuildQualityFromMappings` (or a command reaching it:
  `gaze quality --analyzer` or `gaze report --analyzer`) is invoked
  repeatedly on the identical mappings and analysis results
- **THEN** every invocation MUST produce byte-identical quality JSON,
  including `gaps`, `gap_hints`, `gap_targets`, and the order of
  `quality_reports` and `summary.worst_coverage_tests`

#### Scenario: Gap order is canonical

- **GIVEN** a test function whose mappings reference multiple target
  functions, where each target has unasserted contractual effects
- **WHEN** the report's contract-coverage gaps are computed
- **THEN** the gaps MUST be ordered by owning target — targets sorted
  by package then function using byte-wise lexicographic string
  comparison (Go's native `<` on strings) — with each target's
  effects in analysis-result order within its group
- **AND** the target sort MUST be total: the sort key is the
  adapter's target key — the (package, function) pair itself — so
  the sorted key slice holds no duplicates and no two distinct keys
  tie; mappings resolving to the same (package, function) form one
  target group, never two tied entries, and no fallback to map
  iteration order may remain anywhere on the output path
- **AND** the order MUST NOT vary between runs

#### Scenario: Same-named tests in different files are stably ordered

- **GIVEN** two test functions with the same name in different test
  files, both present in the mappings
- **WHEN** quality reports are built and serialized
- **THEN** the two reports MUST appear in a stable order (sorted by
  test function name, then by test location) in every run

#### Scenario: Worst-coverage-tests ties are stably ordered

- **GIVEN** two non-sentinel test reports with equal contract-coverage
  percentages
- **WHEN** the package summary's worst coverage tests are selected
- **THEN** the tie MUST be broken deterministically (by test function
  name, then test location) so the worst-tests list and the rendered
  gaps table order are identical across runs

#### Scenario: Quality scores are unchanged

- **GIVEN** any external-analyzer mappings and analysis results
- **WHEN** reports are built before and after this change
- **THEN** each report's `contract_coverage.percentage`,
  `covered_count`, and `total_contractual`, the over-specification
  scores, and the assertion-detection confidence MUST be equal —
  only ordering and gap attribution may differ

#### Scenario: Go-native path is untouched

- **GIVEN** the Go-native quality pipeline (`gaze quality` without
  `--analyzer`)
- **WHEN** this change is applied
- **THEN** `internal/quality/quality.go` MUST remain unmodified and
  Go-native quality output MUST NOT change

### Requirement: Per-Gap Function Attribution in Multi-Target Tests

QEX-FR-002

When a test function's mappings reference more than one target
function, each contract-coverage gap MUST identify the function that
owns the unasserted effect. Rendered gap rows MUST name the owning
function, not the report's first target.

#### Scenario: Gap targets are carried in the data model

- **GIVEN** a test function whose mappings reference two targets, A
  and B, where each has unasserted contractual effects
- **WHEN** the report's contract coverage is computed by the
  external-analyzer path
- **THEN** the report's `contract_coverage` MUST carry a
  `gap_targets` array parallel to `gaps` (same length, index-aligned)
  whose entry `i` identifies the function owning `gaps[i]`: the
  owning function's full `FunctionTarget` copied verbatim from the
  analysis result (package, function, receiver, signature,
  location). The regression tests MUST assert at minimum each
  entry's `Package`, `Function`, and `Location`
- **AND** `gap_targets` MUST be omitted from JSON when there are no
  gaps

#### Scenario: Malformed analyzer input degrades deterministically

- **GIVEN** analyzer data that stresses the effect-ID-to-target join
  — duplicate effect IDs across two functions, a gap whose effect ID
  has no index entry, or a target with an empty function name
- **WHEN** the external-analyzer path builds per-gap attribution and
  renders the report
- **THEN** the join MUST resolve deterministically (first-wins for
  duplicate effect IDs), renderers MUST fall back to the report-level
  target label for any gap without a usable per-gap owner, and the
  build MUST NOT panic

#### Scenario: Markdown gap rows name the owning function

- **GIVEN** a multi-target test report in the worst coverage tests,
  where gaps belong to two different target functions
- **WHEN** `gaze report --analyzer <name> --format=markdown` renders
  the "Coverage Gaps in Worst Tests" table
- **THEN** each gap row's Target column MUST name the function that
  owns that gap
- **AND** no gap row MUST be labeled with a function that does not
  own it (in particular, not blanket-labeled with the report's first
  target)

#### Scenario: Analyzer-controlled owner strings are escaped

- **GIVEN** a gap whose owning function's package or function name
  contains characters significant to the output format (markdown
  table separators, newlines, or HTML-significant characters)
- **WHEN** any renderer (markdown, text, HTML) or the compact AI
  payload includes the owning function name
- **THEN** the name MUST pass through the same escaping as the
  existing target-function labels on that surface (markdown cell
  escaping, Go `html/template` contextual auto-escaping), so an
  analyzer-controlled string cannot break out of the rendered
  structure or inject markup

#### Scenario: Text and HTML gap rows name the owning function

- **GIVEN** a multi-target test report where gaps belong to two
  different target functions
- **WHEN** `gaze quality --analyzer <name>` renders text output or
  `--format=html` renders the HTML report
- **THEN** each rendered gap MUST identify its owning function when
  per-gap attribution is available

#### Scenario: Go-native gap rows fall back to the report target

- **GIVEN** a Go-native quality report (no `gap_targets` populated)
- **WHEN** any renderer renders its gaps
- **THEN** the renderer MUST fall back to the report-level target
  function label, preserving the existing Go-native output

#### Scenario: Length-mismatched gap targets fall back safely

- **GIVEN** a quality report whose `gap_targets` length differs from
  its `gaps` length (for example a truncated or hand-edited persisted
  payload)
- **WHEN** any renderer renders that report's gaps
- **THEN** the renderer MUST use a per-gap owner only where the gap
  index is within `len(gap_targets)` and the entry's function name is
  non-empty, falling back to the report-level target label for every
  other index, without panicking

#### Scenario: Compact AI payload carries gap targets

- **GIVEN** a multi-target external-analyzer test report with gaps
- **WHEN** the report payload is compacted for the AI adapter
- **THEN** the compact contract coverage MUST carry the per-gap
  `gap_targets` alongside `gaps` and `gap_hints`

#### Scenario: Quality JSON with gap targets validates against the schema

- **GIVEN** quality JSON output from the external-analyzer path that
  includes `gap_targets`
- **WHEN** the output is validated against the embedded quality JSON
  schema
- **THEN** validation MUST succeed, with `gap_targets` documented as
  an optional array parallel to `gaps`

#### Scenario: Regression test for order and labels

- **GIVEN** a synthetic test function whose mappings reference two
  targets, each with unasserted contractual effects
- **WHEN** the regression test builds quality reports from it
  repeatedly
- **THEN** the test MUST assert byte-identical output across
  invocations, the canonical gap order, and that each gap is
  attributed to the function that owns it
