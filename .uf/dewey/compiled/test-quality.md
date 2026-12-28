---
topic: test-quality
tier: draft
compiled_at: 2026-12-28T07:41:12Z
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
  - aireport-escapers-20261102T220031-jay-flowers
  - aireport-escapers-20261102T220039-jay-flowers
  - assertion-depth-20261115T060227-jay-flowers
  - config-merge-20261029T173011-jay-flowers
  - deterministic-rendering-20261102T210202-jay-flowers
  - gaze-20261207T061520-jay-flowers
  - go-testing-20261029T173029-jay-flowers
  - go-testing-20261101T172829-jay-flowers
  - json-compat-20261214T183257-jay-flowers
  - recursion-prevention-20261110T012854-jay-flowers
  - review-hallucination-gotcha-20260928T223215-jay-flowers
  - review-insight-20261125T032802-jay-flowers
  - review-tooling-20261109T231636-jay-flowers
  - subprocess-recursion-20261109T231635-jay-flowers
  - test-architecture-20261214T160015-jay-flowers
  - test-coverage-20261102T220034-jay-flowers
  - test-duplication-avoidance-20260817T190646-jay-flowers
  - test-fixtures-20261102T005359-jay-flowers
  - test-infrastructure-20261101T172014-jay-flowers
  - test-infrastructure-20261102T194026-jay-flowers
  - test-quality-20261102T210206-jay-flowers
  - test-quality-20261102T210208-jay-flowers
  - test-quality-20261102T210214-jay-flowers
  - test-quality-20261102T211734-jay-flowers
  - test-quality-20261102T213919-jay-flowers
  - test-quality-20261102T213930-jay-flowers
  - test-quality-20261102T220036-jay-flowers
  - test-quality-20261102T220041-jay-flowers
  - test-quality-20261102T232644-jay-flowers
  - test-quality-20261110T012853-jay-flowers
  - test-quality-20261115T011212-jay-flowers
  - test-quality-20261115T060215-jay-flowers
  - test-quality-20261115T060229-jay-flowers
  - test-quality-20261115T064816-jay-flowers
  - test-quality-20261116T183731-jay-flowers
  - test-quality-20261116T193512-jay-flowers
  - test-quality-20261116T193514-jay-flowers
  - test-quality-20261123T210832-jay-flowers
  - test-quality-20261124T211807-jay-flowers
  - test-quality-20261125T032754-jay-flowers
  - test-quality-20261201T081948-jay-flowers
  - test-quality-20261201T090640-jay-flowers
  - test-quality-20261201T130313-jay-flowers
  - test-quality-20261201T162255-jay-flowers
  - test-quality-20261201T162258-jay-flowers
  - test-quality-20261207T045202-jay-flowers
  - test-quality-20261207T061515-jay-flowers
  - test-quality-20261214T071307-jay-flowers
  - test-quality-20261214T071308-jay-flowers
---

# test-quality

## Test the contract, not just the copy

Byte-identity mirror tests such as `TestEmbeddedAssetsMatchSource` verify that the `.opencode/` scaffold sources and their embedded copies in `internal/scaffold/assets/` stay synchronized; a contract violation present in both copies still passes CI. [test-quality-20261029T173027-jay-flowers]
When a delta spec requires prompt frontmatter to omit a model pin, set a particular temperature, or include a permission deny block, parse the source file and assert those requirements directly; the mirror test then extends that guarantee to the embedded copy. [test-quality-20261029T173027-jay-flowers]

Add a fast shell diff before the full suite for early mirror-drift feedback, and keep the in-suite test as the authoritative gate. [test-infrastructure-20261101T172014-jay-flowers]
Enumerate the expected file pairs and fail on missing counterparts: recursive-looking Bash globs can miss root-level files when `globstar` is off, and existence-guarded diffs can silently skip an unpaired asset. [test-infrastructure-20261101T172014-jay-flowers]
Validate the fast check with intentional drift and require a timely failure that names the pair and tells the contributor how to resync it. [test-infrastructure-20261101T172014-jay-flowers]

An exclusion guard that scans for a hard-coded prompt sentence can silently stop checking anything when the prompt is reworded. [test-quality-20261102T232644-jay-flowers]
Derive the search marker from the live prompt, or assert as a precondition that the chosen marker still occurs in the source prompt before checking that it is absent from the scaffold. [test-quality-20261102T232644-jay-flowers]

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

