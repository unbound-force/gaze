# Every requirement id below lives in this change
# alone. The capability delta is filed under the existing
# ci-scaffolding capability (the house convention for CI-scaffold
# requirements — see init-ci-scaffold, ci-external-analyzer-support,
# and gaze-init-ci-node-scaffolded-workflow-up):
#   payload-compaction: PC-FR-001..100
#   v2-module-identity: MI-FR-001..100
<!-- Allocation: SC-FR-001..050 for this change.
     Future scaffold changes reserve 051..100.
     This delta extends the ci-scaffolding capability; no other
     capability is touched by this change. -->

## ADDED Requirements

### Requirement: Node runner detection

The system MUST detect the Node test runner when scaffolding the
Node CI workflow, using only filesystem and `package.json`
signals. Detection MUST follow this precedence: Bun when
`bun.lockb`, `bun.lock`, or `bunfig.toml` exists at the target
root or when `package.json` `scripts.test` contains `bun test`
or `bun --bun`; otherwise node:test when `scripts.test` contains
`node --test`; otherwise the default vitest/jest runner. The
`scripts.test` value MUST be treated as literal data — matched
by substring containment only, never interpreted or executed.
An absent `package.json`, an absent or non-string `scripts.test`
value, or malformed `package.json` JSON MUST fall through to the
default runner without failing scaffolding.

Allocation: SC-FR-001

#### Scenario: Bun detected by lockfile

- **GIVEN** the target directory has `package.json` and `bun.lockb`
  at its root
- **WHEN** `gaze init --ci` selects the Node CI workflow
- **THEN** the detected runner MUST be Bun

#### Scenario: Bun detected by alternate lockfiles

- **GIVEN** the target has `package.json` and `bun.lock` (or
  `bunfig.toml`) at its root
- **WHEN** `gaze init --ci` selects the Node CI workflow
- **THEN** the detected runner MUST be Bun

#### Scenario: Bun detected by scripts

- **GIVEN** the target has `package.json` whose `scripts.test`
  value contains `bun test` or `bun --bun`
- **WHEN** `gaze init --ci` selects the Node CI workflow
- **THEN** the detected runner MUST be Bun

#### Scenario: node:test detected by scripts

- **GIVEN** the target has `package.json` whose `scripts.test`
  contains `node --test` and no Bun signal is present
- **WHEN** `gaze init --ci` selects the Node CI workflow
- **THEN** the detected runner MUST be node:test

#### Scenario: Bun wins dual-signal detection

- **GIVEN** the target has a Bun lockfile (or a `scripts.test`
  containing a Bun signal) alongside a `scripts.test` containing
  `node --test`
- **WHEN** `gaze init --ci` selects the Node CI workflow
- **THEN** the detected runner MUST be Bun

#### Scenario: Default runner

- **GIVEN** the target has `package.json` with no Bun or
  node:test signal
- **WHEN** `gaze init --ci` selects the Node CI workflow
- **THEN** the detected runner MUST be the default (vitest/jest)

#### Scenario: Missing package.json does not fail detection

- **GIVEN** the target root has no `package.json`
- **WHEN** runner detection runs
- **THEN** detection MUST fall through to the default runner
  without error

#### Scenario: scripts.test absent or non-string falls through

- **GIVEN** the target has `package.json` with no `scripts.test`
  entry, an empty `scripts` object, or a `scripts.test` value
  that is not a string
- **WHEN** `gaze init --ci` selects the Node CI workflow
- **THEN** detection MUST fall through to the default runner

#### Scenario: Malformed package.json does not fail scaffolding

- **GIVEN** `package.json` exists but is not valid JSON
- **WHEN** `gaze init --ci` scaffolds the Node CI workflow
- **THEN** detection MUST fall through to the default runner
  and scaffolding MUST succeed

#### Scenario: scripts.test is matched as literal data

- **GIVEN** the target has `package.json` whose `scripts.test`
  value contains shell metacharacters or an embedded command
  (for example `bun test; rm -rf /`)
- **WHEN** `gaze init --ci` selects the Node CI workflow
- **THEN** detection MUST match the value only as a literal
  substring and MUST NOT interpret or execute it

### Requirement: Runner-specific CI workflow templates

The scaffold MUST emit a runner-specific CI workflow template for
the detected runner. The Bun template MUST set up Bun via
`oven-sh/setup-bun`, install dependencies with
`bun install --frozen-lockfile`, and run
`bun test --coverage --coverage-reporter=lcov`. The node:test
template MUST create the coverage directory and run:

    mkdir -p coverage && node --test --experimental-test-coverage --test-reporter=lcov --test-reporter-destination=coverage/lcov.info

The `mkdir` is REQUIRED: Node's test runner opens the reporter
destination as a write stream and does not create parent
directories, so a fresh checkout would otherwise fail with ENOENT.
(Bun's own lcov writer creates its output directory; only the
node:test variant needs the explicit mkdir.) The default template
MUST remain `npm ci` + `npm test -- --coverage`. The Bun and
node:test templates MUST write `coverage/lcov.info`; the default
template MUST write Istanbul coverage files under `coverage/` — in
every case at the path the report job already stages and uploads.
All variants MUST pin every GitHub Action by commit SHA with a
version comment, and MUST preserve the shared workflow sections
(triggers, permissions, concurrency, and the `gaze-ai-report`
job). The report job's analyzer `setup:` input MUST match the
variant's package manager: the Bun variant MUST pass
`npm install && npm run build && npm link` (the report runner
provides Node and npm, not Bun, and `npm ci` requires a
`package-lock.json` a Bun-first project does not carry); the
default and node:test variants MUST pass
`npm ci && npm run build && npm link`.

Allocation: SC-FR-002

#### Scenario: Bun workflow content

- **GIVEN** the detected runner is Bun
- **WHEN** the CI workflow is generated
- **THEN** it MUST contain `oven-sh/setup-bun`,
  `bun install --frozen-lockfile`, and
  `bun test --coverage --coverage-reporter=lcov`

#### Scenario: node:test workflow content

- **GIVEN** the detected runner is node:test
- **WHEN** the CI workflow is generated
- **THEN** it MUST contain the exact command:

      mkdir -p coverage && node --test --experimental-test-coverage --test-reporter=lcov --test-reporter-destination=coverage/lcov.info

#### Scenario: Default workflow unchanged

- **GIVEN** the detected runner is the default
- **WHEN** the CI workflow is generated
- **THEN** it MUST contain `npm ci` and `npm test -- --coverage`

### Requirement: Documentation of runner variants

Documentation for `gaze init --ci` MUST describe that the Node
CI workflow picks the test step by detected runner and MUST
state the signals used for Bun and node:test. It MUST note that
the Bun and node:test variants write `coverage/lcov.info` and
that the report will be empty until the analyzer supports lcov.
The Bun and node:test workflow templates MUST carry a header
comment stating the same analyzer-gap warning, so the warning
travels with the generated file.

Allocation: SC-FR-003

#### Scenario: Docs list runners

- **GIVEN** a user reads the CI integration guide or the
  `gaze init` reference
- **WHEN** the docs describe the scaffolded Node workflow
- **THEN** they MUST list the three runner variants, their
  detection signals, and the lcov dependency

#### Scenario: Workflow header warns of the analyzer gap

- **GIVEN** the detected runner is Bun or node:test
- **WHEN** the CI workflow is generated
- **THEN** the workflow MUST carry a header comment stating
  the report will be empty until the analyzer supports lcov,
  and threshold inputs MUST remain report-only by default so
  an empty report cannot silently pass a governance gate


## MODIFIED Requirements

None.

## REMOVED Requirements

None.
