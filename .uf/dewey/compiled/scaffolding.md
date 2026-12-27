---
topic: scaffolding
tier: draft
compiled_at: 2026-12-27T23:18:56Z
compiled_by: dewey-distill-auto
synthesis_model: gpt-6.2-sol
sources:
  - scaffolding-20261031T151057-jay-flowers
  - scaffolding-20261031T233502-jay-flowers
  - scaffolding-20261031T233506-jay-flowers
  - scaffolding-20261101T001210-jay-flowers
  - scaffolding-20261101T001222-jay-flowers
  - scaffolding-20261101T001224-jay-flowers
  - ci-20261201T074147-jay-flowers
  - ci-asset-drift-20261101T172019-jay-flowers
  - ci-contract-testing-20261124T232751-jay-flowers
  - ci-design-20261101T172009-jay-flowers
  - ci-drift-checks-20261101T172011-jay-flowers
  - ci-lint-hygiene-20261101T183032-jay-flowers
  - ci-scaffolding-20261031T233508-jay-flowers
  - ci-templates-20261126T230721-jay-flowers
  - ci-workflow-20261202T205618-jay-flowers
  - ci-workflow-testing-20261124T201836-jay-flowers
  - drift-detection-20261101T172021-jay-flowers
  - error-handling-20261110T012831-jay-flowers
  - gaze-init-ci-node-scaffolded-workflow-up-20261201T064219-jay-flowers
  - gaze-init-ci-node-scaffolded-workflow-up-20261201T064220-jay-flowers
  - gaze-scaffold-20260802T164541-jay-flowers
  - gaze-scaffold-20261031T225241-jay-flowers
  - init-ci-scaffold-20261031T192135-jay-flowers
  - input-validation-20261102T194011-jay-flowers
  - input-validation-20261102T202240-jay-flowers
  - scaffold-20261029T173013-jay-flowers
  - scaffold-config-20261029T173022-jay-flowers
  - scaffold-testing-20260616T093120-yvonne-devlin
  - test-architecture-20261214T160016-jay-flowers
  - test-quality-20261126T221416-jay-flowers
  - test-quality-20261126T230725-jay-flowers
  - test-quality-20261201T074144-jay-flowers
  - test-quality-20261216T205554-jay-flowers
---

# scaffolding

## Validate every template substitution

When a scaffold generates executable artifacts such as CI workflow YAML, specify the accepted grammar and fallback for every substituted value, and review file-derived inputs as rigorously as CLI flags [scaffolding-20261031T151057-jay-flowers]. Do not pass a `go.mod` directive verbatim into a double-quoted YAML scalar: an embedded `"` can terminate the scalar and silently truncate the value or make the workflow unparseable, while a raw carriage return from a CRLF file can trigger YAML flow folding [scaffolding-20261031T151057-jay-flowers]. A flag placeholder is safe only after explicit validation establishes that its accepted character set is safe in the target context, as `semver.IsValid` does in this example [scaffolding-20261031T151057-jay-flowers].

If you choose a minimal scanner instead of a full parser to avoid depending on unrelated parts of the file being valid, account for legal source syntax such as comments and quoting as well as malformed input [scaffolding-20261101T001210-jay-flowers]. In PR #308, the gaze init scanner normalized trailing whitespace and CRLF but did not strip legal trailing comments, so `go 1.24 // note` triggered the 1.25 fallback and a misleading “no readable `go` directive” warning [scaffolding-20261101T001210-jay-flowers]. When the scanner rejects a value the source format permits, say it is “outside the accepted grammar” rather than calling the directive unreadable [scaffolding-20261101T001210-jay-flowers].

Pair golden files with a variant-independent scan for surviving placeholder tokens, such as `__[A-Z][A-Z0-9_]*__`, rather than checking only the names expected in that variant [test-quality-20261126T221416-jay-flowers, test-quality-20261126T230725-jay-flowers]. Also check which tokens each source template is allowed to use, or reject invalid substitutions during rendering: if a Node template's stray `__GO_VERSION__` is replaced with an empty string, no rendered-output scan can see it, and regenerating the golden can bless the missing value [test-quality-20261126T221416-jay-flowers, test-quality-20261126T230725-jay-flowers].