When one list is the documented alignment authority for another, make the fields disagree at the same index and assert that the authority wins; agreeing fixtures cannot distinguish alignment from copying the companion entry verbatim. [test-quality-20261214T071307-jay-flowers]
In `alignDegradedDetails`, make `details[i].Package` disagree with `packages[i]` and assert that the repaired detail uses `packages[i]`. [test-quality-20261214T071307-jay-flowers]

When adding an opt-in, fail-closed validation gate, add a test that proves the ungated invocation succeeds with an input the gate would reject. [test-quality-20261031T233510-jay-flowers]
In the gaze init scaffold review, the new plain-init cases all used `v2.4.0`, leaving the opt-out contract protected only by older cases using `dev`, an empty string, or `test`; normalizing those fixtures could silently remove that coverage. [test-quality-20261031T233510-jay-flowers]

When a shell test matrix discards output and checks only exit codes, satisfy every other validation check so exactly one can cause the expected failure. [test-quality-20261201T130313-jay-flowers]
In the workflow-floor matrix, the `second-floor-below-tag` case supplies a Go floor tag containing the required workflow, so ignoring `minAnalyzerWorkflowTag` would make the case pass instead of returning exit status 1. [test-quality-20261201T130313-jay-flowers]

For a skip-on-error stream parser, interleave valid events with junk so the test distinguishes skipping a bad line from stopping at it; all-valid and all-invalid inputs cannot expose the loss of valid events after a bad line. [test-quality-20261102T213919-jay-flowers]
If the contract says discarded lines are counted, surface that count on success as well as failure and assert the exact count in the mixed case, where extraction can succeed despite partial degradation. [test-quality-20261102T211734-jay-flowers]
Keep the mixed case in a unit test that runs in short mode when the subprocess replay is skipped there. [test-quality-20261102T213919-jay-flowers]

A rewrite notice, a successful exit, or an entity name that appears regardless of the match does not prove a baseline matched. [assertion-depth-20261115T060227-jay-flowers, test-quality-20261115T064816-jay-flowers]
For an end-to-end path rewrite, check the expected entity and the absence of the zero-match warning, or assert match-specific output such as a comparison section or a JSON unchanged count. [assertion-depth-20261115T060227-jay-flowers, test-quality-20261115T064816-jay-flowers]

## Cover every branch of a shared guard

When extending a guarded loop to a new mode, turn each disjunct in the spec into a separate test case for that mode. [test-quality-20261102T001753-jay-flowers, test-quality-20261102T001757-jay-flowers]
For `x == nil || x.Kind != SequenceNode`, a missing key short-circuits the kind check; a present key with a null or mapping value exercises the non-sequence branch. [test-quality-20261102T001757-jay-flowers]
In the `syncReviewMatrix` extension, the useful coverage went beyond adding triage to `assertMatrixSwapped`: skip-path cases checked for byte-identical file content and a warning naming the key. [test-quality-20261102T001753-jay-flowers, test-quality-20261102T001757-jay-flowers]
Byte identity also shows that any in-memory `yaml.Node` mutations from earlier loop iterations were not persisted. [test-quality-20261102T001753-jay-flowers]
Stage the repository’s own config in a separate no-op test and assert that sync registers nothing and emits no warnings; this protects the repository config without enumerating modes. [test-quality-20261102T001753-jay-flowers]

When merging into another tool’s YAML, round-trip a `yaml.Node` to preserve comments and unknown fields, match the existing indentation, and write only when the encoded bytes differ. [config-merge-20261029T173011-jay-flowers]
Handle each config file independently, warn and skip malformed input without failing the host operation, and skip the entire affected file if a required key is missing rather than persisting a partial registration. [config-merge-20261029T173011-jay-flowers]
Pair the byte comparison on an idempotent second run with a read-only target where permissions are enforced: an attempted write would surface as a warning, and a deferred permission restore lets temp-directory cleanup proceed. [go-testing-20261029T173029-jay-flowers]
Stage a read-only config that actually needs registration in a separate case to verify that a write failure warns and reports nothing registered. [go-testing-20261029T173029-jay-flowers]

