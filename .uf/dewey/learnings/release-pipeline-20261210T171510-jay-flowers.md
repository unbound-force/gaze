---
tag: release-pipeline
author: jay-flowers
category: pattern
created_at: 2026-12-10T17:15:10Z
identity: release-pipeline-20261210T171510-jay-flowers
tier: draft
as_of: "gaze@828c5aec6ab7450e33ba297c4f92aa3784be811c"
---

Kicking off... wait. Let me write the actual proposal.

The `gaze-version` input default in `.github/workflows/reusable_gaze_ai_report.yml` is release-gate-managed, not CI-pinned: `validate-ai-report-default.sh` enforces exact equality to the release tag at release-dispatch time, while `test-validate-ai-report-default.sh` only asserts the default is parsable (probes with a sentinel tag) and `cmd/gaze/ci_workflow_test.go` deliberately does not pin the value. Consequence for release-prep PRs: a "bump-ai-report-default-vX.Y.Z" change is correct only if it is the exact commit that receives that tag; merging it and tagging any other version (e.g., a patch or rc) fails the release gate. When reviewing such a PR, verify (a) the new default equals the intended release tag, (b) every "current default" reference in docs is updated while historical "from vX.Y.Z" behavior-change notes and prior Recent-Changes entries are preserved, and (c) no Go test pins the value.
