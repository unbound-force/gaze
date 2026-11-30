---
tag: release-pipeline
author: jay-flowers
category: gotcha
created_at: 2026-11-30T01:26:34Z
identity: release-pipeline-20261130T012634-jay-flowers
tier: draft
as_of: "gaze@66994e8e4c301e28d65cdaa0f9eca36bcaf9cf48"
---

When a repo delegates release to a shared reusable workflow (gaze → jflowers/ship go-release.yml), dropping a secret from the caller's `secrets:` mapping is only safe if the pinned callee version implements the new secret set. The caller's static guard test (TestReleaseWorkflow_CallsShip) asserts only caller-emitted strings and cannot see the callee's readiness gate (ship's `settings` requires all six MACOS_* secrets and fails on a partial set). Changing the caller to five secrets without bumping the ship pin to a version that derives the identity from the .p12 will silently break the next release at `settings` — and a workflow_dispatch pipeline has no CI to surface it. Always pair a caller secret-set change with a synchronized callee pin bump, a canary, or explicit recorded confirmation of the pinned callee's contract, and update every org-wide doc that restates the count (gaze AGENTS.md, disk-replicator agents.md, issue #363 all said six).
