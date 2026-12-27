---
topic: issue-triage
tier: draft
compiled_at: 2026-12-27T23:14:49Z
compiled_by: dewey-distill-auto
synthesis_model: gpt-6.2-sol
sources:
  - issue-triage-20261101T171940-jay-flowers
  - issue-triage-20261101T172833-jay-flowers
  - issue-triage-20261101T172835-jay-flowers
  - issue-triage-20261101T172836-jay-flowers
  - issue-triage-20261101T172839-jay-flowers
  - issue-triage-20261101T172841-jay-flowers
  - issue-triage-20261101T174720-jay-flowers
  - issue-triage-20261101T174722-jay-flowers
  - issue-triage-20261101T174724-jay-flowers
  - issue-triage-20261101T174726-jay-flowers
  - issue-triage-20261101T174727-jay-flowers
  - issue-triage-20261101T174908-jay-flowers
  - issue-triage-20261101T174909-jay-flowers
  - issue-triage-20261101T174917-jay-flowers
  - issue-triage-20261101T174919-jay-flowers
  - issue-triage-20261101T174920-jay-flowers
  - issue-triage-20261101T175309-jay-flowers
  - issue-triage-20261101T175317-jay-flowers
  - issue-triage-20261101T175321-jay-flowers
  - issue-triage-20261101T181637-jay-flowers
  - issue-triage-20261101T181640-jay-flowers
  - issue-triage-20261101T181642-jay-flowers
  - issue-triage-20261101T181647-jay-flowers
  - issue-triage-20261101T181650-jay-flowers
  - issue-triage-20261101T181652-jay-flowers
  - issue-triage-20261101T182736-jay-flowers
  - issue-triage-20261101T182738-jay-flowers
  - issue-triage-20261101T182741-jay-flowers
  - issue-triage-20261101T182743-jay-flowers
  - issue-triage-20261101T183025-jay-flowers
  - issue-triage-20261101T183026-jay-flowers
  - issue-triage-20261101T183030-jay-flowers
  - issue-triage-20261101T183309-jay-flowers
  - issue-triage-20261101T183315-jay-flowers
  - issue-triage-20261101T183317-jay-flowers
  - issue-triage-20261101T183816-jay-flowers
  - issue-triage-20261101T183817-jay-flowers
  - issue-triage-20261101T183819-jay-flowers
  - issue-triage-20261101T183825-jay-flowers
  - issue-triage-20261101T183826-jay-flowers
  - bug-patterns-20261101T183821-jay-flowers
  - ci-cd-20261124T232747-jay-flowers
  - gitignore-20261124T213844-jay-flowers
  - gitignore-20261124T232754-jay-flowers
---

# issue-triage

## Verify current state before assigning a verdict

Treat prior triage comments, labels, issue checklists, and ingest-time “verified” summaries as snapshots, not evidence of current state. Re-run file reads, globs, and searches against the current tree before repeating a prior verdict or declaring work complete. On gaze #249, the 2026-09-15 Divisor comment claimed the matching OpenSpec change and `.github/release.yml` existed; the 2026-11-01 re-triage found neither, `.goreleaser.yaml` still had `changelog.use: github`, and a search for `github-native` returned no matches. [issue-triage-20261101T171940-jay-flowers]

Do not infer absence from a default-scope search alone: search the directory named in the issue and read the cited file directly if the result could change the verdict. During gaze #282 triage, root-scope searches for `languageFlag`, `analyzerFlag`, and `language` missed `cmd/gaze/main.go`, while searches scoped to `cmd/gaze` and a direct read confirmed the report parameter and dispatch gates. [issue-triage-20261101T183825-jay-flowers]

For a `blocked` issue, check each dependency’s current issue state and confirm that the required capability actually shipped before deferring work or clearing the label. [issue-triage-20261101T174720-jay-flowers, issue-triage-20261101T174726-jay-flowers] Gaze #269 remained labeled `blocked` after #268 closed on 2026-10-01 and the README documented `--gate-on-change=origin/main` and `--gate-on-change=staged`; the issue was actionable, and the stale label needed cleanup. [issue-triage-20261101T174720-jay-flowers, issue-triage-20261101T174722-jay-flowers, issue-triage-20261101T174724-jay-flowers, issue-triage-20261101T174726-jay-flowers, issue-triage-20261101T174727-jay-flowers]

