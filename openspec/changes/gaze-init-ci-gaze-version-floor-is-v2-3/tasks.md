## 1. Variant-aware floor validation (design D1–D4)

All tasks in this group touch `internal/scaffold/scaffold.go` and run
sequentially.

- [x] 1.1 Add the analyzer floor constant and selector to
  `internal/scaffold/scaffold.go`: `const minAnalyzerWorkflowTag =
  "v2.7.0"` beside the existing `minWorkflowTag`, and
  `minWorkflowTagForVariant(variant ciVariant) string` returning
  `minAnalyzerWorkflowTag` for `ciVariantNode`/`ciVariantPython` and
  `minWorkflowTag` otherwise (GoDoc comments on both, per DR-001).
  Reword the `minWorkflowTag` comment: each floor is immutable per
  variant — release tags cannot gain files or inputs retroactively —
  but variants carry different floors and a future analyzer-input
  addition may raise the analyzer floor. Update the
  `Options.GazeVersion`, `resolveCIPin`, and `Run` doc comments that
  reference the single floor to name the per-variant floors.
- [x] 1.2 Hoist variant detection ahead of version validation: add
  `detectCIWorkflowVariant(opts Options) ciVariant` — stat-only and
  silent (go.mod present → `ciVariantGo`; otherwise
  `detectCIVariant(opts)`); change `resolveGazeVersion` to
  `resolveGazeVersion(opts Options, variant ciVariant)` comparing
  against `minWorkflowTagForVariant(variant)`, and `resolveCIPin` to
  `resolveCIPin(opts Options, variant ciVariant)`; in `Run`, call the
  detector before `resolveCIPin` and pass the variant into
  `completeCIContext`, which stops calling `detectCIVariant` itself.
  Constraints: `Run` gains a statement, not a branch (dogfood
  GazeCRAPload gate); `checkGoMod` — the first output-producing call —
  stays after `resolveCIPin`, so no output precedes a validation error
  and the success path's output ordering is byte-identical.
- [x] 1.3 Make the version error variant-aware in
  `resolveGazeVersion`: the Go message stays byte-identical to today's
  (`gaze version %q cannot pin the CI workflow: the reusable AI-report
  workflow first ships in v2.3.0; …`); Node and Python share one
  analyzer message naming the variant — `gaze version %q cannot pin the
  Node CI workflow: its analyzer inputs first ship in v2.7.0; install
  gaze from a release tag (>= v2.7.0) or pass --gaze-version` (and the
  Python spelling). Build both from the variant and its selected floor
  so they cannot drift from the selector.

## 2. Scaffold tests (design D6)

All tasks in this group touch `internal/scaffold/ci_test.go` and run
sequentially after group 1.

- [x] 2.1 Extend `TestResolveGazeVersion` with a `variant` column:
  every existing Go row stays unchanged (pinning Go
  zero-behavior-change); add Node and Python rows for the delta —
  `v2.7.0` accepted (floor inclusive), `v2.6.0` rejected,
  `v2.7.0-rc1` rejected (pre-release of the floor sorts below), a
  pre-release above the floor accepted. Parameterize
  `assertVersionGuidance` to `assertVersionGuidance(t, err, floor)` so
  it expects the variant's floor value while keeping the
  "release tag" / `--gaze-version` substrings.
- [x] 2.2 Extend `TestCIWorkflowTemplate_AntiDrift` to pin
  `minAnalyzerWorkflowTag == "v2.7.0"` alongside the existing
  `minWorkflowTag == "v2.3.0"` pin (floor changes are deliberate
  contract changes that must touch this test).
- [x] 2.3 Extend `TestRun_CI_DevBuildFailsClosed` with Node and Python
  cases (dev build in a `package.json` / `pyproject.toml` directory →
  analyzer-floor error, nothing written, no output before the error)
  and keep the marker-less case asserting the Go-floor error with no
  CI-skip warning (design D3).
