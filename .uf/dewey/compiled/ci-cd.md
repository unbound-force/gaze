---
topic: ci-cd
tier: draft
compiled_at: 2026-12-14T07:32:06Z
compiled_by: dewey-distill-auto
synthesis_model: gpt-6.2-sol
sources:
  - ci-cd-20261107T170650-jay-flowers
  - ci-cd-20261107T170652-jay-flowers
  - ci-cd-20261107T170654-jay-flowers
---

# ci-cd

## Preserve build identity in CI source builds

When CI builds a Go CLI from source to test the commit under review, mirror the release pipeline’s full set of build-identity linker flags rather than stamping only the commit [ci-cd-20261107T170650-jay-flowers, ci-cd-20261107T170652-jay-flowers]. Inventory the symbols read by version templates, report metadata, and JSON contracts, then verify the published output as well as the version line in the job log: each artifact field can silently retain its compile-time default if the exact symbol it reads is left unstamped [ci-cd-20261107T170652-jay-flowers, ci-cd-20261107T170654-jay-flowers].

## Example: Gaze’s dogfood build

On Gaze PR 317 (`dogfood-ai-report-from-source`), the CI source-install step ran `go install -ldflags "-X main.commit=${GITHUB_SHA}" ./cmd/gaze` [ci-cd-20261107T170650-jay-flowers, ci-cd-20261107T170654-jay-flowers]. In `cmd/gaze/main.go`, `version`, `commit`, and `date` default to `dev`, `none`, and `unknown`, respectively; the release pipeline in `.goreleaser.yaml` stamps all three with `-X main.version`, `-X main.commit`, and `-X main.date` [ci-cd-20261107T170652-jay-flowers]. Without a `--gaze-version` override, `buildReportMetadata` falls back to `main.version`, and `ReportMetadata` has no commit field [ci-cd-20261107T170650-jay-flowers]. As a result, `gaze --version` showed the commit in the job log, but the published step summary still read `Gaze Version: dev` [ci-cd-20261107T170652-jay-flowers].