## Discard misrouted automation comments

Check each automation comment against the host issue’s title, body, and labels before using it as evidence. Foreign issue references, instructions to remove a label the issue never carried, and proposed tests for another subsystem are signs of a mispost. On gaze #266, comment 5714498227 discussed HTML formatter work (#260, #8, and PR #265) and proposed removing a nonexistent `blocked` label from a Go convention-pack issue. [issue-triage-20261101T172833-jay-flowers, issue-triage-20261101T172835-jay-flowers, issue-triage-20261101T172836-jay-flowers]

The same HTML formatter analysis appeared on gaze #282, whose actual scope was external-analyzer dispatch when `gaze report` receives `--language` alone; comment 5831893125’s unblocking claim, proposed HTML tests, and `/fs-code` guidance did not apply. [issue-triage-20261101T183817-jay-flowers] Record the mismatch and flag it for maintainer cleanup, but base the verdict, category, scope, and acceptance criteria on the issue body and corroborated repository evidence. A mispost does not make a clear issue `NEEDS-CLARIFICATION`. [issue-triage-20261101T183816-jay-flowers, issue-triage-20261101T183817-jay-flowers, issue-triage-20261101T183819-jay-flowers, issue-triage-20261101T183826-jay-flowers, issue-triage-20261101T172836-jay-flowers]

## Validate the goal separately from supporting evidence and design

For a convention-pack proposal, check that the proposed rule ID is the next free number, search for both the legacy and preferred patterns, and verify who owns the target pack. A concrete rework cost, a verified precedent, and a measurable acceptance criterion can support `VALID` even when the filer’s confidence is moderate. [issue-triage-20261101T172839-jay-flowers] If the canonical pack is scaffold-owned, have the spec choose explicitly between a local `CR-NNN` rule in the matching custom pack and an upstream change to the canonical source; for gaze #266, that meant deciding between `go-custom.md` and adding `TC-013` upstream rather than silently editing scaffolded `go.md`. [issue-triage-20261101T172839-jay-flowers, issue-triage-20261101T172841-jay-flowers]

Recheck claims that the codebase already uses the preferred pattern. In gaze #266, the claimed `t.Chdir` precedent in `TestLoadConfig_*` no longer existed, but `go.md` still stopped at `TC-012` without a directory-change rule, and `internal/loader/loader_test.go` still used `os.Chdir` with `t.Cleanup`. [issue-triage-20261101T172841-jay-flowers] The issue remained `VALID` because the rule gap and cleanup target still existed; the stale precedent belonged in the triage findings, not the implementation brief. [issue-triage-20261101T172841-jay-flowers]

For a feature request that prescribes a mechanism, validate the requested behavior first and send design conflicts to the spec phase. For gaze #271’s branch coverage gate, reusing `LineCoverageProvider` and `--coverprofile` aligns better with Minimal Assumptions than rewriting host source, and it allows fixture-based unit tests instead of requiring subprocess-based end-to-end tests. [issue-triage-20261101T174908-jay-flowers, issue-triage-20261101T174920-jay-flowers] But statement coverage cannot show false outcomes for an `if` without an `else` or independently measure short-circuit right operands, so the spec must choose between an explicitly approximate metric and true branch instrumentation. [issue-triage-20261101T174908-jay-flowers, issue-triage-20261101T174917-jay-flowers, issue-triage-20261101T174920-jay-flowers]

Flag qualitative performance criteria for clarification without rejecting an otherwise clear feature. Replace “benchmarked and acceptable” with a measurable ceiling, such as less than 10% test-runtime overhead against an uninstrumented baseline, or an enforceable benchmark regression check in CI. [issue-triage-20261101T174917-jay-flowers, issue-triage-20261101T174919-jay-flowers]

Missing documentation bullets do not invalidate a user-facing gaze feature request: the Documentation Validation Gate and Website Documentation Gate attach those obligations during spec and implementation. For gaze #271, `--min-branch-coverage` and the `branch_coverage` JSON fields should be noted as downstream documentation work, with a website documentation issue required before the implementing PR merges and a separate blog-labeled website issue for the significant new capability. [issue-triage-20261101T174909-jay-flowers]

