---
tag: coupling
author: jay-flowers
category: pattern
created_at: 2026-12-01T04:27:33Z
identity: coupling-20261201T042733-jay-flowers
tier: draft
as_of: "gaze@7f39ed8b549cfbe0490ccbaa33afeae14dcfd787"
---

Coupling-neutral shared-function output extension (gaze change external-analyzer-quality-gap-order-is-n, design D2): when a spec must add output data to a metric function shared across packages (quality.ComputeContractCoverage, called by internal/adapter and the Go-native quality path), populating a parallel index-aligned metadata slice at the adapter layer AFTER the shared call — instead of widening the shared function's return type — freezes every existing import edge and signature, predicting ΔCa=ΔCe=ΔInstability=0 at implementation time. The cost is a third lockstep slice (Gaps, GapHints, GapTargets) whose index-parallel invariant must be test-pinned — a data-modeling trade-off outside the entropy lane (Architect-owned).
