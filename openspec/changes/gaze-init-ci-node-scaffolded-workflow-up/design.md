# Design: Node Scaffolded Workflow Upload Fix

## Context

`gaze init --ci` renders one of three embedded caller-workflow
templates based on the project marker at the target root
(`internal/scaffold/scaffold.go`: `detectCIVariant` →
`ciTemplatePathForVariant` → `renderCIWorkflowTemplateForVariant` →
`writeCIWorkflow`). The Node template
(`internal/scaffold/assets/ci/gaze-ai-report-node.yml`) stages the
`coverage/` directory that `npm test -- --coverage` produces into
`.gaze-artifact/` and uploads that directory, because
`actions/upload-artifact` strips the least-common ancestor of the
upload path — staging preserves the `coverage/` prefix the
`gaze-analyzer-typescript` report job expects after download.

Since `actions/upload-artifact` v4.4.0, hidden files and directories
are excluded from uploads by default (`include-hidden-files: false`).
A dot-directory upload path matches nothing, so the scaffolded Node
workflow fails at the upload step with "No files were found with the
provided path: .gaze-artifact" (hard failure under
`if-no-files-found: error`). Observed in zero-dot-force/reading-stone#41.

The Go and Python templates upload single non-hidden files
(`coverage.out`, `coverage.xml`) and are unaffected.

## Goals / Non-Goals

**Goals:**

- The scaffolded Node workflow passes as-is on GitHub-hosted runners
  (epic #449 hard rule).
- Nothing transient lands in the scaffolded repository's tree.
- The `coverage-out` artifact layout is byte-compatible with today's
  contract: `coverage/` at the artifact root.
- A local regression guard that would have caught this failure.

**Non-Goals:**

- Changing the Go or Python templates or the Go golden file.
- Variant-specific version floors (single `minWorkflowTag = "v2.3.0"`
  stays; a second floor constant is a separate epic piece, and
  `validate-workflow-floor.sh` stays untouched).
- Touching the reusable workflow or the Go-native quality path.
- Auto-remediating already-scaffolded (user-owned) workflows.

## Proposed Change

### D1 — Stage under `$RUNNER_TEMP`, upload via `${{ runner.temp }}`

The staging step writes to `"$RUNNER_TEMP/gaze-artifact"` (shell
expansion) and the upload step reads `${{ runner.temp }}/gaze-artifact`
(workflow-context expression). Both refer to the same directory, which
is:

- **Outside the workspace** — the runner temp dir lives beside, not
  inside, `$GITHUB_WORKSPACE`, so no staging directory can pollute the
  repository tree, get committed by a later step, or get picked up by
  wildcard uploads.
- **Non-hidden** — `gaze-artifact` has no dot prefix, so
  `upload-artifact` v4.4.0+ defaults upload it normally.

```yaml
- name: Stage coverage for upload
  run: mkdir -p "$RUNNER_TEMP/gaze-artifact" && cp -r coverage "$RUNNER_TEMP/gaze-artifact/"
- name: Upload coverage
  uses: actions/upload-artifact@ea165f8d65b6e75b540449e92b4886f43607fa02  # v4.6.2
  with:
    name: coverage-out
    path: ${{ runner.temp }}/gaze-artifact
    if-no-files-found: error
```

The template's comment blocks are rewritten to carry the full
rationale: LCA stripping (unchanged), the hidden-path exclusion (new),
and workspace cleanliness (new). The old comment that reasons about
`.gaze-artifact` being created empty by `mkdir -p` is reworded for the
new directory name — the `if-no-files-found: error` guard it justifies
is unchanged and still correct: a present-but-empty staging root must
fail at the upload, not at the report job's download.

**Alternatives rejected:**

- *A non-hidden workspace directory (e.g. `gaze-artifact/`)*: works,
  but leaves a transient directory inside the checkout where a later
  step or wildcard upload can pick it up. `$RUNNER_TEMP` is the
  canonical scratch space.
- *`include-hidden-files: true`*: rejected by the epic — it widens
  what the upload can pick up (every hidden file under the path),
  trading a targeted fix for a broader blast radius.

### D2 — Artifact layout is unchanged by construction

`upload-artifact` computes the least-common ancestor of the matched
files and strips it from the stored paths. Today: uploading
`.gaze-artifact` (containing `coverage/…`) stores `coverage/…` at the
artifact root. After D1: uploading `$RUNNER_TEMP/gaze-artifact`
(containing `coverage/…`) still stores `coverage/…` at the artifact
root — the LCA is the staging root either way. The reusable
workflow's download step (`actions/download-artifact` with `path: .`)
therefore sees the identical layout, and the analyzer's
conventional-path expectation holds. No change is needed on the
download or analyzer side (Composability First: the caller-hero fix
requires no coordinated change in the reusable-workflow hero).

### D3 — Rendered output is data; no Go code changes

`renderCIWorkflowTemplateForVariant` performs placeholder
substitution only; the staging change is entirely inside the template
bytes. The only production-adjacent artifacts that change are the
template, its golden file, and the tests that pin it. This keeps the
blast radius at "embedded data + tests" and preserves the File Sync
Invariants (the `ci/` subtree is excluded from the `.opencode/` mirror
by design; the nine-file manifest is untouched).

### D4 — Regression guard: execute the staging step, assert the upload contract

The missing test was not another string pin — the existing pins
(`stageRun`, `uploadPath`, golden file) all passed on the broken
template because they verified only self-consistency. The new guard
(`internal/scaffold/ci_test.go`) closes that gap in two parts:

1. **Execution**: render the Node template, parse it as YAML, extract
   the staging step's `run` command and the upload step's `path`;
   substitute `${{ runner.temp }}` with a `t.TempDir()`, export
   `RUNNER_TEMP` pointing at the same directory, create a synthetic
   `coverage/coverage-final.json` in a second temp dir acting as the
   workspace, and execute the staging command there via
   `exec.Command("sh", "-c", …)` with `cmd.Dir` set to the workspace.
   Assert the coverage file exists under the resolved upload path.
   This proves the shell command and the workflow expression agree —
   they are two spellings of one location written in two languages,
   and only executing one against the other catches drift.
2. **Hidden-component rule**: assert no component of the resolved
   upload path begins with `.`. This encodes
   `actions/upload-artifact` v4.4.0+'s default exclusion as a local
   invariant; the bug's failure mode (a hidden path uploading
   nothing) cannot be reproduced without GitHub's runner, so the rule
   is asserted instead, with a comment naming the upstream default.
   The pre-fix `.gaze-artifact` shape fails this assertion.

