---
tag: release-pipeline
author: jay-flowers
category: gotcha
created_at: 2026-12-28T07:19:20Z
identity: release-pipeline-20261228T071920-jay-flowers
tier: draft
as_of: "gaze@cff9ef2f8e141fabdd132f0806b73b99a4fc5094"
---

Gaze's validate-ai-report-default release gate validates the gaze-version input default of BOTH reusable workflows against the release tag: release.yml invokes the script once for .github/workflows/reusable_gaze_ai_report.yml and once for .github/workflows/reusable_gaze_gate.yml, so a release tag N requires each default to equal N exactly. The v2.11.0 bump PR (PR #588) edits only the AI-report workflow because the gate workflow shipped new in the pr-gate change (#563) with its default pre-baked to v2.11.0, its first release; from v2.12.0 onward a default bump must edit both files' defaults together with the standard docs sweep (ci-integration.md prose default and inputs-table row, both consumer examples' uses: pin and gaze-version value, init.md --gaze-version example, AGENTS.md Recent Changes entry), while preserving historical Recent Changes entries and synthetic test-fixture versions such as gate_test.go's below-floor v2.10.0.
