# CI Scaffolding — Node Coverage Upload From a Non-Hidden Path

## MODIFIED Requirements

### Requirement: Scaffold MUST detect non-Go project markers

When `gaze init --ci` is run in a directory with no `go.mod` at the repository root, it MUST check for `package.json` (Node) and `pyproject.toml` (Python) before skipping. If `package.json` exists, it MUST scaffold a Node caller workflow. If `package.json` is absent but `pyproject.toml` exists, it MUST scaffold a Python caller workflow. Only when none of the three markers exist MUST it skip with the existing warning.

#### Scenario: Node project scaffolds Node workflow

- **GIVEN** a target directory with `package.json` and no `go.mod`
- **WHEN** `gaze init --ci --gaze-version v2.5.0` runs
- **THEN** it writes `.github/workflows/gaze-ai-report.yml` containing a Node test job (setup-node, npm install/test with coverage, staging under the runner's temp directory and upload from there — per the ADDED staging requirement below), and a `gaze-ai-report` job calling the reusable workflow with `analyzer: gaze-analyzer-typescript` and `packages: ./src/...`

#### Scenario: Python project scaffolds Python workflow

- **GIVEN** a target directory with `pyproject.toml` and no `go.mod`
- **WHEN** `gaze init --ci --gaze-version v2.5.0` runs
- **THEN** it writes `.github/workflows/gaze-ai-report.yml` containing a Python test job and a caller with the Python analyzer

#### Scenario: Unrecognized project still warns

- **GIVEN** a target directory with none of `go.mod`, `package.json`, or `pyproject.toml`
- **WHEN** `gaze init --ci` runs
- **THEN** it prints the existing warning ("skipping CI scaffolding (--ci): ...") and writes no workflow, while `.opencode/` scaffolding proceeds

Previously: The Node scenario required a Node test job that runs npm install/test with coverage and uploads `coverage/`, without constraining where coverage is staged. The v2.7.0 implementation staged into the hidden `.gaze-artifact/` workspace directory, which `actions/upload-artifact` v4.4.0+ excludes by default, so every scaffolded Node workflow failed at the upload step (issue #446). This change constrains the Node test job's staging and upload to a non-hidden path outside the workspace, defined by the ADDED requirements below.

## ADDED Requirements

### Requirement: Scaffolded Node workflow MUST stage coverage outside hidden paths

The Node caller workflow scaffolded by `gaze init --ci` MUST stage
coverage into a directory outside the repository workspace and outside
any hidden (dot-prefixed) path component, and its upload step MUST
reference that same directory. The staging step MUST NOT rely on
`include-hidden-files` to make a hidden path uploadable, and the
staged layout MUST preserve the `coverage/` prefix.

#### Scenario: Staging destination matches the upload path

- **GIVEN** the Node caller workflow rendered by `gaze init --ci`
- **WHEN** the "Stage coverage for upload" step's `run` command and
  the "Upload coverage" step's `path` input are inspected
- **THEN** both resolve to the same directory under the runner's temp
  directory (`$RUNNER_TEMP` in the shell command, `${{ runner.temp }}`
  in the upload path), and that directory is not inside the repository
  workspace

#### Scenario: Upload path survives upload-artifact's hidden-file default

- **GIVEN** the Node caller workflow rendered by `gaze init --ci`
- **WHEN** the upload step's `path` is resolved with `${{ runner.temp }}`
  substituted by a real directory
- **THEN** no component of the resolved path begins with `.`, so
  `actions/upload-artifact` v4.4.0+ (which excludes hidden files and
  directories by default) does not exclude the staged coverage, and
  the upload step's `if-no-files-found: error` does not fire

#### Scenario: Artifact layout is unchanged

- **GIVEN** a Node workflow whose staging directory contains
  `coverage/coverage-final.json`
- **WHEN** the upload step runs
- **THEN** the resulting `coverage-out` artifact carries
  `coverage/coverage-final.json` at its root (the upload action strips
  the staging root, the least-common ancestor), matching what the
  reusable workflow's download step and the analyzer expect

#### Scenario: Go and Python scaffolds are untouched

- **GIVEN** the Go and Python CI templates and the Go golden file
  (`internal/scaffold/testdata/golden-gaze-ai-report.yml`)
- **WHEN** this change is applied
- **THEN** they are byte-identical to their prior state — their
  single-file uploads (`coverage.out`, `coverage.xml`) never stage
  into a hidden directory and are not affected

### Requirement: Node staging contract MUST be guarded by an executed staging test

The Node variant's staging and upload contract MUST be verified by a
test that renders the template, executes the staging step's shell
command in a simulated workspace, and asserts the staged coverage
lands at the resolved upload path with no hidden components — the
check that would have caught the `.gaze-artifact` failure locally.

#### Scenario: Executed staging step lands coverage at the upload path

- **GIVEN** the rendered Node workflow, a simulated workspace
  containing `coverage/coverage-final.json`, and `RUNNER_TEMP` pointing
  at a temporary directory
- **WHEN** the staging step's `run` command executes in that workspace
- **THEN** the coverage file exists under the upload step's resolved
  `path`, proving the staging command and the upload path agree

#### Scenario: A hidden upload path fails the guard

- **GIVEN** a rendered Node workflow whose upload path resolves to a
  directory with a dot-prefixed component (the pre-fix
  `.gaze-artifact` shape)
- **WHEN** the guard's hidden-component assertion runs
- **THEN** it fails, so reintroducing a hidden staging path cannot
  pass the test suite

#### Scenario: Golden file and structure pins track the template

- **GIVEN** the updated Node template
- **WHEN** the variant golden-file test and the variant
  YAML-structure test run
- **THEN** the regenerated
  `internal/scaffold/testdata/golden-gaze-ai-report-node.yml` matches
  the rendered template byte-for-byte, and the structure test pins the
  new staging `run` command and upload `path` strings

### Requirement: Node staging change MUST ship with consumer guidance

The staging fix MUST be accompanied by consumer-facing documentation
and website tracking: the CI integration guide and the init reference
MUST name the `$RUNNER_TEMP` staging root and the remediation for
workflows scaffolded on the broken v2.7.0 staging, and a documentation
issue MUST be filed in `unbound-force/website` to track the
scaffold-output change (Website Documentation Gate).

#### Scenario: Consumer docs name the staging root and the remediation

- **GIVEN** the merged change
- **WHEN** `docs/guides/ci-integration.md` and
  `docs/reference/cli/init.md` are read
- **THEN** their Node scaffold bullets state that coverage is staged
  under `$RUNNER_TEMP` (outside the workspace and outside hidden
  paths) before upload, and name the remediation for
  v2.7.0-scaffolded workflows (re-run `gaze init --ci --force` or
  hand-apply the staging change)

#### Scenario: Website documentation issue tracks the change

- **GIVEN** the user-facing change to scaffolded workflow output
- **WHEN** the change lands
- **THEN** an issue exists in `unbound-force/website` describing the
  staging change, why it matters, and which pages need updating, and
  its number is recorded in the PR description