## Define cleanup scope by what remains

Run the issue’s acceptance search against the current tree and treat the filed paths and line numbers as hints. In gaze #244, scaffold refreshes and a documentation sweep had already fixed three of the four listed files, leaving only `.specify/memory/constitution.md:10,133`; the stale checklist narrowed the scope without invalidating the issue. [issue-triage-20261101T181637-jay-flowers, issue-triage-20261101T181640-jay-flowers, issue-triage-20261101T181642-jay-flowers, issue-triage-20261101T181650-jay-flowers, issue-triage-20261101T181652-jay-flowers]

For a command rename, search for the old slash-prefixed spelling so valid slash-free workflow IDs do not count as residue; `/review-council` is not a substring of `/uf.review-council`. [issue-triage-20261101T181637-jay-flowers, issue-triage-20261101T181642-jay-flowers] Review path matches such as `../review-council` and historical spec or changelog matches separately, and define explicit exclusions rather than relying on an ambiguous “actionable docs” qualifier. [issue-triage-20261101T181647-jay-flowers, issue-triage-20261101T181650-jay-flowers, issue-triage-20261101T181652-jay-flowers] Follow the governance document’s amendment protocol: the name-only constitution edit required a PATCH bump and a Sync Impact Report entry, and that entry should use only the new spelling unless explicitly excluded from the check. [issue-triage-20261101T181637-jay-flowers, issue-triage-20261101T181640-jay-flowers, issue-triage-20261101T181642-jay-flowers, issue-triage-20261101T181647-jay-flowers, issue-triage-20261101T181650-jay-flowers]

Compare cleanup trackers by their current actionable matches, not their original overlap. Gaze #244 and #292 started with different file lists but converged on the same two constitution references once unrelated fixes landed. [issue-triage-20261101T182736-jay-flowers, issue-triage-20261101T182743-jay-flowers] Keep one tracker before work starts: in this case, retain the earlier #244 and its amendment requirements, and carry over useful scope boundaries from #292, such as excluding scaffold-owned paths. [issue-triage-20261101T182736-jay-flowers, issue-triage-20261101T182738-jay-flowers, issue-triage-20261101T182741-jay-flowers, issue-triage-20261101T182743-jay-flowers]

## Verify dispatch parity for shared CLI flags

Check each sibling command’s dispatch gate, not just its flag registrations: `runReport` checked only `if p.analyzerFlag == ""`, so it accepted `--language` alone but silently fell through to the Go-native pipeline. [bug-patterns-20261101T183821-jay-flowers] PR #281 fixed the same defect in `runCrap` and `runQuality`, while the `runReport` case was tracked as OpenSpec deferral D7 in issue #282; an accepted flag that is silently ignored is still a bug, even when tracked as a deferral. [bug-patterns-20261101T183821-jay-flowers]

Wire every command that registers the shared flags to dispatch when either flag is set, and test each flag alone on each command in the same change; for example, `reportParams` with only `languageFlag` set must select the external-analyzer session. [bug-patterns-20261101T183821-jay-flowers] Extend the external-analyzer protocol’s guard-removal test rule: replace the rejection test with an acceptance test and cover the binary-not-found case using the `fake_analyzer` test binary. [bug-patterns-20261101T183821-jay-flowers]

## Make documentation checks prove the fix

For shared CLI flags, derive the command inventory from flag registrations in code, check whether the flags are hidden, and compare each command’s reference page. In gaze #283, `--analyzer` and `--language` were registered on `crap`, `quality`, `docscan`, and `report`, but PR #281 updated only the `crap` and `quality` pages and the `report` gap survived three review rounds. [issue-triage-20261101T183315-jay-flowers, issue-triage-20261101T183317-jay-flowers] Point to a sibling page for wording, but make the acceptance check assert the exact rows in `docs/reference/cli/report.md`. [issue-triage-20261101T183309-jay-flowers, issue-triage-20261101T183315-jay-flowers, issue-triage-20261101T183317-jay-flowers]

