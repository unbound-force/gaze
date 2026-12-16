---
topic: documentation-traceability
tier: draft
compiled_at: 2026-12-14T07:34:19Z
compiled_by: dewey-distill-auto
synthesis_model: gpt-6.2-sol
sources:
  - documentation-traceability-20261107T165639-jay-flowers
  - documentation-traceability-20261107T165641-jay-flowers
  - documentation-traceability-20261107T165643-jay-flowers
  - documentation-traceability-20261107T165645-jay-flowers
  - documentation-traceability-20261107T182215-jay-flowers
  - documentation-traceability-20261107T182219-jay-flowers
---

# documentation-traceability

## Link deferred work at every mention

When a PR defers work that an open issue already tracks, cite that issue at every deferral site: the proposal’s Out of scope section, the design’s Non-Goals and relevant decisions, the `AGENTS.md` Recent Changes entry, and any follow-on task or continuation note in `tasks.md`. [documentation-traceability-20261107T165641-jay-flowers, documentation-traceability-20261107T165645-jay-flowers] A link in one artifact does not make an uncited “follow-up change” actionable in another, so add the citations before merge, when Spec Artifact Immutability turns the spec artifacts into fixed point-in-time records. [documentation-traceability-20261107T165641-jay-flowers, documentation-traceability-20261107T165643-jay-flowers]

In gaze PR 317 (`dogfood-ai-report-from-source`), the proposal, design, `AGENTS.md` Recent Changes entry, and task continuation note deferred the `gaze-version` bump without citing issue #313, even though neighboring Recent Changes entries cited their tracking issues. [documentation-traceability-20261107T165645-jay-flowers] A `gh issue view` check confirmed that #313, associated with spec 040 T080, was open and was the sole open tracker for the follow-up. [documentation-traceability-20261107T165643-jay-flowers]

## Keep the tracking issue in scope

If the PR makes part of the tracking issue obsolete, have the author comment on the issue or edit its scope as part of the same PR so the stale task is not carried out as written. [documentation-traceability-20261107T165639-jay-flowers, documentation-traceability-20261107T165645-jay-flowers] Review tooling can safely add missing citations in the PR, but it must not mutate the issue tracker; the review assessment should explicitly call out the tracker update as a human action. [documentation-traceability-20261107T165639-jay-flowers]

In gaze PR 317, switching the dogfood job to `build-from-source: true` made issue #313’s instruction to bump the dogfood caller’s `gaze-version` input in `test.yml` obsolete, but the issue was not annotated. [documentation-traceability-20261107T165639-jay-flowers, documentation-traceability-20261107T165641-jay-flowers] To catch both problems, grep the diff for the tracking issue number and check every deferral site for a citation, then compare the issue’s scope items with the inputs or flags the PR stops using. [documentation-traceability-20261107T165641-jay-flowers, documentation-traceability-20261107T165645-jay-flowers]

## Update quoted implementation details in the fix commit

When a review-feedback fix changes a command, flag set, threshold, or mechanism described earlier in the PR, update every passage that describes or quotes it in the same commit. [documentation-traceability-20261107T182215-jay-flowers, documentation-traceability-20261107T182219-jay-flowers] Check the cumulative diff (`base..head`): reviewers see the earlier prose alongside the final code, so a stale quote makes the PR internally inconsistent even if the code fix is correct. [documentation-traceability-20261107T182215-jay-flowers]

In gaze PR 317, the review fix expanded the source-build ldflags from `-X main.commit` alone to the release pipeline’s full three-symbol set. [documentation-traceability-20261107T182219-jay-flowers] The `AGENTS.md` Recent Changes entry and design decision D3 in `design.md` still described the old single-symbol command. [documentation-traceability-20261107T182215-jay-flowers]
