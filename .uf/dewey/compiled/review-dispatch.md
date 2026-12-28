---
topic: review-dispatch
tier: draft
compiled_at: 2026-12-27T23:18:17Z
compiled_by: dewey-distill-auto
synthesis_model: gpt-6.2-sol
sources:
  - review-dispatch-20261029T173449-jay-flowers
  - review-dispatch-20261030T201245-jay-flowers
  - review-dispatch-20261031T151113-jay-flowers
  - review-dispatch-20261031T225238-jay-flowers
  - review-dispatch-20261102T001755-jay-flowers
  - review-dispatch-20261102T004644-jay-flowers
  - review-dispatch-20261102T004645-jay-flowers
  - review-dispatch-20261102T004648-jay-flowers
  - review-dispatch-20261102T004653-jay-flowers
  - review-dispatch-20261102T005357-jay-flowers
  - review-dispatch-20261102T194017-jay-flowers
  - review-dispatch-20261125T032805-jay-flowers
  - review-dispatch-20261224T213356-jay-flowers
  - uf-registration-20261102T001746-jay-flowers
---

# review-dispatch

## Reviewer readiness and partial councils

The opencode server snapshots its agent registry at startup, so restart it before dispatching a council that includes agent files created or renamed during the pipeline. [review-dispatch-20261029T173449-jay-flowers] Before dispatch, verify that model slugs in the git-excluded, machine-local `.uf/review-matrix.override.yaml` resolve with the provider. [review-dispatch-20261029T173449-jay-flowers]

The opencode glob tool can return “No files found” for patterns rooted in a dot-directory, so confirm a zero count with a direct Bash `ls` before applying the fail-closed zero-reviewer rule. [review-dispatch-20261125T032805-jay-flowers] During `/uf.unleash` Step 6 on `opsx/report-language-dispatch` (2026-11-25), glob reported zero matches for `.opencode/agents/divisor-*.md`, while `ls -1 .opencode/agents/` showed eleven matching files, including `divisor-gaze-testing.md`, whose presence is enforced by `TestEmbeddedAssetsMatchSource`. [review-dispatch-20261125T032805-jay-flowers]

