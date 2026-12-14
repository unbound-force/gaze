---
topic: scaffolding
tier: draft
compiled_at: 2026-12-14T07:38:02Z
compiled_by: dewey-distill-auto
synthesis_model: gpt-6.2-sol
sources:
  - scaffolding-20261031T151057-jay-flowers
  - scaffolding-20261031T233502-jay-flowers
  - scaffolding-20261031T233506-jay-flowers
  - scaffolding-20261101T001210-jay-flowers
  - scaffolding-20261101T001222-jay-flowers
  - scaffolding-20261101T001224-jay-flowers
---

# scaffolding

## Validate every template substitution

When a scaffold generates executable artifacts such as CI workflow YAML, specify the accepted grammar and fallback for every substituted value, and review file-derived inputs as rigorously as CLI flags [scaffolding-20261031T151057-jay-flowers]. Do not pass a `go.mod` directive verbatim into a double-quoted YAML scalar: an embedded `"` can terminate the scalar and silently truncate the value or make the workflow unparseable, while a raw carriage return from a CRLF file can trigger YAML flow folding [scaffolding-20261031T151057-jay-flowers]. A flag placeholder is safe only after explicit validation establishes that its accepted character set is safe in the target context, as `semver.IsValid` does in this example [scaffolding-20261031T151057-jay-flowers].

If you choose a minimal scanner instead of a full parser to avoid depending on unrelated parts of the file being valid, account for legal source syntax such as comments and quoting as well as malformed input [scaffolding-20261101T001210-jay-flowers]. In PR #308, the gaze init scanner normalized trailing whitespace and CRLF but did not strip legal trailing comments, so `go 1.24 // note` triggered the 1.25 fallback and a misleading “no readable `go` directive” warning [scaffolding-20261101T001210-jay-flowers]. When the scanner rejects a value the source format permits, say it is “outside the accepted grammar” rather than calling the directive unreadable [scaffolding-20261101T001210-jay-flowers].

## Make guidance work in the destination repository

Use absolute documentation URLs or tool-home references in scaffold output, because paths relative to the tool’s repository do not resolve in the consumer’s checkout [scaffolding-20261031T233502-jay-flowers, scaffolding-20261031T233506-jay-flowers]. Review generated files and console output side by side: the gaze workflow’s provenance header linked to the full GitHub URL, but the same command’s console guidance pointed to `docs/guides/ci-integration.md` [scaffolding-20261031T233502-jay-flowers, scaffolding-20261031T233506-jay-flowers]. When fixing a dangling reference, update both the emitted message and any documentation that quotes it as sample output [scaffolding-20261031T233506-jay-flowers].

## Test copied constants against their sources

Keep golden-file tests for rendered output, but add parity tests for constants copied from live configuration: a golden file can preserve the expected bytes while action pins or reusable-workflow defaults drift in their source files [scaffolding-20261101T001222-jay-flowers]. In gaze, compare `defaultGoVersion` with the `go-version` input under `workflow_call` in `reusable_gaze_ai_report.yml`, and check the copied action SHAs against their pins in `test.yml` and `reusable_gaze_ai_report.yml` [scaffolding-20261101T001222-jay-flowers].

## Report partial writes and make retries repair state

A late write failure can leave earlier artifact groups on disk without a completion summary and with registration steps still pending; skip-if-present behavior makes retries safe but does not tell the operator what already happened [scaffolding-20261101T001224-jay-flowers]. Before propagating a late-stage error, print the accumulated summary or include the created and skipped paths in the error, and sequence registration so it is idempotent and a retry completes any steps that were missed [scaffolding-20261101T001224-jay-flowers].
