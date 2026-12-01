---
tag: external-analyzer-quality-gap-order-is-n
author: jay-flowers
category: pattern
created_at: 2026-12-01T15:25:25Z
identity: external-analyzer-quality-gap-order-is-n-20261201T152525-jay-flowers-2
tier: draft
as_of: "gaze@7f39ed8b549cfbe0490ccbaa33afeae14dcfd787"
---

Carrying per-gap owning functions for multi-target external-analyzer quality reports requires building an effect-ID to funcKey index while assembling the unioned effects in internal/adapter/quality.go; after ComputeContractCoverage returns, joining each Gaps[i].ID through that index to a targetByFunc map (first-seen wins on duplicate effect IDs, lexicographically-first target sorted) populates the new GapTargets parallel slice on taxonomy.ContractCoverage, allowing renderers to name the correct function per gap instead of the report's first mapped target.
