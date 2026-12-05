# Every requirement id below lives in this change
# alone. Related capabilities keep their own allocations:
#   payload-compaction: PC-FR-001..100
#   v2-module-identity: MI-FR-001..100
<!-- Allocation: SC-FR-001..050 for this change.
     Future scaffold changes reserve 051..100.
     No sibling capability is touched by this change. -->

## ADDED Requirements

### Requirement: Node runner detection

The system MUST detect the Node test runner when scaffolding the
Node CI workflow, using only filesystem and `package.json`
signals. Detection MUST follow this precedence: Bun when
`bun.lockb`, `bun.lock`, or `bunfig.toml` exists at the target
root or when `package.json` `scripts.test` contains `bun test`;
otherwise node:test when `scripts.test` contains `node --test`;
otherwise the default vitest/jest runner.

Allocation: SC-FR-001

#### Scenario: Bun detected by lockfile

- **GIVEN** the target directory has `package.json` and `bun.lockb`
  at its root
- **WHEN** `gaze init --ci` selects the Node CI workflow
- **THEN** the detected runner MUST be Bun

#### Scenario: Bun detected by scripts

- **GIVEN** the target has `package.json` whose `scripts.test`
  value contains `bun test`
- **WHEN** `gaze init --ci` selects the Node CI workflow
- **THEN** the detected runner MUST be Bun

#### Scenario: node:test detected by scripts

- **GIVEN** the target has `package.json` whose `scripts.test`
  contains `node --test` and no Bun signal is present
- **WHEN** `gaze init --ci` selects the Node CI workflow
- **THEN** the detected runner MUST be node:test

#### Scenario: Default runner

- **GIVEN** the target has `package.json` with no Bun or
  node:test signal
- **WHEN** `gaze init --ci` selects the Node CI workflow
- **THEN** the detected runner MUST be the default (vitest/jest)

#### Scenario: Malformed package.json does not fail scaffolding

- **GIVEN** `package.json` exists but is not valid JSON
- **WHEN** `gaze init --ci` scaffolds the Node CI workflow
- **THEN** detection MUST fall through to the default runner
  and scaffolding MUST succeed

### Requirement: Runner-specific CI workflow templates

The scaffold MUST emit a runner-specific CI workflow template for
the detected runner. The Bun template MUST set up Bun and run
`bun test --coverage --coverage-reporter=lcov`; the node:test
template MUST run
`node --test --experimental-test-coverage --test-reporter=lcov --test-reporter-destination=coverage/lcov.info`;
the default template MUST remain `npm ci` + `npm test -- --coverage`.
All variants MUST write `coverage/lcov.info` or `coverage/` at the
path the report job already stages and uploads, and MUST preserve
the shared workflow sections (triggers, permissions, concurrency,
and the `gaze-ai-report` job).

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
- **THEN** it MUST contain
  `node --test --experimental-test-coverage --test-reporter=lcov --test-reporter-destination=coverage/lcov.info`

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

Allocation: SC-FR-003

#### Scenario: Docs list runners

- **GIVEN** a user reads the CI integration guide or the
  `gaze init` reference
- **WHEN** the docs describe the scaffolded Node workflow
- **THEN** they MUST list the three runner variants, their
  detection signals, and the lcov dependency


## MODIFIED Requirements

None.

## REMOVED Requirements

None.
