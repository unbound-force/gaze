# Analysis Root Requirements

<!--
Requirement numbering allocation:
- Allocated to the analysis-root-argument change: AR-FR-001 ..
  AR-FR-007. This change modifies AR-FR-004 (and renames it) and
  modifies AR-FR-007; no other requirement is touched.
- Reserved for future analysis-root changes: AR-FR-008 and above.
- Sequencing: this delta contains only RENAMED and MODIFIED
  operations. `openspec/specs/analysis-root/` does not exist until
  the analysis-root-argument change archives, and a RENAMED or
  MODIFIED delta can only sync against an existing main spec —
  archive analysis-root-argument first.
-->

## ADDED Requirements

None.

## RENAMED Requirements

- FROM: `### Requirement: Discovered config and baseline follow the root`
- TO: `### Requirement: Discovered config and baseline follow the invocation directory`

## MODIFIED Requirements

### Requirement: Discovered config and baseline follow the invocation directory

AR-FR-004

Previously: this requirement anchored `.gaze.yaml` discovery and
auto-detected baseline resolution to the analysis root when
`--analysis-root <dir>` was set. Its scenarios "Config is discovered
at the root" and "Auto-detected baseline comes from the root" are
superseded by the scenarios below.

When `--analysis-root <dir>` is set, `.gaze.yaml` discovery and
auto-detected baseline resolution (`.gaze/baseline.json` and the
`baseline.file` config key) MUST start from the invocation working
directory, applying exactly the lookup the same command applies when
the flag is omitted: Go-native paths walk up from the invocation
directory to its enclosing module root, falling back to the invocation
directory itself when no module encloses it, and external-analyzer
paths read `<invocation directory>/.gaze.yaml` directly. Every part of
`.gaze.yaml` MUST follow this anchor — CRAP thresholds, GazeCRAP
thresholds, exclude lists, baseline comparison settings (`file`,
`epsilon`, `new_function_threshold`), classification thresholds,
external-analyzer discovery, and documentation-scan options. A
relative `baseline.file` value MUST resolve against the *resolved
config location*: the directory the lookup above anchored the
`.gaze.yaml` search on — the invocation directory's enclosing module
root on Go-native paths, the invocation directory itself on the
no-module fallback and on external-analyzer paths — whether or not a
`.gaze.yaml` was found there. This location is the config's home. A
`.gaze.yaml` or
`.gaze/baseline.json` that exists only at the analysis root MUST NOT
be read: config and baseline resolution MUST ignore the analysis root
entirely. When the invocation working directory cannot be determined,
the run MUST fail before any analysis starts. A `.gaze.yaml` or
baseline that the lookup discovers but cannot read or parse MUST
produce exactly the behavior the same command produces when
`--analysis-root` is omitted and the same failure occurs for a config
or baseline discovered from the same directories — the flag introduces
no new fail-open or fail-closed behavior. Explicitly passed
file-path flags keep their AR-FR-005 resolution. When the flag is
omitted, behavior MUST be unchanged (AR-FR-001).

#### Scenario: Config is discovered at the invocation directory

- **GIVEN** a `.gaze.yaml` at the invocation directory's enclosing
  module root setting `crap_threshold: 3`, and a `.gaze.yaml` at
  `<root>` setting `crap_threshold: 15`
- **WHEN** `gaze crap --analysis-root <root> ./...` runs
- **THEN** the run MUST load the `.gaze.yaml` discovered from the
  invocation directory
- **AND** the flagging threshold MUST be 3, not 15

#### Scenario: Quality thresholds come from the invocation directory

- **GIVEN** a `.gaze.yaml` at the invocation directory setting
  classification thresholds, and a `.gaze.yaml` at `<root>` setting
  different classification thresholds
- **WHEN** `gaze quality --analysis-root <root> ./...` runs
- **THEN** the quality run MUST apply the invocation directory's
  thresholds

#### Scenario: Report steps read config from the invocation directory

- **GIVEN** a `.gaze.yaml` at the invocation directory whose exclude
  list drops one of the root module's packages, and no `.gaze.yaml`
  at `<root>`
- **WHEN** `gaze report --analysis-root <root> ./...` runs
- **THEN** the report's CRAP step MUST apply the invocation
  directory's exclude list to the root module's packages
- **AND** the analyzed packages, coverage, and scan tree MUST still
  come from `<root>`

#### Scenario: Auto-detected baseline comes from the invocation directory

- **GIVEN** a baseline at `<invocation directory>/.gaze/baseline.json`
  and a different baseline at `<root>/.gaze/baseline.json`
- **WHEN** `gaze crap --analysis-root <root> ./...` runs with no
  `--baseline` flag
