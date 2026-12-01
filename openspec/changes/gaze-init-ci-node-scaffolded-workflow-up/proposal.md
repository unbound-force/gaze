## Why

The Node variant of `gaze init --ci` scaffolds a CI workflow that fails
at its own upload step, every time, on every Node repository.

The scaffolded Node workflow (`internal/scaffold/assets/ci/gaze-ai-report-node.yml`)
stages coverage into a hidden directory and uploads it:

```yaml
- name: Stage coverage for upload
  run: mkdir -p .gaze-artifact && cp -r coverage .gaze-artifact/
- name: Upload coverage
  uses: actions/upload-artifact@ea165f8d65b6e75b540449e92b4886f43607fa02  # v4.6.2
  with:
    name: coverage-out
    path: .gaze-artifact
    if-no-files-found: error
```

Since v4.4.0, `actions/upload-artifact` excludes hidden files and
directories by default (`include-hidden-files: false`). A dot-directory
upload path matches nothing, so the step fails with "No files were
found with the provided path: .gaze-artifact" — a hard failure under
`if-no-files-found: error`. This was observed in
zero-dot-force/reading-stone#41, which copied the staging step from the
v2.7.0 scaffold.

The Go and Python templates upload a single non-hidden file
(`coverage.out`, `coverage.xml`), so they are unaffected.

This violates the epic hard rule from unbound-force/gaze#449
("non-Go (external analyzer) follow-ups after v2.7.0"): `gaze init --ci`
in a Node repository must scaffold a workflow that passes as-is, the
way reading-stone's hand-adapted `ci.yml` does today.

## What Changes

- **Node template**: stage coverage outside the workspace and outside
  any hidden path — under the runner's temp directory — and point the
  upload at it:
  ```yaml
  run: mkdir -p "$RUNNER_TEMP/gaze-artifact" && cp -r coverage "$RUNNER_TEMP/gaze-artifact/"
  ...
  path: ${{ runner.temp }}/gaze-artifact
  ```
  Staging outside the workspace also means nothing transient lands in
  the repository tree. The artifact layout is unchanged:
  `actions/upload-artifact` strips the least-common ancestor of the
  upload path, so the artifact still carries the `coverage/` prefix the
  analyzer expects after download.
- **Template comments**: update the staging rationale comments to
  explain why the staging root lives under `$RUNNER_TEMP` (hidden-path
  exclusion plus workspace cleanliness), replacing the comments that
  reference `.gaze-artifact`.
- **Golden file**: regenerate
  `internal/scaffold/testdata/golden-gaze-ai-report-node.yml`.
- **Test pins**: update the expectations that pin the current strings
  in `internal/scaffold/ci_test.go` — the `stageRun`/`uploadPath`
  fields of `TestRenderCIWorkflowTemplate_VariantYAMLStructure`'s Node
  case (around lines 829–830) and the staging substring asserted by
  `TestRun_CI_VariantScaffolding`'s Node subtest (around line 1106).
- **Regression guard**: add a test that would have caught this — one
  that executes the scaffolded Node workflow's staging step against a
  simulated workspace and asserts the staged files land at the
  upload path, and that the resolved upload path contains no hidden
  (dot-prefixed) components, encoding `actions/upload-artifact`
  v4.4.0+'s default exclusion as a local rule.
- **Docs**: light touch on the Node bullets in
  `docs/guides/ci-integration.md` and `docs/reference/cli/init.md` so
  they name the staging location (`$RUNNER_TEMP`, outside the
  workspace) rather than just "staged".
- **Website documentation issue**: the scaffolded output is
  user-facing, so the implement phase must open a tracking issue in
  `unbound-force/website` (recorded as a task).

### Explicitly out of scope

- The Go and Python templates and the Go golden file — untouched
  (epic hard rule).
- The version-floor machinery: `minWorkflowTag` stays the single
  `v2.3.0` constant, and `.github/scripts/validate-workflow-floor.sh`
  is untouched (epic hard rule: never weaken the guard; variant floors
  are a separate epic piece).
- `include-hidden-files: true` is deliberately rejected: it widens
  what the upload can pick up (epic hard rule: stage outside hidden
  paths instead).
- The Go-native quality path (`internal/quality/quality.go`) — a
  different code path, not affected.
- Epic issue #449's body is not edited to record progress.

## Capabilities

### New Capabilities

- None.

### Modified Capabilities

- `ci-scaffolding`: the Node caller workflow's coverage staging and
  upload steps MUST stage outside hidden paths and outside the
  workspace, so the upload step succeeds under
  `actions/upload-artifact` v4.4.0+ defaults.

### Removed Capabilities

- None.

## Impact

- **Files**: `internal/scaffold/assets/ci/gaze-ai-report-node.yml`,
  `internal/scaffold/testdata/golden-gaze-ai-report-node.yml`,
  `internal/scaffold/ci_test.go`, `docs/guides/ci-integration.md`,
  `docs/reference/cli/init.md`.
- **No Go behavior changes**: the template is embedded data;
  `renderCIWorkflowTemplateForVariant` and the write path are
  unchanged. Only tests and assets change.
- **Consumers**: new scaffolds pass as-is. Already-scaffolded Node
  workflows are user-owned (never auto-overwritten); existing
  consumers hit the failure today and need a one-line remediation —
  re-run `gaze init --ci --force` or hand-apply the staging change.
  Docs note the remediation.
- **Artifact contract unchanged**: the `coverage-out` artifact still
  contains `coverage/` at its root; the reusable workflow's download
  step (`path: .`) and the analyzer's expectations are untouched.

## Constitution Alignment

Assessed against the project constitution (`.specify/memory/constitution.md`).

### I. Accuracy

**Assessment**: PASS

The change fixes an observable defect with a regression test backing
the claim: every scaffolded Node workflow failed at the upload step
because `actions/upload-artifact` v4.4.0+ excludes hidden paths by
default. The executed staging guard fails if a dot-prefixed path
component reappears, so the fixed behavior (staged coverage uploads)
is verified by an automated test rather than assumed.

### II. Minimal Assumptions

**Assessment**: PASS

The fix removes an assumption instead of adding one: the scaffold no
longer assumes `upload-artifact` will pick up dot-prefixed
directories. Staging moves to `$RUNNER_TEMP`, a location every GitHub
Actions runner defines, with no new inputs, flags, or consumer
configuration. The artifact layout (`coverage/` at the root of
`coverage-out`) is unchanged, so the reusable workflow and the
analyzer keep their existing expectations.

### III. Actionable Output

**Assessment**: PASS

The scaffold's output remains self-describing and actionable: the
generated workflow passes as-is, and the staging comments name the
upstream default (hidden-path exclusion) and the reason staging lives
outside the workspace. Consumers scaffolded on the broken v2.7.0
shape get a one-line remediation in the docs (re-run
`gaze init --ci --force` or hand-apply the staging change).

### IV. Testability

**Assessment**: PASS

The regression guard executes the scaffolded staging step in
isolation: render the template, point `RUNNER_TEMP` at a `t.TempDir()`,
run the staging command against a synthetic `coverage/` directory,
and assert the staged files land at the resolved upload path with no
hidden components. No GitHub Actions runtime, no network, no external
services — the failure mode is reproduced and verified locally.
