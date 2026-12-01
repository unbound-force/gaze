# CI Scaffolding — Variant-Specific Version Floors

## ADDED Requirements

None.

## MODIFIED Requirements

### Requirement: Version pin MUST be validated against the minimum workflow-shipping release

The `uses:` version pin MUST be resolved from the build-time gaze
version and MUST be a valid semantic version at or above the floor for
the detected CI variant:

- **Go** (`go.mod` at the repository root): `v2.3.0`, the first release
  tag containing the reusable workflow file.
- **Node** (`package.json`, no `go.mod`) and **Python**
  (`pyproject.toml`, no `go.mod` and no `package.json`): `v2.7.0`, the
  first release tag whose reusable workflow defines the analyzer inputs
  these variants' templates pass (`analyzer`, `packages`, `setup`,
  `node-version`, `python-version`).
- A directory with **none** of the three markers MUST validate against
  the Go floor (`v2.3.0`, the lowest) before the CI-skip path is taken.

The `--gaze-version` flag MUST accept an override and MUST apply the
identical per-variant validation.

Variant detection MUST occur exactly once per `Run` invocation and its
result MUST be threaded through `resolveCIPin` and `completeCIContext`
without re-detection (no divergence window between two marker checks).

Previously: the `uses:` version pin was validated against a single floor
(`v2.3.0`) for every CI variant, and `resolveGazeVersion` was a pure
function of `opts` alone (`resolveGazeVersion(opts)` comparing against
`minWorkflowTag`); variant detection occurred inside `completeCIContext`
after version validation.

#### Scenario: Release build emits its own tag

- **GIVEN** a gaze binary built with `-X main.version=v2.8.0`
- **WHEN** `gaze init --ci` runs in a Go-module-at-root directory
- **THEN** the generated `uses:` reference ends in `@v2.8.0`

#### Scenario: Go override at the Go floor is accepted

- **GIVEN** a gaze binary of any version and a Go-module-at-root directory
- **WHEN** `gaze init --ci --gaze-version=v2.3.0` runs
- **THEN** the generated `uses:` reference ends in `@v2.3.0`

#### Scenario: Go override between the floors is accepted

- **GIVEN** a gaze binary of any version and a Go-module-at-root directory
- **WHEN** `gaze init --ci --gaze-version=v2.6.0` runs
- **THEN** the generated `uses:` reference ends in `@v2.6.0`, because the
  Go floor remains `v2.3.0` — the Go template passes no analyzer inputs

#### Scenario: Node override at the analyzer floor is accepted

- **GIVEN** a target directory with `package.json` and no `go.mod`
- **WHEN** `gaze init --ci --gaze-version=v2.7.0` runs
- **THEN** the generated `uses:` reference ends in `@v2.7.0` and the
  generated `with:` block passes the analyzer inputs

#### Scenario: Python override at the analyzer floor is accepted

- **GIVEN** a target directory with `pyproject.toml` and no `go.mod`
- **WHEN** `gaze init --ci --gaze-version=v2.7.0` runs
- **THEN** the generated `uses:` reference ends in `@v2.7.0`

### Requirement: Unresolvable version pins MUST fail closed

Development builds (version `dev` or otherwise non-semver), pre-floor
versions, and invalid `--gaze-version` values MUST cause
`gaze init --ci` to fail with an error naming the detected variant's
floor and directing the user to install gaze from a release tag or pass
`--gaze-version`. The variant MUST be detected before version
validation, and that detection MUST be silent (no warnings, no other
output). On validation failure, no workflow file and no `.opencode/
files MUST be written, and no output MUST precede the error. A
directory with none of the recognized project markers MUST fail closed
on version errors against the Go floor rather than taking the CI-skip
path. The single detection result covers both validation and rendering
— `completeCIContext` MUST receive the pre-computed variant and MUST NOT
re-detect.

Previously: unresolvable version pins failed closed with an error naming
the single floor (`v2.3.0`) and directing the user to install from a
release tag or pass `--gaze-version`; the variant was not named and no
single-detection-site invariant existed.

#### Scenario: Dev build fails closed

- **GIVEN** a gaze binary whose version is `dev`
- **WHEN** `gaze init --ci` runs without `--gaze-version`
- **THEN** the command fails with guidance to install gaze from a
  release tag or pass `--gaze-version`, and no workflow file is written

#### Scenario: Pre-Go-floor version is rejected in a Go repository

- **GIVEN** a gaze binary whose version is `v2.2.0` (or any valid
  semver below `v2.3.0`) and a Go-module-at-root directory
- **WHEN** `gaze init --ci` runs
- **THEN** the command fails explaining that the reusable workflow
  first ships in `v2.3.0`, and no workflow file is written

#### Scenario: Below-analyzer-floor override is rejected in a Node repository

- **GIVEN** a target directory with `package.json` and no `go.mod`
- **WHEN** `gaze init --ci --gaze-version=v2.6.0` runs
- **THEN** the command fails explaining that the Node workflow's
  analyzer inputs first ship in `v2.7.0` (naming the `v2.7.0` floor),
  no workflow file is written, no `.opencode/` files are written, and
  no output precedes the error

#### Scenario: Below-analyzer-floor override is rejected in a Python repository

- **GIVEN** a target directory with `pyproject.toml` and no `go.mod`
- **WHEN** `gaze init --ci --gaze-version=v2.6.0` runs
- **THEN** the command fails naming the `v2.7.0` floor and nothing is
  written

#### Scenario: Invalid override is rejected

- **GIVEN** a gaze binary of any version
- **WHEN** `gaze init --ci --gaze-version=<value>` runs with `<value>`
  invalid semver or below the detected variant's floor
- **THEN** the command fails and no workflow file is written

#### Scenario: Marker-less directory fails on the version error, not the skip path

- **GIVEN** a target directory with none of `go.mod`, `package.json`,
  or `pyproject.toml`, and a gaze binary whose version is `dev`
- **WHEN** `gaze init --ci` runs
- **THEN** the command fails with the version error validated against
  the Go floor (`v2.3.0`) and no CI-skip warning is printed

## REMOVED Requirements

None.
