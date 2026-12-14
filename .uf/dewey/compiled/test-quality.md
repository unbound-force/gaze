---
topic: test-quality
tier: draft
compiled_at: 2026-12-14T07:40:10Z
compiled_by: dewey-distill-auto
synthesis_model: gpt-6.2-sol
sources:
  - test-quality-20261029T173027-jay-flowers
  - test-quality-20261030T201233-jay-flowers
  - test-quality-20261030T201235-jay-flowers
  - test-quality-20261030T220134-jay-flowers
  - test-quality-20261031T233501-jay-flowers
  - test-quality-20261031T233510-jay-flowers
  - test-quality-20261102T001753-jay-flowers
  - test-quality-20261102T001757-jay-flowers
  - test-quality-20261102T004650-jay-flowers
  - test-quality-20261102T004651-jay-flowers
  - test-quality-20261102T005400-jay-flowers
---

# test-quality

## Test the contract, not just the copy

Byte-identity mirror tests such as `TestEmbeddedAssetsMatchSource` verify that the `.opencode/` scaffold sources and their embedded copies in `internal/scaffold/assets/` stay synchronized; a contract violation present in both copies still passes CI. [test-quality-20261029T173027-jay-flowers]
When a delta spec requires prompt frontmatter to omit a model pin, set a particular temperature, or include a permission deny block, parse the source file and assert those requirements directly; the mirror test then extends that guarantee to the embedded copy. [test-quality-20261029T173027-jay-flowers]

## Make redaction regressions prove they exercised the intended path

For a scrub-before-truncation regression, derive the straddle offset from the live constants rather than hardcoding byte counts, and fail setup with `t.Fatalf` unless the secret starts before the cap and extends past it. [test-quality-20261030T201233-jay-flowers]
Assert that the truncation marker appears *before* checking that the secret is absent, so the test cannot pass vacuously when the scrubbed output falls below the cap. [test-quality-20261030T201233-jay-flowers]
Start leaked-prefix scans at the minimum redaction length and document why: shorter prefixes can match unrelated text, such as `te` in `truncated`. [test-quality-20261030T201233-jay-flowers]
In `internal/aireport/subprocess_test.go`, `TestRunSubprocess_RedactsSecretStraddlingTruncationBoundary` uses this pattern to verify that `redactEnvValues` runs before truncation at `maxAdapterStderrBytes`. [test-quality-20261030T201233-jay-flowers]

For integration tests of environment-driven scrubbing, use `t.Setenv` in the parent with a unique `GAZE_TEST_*`-style name and an obviously fake, random-looking value, then have the child echo it. [test-quality-20261030T201235-jay-flowers]
By leaving `cmd.Env` unset, the wrapper lets the child inherit the variable through the real exec path and lets the test exercise the scrubber’s post-`Wait()` read of `os.Environ()` without mocks. [test-quality-20261030T201235-jay-flowers]
Assert both that the redaction marker appears and that surrounding diagnostic text survives, so discarding the entire diagnostic cannot pass the test. [test-quality-20261030T201235-jay-flowers]

When a classifier can fire on either of two independent rules, neutralize the other rule in each test case: use sub-threshold values to test name markers and marker-free names to test the value-length threshold. [test-quality-20261030T220134-jay-flowers]
In `internal/aireport/redact_test.go`, the threshold cases use the marker-free name `CI_RUNNER_ID`, and boundary values come from `redactValueLengthThreshold` and `redactMinReplacementLength` so a constant change does not silently undermine rule isolation. [test-quality-20261030T220134-jay-flowers]

## Use inputs that distinguish competing behaviors

A golden file or table of single-directive inputs can pin parser results without testing when the scan stops. [test-quality-20261031T233501-jay-flowers]
For `parseGoModVersion`, put a malformed `go ` directive before a valid one: stopping at the first directive yields the documented fallback, while continuing returns the later version. [test-quality-20261031T233501-jay-flowers]
For any first-match, last-match, or precedence rule, include an input for which the competing strategies produce different observable results. [test-quality-20261031T233501-jay-flowers]

When adding an opt-in, fail-closed validation gate, add a test that proves the ungated invocation succeeds with an input the gate would reject. [test-quality-20261031T233510-jay-flowers]
In the gaze init scaffold review, the new plain-init cases all used `v2.4.0`, leaving the opt-out contract protected only by older cases using `dev`, an empty string, or `test`; normalizing those fixtures could silently remove that coverage. [test-quality-20261031T233510-jay-flowers]

## Cover every branch of a shared guard

When extending a guarded loop to a new mode, turn each disjunct in the spec into a separate test case for that mode. [test-quality-20261102T001753-jay-flowers, test-quality-20261102T001757-jay-flowers]
For `x == nil || x.Kind != SequenceNode`, a missing key short-circuits the kind check; a present key with a null or mapping value exercises the non-sequence branch. [test-quality-20261102T001757-jay-flowers]
In the `syncReviewMatrix` extension, the useful coverage went beyond adding triage to `assertMatrixSwapped`: skip-path cases checked for byte-identical file content and a warning naming the key. [test-quality-20261102T001753-jay-flowers, test-quality-20261102T001757-jay-flowers]
Byte identity also shows that any in-memory `yaml.Node` mutations from earlier loop iterations were not persisted. [test-quality-20261102T001753-jay-flowers]
Stage the repository’s own config in a separate no-op test and assert that sync registers nothing and emits no warnings; this protects the repository config without enumerating modes. [test-quality-20261102T001753-jay-flowers]

## Make derived fixtures self-verifying

For a byte-identity test, derive the variant once in a package-level variable and use it for both the staged input and the expected output, as `ufMatrixFixtureNoTriage` and `ufMatrixFixtureTriageNotSequence` do in `internal/scaffold/ufconfig_test.go`. [test-quality-20261102T004650-jay-flowers, test-quality-20261102T004651-jay-flowers]
A byte-exact `strings.Replace` can silently become a no-op after the base fixture is edited, leaving a skip-path test reporting unexpected registration or a missing warning rather than identifying the stale replacement pattern. [test-quality-20261102T005400-jay-flowers]
Use a shared block constant to build both the base fixture and the replacement pattern, or fail at initialization or test setup if the derived fixture still equals the base. [test-quality-20261102T004651-jay-flowers, test-quality-20261102T005400-jay-flowers]
