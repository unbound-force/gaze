## Why

The `--analysis-root` flag (`analysis-root-argument`, #552) makes a run
analyze a tree other than the working directory — its motivating
deployment is review automation reporting on a pull-request head
materialized as a detached worktree. The flag currently anchors
`.gaze.yaml` discovery and auto-detected `.gaze/baseline.json`
resolution to the analysis root (AR-FR-004, design D1). In that
deployment this lets the tree under review choose its own governance
inputs: a pull request can loosen CRAP thresholds, exclude its own
files from analysis, or swap the baseline its regression gate compares
against. The invocation directory — the checkout the reviewer
controls — is the trusted side; the analyzed tree is not.

The original D1 decision (c0c67dd4) was recorded by an automatic
answer, not a human decision; the human has now decided the opposite.
The behavior has not shipped in any release (latest release is
v2.9.0), so there is no compatibility window to preserve — now is the
cheapest moment to correct the trust boundary.

## What Changes

- With `--analysis-root <dir>` set on `gaze report`, `gaze crap`, and
  `gaze quality`, `.gaze.yaml` discovery and auto-detected baseline
  resolution start from the invocation working directory, applying
  exactly the lookup the same command applies when the flag is
  omitted. Config discovery stops being an input of the analysis root.
- Every part of `.gaze.yaml` follows that anchor: CRAP and GazeCRAP
  thresholds, excludes, baseline comparison settings (`file`,
  `epsilon`, `new_function_threshold`), classification thresholds,
  external-analyzer discovery, and documentation-scan options.
- A `.gaze.yaml` or `.gaze/baseline.json` that exists only at the
  analysis root is not used; the run sees defaults (or no baseline)
  instead.
- Explicitly passed file-path flags — `--config`, `--baseline`,
  `--baseline-root`, `--coverprofile` — keep their existing
  invocation-directory resolution (AR-FR-005, unchanged).
- Omitting the flag is byte-identical to today: all existing
  flag-omitted behavior and the tests that pin it stay untouched.
- The `gaze-reporter` agent's detection step reads `.gaze.yaml` and
  project-language markers from the working directory — never from
  the root — so the tree under review cannot steer its own analyzer
  selection.
- Delta specs supersede AR-FR-004 (renamed and modified) and modify
  AR-FR-007; the `--analysis-root` flag help text (three commands),
  the three CLI reference docs' "Analysis root" sections, and the
  agent prompt (plus its embedded scaffold mirror) are updated to
  match.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `analysis-root`: discovered config and baseline resolution move from
  the analysis root to the invocation directory (AR-FR-004 renamed to
  "Discovered config and baseline follow the invocation directory" and
  rewritten; AR-FR-007's agent detection clause inverted). All other
  AR-FR requirements are unchanged, including AR-FR-005 (explicit
  paths), AR-FR-006 (external session `root_path`), and AR-FR-001
  (flag-omitted invariance).

### Removed Capabilities

None.

## Impact

- **Code**: `cmd/gaze/main.go` (config seeds in `runCrap`,
  `runQuality`, `runReport`, `resolveBaselinePath`, `loadAndCompare`,
  `initExternalSession`), `internal/aireport/` (`RunnerOptions`
  gains a config-dir field threaded through `runProductionPipeline`
  and the CRAP/quality/classify/docscan steps), and
  `internal/provider/goprovider/` (`GoContractCoverageProvider` gains
  a config-dir field). Zero-value/empty-sentinel fields keep every
  existing test seam and today's flag-omitted behavior byte-identical.
- **Analysis behavior**: none. Source, packages, coverage generation,
  excludes' path-relativization base, docscan's scan tree, and the
  external analyzer session `root_path` all stay anchored to the
  analysis root; only where config and baseline are *read from*
  changes.
- **Docs**: `docs/reference/cli/report.md`, `docs/reference/cli/crap.md`,
  `docs/reference/cli/quality.md` flag tables and "Analysis root"
  sections; flag help text on all three commands.
- **Agent**: `.opencode/agents/gaze-reporter.md` and its byte-identical
  embedded mirror `internal/scaffold/assets/agents/gaze-reporter.md`.
- **Tests**: the four tests pinning root-side config discovery
  (`TestRunCrap_AnalysisRootConfigDiscoveredAtRoot`,
  `TestRunCrap_AnalysisRootAutoDetectedBaselineFromRoot`,
  `TestRunQuality_AnalysisRootConfigDiscoveredAtRoot`,
  `TestRunQuality_AnalysisRootExcludeAppliedFromRoot`) are inverted;
  new tests cover invocation-dir-wins, root-only-not-used, the
  scratch-invocation-dir fallback, and the external session path.
- **Spec sequencing**: `openspec/specs/analysis-root/` does not exist
  yet — the prior change `analysis-root-argument` is still active.
  This change's RENAMED/MODIFIED deltas can only sync once
  `analysis-root-argument` has archived; this change must archive
  after it.
- **Release impact**: none — the superseded behavior is unreleased.

## Constitution Alignment

Assessed against the Unbound Force org constitution
(`.specify/memory/constitution.md`).

### I. Autonomous Collaboration

**Assessment**: PASS

The change is communicated through spec deltas, updated flag help,
and docs — well-defined artifacts, no new runtime coupling. The
decision record (superseding c0c67dd4) is captured here and in the
delta's "Previously:" lines, so future agents read the trust-boundary
rationale without needing this conversation.

### II. Composability First

**Assessment**: PASS

Each command (`gaze report`, `gaze crap`, `gaze quality`) implements
the invocation-dir rule independently through its existing config
lookup; no cross-command coupling is introduced. Gaze remains usable
standalone with no new mandatory inputs — a project with no
`.gaze.yaml` anywhere behaves exactly as before.

### III. Observable Quality

**Assessment**: PASS

No output format or schema changes: JSON schemas, exit codes, and
report structure are untouched. The behavioral change is pinned by
deterministic directory-fixture tests (both directions: invocation
config wins; root-only config is ignored). The trust-boundary
rationale is recorded in the proposal and design with provenance to
the originating decision.

### IV. Testability

**Assessment**: PASS

Every affected path is testable in isolation with temp-directory
fixtures and injected config-dir seeds — no network, no external
services. The design preserves the existing seams (params-struct
injection on `runCrap`, the `RunnerOptions` pipeline, the stub
contract-coverage provider) and specifies new coverage for each
delta-spec scenario.

### Gaze project constitution

The Gaze constitution's four principles are also honored: **Accuracy**
(config must not silently bind to the wrong tree — pinned by tests in
both directions), **Minimal Assumptions** (the rule is stated as "the
same lookup the command already performs", adding no new user-facing
concepts), **Actionable Output** (report content unchanged), and
**Testability** (coverage strategy specified per scenario in
tasks.md).