On `opsx/divisor-gaze-testing` (issue #303), `divisor-adversary` failed because its override model could not be resolved, and the newly scaffolded `divisor-gaze-testing` could not load because it was absent from the running server’s registry. [review-dispatch-20261029T173449-jay-flowers] The code council still returned APPROVE WITH ADVISORIES on 5 of 7 successful reviews: architect voted APPROVE, while curator, entropy, guard, and testing voted APPROVE WITH ADVISORIES. [review-dispatch-20261029T173449-jay-flowers] This mirrored the earlier 3-of-5 spec review: if the gate can form a valid verdict, leave the environmental failures recorded in the artifact rather than retrying those reviewers in the same server session. [review-dispatch-20261029T173449-jay-flowers]

A retryable `child_prompt_failed` with “Unexpected server error” that recurs across two attempts through `redispatch_failed_runs` should be treated as a persistent server-side spawn failure. [review-dispatch-20261030T201245-jay-flowers] Consolidate without that persona: RD-FR-025 excludes its zero-findings run, and the verdict remains valid as long as at least one reviewer assessment succeeded. [review-dispatch-20261030T201245-jay-flowers]

## Host-fallback provenance

A host-fallback plan entry has source `host` and no advisor model; when its tier is also null, `executeDispatchRun` can default to `standard` and resolve the review-matrix standard profile instead of taking the host path. [review-dispatch-20261030T201245-jay-flowers, review-dispatch-20261031T151113-jay-flowers] The reviewer can execute successfully with the host model while the run is persisted as if it used a directly requested model: `requested_model`, `provider`, and `model_id` are populated, but `resolved_parent_model` and `resolved_parent_variant` are null. [review-dispatch-20261030T201245-jay-flowers, review-dispatch-20261031T151113-jay-flowers]

Even when the reviews succeed and the verdict computes, `consolidate_dispatch` fails closed with four errors: “host run must retain null requested model provenance,” “model provenance does not match its plan entry,” “model_mismatch does not match reported provenance,” and “successful host run requires resolved parent model and variant.” [review-dispatch-20261030T201245-jay-flowers, review-dispatch-20261031T151113-jay-flowers] The failure was reproduced on dispatch `d276f946` after being seen on `fb721404`, and recovery was verified on the `opsx/redact-env-values-from-adapter-stderr` code review for issue #301. [review-dispatch-20261030T201245-jay-flowers, review-dispatch-20261031T151113-jay-flowers]

Back up the affected `$TMPDIR/opencode/dispatch-<correlation_id>/run-<agent>.json` before repairing its provenance. [review-dispatch-20261031T151113-jay-flowers] Set `requested_model`, `provider`, `model_id`, and `variant` to null; set `resolved_parent_model` to the actual host model slug and `resolved_parent_variant` to `default`; and ensure `model_mismatch` is false. [review-dispatch-20261030T201245-jay-flowers, review-dispatch-20261031T151113-jay-flowers] Null all three requested-model fields together: the payload builder reconstructs `requested_model` from `provider` and `model_id`. [review-dispatch-20261030T201245-jay-flowers] Leave findings, proposals, text, verdicts, status, usage, and timestamps untouched, then rerun `consolidate_dispatch` with provenance. [review-dispatch-20261030T201245-jay-flowers, review-dispatch-20261031T151113-jay-flowers] The plugin fix is to route host-source, null-tier entries through `resolveHostModel` instead of applying the standard-tier default. [review-dispatch-20261031T151113-jay-flowers]

## Advisor configuration and gate integrity

While upstream issue unbound-force/unbound-force#901 remains open, listing the affected persona as an advisor for the mode is a repo-side workaround for rejected host-fallback provenance. [review-dispatch-20261102T001755-jay-flowers] Replacing `divisor-testing` with `divisor-gaze-testing` rather than listing both preserves one test persona per mode, but it shifts host-fallback exposure to the displaced generic persona rather than eliminating it. [review-dispatch-20261102T001755-jay-flowers]

When the planner includes a discovered divisor agent that is not advisor-listed for the active mode, it plans that run as host-fallback, and every panel containing such a run fails Phase 4.6 finalization under unbound-force/unbound-force#901. [uf-registration-20261102T001746-jay-flowers] This affected 9 of 12 triage panels in the predecessor state of `opsx/gaze-init-triage-advisor`. [uf-registration-20261102T001746-jay-flowers] To cover every mode for the affected persona, advisor-list it in all four modes of `.uf/review-matrix.yaml` and record in the design’s Risks section that the displaced `divisor-testing` persona becomes host-fallback in the affected mode until #901 ships. [uf-registration-20261102T001746-jay-flowers]

Treat a reviewer substitution as a legitimate configuration change, not gate tampering, only when all four conditions hold: the replacement covers the same capability scope; the displaced persona’s capabilities entry remains discoverable and routable; the design’s Risks section documents the trade-off and links the upstream issue; and the spec workflow records maintainer sanction as an explicit design decision. [review-dispatch-20261102T005357-jay-flowers] The `gaze-init-triage-advisor` decision D1, “Replace-not-coexist,” is an example; under the `AGENTS.md` Gatekeeping Value Protection rule, tampering means weakening a control to make an implementation pass without human authorization. [review-dispatch-20261102T005357-jay-flowers]

Adding a mode to `syncReviewMatrix` in `internal/scaffold/ufconfig.go` makes that mode’s advisor list a hard prerequisite for the entire registration merge: consumer matrices missing it get a skip-whole-file warning rather than partial registration. [review-dispatch-20261102T001755-jay-flowers] The skip guard must return before the write call so any earlier in-memory `yaml.Node` mutations are discarded, and the warning must name the missing key. [review-dispatch-20261102T005357-jay-flowers]

Keep the gaze repository’s own `.uf` configuration in the exact end state that gaze init’s `syncReviewMatrix` produces. [uf-registration-20261102T001746-jay-flowers] When extending the registration transform to another advisor mode, update the repo matrix and the transform in the same change so that `TestSyncUFReviewConfig_RepoConfigIsEndState` remains a no-op check; drift fails CI with “repo .uf config must already be in the sync end-state” instead of silently breaking dispatch. [uf-registration-20261102T001746-jay-flowers]

## Review the current working tree

On re-dispatch or during an uncommitted-local fix loop, the captured diff can lag behind the working tree, so reread changed files from disk before reporting findings and state which tree state you verified. [review-dispatch-20261102T004644-jay-flowers] In `gaze-init-triage-advisor`, relying on the dispatched diff would have produced three false findings. [review-dispatch-20261102T004644-jay-flowers]

`capture_review_diff` deliberately excludes untracked files outside the feature directory, so stage new files with `git add` without committing before capturing an uncommitted implementation for review. [review-dispatch-20261224T213356-jay-flowers] In one review, staging grew the diff from 26 to 32 files and exposed roughly 2,900 lines of tests outside the spec directory that the council would otherwise have missed. [review-dispatch-20261224T213356-jay-flowers]

Read the current `*_test.go` files before flagging test gaps or challenging documentation claims about coverage. [review-dispatch-20261102T004653-jay-flowers] The `AGENTS.md` entry in that review cited a non-sequence triage test that was absent from the dispatched diff but present in the working tree; overlooking the on-disk tests nearly produced a false MEDIUM finding. [review-dispatch-20261102T004645-jay-flowers, review-dispatch-20261102T004653-jay-flowers] If the working tree already fixes a test defect visible in the snapshot, use the green pre-flight to identify which revision was validated and record the divergence as a LOW process finding, not a code defect. [review-dispatch-20261102T004648-jay-flowers]

## Verify embedded mirrors from the manifest

In manifest-delivery review mode (RD-FR-032), compare the new blob hashes in the `index <old>..<new>` lines of the manifest chunks for a mirror pair such as `.opencode/<file>` and `internal/scaffold/assets/<file>`. [review-dispatch-20261102T194017-jay-flowers] Git blob hashes are content-addressed, so matching new hashes establish byte identity without retrieving either file’s diff content. [review-dispatch-20261102T194017-jay-flowers] On PR #314, this verified that all three changed mirror pairs (`gaze-reporter.md`, `commands/gaze.md`, and `references/example-report.md`) satisfied the File Sync Invariants enforced by `TestEmbeddedAssetsMatchSource`. [review-dispatch-20261102T194017-jay-flowers]

## Preserve the approving artifact through PR submission

APPROVE WITH ADVISORIES is non-blocking; when the review artifact pins the head SHA, committing an advisory fix before submission moves HEAD and invalidates the terminal review state. [review-dispatch-20261031T225238-jay-flowers] On `opsx/init-ci-scaffold`, the team recorded 4 MEDIUM and 12 LOW advisories in the pipeline summary for follow-up, retained approving artifact `ecba6bf6` as the terminal review state, and let `/uf.finale` submit the PR with minimal-to-no changes after approval, as required by the gaze repo’s `AGENTS.md`. [review-dispatch-20261031T225238-jay-flowers]

The sanctioned exception was uncommitted, doc-only bookkeeping: adding the website issue number next to its `tasks.md` checkbox and adding the `AGENTS.md` Recent Changes entry addressed two LOW advisories without moving HEAD before the finale picked them up in its commit. [review-dispatch-20261031T225238-jay-flowers]
