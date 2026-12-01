---
tag: structural-entropy
author: jay-flowers
category: pattern
created_at: 2026-12-01T08:27:34Z
identity: structural-entropy-20261201T082734-jay-flowers
tier: draft
as_of: "gaze@fa042e17b893202705de1e20e03f04a6f2135821"
---

A specs-mode diff containing only Markdown/YAML artifacts (e.g. a new openspec/changes/<name>/ directory) leaves the Go module graph untouched: vibe-check analyze returns status=complete with warnings=[] on both sides and vibe-check diff reports zero deltas on every package, no new cycles, no added/removed packages, entropy direction stable, verdict APPROVE. The entropy divisor should still execute the full measurement protocol (ordered ref validation: regex gate → git check-ref-format → git rev-parse --verify --end-of-options; confirm the resolved SHA equals the frozen input_context.base_sha; confirm git merge-base HEAD <sha> returns the sha itself; detached base worktree outside the repo tree; same binary on both sides; unconditional git worktree remove --force) so the verdict stays tool-computed and any working-tree Go drift outside the caller's diff is caught, rather than asserting the zero delta from the changed-file list alone.
