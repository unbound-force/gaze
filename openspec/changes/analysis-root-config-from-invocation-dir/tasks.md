<!--
  [P] marks tasks eligible for parallel execution.
  A task gets [P] when it: (a) touches different files from
  other [P] tasks in the same group, (b) has no dependency on
  prior tasks in the group, and (c) can safely execute without
  ordering constraints. Tasks without [P] run sequentially
  first, then [P] tasks run in parallel. Tasks modifying the
  same file never share a group as [P] pairs.

  Sequencing note (design D7): this change's RENAMED/MODIFIED
  deltas can only sync once `openspec/specs/analysis-root/`
  exists — archive the analysis-root-argument change before
  archiving this one.

  Every task below must leave the build and test suite green;
  derive the exact CI commands from .github/workflows/test.yml
  before the verification group (task 6.1).
-->

## 1. Invocation config-dir core (cmd layer)

- [x] 1.1 Add the invocation-config-dir helper to `cmd/gaze/main.go` (design D2): when `--analysis-root` is set, derive the config dir from the invocation working directory — Go-native paths narrow via `loader.FindModuleRoot` with graceful fallback to the invocation directory itself when no module encloses it; external-analyzer paths use the raw invocation directory; an `os.Getwd` failure returns an error that fails the run before analysis starts. Unit-test all three derivations in `cmd/gaze/analysis_root_test.go`.
- [x] 1.2 Thread the config dir through `runCrap` (design D3): capture the pre-root `moduleDir` seed before the analysis root overwrites it when `analysisRootSet`; derive the config dir via the 1.1 helper; feed it into the exclude load, `resolveBaselinePath` (config-key `baseline.file` lookup and the default `<configDir>/.gaze/baseline.json`), and `loadAndCompare`'s `CompareOptions`; `resolveConfigBaselinePath` resolves a relative `baseline.file` against the config dir while `ReconcileBaselinePaths` stays on `moduleDir` (design D4). Flag-omitted runs keep using `moduleDir` exactly as today.
- [x] 1.3 Thread the config dir through `runQuality`: when the flag is set, `loadQualityConfig` searches from the invocation directory (1.1 helper); when omitted, the `resolveAnalysisRoot` result seeds it unchanged. The external path passes the derived config dir into `initExternalSession`.
- [x] 1.4 Add the config-dir parameter to `initExternalSession` and update all call sites: the flag-surface sites (`runCrap`, `runQuality`, report external) pass the derived config dir; `runDocscan`'s site passes its existing cwd-derived value so docscan behavior is unchanged (prior design D5). The session `RootPath` forwarding is untouched (AR-FR-006).

## 2. Provider and pipeline threading

- [x] 2.1 [P] Add the `ConfigDir string` field to `GoContractCoverageProvider` (`internal/provider/goprovider/contract.go`): zero value preserves the `rootDir` behavior; `buildContractCoverageFuncImpl` reads `.gaze.yaml` from the config dir when set; the `crap.ContractCoverageProvider` interface, `PrebuildContractCoverage`, and mock providers stay untouched. Document the exported field (GoDoc) and add unit tests pinning the zero-value default and the config-dir read.
- [x] 2.2 [P] Add `ConfigDir string` to `RunnerOptions` and thread it through `runProductionPipeline` into `buildCRAPStepOptions`, `runQualityStep`, `runClassifyStep`, and `RunDocscanStep` (`internal/aireport/runner.go`, `internal/aireport/runner_steps.go`): an empty value resolves to `ModuleDir` once in `Run`; the steps load config from the config dir while the exclude-relativization base, `quality.Options.ModuleDir`, and the docscan scan tree stay on `ModuleDir`. `RunDocscanStep`'s signature gains the config dir; update its cmd-layer call site to pass the module dir for now (behavior flips in 3.1).

## 3. Report wiring (cmd layer)

- [x] 3.1 Wire `runReport`: when `analysisRootSet`, compute the config dir (1.1 helper, native-vs-external per the resolved path), set `RunnerOptions.ConfigDir`, and pass the derived config dir to the external path's `initExternalSession` and `RunDocscanStep` call sites. `resolveReportModuleDir` continues to feed every analysis-side seed (packages, coverage, scan tree, session `root_path`).

## 4. Behavior tests

