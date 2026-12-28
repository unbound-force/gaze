---
topic: uf-workflow
tier: draft
compiled_at: 2026-12-27T23:24:08Z
compiled_by: dewey-distill-auto
synthesis_model: gpt-6.2-sol
sources:
  - uf-workflow-20261031T185049-jay-flowers
  - uf-workflow-20261031T225235-jay-flowers
  - uf-workflow-20261031T233504-jay-flowers
  - uf-workflow-20261101T001220-jay-flowers
  - agent-delegation-20261124T213852-jay-flowers
  - ci-parity-20261125T032759-jay-flowers
  - ci-workflow-20261112T211649-jay-flowers
  - ci-workflow-20261124T183539-jay-flowers
  - ci-workflow-testing-20261124T213847-jay-flowers
  - drift-detection-20261029T173015-jay-flowers
  - uf-config-20261102T001743-jay-flowers
  - uf-unleash-20261029T173452-jay-flowers
  - uf-unleash-20261116T183818-jay-flowers
  - uf-unleash-20261207T045225-jay-flowers
---

# uf-workflow

## Resume review gates by adopting matching artifacts

Before dispatching a review council for an unchecked OpenSpec gate, look in `.uf/artifacts/dispatch/` for a consolidated artifact whose `input_context.head_sha` exactly matches the current `HEAD` and whose verdict is `APPROVE` or `APPROVE WITH ADVISORIES` [uf-workflow-20261031T225235-jay-flowers]. If one exists, read it and check off the gate instead of dispatching the council again [uf-workflow-20261031T225235-jay-flowers]. The exact SHA match ties the approval to the committed bytes the council reviewed; a new commit before the PR invalidates that match and requires a fresh review [uf-workflow-20261031T225235-jay-flowers].

On `opsx/init-ci-scaffold`, adopting artifact `ecba6bf6-8491-4cc4-a33b-340efc9f3ddc` completed the gate without another dispatch: it recorded `APPROVE WITH ADVISORIES` at `71d1065`, with 8/8 runs and 0 HIGH or CRITICAL findings [uf-workflow-20261031T225235-jay-flowers].

## Diagnose spec-review resume false negatives

In gaze’s vendored uf `v0.21.0`, `uf_unleash_detect_resume` can report `spec_review:false` despite an approving artifact at the current `HEAD` when an unstaged `tasks.md` checkbox edit trips the specs-mode freshness check [uf-workflow-20261031T185049-jay-flowers]. An instrumented reproduction on 2026-10-31 showed that `defaultGitExec` in `lib/uf-workflow-types.ts` trims the output of `git status --porcelain`, turning a leading ` M path` into `M path`; `porcelainEntryPath` still applies `line.slice(3)`, cutting off the first character of the path [uf-workflow-20261031T185049-jay-flowers]. The corrupted path no longer matches the `tasks.md` exclusion, so `specArtifactsDirty` reports the feature artifacts as dirty [uf-workflow-20261031T185049-jay-flowers]. Staged entries and untracked entries do not have the leading-space status prefix and are unaffected; the `code_review` check uses strict `headSha` equality without a dirty check, and the implement probe counts checkboxes independently [uf-workflow-20261031T185049-jay-flowers].

When the checkpoint’s `completed_steps` contains `spec-review` and an approving artifact matches the current `HEAD`, use that evidence rather than rerunning review on the strength of the negative probe [uf-workflow-20261031T185049-jay-flowers, uf-workflow-20261031T225235-jay-flowers]. State that evidence explicitly in the delegation prompt and tell the resumed child to proceed to implementation; redundant review consumed the full 30-minute window in delegations 6 and 7 of pipeline #306 [uf-workflow-20261031T185049-jay-flowers]. Staging the checkbox-only edits also avoids the malformed status entry without changing `HEAD`; committing them may clear the dirty check, but it no longer preserves the artifact’s exact SHA match [uf-workflow-20261031T185049-jay-flowers, uf-workflow-20261031T225235-jay-flowers]. The durable fix is to preserve the raw porcelain output for parsing instead of routing it through a trimming Git executor [uf-workflow-20261031T185049-jay-flowers].