Run the proposed done-check before the fix and verify that it fails for the expected reason. The directory-wide check in gaze #283 already returned four files without finding `report.md`, because even prose such as “languages” could match; counting matches did not prove the target page documented either flag. [issue-triage-20261101T183309-jay-flowers]

## Anchor build-artifact ignore patterns

A bare `.gitignore` pattern such as `gaze` matches files and directories at any depth; in gaze, it hid new Go test files under `cmd/gaze/` from `git status` and review, so they could be left uncommitted. [gitignore-20261124T213844-jay-flowers, gitignore-20261124T232754-jay-flowers] Remove the bare pattern and keep `/gaze` so only the root build artifact is ignored, not the same-named source directory. [gitignore-20261124T213844-jay-flowers, gitignore-20261124T232754-jay-flowers]

## Preserve enforcement when scoping lint gates

Read the live linter configuration and check each acceptance criterion independently; issue links and spec history can miss changes that land as CI fixups or feature bookkeeping. In gaze #295, much of the exclusion work was already in `.mega-linter.yml`, but `openspec/schemas/` templates remained uncovered: the unanchored `specs/` pattern matches `openspec/specs/`, not `openspec/schemas/`. [issue-triage-20261101T183025-jay-flowers, issue-triage-20261101T183026-jay-flowers] Check nearby learning records for undocumented changes, and distinguish path exclusions from the separate baseline, tracking, and policy documentation deliverables. [issue-triage-20261101T183025-jay-flowers, issue-triage-20261101T183026-jay-flowers]

Distinguish authorized gate scoping from bypassing a failing check. A well-scoped request is human-initiated, documents each generated, tool-owned, or historical path exemption, preserves blocking enforcement on user-facing files, and tracks remaining violations rather than erasing them; gaze’s existing exemption for byte-identical scaffold mirrors is a precedent. Put Markdown style exemptions in `MARKDOWN_MARKDOWNLINT_FILTER_REGEX_EXCLUDE`, not `FILTER_REGEX_EXCLUDE`, so they do not remove coverage from other linters or secret scanning. [issue-triage-20261101T183030-jay-flowers, issue-triage-20261101T183025-jay-flowers]

## Scope full-history checkouts to pull-request classification

In GitHub Actions classify/skip-gate workflows, an unconditional `actions/checkout` with `fetch-depth: 0` clones the full history on every run, even when the push-to-main classify branch sets a static output from `github.event_name` without reading the working tree. [ci-cd-20261124T232747-jay-flowers] Gate checkout with `if: github.event_name == 'pull_request'`, since only the three-dot `base...head` pull-request diff needs the full history. [ci-cd-20261124T232747-jay-flowers] Treat this as LOW severity when a short timeout bounds the cost, but flag the redundant checkout on every default-branch run. [ci-cd-20261124T232747-jay-flowers]

## Recognize intentional policy reversals in release hardening

A documented fallback is evidence of intentional behavior, not a reason to reject a hardening request. Gaze #267 reverses the unsigned-cask fallback from spec 015-native-macos-signing for official releases; the implementing spec should explicitly supersede that guarantee and update the README, AGENTS.md, and macOS signing guidance. [issue-triage-20261101T175309-jay-flowers, issue-triage-20261101T175317-jay-flowers, issue-triage-20261101T175321-jay-flowers] Gaze #99’s signing-identity change is a strict subset of #267’s six-secret requirement, so the broader issue should resolve #99 by reference rather than classify it as an exact duplicate. [issue-triage-20261101T175309-jay-flowers, issue-triage-20261101T175317-jay-flowers, issue-triage-20261101T175321-jay-flowers]

When a publication job can fall back to unsigned artifacts in an untrusted context, require canonical-repository authorization and all required secrets before the first side effect, including the preflight job that creates the annotated tag. Use static workflow tests to verify authorization, secret checks, and dependency ordering; the `validate-workflow-floor.sh` and `test-validate-workflow-floor.sh` pattern provides a precedent. [issue-triage-20261101T175321-jay-flowers] Document provisioning, blocked-release remediation, and rollback internally; this CI/CD-only hardening does not need website, blog, or tutorial tracking. [issue-triage-20261101T175317-jay-flowers, issue-triage-20261101T175321-jay-flowers, issue-triage-20261101T175309-jay-flowers]