When a guard’s comment explains a subtle distinction, test the allowed counterexample as well as the rejected case: for `escapesBase`, a directory named `..foo` distinguishes the separator-suffixed parent check from an overbroad prefix check. [test-quality-20261115T060229-jay-flowers]
When a trigger is removed, assert that the behavior stops on the old trigger and continues on a surviving one, even if that test belongs to another subsystem. [test-quality-20261116T183731-jay-flowers, test-quality-20261116T193512-jay-flowers]
The scaffold tests pair absence of the `--force` hint on a plain rerun with its presence when an existing CI workflow is skipped, so either an overbroad trigger or deletion of the hint fails a test. [test-quality-20261116T183731-jay-flowers, test-quality-20261116T193512-jay-flowers]

## Make derived fixtures self-verifying

For a byte-identity test, derive the variant once in a package-level variable and use it for both the staged input and the expected output, as `ufMatrixFixtureNoTriage` and `ufMatrixFixtureTriageNotSequence` do in `internal/scaffold/ufconfig_test.go`. [test-quality-20261102T004650-jay-flowers, test-quality-20261102T004651-jay-flowers]
A byte-exact `strings.Replace` can silently become a no-op after the base fixture is edited, leaving a skip-path test reporting unexpected registration or a missing warning rather than identifying the stale replacement pattern. [test-quality-20261102T005400-jay-flowers]
Use a shared block constant to build both the base fixture and the replacement pattern, or fail at initialization or test setup if the derived fixture still equals the base. [test-quality-20261102T004651-jay-flowers, test-quality-20261102T005400-jay-flowers]
When multiple variants depend on the same search block, give that block one name so an edit to the base fixture has one place to update. [test-fixtures-20261102T005359-jay-flowers]

Use the exact defective state from a field survey when it is available; the duplicate-marker regression fixture keeps the old frontmatter, both observed marker lines, and the stale body rather than approximating the incident. [test-quality-20261116T193514-jay-flowers]
Check whether a staged file affects the outcome it claims to establish: `isGeneratedFile` returns false if opening the path fails, so an ordinary file is unnecessary when the only goal is a non-generated classification. [gaze-20261207T061520-jay-flowers]
Before changing a shared fake, verify reviewer-cited paths against disk and search all consumers for hard-coded counts; adding a row to the fake analyzer broke tests outside the initially reviewed path. [review-hallucination-gotcha-20260928T223215-jay-flowers]

## Test order and value stability separately

A repeated-invocation byte comparison can expose Go map iteration nondeterminism only if the iterated map has at least two keys; a fixture whose tests all resolve to one target leaves that path untested, and a sort tie-breaking test needs a genuine tie. [test-quality-20261201T081948-jay-flowers]
Pair per-index ownership checks that look up the owner by ID with an explicit canonical-order expectation, because correct attribution can hold in any order. [test-quality-20261201T081948-jay-flowers]
Before asserting canonical gap order, fail setup with a fixture-wiring diagnostic if the expected order coincides with either ID-lexicographic or location-lexicographic order, so a fixture edit cannot make the wrong sort pass. [test-quality-20261201T162255-jay-flowers]

Repeat the build in one process to catch map iteration instability cheaply, then compare JSON across fresh analyzer subprocesses through the full protocol to catch order or content that depends on process state. [test-quality-20261201T162258-jay-flowers]
In PR #454, the unit test invokes `BuildQualityFromMappings` 25 times and checks for byte-identical JSON, while the session test compares 5 fresh analyzer sessions against the first and uses a `testing.Short` skip, a `GAZE_COVERAGE_RUN` recursion guard, and `t.TempDir`. [test-quality-20261201T162258-jay-flowers]

Repeated byte identity cannot detect a deterministic score change; pin unchanged scores against hand-derived expectations or goldens captured at the pre-change merge base. [test-quality-20261201T090640-jay-flowers, test-quality-20261201T162255-jay-flowers]
Record the oracle’s provenance in the plan or task so a golden generated from the post-change build cannot bless the regression it is meant to catch. [test-quality-20261201T090640-jay-flowers]

## Test joins against collisions and reversed input

