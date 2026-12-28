---
topic: test-conventions
tier: draft
compiled_at: 2026-12-28T07:40:04Z
compiled_by: dewey-distill-auto
synthesis_model: gpt-6.2-sol
sources:
  - test-conventions-20261110T020111-jay-flowers
  - test-conventions-20261110T020114-jay-flowers
  - test-conventions-20261110T020116-jay-flowers
  - test-conventions-20261110T020118-jay-flowers
  - aireport-20261102T211727-jay-flowers
  - assertion-depth-20261110T000922-jay-flowers
  - assertion-depth-20261110T000924-jay-flowers
  - assertion-depth-20261110T000927-jay-flowers
  - assertion-depth-20261207T233232-jay-flowers
  - branch-coverage-20261101T174915-jay-flowers
  - ci-patterns-20261101T172016-jay-flowers
  - coverage-generation-20261110T020106-jay-flowers
  - coverage-strategy-20261123T205557-jay-flowers
  - go-conventions-20261030T201224-jay-flowers
  - recursion-guard-20261109T231637-jay-flowers
  - recursion-guard-20261109T231640-jay-flowers
  - recursion-guards-20261110T012844-jay-flowers
  - recursion-prevention-20261110T012848-jay-flowers
  - regression-protection-20261115T064812-jay-flowers
  - regression-protection-20261208T011451-jay-flowers
  - resilience-20261110T012833-jay-flowers
  - spec-contract-fidelity-20261102T211717-jay-flowers
  - spec-review-20261031T151108-jay-flowers
  - subprocess-recursion-20261109T231634-jay-flowers
  - subprocess-testing-20261109T231643-jay-flowers
  - test-architecture-20261102T232638-jay-flowers
  - test-architecture-20261110T020109-jay-flowers
  - test-boundaries-20261102T222249-jay-flowers
  - test-coverage-20261101T001218-jay-flowers
  - test-coverage-20261102T222234-jay-flowers
  - test-coverage-20261102T222236-jay-flowers
  - test-coverage-20261102T222251-jay-flowers
  - test-design-20261115T060222-jay-flowers
  - test-infrastructure-20261102T232646-jay-flowers
  - test-isolation-20261110T012850-jay-flowers
  - test-quality-20261102T213913-jay-flowers
  - test-quality-20261102T213924-jay-flowers
  - test-quality-20261110T000919-jay-flowers
  - test-quality-20261110T002200-jay-flowers
  - test-quality-20261110T002203-jay-flowers
  - test-quality-20261110T002207-jay-flowers
  - test-quality-20261110T012842-jay-flowers
  - test-quality-20261110T012846-jay-flowers
  - test-quality-20261110T012851-jay-flowers
  - test-quality-20261116T175709-jay-flowers
  - test-quality-20261126T221423-jay-flowers
  - test-quality-20261126T230723-jay-flowers
  - test-quality-20261205T222649-jay-flowers
  - testing-20261110T002157-jay-flowers
  - testing-20261110T012835-jay-flowers
---

# test-conventions

## Pin documented environment-variable names in behavior tests

When an environment-variable name is a documented external contract, use the literal name in tests that verify guard behavior rather than reading it from the production constant [test-conventions-20261110T020111-jay-flowers, test-conventions-20261110T020118-jay-flowers]. The literal makes an accidental rename fail the test; a test that uses the constant follows the rename and can pass even though documented workflows and existing caller guards break [test-conventions-20261110T020111-jay-flowers, test-conventions-20261110T020118-jay-flowers].

In Gaze, `GAZE_COVERAGE_RUN` is documented in `AGENTS.md`, `README.md`, and the `crap`, `report`, and `self-check` CLI reference pages [test-conventions-20261110T020118-jay-flowers]. Keep that name literal in `os.Getenv` and `t.Setenv` calls that verify the contract, even in package `goprovider`, where the unexported `coverageRunEnv` constant is in scope [test-conventions-20261110T020118-jay-flowers]. This follows Constitution IV: test observable behavior rather than implementation details [test-conventions-20261110T020116-jay-flowers, test-conventions-20261110T020118-jay-flowers]. External Go test packages cannot access the unexported constant, and exporting it just for tests would expand the public API beyond the change record’s declared capabilities [test-conventions-20261110T020114-jay-flowers].

