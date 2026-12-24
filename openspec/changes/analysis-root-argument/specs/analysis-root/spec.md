# Analysis Root Requirements

<!--
Requirement numbering allocation:
- Allocated to this change: AR-FR-001 .. AR-FR-007
- Reserved for future analysis-root changes: AR-FR-008 and
  above
- Sibling capabilities' requirements live in their own delta
  directories (openspec/changes/<change>/specs/<capability>/) and,
  once synced, under openspec/specs/<capability>/spec.md.
- Related but separate capabilities (crap-coverage-join,
  quality-external-analyzer) carry their own requirement sets in
  their own delta directories and are not modified by this
  change.
-->

## ADDED Requirements

### Requirement: Optional analysis-root argument

AR-FR-001

`gaze report`, `gaze crap`, and `gaze quality` MUST accept an optional
`--analysis-root <dir>` flag. The flag value MUST be validated
pre-flight: a value naming a path that does not exist, or that exists
but is not a directory, MUST fail before any analysis runs, with an
error that names the offending path. A value that cannot be inspected —
for example, a directory the process lacks permission to stat — MUST
likewise fail pre-flight, with the diagnostic preserving the underlying
error text alongside the quoted value. A flag value that is explicitly
set but empty MUST fail pre-flight with an actionable error naming the
flag: an empty expansion of an interpolated variable MUST NOT silently
fall back to the working directory — only a genuinely omitted flag
resolves to the working directory. The error rendering MUST be safe for
terminals and step summaries: the offending value MUST be truncated to
200 runes and rendered in a losslessly-quoted form (Go `%q` style), so
control characters and ANSI escape sequences in a flag value cannot
corrupt stderr, `$GITHUB_STEP_SUMMARY`, or review comments. Every
diagnostic that embeds the flag value — the pre-flight error and the
symlink-evaluation fallback warning alike — MUST use this same
truncated, losslessly-quoted rendering. The resolved root MUST be the
flag value canonicalized once at the analysis entry point —
`filepath.Abs` followed by `filepath.EvalSymlinks` — so every downstream
consumer uses one canonical path: when symlink evaluation succeeds, two
filesystem names for the same tree produce identical reports. A value
whose symlink evaluation fails is a degraded path, not a canonical one —
the run proceeds against the Abs path with a warning. The flag MUST NOT
be added to any other `gaze` command. When the flag is omitted, the
analysis root MUST be the process working directory, and every command
MUST behave exactly as before this change.

#### Scenario: Flag omitted keeps current behavior

- **GIVEN** a working directory inside a Go module
- **WHEN** `gaze report` runs with no `--analysis-root` flag
- **THEN** the run MUST behave identically to the same invocation before
  this change
- **AND** the analysis root MUST be the working directory

#### Scenario: Invalid root fails pre-flight

- **GIVEN** any working directory
- **WHEN** `gaze report --analysis-root ./does-not-exist` runs
- **THEN** the run MUST fail before any analysis starts
- **AND** the error MUST name `./does-not-exist`

#### Scenario: Root that is a file fails pre-flight

- **GIVEN** a file at `./cover.out`
- **WHEN** `gaze report --analysis-root ./cover.out` runs
- **THEN** the run MUST fail before any analysis starts
- **AND** the error MUST name `./cover.out`

#### Scenario: Other commands do not gain the flag

- **GIVEN** any working directory
- **WHEN** `gaze analyze --analysis-root <root> ./...` runs
- **THEN** the invocation MUST fail with an unknown-flag error
- **AND** the flag MUST NOT be registered on `gaze analyze`, `gaze
  docscan`, `gaze self-check`, `gaze init`, or `gaze schema`

#### Scenario: Symlinked root produces the canonical report

- **GIVEN** a symlink `<alias>` pointing at a Go module directory
  `<root>`
- **WHEN** `gaze crap --analysis-root <alias> ./...` runs
- **THEN** the analysis MUST read the module at the canonical path of
  `<alias>`
- **AND** the report MUST be identical to a run with `--analysis-root
  <root>`

### Requirement: Analysis reads source from the root

AR-FR-002