For generated Markdown, test implicit links as well as explicit markup against the actual renderer: escaping brackets and angle brackets does not stop GFM from autolinking bare `www.` domains, `scheme://` strings, or email addresses [input-validation-20261102T194011-jay-flowers, input-validation-20261102T202240-jay-flowers]. Enumerate those triggers across every channel feeding the same artifact, including metadata, prose, and AI output; ordinary label prefixes and table-cell delimiters can supply the boundary that triggers a link [input-validation-20261102T194011-jay-flowers, input-validation-20261102T202240-jay-flowers]. Use inline code spans where the format permits them; where it does not, test whether a numeric character reference or punctuation escape breaks the source-level trigger without changing the displayed value [input-validation-20261102T202240-jay-flowers]. Add fixtures for a `www.`-prefixed branch and an email-shaped branch to test the no-link guarantee in the GitHub Step Summary, rather than leaving it as a comment [input-validation-20261102T194011-jay-flowers].

## Make guidance work in the destination repository

Use absolute documentation URLs or tool-home references in scaffold output, because paths relative to the tool’s repository do not resolve in the consumer’s checkout [scaffolding-20261031T233502-jay-flowers, scaffolding-20261031T233506-jay-flowers]. Review generated files and console output side by side: the gaze workflow’s provenance header linked to the full GitHub URL, but the same command’s console guidance pointed to `docs/guides/ci-integration.md` [scaffolding-20261031T233502-jay-flowers, scaffolding-20261031T233506-jay-flowers]. When fixing a dangling reference, update both the emitted message and any documentation that quotes it as sample output [scaffolding-20261031T233506-jay-flowers].

Check suggested remedies against every command that can surface a shared error [error-handling-20261110T012831-jay-flowers]. In gaze PR #326, `ErrNestedCoverageRun` recommended `--coverprofile`, which `gaze crap` and `gaze report` support but `gaze self-check` does not [error-handling-20261110T012831-jay-flowers]. Keep shared sentinel messages entry-point-neutral or add command-specific remedies at the CLI layer [error-handling-20261110T012831-jay-flowers].

## Test copied constants against their sources

Keep golden-file tests for rendered output, but add parity tests for constants copied from live configuration: a golden file can preserve the expected bytes while action pins or reusable-workflow defaults drift in their source files [scaffolding-20261101T001222-jay-flowers]. In gaze, compare `defaultGoVersion` with the `go-version` input under `workflow_call` in `reusable_gaze_ai_report.yml`, and check the copied action SHAs against their pins in `test.yml` and `reusable_gaze_ai_report.yml` [scaffolding-20261101T001222-jay-flowers].

Remove redundant values when the downstream tool can derive them, such as letting setup-go read the module's `go.mod` rather than copying a toolchain default just to pass it through [ci-scaffolding-20261031T233508-jay-flowers]. For remaining hand-synced values, parse the live sources, fail if a value cannot be extracted, and record the invariant in the repository's file-sync table [ci-scaffolding-20261031T233508-jay-flowers, test-architecture-20261214T160016-jay-flowers]. Test duplicates whose drift would otherwise go unnoticed: the Go 1.26 bump in gaze PR #492 needed parity coverage for the scaffold fallback, reusable-workflow input default, and install canary pin, but not for `go.mod` versus the CI matrix, where a mismatch already fails at build time [test-architecture-20261214T160016-jay-flowers].

## Report partial writes and make retries repair state

A late write failure can leave earlier artifact groups on disk without a completion summary and with registration steps still pending; skip-if-present behavior makes retries safe but does not tell the operator what already happened [scaffolding-20261101T001224-jay-flowers]. Before propagating a late-stage error, print the accumulated summary or include the created and skipped paths in the error, and sequence registration so it is idempotent and a retry completes any steps that were missed [scaffolding-20261101T001224-jay-flowers].

