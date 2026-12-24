# Tasks: Analysis-Root Argument

## 0. Prerequisites

- [ ] 0.1 Verify the spec artifacts are committed and pushed before
  implementation begins (Spec Commit Gate): `git status --short` shows
  no untracked files under `openspec/changes/analysis-root-argument/`,
  and `git log --oneline origin/opsx/analysis-root-argument` contains
  the proposal commit and the spec-review fixes.

## 1. Root resolution foundation (cmd/gaze)

- [ ] 1.1 Add `resolveAnalysisRoot` to `cmd/gaze/main.go` (design D2):
  an omitted flag (cobra `Changed() == false`) returns `os.Getwd()` with
  today's `getting working directory` error wrapping; a flag explicitly
  set to an empty value fails pre-flight with an actionable error
  (AR-FR-001 fail-closed rule); non-empty input runs a pre-flight
  `os.Stat` (mirroring the `--coverprofile` FR-004/005 style) and fails
  with `--analysis-root %q: ...` for a missing path or a non-directory —
  the value truncated to 200 runes before `%q` quoting (AR-FR-001) — and
  for a value that cannot be stat'd (permission denied; chmod-000
  fixture, skipped when running as root), preserving the underlying stat
  error text in the diagnostic; returns the canonicalized path otherwise
  (`filepath.Abs` then `filepath.EvalSymlinks`, falling back to the Abs
  path with a warning when symlink evaluation fails). Add table-driven
  tests (`TestResolveAnalysisRoot_*`) covering all branches — omitted,
  explicitly-empty, missing, non-directory, permission-denied, over-long
  value (asserting the 200-rune truncation and `%q` rendering), valid,
  symlink (TC-006, TC-009).
- [ ] 1.2 Add the `analysisRoot string` field to `crapParams`,
  `qualityParams`, and `reportParams`; register the `--analysis-root`
  flag on `newCrapCmd`, `newQualityCmd`, and `newReportCmd` with help
  text that states the as-if-cwd semantic and that explicit file-path
  flags still resolve from the invocation directory. No behavioral
  wiring yet — flag reads land in phases 3–5.

## 2. Directory-aware loaders (internal/)

- [ ] 2.1 [P] `internal/loader/loader.go`: change `Load(pattern string)`
  to `Load(dir, pattern string)` setting `packages.Config.Dir`, and
  `IsMainPkg(pkgPath string)` to `IsMainPkg(dir, pkgPath string)`
  (design D3). No cwd-defaulting wrappers. Extend
  `internal/loader/loader_test.go` with temp-dir tests proving a package
  loads in `dir` while `t.Chdir` points elsewhere (TC-004).
- [ ] 2.2 [P] `internal/analysis/analyzer.go`: add `Dir string` to
  `Options` (documented: empty falls back to the process working
  directory only for callers that have not migrated), and make
  `LoadAndAnalyze` load via `loader.Load(opts.Dir, pattern)`. Update
  `analysis` tests with a temp-dir fixture package.
- [ ] 2.3 [P] `internal/provider/goprovider/`: change
  `LoadTestPackage(pkgPath)` to `LoadTestPackage(dir, pkgPath)` setting
  `Dir` alongside `Tests: true` (`contract.go`); thread the module dir
  through `GoSideEffectAnalyzer.Analyze`, `BuildContractCoverage`, and
  the `contractCoverageDeps` / quality-pipeline seams so every
  `loader.Load` / `loader.IsMainPkg` / `LoadTestPackage` /
  `loadAndAnalyze` call passes the dir (design D3). Update
  `contract_internal_test.go`, `contract_test.go`, and `sideeffect`
  callers.
- [ ] 2.4 [P] `internal/aireport/runner_steps.go`: update the
  `qualityPipelineDeps` seams (`d.loadAndAnalyze`,
  `d.resolvePackagePaths` where signatures change) and their wiring so
  `runQualityStep` / `runClassifyStep` / `runClassifyResults` pass
  `moduleDir` into the dir-aware loaders, and the classify step's
  `analysis.Options` sets `Dir` (design D3). Update
  `pipeline_internal_test.go` / `runner_steps_test.go` seam fakes for
  the new signatures.
- [ ] 2.5 `cmd/gaze/main.go` call-site migration for the shared helpers:
  `runClassify` (`loader.Load(moduleDir, pkgPath)`), `autoDetectMainPkg`
  (gains a `moduleDir` parameter; callers pass it), and the CLI
  `loadTestPackage` wrapper. This task touches `main.go` and therefore
  runs after 1.1–1.2 land to avoid merge conflicts; it exists to keep
  the build green before phase 3 wiring.