A last-write-wins join on file and start line can assign one function’s coverage to every function on that line, while a basename index can mix results from distinct files that share a basename. [test-quality-20261207T045202-jay-flowers, test-quality-20261207T061515-jay-flowers]
Use all identity data both sides already carry, including the function name, and store the value and entry count per key so a lookup can reject ambiguous keys rather than choosing an arbitrary neighbor. [test-quality-20261207T045202-jay-flowers, test-quality-20261207T061515-jay-flowers]
Try named exact, positional exact, named basename, then positional basename; accept a weaker positional match only when its key has exactly one entry, and return the conservative 0% when no unambiguous match is available. [test-quality-20261207T045202-jay-flowers, test-quality-20261207T061515-jay-flowers]

Run every collision regression table in both the original and fully reversed input order and assert the same expected result per key; a last-write-wins bug can produce the right result in one order by chance. [test-quality-20261207T045202-jay-flowers, test-quality-20261207T061515-jay-flowers]
Run one end-to-end case through mock providers in both emission orders as well, checking that the joined coverage propagates correctly into CRAP scores and fix strategies. [test-quality-20261207T045202-jay-flowers]

## Give formatting helpers independent, exact expectations

Computing a containment expectation with `codeSpan(longName)` can check that the renderer kept the full name, but it cannot detect malformed span bytes when the same helper produces both the output and the expectation. [aireport-escapers-20261102T220031-jay-flowers, aireport-escapers-20261102T220039-jay-flowers, test-quality-20261102T220036-jay-flowers]
Use direct, table-driven exact output for plain content, an internal single backtick, an internal multi-backtick run, a leading backtick, a trailing backtick, and all-backtick content; the CommonMark delimiter is one longer than the longest run, and content beginning or ending with a backtick needs space padding. [aireport-escapers-20261102T220031-jay-flowers, aireport-escapers-20261102T220039-jay-flowers, test-quality-20261102T220041-jay-flowers]
Realistic Go identifiers do not contain backticks, and the pathological golden name with internal single backticks covered delimiter widening at both renderer and CLI layers but did not reach padding or multi-backtick widening. [aireport-escapers-20261102T220039-jay-flowers, test-coverage-20261102T220034-jay-flowers, test-quality-20261102T220036-jay-flowers]
When an otherwise unreachable branch implements a documented byte contract, test the helper directly rather than deleting the branch or churning every shared golden to reach it. [aireport-escapers-20261102T220039-jay-flowers, test-coverage-20261102T220034-jay-flowers, test-quality-20261102T220041-jay-flowers]

Audit each escaper and each replacement pair separately, using exact-output rows rather than token-presence checks; a composite LF, CRLF, and CR case must yield exactly one space per break, catching a dropped pair or CRLF being placed after the lone-break pairs in `strings.NewReplacer`. [deterministic-rendering-20261102T210202-jay-flowers, test-quality-20261102T210208-jay-flowers, test-quality-20261102T210214-jay-flowers]
Pair the unit table with a render-level check that multiline input leaves no interior newline, and trace which stage transforms the input: a callout cut to its first line before escaping does not exercise newline flattening. [test-quality-20261102T210208-jay-flowers, test-quality-20261102T210214-jay-flowers]
On gaze PR #314, the prose and cell tables already pinned flattening, while metadata rendering covered only four of the header escaper’s twelve pairs; the gap was in header coverage, not flattening across the board. [deterministic-rendering-20261102T210202-jay-flowers, test-quality-20261102T210206-jay-flowers, test-quality-20261102T210214-jay-flowers]
When untrusted values flow through a fixed set of escaping sinks, use a byte-exact matrix of sink by input family, then add representative render-level cases to verify that metadata, callouts, cells, and other slots actually reach the intended sinks. [test-quality-20261115T011212-jay-flowers]

## Exercise the CLI scenario that users run

A params-struct threading test bypasses CLI registration and cannot prove inertness with the flag set. [test-quality-20261115T060215-jay-flowers]
For a new flag, verify registration, default, and usage through `Flags().Lookup`, exercise the actual flag in the documented no-op state, and keep the params-struct test for threading. [test-quality-20261115T060215-jay-flowers]

For dispatch regressions, assert the expected path’s error and the absence of the old path’s error rather than accepting any non-nil error. [test-quality-20261125T032754-jay-flowers]
For language-only dispatch, check for “no analyzer found for language” and the requested sentinel language, and reject “finding module root”; run the specified case inside a minimal Go module as well as outside one. [test-quality-20261125T032754-jay-flowers, review-insight-20261125T032802-jay-flowers]
Before mirroring a sibling test, compare its actual setup and assertions with each spec scenario and observable clause, since copying the test also copies its omissions. [review-insight-20261125T032802-jay-flowers]

