---
tag: review-dispatch
author: jay-flowers
category: pattern
created_at: 2026-12-01T04:17:33Z
identity: review-dispatch-20261201T041733-jay-flowers
tier: draft
as_of: "gaze@7f39ed8b549cfbe0490ccbaa33afeae14dcfd787"
---

In specs-mode dispatches whose diff contains only Markdown spec artifacts (base_sha equals head_sha, uncommitted changes only), the divisor-entropy measurement is a clean null, not a degraded one: vibe-check analyze resolves the module via go/packages, which ignores non-Go files, so the base and PR graphs come back identical (both "status": "complete") and vibe-check diff returns APPROVE with zero deltas on every package, no cycles, direction stable. Report the Go-computed APPROVE with a zero-delta table; reserve COMMENT-style graceful degradation for measurements that cannot be obtained (missing binary, unresolvable ref, worktree failure, partial build) — never for a measurement that is trivially zero. Confirmed on gaze's openspec/changes/gaze-init-ci-node-scaffolded-workflow-up spec review (base 7f39ed8, 22 packages, all deltas 0.0000).