`TestBuildGoTestCmd_EnvVar` and `TestBuildGoTestCmd_EnvVarDeduplication` independently pin the literal name in the child environment, so centralizing skip guards later will not eliminate rename detection [coverage-generation-20261110T020106-jay-flowers].

## Extract repeated skip guards at the recorded threshold

Gaze’s `AGENTS.md` prescribes the literal skip idiom used across tests in `cmd/gaze`, `internal/aireport`, and `internal/provider/goprovider` [test-conventions-20261110T020111-jay-flowers, test-conventions-20261110T020116-jay-flowers]. Below the recorded threshold, treat this short guard like an inline `testing.Short()` check: the DRY rule in `default.md` (`CS-004`) does not by itself require extraction [test-conventions-20261110T020116-jay-flowers]. The PR #326 review accepted deferring extraction until a sixth skip-guard site [test-conventions-20261110T020114-jay-flowers, test-conventions-20261110T020116-jay-flowers].

The review counted five skip sites: three in `cmd/gaze/main_test.go` and two in `internal/aireport/runner_steps_test.go` [test-architecture-20261110T020109-jay-flowers]. These skips keep nested runs clean and fast; a missing or mistyped skip does not silently bypass the production guard [test-architecture-20261110T020109-jay-flowers, recursion-guards-20261110T012844-jay-flowers].

At the sixth skip-guard site, centralize the repeated guards by exporting `goprovider.CoverageRunEnv` or extracting a shared skip helper, and update the idiom in `AGENTS.md` and `docs/architecture/contributing.md` in the same change [test-conventions-20261110T020116-jay-flowers]. Keep the literal in the behavior tests that independently verify the documented name [test-conventions-20261110T020111-jay-flowers].

## Enforce the invariant in production

Gaze’s `generateCoverProfile` rejects nested coverage generation with `ErrNestedCoverageRun`, so a missing or mistyped test skip causes a bounded, visible failure at the first nested attempt rather than unbounded recursion [test-conventions-20261110T020114-jay-flowers].

Originally, `buildGoTestCmd` set `GAZE_COVERAGE_RUN=1` on coverage subprocesses, but preventing recursion depended on every self-analyzing test checking the marker [recursion-guard-20261109T231637-jay-flowers, recursion-guard-20261109T231640-jay-flowers, subprocess-recursion-20261109T231634-jay-flowers]. When `TestSC005_AnalysisPerformance` omitted the check, a non-short `go test ./...` left a chain of 23 processes using about 6.9 GB RSS, with ~15k orphaned go-build temp directories [subprocess-recursion-20261109T231634-jay-flowers].

Enforce refusal at the sole subprocess-spawning point, before creating a temporary profile or starting a child, so the invariant also holds for new tests and users invoking Gaze from their own tests [recursion-guards-20261110T012844-jay-flowers, recursion-prevention-20261110T012848-jay-flowers, resilience-20261110T012833-jay-flowers]. Refuse on any non-empty marker value, not just the value production normally sets, and wrap the sentinel with `%w` at the `Coverage` boundary so callers can still use `errors.Is` [resilience-20261110T012833-jay-flowers].

## Test both directions of an environment guard in the fast suite

A refusal test alone cannot catch an unconditional refusal, and short-mode skips can leave the pass-through direction covered only by slow integration or end-to-end tests [test-quality-20261110T002203-jay-flowers, test-quality-20261110T002207-jay-flowers].

In Gaze PR #326, only the 30-minute end-to-end self-check exercised pass-through before the fast unit test was added [testing-20261110T002157-jay-flowers].

