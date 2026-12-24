## ADDED Requirements

### Requirement: Optional analysis-root argument

`gaze report`, `gaze crap`, and `gaze quality` MUST accept an optional
`--analysis-root <dir>` flag. The flag value MUST be validated pre-flight: a value
naming a path that does not exist, or that exists but is not a directory, MUST fail
before any analysis runs, with an error that names the offending path. When the flag is
omitted, the analysis root MUST be the process working directory, and every command
MUST behave exactly as before this change.

#### Scenario: Flag omitted keeps current behavior

- **GIVEN** a working directory inside a Go module
- **WHEN** `gaze report` runs with no `--analysis-root` flag
- **THEN** the run MUST behave identically to the same invocation before this change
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

### Requirement: Analysis reads source from the root

When `--analysis-root <dir>` is set, every analysis input the command discovers MUST
be resolved starting from `<dir>` — module-root discovery, package loading, coverage
generation, and side-effect, classification, and quality analysis — and the invocation
working directory MUST NOT influence which source is analyzed.

#### Scenario: Package discovery follows the root

- **GIVEN** a scratch working directory with no Go source, and a complete Go module at
  `<root>` containing package `example.com/root/pkg` with one function
- **WHEN** `gaze crap --analysis-root <root> ./...` runs from the scratch directory
- **THEN** the analysis MUST report the functions of `example.com/root/pkg`
- **AND** the run MUST NOT fail with a module-root or no-packages error

#### Scenario: Coverage runs inside the root

- **GIVEN** a Go module at `<root>` whose tests pass, and a working directory elsewhere
- **WHEN** `gaze crap --analysis-root <root> ./...` runs without `--coverprofile`
- **THEN** the internal `go test -coverprofile` MUST execute with its working
  directory inside `<root>`
- **AND** the reported line coverage MUST reflect the tests of the module at `<root>`

#### Scenario: Worktree head analyzed without checkout

- **GIVEN** a detached git worktree at `.uf/review-head/<id>` containing the head of a
  Go module, and a reviewer checkout at a different commit
- **WHEN** `gaze report --analysis-root .uf/review-head/<id> --format=markdown ./...`
  runs from the reviewer checkout
- **THEN** the report MUST contain the CRAP, quality, classification, and health data
  of the worktree tree
- **AND** the run MUST NOT require the reviewer checkout to match the worktree head

### Requirement: Report paths are relative to the root

When `--analysis-root <dir>` is set, file paths in the rendered report MUST be
relative to the resolved analysis root (the module root found from `<dir>`, or `<dir>`
itself for external-analyzer runs), exactly as they are relative to the module root
today when the flag is omitted.

#### Scenario: Paths do not leak the absolute root

- **GIVEN** a Go module at an absolute path `<root>` with function `pkg.DoWork`
- **WHEN** `gaze report --analysis-root <root> --format=markdown ./...` runs
- **THEN** the report MUST show `pkg.DoWork` at a path like `pkg/work.go`
- **AND** the report MUST NOT show the absolute path of `<root>` in function locations

### Requirement: Discovered config and baseline follow the root

When `--analysis-root <dir>` is set, `.gaze.yaml` discovery and auto-detected baseline
resolution (`.gaze/baseline.json`) MUST start from the resolved module dir, not the
invocation working directory.

#### Scenario: Config is discovered at the root

- **GIVEN** a `.gaze.yaml` at `<root>/.gaze.yaml` setting
  `crap_threshold: 3`, and no `.gaze.yaml` in the invocation working directory
- **WHEN** `gaze crap --analysis-root <root> ./...` runs
- **THEN** the run MUST load the `.gaze.yaml` from `<root>`
- **AND** the flagging threshold MUST be 3

#### Scenario: Auto-detected baseline comes from the root

- **GIVEN** a baseline at `<root>/.gaze/baseline.json` and no `.gaze/` directory in the
  invocation working directory
- **WHEN** `gaze crap --analysis-root <root> ./...` runs with no `--baseline` flag
- **THEN** the auto-detected baseline comparison MUST use `<root>/.gaze/baseline.json`

### Requirement: Explicit paths and outputs stay anchored to the invocation directory

Explicitly-passed file-path flags — `--coverprofile`, `--baseline`, `--baseline-root`,
and `--config` — MUST resolve against the invocation working directory, exactly as
before this change. Output destinations — stdout, `$GITHUB_STEP_SUMMARY`, and the
system temp directory — MUST be unchanged by the flag.

#### Scenario: Explicit profile flag still resolves from the invocation directory

- **GIVEN** a coverage profile at `./coverage.out` in the invocation working directory
- **WHEN** `gaze report --analysis-root <root> --coverprofile ./coverage.out ./...`
  runs
- **THEN** the run MUST read `./coverage.out` relative to the invocation working
  directory

### Requirement: Root applies to the external-analyzer path

When `--analysis-root <dir>` is set together with `--analyzer` or `--language` on
`gaze report` or `gaze quality`, the resolved root MUST be the session's module dir
and MUST be forwarded to the analyzer as the existing `root_path` protocol parameter.
The analyzer subprocess contract MUST NOT change.

#### Scenario: Analyzer receives the root

- **GIVEN** an external analyzer on PATH and a non-Go project at `<root>`
- **WHEN** `gaze report --analyzer <cmd> --analysis-root <root> ./...` runs from an
  unrelated working directory
- **THEN** the analyzer session MUST receive `<root>` as `root_path`
- **AND** the analysis MUST read the project at `<root>`

### Requirement: gaze-reporter accepts an analysis root

The `gaze-reporter` agent MUST accept an optional `--analysis-root <path>` argument.
When present, the agent MUST validate that the path is an existing directory, MUST
read `.gaze.yaml` and project-language markers from that directory, MUST append
`--analysis-root <path>` to every `gaze` invocation it drives, and MUST prefer that
directory's own `cmd/gaze` source when building Gaze from source. When the argument is
absent, the agent MUST behave exactly as before this change.

#### Scenario: Agent forwards the root

- **GIVEN** `/gaze --analysis-root .uf/review-head/<id>` invoked by a review command
- **WHEN** the gaze-reporter agent runs the report
- **THEN** the underlying `gaze report` invocation MUST carry
  `--analysis-root .uf/review-head/<id>`
- **AND** the shown report MUST be the worktree tree's report

#### Scenario: Agent detects the analyzer from the root

- **GIVEN** a `.gaze.yaml` at `.uf/review-head/<id>/.gaze.yaml` declaring a `python`
  analyzer, and a different or absent `.gaze.yaml` in the working directory
- **WHEN** `/gaze --analysis-root .uf/review-head/<id>` runs
- **THEN** the agent MUST detect the analyzer and language from the worktree's
  `.gaze.yaml`

#### Scenario: Agent argument omitted is unchanged

- **GIVEN** `/gaze` invoked with only a mode and package pattern
- **WHEN** the gaze-reporter agent runs
- **THEN** the agent MUST parse mode and pattern exactly as before this change
- **AND** the underlying `gaze` invocations MUST NOT carry `--analysis-root`