Keep optional cross-tool registration nonblocking and merge only into existing configuration [scaffold-20261029T173013-jay-flowers]. Gaze init does not create `.uf` files in a project without a `.uf` directory because the consumer's `parseReviewerManifest` enforces `KNOWN_REVIEWERS` and would reject a minimal generated capabilities file [scaffold-20261029T173013-jay-flowers]. Print a notice when the directory is absent, warn and skip malformed files, and let the host operation succeed [scaffold-20261029T173013-jay-flowers]. When checked-in config should already match the merge function's end state, copy it to a temporary directory, run the real sync, and assert zero rewrites and zero warnings, as `TestSyncUFReviewConfig_RepoConfigIsEndState` does [scaffold-config-20261029T173022-jay-flowers].

## Keep embedded assets and active copies in sync

Document which copy is canonical and how updates reach users [gaze-scaffold-20260802T164541-jay-flowers]. For gaze's `gaze-test-generator.md`, edit the canonical copy under `internal/scaffold/assets/agents/` first and copy it to `.opencode/agents/` byte-for-byte; because the prompt is tool-owned, gaze init overwrites differing copies rather than requiring a manual update [gaze-scaffold-20260802T164541-jay-flowers].

Explicitly exclude deliberately unmirrored subtrees from both the installation walk and the mirror manifest [gaze-scaffold-20261031T225241-jay-flowers]. Adding the embedded `ci/` template before adding the exclusion to `scaffold.Run` and `assetPaths()` temporarily made the mirror suite see an extra asset; when working between those changes, compare the failure set with and without the in-progress edit to distinguish known failures from new regressions [init-ci-scaffold-20261031T192135-jay-flowers, gaze-scaffold-20261031T225241-jay-flowers]. When the asset count changes intentionally, update test comments alongside assertions and test names so they describe the same inventory [scaffold-testing-20260616T093120-yvonne-devlin].

A checkout-only CI check can surface byte drift before the full test suite, but derive its file list from the authoritative manifest rather than adding another hardcoded copy or rediscovering files with globs [ci-design-20261101T172009-jay-flowers, ci-drift-checks-20261101T172011-jay-flowers, drift-detection-20261101T172021-jay-flowers]. Without `globstar`, Bash treats `**` like `*`, so a pattern such as `internal/scaffold/assets/**/*.jsonc` misses the top-level `dcp.jsonc`; an existence guard such as `[ -f "$src" ]` can also turn a deleted counterpart into a silent pass [ci-asset-drift-20261101T172019-jay-flowers, ci-design-20261101T172009-jay-flowers, ci-drift-checks-20261101T172011-jay-flowers]. Match the canonical tests' behavior: fail on missing counterparts and content mismatches, deliberately exclude `internal/scaffold/assets/ci/` rather than relying on its extensions, and include the secondary `gaze-reporter.md` sync between the aireport and scaffold assets [ci-asset-drift-20261101T172019-jay-flowers, ci-drift-checks-20261101T172011-jay-flowers, drift-detection-20261101T172021-jay-flowers].

Classify lint scope by ownership: document exclusions for generated, historical, and tool-owned paths, keep user-facing files linted and blocking for new violations, and establish a baseline after exclusions so remaining findings stay actionable [ci-lint-hygiene-20261101T183032-jay-flowers]. For byte-identical mirrors, lint both sides or neither; auto-fixing just one side breaks the sync invariant [ci-lint-hygiene-20261101T183032-jay-flowers].

## Match generated workflows to repository and runner contracts

Align language detection with the install command: `package.json` identifies a Node project but does not guarantee the `package-lock.json` that `npm ci` requires [ci-templates-20261126T230721-jay-flowers]. Choose the package manager from the lockfile or document the assumption and how to switch in the generated workflow, and avoid floating test dependencies such as a bare `pip install pytest pytest-cov` [ci-templates-20261126T230721-jay-flowers].

