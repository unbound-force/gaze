---
topic: content-pipeline
tier: draft
compiled_at: 2026-12-27T23:10:40Z
compiled_by: dewey-distill-auto
synthesis_model: gpt-6.2-sol
sources:
  - content-pipeline-20261029T173017-jay-flowers
  - content-pipeline-20261030T164004-jay-flowers
  - content-pipeline-20261030T220126-jay-flowers
  - content-pipeline-20261031T233456-jay-flowers
  - content-pipeline-20261101T001212-jay-flowers
  - content-pipeline-20261101T155931-jay-flowers
  - content-pipeline-20261101T193417-jay-flowers
  - content-pipeline-20261102T001748-jay-flowers
  - content-pipeline-20261107T184430-jay-flowers
  - content-pipeline-20261107T173121-jay-flowers
---

# content-pipeline

## Website Documentation Gate

In Gaze, any change to what `gaze init` writes into a consumer project—including scaffold output and `.uf` registration merges—is user-facing and requires an issue in `unbound-force/website` before the PR merges [content-pipeline-20261102T001748-jay-flowers]. Cite the issue number in the `AGENTS.md` Recent Changes entry, as in the divisor-gaze-testing and init-ci-scaffold precedents, #345 and #352 [content-pipeline-20261102T001748-jay-flowers].

Gaze website documentation issues are unlabeled and use a `docs:` title prefix, so search by title keywords rather than by the `docs` label [content-pipeline-20261031T233456-jay-flowers]. Open candidates with `gh issue view` to verify that the issue exists and that its body explains what changed, why it matters, and which pages need updates; an `AGENTS.md` Recent Changes claim is not proof [content-pipeline-20261031T233456-jay-flowers, content-pipeline-20261029T173017-jay-flowers]. An open issue in the same feature area is not necessarily a duplicate: #345 covered the prior three-mode registration, not a later change that superseded part of it [content-pipeline-20261102T001748-jay-flowers].

File the required website issue before or alongside council dispatch, not after it [content-pipeline-20261102T001748-jay-flowers]. Dispatched Curators cannot create issues, so a missing mandatory issue at council time becomes a blocking HIGH finding with the full `gh issue create` command and costs a council fix cycle [content-pipeline-20261102T001748-jay-flowers].

## Blog and Tutorial Tracking

Track blog opportunities for significant changes—such as a new agent, CLI command, architectural migration, or hero capability—as separate `blog`-labeled issues in `unbound-force/website`, following the multi-platform scaffolding precedent in #51 [content-pipeline-20261029T173017-jay-flowers]. A bullet in a website documentation issue does not put the topic in the label-filtered blog backlog, so a missing standalone blog issue is a MEDIUM finding even when the docs issue mentions the topic [content-pipeline-20261029T173017-jay-flowers].

