# Tasks: Report-only when the reusable AI-report workflow's thresholds are unset

## 1. Reusable workflow

- [ ] 1.1 In `.github/workflows/reusable_gaze_ai_report.yml`, add `default: -1` to `max-crapload`, `max-gaze-crapload` and `min-contract-coverage`, and say in each description that a negative value means unset.
- [ ] 1.2 In the `Run gaze AI report` step, replace the three `[ -n ... ]` guards with a `case` that skips negative or empty values, and correct the comment above them.

## 2. Tests

- [ ] 2.1 In `cmd/gaze/ci_workflow_test.go`, pin `default: -1` for the three threshold inputs in `TestCIWorkflow_ReusableExternalAnalyzerInputs`.
- [ ] 2.2 Add `TestCIWorkflow_ReusableThresholdGuards`. It runs the `Run gaze AI report` script with `bash` against a stub `gaze` on `PATH` and checks the recorded flags for the defaults (`-1`), an explicit `0`, positive values and empty strings.

## 3. Docs

- [ ] 3.1 In `docs/guides/ci-integration.md`, set the threshold inputs' default to `-1` in the reusable workflow input table, and say that a negative value means unset (report-only for that threshold).

## 4. Verify

- [ ] 4.1 Run the CI gates locally: `go build ./...`, `go test -race -count=1 ./...`, `golangci-lint run`, plus `openspec validate ai-report-unset-thresholds --strict`.
- [ ] 4.2 After release, confirm reading-stone's `gaze-ai-report` job passes on main once its pin is bumped to the new tag.