- [x] 2.4 Add analyzer-floor `Run` tests: a Node directory with
  `--gaze-version v2.6.0` fails naming `v2.7.0` and writes nothing
  (no `.github/`, no `.opencode/`); a Node directory with
  `v2.7.0` writes the Node workflow; a Go directory with `v2.6.0`
  still succeeds (the asymmetry pin — the Go floor did not move);
  and the symmetric Python cases through the `pyproject.toml`
  marker — a Python directory with `v2.6.0` fails naming `v2.7.0`,
  writes nothing, and produces no output before the error, and a
  Python directory with `v2.7.0` writes the Python workflow — so
  the spec's distinct Python scenarios carry end-to-end coverage,
  not only pure-function matrix rows (spec review finding 8).
- [x] 2.5 Bump the Node and Python subtests of
  `TestRun_CI_VariantScaffolding` from `Version: "v2.4.0"` to
  `"v2.7.0"` (below the new analyzer floor they would fail closed);
  move any literal pin-value assertions with the bump and leave the
  workflow-content assertions untouched.

## 3. Release gate (design D5)

Tasks 3.1 and 3.2 touch different files and may run in parallel; 3.3
depends on both.

- [x] 3.1 [P] Rework `.github/scripts/validate-workflow-floor.sh` for
  multiple floors: discover every declaration matching the
  `min…Tag` naming convention
  (`^[[:space:]]*const min[A-Za-z]*Tag = "[^"]*"`) instead of exactly
  one `minWorkflowTag`; extract name–value pairs; keep exit 2 for
  duplicate names and for zero declarations keep the legacy notice +
  exit 0. Validate every floor against the release tag (below → exit 1
  naming the constant; at → pass; above → floor tag must exist and
  contain `.github/workflows/reusable_gaze_ai_report.yml`). For the
  analyzer floor (`minAnalyzerWorkflowTag`) add the analyzer-inputs
  proof: a tree bearing it must contain a workflow defining the
  `analyzer:` input key (exit 2), and when the release tag is above it,
  the workflow at the analyzer floor tag must define the same key
  (exit 1). Never loosen to "at most one floor".
- [x] 3.2 [P] Rework `.github/scripts/test-validate-workflow-floor.sh`:
  repository-invariant assertions require both floor constants present,
  each declared exactly once, canonical, and pinned to `v2.3.0` and
  `v2.7.0`, and require the tree's reusable workflow to define the
  analyzer inputs. Extend the synthetic matrix with the delta-spec
  cases: below-analyzer-floor rejection (`v2.6.9` → 1), at-floor pass
  (`v2.7.0` → 0), above-both-floors requiring both floor tags
  (`v2.8.0` → 0 only when both exist and the analyzer floor tag's
  workflow defines the inputs), missing analyzer floor tag → 1,
  analyzer floor tag without analyzer inputs → 1, tree-level
  analyzer-inputs absence → 2, a second-floor-below-tag case
  (`minWorkflowTag v2.3.0` + `minAnalyzerWorkflowTag v2.6.0`, tag
  `v2.6.5` → 1, proving the second declaration is validated), and a
  malformed analyzer floor → 2. Add a workflow helper that writes
  analyzer-inputs-bearing workflow content. Update the trailing
  case-count line. Keep every existing single-floor case passing.
- [x] 3.3 Verify the release-guard change end to end: before applying
  3.1, confirm the current validator exits 2 on a two-constant
  synthetic scaffold.go (the guard exists — red check); after 3.1/3.2,
  run `.github/scripts/test-validate-workflow-floor.sh` and confirm
  every case exits as expected, and run the validator against this
  repository with a hypothetical below-analyzer-floor tag (e.g.
  `v2.6.9`) to see the exit-1 floor error name
  `minAnalyzerWorkflowTag`.

## 4. Docs, help text, and website (design D7)

Tasks in this group touch different files and may run in parallel.

