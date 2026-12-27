---
topic: secret-redaction
tier: draft
compiled_at: 2026-12-27T23:19:43Z
compiled_by: dewey-distill-auto
synthesis_model: gpt-6.2-sol
sources:
  - secret-redaction-20261030T164014-jay-flowers
  - secret-redaction-20261030T201222-jay-flowers
  - secret-redaction-20261030T220123-jay-flowers
  - ci-cd-20261130T012638-jay-flowers
  - ci-cd-20261217T153850-jay-flowers
  - ci-security-20261107T163416-jay-flowers
  - ci-security-20261107T184422-jay-flowers
  - ci-testing-20261130T012636-jay-flowers
  - ci-testing-20261130T022614-jay-flowers
  - gatekeeping-20261030T220131-jay-flowers
  - github-actions-20261101T164345-jay-flowers
  - github-actions-20261202T205615-jay-flowers
  - github-actions-security-20261107T173116-jay-flowers
  - input-validation-20261101T193413-jay-flowers
  - security-20261030T163954-jay-flowers
  - security-20261030T163955-jay-flowers
---

# secret-redaction

## Layered redaction of inherited secrets

Use two layers of defense: tool-side redaction for full inherited environment values and CI masking for separately registered secrets that may be echoed on their own. [secret-redaction-20261030T164014-jay-flowers]

At a single tool-side output choke point, replace sensitive inherited environment variable **values** verbatim before applying any size truncation, so truncation cannot leave an exposed prefix of a secret. [secret-redaction-20261030T164014-jay-flowers] Classify candidates using name markers such as `KEY`, `TOKEN`, `SECRET`, and `CONFIG_CONTENT` plus a length threshold, and use a garble guard to skip values below the minimum length. [secret-redaction-20261030T164014-jay-flowers]

Specify that `os.Environ()` entries are split at the first `=` only, for example with `strings.Cut` or `SplitN(entry, "=", 2)`, and test redaction with a secret that itself contains `=`. [security-20261030T163954-jay-flowers] Splitting on every `=` and taking only the next field silently shortens the match value, so tests with ordinary secrets can pass while JSON configs or values with base64 padding are under-redacted. [security-20261030T163954-jay-flowers]

Full-value matching does not catch a bare `apiKey` echoed from inside a larger strict-JSON secret such as `OPENCODE_CONFIG_CONTENT`, or a value that has been base64-encoded or rewrapped. [secret-redaction-20261030T164014-jay-flowers] To cover the bare key in CI job logs, register it as a second CI secret and reference it in an otherwise unused step environment variable so the platform masks verbatim occurrences in those logs. [secret-redaction-20261030T164014-jay-flowers, secret-redaction-20261030T201222-jay-flowers] Document sub-threshold, sub-minimum-length, and transformed values as residual limitations rather than trying to infer secrets from the shape of the output. [secret-redaction-20261030T164014-jay-flowers]

