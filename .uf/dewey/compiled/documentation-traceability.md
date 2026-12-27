---
topic: documentation-traceability
tier: draft
compiled_at: 2026-12-27T23:13:16Z
compiled_by: dewey-distill-auto
synthesis_model: gpt-6.2-sol
sources:
  - documentation-traceability-20261107T165639-jay-flowers
  - documentation-traceability-20261107T165641-jay-flowers
  - documentation-traceability-20261107T165643-jay-flowers
  - documentation-traceability-20261107T165645-jay-flowers
  - documentation-traceability-20261107T182215-jay-flowers
  - documentation-traceability-20261107T182219-jay-flowers
  - content-pipeline-20261102T194014-jay-flowers
  - content-pipeline-20261102T194020-jay-flowers
  - content-pipeline-20261107T154908-jay-flowers
  - content-pipeline-20261107T163424-jay-flowers
  - dependabot-20261125T201444-jay-flowers
  - dewey-20261107T154909-jay-flowers
  - docs-drift-20261101T183319-jay-flowers
  - documentation-20261110T012838-jay-flowers
  - documentation-accuracy-20261107T182217-jay-flowers
  - documentation-consistency-20261101T183311-jay-flowers
  - documentation-drift-20261101T183313-jay-flowers
  - documentation-drift-20261101T183321-jay-flowers
  - feedback-triage-20261107T171522-jay-flowers
  - feedback-triage-20261107T192922-jay-flowers
  - feedback-triage-20261123T205559-jay-flowers
  - openspec-20261101T155938-jay-flowers
  - review-dispatch-20261207T045223-jay-flowers
  - review-process-20261112T200840-jay-flowers
  - review-verification-20261107T154906-jay-flowers
  - spec-accuracy-20261107T182221-jay-flowers
  - spec-review-20261201T090638-jay-flowers
  - ssa-go127-degradation-20261214T074636-jay-flowers
---

# documentation-traceability

## Link deferred work at every mention

When a PR defers work that an open issue already tracks, cite that issue at every deferral site: the proposal’s Out of scope section, the design’s Non-Goals and relevant decisions, the `AGENTS.md` Recent Changes entry, and any follow-on task or continuation note in `tasks.md`. [documentation-traceability-20261107T165641-jay-flowers, documentation-traceability-20261107T165645-jay-flowers] A link in one artifact does not make an uncited “follow-up change” actionable in another, so add the citations before merge, when Spec Artifact Immutability turns the spec artifacts into fixed point-in-time records. [documentation-traceability-20261107T165641-jay-flowers, documentation-traceability-20261107T165643-jay-flowers]

In gaze PR 317 (`dogfood-ai-report-from-source`), the proposal, design, `AGENTS.md` Recent Changes entry, and task continuation note deferred the `gaze-version` bump without citing issue #313, even though neighboring Recent Changes entries cited their tracking issues. [documentation-traceability-20261107T165645-jay-flowers] A `gh issue view` check confirmed that #313, associated with spec 040 T080, was open and was the sole open tracker for the follow-up. [documentation-traceability-20261107T165643-jay-flowers]

In Curator code-mode reviews, check deferral traceability alongside the Website Documentation Gate: when the change record names only a “follow-up change,” search open issues before treating the work as tracked. [content-pipeline-20261107T163424-jay-flowers]

## Keep the tracking issue in scope

If the PR makes part of the tracking issue obsolete, have the author comment on the issue or edit its scope as part of the same PR so the stale task is not carried out as written. [documentation-traceability-20261107T165639-jay-flowers, documentation-traceability-20261107T165645-jay-flowers] Review tooling can safely add missing citations in the PR, but it must not mutate the issue tracker; the review assessment should explicitly call out the tracker update as a human action. [documentation-traceability-20261107T165639-jay-flowers]

In gaze PR 317, switching the dogfood job to `build-from-source: true` made issue #313’s instruction to bump the dogfood caller’s `gaze-version` input in `test.yml` obsolete, but the issue was not annotated. [documentation-traceability-20261107T165639-jay-flowers, documentation-traceability-20261107T165641-jay-flowers] To catch both problems, grep the diff for the tracking issue number and check every deferral site for a citation, then compare the issue’s scope items with the inputs or flags the PR stops using. [documentation-traceability-20261107T165641-jay-flowers, documentation-traceability-20261107T165645-jay-flowers]

When an author declines a review suggestion because the design explicitly accepts the risk, verify the factual chain, check the task list, and confirm that the cited open issue covers the same mechanism and resolution path—not merely the same topic. [feedback-triage-20261107T171522-jay-flowers, feedback-triage-20261107T192922-jay-flowers] If those checks hold, cite both the accepted risk and the existing tracker rather than opening a duplicate or expanding the PR after Review Council approval. [feedback-triage-20261107T171522-jay-flowers]

