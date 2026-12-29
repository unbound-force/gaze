---
tag: ci-cd
author: jay-flowers
category: pattern
created_at: 2026-12-29T23:10:32Z
identity: ci-cd-20261229T231032-jay-flowers
tier: draft
as_of: "gaze@aabbdcd9042fe4d52d4ffd0dd346923ed1c1141f"
---

Pin the caller of a shared reusable workflow with a format-pinned guard test — exact workflow path, full 40-hex commit SHA, semver version comment, exact with/secrets maps — not a literal-SHA assertion. Dependabot's ship group bumps the SHA on every upstream release; a literal pin would fail CI on those bumps and block the auto-merge behind them. Which commit the SHA names stays Dependabot's resolution or authoring-time verification (gaze cmd/gaze/release_workflow_test.go, TestReleaseWorkflow_CallsShip).