- In `TestGenerateCoverProfile_NestedRunRefused`, set the documented marker, clear `PATH`, assert the sentinel by error identity, and assert that `TMPDIR` remains empty [subprocess-testing-20261109T231643-jay-flowers, test-quality-20261110T012846-jay-flowers]. Clearing `PATH` makes a regression reach an immediate `exec.LookPath` failure instead of launching a child, so error identity distinguishes refusal from attempted command lookup without mocks, process inspection, or timing assertions [test-quality-20261110T012846-jay-flowers].
- For the pass-through case, use `t.Setenv("GAZE_COVERAGE_RUN", "")` rather than trusting the inherited environment: empty and unset behave identically for the non-empty check, and an end-to-end self-check can run the same test binary with the marker already set [test-isolation-20261110T012850-jay-flowers, test-quality-20261110T002200-jay-flowers, test-quality-20261110T002203-jay-flowers, test-quality-20261110T002207-jay-flowers, test-quality-20261110T012842-jay-flowers, test-quality-20261110T012851-jay-flowers]. Clear `PATH` here too and require a non-nil error that does not match the sentinel; this exercises fall-through without running Go, and `recoverPartialProfile` removes the empty temporary profile on that path [test-quality-20261110T002200-jay-flowers, test-quality-20261110T012846-jay-flowers].

For the empty-directory assertion, take the first `t.TempDir()` result before setting `TMPDIR` to it: Go creates the per-test root under the `TMPDIR` in effect at the first call, and subsequent calls return numbered sibling directories under that same root, not children of the pinned directory [testing-20261110T012835-jay-flowers]. In Gaze’s refusal test, the later `t.TempDir()` used for `moduleDir` therefore cannot pollute the pinned directory, while default-directory calls such as `os.CreateTemp` or `os.MkdirTemp` with an empty directory argument would use it [testing-20261110T012835-jay-flowers]. An empty result from `os.ReadDir(tmp)` verifies that the guard fired before `createTempProfile` ran [testing-20261110T012835-jay-flowers].

## Match assertion depth to the contract

When a test varies one condition on an existing path, compare its assertion block with its sibling’s, not just its fixture and invocation; if the spec promises parity, the sibling’s assertions are the starting point for what parity means [assertion-depth-20261110T000924-jay-flowers, assertion-depth-20261110T000927-jay-flowers]. For a pre-generated profile passed to `Coverage`, follow `TestGoLineCoverageProvider_PreGeneratedProfile` and `TestCoverage_ShortWithCoverProfile`: assert no error, require a non-empty result slice, then verify every result has a non-empty `File` and a `Percentage` in `[0, 100]` [assertion-depth-20261110T000922-jay-flowers, assertion-depth-20261110T000924-jay-flowers, assertion-depth-20261110T000927-jay-flowers, test-quality-20261110T000919-jay-flowers]. Stopping at success and non-empty results under-verifies the pre-generated-profile fallback; it is the gap flagged in `TestCoverage_NestedRunUsesPreGeneratedProfile` in PR #326 under `go.md` TC-009 and `default.md` TC-003 [assertion-depth-20261110T000927-jay-flowers, test-quality-20261110T000919-jay-flowers]. A deterministic single-block fixture for `Formula` can go further: assert exactly one result, `FuncName` equal to `"Formula"`, and `Percentage` equal to `100.0` [assertion-depth-20261110T000922-jay-flowers].

Assert every observable outcome the scenario names, rather than a representative subset [assertion-depth-20261207T233232-jay-flowers]. In Gaze PR #479, the exclusion scenario named `TotalFunctions`, `CRAPload`, and `GazeCRAPload`; the test omitted `GazeCRAPload`, which was the metric that regressed in dogfood CI, so stub contract coverage to make it computable and assert its value [assertion-depth-20261207T233232-jay-flowers].

