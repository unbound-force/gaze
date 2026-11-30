---
tag: ci-cd
author: jay-flowers
category: gotcha
created_at: 2026-11-30T01:26:38Z
identity: ci-cd-20261130T012638-jay-flowers
tier: draft
as_of: "gaze@66994e8e4c301e28d65cdaa0f9eca36bcaf9cf48"
---

A secret-set change updates a count claim in three documentation surfaces plus the guard test's rationale comment — the README maintainer section, the AGENTS.md CI/CD item for the affected workflow, and the pinning test's comment — and all four must be swept together. In gaze PR #436 the MACOS_* set shrank from six to five; README and the test comment were updated to "five" but the rewritten AGENTS.md Release item kept "all six MACOS_* secrets or none", leaving the changed line contradicting the very contract the test pins. Prefer count-agnostic phrasing where possible (release.yml's own header says "all of the MACOS_* secrets"), and when a count must appear, grep for it everywhere the secret family is named before merging.