Use `t.Chdir` on Go 1.24+ rather than manually changing and restoring the working directory: it surfaces failures and disallows parallel use, while ignoring a restore error can poison later tests and the race detector does not track process-wide working-directory changes. [go-testing-20261101T172829-jay-flowers]

## Test subprocess boundaries without real dependencies

Enforce recursion prevention at the one subprocess spawn point, not in every test or entry point: have `generateCoverProfile` return `ErrNestedCoverageRun` when `GAZE_COVERAGE_RUN` is already set, with per-test skips retained only to keep nested runs cheap. [recursion-prevention-20261110T012854-jay-flowers, subprocess-recursion-20261109T231635-jay-flowers]
For hermetic tests of both directions, clear `PATH`: the marked invocation must return the guard sentinel, and the unmarked invocation must reach a distinguishable executable lookup failure without running the real toolchain. [test-quality-20261110T012853-jay-flowers]

For an AI-dependent report pipeline, use a fake CLI that validates argument order and values, agent frontmatter, and file mode, with invocation-contract failures distinguishable from simulated adapter failures. [test-infrastructure-20261102T194026-jay-flowers]
Replay recorded event streams, including incident shapes, and capture argv and the agent prompt so a sentinel from the interactive prompt can prove it did not leak into report mode, all without a real model or network. [test-infrastructure-20261102T194026-jay-flowers]
Have the CLI reuse the renderer’s golden fixtures, and guard the fixture manifest against disk and consuming cases, fixture-only structs against production types, and published examples and rubric tables against rendered output and code. [test-infrastructure-20261102T194026-jay-flowers]

## Pin compatibility and delegation at the boundary

For additive `omitempty` JSON fields, marshal the production type and a pre-change mirror struct on a healthy fixture and require byte identity. [json-compat-20261214T183257-jay-flowers]
Assert the new key is absent on healthy output and present on degraded output, and validate JSON marshaled from real production structs against the embedded schema so hand-built fixtures cannot hide a tag typo. [json-compat-20261214T183257-jay-flowers]
Make presence and omission fatal fixture preconditions *before* schema validation: check the marshaled variants for the key under test, as with `gap_targets` and `ssa_all_degraded`, so a mistyped tag or mistaken omission cannot leave a schema check passing without exercising the field. [test-quality-20261201T162255-jay-flowers, test-quality-20261214T071308-jay-flowers]

At a reusable-workflow boundary, assert every forwarded `with:` input as well as the `secrets:` mappings; a dropped input or mistyped expression can fall back to an empty value or a default and escape notice until a dispatch-only workflow runs. [test-quality-20261123T210832-jay-flowers]
Use table-driven exact-line checks for static forwarding, but derive shared values from their live source: for release `ci_checks`, read the upstream job names and Go-version matrix so changing the producer without updating the consumer fails the test. [test-quality-20261123T210832-jay-flowers, test-architecture-20261214T160015-jay-flowers]
Exclude the derived key from the static expectation map and fail extraction with a diagnostic naming the workflow file and missing field rather than silently accepting an incomplete result. [test-architecture-20261214T160015-jay-flowers]

For an embedded workflow script, map every required observable output to its own assertion: testing the verdict does not test a required log listing. [test-quality-20261124T211807-jay-flowers]
Pin the emitting line in the `run:` block or assert the captured stdout in the execution harness; capturing stdout for diagnostics alone does not guard its contents. [test-quality-20261124T211807-jay-flowers]

## Verify coverage claims before adding tests

Map the required scenarios to existing tests first and extend those tests when they already exercise the scenario, rather than adding a second test for the same behavior. [test-duplication-avoidance-20260817T190646-jay-flowers]
Audit both recorded fixtures and synthetic cases before declaring a behavior untested: the stream files lacked CRLF framing, but an in-memory exact-match case already covered it, leaving interleaved junk as the actual gap. [test-quality-20261102T213919-jay-flowers, test-quality-20261102T213930-jay-flowers]
Verify reviewer-cited files directly and corroborate negative search results before relying on them; in one review environment, repo-wide literal searches missed matches in a large test file that an alternation search recovered. [review-hallucination-gotcha-20260928T223215-jay-flowers, review-tooling-20261109T231636-jay-flowers]
