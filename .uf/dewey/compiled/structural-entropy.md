---
topic: structural-entropy
tier: draft
compiled_at: 2026-12-14T07:38:40Z
compiled_by: dewey-distill-auto
synthesis_model: gpt-6.2-sol
sources:
  - structural-entropy-20261029T121754-jay-flowers
  - structural-entropy-20261029T173020-jay-flowers
  - structural-entropy-20261030T164010-jay-flowers
  - structural-entropy-20261030T201229-jay-flowers
  - structural-entropy-20261030T220129-jay-flowers
  - structural-entropy-20261031T151106-jay-flowers
  - structural-entropy-20261031T233459-jay-flowers
  - structural-entropy-20261101T001215-jay-flowers
  - structural-entropy-20261101T155934-jay-flowers
  - structural-entropy-20261101T164348-jay-flowers
  - structural-entropy-20261102T001750-jay-flowers
  - structural-entropy-20261102T004647-jay-flowers
  - structural-entropy-20261107T182218-jay-flowers
---

# structural-entropy

## Measure the Go graph before assigning a verdict

Start with the changed-file list to predict whether the Go graph can move, then run the full `vibe-check` base/PR workflow rather than assigning a verdict from the file list alone [structural-entropy-20261029T121754-jay-flowers, structural-entropy-20261101T155934-jay-flowers]. Markdown-only OpenSpec diffs and the `validate-workflow-floor` changes to CI shell scripts, workflow YAML, and documentation produced zero deltas in Ca, Ce, Instability, Abstractness, Distance, and LCOM across all 22 packages, with no cycle changes, stable entropy, and `APPROVE` [structural-entropy-20261030T164010-jay-flowers, structural-entropy-20261031T151106-jay-flowers, structural-entropy-20261101T155934-jay-flowers]. The workflow-only change also added or removed no packages [structural-entropy-20261101T155934-jay-flowers].

A Go edit can also be structurally neutral: `gaze-init-triage-advisor` extended an existing slice literal inside `syncReviewMatrix`, added a table-driven test case, and changed YAML and docs without introducing import edges, types, or package-level functions [structural-entropy-20261102T001750-jay-flowers]. All six metrics stayed unchanged across 22 packages, no cycles were introduced or resolved, `unreliable` was false, entropy direction was stable, and the result was `APPROVE` without an advisory [structural-entropy-20261102T001750-jay-flowers]. Re-measure at each review head, including the pushed head after a documentation-only finale: the final `init-ci-scaffold` measurement at `b3dc2c9` reproduced the structural result from `71d1065` [structural-entropy-20261101T001215-jay-flowers, structural-entropy-20261101T155934-jay-flowers].

## Audit planned imports at package scope

In specs mode, report the measured delta for the current diff separately from the implementation forecast [structural-entropy-20261029T121754-jay-flowers, structural-entropy-20261031T151106-jay-flowers]. Compare all planned imports—including standard-library imports—with the union of imports already used by the implementing package, not just the dependencies listed in `go.mod` or imported elsewhere in the module [structural-entropy-20261030T164010-jay-flowers, structural-entropy-20261031T151106-jay-flowers, structural-entropy-20261031T233459-jay-flowers]. A first import edge warrants a LOW design-precision advisory on the relevant design line when the forecast is below the gate, even if the design is accurate about module-level supply-chain impact [structural-entropy-20261029T121754-jay-flowers, structural-entropy-20261031T151106-jay-flowers]. If a quick import grep confirms that the planned imports are a subset of the package’s existing import union, the predicted ΔCe is exactly zero and no coupling advisory applies [structural-entropy-20261030T164010-jay-flowers, structural-entropy-20261030T201229-jay-flowers]. Ground forecasts in measured base Ce and use prior measured shifts as context, not as a fixed per-edge formula; the implemented graph is authoritative [structural-entropy-20261031T151106-jay-flowers, structural-entropy-20261031T233459-jay-flowers].

- **First package edge:** In `divisor-gaze-testing`, `internal/config` already imported `gopkg.in/yaml.v3`, but `ufconfig.go` gave `internal/scaffold` its first edge to it [structural-entropy-20261029T121754-jay-flowers, structural-entropy-20261029T173020-jay-flowers]. Code mode confirmed Ce 10→11 and ΔInstability +0.0076, about 20× below the 0.15 gate; Distance improved by 0.0076, Ca and LCOM held, the zone stayed main-sequence, and no cycles were introduced [structural-entropy-20261029T173020-jay-flowers].
- **Existing import subset:** In `redact-env-values-from-adapter-stderr`, `internal/aireport` already imported `strings`, `sort`, and `os`, and `redact.go` added free functions but no types [structural-entropy-20261030T164010-jay-flowers, structural-entropy-20261030T201229-jay-flowers]. Code mode confirmed Ce 32→32, Ca 1→1, Instability 0.9697→0.9697, Distance 0.1030→0.1030, and LCOM 6→6, with a main-sequence zone on both sides, no cycles, and `APPROVE` [structural-entropy-20261030T201229-jay-flowers]. Only `totalLines` changed, from 1811 to 1942; that was volume, not coupling [structural-entropy-20261030T201229-jay-flowers].
- **Missed standard-library edge:** In `init-ci-scaffold`, design D4 accounted for `golang.org/x/mod/semver`, already carried indirectly in `go.mod`, but missed the first `regexp` import for validation [structural-entropy-20261031T151106-jay-flowers, structural-entropy-20261031T233459-jay-flowers]. Standard-library edges count the same way toward Ce, so the measured change was 11→13, not the forecast 11→12 [structural-entropy-20261031T233459-jay-flowers]. ΔInstability was +0.0119, about 13× below the 0.15 gate, while Distance improved by 0.0119; the zone stayed main-sequence and no cycles were introduced [structural-entropy-20261031T233459-jay-flowers, structural-entropy-20261101T001215-jay-flowers].

