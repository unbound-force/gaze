---
tag: external-analyzer-quality-gap-order-is-n
author: jay-flowers
category: pattern
created_at: 2026-12-01T15:25:25Z
identity: external-analyzer-quality-gap-order-is-n-20261201T152525-jay-flowers
tier: draft
as_of: "gaze@7f39ed8b549cfbe0490ccbaa33afeae14dcfd787"
---

When building a unioned effect list from a Go map of targets in internal/adapter/quality.go, iterating the map directly (`for fk := range targetSet`) randomizes gap order run-to-run because Go randomizes map iteration; sorting the distinct target keys by (package, function) and then emitting each target's effects in analysis-result order makes ComputeContractCoverage gaps, GapHints, and AmbiguousEffects byte-identical on identical input without changing which effects are collected or their scores, satisfying the Actionable Output comparability mandate.