When `--analysis-root <dir>` is set, every analysis input the command
discovers MUST be resolved starting from `<dir>` — module-root
discovery, package loading, coverage generation, side-effect,
classification, and quality analysis, and the `--gate-on-change` VCS
diff — and the invocation working directory MUST NOT influence which
source is analyzed. The resolved root MUST reach every one of those
consumers through filesystem or discrete-process-argument APIs — a
process working directory (`cmd.Dir`), `packages.Config.Dir`, or
argument lists — and MUST NOT be interpolated into a shell command
string in any consumer. When the root directory contains no Go module
(no `go.mod` at the root or any parent), a Go-native run MUST fail with
an error that names the root and states that no Go module was found
there, distinguishable from a no-packages-in-module error. When
`--gate-on-change` is set and the analysis root is not a git repository,
the run MUST fail with an actionable error naming the root — the gate
MUST NOT silently pass as an empty diff.

#### Scenario: Package discovery follows the root

- **GIVEN** a scratch working directory with no Go source, and a
  complete Go module at `<root>` containing package
  `example.com/root/pkg` with one function
- **WHEN** `gaze crap --analysis-root <root> ./...` runs from the
  scratch directory
- **THEN** the analysis MUST report the functions of
  `example.com/root/pkg`
- **AND** the run MUST NOT fail with a module-root or no-packages error

#### Scenario: Coverage runs inside the root

- **GIVEN** a Go module at `<root>` whose tests pass, and a working
  directory elsewhere
- **WHEN** `gaze crap --analysis-root <root> ./...` runs without
  `--coverprofile`
- **THEN** the internal `go test -coverprofile` MUST execute with its
  working directory inside `<root>`
- **AND** the reported line coverage MUST reflect the tests of the
  module at `<root>`

#### Scenario: Worktree head analyzed without checkout

- **GIVEN** a detached git worktree at `.uf/review-head/<id>` containing
  the head of a Go module, and a reviewer checkout at a different commit
- **WHEN** `gaze report --analysis-root .uf/review-head/<id>
  --format=markdown ./...` runs from the reviewer checkout
- **THEN** the report MUST contain the CRAP, quality, classification,
  and health data of the worktree tree
- **AND** the run MUST NOT require the reviewer checkout to match the
  worktree head

#### Scenario: Gate-on-change diff runs inside the root

- **GIVEN** a Go module at `<root>` with one staged modification to one
  file
- **WHEN** `gaze crap --analysis-root <root> --gate-on-change=staged
  ./...` runs from a different working directory
- **THEN** the change-gate comparison MUST diff the working tree at
  `<root>`
- **AND** the gate MUST NOT consider files under the invocation working
  directory

#### Scenario: Gate-on-change against a non-git root fails actionably

- **GIVEN** a directory `<root>` containing a Go module but no `.git`
  directory
- **WHEN** `gaze crap --analysis-root <root> --gate-on-change=staged
  ./...` runs
- **THEN** the run MUST fail with an error naming `<root>` and stating
  that it is not a git repository
- **AND** the gate MUST NOT silently pass as an empty diff

#### Scenario: Root without a module fails actionably

- **GIVEN** an existing, readable directory `<root>` containing no
  `go.mod`, and no `go.mod` in any parent of `<root>`
- **WHEN** `gaze crap --analysis-root <root> ./...` runs
- **THEN** the run MUST fail with an error that names `<root>` and
  states that no Go module was found there
- **AND** the diagnostic MUST be distinguishable from a
  no-packages-in-module error

### Requirement: Report paths are relative to the root

AR-FR-003

When `--analysis-root <dir>` is set, file paths in the rendered report
MUST be relative to the resolved analysis root (the module root found
from `<dir>`, or `<dir>` itself for external-analyzer runs), exactly as
they are relative to the module root today when the flag is omitted.

#### Scenario: Paths do not leak the absolute root

- **GIVEN** a Go module at an absolute path `<root>` with function
  `pkg.DoWork`
- **WHEN** `gaze report --analysis-root <root> --format=markdown ./...`
  runs
- **THEN** the report MUST show `pkg.DoWork` at a path like
  `pkg/work.go`
- **AND** the report MUST NOT show the absolute path of `<root>` in
  function locations

### Requirement: Discovered config and baseline follow the root

AR-FR-004

When `--analysis-root <dir>` is set, `.gaze.yaml` discovery and
auto-detected baseline resolution (`.gaze/baseline.json`) MUST start
from the resolved module dir, not the invocation working directory.

#### Scenario: Config is discovered at the root