The freshness check can also report `spec_review` incomplete when the entire OpenSpec change is still uncommitted, with `HEAD` at the base commit pending `/uf.finale`, because the spec artifacts are not clean [uf-unleash-20261029T173452-jay-flowers]. In that case, use `get_progress` and the on-disk dispatch artifact together: an approving `spec-review` checkpoint and an artifact whose approving verdict is recorded at the current `head_sha` are stronger evidence than `step_status` alone [uf-unleash-20261029T173452-jay-flowers]. On `opsx/divisor-gaze-testing` (issue #303, re-entry window 7), that evidence let the pipeline skip duplicate spec review and proceed to recording the code-review gate, retrospective, and demo [uf-unleash-20261029T173452-jay-flowers].

## Record evidence when checking off a MUST gate

A checked MUST-gate box is an assertion, not evidence reviewers can verify on its own [uf-workflow-20261031T233504-jay-flowers]. When checking off the task, record its output in the change’s documentation trail: an issue number or URL, command output, or an artifact path [uf-workflow-20261031T233504-jay-flowers]. This matters especially for gates whose output lives in another repository and cannot be verified from the branch diff; the gaze `divisor-gaze-testing` change set a precedent by recording “Website docs issue: unbound-force/website#345” in the `AGENTS.md` Recent Changes entry [uf-workflow-20261031T233504-jay-flowers].

## Document auxiliary changes in feature PRs

The finale commit can add Dewey learnings under `.uf/dewey/learnings/`, exclusions in `.mega-linter.yml` for the regenerated files, and post-squash SHA updates in `.gitleaksignore` without those changes appearing in the proposal’s Impact list, `tasks.md`, or the `AGENTS.md` Recent Changes entry [uf-workflow-20261101T001220-jay-flowers]. On PR #308, this was treated as a MEDIUM documentation gap rather than gate tampering, provided the exclusions covered only machine-generated paths, the feature code passed lint independently, and the SHA updates preserved existing suppressions for the same lines after verification that those lines contained known fake test secrets [uf-workflow-20261101T001220-jay-flowers].

Record the extra scope in the PR description or the Recent Changes entry; after approval, updating the PR description documents it without moving `HEAD` [uf-workflow-20261101T001220-jay-flowers]. To keep the spec-first record aligned with the PR diff, give linter-configuration changes a `tasks.md` entry or a separate trivial-change record [uf-workflow-20261101T001220-jay-flowers].

## Keep delegations small and recover from disk state

Bundling many review fixes into one `uf_delegate_command` prompt repeatedly produced `child_empty_response` with finish reason `length`, including an implementation first attempt and a combined A–F fix delegation; a testability-fix delegation also timed out at 600s after completing its edits [agent-delegation-20261124T213852-jay-flowers]. Delegate one file or small fix cluster at a time, put the exact spec inline (existing helpers, scenario table, and verification commands), and allow a wall timeout of at least 900s [agent-delegation-20261124T213852-jay-flowers]. Ask for a reply under about 15 lines with no file dumps, since an oversized final reply can itself trigger a length failure [agent-delegation-20261124T213852-jay-flowers]. Apply simple YAML, Markdown, and `.gitignore` edits directly, and verify delegated work independently by reading the diff, rerunning tests, and temporarily changing new assertions or pins to confirm they catch regressions [agent-delegation-20261124T213852-jay-flowers].

A working host model does not guarantee that the child’s model-matrix selection will authenticate: on `opsx/gaze-command-tool-owned`, `/uf.unleash` hit a 401 from `api.enmaas.devshift.net` after the classifier cascade and meta-prompt pack selection picked an identity with an invalid key [uf-unleash-20261116T183818-jay-flowers]. Passing the host’s model identity, `enmaas/rits/zai-org/glm-5-3`, explicitly to `uf_delegate_command` restored delegation by taking precedence over matrix resolution; separately, `dispatch_review_runs` was unaffected because its reviewers used the pinned Muse-Spark model [uf-unleash-20261116T183818-jay-flowers].

Do not infer from `DELEGATE_FAILED` that no work happened: the child had already completed tier routing, produced `opsx-propose` artifacts, and passed implementation phases 1–4 [uf-unleash-20261116T183818-jay-flowers]. Re-anchor with `uf_unleash_branch_gate`, `get_progress`, and `uf_unleash_detect_resume`, using disk state to establish what actually completed [uf-unleash-20261116T183818-jay-flowers]. Here implementation had run before spec review, but reconciling checkpoint claims with dispatch artifacts returned `resume_from=spec_review`, and the specs-mode council reviewed the diff with both the spec artifacts and the implemented code present [uf-unleash-20261116T183818-jay-flowers].

## Distinguish planned test failures from regressions

When the task plan deliberately leaves tests red at a phase boundary, record the checkpoint as `failed`, inventory the change-caused failures, name the downstream tasks that own the repair, and spend no fix-loop iterations on them [uf-unleash-20261207T045225-jay-flowers]. In `crap-coverage-join-collision`, the Phase 1 join rewrite intentionally broke four stale map-assertion tests that Phase 2 tasks 2.1 and 2.6 were scheduled to migrate [uf-unleash-20261207T045225-jay-flowers]. Once the owning tasks land, rerun the exact failing gate command and, after verifying it passes, record a superseding `green` checkpoint that carries the inventory forward [uf-unleash-20261207T045225-jay-flowers]. Reserve the three-iteration fix-loop budget for unplanned breakage [uf-unleash-20261207T045225-jay-flowers].

## Check lint failures against the CI file set

When a pre-flight lint run disagrees with CI, check whether the failing files are tracked before comparing branch and baseline worktrees [ci-parity-20261125T032759-jay-flowers]. Use `git check-ignore -v` to identify the ignore rule and `git ls-files` for the affected paths to confirm whether Git tracks them, lint the files changed by the branch directly, then rerun lint over the tracked CI file set [ci-parity-20261125T032759-jay-flowers].

On `opsx/report-language-dispatch`, `yamllint .` exited 1 with nine errors, all in the ignored, untracked `.uf/review-matrix.override.yaml`, which CI never checks out; the other three findings were pre-existing warnings on unchanged workflows [ci-parity-20261125T032759-jay-flowers]. The tracked-file run, `git ls-files '*.yml' '*.yaml' | xargs yamllint`, exited 0 and established CI parity without a baseline worktree [ci-parity-20261125T032759-jay-flowers]. A fresh baseline worktree would also have omitted the local override, so comparing its passing result with the working-directory failure would have incorrectly blamed the branch [ci-parity-20261125T032759-jay-flowers].

## Test workflow contracts and external controls

Use two layers for CI workflow contract tests: pin job structure, gate expressions, SHA pins, exact dependency sets, and byte identity where scripts are meant to be identical in parsed YAML, then execute the embedded script against real throwaway Git repositories created with `t.TempDir()` [ci-workflow-testing-20261124T213847-jay-flowers]. Substitute GitHub expressions and redirect `GITHUB_OUTPUT` to a temporary file; skip the behavioral tests when required tools such as `bash`, `git`, or `jq` are unavailable, and disable `commit.gpgsign` in the fixture repository to neutralize global Git configuration [ci-workflow-testing-20261124T213847-jay-flowers]. For intentionally identical scripts, run the behavioral suite against one copy and pin the other copy’s byte identity rather than duplicating the scenarios [ci-workflow-testing-20261124T213847-jay-flowers].

When a canary mirrors a consumer step in another workflow but the two steps intentionally differ, test the command shape rather than byte identity so the canary cannot stay green against a command no consumer runs [ci-workflow-20261112T211649-jay-flowers]. In unbound-force/gaze#331, one step resolved the tag from GitHub Releases while the other took a workflow input and was gated by a boolean; the invariant test belongs in `test.yml`, following `.github/scripts/test-validate-workflow-floor.sh` [ci-workflow-20261112T211649-jay-flowers]. With only two occurrences, the DRY MUST in `default.md` CS-004 does not apply; the relevant rule is the SHOULD-level drift-detection convention in `go.md` TC-007 [ci-workflow-20261112T211649-jay-flowers]. Under Spec-First, add the invariant test as its own spec’d CI-configuration change, not as an addition to the canary PR, and use it to complement rather than replace end-to-end post-publication checks [ci-workflow-20261112T211649-jay-flowers].

Workflow tests pin YAML wiring but cannot verify external settings such as GitHub branch protection [ci-workflow-20261124T183539-jay-flowers]. When safety depends on those settings, add a scheduled or documented periodic check that reads the protection API and asserts the required-check set [ci-workflow-20261124T183539-jay-flowers]. Keep the migration and rollback runbook in durable operational docs rather than only in the archived OpenSpec design, and document how to recover if the aggregate required check itself misbehaves [ci-workflow-20261124T183539-jay-flowers].

## Keep repository review configuration aligned with sync output

When the repository’s own configuration must match what its sync function produces for target projects, test that the checked-in files are already at the expected end state [drift-detection-20261029T173015-jay-flowers, uf-config-20261102T001743-jay-flowers]. In gaze, `TestSyncUFReviewConfig_RepoConfigIsEndState` in `internal/scaffold/ufconfig_test.go` copies `.uf/reviewer-capabilities.yaml` and `.uf/review-matrix.yaml` into `t.TempDir()`, runs the sync function, and asserts zero rewrites and zero warnings [drift-detection-20261029T173015-jay-flowers]. This follows the same invariant-testing pattern as `TestEmbeddedAssetsMatchSource`; edit the repository’s `.uf` files directly to the expected end state under design D6 rather than running `gaze init` on the repository, whose `.opencode/` sources are deliberately marker-free [drift-detection-20261029T173015-jay-flowers].

If the planner includes scope-matching discovered agents as host-fallback runs and the finalizer rejects their provenance, register the desired persona as an advisor in every review mode so its runs are advisor-sourced and can finalize [uf-config-20261102T001743-jay-flowers]. On gaze’s `gaze-init-triage-advisor` change, adding `divisor-gaze-testing` to `advisor.triage` alongside its existing code, spec, and feedback registrations eliminated the nine failures among twelve triage-panel finalizations [uf-config-20261102T001743-jay-flowers]. Preserve the displaced generic persona’s capabilities entry so it remains discoverable as a host fallback, as it already was in the other modes, and document that trade-off in design D1 with a link to unbound-force/unbound-force#901 [uf-config-20261102T001743-jay-flowers]. Keep the matrix merge all-or-nothing: if any mode’s advisor list is missing or not a sequence, warn with the key and skip the entire file, returning before `writeYAMLIfChanged` so earlier in-memory mutations are discarded [uf-config-20261102T001743-jay-flowers]. Use the same end-state test to catch drift between the hand-edited advisor lists and the sync function [uf-config-20261102T001743-jay-flowers].