Gaze applied this pattern in `redact-env-values-from-adapter-stderr` (unbound-force/gaze issue #301), a follow-up to the config-as-single-secret workflow in PR #300. [secret-redaction-20261030T164014-jay-flowers]

## Coverage by output channel

When adding a subprocess scrubber, trace stderr embedded in errors, stderr returned on success, and stdout published as product output; record whether each channel is in scope and why. [security-20261030T163955-jay-flowers] A dependency that echoes a secret can still expose it through an untouched sibling channel. [security-20261030T163955-jay-flowers]

GitHub Actions' automatic secret masking, including the second-secret registration pattern, applies to job logs; it does not protect the rendered file written to `$GITHUB_STEP_SUMMARY`. [secret-redaction-20261030T201222-jay-flowers] Treat stdout that feeds a step summary as a separate, unmasked output channel when documenting redaction coverage. [secret-redaction-20261030T201222-jay-flowers]

In Gaze, `runSubprocess` scrubs both paths that surface child stderr, but child stdout flows unscrubbed into the AI report, which `runTextPath` writes to CLI stdout and appends to `$GITHUB_STEP_SUMMARY`. [secret-redaction-20261030T201222-jay-flowers] The step summary is therefore covered by neither the stderr scrubber nor GitHub's job-log masking. [secret-redaction-20261030T220123-jay-flowers] Gaze deliberately excluded report stdout from verbatim replacement because doing so could corrupt legitimate content: workspace paths and long identifiers routinely exceed the 32-byte threshold. [secret-redaction-20261030T220123-jay-flowers]

Redaction and artifact validation are separate controls: when validating AI-generated report text, inventory every other source rendered into the same artifact and document which inputs are trusted, escaped, or validated. [input-validation-20261101T193413-jay-flowers] In Gaze spec 040, the Markdown header rendered branch names from `GITHUB_HEAD_REF` or `GITHUB_REF_NAME` verbatim, leaving an injection surface even though the model output had a validator. [input-validation-20261101T193413-jay-flowers] Account for model output, environment metadata, filesystem data, configuration, and analysis data so that every part of the published output has a named source and a source-appropriate control. [input-validation-20261101T193413-jay-flowers]

## Recording deliberate exclusions

Record each deliberately unscrubbed channel and the reason for excluding it in the design and the consumer-facing known limitations, so readers do not mistake the exclusion for an oversight or assume the channel is protected. [secret-redaction-20261030T201222-jay-flowers, secret-redaction-20261030T220123-jay-flowers] When a review advisory calls for a change to an unarchived spec artifact, make the edit during review while the artifact is still amendable; minor docs-only fixes are allowed in that phase. [secret-redaction-20261030T220123-jay-flowers] Acknowledging the advisory in the PR body does not substitute for updating the durable record in `openspec/changes/<name>/design.md` and the consumer-facing documentation. [secret-redaction-20261030T220123-jay-flowers]

In Gaze PR #305, the PR body acknowledged the stdout exclusion, but the Non-Goals in `design.md` and the known-limits paragraph in `ci-integration.md` still omitted it at the point the change was about to be archived. [secret-redaction-20261030T220123-jay-flowers]

## Testing redaction and secret retirement

Deliberately fake, secret-shaped redaction fixtures can trigger gitleaks through MegaLinter; use commit-pinned, file/rule/line-scoped `.gitleaksignore` entries for verified false positives. [gatekeeping-20261030T220131-jay-flowers] Treat the suppression as a lint-gate change: explain in the proposal’s Impact section or PR description why the test needs the fake values, and correct any claim that CI configuration is unchanged. [gatekeeping-20261030T220131-jay-flowers] Before approving, verify that each fingerprint points to a provably fake fixture constant, not production code. [gatekeeping-20261030T220131-jay-flowers]

When a CI secret is renamed or deleted, grep the repository for the retired name, distinguish active configuration from immutable specs and archived task records, and extend the forbidden-substring test to every live consumer. [ci-testing-20261130T012636-jay-flowers, ci-testing-20261130T022614-jay-flowers] In Gaze PR #436, the guard looked for `HOMEBREW_TAP_GITHUB_TOKEN` only in `.github/workflows/release.yml`, leaving the removed reference in `.goreleaser.yaml` unguarded; PR CI did not run GoReleaser, and yamllint checked syntax only. [ci-testing-20261130T012636-jay-flowers]

Assess the severity of missing coverage separately from its scope: check whether the retired name can still resolve and what the release history shows before treating reintroduction as a functional regression. [ci-testing-20261130T022614-jay-flowers] In that case, `ship` exported only `HOMEBREW_TAP_TOKEN` to the publish-cask job, so the old template expanded to an empty value, and Gaze v2.6.0 had already shipped an install-canary-verified cask with that inert line present. [ci-testing-20261130T022614-jay-flowers] That made the gap a low-severity hygiene issue rather than a medium-severity release regression risk, without changing the recommendation to extend the guard in gaze#439. [ci-testing-20261130T022614-jay-flowers]

When a secret set changes, sweep the workflow header, README maintainer section, affected `AGENTS.md` CI/CD item, and pinning test’s rationale together. [ci-cd-20261130T012638-jay-flowers] In Gaze PR #436, the `MACOS_*` set shrank from six to five; the README and test comment were updated, but the `AGENTS.md` Release item still said “all six MACOS_* secrets or none.” [ci-cd-20261130T012638-jay-flowers] Prefer count-agnostic wording such as “all of the MACOS_* secrets,” as used in `release.yml`, and grep for stale counts wherever the family is named if an exact count is necessary. [ci-cd-20261130T012638-jay-flowers]

## Keeping CI guards safe and accurate

For a repository text guard that would otherwise match its own source, assemble the forbidden expression from adjacent quoted shell segments: `pattern='gh[-_ ]?h''ud'` produces `gh[-_ ]?hud` in Bash without storing the matching text contiguously in the workflow file. [ci-cd-20261217T153850-jay-flowers] Use `git grep -n -I -i -E` to scan tracked files for case and separator variants, including generated and mirrored assets, and require the guard to pass on its introducing PR to verify the cleanup. [ci-cd-20261217T153850-jay-flowers] Pass PR titles and bodies through the workflow’s `env` context and read them as quoted shell variables such as `"${PR_BODY:-}"`, rather than interpolating event fields directly into `run:`. [ci-cd-20261217T153850-jay-flowers]

Keep raw caller input out of workflow-command annotations: the Gaze validator routes rejected release tags to stderr and emits stdout `::error::` annotations only with values constrained by a strict semver grammar. [github-actions-20261101T164345-jay-flowers] Use validation, not stream routing alone, as the safeguard for workflow-command output such as `::error::`, `::stop-commands::`, and `::add-mask::`; keep annotation fields tightly constrained and single-line. [github-actions-20261101T164345-jay-flowers]

A reusable `workflow_call` input declared as `type: number` without a default resolves to zero when omitted, so a nonempty-string check cannot distinguish omission from an explicit zero. [github-actions-20261202T205615-jay-flowers] When zero is a meaningful threshold, declare `default: -1`, use a shell `case` that skips `-*` and empty values while preserving zero, and test both the YAML default and the executed guard. [github-actions-20261202T205615-jay-flowers] In unbound-force/gaze #458, omitting the three AI-report thresholds set all of them to zero and failed on any nonempty CRAPload despite the documented report-only behavior. [github-actions-20261202T205615-jay-flowers]

## Trust boundaries for reusable workflows

When adding a build-from-source option that runs caller-controlled code alongside a caller secret, compare the new path with what the PR author could already execute, not with the previously installed binary. [ci-security-20261107T163416-jay-flowers, ci-security-20261107T184422-jay-flowers] On plain `pull_request` rather than `pull_request_target`, both the caller and a local reusable workflow invoked with `uses: ./...` resolve from the PR merge ref, so a same-repo PR author can already edit steps that run with the secret in scope; building from that ref grants no new capability in that setup. [ci-security-20261107T163416-jay-flowers, ci-security-20261107T184422-jay-flowers] The relevant control to verify is the fork-PR gate that keeps the secret out of scope for untrusted fork code. [ci-security-20261107T184422-jay-flowers]

A module-path check using `go list -m` is a fail-fast usability check, not repository authentication: any repository can declare the expected module path in `go.mod`. [github-actions-security-20261107T173116-jay-flowers] Keep secrets caller-scoped in this design, and reassess authorization before adding an organization-scoped secret or broader permissions. [github-actions-security-20261107T173116-jay-flowers]
