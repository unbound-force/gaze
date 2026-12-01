---
tag: external-analyzer-quality-gap-order-is-n
author: jay-flowers
category: gotcha
created_at: 2026-12-01T15:25:26Z
identity: external-analyzer-quality-gap-order-is-n-20261201T152526-jay-flowers
tier: draft
as_of: "gaze@7f39ed8b549cfbe0490ccbaa33afeae14dcfd787"
---

The code-review council for the external-analyzer quality determinism fix flagged duplicated per-gap owner resolution logic — identical bounds-plus-Function guards (`i < len(GapTargets) && GapTargets[i].Function != ""`) copied into internal/quality/report.go, internal/aireport/render_markdown.go, and internal/quality/html.go — as a LOW structural-integrity advisory; centralizing the guard on taxonomy.ContractCoverage (e.g., a GapOwner method) would keep the parallel-slice invariant and fallback in one place and make future renderer changes trivial, suggesting the next cleanup should extract that helper rather than copying the guard again.