For a table-driven detection test, give each disjunct its own row that matches only that disjunct, so deleting either condition fails a test [test-quality-20261205T222649-jay-flowers]. In Gaze’s `TestDetectNodeRunner` in `internal/scaffold/ci_test.go`, `bun --bun run check` matches the `bun --bun` branch without containing `bun test`, and `Bun Test` falls through to the default runner, pinning case sensitivity [test-quality-20261205T222649-jay-flowers]. For the `SC-FR-001` literal-data contract, explain in the test comment that metacharacter rows pin the return value for `scripts.test`, not the non-execution guarantee; that guarantee is structural because detection uses `json.Unmarshal` and `strings.Contains` and makes no exec call [test-quality-20261205T222649-jay-flowers].

## Verify every named scenario and application point

During spec review, map each GIVEN/WHEN/THEN scenario to the task that verifies it, not merely the task that implements it [spec-review-20261031T151108-jay-flowers]. Pay particular attention to fallback and warning branches, required console output, and conditions that suppress output: the Gaze init-CI scaffold review found implementation tasks but no verification tasks for the `go.mod` directive fallback or the CI next-steps output, despite a claimed testability pass [spec-review-20261031T151108-jay-flowers].

For config-driven behavior, test every named entry point with an input that activates the option; unit tests of the shared function will not fail if a caller stops passing the option through [regression-protection-20261208T011451-jay-flowers]. In Gaze’s analyzer exclusion change, five of seven wiring sites had no test with a non-empty exclude list: `runQuality`, `runQualityStep`, `runQualityWithExternalAnalyzer`, `runExternalReportQuality`, and `runCRAPStep` [regression-protection-20261208T011451-jay-flowers]. Use the spec’s named paths as the test checklist, and interpret a `tasks.md` wiring task ending in `; tests` as a requirement to test the wiring itself [regression-protection-20261208T011451-jay-flowers].

## Assert diagnostics, suppression, and failure ordering

Treat observability verbs such as “counted,” “logged,” “surfaced,” and “warned” as requirements in their own right [spec-contract-fidelity-20261102T211717-jay-flowers]. In Gaze’s spec 040 OpenCode adapter, `parseEvents` used a bare `continue` on unmarshal failure, satisfying “skipped” but not “counted”; neither all-valid streams nor the all-invalid `not_json.txt` fixture caught the missing diagnostic [aireport-20261102T211727-jay-flowers, spec-contract-fidelity-20261102T211717-jay-flowers]. Use a mixed valid-and-invalid stream and assert the exact surfaced count or degradation signal, so a usable answer cannot conceal a degraded stream [aireport-20261102T211727-jay-flowers, spec-contract-fidelity-20261102T211717-jay-flowers]. Include both non-JSON prose and valid JSON of the wrong shape, such as `[1,2]`, to exercise what actually fails unmarshalling into the event type [test-quality-20261102T213924-jay-flowers].

For a warning that requires several conditions to hold together, add one negative subtest per condition, keeping the others satisfied so dropping that condition makes a named test fail [test-design-20261115T060222-jay-flowers]. For gated rendering, supply the required section and a successful step so the case reaches the intended boundary, then assert absence by a stable identifier such as recommendation `Source == "ambiguous_classification"` rather than matching full prose [test-coverage-20261102T222234-jay-flowers, test-coverage-20261102T222236-jay-flowers]. A line marked covered does not protect the outcome if the test never asserts it [test-coverage-20261102T222234-jay-flowers, test-coverage-20261102T222236-jay-flowers].

When flipping an assertion from presence to absence, audit every trigger for the shared behavior and add a positive assertion for each surviving trigger in the same change [test-quality-20261116T175709-jay-flowers]. In Gaze, changing `TestRun_SkipsExisting` to assert no `--force` hint on an `.opencode/`-only rerun removed the only assertion protecting the hint, even though the docs now said it referred only to the CI workflow [test-quality-20261116T175709-jay-flowers]. The surviving trigger was the workflow skip that `appendCIWorkflowResult` appended to `Result.Skipped` and `printSummary` counted as user-owned; pin it with a `--ci` rerun against an existing workflow that asserts `1 file skipped (use --force to overwrite)` [test-quality-20261116T175709-jay-flowers].