- [x] 4.1 [P] `cmd/gaze/crap_analysis_root_test.go`: invert `TestRunCrap_AnalysisRootConfigDiscoveredAtRoot` and `TestRunCrap_AnalysisRootAutoDetectedBaselineFromRoot` (invocation-dir config/baseline win; root-side values ignored), and add tests for the delta scenarios "Root-only config is not used" (a root `.gaze.yaml` with threshold 3 must not flag a function that the default threshold 15 leaves alone) and "Root-only baseline is not used" (the run behaves as though no baseline exists). Review the ByteIdentity and FullPipelineFromScratchCwd doc comments for the config/baseline exception to the "as-if-cd" equivalence.
- [x] 4.2 [P] `cmd/gaze/quality_analysis_root_test.go`: invert `TestRunQuality_AnalysisRootConfigDiscoveredAtRoot` and `TestRunQuality_AnalysisRootExcludeAppliedFromRoot`; add a scratch-invocation-dir test pinning the delta scenario "Invocation directory outside any module still analyzes the root" (a flag-set quality run proceeds with defaults when the invocation directory is in no module); extend the external path beside `TestRunQuality_AnalysisRootExternalAnalyzerReceivesRootPath` to pin the shared `initExternalSession` seam used by all three commands: the session's analyzer command and exclude list come from the invocation directory's `.gaze.yaml` while `root_path` still receives the root.
- [x] 4.3 [P] `cmd/gaze/report_analysis_root_test.go`: add a test pinning the delta scenario "Report steps read config from the invocation directory" (an invocation-dir exclude list drops a root-module package from the report's CRAP step while the analyzed packages still come from the root); review the FullPipelineFromScratchCwd, ByteIdentity, and CoverProfileFromInvocationDir doc comments for the config/baseline exception.
- [x] 4.4 [P] `cmd/gaze/analysis_root_test.go`: extend the 1.1 helper's unit tests to cover the derivation matrix (native walk-up hit, native scratch fallback, external raw, Getwd failure) and pin that flag-omitted runs never call the helper (`TestRunCrap_AnalysisRootOmittedKeepsCwdSeed` and `TestRunQuality_AnalysisRootOmittedIgnoresLeftoverValue` must pass unmodified).

## 5. Surface text

- [x] 5.1 [P] Update the `--analysis-root` flag help on all three commands (`cmd/gaze/main.go`): move `.gaze.yaml` and auto-detected baseline discovery to the invocation-directory side of the sentence (design D6).
- [x] 5.2 [P] Update `docs/reference/cli/report.md`, `docs/reference/cli/crap.md`, and `docs/reference/cli/quality.md`: flag-table rows and "Analysis root" sections move `.gaze.yaml`/`.gaze/baseline.json` to the exception side of the "(cd X && gaze …)" mental model, keeping the explicit-flag exceptions (AR-FR-005) intact.
- [x] 5.3 [P] Update the `gaze-reporter` agent's "Analysis Root" Detect step (`.opencode/agents/gaze-reporter.md` and its byte-identical mirror `internal/scaffold/assets/agents/gaze-reporter.md`, design D5): `.gaze.yaml` and language markers are read from the working directory — never from the root — with the trust-boundary rationale; build-from-source preference and diagnostics rendering unchanged.

## 6. Verification

- [x] 6.1 Run the CI-parity suite locally, deriving the exact commands from `.github/workflows/test.yml`: build, `go test -race -count=1 -short ./...`, lint. Every pre-existing flag-omitted config/baseline test must pass unmodified (delta scenario "Flag omitted is unchanged").
- [x] 6.2 Verify the scaffold byte-identity test (`TestEmbeddedAssetsMatchSource`) is green after the agent-pair edit in 5.3.
- [x] 6.3 Documentation validation gate: confirm README, AGENTS.md, GoDoc on new exported fields, and the three CLI reference docs reflect the change; no other user-owned docs mention root-side config discovery.
- [x] 6.4 Create the `unbound-force/website` documentation issue for the user-facing `--analysis-root` semantics change (Website Documentation Gate; CLI behavior changed).
- [x] 6.5 Constitution verification: confirm the delivered change matches this change's proposal alignment — org principles I–IV and the four Gaze principles; confirm no quality-gate values (thresholds, ratchets, lint rules) were modified to make anything pass; confirm the delta-spec scenarios in `specs/analysis-root/spec.md` each map to a passing test.