Shell execution in tests is acceptable here: gaze ships darwin/linux
only (no Windows release), `sh` is guaranteed on both, and the command
is `mkdir`/`cp` — fast, no network, no `testing.Short()` guard needed.
The test name and location follow the package's conventions
(`TestXxx_Description`, alongside the other variant tests in
`ci_test.go`).

### D5 — Test pin updates ride the existing seams

- `TestRenderCIWorkflowTemplate_VariantYAMLStructure` (Node case):
  `stageRun` becomes
  `mkdir -p "$RUNNER_TEMP/gaze-artifact" && cp -r coverage "$RUNNER_TEMP/gaze-artifact/"`
  and `uploadPath` becomes `${{ runner.temp }}/gaze-artifact`.
- `TestRun_CI_VariantScaffolding` (Node subtest): the asserted
  substring `cp -r coverage .gaze-artifact/` becomes the new staging
  command fragment.
- `internal/scaffold/testdata/golden-gaze-ai-report-node.yml`:
  regenerated from the updated template through the existing
  golden-render path (the structure test rides along via
  `renderVariantTemplate`).

### D6 — Docs and website

- `docs/guides/ci-integration.md` and `docs/reference/cli/init.md`:
  the Node bullets currently say "staged `coverage/` upload" — extend
  to name the staging root (`$RUNNER_TEMP`, outside the workspace) so
  consumers hand-editing their workflows copy the working shape. Add a
  one-line remediation note for consumers already scaffolded on the
  broken staging (user-owned file; `--force` regenerates).
- `unbound-force/website` issue: the scaffolded output is user-facing,
  so the implement phase opens a docs tracking issue (Website
  Documentation Gate). Recorded as a task with the repo, the required
  title prefix (`docs:`), and the content summary.

## Risks / Trade-offs

- **Runner temp availability**: `$RUNNER_TEMP` is a documented default
  env var on GitHub-hosted and self-hosted runners (linux/darwin);
  risk is negligible, and the failure mode if absent is the same loud
  upload failure as today's bug — not a silent regression.
- **Existing consumers**: workflows already scaffolded from v2.7.0
  remain broken until regenerated or hand-fixed; they are user-owned
  by design, and the docs note covers remediation. Auto-overwriting
  them would violate the ownership model (AP-005).
- **Two spellings of one path** (`$RUNNER_TEMP` vs `${{ runner.temp }}`):
  inherent to GitHub Actions (shell vs. expression contexts); D4's
  executed-staging test is the guard that keeps them in agreement.

## Constitution Alignment

References the assessment in `proposal.md` (all four principles PASS,
assessed against the project constitution,
`.specify/memory/constitution.md`).

- **Accuracy**: D4 turns the previously assumed uploadability of the
  staged path into an executed, locally verified assertion with the
  upstream default documented at the assertion site — the hidden-path
  defect is encoded as a failing condition, so the fix is
  regression-guarded.
- **Minimal Assumptions**: D1 stages under `$RUNNER_TEMP`, a
  runner-provided location, and D2 keeps the artifact layout
  unchanged — the previous hidden-path assumption is removed rather
  than worked around, and no new consumer-facing expectations are
  introduced.
- **Actionable Output**: D6 names the staging root and the v2.7.0
  remediation in the consumer guides, so a failing scaffold has a
  concrete one-line fix path.
- **Testability**: D4's guard runs the real staging command against
  synthetic inputs in `t.TempDir()` directories — no GitHub Actions
  runtime, no network, no external services.

## Open Questions

None — the epic's hard rules pre-decided the contested points
(staging location over `include-hidden-files`, Go/Python untouched,
floor machinery untouched).