For fail-before-output requirements, check the output channel as well as the returned error; Gaze PR #345’s incompatible-baseline tests could have passed even if stdout already contained `Baseline Comparison` or `New Functions` [regression-protection-20261115T064812-jay-flowers]. When an earlier write must complete even if a later write fails, force the later failure and assert both that its error propagates and that the earlier artifacts exist [test-coverage-20261101T001218-jay-flowers]. For example, create `.github` as a regular file to make the CI workflow’s `MkdirAll` fail, then check that the earlier `.opencode/` writes are on disk; success-only tests would miss both swallowed errors and reordered writes [test-coverage-20261101T001218-jay-flowers].

## Verify coverage-gap claims before changing code

Check fixtures and synthetic cases before endorsing a reported gap [test-quality-20261102T213913-jay-flowers, test-quality-20261102T213924-jay-flowers]. In Gaze PR #314, `TestExtractFinalText_Synthetic` already exercised CRLF framing for valid events through the same extraction path, even though no fixture did; the useful addition was a mixed fixture with junk interleaved among valid events, including junk with CRLF endings [test-quality-20261102T213913-jay-flowers, test-quality-20261102T213924-jay-flowers].

Also inspect helper defaults, zero-value payloads, and neighboring exact-count assertions before concluding that a regression would pass [test-boundaries-20261102T222249-jay-flowers, test-coverage-20261102T222251-jay-flowers]. In the Gaze assessment tests, `assessPayload` defaults to all sections when none are supplied, and the exact recommendation count in `TestAssess_FixStrategyTemplates` incidentally protects the all-zero tally case [test-boundaries-20261102T222249-jay-flowers, test-coverage-20261102T222251-jay-flowers]. The nonzero tie was the unpinned boundary: changing `<=` to `<` would escape detection there, and a test that omits the classification section returns too early to catch it [test-boundaries-20261102T222249-jay-flowers, test-coverage-20261102T222251-jay-flowers]. Prefer explicit cases because incidental protection can disappear when a neighboring fixture changes, and verify the guard in the current code before adding it: `total == 0` was already present and was implied at the zero boundary by `ambiguous <= decided` [test-boundaries-20261102T222249-jay-flowers, test-coverage-20261102T222236-jay-flowers, test-coverage-20261102T222251-jay-flowers].

## Specify what coverage can measure and who owns it

A Go `-coverprofile` can approximate which statement-block arms of `if/else`, `switch`, and `select` executed, but it cannot observe the implicit false arm of an `if` without an `else` or evaluation of a short-circuit `&&` or `||` right operand [branch-coverage-20261101T174915-jay-flowers]. Separate acceptance criteria for profile-derived arm coverage from those that require custom instrumentation, specify where instrumented runs happen and how the gate works with reused `--coverprofile` input or `testing.Short()` suites, and set a numeric performance bound instead of calling the impact “acceptable” [branch-coverage-20261101T174915-jay-flowers].

For reusable workflows, the caller repository can guard the workflow name, pins, inputs, secret mappings, and job order; the callee repository owns verification of delegated behavior [coverage-strategy-20261123T205557-jay-flowers]. Record that split by name in the spec, even for a retroactive migration record: in Gaze PR 362, `TestReleaseWorkflow_CallsShip` guards the caller, while rejection of partial signing secrets belongs to `jflowers/ship` [coverage-strategy-20261123T205557-jay-flowers]. Omitting the split from a retroactive spec leaves Constitution IV’s coverage-strategy requirement unmet [coverage-strategy-20261123T205557-jay-flowers].

## Pin workflow assembly guards and gate exits

