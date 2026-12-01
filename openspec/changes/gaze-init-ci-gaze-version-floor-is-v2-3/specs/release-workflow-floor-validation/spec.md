# Release Workflow Floor Validation — Multiple Floor Declarations

## ADDED Requirements

None.

## MODIFIED Requirements

### Requirement: Release Tag Consistency With Workflow Floor

The release workflow MUST validate the requested release tag against
every workflow floor constant embedded in
`internal/scaffold/scaffold.go` — the Go-variant floor
(`minWorkflowTag`) and the analyzer floor for the Node/Python variants
(`minAnalyzerWorkflowTag`) — before the preflight job creates the
release tag. The release tag MUST be at or above every floor. For each
floor strictly below the release tag, the floor tag MUST exist in the
local repository and contain the reusable workflow file; the analyzer
floor tag's workflow MUST additionally define the analyzer inputs
(`analyzer`, `packages`, `setup`, `node-version`, `python-version`) that
the Node/Python scaffold templates pass.

Previously: the release workflow validated the requested tag against
exactly one floor constant (`minWorkflowTag = "v2.3.0"`), requiring only
that single floor's tag exist and contain the reusable workflow.

#### Scenario: Below-analyzer-floor release tag is rejected

- **GIVEN** the repository contains `minWorkflowTag = "v2.3.0"` and
  `minAnalyzerWorkflowTag = "v2.7.0"` and the reusable AI-report
  workflow file in the tree
- **WHEN** a release is dispatched with a tag `v2.6.9` that is strictly
  below the analyzer floor
- **THEN** the workflow-floor validation job fails with exit status 1
- **AND** the preflight job does not run and no tag is created

#### Scenario: At-floor release tag passes

- **GIVEN** the repository contains `minWorkflowTag = "v2.3.0"` and
  `minAnalyzerWorkflowTag = "v2.7.0"`, the reusable AI-report workflow
  file in the tree, and the `v2.3.0` tag exists containing the workflow
- **WHEN** a release is dispatched with tag `v2.7.0`, equal to the
  analyzer floor and above the Go floor
- **THEN** the workflow-floor validation job passes, because this
  release is the one that ships the analyzer inputs

#### Scenario: Above-floor release requires workflow-bearing floor tags

- **GIVEN** the repository contains `minWorkflowTag = "v2.3.0"` and
  `minAnalyzerWorkflowTag = "v2.7.0"`
- **WHEN** a release is dispatched with tag `v2.8.0`, strictly above
  both floors
- **THEN** the validation passes only if both floor tags `v2.3.0` and
  `v2.7.0` exist in the local repository AND each contains
  `.github/workflows/reusable_gaze_ai_report.yml`
- **AND** the `v2.7.0` tag's workflow defines the analyzer inputs
- **AND** the validation fails with exit status 1 when any floor tag is
  missing, predates the workflow file, or (for the analyzer floor) its
  workflow lacks the analyzer inputs

### Requirement: Floor Extraction From Source Of Truth

The workflow-floor validator MUST derive every floor value by parsing
the floor-constant declarations from `internal/scaffold/scaffold.go`
(the `min…Tag` naming convention), MUST fail when any declaration is
present but malformed or when any single name is declared more than
once, and MUST skip with a notice (exit status 0) only when the tree
predates floor governance and contains no floor declaration at all. The
validator MUST NOT cap the number of floor declarations it validates.

Previously: the validator derived a single floor value by grepping
`const minWorkflowTag = "[^"]*"` and failed when more than one
declaration existed; the analyzer floor and its inputs proof did not
exist.

#### Scenario: Legacy tree without any floor constant

- **GIVEN** a repository tree that contains no floor constant in
  `internal/scaffold/scaffold.go`
- **WHEN** the validator runs with any well-formed release tag
- **THEN** it exits with status 0 and emits a notice that the tree
  predates floor governance

#### Scenario: Malformed floor constant

- **GIVEN** either floor constant is set to a value that does not match
  the strict `vMAJOR.MINOR.PATCH` tag form
- **WHEN** the validator runs
- **THEN** it exits with status 2 rather than guessing the intended
  floor

#### Scenario: Floor-bearing tree must contain the reusable workflow

- **GIVEN** the tree contains any floor constant
- **WHEN** the tree does not contain
  `.github/workflows/reusable_gaze_ai_report.yml`
- **THEN** the validator exits with status 2 regardless of the
  requested tag

#### Scenario: Analyzer-floor-bearing tree must define the analyzer inputs

- **GIVEN** the tree contains `minAnalyzerWorkflowTag`
- **WHEN** the tree's `.github/workflows/reusable_gaze_ai_report.yml`
  does not define the analyzer inputs
- **THEN** the validator exits with status 2 regardless of the
  requested tag

#### Scenario: Duplicate floor declaration

- **GIVEN** the same floor name is declared more than once in
  `internal/scaffold/scaffold.go`
- **WHEN** the validator runs
- **THEN** it exits with status 2

#### Scenario: Every distinct floor declaration is validated

- **GIVEN** the tree contains `minWorkflowTag = "v2.3.0"` and
  `minAnalyzerWorkflowTag = "v2.6.0"`
- **WHEN** the validator runs with release tag `v2.6.5`
- **THEN** it fails with exit status 1 against the analyzer floor,
  proving the second declaration is parsed and validated rather than
  ignored

### Requirement: CI Guard Against Floor Constant Drift

The CI test suite MUST assert that the repository's own floor constants
— every one of them — are present, parseable, and paired with the
reusable workflow file (and, for the analyzer floor, with that
workflow's analyzer inputs) in the tree, so that relocating, removing,
renaming, or adding any floor constant forces a validator update
instead of a silent skip.

Previously: the CI test asserted only the single `minWorkflowTag`
constant was present, parseable, and paired with the reusable workflow;
additional floors were not covered.

#### Scenario: Floor constant relocated without validator update

- **GIVEN** any floor constant has been moved out of
  `internal/scaffold/scaffold.go`
- **WHEN** the CI test script runs its repository-invariant assertions
- **THEN** the assertions fail, surfacing the drift

#### Scenario: Floor constant added without test expectations

- **GIVEN** a third `min…Tag` floor constant is added to
  `internal/scaffold/scaffold.go`
- **WHEN** the CI test script runs its repository-invariant assertions
- **THEN** the assertions fail, forcing the expected floor set — and
  the validator's coverage of it — to be reviewed

## REMOVED Requirements

None.
