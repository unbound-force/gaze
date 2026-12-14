---
topic: uf-workflow
tier: draft
compiled_at: 2026-12-14T07:40:36Z
compiled_by: dewey-distill-auto
synthesis_model: gpt-6.2-sol
sources:
  - uf-workflow-20261031T185049-jay-flowers
  - uf-workflow-20261031T225235-jay-flowers
  - uf-workflow-20261031T233504-jay-flowers
  - uf-workflow-20261101T001220-jay-flowers
---

# uf-workflow

## Resume review gates by adopting matching artifacts

Before dispatching a review council for an unchecked OpenSpec gate, look in `.uf/artifacts/dispatch/` for a consolidated artifact whose `input_context.head_sha` exactly matches the current `HEAD` and whose verdict is `APPROVE` or `APPROVE WITH ADVISORIES` [uf-workflow-20261031T225235-jay-flowers]. If one exists, read it and check off the gate instead of dispatching the council again [uf-workflow-20261031T225235-jay-flowers]. The exact SHA match ties the approval to the committed bytes the council reviewed; a new commit before the PR invalidates that match and requires a fresh review [uf-workflow-20261031T225235-jay-flowers].

On `opsx/init-ci-scaffold`, adopting artifact `ecba6bf6-8491-4cc4-a33b-340efc9f3ddc` completed the gate without another dispatch: it recorded `APPROVE WITH ADVISORIES` at `71d1065`, with 8/8 runs and 0 HIGH or CRITICAL findings [uf-workflow-20261031T225235-jay-flowers].

## Diagnose spec-review resume false negatives

In gaze’s vendored uf `v0.21.0`, `uf_unleash_detect_resume` can report `spec_review:false` despite an approving artifact at the current `HEAD` when an unstaged `tasks.md` checkbox edit trips the specs-mode freshness check [uf-workflow-20261031T185049-jay-flowers]. An instrumented reproduction on 2026-10-31 showed that `defaultGitExec` in `lib/uf-workflow-types.ts` trims the output of `git status --porcelain`, turning a leading ` M path` into `M path`; `porcelainEntryPath` still applies `line.slice(3)`, cutting off the first character of the path [uf-workflow-20261031T185049-jay-flowers]. The corrupted path no longer matches the `tasks.md` exclusion, so `specArtifactsDirty` reports the feature artifacts as dirty [uf-workflow-20261031T185049-jay-flowers]. Staged entries and untracked entries do not have the leading-space status prefix and are unaffected; the `code_review` check uses strict `headSha` equality without a dirty check, and the implement probe counts checkboxes independently [uf-workflow-20261031T185049-jay-flowers].

When the checkpoint’s `completed_steps` contains `spec-review` and an approving artifact matches the current `HEAD`, use that evidence rather than rerunning review on the strength of the negative probe [uf-workflow-20261031T185049-jay-flowers, uf-workflow-20261031T225235-jay-flowers]. State that evidence explicitly in the delegation prompt and tell the resumed child to proceed to implementation; redundant review consumed the full 30-minute window in delegations 6 and 7 of pipeline #306 [uf-workflow-20261031T185049-jay-flowers]. Staging the checkbox-only edits also avoids the malformed status entry without changing `HEAD`; committing them may clear the dirty check, but it no longer preserves the artifact’s exact SHA match [uf-workflow-20261031T185049-jay-flowers, uf-workflow-20261031T225235-jay-flowers]. The durable fix is to preserve the raw porcelain output for parsing instead of routing it through a trimming Git executor [uf-workflow-20261031T185049-jay-flowers].

## Record evidence when checking off a MUST gate

A checked MUST-gate box is an assertion, not evidence reviewers can verify on its own [uf-workflow-20261031T233504-jay-flowers]. When checking off the task, record its output in the change’s documentation trail: an issue number or URL, command output, or an artifact path [uf-workflow-20261031T233504-jay-flowers]. This matters especially for gates whose output lives in another repository and cannot be verified from the branch diff; the gaze `divisor-gaze-testing` change set a precedent by recording “Website docs issue: unbound-force/website#345” in the `AGENTS.md` Recent Changes entry [uf-workflow-20261031T233504-jay-flowers].

## Document auxiliary changes in feature PRs

The finale commit can add Dewey learnings under `.uf/dewey/learnings/`, exclusions in `.mega-linter.yml` for the regenerated files, and post-squash SHA updates in `.gitleaksignore` without those changes appearing in the proposal’s Impact list, `tasks.md`, or the `AGENTS.md` Recent Changes entry [uf-workflow-20261101T001220-jay-flowers]. On PR #308, this was treated as a MEDIUM documentation gap rather than gate tampering, provided the exclusions covered only machine-generated paths, the feature code passed lint independently, and the SHA updates preserved existing suppressions for the same lines after verification that those lines contained known fake test secrets [uf-workflow-20261101T001220-jay-flowers].

Record the extra scope in the PR description or the Recent Changes entry; after approval, updating the PR description documents it without moving `HEAD` [uf-workflow-20261101T001220-jay-flowers]. To keep the spec-first record aligned with the PR diff, give linter-configuration changes a `tasks.md` entry or a separate trivial-change record [uf-workflow-20261101T001220-jay-flowers].