When YAML or shell contract tests pin a command line, assert how each conditional argument is assembled as well as how it reaches the invocation, applying the same checks to existing and newly added variables [test-quality-20261126T221423-jay-flowers, test-quality-20261126T230723-jay-flowers]. In `TestCIWorkflow_ReusableExternalAnalyzerInputs` for `reusable_gaze_ai_report.yml`, pin `if [ -n "$ANALYZER" ]; then` and `if [ -z "$ANALYZER" ] && [ -n "$COVERPROFILE" ]; then`, not just `ANALYZER_ARG="--analyzer=$ANALYZER"` [test-quality-20261126T230723-jay-flowers]. A dropped guard can pass `--analyzer=` on every Go-mode run and leave correctness dependent on the CLI treating an empty flag as absent [test-quality-20261126T230723-jay-flowers]. In `cmd/gaze/ci_workflow_test.go`, the analyzer, language, and coverprofile guards were pinned, but the pre-existing model and threshold arguments had only consumption checks; seeing `$MODEL_ARG` at the invocation does not verify its guard [test-quality-20261126T221423-jay-flowers]. The adjacent scope was tracked in unbound-force/gaze#421 [test-quality-20261126T221423-jay-flowers].

Likewise, pin `exit 1` alongside each `::error::` message in a gate step, because dropping the exit turns a blocking failure into an annotation on a passing run [test-quality-20261126T230723-jay-flowers].

## Make shared test infrastructure detect drift

Pair slow invariant tests with fast, dependency-free CI checks when reviewers will not run the slow suite [ci-patterns-20261101T172016-jay-flowers]. For Gaze’s scaffold assets, keep `TestEmbeddedAssetsMatchSource` as defense in depth and run a checkout-and-shell-diff job before review; derive its manifest from the same source of truth as the test enumeration or explicitly mirror it, rather than creating a third independently maintained list [ci-patterns-20261101T172016-jay-flowers].

When Go test packages must duplicate a golden path because helpers in `_test.go` are not importable, document each intentional copy and add a guard test that source-scans the canonical declaration [test-architecture-20261102T232638-jay-flowers]. Sweep for every copy: in Gaze PR #314, `TestAireportGoldenDir_MatchesAireport` guarded the `cmd/gaze` copy, but the later copy in `TestExampleReportMatchesGolden` had neither the comment nor the guard [test-architecture-20261102T232638-jay-flowers].

Make fake subprocesses enforce their invocation contract before emitting output [test-infrastructure-20261102T232646-jay-flowers]. Gaze’s `fake_opencode` checks that `run` comes first, that `--agent gaze-headless` and `--format json` are exact, and that the generated agent file has frontmatter, `mode: primary`, deny-all permissions, and mode `0600`; it exits with status 2 for contract violations and status 1 for simulated CLI failures [test-infrastructure-20261102T232646-jay-flowers]. Keep a default minimal valid event stream for ordinary integration tests, and offer `FAKE_OPENCODE_CAPTURE_ARGS` and `FAKE_OPENCODE_CAPTURE_AGENT` for tests that need explicit assertions on the captured artifacts [test-infrastructure-20261102T232646-jay-flowers].

## Distinguish read-only package data from mutable global state

In Gaze, the no-global-state convention permits documented read-only package-level slices and maps because Go cannot express them as constants; examples include `aireport.validAdapters`, `aireport.sensitiveEnvNameMarkers`, and `taxonomy.ValidTypes` [go-conventions-20261030T201224-jay-flowers]. Flag package state that is mutated at runtime or lacks a read-only contract, not a pseudo-constant merely because it is declared with `var` [go-conventions-20261030T201224-jay-flowers].

## Open Conflicts

- One record calls the guard’s pass-through test `TestGenerateCoverProfile_ProceedsWhenSet` [test-quality-20261110T012842-jay-flowers].
- Other records identify the same empty-marker pass-through test as `TestGenerateCoverProfile_ProceedsWhenUnset` [test-isolation-20261110T012850-jay-flowers, test-quality-20261110T012846-jay-flowers, test-quality-20261110T012851-jay-flowers].
