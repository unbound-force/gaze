---
topic: secret-redaction
tier: draft
compiled_at: 2026-12-14T07:38:19Z
compiled_by: dewey-distill-auto
synthesis_model: gpt-6.2-sol
sources:
  - secret-redaction-20261030T164014-jay-flowers
  - secret-redaction-20261030T201222-jay-flowers
  - secret-redaction-20261030T220123-jay-flowers
---

# secret-redaction

## Layered redaction of inherited secrets

Use two layers of defense: tool-side redaction for full inherited environment values and CI masking for separately registered secrets that may be echoed on their own. [secret-redaction-20261030T164014-jay-flowers]

At a single tool-side output choke point, replace sensitive inherited environment variable **values** verbatim before applying any size truncation, so truncation cannot leave an exposed prefix of a secret. [secret-redaction-20261030T164014-jay-flowers] Classify candidates using name markers such as `KEY`, `TOKEN`, `SECRET`, and `CONFIG_CONTENT` plus a length threshold, and use a garble guard to skip values below the minimum length. [secret-redaction-20261030T164014-jay-flowers]

Full-value matching does not catch a bare `apiKey` echoed from inside a larger strict-JSON secret such as `OPENCODE_CONFIG_CONTENT`, or a value that has been base64-encoded or rewrapped. [secret-redaction-20261030T164014-jay-flowers] To cover the bare key in CI job logs, register it as a second CI secret and reference it in an otherwise unused step environment variable so the platform masks verbatim occurrences in those logs. [secret-redaction-20261030T164014-jay-flowers, secret-redaction-20261030T201222-jay-flowers] Document sub-threshold, sub-minimum-length, and transformed values as residual limitations rather than trying to infer secrets from the shape of the output. [secret-redaction-20261030T164014-jay-flowers]

Gaze applied this pattern in `redact-env-values-from-adapter-stderr` (unbound-force/gaze issue #301), a follow-up to the config-as-single-secret workflow in PR #300. [secret-redaction-20261030T164014-jay-flowers]

## Coverage by output channel

GitHub Actions' automatic secret masking, including the second-secret registration pattern, applies to job logs; it does not protect the rendered file written to `$GITHUB_STEP_SUMMARY`. [secret-redaction-20261030T201222-jay-flowers] Treat stdout that feeds a step summary as a separate, unmasked output channel when documenting redaction coverage. [secret-redaction-20261030T201222-jay-flowers]

In Gaze, `runSubprocess` scrubs both paths that surface child stderr, but child stdout flows unscrubbed into the AI report, which `runTextPath` writes to CLI stdout and appends to `$GITHUB_STEP_SUMMARY`. [secret-redaction-20261030T201222-jay-flowers] The step summary is therefore covered by neither the stderr scrubber nor GitHub's job-log masking. [secret-redaction-20261030T220123-jay-flowers] Gaze deliberately excluded report stdout from verbatim replacement because doing so could corrupt legitimate content: workspace paths and long identifiers routinely exceed the 32-byte threshold. [secret-redaction-20261030T220123-jay-flowers]

## Recording deliberate exclusions

Record each deliberately unscrubbed channel and the reason for excluding it in the design and the consumer-facing known limitations, so readers do not mistake the exclusion for an oversight or assume the channel is protected. [secret-redaction-20261030T201222-jay-flowers, secret-redaction-20261030T220123-jay-flowers] When a review advisory calls for a change to an unarchived spec artifact, make the edit during review while the artifact is still amendable; minor docs-only fixes are allowed in that phase. [secret-redaction-20261030T220123-jay-flowers] Acknowledging the advisory in the PR body does not substitute for updating the durable record in `openspec/changes/<name>/design.md` and the consumer-facing documentation. [secret-redaction-20261030T220123-jay-flowers]

In Gaze PR #305, the PR body acknowledged the stdout exclusion, but the Non-Goals in `design.md` and the known-limits paragraph in `ci-integration.md` still omitted it at the point the change was about to be archived. [secret-redaction-20261030T220123-jay-flowers]