In gaze PR 317, the design accepted that switching to `build-from-source: true` would remove the release-install step’s only in-repo exercise. [feedback-triage-20261107T192922-jay-flowers] Issue #297 already covered a post-release smoke test that installs the exact published tag from proxy.golang.org and verifies module and version with `go version -m`, exercising the same resolution path as the release-install step. [feedback-triage-20261107T192922-jay-flowers] A scheduled canary was a new CI capability requiring its own spec; the advisory became the release-install-canary OpenSpec change rather than expanding PR #317. [feedback-triage-20261107T192922-jay-flowers, review-process-20261112T200840-jay-flowers] Treat that tracked deferral as AUTHOR-DECIDES, not as dismissal. [review-process-20261112T200840-jay-flowers]

## Update quoted implementation details in the fix commit

When a review-feedback fix changes a command, flag set, threshold, or mechanism described earlier in the PR, update every passage that describes or quotes it in the same commit. [documentation-traceability-20261107T182215-jay-flowers, documentation-traceability-20261107T182219-jay-flowers] Check the cumulative diff (`base..head`): reviewers see the earlier prose alongside the final code, so a stale quote makes the PR internally inconsistent even if the code fix is correct. [documentation-traceability-20261107T182215-jay-flowers]

In gaze PR 317, the review fix expanded the source-build ldflags from `-X main.commit` alone to the release pipeline’s full three-symbol set. [documentation-traceability-20261107T182219-jay-flowers] The `AGENTS.md` Recent Changes entry and design decision D3 in `design.md` still described the old single-symbol command. [documentation-traceability-20261107T182215-jay-flowers]

Sweep verbatim commands in `AGENTS.md` Recent Changes and in-flight OpenSpec design decisions before merge and archive: Spec Artifact Immutability otherwise preserves the obsolete mechanism as part of the shipped record. [documentation-accuracy-20261107T182217-jay-flowers]

Apply the same sweep to observable contracts and test obligations: check delta-spec scenario THEN clauses, design case lists and test sections, and task descriptions for superseded exit codes, error strings, counts, or assertion lists. [openspec-20261101T155938-jay-flowers, spec-review-20261201T090638-jay-flowers] In gaze’s validate-workflow-floor change, repo-state failures moved from exit 1 to exit 2 in the implementation, test matrix, and several design decisions, while `spec.md` and D8 still expected exit 1 and `tasks.md` still described twelve cases instead of 14. [openspec-20261101T155938-jay-flowers] Search the entire change directory for superseded values before requesting another review or archiving. [openspec-20261101T155938-jay-flowers] In the external-analyzer-quality-gap-order-is-n change, the amended delta spec required regression tests to assert each entry’s Package, Function, and Location, but task 4.1(c) and design D5 still specified Function only. [spec-review-20261201T090638-jay-flowers]

## Verify change-record claims against their sources

Base claims about what CI verifies on the repository’s CI configuration, not on commands run locally. [spec-accuracy-20261107T182221-jay-flowers] In gaze PR 317, `proposal.md` claimed that actionlint and yamllint validated the workflow locally and in CI, but actionlint did not run in gaze CI; the `.mega-linter.yml` `ENABLE_LINTERS` whitelist was evidence to check. [spec-accuracy-20261107T182221-jay-flowers] When a review hinges on how a command behaves, prefer an identical idiom already exercised in CI over recollection: PR 317’s strict-equality check of bare `go list -m` matched the check in `.github/scripts/test-validate-module-major.sh` that `test.yml` runs on every push. [feedback-triage-20261107T192922-jay-flowers]

Verify before-and-after line-count claims from hunk ranges that reach the end of each file version: start plus count minus one gives the last line number, while numstat reports additions and deletions without counting unchanged lines. [content-pipeline-20261102T194020-jay-flowers] In gaze PR #314, the terminal hunk ranges confirmed the `/gaze` rewrite from 528 to 138 lines (−73.9%) without a checkout; numstat’s +99/−487 did not establish either total. [content-pipeline-20261102T194020-jay-flowers]

Read the cited path directly before declaring an anchor missing: in gaze PR #318, an exact-match grep missed the spec-040 opencode-adapter clause “skipped and counted” because it wrapped across two lines. [review-verification-20261107T154906-jay-flowers] When distilling retrospective learning batches, consolidate repeated observations across topic tags rather than treating each file as a distinct finding: PR #318’s 46-file batch recorded the same parseEvents clause gap six times and the CRLF-fixture feedback gap four times. [dewey-20261107T154909-jay-flowers]