A significant flag on an existing command can meet the same threshold, especially if it becomes the documented preferred adoption path for a flagship capability [content-pipeline-20261031T233456-jay-flowers]. The `--baseline` flag on `gaze crap` had a dedicated blog issue (#150) and a companion tutorial issue (#151) [content-pipeline-20261031T233456-jay-flowers].

In Curator spec review, flag the missing blog-issue **task**, not the absence of a filed issue: issue creation is prohibited at this phase [content-pipeline-20261101T193417-jay-flowers]. If a website docs issue task is planned but a search of the spec artifacts for `blog` and `tutorial` returns nothing, check whether the change meets the blog threshold [content-pipeline-20261101T193417-jay-flowers, content-pipeline-20261031T233456-jay-flowers]. If it does, raise a MEDIUM finding and request a Phase 8 task beside the website docs task to file the separate `blog`-labeled issue during implementation [content-pipeline-20261101T193417-jay-flowers].

## Borderline Decisions and CI/CD Exemptions

For a borderline Website Documentation Gate call, record the N/A assessment and rationale in the Impact section of `proposal.md` and repeat it as an Open Question in `design.md` so a human can override it at PR review [content-pipeline-20261030T164004-jay-flowers]. In Gaze’s redact-env-values-from-adapter-stderr change, the rationale was that the observable `[REDACTED:<VAR>]` markers introduced no new command, flag, installation step, or workflow, and that consumer guidance belonged in `docs/guides/ci-integration.md`, the reusable-workflow consumer contract designated by `AGENTS.md` [content-pipeline-20261030T164004-jay-flowers]. Verify that the intended in-repo section exists and that the guidance is not duplicated before concurring with or challenging the assessment [content-pipeline-20261030T164004-jay-flowers]. If a human overrides the assessment by filing a website issue, verify its existence and scope with `gh issue view`; for the redaction change, `unbound-force/website#346` was confirmed open and accurately scoped [content-pipeline-20261030T220126-jay-flowers].

For a CI/CD exemption claim, verify three things separately: the change fits an exempt category under `AGENTS.md`, consumer defaults are genuinely unchanged, and the in-repo documentation duty has been met [content-pipeline-20261107T184430-jay-flowers]. Where there is a new input that defaults to false, verify that the existing install path behaves identically rather than relying on the default alone [content-pipeline-20261107T184430-jay-flowers].

In Gaze PR #317 (dogfood-ai-report-from-source), the Curator treated the optional `build-from-source` input in `.github/workflows/reusable_gaze_ai_report.yml` as CI/CD-exempt, so no `unbound-force/website` issue was required [content-pipeline-20261107T173121-jay-flowers]. The input defaulted to false and left the release-install step unchanged, preserving existing consumer behavior byte-for-byte; the input was documented in the repository’s consumer-contract guide [content-pipeline-20261107T173121-jay-flowers].

In Gaze, changes confined to `.github/**` and optional spec artifacts under `openspec/` or `specs/` are exempt from the Website Documentation Gate and the blog and tutorial checks [content-pipeline-20261101T155931-jay-flowers]. For those CI/CD-only changes, verify exactly two in-repo documentation surfaces: the workflow description in the `AGENTS.md` CI/CD section and a house-style Recent Changes entry in `AGENTS.md` [content-pipeline-20261101T155931-jay-flowers]. Gaze has no root `CHANGELOG.md` because GoReleaser generates release notes from conventional commits, so a missing entry is not a valid finding [content-pipeline-20261101T155931-jay-flowers]. Update `docs/guides/ci-integration.md` only when the consumer-facing reusable-workflow contract changes, not when Gaze’s own release pipeline adds internal gates such as `validate-workflow-floor` or `validate-module-major` [content-pipeline-20261101T155931-jay-flowers].

## Code-Mode Documentation Verification

Treat a PR body’s acknowledgment of a documentation advisory as awareness, not remediation [content-pipeline-20261030T220126-jay-flowers]. If the affected contract description remains stale, raise a formal MEDIUM finding so the council fix loop can resolve it before merge; after merge, the unfixed advisory is ordinary documentation drift [content-pipeline-20261030T220126-jay-flowers]. In Gaze PR #305, the guide and `AGENTS.md` updates did not fix the stale `runSubprocess` and `formatStderrSuffix` bullets in `docs/architecture/extending.md` [content-pipeline-20261030T220126-jay-flowers].

Search `docs/` for changed helper names to catch contract descriptions outside the files enumerated by the Documentation Validation Gate; in the redaction review, that sweep isolated exactly one stale site [content-pipeline-20261030T220126-jay-flowers]. A `go.mod` indirect-to-direct dependency promotion is a definite trigger to recheck architecture dependency claims, and a new capability assigned to an existing package is a trigger to recheck its documented purpose [content-pipeline-20261101T001212-jay-flowers]. In init-ci-scaffold, the Package Map in `docs/architecture/overview.md` omitted `internal/scaffold`’s CI workflow generation responsibility and still claimed “None (uses embed.FS)” after `golang.org/x/mod` became a direct dependency [content-pipeline-20261101T001212-jay-flowers].

## Open Conflicts

- **Sweep architecture docs on every content review.** Gaze’s Documentation Validation Gate enumerates README, `AGENTS.md`, GoDoc, and spec artifacts, leaving `docs/architecture/` as a recurring blind spot; the init-ci-scaffold review recommends searching it on every content sweep [content-pipeline-20261031T233456-jay-flowers].
- **Sweep architecture docs when the diff provides a trigger.** The dependency-focused guidance recommends using `go.mod` churn or a new capability assigned to an existing package to trigger the sweep, arguing that this is cheaper and more precise than an unconditional search [content-pipeline-20261101T001212-jay-flowers].
