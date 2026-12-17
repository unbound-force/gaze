# Design: Variant-Specific `--gaze-version` Floors for `gaze init --ci`

## Context

`gaze init --ci` validates its `uses:`/`--gaze-version` pin against a
single floor, `const minWorkflowTag = "v2.3.0"`
(`internal/scaffold/scaffold.go`) — the first release tag containing
`.github/workflows/reusable_gaze_ai_report.yml`. The Node and Python CI
variants (added by `ci-external-analyzer-support`, issue #375) pass
reusable-workflow inputs that only exist from `v2.7.0` (`analyzer`,
`packages`, `setup`, `node-version`, `python-version`; verified present
at tag `v2.7.0`, absent at `v2.6.0`). A pin between the two floors is
therefore accepted for Node/Python repositories while producing a
workflow GitHub rejects at load time (undefined `workflow_call` inputs).

The wiring problem the fix must solve: `Run` resolves and validates the
pin (`resolveCIPin` → `resolveGazeVersion`, a pure function of `opts`)
**before** the variant is detected (inside `completeCIContext`, after
`checkGoMod`). The floor must become a function of the variant without
weakening the existing invariants (from `init-ci-scaffold` design D6):

1. A failed `--ci` invocation writes nothing — version validation
   precedes every filesystem write (the `.opencode/` asset walk).
2. A failed `--ci` invocation prints nothing before the error
   (`TestRun_CI_DevBuildFailsClosed` asserts `output == ""`), so the
   combined dev-build-without-go.mod case fails on the version error,
   not the missing-marker skip path.

Constitution alignment carries over from the proposal: Accuracy (the
accepted-pin set must match reality per variant), Minimal Assumptions
(the analyzer-inputs release assumption becomes an explicit, enforced
constant), Actionable Output (the error names the variant's floor and
both remedies), Testability (pure resolver, table-driven matrices,
synthetic script repos — no external services).

## Goals / Non-Goals

### Goals

- Reject `--gaze-version` pins below `v2.7.0` in Node and Python
  repositories, with an error naming the variant's floor; accept them
  unchanged in Go repositories (floor stays `v2.3.0`).
- Preserve both fail-closed invariants above, byte-identically, for
  every input that today fails or succeeds in a Go repository or a
  marker-less directory.
- Keep the release-time floor gate (`validate-workflow-floor.sh`) and
  its CI test parsing and validating **every** floor declaration —
  never loosened to "at most one floor".
- Keep `resolveGazeVersion` pure and table-testable; keep `Run`
  branch-free (it sits at the dogfood GazeCRAPload gate ceiling —
  `max-gaze-crapload: 6` in `test.yml`'s dogfood job).

### Non-Goals

- Changing any CI template (`gaze-ai-report*.yml`) or golden file —
  template content and rendered output are unaffected by a validation
  fix (epic run boundary; `gaze-init-ci-node-scaffolded-workflow-up`
  / #446 already landed the template-side fix).
- Raising the Go floor, changing the default pin (the binary's own
  version), or validating that a tag *exists* (validation is offline by
  design).
- The Go-native quality path (`internal/quality/quality.go`) — a
  different code path, unaffected.
- Editing the epic (#449) body; automation tracks progress there.
- Enforcing per-input floors (e.g., a future input shipping in v2.9.0):
  one analyzer floor covers the five inputs, which shipped atomically
  in one release. A future input addition raises the analyzer floor.

## Decisions

### D1: Two `const` declarations plus a variant-keyed selector

```go
const minWorkflowTag = "v2.3.0"        // Go variant (unchanged)
const minAnalyzerWorkflowTag = "v2.7.0" // Node/Python variants

func minWorkflowTagForVariant(variant ciVariant) string
```

`minWorkflowTagForVariant` returns `minAnalyzerWorkflowTag` for
`ciVariantNode`/`ciVariantPython` and `minWorkflowTag` otherwise.

Rationale: string constants (convention CS-012) remain
machine-parseable by the release gate, which greps `scaffold.go` as its
single source of truth — the value is never duplicated into the script.
Keeping the `minWorkflowTag` name unchanged preserves the release
script's existing anchor, the anti-drift test, and every doc reference;
renaming it to something variant-neutral would churn all three for no
semantic gain. `minAnalyzerWorkflowTag` follows issue #419's naming
suggestion and the `min…Tag` convention the release gate discovers
(D5).

Alternatives rejected: a `map[ciVariant]string` (mutable package-level
state, convention CS-007, and invisible to the script's `const` grep);
computing the floor in `resolveGazeVersion` without named constants
(hides the values from the release gate and the drift guard).

The `minWorkflowTag` comment's "the floor never moves" claim is
reworded: each floor is immutable **per variant** — release tags cannot
gain files or inputs retroactively — but different variants carry
different floors, and a future input addition may raise the analyzer
floor. The `Options.GazeVersion`, `resolveCIPin`, and `Run` doc
comments that reference the single floor are updated alongside.

### D2: Silent variant detection hoisted ahead of version validation

New helper, called by `Run` before `resolveCIPin`:

```go
// detectCIWorkflowVariant reports which CI workflow template the run
// will render: go.mod present → Go; otherwise package.json → Node,
// pyproject.toml → Python, neither → Go (the caller turns that into
// the skip path). Stat-only and silent — no writes, no output.
func detectCIWorkflowVariant(opts Options) ciVariant
```

`Run` becomes:

```go
variant := detectCIWorkflowVariant(opts)          // silent, stat-only
gazeVersion, err := resolveCIPin(opts, variant)    // variant-aware floor
if err != nil { return nil, err }
goModPath, goModAbsent := checkGoMod(opts)         // unchanged position
ci := completeCIContext(opts, goModPath, goModAbsent, gazeVersion, variant)
```

`resolveGazeVersion` takes the variant (`resolveGazeVersion(opts,
variant)`), compares against `minWorkflowTagForVariant(variant)`, and
stays a pure function — now of `(opts, variant)` — so the
version-resolution matrix gains a variant column instead of filesystem
fixtures. `resolveCIPin` threads the variant through unchanged
otherwise. `completeCIContext` receives the pre-computed variant and
stops calling `detectCIVariant` itself, keeping a single detection site
per run (no double marker stats, no divergence window between two
detections).

Why this preserves the invariants:

- **Fail-before-any-write**: `detectCIWorkflowVariant` only calls
  `os.Stat`. The first filesystem write in `Run` remains the
  `.opencode/` asset walk, which runs after validation. (`checkGoMod`
  already stats before validation today; stats are not writes.)
- **No output before the error**: detection prints nothing.
  `checkGoMod` — the first output-producing call — stays *after*
  `resolveCIPin`, so the success path's output ordering (go.mod warning
  → CI-specific warnings → walk → summary → next steps) and the failure
  path's silence are both byte-identical.
- **Dev-build marker-less case**: a directory with none of the three
  markers detects as Go (existing `detectCIVariant` behavior), so the
  version error still fires with the Go floor before the CI-skip path
  is reachable — exactly today's behavior (D3).
- **Dogfood GazeCRAPload gate**: `Run` gains a statement, not a branch;
  the new control flow lives in `detectCIWorkflowVariant` and
  `minWorkflowTagForVariant` — small, directly unit-tested functions.

Alternatives rejected:

- *Two-phase validation* (form check first at the current call site,
  variant floor check inside `completeCIContext` after detection):
  splits one validation across two sites with two error messages, and
  in a Node repository the missing-go.mod warning would print before
  the version error — breaking the no-output-before-error property and
  changing the fail-closed-first output shape.
- *Moving `checkGoMod` before `resolveCIPin`* to reuse its go.mod stat
  for variant detection: reorders observable output (warnings before
  the version error) — the same property broken from the other side.
- *Detecting the variant twice* (once for validation, once inside
  `completeCIContext`): redundant stats and a theoretical
  markers-changed-between-detections divergence; threading the variant
  through costs one parameter and removes both.

### D3: Marker-less directories validate against the Go floor

`detectCIVariant` already returns `ciVariantGo` when no marker exists —
`completeCIContext` turns that into the skip path. `Run`'s hoisted
detection inherits this, so a marker-less directory validates its
version against `v2.3.0` (the lowest floor) *before* the skip decision.
Every input in a marker-less directory behaves exactly as today: dev
builds and pre-`v2.3.0` pins fail closed with the Go-floor error; valid
pins reach the skip warning.

Alternative rejected: skipping version validation when no marker is
detected — it would silently convert today's version error into the
skip path for dev builds in marker-less directories, a behavior change
outside this change's scope that weakens fail-closed.

### D4: Error messages — Go wording unchanged, Node/Python name the variant and floor

The Go variant keeps today's message byte-for-byte:

```text
gaze version "v2.2.0" cannot pin the CI workflow: the reusable AI-report workflow first ships in v2.3.0; install gaze from a release tag (>= v2.3.0) or pass --gaze-version
```

Node and Python share one analyzer-inputs message naming the variant:

```text
gaze version "v2.6.0" cannot pin the Node CI workflow: its analyzer inputs first ship in v2.7.0; install gaze from a release tag (>= v2.7.0) or pass --gaze-version
```

Both shapes carry the same guidance triple the tests assert today — the
floor value, "release tag", and `--gaze-version` — so
`assertVersionGuidance` becomes variant-aware by parameterizing the
expected floor. Keeping the Go message byte-identical pins
zero-behavior-change for Go repositories (Accuracy) and leaves every
existing Go-path test assertion intact; the variant label in the
Node/Python message tells the user *which* scaffold rejected the pin
(Actionable Output). The message is built from the variant and its
selected floor, so it cannot drift from the selector.

### D5: Release gate — shape-based discovery of every floor, per-floor validation, analyzer-inputs proof

`validate-workflow-floor.sh` changes:

- **Discovery**: the grep broadens from the exact
  `const minWorkflowTag = "` to the floor-naming convention
  `^[[:space:]]*const min[A-Za-z]*Tag = "[^"]*"`, extracting
  name–value pairs. Every declaration found is parsed and validated;
  duplicate *names* still exit 2; **zero** declarations still takes the
  legacy notice + exit 0 path. The "expected exactly one" check is
  replaced by "every declaration validated" — strictly stronger; a
  third `min…Tag` floor added later is covered automatically (binding
  constraint: never loosen to "at most one floor").
- **Per-floor validation** (each floor `F`, release tag `T`):
  `T < F` → exit 1 naming `F`; `T == F` → pass; `T > F` → tag `F` must
  exist in the local repo and contain
  `.github/workflows/reusable_gaze_ai_report.yml` (the existing checks,
  looped per floor). Errors name the offending constant.
- **Analyzer-inputs proof**: the analyzer floor is identified by its
  conventional name (`minAnalyzerWorkflowTag`). At tree level, a tree
  bearing it must contain a workflow that defines the analyzer inputs
  (exit 2 otherwise — the per-floor analog of the existing
  floor-bearing-tree check, and it covers the `T == F` release-is-the-
  floor case). At tag level, when `T > F_analyzer`, the workflow at tag
  `F_analyzer` must define the analyzer inputs (exit 1 otherwise) —
  without this, raising the analyzer floor to a tag whose workflow
  lacks the inputs would pass the gate while shipping the exact bug
  class this change fixes. "Defines the analyzer inputs" is grepped as
  the `analyzer:` input key; the five inputs shipped atomically in
  v2.7.0, so one key proves the release, and checking all five adds
  fragility without signal.
- **Repository-invariant layer (test script)**: the CI test asserts
  this repository carries exactly the expected floor set — both
  constants present, each declared exactly once, canonical, and pinned
  to `v2.3.0` and `v2.7.0` — and that the tree's workflow defines the
  analyzer inputs. Adding, removing, renaming, or relocating any floor
  constant fails CI until the expectations (and the validator's
  coverage of it) are consciously reviewed. This is the belt to
  shape-based discovery's suspenders: a floor named outside the
  `min…Tag` convention is invisible to the script, but it cannot enter
  this repository without failing the enumerated invariants.

The synthetic-repo matrix keeps every existing case (a single-floor
tree is still valid input to the shape-based validator) and adds
multi-floor cases per the delta spec: below-analyzer-floor rejection,
at-analyzer-floor pass, above-both-floors requiring both floor tags,
missing analyzer floor tag, analyzer floor tag whose workflow lacks the
inputs, tree-level analyzer-inputs absence, a second-floor-below-tag
case proving the second declaration is validated, and a malformed
analyzer floor value.

### D6: Test architecture

- `TestResolveGazeVersion`: the table gains a `variant` column. The Go
  column keeps every existing row unchanged (pinning Go
  zero-behavior-change); Node and Python add the delta rows — at the
  analyzer floor inclusive (`v2.7.0` passes), between the floors
  (`v2.6.0` fails naming `v2.7.0`), pre-release of the analyzer floor
  sorts below (`v2.7.0-rc1` fails), pre-release above passes. Node and
  Python rows are mirror images (same floor), asserted through the same
  table rather than duplicated test functions.
- `assertVersionGuidance(t, err)` → `assertVersionGuidance(t, err,
  floor)`: expects the variant's floor value in the message, keeping
  the "release tag" / `--gaze-version` substrings.
- `TestRun_CI_DevBuildFailsClosed`: gains Node and Python cases (dev
  build in a `package.json` / `pyproject.toml` directory fails with the
  analyzer-floor error, nothing written, no output) and keeps the
  marker-less case (Go-floor error, no skip warning).
- New `TestRun_CI_AnalyzerFloor` cases: Node directory +
  `--gaze-version v2.6.0` → error naming `v2.7.0`, nothing written;
  Node directory + `v2.7.0` → Node workflow written (the success
  counterpart); Go directory + `v2.6.0` → still succeeds (the
  asymmetry pin).
- `TestRun_CI_VariantScaffolding`: its Node/Python subtests currently
  run with `Version: "v2.4.0"` — below the new analyzer floor — and are
  bumped to `v2.7.0`. The versions were arbitrary test inputs, not
  contracts; the workflow-content assertions are unaffected except
  where they pin the literal pin value, which moves with the bump.
- `TestCIWorkflowTemplate_AntiDrift`: pins `minAnalyzerWorkflowTag ==
  "v2.7.0"` alongside the existing `minWorkflowTag == "v2.3.0"` pin —
  a floor change is a deliberate contract change that must touch the
  test.
- `TestDetectCIVariant` (pure detection) and the golden/structure tests
  (pure rendering through `renderCIWorkflowTemplateForVariant`, no
  validation) are unchanged.
- `detectCIWorkflowVariant` is exercised through the `Run` tests (its
  inputs are the same markers `TestDetectCIVariant` already covers
  plus the go.mod-present case, which every Go `Run` test exercises).
- Release-gate script tests per D5.

Coverage strategy (constitution IV): the new production code —
`minWorkflowTagForVariant`, `detectCIWorkflowVariant`, the
`resolveGazeVersion` variant parameter — is covered by the expanded
table-driven unit tests and `Run`-level tests above; every branch of
the selector and both marker paths of the detector are reached. The
script changes are covered by the synthetic-repo matrix. No new code
depends on external services.

### D7: Docs, help text, and the website gate

- `cmd/gaze/main.go`: the `--gaze-version` flag help text moves from
  `>= v2.3.0` to the per-variant floors (validation itself lives in
  the scaffold package — the CLI layer only wires the flag).
- `docs/reference/cli/init.md`: the `--gaze-version` flag row, the
  "Version pinning" paragraph, and the fail-closed error example state
  the per-variant floors (`v2.3.0` Go, `v2.7.0` Node/Python) with the
  analyzer-inputs reason.
- `docs/guides/ci-integration.md`: the variant-detection section and
  the external-analyzer inputs paragraph state the enforced per-variant
  minimum (today they only advise keeping the pin at or above the
  inputs release — the scaffold now enforces it).
- `AGENTS.md` CI/CD item 3: the `validate-workflow-floor` description
  moves from "the `minWorkflowTag` floor" to every floor declaration
  (Go and analyzer floors, per-floor tag checks, analyzer-inputs
  proof).
- Website Documentation Gate: user-facing CLI behavior changes
  (previously accepted invocations now fail closed), so a
  `unbound-force/website` issue is filed before the implementing PR
  merges.

## Risks / Trade-offs

- **A floor constant named outside the `min…Tag` convention escapes the
  release gate.** Accepted: it cannot enter this repository without
  failing the CI test's enumerated floor-set invariants, which are
  reviewed alongside the script; and the anti-drift Go test pins the
  constants the selector uses. The alternative — an enumerated
  name list in the script — silently ignores a new convention-shaped
  floor, which is the exact loosening the run constraints forbid.
- **The analyzer-inputs check is a single-key grep (`analyzer:`).**
  Accepted: the five inputs shipped atomically in one release, so one
  key proves the release; a false positive would require a workflow
  defining an `analyzer:` input key without analyzer support, which
  is not a meaningful state.
- **Redundant `go.mod` stat** (`detectCIWorkflowVariant`, then
  `checkGoMod`). Accepted: stat-only, negligible cost, and the
  alternative (reusing one stat) requires reordering output-producing
  calls, which D2 rejects.
- **Two error-message shapes** (Go vs Node/Python). Accepted: keeps the
  Go path byte-stable and its test assertions intact; both shapes are
  generated from the same variant/floor data, so they cannot drift
  from the selector.
- **`TestRun_CI_VariantScaffolding` version bump churn.** Accepted:
  the pins were arbitrary test inputs; the bump is the visible proof
  that the new floor changes Node/Python behavior and Go behavior
  not at all.
- **Release-gate strictness could block a legitimate release** (e.g.,
  an analyzer floor raised above the tag being released). That is the
  gate working as designed — the released binary would reject its own
  Node/Python scaffolds; the remedy is to release from a tree whose
  floors match reality, never to weaken the gate.