## 3. Command integration: gaze crap

- [ ] 3.1 In `runCrap` (native path), resolve the base dir via
  `resolveAnalysisRoot(p.analysisRoot)` instead of relying on the
  `moduleDir` seed from `newCrapCmd`'s `os.Getwd()` (design D2):
  `newCrapCmd`'s `RunE` passes the flag value through `crapParams`, and
  `runCrap` narrows with `loader.FindModuleRoot(base)` exactly as today.
  Config (`LoadFromDir`), baseline auto-detect (`resolveBaselinePath`),
  exclude, contract-coverage prebuild, and `crap.Analyze` all already
  consume `p.moduleDir`, so the substitution carries the root
  end-to-end. In `runCrapWithExternalAnalyzer`, pass the resolved root
  to `initExternalSession` in place of `os.Getwd()`.
- [ ] 3.2 Wire `--gate-on-change` to the root (design D6): add `Dir
  string` to `diff.GitDiffer` (`internal/diff/git.go`, empty = process
  working directory; set `cmd.Dir` when non-empty; `Differ` interface
  unchanged) and construct `&diff.GitDiffer{Dir: p.moduleDir}` in
  `runCrap` only when `--analysis-root` was explicitly set — the
  differ's `Dir` stays empty when the flag is omitted (today's exact
  behavior). Add an `internal/diff` test asserting the diff runs in
  `Dir` (temp git repo fixture), update the existing `GitDiffer` tests
  for the field's default no-Dir behavior, and add a test asserting a
  non-git `Dir` propagates git's failure (not an empty diff) so the gate
  fails actionably naming the root (AR-FR-002).
- [ ] 3.3 Add `cmd/gaze` crap integration tests (design D8): hermetic
  two-module test — `t.Chdir` scratch dir, root module in `t.TempDir()`
  with a known function and a pre-generated `--coverprofile` (avoids a
  nested `go test`), assert the root module's functions are reported
  with root-relative paths and the invocation dir's `.gaze.yaml` is not
  consulted (config at the root is); invalid-root pre-flight error test;
  no-module-root error test — `--analysis-root` at a `go.mod`-free tree
  fails naming the root, distinguishable from a no-packages error
  (AR-FR-002); `--analysis-root` pointing at the cwd-derived module root
  produces output byte-identical to the flag omitted (acceptance
  criterion 1 as an executable contract).

## 4. Command integration: gaze quality

- [ ] 4.1 In `runQuality`, resolve the base dir via
  `resolveAnalysisRoot` (replacing the `os.Getwd()` seed) and thread it
  through `loader.ResolvePackagePaths`, `loader.ExcludePackages`,
  `setupQualityDeps` (`LoadModule`), `runQualityPerPackage` (new
  `moduleDir` parameter: `analysis.Options{Dir: ...}`,
  `autoDetectMainPkg`, `loadTestPackage`, and `qualOpts.ModuleDir =
  moduleDir` per design D4). In `runQualityWithExternalAnalyzer`, pass
  the resolved root to `initExternalSession` and `FetchTestMappings` in
  place of `os.Getwd()`.
- [ ] 4.2 Extend `loadConfig` with a search-dir parameter
  (`loadConfig(path, searchDir, contractualThresh, incidentalThresh
  int)`, design D4): empty path searches from `searchDir` (→
  `FindModuleRoot(searchDir)` → `.gaze.yaml`); `loadQualityConfig`
  passes the analysis root; `runDocscan`/`runAnalyze` call sites pass
  their existing cwd-derived dir so their behavior is verbatim-unchanged
  (design D5 boundary). Update `loadConfig` unit tests for the
  search-dir branches.
- [ ] 4.3 Add `cmd/gaze` quality integration tests (design D8): root
  module with one tested function analyzed from a scratch cwd via a
  pre-generated coverprofile (or `testing.Short()`-guarded real run),
  asserting root-relative target paths, root `.gaze.yaml` discovery
  (threshold applied), and the flag-omitted equivalence; external-path
  test using the fake analyzer asserting `root_path` equals the root
  (`--echo-init-params`, design D8).

## 5. Command integration: gaze report

- [ ] 5.1 In `resolveReportModuleDir` (`cmd/gaze/main.go`), read the
  base dir via `resolveAnalysisRoot(p.analysisRoot)` instead of
  `os.Getwd()` (design D2): the external branch
  (`--analyzer`/`--language`) returns the resolved root verbatim (no Go
  module requirement, per report-language-dispatch), and the Go-native
  branch narrows with `loader.FindModuleRoot(base)`. Update the GoDoc
  comment to state the analysis-root rule. The resolved dir already
  flows through `RunnerOptions.ModuleDir`, `printIgnoredPromptNotice`,
  and `reportMetadata`/`buildReportMetadata` (`ReadModulePath`, CI-env
  branch) — no further report changes.