- **THEN** the auto-detected baseline comparison MUST use the
  invocation directory's baseline
- **AND** baseline path reconciliation (`--baseline-root`) MUST still
  relativize historical baseline contents against the analysis root

#### Scenario: Root-only config is not used

- **GIVEN** a `.gaze.yaml` only at `<root>/.gaze.yaml` and none
  discoverable from the invocation directory
- **WHEN** `gaze crap --analysis-root <root> ./...` runs
- **THEN** the run MUST proceed with default configuration
- **AND** MUST NOT read `<root>/.gaze.yaml`

#### Scenario: Root-only baseline is not used

- **GIVEN** a baseline only at `<root>/.gaze/baseline.json` and no
  baseline discoverable from the invocation directory
- **WHEN** `gaze crap --analysis-root <root> ./...` runs with no
  `--baseline` flag
- **THEN** the run MUST behave as though no baseline exists (no
  baseline comparison)
- **AND** MUST NOT read `<root>/.gaze/baseline.json`

#### Scenario: Invocation directory outside any module still analyzes the root

- **GIVEN** an invocation directory that lies inside no Go module
  (for example a scratch directory) with no `.gaze.yaml`, and a module
  at `<root>`
- **WHEN** `gaze quality --analysis-root <root> ./...` runs
- **THEN** config discovery MUST fall back to the invocation directory
  itself and apply defaults
- **AND** the analysis MUST proceed against `<root>` — the run MUST
  NOT fail merely because the invocation directory is in no module

#### Scenario: External analyzer session reads config from the invocation directory

- **GIVEN** a `.gaze.yaml` in the invocation directory declaring the
  analyzer command for `python`, and a different `.gaze.yaml` at
  `<root>`
- **WHEN** `gaze report --analysis-root <root> --language python
  ./...` runs
- **THEN** the analyzer session's config — the resolved analyzer
  command and the exclude list — MUST come from the invocation
  directory's `.gaze.yaml`
- **AND** the session's `root_path` MUST still be `<root>` (AR-FR-006)

#### Scenario: Flag omitted is unchanged

- **GIVEN** any configuration layout
- **WHEN** the same command runs without `--analysis-root`
- **THEN** `.gaze.yaml` discovery and baseline auto-detection MUST
  behave exactly as before this change, byte-for-byte

### Requirement: gaze-reporter accepts an analysis root

AR-FR-007

Previously: the agent read `.gaze.yaml` and project-language markers
from the root when one was set; that clause — and its scenario "Agent
detects the analyzer from the root" — is superseded below.

The `gaze-reporter` agent MUST accept an optional `--analysis-root
<path>` argument. When present, the agent MUST validate that the path
is an existing directory, MUST read `.gaze.yaml` and project-language
markers from the working directory — never from the root — so the
tree under review cannot steer its own analyzer selection, MUST append
`--analysis-root <path>` to every `gaze` invocation it drives —
forwarding the path as a discrete process argument, never through
shell interpolation — and MUST prefer the root's own `cmd/gaze` source
when building Gaze from source. Diagnostics the agent renders that
embed the path MUST use the same truncated, losslessly-quoted
rendering as the CLI (AR-FR-001). When the argument is absent, the
agent MUST behave exactly as before this change.

#### Scenario: Agent forwards the root

- **GIVEN** `/gaze --analysis-root .uf/review-head/<id>` invoked by a
  review command
- **WHEN** the gaze-reporter agent runs the report
- **THEN** the underlying `gaze report` invocation MUST carry
  `--analysis-root .uf/review-head/<id>`
- **AND** the shown report MUST be the worktree tree's report

#### Scenario: Agent detects the analyzer from the working directory

- **GIVEN** a `.gaze.yaml` in the working directory declaring a
  `python` analyzer, and a different or absent `.gaze.yaml` at
  `.uf/review-head/<id>/`
- **WHEN** `/gaze --analysis-root .uf/review-head/<id>` runs
- **THEN** the agent MUST detect the analyzer and language from the
  working directory's `.gaze.yaml`
- **AND** the underlying `gaze` invocation MUST carry
  `--analysis-root .uf/review-head/<id>`, whose session config comes
  from the same working directory (AR-FR-004)

#### Scenario: Agent argument omitted is unchanged

- **GIVEN** `/gaze` invoked with only a mode and package pattern
- **WHEN** the gaze-reporter agent runs
- **THEN** the agent MUST parse mode and pattern exactly as before this
  change
- **AND** the underlying `gaze` invocations MUST NOT carry
  `--analysis-root`

## REMOVED Requirements

None.