Check that reviewers received the evidence they are expected to assess: compare the `capture_review_diff` file list against `git status --short` before dispatch. [review-dispatch-20261207T045223-jay-flowers] The tool captures untracked or ignored files only under the feature directory, so stage new files outside it with `git add <path>`; otherwise a regression test such as `internal/crap/join_collision_test.go` can be absent from the reviewers’ diff. [review-dispatch-20261207T045223-jay-flowers]

## Check contracts across sibling paths and pages

When decomposing sibling code paths, enumerate the legacy paths and compare a before-and-after failure-mode matrix (step × failure × observable outcome); migrate each path to the intended semantics or document why it differs. [content-pipeline-20261102T194014-jay-flowers] In gaze PR #314, the external-analyzer quality, classification, and docscan steps recorded errors and published the report with warning callouts under FR-004, but the external CRAP step kept its legacy hard failure and aborted without publishing a report. [content-pipeline-20261102T194014-jay-flowers]

For a shared CLI flag, derive the full set of affected command pages from the flag registrations, not from the pages the PR touches or the issue names. [docs-drift-20261101T183319-jay-flowers, documentation-consistency-20261101T183311-jay-flowers, documentation-drift-20261101T183313-jay-flowers, documentation-drift-20261101T183321-jay-flowers] In gaze, `--analyzer` and `--language` are registered on crap, quality, docscan, and report, but PR #281 updated only the crap and quality pages; the report omission survived three automated review rounds and was tracked in issue #283. [docs-drift-20261101T183319-jay-flowers, documentation-drift-20261101T183321-jay-flowers] Search for full flag tokens including the leading dashes, then compare each command’s `cmd.Flags()` registrations against the Flags table on its reference page; bare-word matches can come from unrelated prose, and even a token hit is not proof of a table row. [docs-drift-20261101T183319-jay-flowers, documentation-consistency-20261101T183311-jay-flowers, documentation-drift-20261101T183313-jay-flowers] Comparing the full registration list also exposed the missing `--test-short` row on `report.md`; use the canonical help strings to preserve name, type, default, and semantics while tailoring the prose to each command. [documentation-consistency-20261101T183311-jay-flowers]

## Record documentation-gate evidence where reviewers expect it

Gaze precedent applies the Website Documentation Gate to new user-facing capabilities such as commands, flags, agent registrations, install flows, and convention packs, rather than to bug fixes documented in-repo that add no capability or change to normal workflows. [documentation-20261110T012838-jay-flowers] For such fixes, including a fail-fast change confined to a pathological error path, verify a README mention and a section in `docs/reference/cli/<command>.md` for each affected command rather than requesting a website issue. [documentation-20261110T012838-jay-flowers] A PR consisting entirely of newly added Dewey learning files under `.uf/dewey/learnings/` is internal Curator triage: it touches no user-facing surface, `.uf/` is already excluded from `MARKDOWN_MARKDOWNLINT`, and the website, blog, and tutorial checks are exempt. [content-pipeline-20261107T154908-jay-flowers] For that learnings-only diff, approve with no findings. [content-pipeline-20261107T154908-jay-flowers]

A finding that gate evidence is missing does not establish that the gate was skipped: verify with `gh issue view/list`, then cite existing evidence where repository convention expects it rather than repeating the work. [ssa-go127-degradation-20261214T074636-jay-flowers] In spec 041’s review of gaze #501, the reviewer lacked gh access and could not verify the website issue; website#675 had already been filed during T038, but the `AGENTS.md` Recent Changes entry omitted it. [ssa-go127-degradation-20261214T074636-jay-flowers]

## Keep governance decisions with the owner

For a data-driven CRITICAL Spec-First finding, verify the finding and lack of exemption against `openspec/changes/` and `specs/`, then use AUTHOR-DECIDES rather than ACCEPT. [feedback-triage-20261123T205559-jay-flowers] The review panel should explain the two possible paths—a retroactive spec record or an explicit human override—and distinguish repository precedent from constitutional text: the constitution’s retroactive-documentation clause covers emergency hotfixes only, while gaze’s fix-duplicate-scaffold-marker is precedent for a retroactive record outside that clause. [feedback-triage-20261123T205559-jay-flowers]

Check automation claims against required checks and protected gates: one dependency bump blocked by a test that compares a literal 40-hex SHA prevents auto-merge of the entire Dependabot group, including otherwise valid bumps. [dependabot-20261125T201444-jay-flowers] Either exclude the guarded dependencies and document the remaining manual updates, or obtain explicit human owner authorization to replace the exact-value guard with a format check for the exact workflow path, a full 40-hex SHA, and a semver version comment. [dependabot-20261125T201444-jay-flowers]
