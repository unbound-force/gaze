## 1. Template fix (design D1, D2)

- [x] 1.1 Update `internal/scaffold/assets/ci/gaze-ai-report-node.yml`:
  change the "Stage coverage for upload" step's run command to
  `mkdir -p "$RUNNER_TEMP/gaze-artifact" && cp -r coverage "$RUNNER_TEMP/gaze-artifact/"`
  and the "Upload coverage" step's path to
  `${{ runner.temp }}/gaze-artifact`. Keep `name: coverage-out`,
  `if-no-files-found: error`, and the upload-artifact pin unchanged.
- [x] 1.2 Rewrite the template's staging-related comment blocks in the
  same file: keep the least-common-ancestor rationale, add the
  hidden-path exclusion rationale (`actions/upload-artifact` v4.4.0+
  excludes dot-prefixed paths by default, so staging lives under
  `$RUNNER_TEMP`, outside the workspace and outside any hidden path),
  and reword the `mkdir -p`-creates-an-empty-root comment for the new
  directory name (`if-no-files-found: error` still fails loudly at the
  cause).

## 2. Golden file and test pin updates (design D5)

- [ ] 2.1 Regenerate
  `internal/scaffold/testdata/golden-gaze-ai-report-node.yml` from the
  updated template through the existing golden-render path (same fixed
  versions as today), so the golden file reflects the new staging and
  upload steps.
- [ ] 2.2 Update the Node case of
  `TestRenderCIWorkflowTemplate_VariantYAMLStructure` in
  `internal/scaffold/ci_test.go`: `stageRun` to the new
  `$RUNNER_TEMP` staging command, `uploadPath` to
  `${{ runner.temp }}/gaze-artifact`. Leave the Python case and the Go
  tests untouched.
- [ ] 2.3 Update the Node subtest of `TestRun_CI_VariantScaffolding`
  in `internal/scaffold/ci_test.go`: replace the asserted substring
  `cp -r coverage .gaze-artifact/` with the new staging command
  fragment.

## 3. Regression guard (design D4)

- [ ] 3.1 Add a test to `internal/scaffold/ci_test.go` (named for the
  guard it provides, e.g. `TestNodeWorkflow_StagedUploadContract`)
  that renders the Node template, parses it as YAML, extracts the
  staging step's `run` command and the upload step's `path`, resolves
  `${{ runner.temp }}` against a `t.TempDir()`, sets `RUNNER_TEMP` to
  the same directory, creates a synthetic
  `coverage/coverage-final.json` in a second temp dir as the
  workspace, executes the staging command there via
  `exec.Command("sh", "-c", …)` with `cmd.Dir` set to the workspace,
  and asserts the coverage file exists under the resolved upload path.
- [ ] 3.2 In the same test, assert no component of the resolved upload
  path begins with `.` (encoding `actions/upload-artifact` v4.4.0+'s
  default hidden-file exclusion as a local rule, with a comment naming
  the upstream default and issue #446). Verify the assertion fails
  against the pre-fix `.gaze-artifact` shape before declaring the task
  done (red/green check).

## 4. Docs and website (design D6)

- [ ] 4.1 Update the Node bullet in `docs/guides/ci-integration.md`
  (scaffolded-install section) to name the staging root: coverage is
  staged under `$RUNNER_TEMP` (outside the workspace, outside hidden
  paths) before upload, preserving the `coverage/` prefix in the
  artifact. Add a one-line remediation note for consumers scaffolded
  on the broken v2.7.0 staging (regenerate with
  `gaze init --ci --force` or hand-apply the staging change).
- [ ] 4.2 Update the Node bullet in `docs/reference/cli/init.md` the
  same way (staged under `$RUNNER_TEMP`, not just "staged").
- [ ] 4.3 Create the website documentation issue in
  `unbound-force/website` (Website Documentation Gate — user-facing
  scaffold output changed): `gh issue create --repo unbound-force/website
  --title "docs: gaze init --ci Node workflow stages coverage under
  RUNNER_TEMP (upload-artifact hidden-path fix)" --body "<what changed:
  the scaffolded Node CI workflow's staging/upload steps moved from the
  hidden .gaze-artifact workspace directory to $RUNNER_TEMP/gaze-artifact
  because actions/upload-artifact v4.4.0+ excludes hidden paths by
  default; why it matters: scaffolded Node workflows failed at the
  upload step; pages needing updates: CI integration guide / init
  reference mirrors>"`. Record the issue number in the PR description.

## 5. Verification

- [ ] 5.1 Run the CI-parity checks locally (derive from
  `.github/workflows/test.yml`): `go build ./cmd/gaze`,
  `go test -race -count=1 -short ./...`, and `golangci-lint run`. All
  must pass; the scaffold package's variant, golden, structure, and
  new guard tests must be green.
- [ ] 5.2 Confirm the untouched-surface invariants: Go and Python
  templates and `golden-gaze-ai-report.yml` are byte-identical to the
  pre-change state (`git diff --stat` shows only the Node template,
  Node golden file, `ci_test.go`, the two docs files, and the
  openspec change directory), `minWorkflowTag` and
  `.github/scripts/validate-workflow-floor.sh` are unchanged, and
  `internal/quality/quality.go` is unchanged.
- [ ] 5.3 Verify constitution alignment per the proposal's assessment
  (project constitution, `.specify/memory/constitution.md`): the
  executed staging guard proves Testability (no external services);
  staging under `$RUNNER_TEMP` with the artifact layout unchanged
  proves Minimal Assumptions (no new consumer-facing expectations);
  the hidden-component assertion regression-guarding the upload
  proves Accuracy (backed by an automated test); the docs' staging
  root naming and v2.7.0 remediation note prove Actionable Output (a
  concrete improvement path). Record any deviation from the
  proposal's PASS assessments as a finding rather than editing the
  gate.
