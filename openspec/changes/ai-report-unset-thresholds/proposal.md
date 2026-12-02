# Proposal: Report-only when the reusable AI-report workflow's thresholds are unset

## Why

`reusable_gaze_ai_report.yml` promises report-only mode when a caller leaves `max-crapload`, `max-gaze-crapload` and `min-contract-coverage` unset (#458). It doesn't deliver it. GitHub passes an unset `type: number` input that has no `default` as `0`, not as an empty string. So the `[ -n "$MAX_CRAPLOAD" ]` guards always fire, and the report runs with `--max-crapload=0 --max-gaze-crapload=0 --min-contract-coverage=0`. Any project with a CRAPload above 0 then fails.

Evidence: zero-dot-force/reading-stone calls the workflow at v2.7.0 with no thresholds. Its first main run ([46526758887](https://github.com/zero-dot-force/reading-stone/actions/runs/46526758887)) shows `MAX_CRAPLOAD: 0`, `MAX_GAZE_CRAPLOAD: 0` and `MIN_CONTRACT_COVERAGE: 0` in the step environment. It renders the full report, then fails with "one or more quality thresholds failed".

Every `gaze init --ci` template (Go, Node, Python) ships these inputs commented out and is documented as report-only. So every scaffolded workflow fails as soon as `OPENCODE_CONFIG_CONTENT` is configured. Gaze's own dogfood job sets all three thresholds, which is why this never showed here.

## What Changes

- The three threshold inputs keep `type: number` and gain `default: -1`, which means unset.
- The `Run gaze AI report` step passes a threshold flag only when its value isn't negative. An explicit `0` is still enforced as a live threshold.
- A test runs the step's real script against a stub `gaze` and asserts which flags it passes: none for the defaults, a flag for `0` and for positive values.
- The consumer docs (`docs/guides/ci-integration.md` input table) state the `-1` default and that a negative value means unset.

## Impact

- Callers that set thresholds: no change.
- Callers that leave them unset, including every scaffolded workflow: they get the report-only run the docs already describe.
- The scaffold templates and golden files don't change.
- Ships in a patch release, v2.7.1.