- **GIVEN** a `.gaze.yaml` at `<root>/.gaze.yaml` setting
  `crap_threshold: 3`, and no `.gaze.yaml` in the invocation working
  directory
- **WHEN** `gaze crap --analysis-root <root> ./...` runs
- **THEN** the run MUST load the `.gaze.yaml` from `<root>`
- **AND** the flagging threshold MUST be 3

#### Scenario: Auto-detected baseline comes from the root

- **GIVEN** a baseline at `<root>/.gaze/baseline.json` and no `.gaze/`
  directory in the invocation working directory
- **WHEN** `gaze crap --analysis-root <root> ./...` runs with no
  `--baseline` flag
- **THEN** the auto-detected baseline comparison MUST use
  `<root>/.gaze/baseline.json`

### Requirement: Explicit paths and outputs stay anchored to the invocation directory

AR-FR-005

Explicitly-passed file-path flags — `--coverprofile`, `--baseline`,
`--baseline-root`, and `--config` — MUST resolve against the invocation
working directory, exactly as before this change. Output destinations —
stdout, `$GITHUB_STEP_SUMMARY`, and the system temp directory — MUST be
unchanged by the flag.

#### Scenario: Explicit profile flag still resolves from the invocation directory

- **GIVEN** a coverage profile at `./coverage.out` in the invocation
  working directory
- **WHEN** `gaze report --analysis-root <root> --coverprofile
  ./coverage.out ./...` runs
- **THEN** the run MUST read `./coverage.out` relative to the invocation
  working directory

### Requirement: Root applies to the external-analyzer path

AR-FR-006

When `--analysis-root <dir>` is set together with `--analyzer` or
`--language` on `gaze report` or `gaze quality`, the resolved root MUST
be the session's module dir and MUST be forwarded to the analyzer as the
existing `root_path` protocol parameter. The analyzer subprocess
contract MUST NOT change. When `--analysis-root` is not set, the
external path resolves to the working directory exactly as before this
change — the report-language-dispatch requirement governs that case, and
this requirement claims only the flag-set case, so the two requirements
do not overlap.

#### Scenario: Analyzer receives the root

- **GIVEN** an external analyzer on PATH and a non-Go project at
  `<root>`
- **WHEN** `gaze report --analyzer <cmd> --analysis-root <root> ./...`
  runs from an unrelated working directory
- **THEN** the analyzer session MUST receive `<root>` as `root_path`
- **AND** the analysis MUST read the project at `<root>`

### Requirement: gaze-reporter accepts an analysis root

AR-FR-007

The `gaze-reporter` agent MUST accept an optional `--analysis-root
<path>` argument. When present, the agent MUST validate that the path is
an existing directory, MUST read `.gaze.yaml` and project-language
markers from that directory, MUST append `--analysis-root <path>` to
every `gaze` invocation it drives — forwarding the path as a discrete
process argument, never through shell interpolation — and MUST prefer
that directory's own `cmd/gaze` source when building Gaze from source.
Diagnostics the agent renders that embed the path MUST use the same
truncated, losslessly-quoted rendering as the CLI (AR-FR-001). When the
argument is absent, the agent MUST behave exactly as before this change.

#### Scenario: Agent forwards the root

- **GIVEN** `/gaze --analysis-root .uf/review-head/<id>` invoked by a
  review command
- **WHEN** the gaze-reporter agent runs the report
- **THEN** the underlying `gaze report` invocation MUST carry
  `--analysis-root .uf/review-head/<id>`
- **AND** the shown report MUST be the worktree tree's report

#### Scenario: Agent detects the analyzer from the root

- **GIVEN** a `.gaze.yaml` at `.uf/review-head/<id>/.gaze.yaml`
  declaring a `python` analyzer, and a different or absent `.gaze.yaml`
  in the working directory
- **WHEN** `/gaze --analysis-root .uf/review-head/<id>` runs
- **THEN** the agent MUST detect the analyzer and language from the
  worktree's `.gaze.yaml`

#### Scenario: Agent argument omitted is unchanged

- **GIVEN** `/gaze` invoked with only a mode and package pattern
- **WHEN** the gaze-reporter agent runs
- **THEN** the agent MUST parse mode and pattern exactly as before this
  change
- **AND** the underlying `gaze` invocations MUST NOT carry
  `--analysis-root`