`actions/upload-artifact` v4.4.0+ excludes hidden files and directories by default, so a dot-prefixed staging path can produce “No files were found with the provided path” under `if-no-files-found: error` even when staging succeeded [ci-20261201T074147-jay-flowers]. In gaze issue #446, the Node scaffold shipped in v2.7.0 staged coverage under `.gaze-artifact` and failed at upload; staging instead under `$RUNNER_TEMP/gaze-artifact` keeps transient files out of the workspace and gives the shell and workflow a shared location through `$RUNNER_TEMP` and `${{ runner.temp }}` [ci-20261201T074147-jay-flowers, gaze-init-ci-node-scaffolded-workflow-up-20261201T064219-jay-flowers]. Encode the upload rule locally by checking that no template-controlled component below the runner-provided root starts with a dot; checking the absolute path for hidden components can misdiagnose a host-provided temp directory under a hidden parent [ci-20261201T074147-jay-flowers, gaze-init-ci-node-scaffolded-workflow-up-20261201T064220-jay-flowers].

Keep validation and quality gates intact when extending the scaffold [gaze-scaffold-20261031T225241-jay-flowers]. When the CI write path brought `scaffold.Run` to its GazeCRAPload ceiling, gaze extracted `writeCIWorkflow` and `appendCIWorkflowResult` rather than changing the gate [gaze-scaffold-20261031T225241-jay-flowers]. For a local CI-scaffold smoke test, pass `--gaze-version` with a valid tag at or above v2.3.0 or inject a version with linker flags; an ordinary `go build` reports `dev`, which the CI scaffold intentionally rejects [gaze-scaffold-20261031T225241-jay-flowers].

## Test workflow structure and execute shell contracts

Use two complementary test layers: parse YAML to check workflow wiring, then run the embedded scripts to check behavior [ci-contract-testing-20261124T232751-jay-flowers, ci-workflow-testing-20261124T201836-jay-flowers]. Decode only the fields needed, account for scalar and sequence forms of `needs`, and assert exact dependency sets, gates, SHA pins, timeouts, permissions, required log labels, and byte-identity where steps are intentionally duplicated [ci-contract-testing-20261124T232751-jay-flowers]. Check semantic placement in the parsed structure: for example, assert `check-latest` in the setup-go step's `with` map rather than searching the YAML text, because a misplaced key can still appear in a regenerated golden [test-quality-20261216T205554-jay-flowers].

For deterministic classifiers and gates, extract the actual `run:` script, substitute GitHub expressions, fail on any remaining `${{`, and execute it with Bash against synthetic temporary Git repositories [ci-contract-testing-20261124T232751-jay-flowers, ci-workflow-testing-20261124T201836-jay-flowers]. Exercise learnings-only and mixed changes, renames into the target path, symlinks, empty diffs, and push events; inspect `GITHUB_OUTPUT` and logs for verdicts, fail-closed defaults, and file listings, and run the aggregate verdict logic as a separate jq truth table [ci-contract-testing-20261124T232751-jay-flowers]. Skip execution tests when required local tools such as Bash, Git, or jq are unavailable [ci-workflow-testing-20261124T201836-jay-flowers].

To verify shell logic that assembles command-line arguments, put a stub executable first on `PATH`, capture its arguments, and clear the capture before each case so failure to invoke the command is visible [ci-workflow-20261202T205618-jay-flowers]. Assert that every expected step environment mapping exists before setting its test value, so renaming a variable cannot silently bypass the test [ci-workflow-20261202T205618-jay-flowers]. In gaze #458, substring checks kept passing despite incorrect `[ -n ... ]` threshold guards; checking the arguments produced by the real script tests the guard rather than its spelling [ci-workflow-20261202T205618-jay-flowers].

For artifact handoffs, render and parse the workflow, extract both the staging command and the upload path, resolve the workflow expression against a temporary directory, and give the shell the matching environment variable [test-quality-20261201T074144-jay-flowers]. Require the resolved upload path to be absolute, run the actual staging command in a synthetic workspace, and assert that the artifact lands exactly where the upload step looks [test-quality-20261201T074144-jay-flowers]. This checks the shell-to-YAML handoff directly instead of letting matching string pins and goldens preserve the same wrong assumption [test-quality-20261201T074144-jay-flowers].
