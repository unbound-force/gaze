---
tag: coverage-ratchet
author: jay-flowers
category: gotcha
created_at: 2026-12-07T23:32:30Z
identity: coverage-ratchet-20261207T233230-jay-flowers
tier: draft
as_of: "gaze@0e3a57a881e1f5347a80cf255a7d2a036cd49061"
---

The gaze-ai-report dogfood GazeCRAPload gate is Go-toolchain-sensitive: the same tree can pass on the Go 1.25 CI leg and fail on Go 1.24, because per-function coverage percentages differ slightly between Go toolchains and flip borderline complex functions across the GazeCRAP threshold (observed on unbound-force/gaze PR #479: GazeCRAPload 7 vs max 6 on the Go 1.24 leg only; base commit green; Go 1.25 leg green). Before submitting a PR that adds moderately complex functions, verify the dogfood report on the OLDEST supported Go leg, not just the newest — and complete the change's CI-equivalent local verification task rather than relying on CI to discover it. A PR-caused ratchet breach is remediated by adding contract coverage or decomposing the offending function, never by adjusting the threshold (Gatekeeping Value Protection).
