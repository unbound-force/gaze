# CI Workflow — Unset Thresholds Are Report-Only

## ADDED Requirements

### Requirement: Unset threshold inputs MUST NOT be enforced

The reusable gaze AI-report workflow's `max-crapload`, `max-gaze-crapload` and `min-contract-coverage` inputs MUST be `type: number` with `default: -1`. The `Run gaze AI report` step MUST pass a threshold flag to `gaze report` only when that input's value is zero or positive. A negative or empty value MUST be treated as unset, and no flag is passed for it.

#### Scenario: No thresholds set

- **GIVEN** a caller that sets none of the three threshold inputs
- **WHEN** the `Run gaze AI report` step runs
- **THEN** `gaze report` receives no `--max-crapload`, `--max-gaze-crapload` or `--min-contract-coverage` flag, and the run is report-only

#### Scenario: Explicit zero is live

- **GIVEN** a caller that sets `max-crapload: 0`
- **WHEN** the step runs
- **THEN** `gaze report` receives `--max-crapload=0`

#### Scenario: Positive thresholds pass through

- **GIVEN** a caller that sets `max-crapload: 38`, `max-gaze-crapload: 6` and `min-contract-coverage: 8`
- **WHEN** the step runs
- **THEN** `gaze report` receives `--max-crapload=38 --max-gaze-crapload=6 --min-contract-coverage=8`
