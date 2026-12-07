---
tag: test-quality
author: jay-flowers
category: pattern
created_at: 2026-12-07T06:15:15Z
identity: test-quality-20261207T061515-jay-flowers
tier: draft
as_of: "gaze@f740f7b35dd3d4f3398280435958e172923e210c"
---

Order independence of a join/lookup is a directly testable contract: run the identical fixture in both the original and fully reversed input order and assert the same per-key results (as TestLookupCoverage_CCJFR004 and TestAnalyze_SameLineCoverageJoinCollision in PR #474 do). The mechanism that makes it hold is counted map entries — store {value, count} per key, refuse keys with count > 1, and walk a specificity-ordered tier ladder (named exact → positional exact → named basename → positional basename). This replaces last-write-wins map assignment, which silently conflate colliding keys (functions sharing a start line, same-basename files) and make results depend on provider emission order.