Keep the entropy verdict pinned to `vibe-check diff`: a design advisory does not change a measured specs-mode `APPROVE`, and measured nonzero shifts below the `REQUEST_CHANGES` thresholds can produce `COMMENT` [structural-entropy-20261029T121754-jay-flowers, structural-entropy-20261029T173020-jay-flowers, structural-entropy-20261031T233459-jay-flowers]. For dispatch consolidation, map `COMMENT` with no gate crossed to `APPROVE WITH ADVISORIES` while retaining the underlying tool verdict in the evidence [structural-entropy-20261029T173020-jay-flowers, structural-entropy-20261101T001215-jay-flowers].

## Pin the revisions and isolate the intended diff

- **Validate the captured base.** Apply the regex gate, then `git check-ref-format`, then `git rev-parse --verify --end-of-options`; check that the resolved base ref matches `input_context.base_sha` and that the merge-base of the reviewed head and pinned base is the pinned base itself [structural-entropy-20261031T233459-jay-flowers, structural-entropy-20261101T001215-jay-flowers]. Verify the pinned SHA as a commit with `git rev-parse --verify --end-of-options "<sha>^{commit}"` rather than trusting a moving branch name [structural-entropy-20261030T220129-jay-flowers, structural-entropy-20261107T182218-jay-flowers].
- **Do not default to the fork’s `origin/main`** [structural-entropy-20261030T220129-jay-flowers]. On gaze PR #305, local `main` and `origin/main` were stale at `cbe37cc`, while the actual base was `fa2212e`; fetching `origin main` could not fix the mismatch because `origin` was the fork [structural-entropy-20261030T220129-jay-flowers]. Using the stale base would have attributed the intervening change’s `internal/scaffold` ΔCe +1 to the wrong PR [structural-entropy-20261030T220129-jay-flowers]. Symbolic refs may also move between diff capture and review, so retain the validated captured base and use the upstream merge-base as corroboration rather than silently recomputing the comparison [structural-entropy-20261107T182218-jay-flowers].
- **For uncommitted changes, isolate the local patch.** When `head_sha == base_sha` with `uncommitted:true`, analyze a detached worktree at the shared SHA as the base and the repository working tree as the PR side [structural-entropy-20261029T173020-jay-flowers, structural-entropy-20261030T164010-jay-flowers, structural-entropy-20261031T151106-jay-flowers]. If the supplied base has diverged and the merge-base is a third SHA, compare a detached worktree at `HEAD` with the working tree instead, so upstream and pre-`HEAD` commits are not attributed to the local patch [structural-entropy-20261102T004647-jay-flowers].
- **For committed changes, measure the pinned trees.** Use the same `vibe-check` binary on both sides, put the detached base worktree outside the repository tree, and remove it unconditionally with `git worktree remove --force` [structural-entropy-20261031T233459-jay-flowers]. A known-clean checkout at the reviewed head can serve as the PR side; if the repository has returned to main or the review environment cannot verify cleanliness, analyze both pinned SHAs in detached worktrees [structural-entropy-20261031T233459-jay-flowers, structural-entropy-20261101T001215-jay-flowers].

## Extract auditable evidence

Use `vibe-check diff --json` as the authoritative review artifact: it carries the verdict, reasons, `entropyDirection`, `unreliable`, per-module deltas, and cycle lists in one payload [structural-entropy-20261101T164348-jay-flowers, structural-entropy-20261102T001750-jay-flowers]. It reports deltas rather than absolute values, but when package sets match and every delta is zero, the before and after metric values are identical without extracting either set [structural-entropy-20261102T001750-jay-flowers].

Avoid grepping raw `vibe-check analyze` graphs: both a pretty-printed schemaVersion-1.3 graph with an oversized record and a minified single-line graph exceeded ripgrep’s 65536-byte record limit [structural-entropy-20261101T164348-jay-flowers, structural-entropy-20261102T001750-jay-flowers]. A small line-limited read can spot-check short fields in pretty-printed output, but it cannot slice a minified graph by line [structural-entropy-20261101T164348-jay-flowers, structural-entropy-20261102T001750-jay-flowers]. Use the diff to detect partial builds or unreliable measurements; successful analyses, populated package metrics, and an `APPROVE` diff with no reasons were sufficient evidence in the documented spot check [structural-entropy-20261101T164348-jay-flowers].

## Open Conflicts

The `init-ci-scaffold` reviews agree on the measured `internal/scaffold` change and the verdict, but their unchanged-package counts differ: the review at `71d1065` reports 22 other packages with zero deltas, while the review at `b3dc2c9` reports 21 and describes the measurement as an exact reproduction [structural-entropy-20261031T233459-jay-flowers, structural-entropy-20261101T001215-jay-flowers].