- [ ] 5.2 Add `cmd/gaze` report integration tests (design D8):
  `--format=markdown` run from a scratch cwd with the root module passed
  via `--analysis-root`, asserting the rendered report names the root
  module's functions with root-relative paths (acceptance criterion 3)
  and the header metadata's module path comes from the root's `go.mod`;
  invalid-root pre-flight error test; flag-omitted byte-identity;
  `--coverprofile` resolving from the invocation directory while the
  root supplies the source (D1 boundary scenario).

## 6. gaze-reporter agent and scaffold mirrors

- [ ] 6.1 Update `.opencode/agents/gaze-reporter.md` (design D7): new
  "Analysis Root" section (parse `--analysis-root <path>` /
  `--analysis-root=<path>` before mode parsing; validate the directory
  exists and report the error without fabricating a report when it does
  not); Analyzer & Language Detection reads `.gaze.yaml` and markers
  from the root when set; "Run the Report" appends `--analysis-root
  <path>` to every `gaze report` and `gaze quality` invocation; Binary
  Resolution checks `<root>/cmd/gaze/main.go` for build-from-source.
  Mirror the file byte-identically to
  `internal/scaffold/assets/agents/gaze-reporter.md` (File Sync
  Invariants).
- [ ] 6.2 Update `.opencode/commands/gaze.md` usage and examples with
  the optional `--analysis-root <path>` argument (one review-worktree
  example), and mirror byte-identically to
  `internal/scaffold/assets/commands/gaze.md`.
- [ ] 6.3 Run `internal/scaffold` tests: `TestEmbeddedAssetsMatchSource`
  green with both mirrors; update any scaffold content assertions
  pinning agent/command text (e.g. re-scaffold e2e expectations) for the
  new sections.

## 7. Documentation

- [ ] 7.1 [P] Add the `--analysis-root` row and an "Analysis root"
  section to `docs/reference/cli/report.md`,
  `docs/reference/cli/crap.md`, and `docs/reference/cli/quality.md`: the
  as-if-cwd semantic, the discovered-vs- explicit path-resolution split
  (D1), the review-worktree use case, and the command-scope boundary
  (analyze/docscan/self-check excluded, D5).
- [ ] 7.2 [P] Review `README.md` and `docs/guides/ci-integration.md` for
  accuracy against the new flag; adjust only where inaccurate (house
  style), and file the Website Documentation Gate issue in
  `unbound-force/website` for the new user-facing CLI flag and agent
  argument (new command/flag ⇒ website issue required).

## 8. Verification

- [ ] 8.1 [P] `openspec validate analysis-root-argument` passes with no
  issues other than the expected advisories: the `originating_issue`
  metadata key (required by /uf.finale for PR-body issue threading;
  unrecognized — and ignored — by openspec) and the >500-character
  requirement-text notices for AR-FR-001, AR-FR-002, AR-FR-006, and
  AR-FR-007 (house precedent: merged change crap-coverage-join-collision
  carries the same class of notice).
- [ ] 8.2 [P] CI parity per the CI Parity Gate (derive exact commands
  from `.github/workflows/test.yml` and
  `.github/workflows/mega-linter.yml`): at minimum `go build ./...`, `go
  test -race -count=1 -short ./...`, `go test -race -count=1 -run
  'TestRunSelfCheck' -timeout 30m ./cmd/gaze/...`, and `golangci-lint
  run` all pass.
- [ ] 8.3 [P] Dogfood equivalence check on the Gaze repo itself: `gaze
  crap --analysis-root . ./... --coverprofile <profile>` output is
  byte-identical to `gaze crap ./... --coverprofile <profile>` (same
  profile), and a scratch-cwd run with `--analysis-root $PWD` reproduces
  it — the acceptance-criteria equivalence exercised on the real module.
- [ ] 8.4 Constitution alignment re-verified against the implemented
  code (proposal assessments hold): the flag is enforced pre-flight at
  the analysis entry point with actionable diagnostics (Minimal
  Assumptions); worktree-head runs produce the analysis a checkout run
  would, pinned by the byte-identity tests (Accuracy); reports keep
  naming specific test/target/unasserted-change with root-relative paths
  (Actionable Output); every touched seam stays injectable and hermetic
  (Testability).
