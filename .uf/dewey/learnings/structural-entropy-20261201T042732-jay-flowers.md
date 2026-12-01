---
tag: structural-entropy
author: jay-flowers
category: pattern
created_at: 2026-12-01T04:27:32Z
identity: structural-entropy-20261201T042732-jay-flowers
tier: draft
as_of: "gaze@7f39ed8b549cfbe0490ccbaa33afeae14dcfd787"
---

Doc-only spec-stage dispatch, gaze change external-analyzer-quality-gap-order-is-n (2026-11-30): when the review diff is entirely Markdown spec artifacts (zero Go files) and input_context carries head_sha == base_sha with uncommitted:true, the base→PR structural delta is zero by construction and the same-binary measurement confirms it — ordered ref validation (regex gate → git check-ref-format → git rev-parse --verify --end-of-options; resolved SHA equals frozen base_sha, HEAD equals frozen head_sha, git merge-base returns the base itself), git worktree prune, detached base worktree outside the repo tree at the shared SHA, vibe-check analyze --output on both sides, vibe-check diff --json: all 22 modules zero-delta on Ca/Ce/Instability/Abstractness/Distance/LCOM, newCycles empty, entropyDirection stable, unreliable false, verdict APPROVE. The substantive entropy work in such dispatches is forward-looking: grep-verify that every package in the spec's impact list already sits on the import edges it needs (internal/adapter/quality.go already imports quality+taxonomy+protocol and calls quality.ComputeContractCoverage at its L108; internal/aireport render_markdown.go and compact.go already import taxonomy), so the future implementation predicts ΔCe=0 by the import-subset rule (learning/structural-entropy-20261115T003808).