- [x] 4.1 [P] Update the `--gaze-version` flag help text in
  `cmd/gaze/main.go` (the `newInitCmd` flag registration): replace the
  single `>= v2.3.0` floor with the per-variant floors — `>= v2.3.0`
  for Go projects, `>= v2.7.0` for Node/Python (the first release
  whose reusable workflow defines the analyzer inputs their templates
  pass).
- [x] 4.2 [P] Update `docs/reference/cli/init.md`: the
  `--gaze-version` flag row (per-variant floors), the "Version pinning"
  paragraph (per-variant floors with the analyzer-inputs reason), and
  the fail-closed example block — keep the Go dev-build example (its
  message is unchanged) and add a Node example showing the
  analyzer-floor rejection naming `v2.7.0`.
- [x] 4.3 [P] Update `docs/guides/ci-integration.md`: in the
  scaffolded-install variant section, state the enforced per-variant
  minimum (`v2.3.0` Go, `v2.7.0` Node/Python); in the
  external-analyzer inputs paragraph (currently advisory — "keep the
  `uses:` pin at or above the release that introduced the inputs you
  pass"), note that `gaze init --ci` now enforces this floor at
  scaffold time.
- [x] 4.4 [P] Update `AGENTS.md` CI/CD item 3: the
  `validate-workflow-floor` gate description moves from "the
  `minWorkflowTag` floor" to every floor declaration — the Go floor and
  the analyzer floor, per-floor tag-existence and workflow-content
  checks, and the analyzer-inputs proof at the analyzer floor tag.
- [x] 4.5 [P] Create the website documentation issue
  (Website Documentation Gate — user-facing CLI behavior changed:
  previously accepted Node/Python pins now fail closed):
  `gh issue create --repo unbound-force/website --title "docs: gaze
  init --ci enforces per-variant --gaze-version floors (v2.3.0 Go,
  v2.7.0 Node/Python)" --body "<what changed, why it matters, which
  pages need updating: the init CLI reference and the CI integration
  guide>"`. Record the issue number in the PR description.

## 5. Verification

- [x] 5.1 CI Parity Gate — replicate the CI checks locally, derived
  from `.github/workflows/` (not from memory): `go build ./cmd/gaze`;
  `go test -race -count=1 -short ./...`; the e2e self-check suite
  `go test -race -count=1 -run 'TestRunSelfCheck' -timeout 30m
  ./cmd/gaze/...`; `.github/scripts/test-validate-workflow-floor.sh`
  (wired into `test.yml` on the Go 1.25 leg); `golangci-lint run`.
  Also confirm the dogfood GazeCRAPload gate stays within its ceiling
  (`Run` gained no branches) via the report pipeline's own output.
- [x] 5.2 Constitution alignment verification (proposal §Constitution
  Alignment): walk the four principles against the finished
  implementation — Accuracy (per-variant accepted-pin sets pinned by
  the new tests, Go column unchanged), Minimal Assumptions (the
  analyzer floor is an explicit enforced constant; Go and marker-less
  behavior byte-identical), Actionable Output (every variant's error
  carries the floor value, the release-tag remedy, and the
  `--gaze-version` escape hatch — asserted), Testability (pure
  resolver with a variant-column matrix; script covered by the
  synthetic-repo matrix; no external services) — and record the result
  in the PR description.
- [x] 5.3 Documentation Validation Gate sweep: confirm every
  user-facing surface the change touches is updated —
  `docs/reference/cli/init.md`, `docs/guides/ci-integration.md`,
  `AGENTS.md` CI/CD item 3, the `--gaze-version` flag help text, and
  GoDoc comments on the new exported/unexported symbols
  (`minWorkflowTagForVariant`, `detectCIWorkflowVariant`,
  `minAnalyzerWorkflowTag`); verify `README.md` and `CLAUDE.md` need
  no changes (they do not reference the floor).
